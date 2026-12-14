package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/conflict"
	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/extract"
	"github.com/CYNERGY-APP/paradox/backend/internal/graph"
	"github.com/CYNERGY-APP/paradox/backend/internal/ingest"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

const (
	// maxChunkLines bounds how much text goes into one extraction call.
	maxChunkLines = 200
	finishTimeout = 10 * time.Second
)

// errStopped is the cancellation cause when a user stops an analysis.
var errStopped = errors.New("stopped by user")

// AnalysisService runs ingestion, extraction and conflict detection in the background and serves the results.
type AnalysisService struct {
	store     *store.Store
	extractor extract.Extractor
	detector  conflict.Detector
	// checkWorkers is how many conflict checks run at the same time.
	checkWorkers int
	limits       ingest.Limits
	logger       *slog.Logger
	baseCtx      context.Context
	running      sync.WaitGroup
	mu           sync.Mutex
	cancels      map[int64]context.CancelCauseFunc
}

// NewAnalysisService creates the service. Cancelling baseCtx interrupts running analyses.
func NewAnalysisService(baseCtx context.Context, store *store.Store, extractor extract.Extractor,
	detector conflict.Detector, checkWorkers int, limits ingest.Limits, logger *slog.Logger) *AnalysisService {
	return &AnalysisService{store: store, extractor: extractor, detector: detector, checkWorkers: max(checkWorkers, 1),
		limits: limits, logger: logger, baseCtx: baseCtx, cancels: make(map[int64]context.CancelCauseFunc)}
}

// extractionJob is one chunk of a section sent to the extractor.
type extractionJob struct {
	document    domain.Document
	section     domain.Section
	headingPath []string
	firstLine   int
	lines       []string
}

// Start creates an analysis for the project and runs it in the background.
func (s *AnalysisService) Start(ctx context.Context, projectID int64) (domain.Analysis, error) {
	project, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return domain.Analysis{}, err
	}
	analysis, err := s.store.CreateAnalysis(ctx, projectID, s.extractor.Name())
	if err != nil {
		return domain.Analysis{}, err
	}
	runCtx, cancel := context.WithCancelCause(s.baseCtx)
	s.mu.Lock()
	s.cancels[analysis.ID] = cancel
	s.mu.Unlock()
	s.running.Add(1)
	go s.run(runCtx, analysis, project)
	return analysis, nil
}

// Cancel stops a pending or running analysis. Sections extracted so far are kept.
func (s *AnalysisService) Cancel(ctx context.Context, id int64) error {
	if _, err := s.store.GetAnalysis(ctx, id); err != nil {
		return err
	}
	s.mu.Lock()
	cancel, ok := s.cancels[id]
	s.mu.Unlock()
	if !ok {
		return domain.NewConflictError("the analysis has already finished")
	}
	cancel(errStopped)
	return nil
}

// Wait blocks until all background analyses have stopped.
func (s *AnalysisService) Wait() {
	s.running.Wait()
}

func (s *AnalysisService) Get(ctx context.Context, id int64) (domain.Analysis, error) {
	return s.store.GetAnalysis(ctx, id)
}

// Delete removes a finished analysis and everything extracted by it.
func (s *AnalysisService) Delete(ctx context.Context, id int64) error {
	return s.store.DeleteAnalysis(ctx, id)
}

func (s *AnalysisService) List(ctx context.Context, projectID int64) ([]domain.Analysis, error) {
	if _, err := s.store.GetProject(ctx, projectID); err != nil {
		return nil, err
	}
	return s.store.ListAnalyses(ctx, projectID)
}

func (s *AnalysisService) Graph(ctx context.Context, analysisID int64, view graph.View) (graph.Elements, error) {
	if _, err := s.store.GetAnalysis(ctx, analysisID); err != nil {
		return graph.Elements{}, err
	}
	structure, err := s.store.LoadStructure(ctx, analysisID)
	if err != nil {
		return graph.Elements{}, err
	}
	directives, err := s.store.ListDirectives(ctx, analysisID)
	if err != nil {
		return graph.Elements{}, err
	}
	return graph.Build(view, graph.Input{Structure: structure, Directives: directives}), nil
}

func (s *AnalysisService) Directives(ctx context.Context, analysisID int64) ([]domain.Directive, error) {
	if _, err := s.store.GetAnalysis(ctx, analysisID); err != nil {
		return nil, err
	}
	return s.store.ListDirectives(ctx, analysisID)
}

// Conflicts returns the conflicts of an analysis with both directives attached.
func (s *AnalysisService) Conflicts(ctx context.Context, analysisID int64) ([]domain.Conflict, error) {
	if _, err := s.store.GetAnalysis(ctx, analysisID); err != nil {
		return nil, err
	}
	conflicts, err := s.store.ListConflicts(ctx, analysisID)
	if err != nil {
		return nil, err
	}
	directives, err := s.store.ListDirectives(ctx, analysisID)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*domain.Directive, len(directives))
	for i := range directives {
		byID[directives[i].ID] = &directives[i]
	}
	for i := range conflicts {
		conflicts[i].First = byID[conflicts[i].FirstDirectiveID]
		conflicts[i].Second = byID[conflicts[i].SecondDirectiveID]
	}
	return conflicts, nil
}

func (s *AnalysisService) Document(ctx context.Context, documentID int64) (domain.Document, error) {
	return s.store.GetDocument(ctx, documentID)
}

func (s *AnalysisService) run(ctx context.Context, analysis domain.Analysis, project domain.Project) {
	defer s.running.Done()
	defer func() {
		s.mu.Lock()
		cancel := s.cancels[analysis.ID]
		delete(s.cancels, analysis.ID)
		s.mu.Unlock()
		cancel(nil)
	}()
	logger := s.logger.With("analysis_id", analysis.ID, "project_id", project.ID)
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Error("analysis panicked", "panic", recovered, "stack", string(debug.Stack()))
			s.finish(&analysis, fmt.Errorf("internal error: %v", recovered), logger)
		}
	}()
	err := s.execute(ctx, &analysis, project, logger)
	if err != nil && errors.Is(context.Cause(ctx), errStopped) {
		err = errStopped
	}
	s.finish(&analysis, err, logger)
}

func (s *AnalysisService) execute(ctx context.Context, analysis *domain.Analysis, project domain.Project, logger *slog.Logger) error {
	analysis.Status = domain.AnalysisRunning
	if err := s.store.UpdateAnalysis(ctx, *analysis); err != nil {
		return err
	}
	parsed, err := ingest.Scan(project.RootPath, s.limits)
	if err != nil {
		return err
	}
	structure, err := s.store.SaveStructure(ctx, analysis.ID, parsed)
	if err != nil {
		return err
	}
	jobs := extractionJobs(structure)
	analysis.DocumentsTotal = len(structure.Documents)
	analysis.SectionsTotal = len(jobs)
	if err := s.store.UpdateAnalysis(ctx, *analysis); err != nil {
		return err
	}
	vocabulary := extract.NewVocabulary()
	var firstFailure error
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("analysis interrupted: %w", err)
		}
		saved, err := s.extractJob(ctx, analysis.ID, job, vocabulary.Snapshot())
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("analysis interrupted: %w", ctx.Err())
			}
			analysis.SectionsFailed++
			firstFailure = cmp.Or(firstFailure, err)
			logger.Warn("section extraction failed", "document", job.document.Path, "line", job.firstLine, "error", err)
			if err := s.store.SetSectionError(ctx, job.section.ID, err.Error()); err != nil {
				return err
			}
		} else {
			vocabulary.Add(saved)
			analysis.DirectivesTotal += len(saved)
		}
		analysis.SectionsDone++
		if err := s.store.UpdateAnalysis(ctx, *analysis); err != nil {
			return err
		}
	}
	if analysis.SectionsTotal > 0 && analysis.SectionsFailed == analysis.SectionsTotal {
		return fmt.Errorf("extraction failed for every section, first error: %w", firstFailure)
	}
	return s.detectConflicts(ctx, analysis, structure, logger)
}

func (s *AnalysisService) extractJob(ctx context.Context, analysisID int64, job extractionJob, vocabulary extract.VocabularySnapshot) ([]domain.Directive, error) {
	input := extract.Input{
		DocumentPath: job.document.Path,
		DocumentKind: job.document.Kind,
		HeadingPath:  job.headingPath,
		FirstLine:    job.firstLine,
		Lines:        job.lines,
		Vocabulary:   vocabulary,
	}
	candidates, err := s.extractor.Extract(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("extract %s:%d: %w", job.document.Path, job.firstLine, err)
	}
	directives := extract.Normalize(input, candidates)
	if len(directives) == 0 {
		return directives, nil
	}
	for i := range directives {
		directives[i].AnalysisID = analysisID
		directives[i].DocumentID = job.document.ID
		directives[i].DocumentPath = job.document.Path
		directives[i].SectionID = job.section.ID
	}
	return s.store.InsertDirectives(ctx, directives)
}

// finish records the final status with a fresh context so it survives shutdown cancellation.
func (s *AnalysisService) finish(analysis *domain.Analysis, runErr error, logger *slog.Logger) {
	finishedAt := time.Now().UTC()
	analysis.FinishedAt = &finishedAt
	analysis.Status = domain.AnalysisCompleted
	switch {
	case errors.Is(runErr, errStopped):
		analysis.Status = domain.AnalysisStopped
		logger.Info("analysis stopped", "sections_done", analysis.SectionsDone, "sections", analysis.SectionsTotal)
	case runErr != nil:
		analysis.Status = domain.AnalysisFailed
		analysis.Error = runErr.Error()
		logger.Error("analysis failed", "error", runErr)
	default:
		logger.Info("analysis completed", "documents", analysis.DocumentsTotal, "sections", analysis.SectionsTotal,
			"failed_sections", analysis.SectionsFailed, "directives", analysis.DirectivesTotal)
	}
	ctx, cancel := context.WithTimeout(context.Background(), finishTimeout)
	defer cancel()
	if err := s.store.UpdateAnalysis(ctx, *analysis); err != nil {
		logger.Error("persist final analysis status", "error", err)
	}
}

// extractionJobs returns one job per chunk of every section that has text beyond its heading.
func extractionJobs(structure domain.Structure) []extractionJob {
	documents := make(map[int64]domain.Document, len(structure.Documents))
	for _, document := range structure.Documents {
		documents[document.ID] = document
	}
	sections := make(map[int64]domain.Section, len(structure.Sections))
	for _, section := range structure.Sections {
		sections[section.ID] = section
	}
	var jobs []extractionJob
	for _, section := range structure.Sections {
		lines := strings.Split(section.Content, "\n")
		if !hasBody(section, lines) {
			continue
		}
		headingPath := headingPath(section, sections)
		for offset := 0; offset < len(lines); offset += maxChunkLines {
			end := min(offset+maxChunkLines, len(lines))
			jobs = append(jobs, extractionJob{
				document:    documents[section.DocumentID],
				section:     section,
				headingPath: headingPath,
				firstLine:   section.LineStart + offset,
				lines:       lines[offset:end],
			})
		}
	}
	return jobs
}

func hasBody(section domain.Section, lines []string) bool {
	body := lines
	if section.Level > 0 && len(body) > 0 {
		body = body[1:]
	}
	for _, line := range body {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
}

func headingPath(section domain.Section, sections map[int64]domain.Section) []string {
	path := []string{section.Heading}
	for current := section; current.ParentID != nil; {
		parent, ok := sections[*current.ParentID]
		if !ok {
			break
		}
		path = append([]string{parent.Heading}, path...)
		current = parent
	}
	return path
}
