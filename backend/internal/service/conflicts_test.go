package service

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/conflict"
	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/extract"
	"github.com/CYNERGY-APP/paradox/backend/internal/ingest"
	"github.com/CYNERGY-APP/paradox/backend/internal/llm"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

const exampleDir = "../../../examples/simple-agent"

// countingProvider answers every judge call with no conflicts and counts the calls.
type countingProvider struct{ calls atomic.Int64 }

func (p *countingProvider) Name() string { return "fake:judge" }

func (p *countingProvider) GenerateJSON(context.Context, llm.Request) ([]byte, error) {
	p.calls.Add(1)
	return []byte(`{"conflicts": []}`), nil
}

func runAnalysis(t *testing.T, detector conflict.Detector) (*AnalysisService, domain.Analysis) {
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
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := NewAnalysisService(ctx, db, extract.NewHeuristicExtractor(), detector, 3,
		ingest.Limits{MaxFileBytes: 1 << 20, MaxFiles: 100}, logger)
	started, err := service.Start(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	service.Wait()
	analysis, err := service.Get(ctx, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if analysis.Status != domain.AnalysisCompleted {
		t.Fatalf("analysis ended %s: %s", analysis.Status, analysis.Error)
	}
	return service, analysis
}

func TestAnalysisRunsRuleDetection(t *testing.T) {
	service, analysis := runAnalysis(t, conflict.NewRuleDetector())
	if analysis.ConflictChecksTotal != 1 || analysis.ConflictChecksDone != 1 || analysis.ConflictChecksFailed != 0 {
		t.Fatalf("unexpected check counters %+v", analysis)
	}
	conflicts, err := service.Conflicts(context.Background(), analysis.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != analysis.ConflictsTotal {
		t.Fatalf("stored %d conflicts, counter says %d", len(conflicts), analysis.ConflictsTotal)
	}
	for _, c := range conflicts {
		if c.First == nil || c.Second == nil || c.First.DocumentID == c.Second.DocumentID {
			t.Fatalf("conflict %d must join directives from two documents", c.ID)
		}
	}
}

func TestAnalysisJudgesEveryDocumentPair(t *testing.T) {
	provider := &countingProvider{}
	_, analysis := runAnalysis(t, conflict.NewLLMJudge(provider))
	if analysis.ConflictChecksTotal == 0 || analysis.ConflictChecksDone != analysis.ConflictChecksTotal {
		t.Fatalf("unexpected check counters %+v", analysis)
	}
	if got := provider.calls.Load(); got != int64(analysis.ConflictChecksTotal) {
		t.Fatalf("judge called %d times for %d checks", got, analysis.ConflictChecksTotal)
	}
}

func TestStopDuringDetection(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root, _ := filepath.Abs(exampleDir)
	project, err := db.CreateProject(ctx, "example", root)
	if err != nil {
		t.Fatal(err)
	}
	blocking := &blockingProvider{entered: make(chan struct{}, 64)}
	service := NewAnalysisService(ctx, db, extract.NewHeuristicExtractor(), conflict.NewLLMJudge(blocking), 2,
		ingest.Limits{MaxFileBytes: 1 << 20, MaxFiles: 100}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	started, err := service.Start(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocking.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("detection never started")
	}
	if err := service.Cancel(ctx, started.ID); err != nil {
		t.Fatal(err)
	}
	service.Wait()
	analysis, err := service.Get(ctx, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if analysis.Status != domain.AnalysisStopped {
		t.Fatalf("want stopped, got %s (%s)", analysis.Status, analysis.Error)
	}
}

// blockingProvider waits until the request is cancelled, like a slow model call.
type blockingProvider struct{ entered chan struct{} }

func (p *blockingProvider) Name() string { return "fake:blocking" }

func (p *blockingProvider) GenerateJSON(ctx context.Context, _ llm.Request) ([]byte, error) {
	p.entered <- struct{}{}
	<-ctx.Done()
	return nil, ctx.Err()
}
