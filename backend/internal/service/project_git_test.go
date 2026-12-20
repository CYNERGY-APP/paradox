package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/gitrepo"
	"github.com/CYNERGY-APP/paradox/backend/internal/secret"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

type gitFixture struct {
	service  *ProjectService
	store    *store.Store
	reposDir string
	source   string
}

func newGitFixture(t *testing.T) gitFixture {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	ctx := context.Background()
	base := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	box, err := secret.LoadOrCreateBox(filepath.Join(base, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	reposDir := filepath.Join(base, "repos")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := NewProjectService(db, nil, RepositoryConfig{
		Git: gitrepo.NewWithProtocols(30*time.Second, "file"), Secrets: box, Dir: reposDir,
	}, logger)

	source := filepath.Join(base, "source")
	mustGit(t, "", "init", "--quiet", "--initial-branch=main", source)
	writeAndCommit(t, source, "AGENTS.md", "# Agent\nAlways greet the user.\n")
	return gitFixture{service: service, store: db, reposDir: reposDir, source: source}
}

func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}

func writeAndCommit(t *testing.T, repo, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "-m", name)
}

func TestCreateFromGitRedownloadAndDelete(t *testing.T) {
	ctx := context.Background()
	fixture := newGitFixture(t)

	project, err := fixture.service.CreateFromGit(ctx, GitProjectInput{URL: "file://" + fixture.source, Token: "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	if project.Source != domain.SourceGit || project.Name != "source" || project.Repository == nil {
		t.Fatalf("unexpected project %+v", project)
	}
	if project.Repository.Branch != "main" || project.Repository.Commit == "" || !project.Repository.HasCredentials {
		t.Fatalf("unexpected repository %+v", project.Repository)
	}
	reposDir, _ := filepath.EvalSymlinks(fixture.reposDir)
	if !within(reposDir, project.RootPath) {
		t.Fatalf("clone %s is outside %s", project.RootPath, reposDir)
	}

	saved, err := fixture.store.GetRepositoryCredentials(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.TokenEncrypted == "" || strings.Contains(saved.TokenEncrypted, "s3cret") {
		t.Fatalf("token is not encrypted: %q", saved.TokenEncrypted)
	}

	firstCommit := project.Repository.Commit
	writeAndCommit(t, fixture.source, "SOUL.md", "# Soul\nNever share secrets.\n")
	refreshed, err := fixture.service.Redownload(ctx, project.ID, CredentialsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.RootPath != project.RootPath || refreshed.Repository.Commit == firstCommit {
		t.Fatalf("redownload did not update the clone: %+v", refreshed.Repository)
	}
	if _, err := os.Stat(filepath.Join(refreshed.RootPath, "SOUL.md")); err != nil {
		t.Fatalf("new file missing after redownload: %v", err)
	}
	entries, _ := os.ReadDir(reposDir)
	if len(entries) != 1 {
		t.Fatalf("staging or backup folders left behind: %v", entries)
	}

	if err := fixture.service.Delete(ctx, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(project.RootPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("clone still exists after delete: %v", err)
	}
}

func TestCreateFromGitCleansUpOnFailure(t *testing.T) {
	fixture := newGitFixture(t)
	_, err := fixture.service.CreateFromGit(context.Background(),
		GitProjectInput{URL: "file://" + fixture.source, Branch: "missing"})
	var validation *domain.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected a validation error, got %v", err)
	}
	entries, _ := os.ReadDir(fixture.reposDir)
	if len(entries) != 0 {
		t.Fatalf("failed clone left files behind: %v", entries)
	}
}

func TestRepositoryActionsRejectLocalProjects(t *testing.T) {
	ctx := context.Background()
	fixture := newGitFixture(t)
	project, err := fixture.service.Create(ctx, "local", fixture.source)
	if err != nil {
		t.Fatal(err)
	}
	var validation *domain.ValidationError
	if _, err := fixture.service.Redownload(ctx, project.ID, CredentialsInput{}); !errors.As(err, &validation) {
		t.Fatalf("expected a validation error, got %v", err)
	}
	// Deleting a local project must leave its folder alone.
	if err := fixture.service.Delete(ctx, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fixture.source, "AGENTS.md")); err != nil {
		t.Fatalf("local folder was touched: %v", err)
	}
}

func TestSlug(t *testing.T) {
	for input, want := range map[string]string{
		"My Agent Config!": "my-agent-config",
		"---":              fallbackSlug,
		"ÄÖÜ":              fallbackSlug,
	} {
		if got := slug(input); got != want {
			t.Errorf("slug(%q) = %q, want %q", input, got, want)
		}
	}
	if got := slug(strings.Repeat("a", 100)); len(got) != maxSlugLength {
		t.Errorf("slug was not shortened: %d characters", len(got))
	}
}
