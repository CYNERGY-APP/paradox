// Package extract turns Markdown sections into atomic directives. Extractors return raw
// candidates; Normalize validates them and ties them back to exact source lines.
package extract

import (
	"context"
	"sort"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// maxVocabularyTerms bounds how many known terms are sent with each prompt.
const maxVocabularyTerms = 200

// Input is one section to extract from. Lines[0] is absolute line FirstLine of the file.
type Input struct {
	DocumentPath string
	DocumentKind domain.DocumentKind
	HeadingPath  []string
	FirstLine    int
	Lines        []string
	Vocabulary   VocabularySnapshot
}

// Candidate is an unvalidated directive as produced by an extractor.
type Candidate struct {
	Quote      string                      `json:"quote"`
	LineStart  int                         `json:"line_start"`
	LineEnd    int                         `json:"line_end"`
	Actor      string                      `json:"actor"`
	Modality   string                      `json:"modality"`
	Action     string                      `json:"action"`
	Conditions []domain.Condition          `json:"conditions"`
	Exceptions []domain.Condition          `json:"exceptions"`
	Temporal   []domain.TemporalConstraint `json:"temporal"`
	Scope      string                      `json:"scope"`
	Priority   string                      `json:"priority"`
	Confidence float64                     `json:"confidence"`
}

type Extractor interface {
	Name() string
	Extract(ctx context.Context, input Input) ([]Candidate, error)
}

type VocabularySnapshot struct {
	Actors     []string
	Actions    []string
	Predicates []string
}

// Vocabulary accumulates normalized terms across sections so later prompts can reuse them.
// It is not safe for concurrent use.
type Vocabulary struct {
	actors     map[string]struct{}
	actions    map[string]struct{}
	predicates map[string]struct{}
}

func NewVocabulary() *Vocabulary {
	return &Vocabulary{
		actors:     map[string]struct{}{},
		actions:    map[string]struct{}{},
		predicates: map[string]struct{}{},
	}
}

func (v *Vocabulary) Add(directives []domain.Directive) {
	for _, directive := range directives {
		addTerm(v.actors, directive.Actor)
		addTerm(v.actions, directive.Action)
		for _, constraint := range directive.Temporal {
			addTerm(v.actions, constraint.Reference)
		}
		for _, condition := range append(append([]domain.Condition{}, directive.Conditions...), directive.Exceptions...) {
			addTerm(v.predicates, condition.Predicate)
		}
	}
}

func (v *Vocabulary) Snapshot() VocabularySnapshot {
	return VocabularySnapshot{
		Actors:     sortedTerms(v.actors),
		Actions:    sortedTerms(v.actions),
		Predicates: sortedTerms(v.predicates),
	}
}

func addTerm(terms map[string]struct{}, term string) {
	if term != "" {
		terms[term] = struct{}{}
	}
}

func sortedTerms(terms map[string]struct{}) []string {
	sorted := make([]string, 0, len(terms))
	for term := range terms {
		sorted = append(sorted, term)
	}
	sort.Strings(sorted)
	if len(sorted) > maxVocabularyTerms {
		sorted = sorted[:maxVocabularyTerms]
	}
	return sorted
}
