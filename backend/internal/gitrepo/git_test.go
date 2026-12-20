package gitrepo

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// NewLocalTestRepo creates a repository with one commit on main and a feature branch, served over file://.
func newLocalTestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--quiet", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# Agent\nAlways greet the user.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "-m", "init")
	runGit(t, dir, "branch", "feature")
	return "file://" + dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}

func fileClient() *Client {
	return NewWithProtocols(30*time.Second, "https", "file")
}

func TestCheckAndClone(t *testing.T) {
	ctx := context.Background()
	repoURL := newLocalTestRepo(t)
	client := fileClient()

	info, err := client.Check(ctx, Remote{URL: repoURL})
	if err != nil {
		t.Fatal(err)
	}
	if info.DefaultBranch != "main" || info.Branch != "main" || len(info.Commit) != 40 {
		t.Fatalf("unexpected info %+v", info)
	}

	dest := filepath.Join(t.TempDir(), "clone")
	cloned, err := client.Clone(ctx, Remote{URL: repoURL, Branch: "feature"}, dest)
	if err != nil {
		t.Fatal(err)
	}
	if cloned.Branch != "feature" || cloned.Commit != info.Commit {
		t.Fatalf("unexpected clone %+v", cloned)
	}
	if _, err := os.Stat(filepath.Join(dest, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
}

func TestCheckMissingBranch(t *testing.T) {
	_, err := fileClient().Check(context.Background(), Remote{URL: newLocalTestRepo(t), Branch: "nope"})
	var validation *domain.ValidationError
	if !errors.As(err, &validation) || !strings.Contains(validation.Message, "nope") {
		t.Fatalf("expected a branch validation error, got %v", err)
	}
}

func TestCheckMissingRepository(t *testing.T) {
	_, err := fileClient().Check(context.Background(), Remote{URL: "file://" + filepath.Join(t.TempDir(), "missing")})
	var validation *domain.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected a validation error, got %v", err)
	}
}

func TestValidate(t *testing.T) {
	client := New(time.Minute)
	cases := map[string]Remote{
		"empty":            {URL: ""},
		"ssh":              {URL: "git@github.com:owner/repo.git"},
		"plain http":       {URL: "http://github.com/owner/repo.git"},
		"file":             {URL: "file:///etc"},
		"embedded creds":   {URL: "https://user:pass@github.com/owner/repo.git"},
		"option injection": {URL: "--upload-pack=touch /tmp/x"},
		"bad branch":       {URL: "https://github.com/owner/repo.git", Branch: "--force"},
		"header injection": {URL: "https://github.com/owner/repo.git", Token: "a\nInjected: 1"},
		"user without key": {URL: "https://github.com/owner/repo.git", Username: "me"},
	}
	for name, remote := range cases {
		if _, err := client.Validate(remote); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	valid, err := client.Validate(Remote{URL: "  https://github.com/owner/repo.git ", Branch: "release/1.0", Token: " t "})
	if err != nil {
		t.Fatal(err)
	}
	if valid.URL != "https://github.com/owner/repo.git" || valid.Token != "t" {
		t.Fatalf("not normalized: %+v", valid)
	}
}

func TestEnvironmentScopesTokenToHost(t *testing.T) {
	env := New(time.Minute).environment(Remote{URL: "https://gitlab.example.com:8443/group/repo.git", Token: "secret"})
	joined := strings.Join(env, "\n")
	expected := base64.StdEncoding.EncodeToString([]byte("git:secret"))
	if !strings.Contains(joined, "GIT_CONFIG_KEY_1=http.https://gitlab.example.com:8443/.extraHeader") ||
		!strings.Contains(joined, "GIT_CONFIG_VALUE_1=Authorization: Basic "+expected) {
		t.Fatalf("auth header not scoped to the host:\n%s", joined)
	}
	if !strings.Contains(joined, "GIT_CONFIG_KEY_0=credential.helper") || !strings.Contains(joined, "GIT_TERMINAL_PROMPT=0") {
		t.Fatal("credential helpers and prompts must be disabled")
	}
}

func TestParseLsRemote(t *testing.T) {
	output := []byte("ref: refs/heads/trunk\tHEAD\naaa\tHEAD\nbbb\trefs/heads/dev\n")
	if info := parseLsRemote(output, ""); info.DefaultBranch != "trunk" || info.Branch != "trunk" || info.Commit != "aaa" {
		t.Fatalf("default branch: %+v", info)
	}
	if info := parseLsRemote(output, "dev"); info.Branch != "dev" || info.Commit != "bbb" {
		t.Fatalf("named branch: %+v", info)
	}
}

func TestExplainRedactsAndClassifies(t *testing.T) {
	err := explain("remote: Invalid username or password.\nfatal: Authentication failed for 'https://github.com/o/r.git/'", true)
	if !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("got %v", err)
	}
	prompt := "fatal: could not read Username for 'https://github.com': terminal prompts disabled"
	if err := explain(prompt, true); !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("rejected token: got %v", err)
	}
	if err := explain(prompt, false); !strings.Contains(err.Error(), "needs credentials") {
		t.Fatalf("no token: got %v", err)
	}
	if got := redact("token tok123 leaked", "tok123"); strings.Contains(got, "tok123") {
		t.Fatalf("token not redacted: %q", got)
	}
}

func TestRepositoryName(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/owner/agent-config.git": "agent-config",
		"https://github.com/owner/agent-config/":    "agent-config",
	} {
		if got := RepositoryName(raw); got != want {
			t.Errorf("RepositoryName(%q) = %q, want %q", raw, got, want)
		}
	}
}
