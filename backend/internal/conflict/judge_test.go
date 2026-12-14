package conflict

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/llm"
)

type fakeProvider struct {
	answer   string
	requests []llm.Request
}

func (p *fakeProvider) Name() string { return "fake:model" }

func (p *fakeProvider) GenerateJSON(_ context.Context, request llm.Request) ([]byte, error) {
	p.requests = append(p.requests, request)
	return []byte(p.answer), nil
}

func manyDirectives(documentID int64, count int, startID int64) []domain.Directive {
	directives := make([]domain.Directive, count)
	for i := range directives {
		directives[i] = directive(startID+int64(i), documentID, domain.ModalityMust, fmt.Sprintf("action_%d", i))
	}
	return directives
}

func TestJudgePlanCoversEveryDocumentPair(t *testing.T) {
	var directives []domain.Directive
	directives = append(directives, manyDirectives(1, 2, 100)...)
	directives = append(directives, manyDirectives(2, maxJudgeDirectives+1, 200)...) // split into 2 chunks
	directives = append(directives, manyDirectives(3, 1, 900)...)
	directives[0].Priority = "highest priority"

	jobs := NewLLMJudge(&fakeProvider{}).Plan(Input{Directives: directives})
	// A-B: 1x2 chunks, A-C: 1x1, B-C: 2x1.
	if len(jobs) != 5 {
		t.Fatalf("got %d jobs, want 5", len(jobs))
	}
	pairs := map[int64]int{}
	for _, job := range jobs {
		pairs[job.First[0].DocumentID*10+job.Second[0].DocumentID] += len(job.First) * len(job.Second)
		for _, reference := range job.Context {
			if reference.DocumentID == job.First[0].DocumentID || reference.DocumentID == job.Second[0].DocumentID {
				t.Fatalf("job %q repeats its own directive as context", job.Label)
			}
		}
	}
	want := map[int64]int{12: 2 * (maxJudgeDirectives + 1), 13: 2, 23: maxJudgeDirectives + 1}
	for pair, count := range want {
		if pairs[pair] != count {
			t.Fatalf("document pair %d: %d directive pairs covered, want %d", pair, pairs[pair], count)
		}
	}
}

func TestJudgeMapsLabelsToDirectives(t *testing.T) {
	a := directive(10, 1, domain.ModalityMust, "preserve_artifacts")
	a.Quote = "Preserve all execution artifacts."
	b := directive(20, 2, domain.ModalityMust, "delete_scan_directory")
	b.Quote = "Delete the scan directory after the engagement completes."
	answer, err := json.Marshal(map[string]any{"conflicts": []map[string]any{
		{"first": "A1", "second": "B1", "kind": "incompatible_actions", "verdict": "conflict",
			"explanation": "Deleting the directory destroys artifacts.", "resolution": "", "confidence": 0.9},
		{"first": "A7", "second": "B1", "kind": "incompatible_actions", "verdict": "conflict",
			"explanation": "unknown label", "resolution": "", "confidence": 0.9},
		{"first": "B1", "second": "A1", "kind": "made_up", "verdict": "conflict",
			"explanation": "unknown kind", "resolution": "", "confidence": 0.9},
	}})
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeProvider{answer: string(answer)}
	judge := NewLLMJudge(provider)
	jobs := judge.Plan(Input{Directives: []domain.Directive{a, b}})
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	findings, err := judge.Check(context.Background(), jobs[0])
	if err != nil {
		t.Fatal(err)
	}
	conflicts := Normalize(jobs[0], findings)
	if len(conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1: %+v", len(conflicts), conflicts)
	}
	got := conflicts[0]
	if got.FirstDirectiveID != 10 || got.SecondDirectiveID != 20 || got.Kind != domain.ConflictIncompatibleActions {
		t.Fatalf("unexpected conflict %+v", got)
	}
	prompt := provider.requests[0].User
	for _, want := range []string{"[A1]", "[B1]", a.Quote, b.Quote} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt is missing %q", want)
		}
	}
}

func TestNormalizeRejectsSameDocumentAndDuplicates(t *testing.T) {
	a := directive(1, 1, domain.ModalityMust, "x")
	b := directive(2, 1, domain.ModalityMustNot, "x")
	c := directive(3, 2, domain.ModalityMustNot, "x")
	job := Job{First: []domain.Directive{a, b, c}}
	findings := []Finding{
		{FirstID: 1, SecondID: 2, Kind: domain.ConflictOpposingModality, Verdict: domain.VerdictConflict},
		{FirstID: 3, SecondID: 1, Kind: domain.ConflictOpposingModality, Verdict: domain.VerdictConflict, Confidence: 2},
		{FirstID: 1, SecondID: 3, Kind: domain.ConflictOpposingModality, Verdict: domain.VerdictConflict},
	}
	conflicts := Normalize(job, findings)
	if len(conflicts) != 1 || conflicts[0].FirstDirectiveID != 1 || conflicts[0].SecondDirectiveID != 3 {
		t.Fatalf("unexpected conflicts %+v", conflicts)
	}
	if conflicts[0].Confidence != 1 {
		t.Fatalf("confidence should be clamped to 1, got %v", conflicts[0].Confidence)
	}
}
