package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/gitrepo"
)

const (
	reposDirMode    = 0o750
	maxSlugLength   = 40
	fallbackSlug    = "repository"
	cloneSuffixSize = 4
)

// GitProjectInput is a request to clone a repository as a new project.
type GitProjectInput struct {
	Name     string
	URL      string
	Branch   string
	Username string
	Token    string
}

// CredentialsInput optionally replaces a Git project's saved credentials. An empty token keeps them.
type CredentialsInput struct {
	Username string
	Token    string
}

// TestRemote checks that a repository can be reached with the given credentials, without cloning it.
func (s *ProjectService) TestRemote(ctx context.Context, remote gitrepo.Remote) (gitrepo.RemoteInfo, error) {
	remote, err := s.repos.Git.Validate(remote)
	if err != nil {
		return gitrepo.RemoteInfo{}, err
	}
	return s.repos.Git.Check(ctx, remote)
}

// CreateFromGit clones a repository into the repositories folder and registers the clone as a project.
func (s *ProjectService) CreateFromGit(ctx context.Context, input GitProjectInput) (domain.Project, error) {
	remote, err := s.repos.Git.Validate(gitrepo.Remote{URL: input.URL, Branch: input.Branch,
		Username: input.Username, Token: input.Token})
	if err != nil {
		return domain.Project{}, err
	}
	name := input.Name
	if strings.TrimSpace(name) == "" {
		name = gitrepo.RepositoryName(remote.URL)
	}
	if name, err = validateName(name); err != nil {
		return domain.Project{}, err
	}
	reposDir, err := s.reposDir()
	if err != nil {
		return domain.Project{}, err
	}
	dest := filepath.Join(reposDir, slug(name)+"-"+randomSuffix())
	info, err := s.repos.Git.Clone(ctx, remote, dest)
	if err != nil {
		return domain.Project{}, errors.Join(err, removeIfExists(dest))
	}
	tokenEncrypted, err := s.repos.Secrets.Seal(remote.Token)
	if err != nil {
		return domain.Project{}, errors.Join(err, removeIfExists(dest))
	}
	repository := domain.Repository{URL: remote.URL, RequestedBranch: remote.Branch, Branch: info.Branch,
		Commit: info.Commit, SyncedAt: time.Now().UTC()}
	credentials := domain.RepositoryCredentials{Username: remote.Username, TokenEncrypted: tokenEncrypted}
	project, err := s.store.CreateGitProject(ctx, name, dest, repository, credentials)
	if err != nil {
		return domain.Project{}, errors.Join(err, removeIfExists(dest))
	}
	return project, nil
}

// TestProjectRemote checks a Git project's repository with new credentials, or the saved ones when the token is empty.
func (s *ProjectService) TestProjectRemote(ctx context.Context, id int64, input CredentialsInput) (gitrepo.RemoteInfo, error) {
	_, remote, _, err := s.projectRemote(ctx, id, input)
	if err != nil {
		return gitrepo.RemoteInfo{}, err
	}
	return s.repos.Git.Check(ctx, remote)
}

// Redownload replaces a Git project's clone with a fresh one. The old copy is kept until the new one is in place.
// New credentials are saved only after they were used successfully.
func (s *ProjectService) Redownload(ctx context.Context, id int64, input CredentialsInput) (domain.Project, error) {
	if !s.startSync(id) {
		return domain.Project{}, domain.NewConflictError("the repository is already being downloaded")
	}
	defer s.endSync(id)

	project, remote, replaced, err := s.projectRemote(ctx, id, input)
	if err != nil {
		return domain.Project{}, err
	}
	active, err := s.store.HasActiveAnalysis(ctx, id)
	if err != nil {
		return domain.Project{}, err
	}
	if active {
		return domain.Project{}, domain.NewConflictError("the project has an analysis in progress; wait for it to finish")
	}
	reposDir, err := s.reposDir()
	if err != nil {
		return domain.Project{}, err
	}
	if !within(reposDir, project.RootPath) {
		return domain.Project{}, fmt.Errorf("clone %s is outside the repositories folder %s", project.RootPath, reposDir)
	}
	staging, err := os.MkdirTemp(reposDir, ".download-*")
	if err != nil {
		return domain.Project{}, fmt.Errorf("create download folder: %w", err)
	}
	info, err := s.repos.Git.Clone(ctx, remote, staging)
	if err != nil {
		return domain.Project{}, errors.Join(err, os.RemoveAll(staging))
	}
	if err := swapDirectory(staging, project.RootPath); err != nil {
		return domain.Project{}, errors.Join(err, os.RemoveAll(staging))
	}
	return s.store.UpdateRepositorySync(ctx, id, info.Branch, info.Commit, time.Now().UTC(), replaced)
}

// projectRemote builds the remote for a Git project. replaced is set when the input carries new credentials.
func (s *ProjectService) projectRemote(ctx context.Context, id int64, input CredentialsInput) (
	project domain.Project, remote gitrepo.Remote, replaced *domain.RepositoryCredentials, err error) {
	if project, err = s.store.GetProject(ctx, id); err != nil {
		return
	}
	if project.Source != domain.SourceGit || project.Repository == nil {
		err = domain.NewValidationError("the project is a local folder, not a Git repository")
		return
	}
	remote = gitrepo.Remote{URL: project.Repository.URL, Branch: project.Repository.RequestedBranch}
	if strings.TrimSpace(input.Token) != "" {
		remote.Username, remote.Token = input.Username, input.Token
		if remote, err = s.repos.Git.Validate(remote); err != nil {
			return
		}
		var sealed string
		if sealed, err = s.repos.Secrets.Seal(remote.Token); err != nil {
			return
		}
		replaced = &domain.RepositoryCredentials{Username: remote.Username, TokenEncrypted: sealed}
		return
	}
	var saved domain.RepositoryCredentials
	if saved, err = s.store.GetRepositoryCredentials(ctx, id); err != nil {
		return
	}
	remote.Username = saved.Username
	remote.Token, err = s.repos.Secrets.Open(saved.TokenEncrypted)
	return
}

func (s *ProjectService) reposDir() (string, error) {
	if err := os.MkdirAll(s.repos.Dir, reposDirMode); err != nil {
		return "", fmt.Errorf("create repositories folder: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(s.repos.Dir)
	if err != nil {
		return "", fmt.Errorf("resolve repositories folder: %w", err)
	}
	return resolved, nil
}

// removeClone deletes a managed clone, refusing anything outside the repositories folder.
func (s *ProjectService) removeClone(path string) error {
	reposDir, err := s.reposDir()
	if err != nil {
		return err
	}
	if path == reposDir || !within(reposDir, path) {
		return fmt.Errorf("refusing to remove %s: it is not inside %s", path, reposDir)
	}
	return removeIfExists(path)
}

func (s *ProjectService) startSync(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.syncing[id] {
		return false
	}
	s.syncing[id] = true
	return true
}

func (s *ProjectService) endSync(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.syncing, id)
}

func (s *ProjectService) isSyncing(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncing[id]
}

// swapDirectory moves fresh into target's place. The previous target is restored if the move fails.
func swapDirectory(fresh, target string) error {
	backup := target + ".previous-" + randomSuffix()
	hadTarget := true
	if err := os.Rename(target, backup); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("move previous clone aside: %w", err)
		}
		hadTarget = false
	}
	if err := os.Rename(fresh, target); err != nil {
		if hadTarget {
			err = errors.Join(err, os.Rename(backup, target))
		}
		return fmt.Errorf("move new clone into place: %w", err)
	}
	if hadTarget {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("remove previous clone %s: %w", backup, err)
		}
	}
	return nil
}

func removeIfExists(path string) error {
	if err := os.RemoveAll(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

// slug turns a project name into a short, filesystem-safe folder name.
func slug(name string) string {
	var builder strings.Builder
	lastDash := true
	for _, char := range strings.ToLower(name) {
		switch {
		case (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9'):
			builder.WriteRune(char)
			lastDash = false
		case !lastDash:
			builder.WriteByte('-')
			lastDash = true
		}
	}
	// The slug is ASCII, so cutting by bytes is safe.
	result := builder.String()
	if len(result) > maxSlugLength {
		result = result[:maxSlugLength]
	}
	result = strings.Trim(result, "-")
	if result == "" {
		return fallbackSlug
	}
	return result
}

func randomSuffix() string {
	buffer := make([]byte, cloneSuffixSize)
	_, _ = rand.Read(buffer) // crypto/rand.Read never returns an error on supported platforms.
	return hex.EncodeToString(buffer)
}
