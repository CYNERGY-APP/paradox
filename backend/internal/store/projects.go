package store

import (
	"context"
	"fmt"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const projectColumns = `id, name, root_path, created_at`

func (s *Store) CreateProject(ctx context.Context, name, rootPath string) (domain.Project, error) {
	createdAt := time.Now().UTC()
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO projects (name, root_path, created_at) VALUES (?, ?, ?)`,
		name, rootPath, formatTime(createdAt))
	if err != nil {
		return domain.Project{}, fmt.Errorf("insert project: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Project{}, fmt.Errorf("read project id: %w", err)
	}
	return domain.Project{ID: id, Name: name, RootPath: rootPath, CreatedAt: createdAt}, nil
}

func (s *Store) GetProject(ctx context.Context, id int64) (domain.Project, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+projectColumns+` FROM projects WHERE id = ?`, id)
	project, err := scanProject(row)
	if err != nil {
		return domain.Project{}, notFoundOr(err, fmt.Sprintf("project %d", id))
	}
	return project, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]domain.Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+projectColumns+` FROM projects ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()
	projects := []domain.Project{}
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

// RenameProject changes a project's display name and returns the updated project.
func (s *Store) RenameProject(ctx context.Context, id int64, name string) (domain.Project, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE projects SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return domain.Project{}, fmt.Errorf("rename project %d: %w", id, err)
	}
	if _, err := result.RowsAffected(); err != nil {
		return domain.Project{}, fmt.Errorf("rename project %d: %w", id, err)
	}
	// GetProject reports not found when no row matched.
	return s.GetProject(ctx, id)
}

func scanProject(row rowScanner) (domain.Project, error) {
	var project domain.Project
	var createdAt string
	if err := row.Scan(&project.ID, &project.Name, &project.RootPath, &createdAt); err != nil {
		return domain.Project{}, err
	}
	parsed, err := parseTime(createdAt)
	if err != nil {
		return domain.Project{}, err
	}
	project.CreatedAt = parsed
	return project, nil
}

// DeleteProject removes a project; foreign keys cascade to its analyses and their data.
// The status check runs in the same statement, so an analysis cannot start in between.
func (s *Store) DeleteProject(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM projects WHERE id = ?
		   AND NOT EXISTS (SELECT 1 FROM analyses WHERE project_id = ? AND status IN (?, ?))`,
		id, id, domain.AnalysisPending, domain.AnalysisRunning)
	if err != nil {
		return fmt.Errorf("delete project %d: %w", id, err)
	}
	if deleted, err := result.RowsAffected(); err != nil || deleted > 0 {
		return err
	}
	if _, err := s.GetProject(ctx, id); err != nil {
		return err
	}
	return domain.NewConflictError("the project has an analysis in progress; wait for it to finish")
}
