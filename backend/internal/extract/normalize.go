package extract

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const maxIdentifierLength = 64

var (
	nonIdentifierChars = regexp.MustCompile(`[^a-z0-9]+`)
	markdownMarkup     = regexp.MustCompile("[*_`>#~]")
	whitespaceRuns     = regexp.MustCompile(`\s+`)
)

// Normalize validates candidates, canonicalizes identifiers, and locates each quote in the
// section so the directive points at real source lines. It drops candidates without a valid
// modality or action and removes duplicates.
func Normalize(input Input, candidates []Candidate) []domain.Directive {
	located := newQuoteLocator(input)
	seen := map[string]bool{}
	directives := []domain.Directive{}
	for _, candidate := range candidates {
		modality := domain.Modality(strings.ToUpper(strings.TrimSpace(candidate.Modality)))
		action := Identifier(candidate.Action)
		if !slices.Contains(domain.Modalities, modality) || action == "" {
			continue
		}
		quote := strings.TrimSpace(candidate.Quote)
		lineStart, lineEnd, verified := located.find(quote, candidate.LineStart, candidate.LineEnd)
		key := fmt.Sprintf("%s|%s|%d", modality, action, lineStart)
		if seen[key] {
			continue
		}
		seen[key] = true
		directives = append(directives, domain.Directive{
			LineStart:     lineStart,
			LineEnd:       lineEnd,
			Quote:         quote,
			QuoteVerified: verified,
			Actor:         Identifier(candidate.Actor),
			Modality:      modality,
			Action:        action,
			Conditions:    normalizeConditions(candidate.Conditions),
			Exceptions:    normalizeConditions(candidate.Exceptions),
			Temporal:      normalizeTemporal(candidate.Temporal),
			Scope:         strings.TrimSpace(candidate.Scope),
			Priority:      strings.TrimSpace(candidate.Priority),
			Confidence:    min(max(candidate.Confidence, 0), 1),
		})
	}
	return directives
}

// Identifier converts free text to lower_snake_case.
func Identifier(value string) string {
	identifier := strings.Trim(nonIdentifierChars.ReplaceAllString(strings.ToLower(value), "_"), "_")
	if len(identifier) > maxIdentifierLength {
		identifier = strings.TrimRight(identifier[:maxIdentifierLength], "_")
	}
	return identifier
}

func normalizeConditions(conditions []domain.Condition) []domain.Condition {
	seen := map[domain.Condition]bool{}
	normalized := []domain.Condition{}
	for _, condition := range conditions {
		cleaned := domain.Condition{Predicate: Identifier(condition.Predicate), Negated: condition.Negated}
		if cleaned.Predicate == "" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		normalized = append(normalized, cleaned)
	}
	return normalized
}

func normalizeTemporal(constraints []domain.TemporalConstraint) []domain.TemporalConstraint {
	seen := map[domain.TemporalConstraint]bool{}
	normalized := []domain.TemporalConstraint{}
	for _, constraint := range constraints {
		cleaned := domain.TemporalConstraint{
			Relation:  domain.TemporalRelation(strings.ToLower(strings.TrimSpace(string(constraint.Relation)))),
			Reference: Identifier(constraint.Reference),
		}
		if !slices.Contains(domain.TemporalRelations, cleaned.Relation) || seen[cleaned] {
			continue
		}
		if cleaned.Reference == "" && cleaned.Relation != domain.TemporalImmediately {
			continue
		}
		seen[cleaned] = true
		normalized = append(normalized, cleaned)
	}
	return normalized
}

// quoteLocator searches a section for quotes, ignoring case, whitespace and inline markup.
type quoteLocator struct {
	firstLine   int
	lastLine    int
	text        string
	lineOffsets []int
}

func newQuoteLocator(input Input) quoteLocator {
	var builder strings.Builder
	offsets := make([]int, 0, len(input.Lines))
	for _, line := range input.Lines {
		offsets = append(offsets, builder.Len())
		builder.WriteString(searchable(line))
		builder.WriteByte(' ')
	}
	return quoteLocator{
		firstLine:   input.FirstLine,
		lastLine:    input.FirstLine + max(len(input.Lines), 1) - 1,
		text:        builder.String(),
		lineOffsets: offsets,
	}
}

// find returns the line range of quote. When the quote cannot be found it falls back to the
// extractor's lines, clamped into the section, and reports the quote as unverified.
func (l quoteLocator) find(quote string, lineStart, lineEnd int) (int, int, bool) {
	needle := searchable(quote)
	if needle != "" {
		if index := strings.Index(l.text, needle); index >= 0 {
			return l.lineAt(index), l.lineAt(index + len(needle) - 1), true
		}
	}
	start := min(max(lineStart, l.firstLine), l.lastLine)
	end := min(max(lineEnd, start), l.lastLine)
	return start, end, false
}

func (l quoteLocator) lineAt(offset int) int {
	line := l.firstLine
	for i, lineOffset := range l.lineOffsets {
		if lineOffset > offset {
			break
		}
		line = l.firstLine + i
	}
	return line
}

func searchable(value string) string {
	stripped := markdownMarkup.ReplaceAllString(strings.ToLower(value), "")
	return strings.TrimSpace(whitespaceRuns.ReplaceAllString(stripped, " "))
}
