package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// InsertConflicts stores conflicts in one transaction. A pair already stored with the same kind
// is skipped, so the returned count is the number of new rows.
func (s *Store) InsertConflicts(ctx context.Context, conflicts []domain.Conflict) (int, error) {
	inserted := 0
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		statement, err := tx.PrepareContext(ctx,
			`INSERT OR IGNORE INTO conflicts (analysis_id, first_directive_id, second_directive_id, kind, verdict,
				explanation, resolution, confidence, detector)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare conflict insert: %w", err)
		}
		defer statement.Close()
		for _, conflict := range conflicts {
			result, err := statement.ExecContext(ctx, conflict.AnalysisID, conflict.FirstDirectiveID,
				conflict.SecondDirectiveID, conflict.Kind, conflict.Verdict, conflict.Explanation, conflict.Resolution,
				conflict.Confidence, conflict.Detector)
			if err != nil {
				return fmt.Errorf("insert conflict %d-%d: %w", conflict.FirstDirectiveID, conflict.SecondDirectiveID, err)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("read inserted conflict count: %w", err)
			}
			inserted += int(affected)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return inserted, nil
}

// ListConflicts returns the conflicts of an analysis, definite ones first.
func (s *Store) ListConflicts(ctx context.Context, analysisID int64) ([]domain.Conflict, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, analysis_id, first_directive_id, second_directive_id, kind, verdict, explanation, resolution,
			confidence, detector
		 FROM conflicts WHERE analysis_id = ?
		 ORDER BY verdict = 'possible', confidence DESC, id`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("list conflicts: %w", err)
	}
	defer rows.Close()
	conflicts := []domain.Conflict{}
	for rows.Next() {
		var conflict domain.Conflict
		if err := rows.Scan(&conflict.ID, &conflict.AnalysisID, &conflict.FirstDirectiveID, &conflict.SecondDirectiveID,
			&conflict.Kind, &conflict.Verdict, &conflict.Explanation, &conflict.Resolution, &conflict.Confidence,
			&conflict.Detector); err != nil {
			return nil, fmt.Errorf("scan conflict: %w", err)
		}
		conflicts = append(conflicts, conflict)
	}
	return conflicts, rows.Err()
}
