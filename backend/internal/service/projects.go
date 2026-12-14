// Package service holds the application's business logic between the HTTP layer and the store.
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

const maxProjectNameLength = 200

type ProjectService struct {
	store        *store.Store
	allowedRoots []string
}

func NewProjectService(store *store.Store, allowedRoots []string) *ProjectService {
	return &ProjectService{store: store, allowedRoots: allowedRoots}
}

// Create registers a local agent configuration folder as a project.
func (s *ProjectService) Create(ctx context.Context, name, rootPath string) (domain.Project, error) {
	name, err := validateName(name)
	if err != nil {
		return domain.Project{}, err
	}
	root, err := resolveRoot(rootPath)
	if err != nil {
		return domain.Project{}, err
	}
	if !s.isAllowed(root) {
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

// Delete removes the project and its analyses. Files on disk are never touched.
func (s *ProjectService) Delete(ctx context.Context, id int64) error {
	return s.store.DeleteProject(ctx, id)
}

func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxProjectNameLength {
		return "", domain.NewValidationError(fmt.Sprintf("name must be 1 to %d characters", maxProjectNameLength))
	}
	return name, nil
}

func resolveRoot(rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if !filepath.IsAbs(trimmed) {
		return "", domain.NewValidationError("root_path must be an absolute path")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(trimmed))
	if err != nil {
		return "", domain.NewValidationError(fmt.Sprintf("root_path is not accessible: %v", err))
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", domain.NewValidationError(fmt.Sprintf("root_path is not accessible: %v", err))
	}
	if !info.IsDir() {
		return "", domain.NewValidationError("root_path must be a directory")
	}
	return resolved, nil
}

func (s *ProjectService) isAllowed(root string) bool {
	if len(s.allowedRoots) == 0 {
		return true
	}
	for _, allowed := range s.allowedRoots {
		if resolved, err := filepath.EvalSymlinks(allowed); err == nil {
			allowed = resolved
		}
		relative, err := filepath.Rel(allowed, root)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
