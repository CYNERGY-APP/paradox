package store

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const analysisColumns = `id, project_id, status, extractor, error, documents_total, sections_total,
	sections_done, sections_failed, directives_total, conflict_checks_total, conflict_checks_done,
	conflict_checks_failed, conflicts_total, created_at, finished_at`

func (s *Store) CreateAnalysis(ctx context.Context, projectID int64, extractor string) (domain.Analysis, error) {
	createdAt := time.Now().UTC()
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO analyses (project_id, status, extractor, created_at) VALUES (?, ?, ?, ?)`,
		projectID, domain.AnalysisPending, extractor, formatTime(createdAt))
	if err != nil {
		return domain.Analysis{}, fmt.Errorf("insert analysis: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Analysis{}, fmt.Errorf("read analysis id: %w", err)
	}
	return domain.Analysis{
		ID: id, ProjectID: projectID, Status: domain.AnalysisPending, Extractor: extractor, CreatedAt: createdAt,
	}, nil
}

// UpdateAnalysis writes the mutable status and progress fields.
func (s *Store) UpdateAnalysis(ctx context.Context, analysis domain.Analysis) error {
	var finishedAt sql.NullString
	if analysis.FinishedAt != nil {
		finishedAt = sql.NullString{String: formatTime(*analysis.FinishedAt), Valid: true}
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE analyses SET status = ?, error = ?, documents_total = ?, sections_total = ?, sections_done = ?,
			sections_failed = ?, directives_total = ?, conflict_checks_total = ?, conflict_checks_done = ?,
			conflict_checks_failed = ?, conflicts_total = ?, finished_at = ? WHERE id = ?`,
		analysis.Status, analysis.Error, analysis.DocumentsTotal, analysis.SectionsTotal, analysis.SectionsDone,
		analysis.SectionsFailed, analysis.DirectivesTotal, analysis.ConflictChecksTotal, analysis.ConflictChecksDone,
		analysis.ConflictChecksFailed, analysis.ConflictsTotal, finishedAt, analysis.ID)
	if err != nil {
		return fmt.Errorf("update analysis %d: %w", analysis.ID, err)
	}
	return nil
}

func (s *Store) GetAnalysis(ctx context.Context, id int64) (domain.Analysis, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+analysisColumns+` FROM analyses WHERE id = ?`, id)
	analysis, err := scanAnalysis(row)
	if err != nil {
		return domain.Analysis{}, notFoundOr(err, fmt.Sprintf("analysis %d", id))
	}
	return analysis, nil
}

func (s *Store) ListAnalyses(ctx context.Context, projectID int64) ([]domain.Analysis, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+analysisColumns+` FROM analyses WHERE project_id = ? ORDER BY id DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list analyses: %w", err)
	}
	defer rows.Close()
	analyses := []domain.Analysis{}
	for rows.Next() {
		analysis, err := scanAnalysis(rows)
		if err != nil {
			return nil, err
		}
		analyses = append(analyses, analysis)
	}
	return analyses, rows.Err()
}

// FailUnfinishedAnalyses marks runs left pending or running by a previous process as failed.
func (s *Store) FailUnfinishedAnalyses(ctx context.Context, reason string) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE analyses SET status = ?, error = ?, finished_at = ? WHERE status IN (?, ?)`,
		domain.AnalysisFailed, reason, formatTime(time.Now()), domain.AnalysisPending, domain.AnalysisRunning)
	if err != nil {
		return 0, fmt.Errorf("fail unfinished analyses: %w", err)
	}
	return result.RowsAffected()
}

func scanAnalysis(row rowScanner) (domain.Analysis, error) {
	var analysis domain.Analysis
	var createdAt string
	var finishedAt sql.NullString
	err := row.Scan(&analysis.ID, &analysis.ProjectID, &analysis.Status, &analysis.Extractor, &analysis.Error,
		&analysis.DocumentsTotal, &analysis.SectionsTotal, &analysis.SectionsDone, &analysis.SectionsFailed,
		&analysis.DirectivesTotal, &analysis.ConflictChecksTotal, &analysis.ConflictChecksDone,
		&analysis.ConflictChecksFailed, &analysis.ConflictsTotal, &createdAt, &finishedAt)
	if err != nil {
		return domain.Analysis{}, err
	}
	if analysis.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.Analysis{}, err
	}
	if finishedAt.Valid {
		parsed, err := parseTime(finishedAt.String)
		if err != nil {
			return domain.Analysis{}, err
		}
		analysis.FinishedAt = &parsed
	}
	return analysis, nil
}

// BeginRetry moves a finished analysis back to running so its failed sections can be extracted again.
// In one transaction it deletes the directives of every section that has an extraction error (their
// conflicts cascade), clears those errors, uncounts the sections' chunks and recounts the directives.
// retriedChunks is how many extraction chunks those sections have.
func (s *Store) BeginRetry(ctx context.Context, id int64, retriedChunks int) (domain.Analysis, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM directives WHERE section_id IN
				(SELECT id FROM sections WHERE analysis_id = ? AND extraction_error != '')`, id); err != nil {
			return fmt.Errorf("delete directives of failed sections: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE sections SET extraction_error = '' WHERE analysis_id = ? AND extraction_error != ''`, id); err != nil {
			return fmt.Errorf("clear section errors: %w", err)
		}
		result, err := tx.ExecContext(ctx,
			`UPDATE analyses SET status = ?, error = '', finished_at = NULL, sections_done = sections_done - ?,
				sections_failed = 0, directives_total = (SELECT COUNT(*) FROM directives WHERE analysis_id = ?)
			 WHERE id = ? AND status IN (?, ?, ?)`,
			domain.AnalysisRunning, retriedChunks, id, id,
			domain.AnalysisCompleted, domain.AnalysisFailed, domain.AnalysisStopped)
		if err != nil {
			return fmt.Errorf("restart analysis %d: %w", id, err)
		}
		if updated, err := result.RowsAffected(); err != nil || updated == 0 {
			return cmp.Or(err, domain.NewConflictError("the analysis is already running"))
		}
		return nil
	})
	if err != nil {
		return domain.Analysis{}, err
	}
	return s.GetAnalysis(ctx, id)
}

// DeleteConflicts removes every conflict of an analysis, before detection runs again.
func (s *Store) DeleteConflicts(ctx context.Context, analysisID int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM conflicts WHERE analysis_id = ?`, analysisID); err != nil {
		return fmt.Errorf("delete conflicts of analysis %d: %w", analysisID, err)
	}
	return nil
}

// DeleteAnalysis removes a finished analysis; foreign keys cascade to its documents and directives.
func (s *Store) DeleteAnalysis(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM analyses WHERE id = ? AND status IN (?, ?, ?)`,
		id, domain.AnalysisCompleted, domain.AnalysisFailed, domain.AnalysisStopped)
	if err != nil {
		return fmt.Errorf("delete analysis %d: %w", id, err)
	}
	if deleted, err := result.RowsAffected(); err != nil || deleted > 0 {
		return err
	}
	if _, err := s.GetAnalysis(ctx, id); err != nil {
		return err
	}
	return domain.NewConflictError("the analysis is still in progress; wait for it to finish")
}
