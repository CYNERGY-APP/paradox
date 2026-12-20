package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// projectSelect joins the optional repository row, so one query returns local and Git projects.
const projectSelect = `SELECT p.id, p.name, p.root_path, p.created_at,
	r.url, r.requested_branch, r.branch, r.commit_sha, r.username, r.token_encrypted != '', r.synced_at
	FROM projects p LEFT JOIN project_repositories r ON r.project_id = p.id`

func (s *Store) CreateProject(ctx context.Context, name, rootPath string) (domain.Project, error) {
	var project domain.Project
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		project, err = insertProject(ctx, tx, name, rootPath)
		return err
	})
	return project, err
}

// CreateGitProject stores a project and the repository it was cloned from in one transaction.
func (s *Store) CreateGitProject(ctx context.Context, name, rootPath string, repo domain.Repository,
	credentials domain.RepositoryCredentials) (domain.Project, error) {
	var project domain.Project
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		if project, err = insertProject(ctx, tx, name, rootPath); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO project_repositories (project_id, url, requested_branch, branch, commit_sha, username,
			   token_encrypted, synced_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			project.ID, repo.URL, repo.RequestedBranch, repo.Branch, repo.Commit, credentials.Username,
			credentials.TokenEncrypted, formatTime(repo.SyncedAt))
		if err != nil {
			return fmt.Errorf("insert repository for project %d: %w", project.ID, err)
		}
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return s.GetProject(ctx, project.ID)
}

// UpdateRepositorySync records a fresh clone. Credentials are replaced only when credentials is not nil.
func (s *Store) UpdateRepositorySync(ctx context.Context, projectID int64, branch, commit string, syncedAt time.Time,
	credentials *domain.RepositoryCredentials) (domain.Project, error) {
	query := `UPDATE project_repositories SET branch = ?, commit_sha = ?, synced_at = ? WHERE project_id = ?`
	args := []any{branch, commit, formatTime(syncedAt), projectID}
	if credentials != nil {
		query = `UPDATE project_repositories SET branch = ?, commit_sha = ?, synced_at = ?, username = ?, token_encrypted = ?
			WHERE project_id = ?`
		args = []any{branch, commit, formatTime(syncedAt), credentials.Username, credentials.TokenEncrypted, projectID}
	}
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return domain.Project{}, fmt.Errorf("update repository for project %d: %w", projectID, err)
	}
	return s.GetProject(ctx, projectID)
}

// GetRepositoryCredentials returns the stored username and encrypted token of a Git project.
func (s *Store) GetRepositoryCredentials(ctx context.Context, projectID int64) (domain.RepositoryCredentials, error) {
	var credentials domain.RepositoryCredentials
	err := s.db.QueryRowContext(ctx,
		`SELECT username, token_encrypted FROM project_repositories WHERE project_id = ?`, projectID).
		Scan(&credentials.Username, &credentials.TokenEncrypted)
	if err != nil {
		return domain.RepositoryCredentials{}, notFoundOr(err, fmt.Sprintf("repository of project %d", projectID))
	}
	return credentials, nil
}

// HasActiveAnalysis reports whether the project has a pending or running analysis.
func (s *Store) HasActiveAnalysis(ctx context.Context, projectID int64) (bool, error) {
	var active bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM analyses WHERE project_id = ? AND status IN (?, ?))`,
		projectID, domain.AnalysisPending, domain.AnalysisRunning).Scan(&active)
	if err != nil {
		return false, fmt.Errorf("check active analyses of project %d: %w", projectID, err)
	}
	return active, nil
}

func (s *Store) GetProject(ctx context.Context, id int64) (domain.Project, error) {
	row := s.db.QueryRowContext(ctx, projectSelect+` WHERE p.id = ?`, id)
	project, err := scanProject(row)
	if err != nil {
		return domain.Project{}, notFoundOr(err, fmt.Sprintf("project %d", id))
	}
	return project, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]domain.Project, error) {
	rows, err := s.db.QueryContext(ctx, projectSelect+` ORDER BY p.created_at DESC`)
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

func insertProject(ctx context.Context, tx *sql.Tx, name, rootPath string) (domain.Project, error) {
	createdAt := time.Now().UTC()
	result, err := tx.ExecContext(ctx,
		`INSERT INTO projects (name, root_path, created_at) VALUES (?, ?, ?)`,
		name, rootPath, formatTime(createdAt))
	if err != nil {
		return domain.Project{}, fmt.Errorf("insert project: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Project{}, fmt.Errorf("read project id: %w", err)
	}
	return domain.Project{ID: id, Name: name, RootPath: rootPath, CreatedAt: createdAt, Source: domain.SourceLocal}, nil
}

func scanProject(row rowScanner) (domain.Project, error) {
	var project domain.Project
	var createdAt string
	var url, requestedBranch, branch, commit, username, syncedAt sql.NullString
	var hasCredentials sql.NullBool
	err := row.Scan(&project.ID, &project.Name, &project.RootPath, &createdAt,
		&url, &requestedBranch, &branch, &commit, &username, &hasCredentials, &syncedAt)
	if err != nil {
		return domain.Project{}, err
	}
	parsed, err := parseTime(createdAt)
	if err != nil {
		return domain.Project{}, err
	}
	project.CreatedAt = parsed
	project.Source = domain.SourceLocal
	if !url.Valid {
		return project, nil
	}
	synced, err := parseTime(syncedAt.String)
	if err != nil {
		return domain.Project{}, err
	}
	project.Source = domain.SourceGit
	project.Repository = &domain.Repository{
		URL:             url.String,
		RequestedBranch: requestedBranch.String,
		Branch:          branch.String,
		Commit:          commit.String,
		Username:        username.String,
		HasCredentials:  hasCredentials.Bool,
		SyncedAt:        synced,
	}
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
