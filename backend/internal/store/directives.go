package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// InsertDirectives stores directives in one transaction and returns them with IDs set.
func (s *Store) InsertDirectives(ctx context.Context, directives []domain.Directive) ([]domain.Directive, error) {
	saved := make([]domain.Directive, 0, len(directives))
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		statement, err := tx.PrepareContext(ctx,
			`INSERT INTO directives (analysis_id, document_id, section_id, line_start, line_end, quote, quote_verified,
				actor, modality, action, conditions, exceptions, temporal, scope, priority, confidence)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare directive insert: %w", err)
		}
		defer statement.Close()
		for _, directive := range directives {
			encoded, err := encodeDirectiveLists(directive)
			if err != nil {
				return err
			}
			result, err := statement.ExecContext(ctx, directive.AnalysisID, directive.DocumentID, directive.SectionID,
				directive.LineStart, directive.LineEnd, directive.Quote, directive.QuoteVerified, directive.Actor,
				directive.Modality, directive.Action, encoded[0], encoded[1], encoded[2], directive.Scope,
				directive.Priority, directive.Confidence)
			if err != nil {
				return fmt.Errorf("insert directive %q: %w", directive.Action, err)
			}
			if directive.ID, err = result.LastInsertId(); err != nil {
				return fmt.Errorf("read directive id: %w", err)
			}
			saved = append(saved, directive)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// ListDirectives returns every directive of an analysis with its document path.
func (s *Store) ListDirectives(ctx context.Context, analysisID int64) ([]domain.Directive, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT d.id, d.analysis_id, d.document_id, doc.path, d.section_id, d.line_start, d.line_end, d.quote,
			d.quote_verified, d.actor, d.modality, d.action, d.conditions, d.exceptions, d.temporal, d.scope,
			d.priority, d.confidence
		 FROM directives d JOIN documents doc ON doc.id = d.document_id
		 WHERE d.analysis_id = ? ORDER BY doc.path, d.line_start, d.id`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("list directives: %w", err)
	}
	defer rows.Close()
	directives := []domain.Directive{}
	for rows.Next() {
		directive, err := scanDirective(rows)
		if err != nil {
			return nil, err
		}
		directives = append(directives, directive)
	}
	return directives, rows.Err()
}

func scanDirective(row rowScanner) (domain.Directive, error) {
	var directive domain.Directive
	var conditions, exceptions, temporal string
	err := row.Scan(&directive.ID, &directive.AnalysisID, &directive.DocumentID, &directive.DocumentPath,
		&directive.SectionID, &directive.LineStart, &directive.LineEnd, &directive.Quote, &directive.QuoteVerified,
		&directive.Actor, &directive.Modality, &directive.Action, &conditions, &exceptions, &temporal,
		&directive.Scope, &directive.Priority, &directive.Confidence)
	if err != nil {
		return domain.Directive{}, fmt.Errorf("scan directive: %w", err)
	}
	decoders := []struct {
		raw    string
		target any
	}{{conditions, &directive.Conditions}, {exceptions, &directive.Exceptions}, {temporal, &directive.Temporal}}
	for _, decoder := range decoders {
		if err := json.Unmarshal([]byte(decoder.raw), decoder.target); err != nil {
			return domain.Directive{}, fmt.Errorf("decode directive %d lists: %w", directive.ID, err)
		}
	}
	return directive, nil
}

func encodeDirectiveLists(directive domain.Directive) ([3]string, error) {
	var encoded [3]string
	values := []any{
		emptyIfNil(directive.Conditions), emptyIfNil(directive.Exceptions), emptyIfNil(directive.Temporal),
	}
	for i, value := range values {
		raw, err := json.Marshal(value)
		if err != nil {
			return encoded, fmt.Errorf("encode directive lists: %w", err)
		}
		encoded[i] = string(raw)
	}
	return encoded, nil
}

func emptyIfNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
