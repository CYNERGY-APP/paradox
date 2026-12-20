// Package service holds the application's business logic between the HTTP layer and the store.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/gitrepo"
	"github.com/CYNERGY-APP/paradox/backend/internal/secret"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

const maxProjectNameLength = 200

// RepositoryConfig is what the service needs to clone Git projects and keep their tokens.
type RepositoryConfig struct {
	Git     *gitrepo.Client
	Secrets *secret.Box
	// Dir is the absolute folder that holds every clone Paradox manages.
	Dir string
}

type ProjectService struct {
	store        *store.Store
	allowedRoots []string
	repos        RepositoryConfig
	logger       *slog.Logger

	mu sync.Mutex
	// syncing holds the projects whose repository is being downloaded again.
	syncing map[int64]bool
}

func NewProjectService(store *store.Store, allowedRoots []string, repos RepositoryConfig, logger *slog.Logger) *ProjectService {
	return &ProjectService{store: store, allowedRoots: allowedRoots, repos: repos, logger: logger, syncing: map[int64]bool{}}
}

// Create registers a local agent configuration folder as a project.
func (s *ProjectService) Create(ctx context.Context, name, rootPath string) (domain.Project, error) {
	name, err := validateName(name)
	if err != nil {
		return domain.Project{}, err
	}
	root, err := resolveDirectory(rootPath, "root_path")
	if err != nil {
		return domain.Project{}, err
	}
	if !withinAny(s.allowedRoots, root) {
		return domain.Project{}, domain.NewValidationError("root_path is outside PARADOX_ALLOWED_ROOTS")
	}
	return s.store.CreateProject(ctx, name, root)
}

func (s *ProjectService) Get(ctx context.Context, id int64) (domain.Project, error) {
	return s.store.GetProject(ctx, id)
}

func (s *ProjectService) List(ctx context.Context) ([]domain.Project, error) {
	return s.store.ListProjects(ctx)
}

// Rename changes the project's display name. The folder and analyses are unchanged.
func (s *ProjectService) Rename(ctx context.Context, id int64, name string) (domain.Project, error) {
	name, err := validateName(name)
	if err != nil {
		return domain.Project{}, err
	}
	return s.store.RenameProject(ctx, id, name)
}

// Delete removes the project and its analyses. A local folder is never touched; the clone of a
// Git project belongs to Paradox and is removed with it.
func (s *ProjectService) Delete(ctx context.Context, id int64) error {
	project, err := s.store.GetProject(ctx, id)
	if err != nil {
		return err
	}
	if s.isSyncing(id) {
		return domain.NewConflictError("the repository is being downloaded; wait for it to finish")
	}
	if err := s.store.DeleteProject(ctx, id); err != nil {
		return err
	}
	if project.Source == domain.SourceGit {
		// The project is already gone, so a leftover folder is logged rather than reported as a failure.
		if err := s.removeClone(project.RootPath); err != nil {
			s.logger.Error("remove clone of deleted project", "project", id, "path", project.RootPath, "error", err)
		}
	}
	return nil
}

func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxProjectNameLength {
		return "", domain.NewValidationError(fmt.Sprintf("name must be 1 to %d characters", maxProjectNameLength))
	}
	return name, nil
}

// resolveDirectory checks that rawPath is an absolute, readable directory and returns it with symlinks resolved.
func resolveDirectory(rawPath, field string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if !filepath.IsAbs(trimmed) {
		return "", domain.NewValidationError(field + " must be an absolute path")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(trimmed))
	if err != nil {
		return "", domain.NewValidationError(fmt.Sprintf("%s is not accessible: %v", field, err))
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", domain.NewValidationError(fmt.Sprintf("%s is not accessible: %v", field, err))
	}
	if !info.IsDir() {
		return "", domain.NewValidationError(field + " must be a directory")
	}
	return resolved, nil
}

// withinAny reports whether path is inside one of roots. No roots means everything is allowed.
func withinAny(roots []string, path string) bool {
	if len(roots) == 0 {
		return true
	}
	for _, root := range roots {
		if within(resolveRoot(root), path) {
			return true
		}
	}
	return false
}

// within reports whether path is root or below it. Both must be clean absolute paths.
func within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func resolveRoot(root string) string {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return resolved
	}
	return root
}
