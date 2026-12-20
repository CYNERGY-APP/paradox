package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/CYNERGY-APP/paradox/backend/internal/conflict"
	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/extract"
	"github.com/CYNERGY-APP/paradox/backend/internal/ingest"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

// flakyExtractor fails every section of one file while failing is set, like a provider outage.
type flakyExtractor struct {
	extract.HeuristicExtractor
	path    string
	failing atomic.Bool
}

func (e *flakyExtractor) Extract(ctx context.Context, input extract.Input) ([]extract.Candidate, error) {
	if e.failing.Load() && input.DocumentPath == e.path {
		return nil, errors.New("provider unavailable")
	}
	return e.HeuristicExtractor.Extract(ctx, input)
}

func newRetryService(t *testing.T, extractor extract.Extractor) (*AnalysisService, *store.Store, domain.Project) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root, err := filepath.Abs(exampleDir)
	if err != nil {
		t.Fatal(err)
	}
	project, err := db.CreateProject(ctx, "example", root)
	if err != nil {
		t.Fatal(err)
	}
	service := NewAnalysisService(ctx, db, extractor, conflict.NewRuleDetector(), 2,
		ingest.Limits{MaxFileBytes: 1 << 20, MaxFiles: 100}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return service, db, project
}

func finishedAnalysis(t *testing.T, service *AnalysisService, id int64) domain.Analysis {
	t.Helper()
	service.Wait()
	analysis, err := service.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return analysis
}

func TestRetryReplacesFailedSections(t *testing.T) {
	ctx := context.Background()
	_, baseline := runAnalysis(t, conflict.NewRuleDetector())

	extractor := &flakyExtractor{path: "ORCHESTRATION.md"}
	extractor.failing.Store(true)
	service, db, project := newRetryService(t, extractor)
	started, err := service.Start(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	failed := finishedAnalysis(t, service, started.ID)
	if failed.Status != domain.AnalysisCompleted || failed.SectionsFailed == 0 {
		t.Fatalf("want a completed run with failed sections, got %+v", failed)
	}

	extractor.failing.Store(false)
	retried, err := service.Retry(ctx, failed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.Status != domain.AnalysisRunning || retried.SectionsDone != failed.SectionsDone-failed.SectionsFailed {
		t.Fatalf("retry should restart the failed chunks, got %+v", retried)
	}
	analysis := finishedAnalysis(t, service, failed.ID)
	if analysis.Status != domain.AnalysisCompleted || analysis.SectionsFailed != 0 ||
		analysis.SectionsDone != analysis.SectionsTotal {
		t.Fatalf("unexpected analysis after retry %+v", analysis)
	}
	if analysis.DirectivesTotal != baseline.DirectivesTotal || analysis.ConflictsTotal != baseline.ConflictsTotal {
		t.Fatalf("retry gave %d directives and %d conflicts, a clean run gives %d and %d",
			analysis.DirectivesTotal, analysis.ConflictsTotal, baseline.DirectivesTotal, baseline.ConflictsTotal)
	}
	directives, err := db.ListDirectives(ctx, analysis.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(directives) != analysis.DirectivesTotal {
		t.Fatalf("stored %d directives, counter says %d", len(directives), analysis.DirectivesTotal)
	}
	structure, err := db.LoadStructure(ctx, analysis.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range structure.Sections {
		if section.ExtractionError != "" {
			t.Fatalf("section %d still has error %q", section.ID, section.ExtractionError)
		}
	}
}

func TestRetryKeepsSectionsThatFailAgain(t *testing.T) {
	ctx := context.Background()
	extractor := &flakyExtractor{path: "ORCHESTRATION.md"}
	extractor.failing.Store(true)
	service, _, project := newRetryService(t, extractor)
	started, err := service.Start(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	failed := finishedAnalysis(t, service, started.ID)
	if _, err := service.Retry(ctx, failed.ID); err != nil {
		t.Fatal(err)
	}
	analysis := finishedAnalysis(t, service, failed.ID)
	if analysis.Status != domain.AnalysisCompleted || analysis.SectionsFailed != failed.SectionsFailed ||
		analysis.SectionsDone != analysis.SectionsTotal || analysis.DirectivesTotal != failed.DirectivesTotal ||
		analysis.ConflictsTotal != failed.ConflictsTotal {
		t.Fatalf("a retry that fails again should leave the counters as they were: before %+v, after %+v", failed, analysis)
	}
}

func TestRetryRejectsAnalysisWithoutFailures(t *testing.T) {
	service, analysis := runAnalysis(t, conflict.NewRuleDetector())
	_, err := service.Retry(context.Background(), analysis.ID)
	var conflictErr *domain.ConflictError
	if !errors.As(err, &conflictErr) {
		t.Fatalf("want a conflict error, got %v", err)
	}
}
