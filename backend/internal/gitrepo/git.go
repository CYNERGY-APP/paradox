// Package gitrepo checks and clones remote Git repositories with the system git binary.
//
// Credentials never appear in command arguments, the remote URL or the clone's .git/config:
// the token is sent as an Authorization header set through GIT_CONFIG_* environment variables,
// scoped to the repository's host so a redirect to another host does not receive it.
package gitrepo

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const (
	// defaultUsername is sent when only a token is given. GitHub and GitLab accept any username with a token.
	defaultUsername = "git"
	// waitDelay bounds how long Wait blocks after a timeout kills git while a helper still holds its pipes.
	waitDelay       = 5 * time.Second
	maxURLLength    = 2048
	maxBranchLength = 255
	maxSecretLength = 4096
)

// Remote is a repository address and the optional credentials used to reach it.
type Remote struct {
	URL      string
	Branch   string
	Username string
	Token    string
}

// RemoteInfo is what ls-remote reports about a repository.
type RemoteInfo struct {
	// DefaultBranch is the branch HEAD points to on the remote, when the server reports it.
	DefaultBranch string `json:"default_branch"`
	// Branch is the branch that would be cloned: the requested one, or the default.
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

// Client runs git with a timeout per command.
type Client struct {
	timeout time.Duration
	// protocols is the GIT_ALLOW_PROTOCOL list. Only https is offered to users; tests add file.
	protocols []string
}

// New returns a client that only accepts https remotes.
func New(timeout time.Duration) *Client {
	return NewWithProtocols(timeout, "https")
}

// NewWithProtocols accepts the given URL schemes. Tests use it to add file:// repositories.
func NewWithProtocols(timeout time.Duration, protocols ...string) *Client {
	return &Client{timeout: timeout, protocols: protocols}
}

// Validate normalizes the remote and rejects input git should never see.
func (c *Client) Validate(remote Remote) (Remote, error) {
	remote.URL = strings.TrimSpace(remote.URL)
	remote.Branch = strings.TrimSpace(remote.Branch)
	remote.Username = strings.TrimSpace(remote.Username)
	remote.Token = strings.TrimSpace(remote.Token)
	if err := c.validateURL(remote.URL); err != nil {
		return Remote{}, err
	}
	if err := validateBranch(remote.Branch); err != nil {
		return Remote{}, err
	}
	if len(remote.Username) > maxSecretLength || len(remote.Token) > maxSecretLength {
		return Remote{}, domain.NewValidationError("username and token must be at most 4096 characters")
	}
	if strings.ContainsAny(remote.Username, ":\r\n") || strings.ContainsAny(remote.Token, "\r\n") {
		return Remote{}, domain.NewValidationError("username must not contain ':' or line breaks, and the token must not contain line breaks")
	}
	if remote.Username != "" && remote.Token == "" {
		return Remote{}, domain.NewValidationError("a username needs a token or password")
	}
	return remote, nil
}

// RepositoryName returns the last path segment of a repository URL without ".git".
func RepositoryName(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(path.Base(strings.TrimRight(parsed.Path, "/")), ".git")
}

// Check connects to the remote with ls-remote, which tests the URL, the credentials and the branch without downloading files.
func (c *Client) Check(ctx context.Context, remote Remote) (RemoteInfo, error) {
	args := []string{"ls-remote", "--symref", "--", remote.URL, "HEAD"}
	if remote.Branch != "" {
		args = append(args, "refs/heads/"+remote.Branch)
	}
	output, err := c.run(ctx, remote, "", args...)
	if err != nil {
		return RemoteInfo{}, err
	}
	info := parseLsRemote(output, remote.Branch)
	if remote.Branch != "" && info.Commit == "" {
		return RemoteInfo{}, domain.NewValidationError(fmt.Sprintf("branch %q was not found in the repository", remote.Branch))
	}
	if info.Commit == "" {
		return RemoteInfo{}, domain.NewValidationError("the repository is empty")
	}
	return info, nil
}

// Clone makes a shallow, single-branch copy of the remote in dest and returns the checked-out branch and commit.
func (c *Client) Clone(ctx context.Context, remote Remote, dest string) (RemoteInfo, error) {
	args := []string{"clone", "--depth", "1", "--single-branch", "--no-tags", "--quiet"}
	if remote.Branch != "" {
		args = append(args, "--branch", remote.Branch)
	}
	args = append(args, "--", remote.URL, dest)
	if _, err := c.run(ctx, remote, "", args...); err != nil {
		return RemoteInfo{}, err
	}
	commit, err := c.run(ctx, Remote{}, dest, "rev-parse", "HEAD")
	if err != nil {
		return RemoteInfo{}, fmt.Errorf("read cloned commit: %w", err)
	}
	branch, err := c.run(ctx, Remote{}, dest, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return RemoteInfo{}, fmt.Errorf("read cloned branch: %w", err)
	}
	return RemoteInfo{Branch: strings.TrimSpace(string(branch)), Commit: strings.TrimSpace(string(commit))}, nil
}

func (c *Client) run(ctx context.Context, remote Remote, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = dir
	command.Env = c.environment(remote)
	command.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	switch {
	case err == nil:
		return stdout.Bytes(), nil
	case errors.Is(err, exec.ErrNotFound):
		return nil, domain.NewValidationError("git is not installed on the machine running the backend")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, domain.NewValidationError(fmt.Sprintf("git did not finish within %s", c.timeout))
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	return nil, explain(redact(stderr.String(), remote.Token), remote.Token != "")
}

// environment keeps the caller's environment (PATH, HOME, proxies) and turns off every way git could
// prompt or reach for other credentials, so a check tests exactly the credentials it was given.
func (c *Client) environment(remote Remote) []string {
	config := [][2]string{{"credential.helper", ""}}
	if remote.Token != "" {
		username := remote.Username
		if username == "" {
			username = defaultUsername
		}
		basic := base64.StdEncoding.EncodeToString([]byte(username + ":" + remote.Token))
		config = append(config, [2]string{"http." + origin(remote.URL) + ".extraHeader", "Authorization: Basic " + basic})
	}
	env := append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=",
		"SSH_ASKPASS=",
		"GIT_ALLOW_PROTOCOL="+strings.Join(c.protocols, ":"),
		"GIT_CONFIG_COUNT="+strconv.Itoa(len(config)),
	)
	for index, entry := range config {
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", index, entry[0]),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", index, entry[1]))
	}
	return env
}

func (c *Client) validateURL(raw string) error {
	if raw == "" {
		return domain.NewValidationError("repository URL is required")
	}
	if len(raw) > maxURLLength || strings.HasPrefix(raw, "-") || strings.ContainsAny(raw, " \t\r\n") {
		return domain.NewValidationError("repository URL is not valid")
	}
	parsed, err := url.Parse(raw)
	if err != nil || !c.allows(parsed.Scheme) || (parsed.Scheme != "file" && parsed.Host == "") {
		return domain.NewValidationError("repository URL must start with https://, for example https://github.com/owner/repo.git")
	}
	if parsed.User != nil {
		return domain.NewValidationError("remove the credentials from the URL and enter them in the username and token fields")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return domain.NewValidationError("repository URL must not contain a query or fragment")
	}
	return nil
}

func (c *Client) allows(scheme string) bool {
	for _, protocol := range c.protocols {
		if scheme == protocol {
			return true
		}
	}
	return false
}

// validateBranch applies the subset of git check-ref-format rules that matter for an argument.
func validateBranch(branch string) error {
	if branch == "" {
		return nil
	}
	invalid := len(branch) > maxBranchLength || strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, "/") ||
		strings.HasSuffix(branch, "/") || strings.HasSuffix(branch, ".lock") || strings.Contains(branch, "..") ||
		strings.Contains(branch, "@{") || strings.ContainsAny(branch, " ~^:?*[\\\t\r\n")
	if invalid {
		return domain.NewValidationError(fmt.Sprintf("branch %q is not a valid branch name", branch))
	}
	return nil
}

// origin returns scheme://host[:port]/, the prefix git matches http.<url>.* settings against.
func origin(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return parsed.Scheme + "://" + parsed.Host + "/"
}

func parseLsRemote(output []byte, branch string) RemoteInfo {
	var info RemoteInfo
	headCommit, branchCommit := "", ""
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		switch {
		case len(fields) == 3 && fields[0] == "ref:" && fields[2] == "HEAD":
			info.DefaultBranch = strings.TrimPrefix(fields[1], "refs/heads/")
		case len(fields) == 2 && fields[1] == "HEAD":
			headCommit = fields[0]
		case len(fields) == 2 && branch != "" && fields[1] == "refs/heads/"+branch:
			branchCommit = fields[0]
		}
	}
	if branch != "" {
		info.Branch, info.Commit = branch, branchCommit
		return info
	}
	info.Branch, info.Commit = info.DefaultBranch, headCommit
	return info
}

// explain turns git's stderr into a message a user can act on.
func explain(stderr string, hasToken bool) error {
	lower := strings.ToLower(stderr)
	switch {
	case containsAny(lower, "could not resolve host", "couldn't resolve host", "failed to connect", "connection refused",
		"connection timed out", "network is unreachable"):
		return domain.NewValidationError("cannot reach the Git host; check the URL and the network connection")
	case containsAny(lower, "remote branch") && containsAny(lower, "not found"):
		return domain.NewValidationError("the branch was not found in the repository")
	case containsAny(lower, "authentication failed", "invalid username or password", "http basic: access denied",
		"the requested url returned error: 401", "the requested url returned error: 403", "access denied", "permission denied"):
		if hasToken {
			return domain.NewValidationError("authentication failed; check the username and token, and that the token can read this repository")
		}
		return domain.NewValidationError("the repository needs credentials; add a username and token")
	// The server answered 401 and git wanted to prompt. With a token, that means the token was rejected.
	case containsAny(lower, "could not read username", "terminal prompts disabled"):
		if hasToken {
			return domain.NewValidationError("authentication failed; check the username and token, and that the token can read this repository")
		}
		return domain.NewValidationError("the repository was not found or needs credentials; check the URL or add a token")
	case containsAny(lower, "repository not found", "not found", "returned error: 404", "does not appear to be a git repository"):
		if hasToken {
			return domain.NewValidationError("repository not found; check the URL and that the token can read this repository")
		}
		return domain.NewValidationError("repository not found; check the URL, or add a token if the repository is private")
	case containsAny(lower, "transport", "not allowed"):
		return domain.NewValidationError("this repository URL scheme is not allowed; use https://")
	}
	return domain.NewValidationError("git failed: " + lastLine(stderr))
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func redact(text, token string) string {
	if token == "" {
		return text
	}
	return strings.ReplaceAll(text, token, "***")
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[len(lines)-1]), "fatal:"))
	if line == "" {
		return "unknown error"
	}
	return line
}
