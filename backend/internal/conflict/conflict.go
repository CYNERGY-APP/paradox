// Package conflict finds contradictions between directives from different documents.
// A Detector splits the work into jobs so the service can run them concurrently and report
// progress. RuleDetector is a deterministic baseline; LLMJudge asks a model about every
// document pair.
package conflict

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// Input is everything a detector may look at for one analysis.
type Input struct {
	Directives []domain.Directive
	// HeadingPaths maps a section ID to its heading path, for example "Orchestration > Failure handling".
	HeadingPaths map[int64]string
}

// Job is one unit of detection work. Conflicts may only pair a directive from First with one
// from Second. When Second is empty, any two directives in First from different documents may pair.
type Job struct {
	Label  string
	First  []domain.Directive
	Second []domain.Directive
	// Context holds directives shown for reference only, such as precedence rules from other files.
	Context      []domain.Directive
	HeadingPaths map[int64]string
}

// Finding is an unvalidated conflict as returned by a detector.
type Finding struct {
	FirstID     int64
	SecondID    int64
	Kind        domain.ConflictKind
	Verdict     domain.ConflictVerdict
	Explanation string
	Resolution  string
	Confidence  float64
}

type Detector interface {
	Name() string
	Plan(input Input) []Job
	Check(ctx context.Context, job Job) ([]Finding, error)
}

// Normalize validates findings against the job: both directives must belong to it, sit in
// different documents and be allowed to pair. It orders each pair by ID and drops duplicates.
func Normalize(job Job, findings []Finding) []domain.Conflict {
	first := directivesByID(job.First)
	second := directivesByID(job.Second)
	seen := map[string]bool{}
	conflicts := []domain.Conflict{}
	for _, finding := range findings {
		a, b, ok := resolvePair(finding, first, second)
		if !ok || a.DocumentID == b.DocumentID {
			continue
		}
		if !slices.Contains(domain.ConflictKinds, finding.Kind) || !slices.Contains(domain.ConflictVerdicts, finding.Verdict) {
			continue
		}
		low, high := min(a.ID, b.ID), max(a.ID, b.ID)
		key := fmt.Sprintf("%d|%d|%s", low, high, finding.Kind)
		if seen[key] {
			continue
		}
		seen[key] = true
		conflicts = append(conflicts, domain.Conflict{
			FirstDirectiveID:  low,
			SecondDirectiveID: high,
			Kind:              finding.Kind,
			Verdict:           finding.Verdict,
			Explanation:       strings.TrimSpace(finding.Explanation),
			Resolution:        strings.TrimSpace(finding.Resolution),
			Confidence:        min(max(finding.Confidence, 0), 1),
		})
	}
	return conflicts
}

func resolvePair(finding Finding, first, second map[int64]domain.Directive) (domain.Directive, domain.Directive, bool) {
	if len(second) == 0 {
		a, okA := first[finding.FirstID]
		b, okB := first[finding.SecondID]
		return a, b, okA && okB
	}
	if a, ok := first[finding.FirstID]; ok {
		b, ok := second[finding.SecondID]
		return a, b, ok
	}
	// Accept a pair reported in reverse order.
	a, okA := first[finding.SecondID]
	b, okB := second[finding.FirstID]
	return a, b, okA && okB
}

func directivesByID(directives []domain.Directive) map[int64]domain.Directive {
	byID := make(map[int64]domain.Directive, len(directives))
	for _, directive := range directives {
		byID[directive.ID] = directive
	}
	return byID
}

func location(directive domain.Directive) string {
	return fmt.Sprintf("%s:%d", directive.DocumentPath, directive.LineStart)
}
