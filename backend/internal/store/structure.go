package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const (
	documentSummaryColumns = `id, analysis_id, path, kind, title, content_hash, line_count, metadata`
	sectionColumns         = `id, analysis_id, document_id, parent_id, heading, level, line_start, line_end, content, extraction_error`
	linkColumns            = `id, analysis_id, source_document_id, target_document_id, kind, line`
	externalColumns        = `id, analysis_id, source_document_id, target_key, target_name, target_kind, target_path, line`
)

// SaveStructure persists parsed documents, their sections and links in one transaction.
// The returned documents omit Content to keep the structure lightweight.
func (s *Store) SaveStructure(ctx context.Context, analysisID int64, parsed []domain.ParsedDocument) (domain.Structure, error) {
	var structure domain.Structure
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		documentIDs := make(map[string]int64, len(parsed))
		for _, parsedDocument := range parsed {
			document, sections, err := insertDocumentWithSections(ctx, tx, analysisID, parsedDocument)
			if err != nil {
				return err
			}
			documentIDs[document.Path] = document.ID
			structure.Documents = append(structure.Documents, document)
			structure.Sections = append(structure.Sections, sections...)
		}
		links, err := insertLinks(ctx, tx, analysisID, parsed, documentIDs)
		if err != nil {
			return err
		}
		structure.Links = links
		structure.External, err = insertExternalReferences(ctx, tx, analysisID, parsed, documentIDs)
		return err
	})
	if err != nil {
		return domain.Structure{}, fmt.Errorf("save structure for analysis %d: %w", analysisID, err)
	}
	return structure, nil
}

func insertDocumentWithSections(ctx context.Context, tx *sql.Tx, analysisID int64, parsed domain.ParsedDocument) (domain.Document, []domain.Section, error) {
	document := parsed.Document
	document.AnalysisID = analysisID
	metadata, err := json.Marshal(document.Metadata)
	if err != nil {
		return domain.Document{}, nil, fmt.Errorf("encode metadata for %s: %w", document.Path, err)
	}
	result, err := tx.ExecContext(ctx,
		`INSERT INTO documents (analysis_id, path, kind, title, content_hash, line_count, metadata, content)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		analysisID, document.Path, document.Kind, document.Title, document.ContentHash, document.LineCount,
		string(metadata), document.Content)
	if err != nil {
		return domain.Document{}, nil, fmt.Errorf("insert document %s: %w", document.Path, err)
	}
	if document.ID, err = result.LastInsertId(); err != nil {
		return domain.Document{}, nil, fmt.Errorf("read document id: %w", err)
	}
	document.Content = ""
	sections, err := insertSections(ctx, tx, document, parsed.Sections)
	return document, sections, err
}

func insertSections(ctx context.Context, tx *sql.Tx, document domain.Document, parsed []domain.ParsedSection) ([]domain.Section, error) {
	statement, err := tx.PrepareContext(ctx,
		`INSERT INTO sections (analysis_id, document_id, parent_id, heading, level, line_start, line_end, content)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, fmt.Errorf("prepare section insert: %w", err)
	}
	defer statement.Close()
	sections := make([]domain.Section, 0, len(parsed))
	for _, parsedSection := range parsed {
		section := parsedSection.Section
		section.AnalysisID = document.AnalysisID
		section.DocumentID = document.ID
		if parsedSection.ParentIndex >= 0 {
			parentID := sections[parsedSection.ParentIndex].ID
			section.ParentID = &parentID
		}
		result, err := statement.ExecContext(ctx, section.AnalysisID, section.DocumentID, section.ParentID,
			section.Heading, section.Level, section.LineStart, section.LineEnd, section.Content)
		if err != nil {
			return nil, fmt.Errorf("insert section %q of %s: %w", section.Heading, document.Path, err)
		}
		if section.ID, err = result.LastInsertId(); err != nil {
			return nil, fmt.Errorf("read section id: %w", err)
		}
		sections = append(sections, section)
	}
	return sections, nil
}

func insertLinks(ctx context.Context, tx *sql.Tx, analysisID int64, parsed []domain.ParsedDocument, documentIDs map[string]int64) ([]domain.DocumentLink, error) {
	statement, err := tx.PrepareContext(ctx,
		`INSERT INTO document_links (analysis_id, source_document_id, target_document_id, kind, line) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, fmt.Errorf("prepare link insert: %w", err)
	}
	defer statement.Close()
	links := []domain.DocumentLink{}
	for _, parsedDocument := range parsed {
		for _, parsedLink := range parsedDocument.Links {
			targetID, ok := documentIDs[parsedLink.TargetPath]
			if !ok {
				continue
			}
			link := domain.DocumentLink{
				AnalysisID:       analysisID,
				SourceDocumentID: documentIDs[parsedDocument.Document.Path],
				TargetDocumentID: targetID,
				Kind:             parsedLink.Kind,
				Line:             parsedLink.Line,
			}
			result, err := statement.ExecContext(ctx, link.AnalysisID, link.SourceDocumentID, link.TargetDocumentID, link.Kind, link.Line)
			if err != nil {
				return nil, fmt.Errorf("insert link %s -> %s: %w", parsedDocument.Document.Path, parsedLink.TargetPath, err)
			}
			if link.ID, err = result.LastInsertId(); err != nil {
				return nil, fmt.Errorf("read link id: %w", err)
			}
			links = append(links, link)
		}
	}
	return links, nil
}

func insertExternalReferences(ctx context.Context, tx *sql.Tx, analysisID int64, parsed []domain.ParsedDocument,
	documentIDs map[string]int64) ([]domain.ExternalReference, error) {
	statement, err := tx.PrepareContext(ctx,
		`INSERT INTO external_references (analysis_id, source_document_id, target_key, target_name, target_kind, target_path, line)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, fmt.Errorf("prepare external reference insert: %w", err)
	}
	defer statement.Close()
	references := []domain.ExternalReference{}
	for _, parsedDocument := range parsed {
		for _, external := range parsedDocument.External {
			reference := domain.ExternalReference{
				AnalysisID:       analysisID,
				SourceDocumentID: documentIDs[parsedDocument.Document.Path],
				Key:              external.Key,
				Name:             external.Name,
				Kind:             external.Kind,
				Path:             external.Path,
				Line:             external.Line,
			}
			result, err := statement.ExecContext(ctx, reference.AnalysisID, reference.SourceDocumentID, reference.Key,
				reference.Name, reference.Kind, reference.Path, reference.Line)
			if err != nil {
				return nil, fmt.Errorf("insert external reference %s -> %s: %w", parsedDocument.Document.Path, external.Path, err)
			}
			if reference.ID, err = result.LastInsertId(); err != nil {
				return nil, fmt.Errorf("read external reference id: %w", err)
			}
			references = append(references, reference)
		}
	}
	return references, nil
}

func (s *Store) SetSectionError(ctx context.Context, sectionID int64, message string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE sections SET extraction_error = ? WHERE id = ?`, message, sectionID); err != nil {
		return fmt.Errorf("set section %d error: %w", sectionID, err)
	}
	return nil
}

// LoadStructure returns the documents (without content), sections and links of an analysis.
func (s *Store) LoadStructure(ctx context.Context, analysisID int64) (domain.Structure, error) {
	documents, err := s.listDocuments(ctx, analysisID)
	if err != nil {
		return domain.Structure{}, err
	}
	sections, err := s.listSections(ctx, analysisID)
	if err != nil {
		return domain.Structure{}, err
	}
	links, err := s.listLinks(ctx, analysisID)
	if err != nil {
		return domain.Structure{}, err
	}
	external, err := s.listExternalReferences(ctx, analysisID)
	if err != nil {
		return domain.Structure{}, err
	}
	return domain.Structure{Documents: documents, Sections: sections, Links: links, External: external}, nil
}

// GetDocument returns one document including its full content.
func (s *Store) GetDocument(ctx context.Context, id int64) (domain.Document, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+documentSummaryColumns+`, content FROM documents WHERE id = ?`, id)
	var content string
	document, err := scanDocument(row, &content)
	if err != nil {
		return domain.Document{}, notFoundOr(err, fmt.Sprintf("document %d", id))
	}
	document.Content = content
	return document, nil
}

func (s *Store) listDocuments(ctx context.Context, analysisID int64) ([]domain.Document, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+documentSummaryColumns+` FROM documents WHERE analysis_id = ? ORDER BY path`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	documents := []domain.Document{}
	for rows.Next() {
		document, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		documents = append(documents, document)
	}
	return documents, rows.Err()
}

func scanDocument(row rowScanner, extra ...any) (domain.Document, error) {
	var document domain.Document
	var metadata string
	destinations := append([]any{&document.ID, &document.AnalysisID, &document.Path, &document.Kind, &document.Title,
		&document.ContentHash, &document.LineCount, &metadata}, extra...)
	if err := row.Scan(destinations...); err != nil {
		return domain.Document{}, err
	}
	if err := json.Unmarshal([]byte(metadata), &document.Metadata); err != nil {
		return domain.Document{}, fmt.Errorf("decode metadata of document %d: %w", document.ID, err)
	}
	return document, nil
}

func (s *Store) listSections(ctx context.Context, analysisID int64) ([]domain.Section, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+sectionColumns+` FROM sections WHERE analysis_id = ? ORDER BY id`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("list sections: %w", err)
	}
	defer rows.Close()
	sections := []domain.Section{}
	for rows.Next() {
		var section domain.Section
		var parentID sql.NullInt64
		if err := rows.Scan(&section.ID, &section.AnalysisID, &section.DocumentID, &parentID, &section.Heading,
			&section.Level, &section.LineStart, &section.LineEnd, &section.Content, &section.ExtractionError); err != nil {
			return nil, fmt.Errorf("scan section: %w", err)
		}
		if parentID.Valid {
			section.ParentID = &parentID.Int64
		}
		sections = append(sections, section)
	}
	return sections, rows.Err()
}

func (s *Store) listLinks(ctx context.Context, analysisID int64) ([]domain.DocumentLink, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+linkColumns+` FROM document_links WHERE analysis_id = ? ORDER BY id`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()
	links := []domain.DocumentLink{}
	for rows.Next() {
		var link domain.DocumentLink
		if err := rows.Scan(&link.ID, &link.AnalysisID, &link.SourceDocumentID, &link.TargetDocumentID, &link.Kind, &link.Line); err != nil {
			return nil, fmt.Errorf("scan link: %w", err)
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func (s *Store) listExternalReferences(ctx context.Context, analysisID int64) ([]domain.ExternalReference, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+externalColumns+` FROM external_references WHERE analysis_id = ? ORDER BY id`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("list external references: %w", err)
	}
	defer rows.Close()
	references := []domain.ExternalReference{}
	for rows.Next() {
		var reference domain.ExternalReference
		if err := rows.Scan(&reference.ID, &reference.AnalysisID, &reference.SourceDocumentID, &reference.Key,
			&reference.Name, &reference.Kind, &reference.Path, &reference.Line); err != nil {
			return nil, fmt.Errorf("scan external reference: %w", err)
		}
		references = append(references, reference)
	}
	return references, rows.Err()
}
