package extract

import (
	"context"
	"regexp"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// HeuristicName identifies the keyword-based extractor in analysis records.
const HeuristicName = "heuristic"

const (
	heuristicConfidence = 0.3
	defaultActor        = "agent"
	maxActionWords      = 4
	maxPredicateWords   = 4
	maxReferenceWords   = 3
)

type modalityCue struct {
	modality domain.Modality
	pattern  *regexp.Regexp
}

// modalityCues are checked in order, so negative and stronger forms win over weaker ones.
var modalityCues = []modalityCue{
	{domain.ModalityMustNot, regexp.MustCompile(`\b(must not|must never|never|do not|don't|shall not|cannot|can't|may not)\b`)},
	{domain.ModalityShouldNot, regexp.MustCompile(`\b(should not|shouldn't|should never|avoid)\b`)},
	{domain.ModalityMust, regexp.MustCompile(`\b(must|always|shall|required to|has to|have to)\b`)},
	{domain.ModalityShould, regexp.MustCompile(`\b(should|prefer|ideally)\b`)},
	{domain.ModalityMay, regexp.MustCompile(`\b(may|can|is allowed to|are allowed to)\b`)},
}

var imperativeVerbs = map[string]bool{
	"abort": true, "ask": true, "call": true, "cancel": true, "check": true, "clean": true, "complete": true,
	"connect": true, "create": true, "scan": true, "delete": true, "ensure": true, "establish": true, "finish": true, "follow": true,
	"handle": true, "ignore": true, "keep": true, "log": true, "mark": true, "notify": true, "preserve": true,
	"process": true, "read": true, "reconnect": true, "record": true, "release": true, "remove": true,
	"report": true, "respond": true, "restore": true, "resume": true, "retry": true, "run": true,
	"schedule": true, "send": true, "start": true, "stop": true, "terminate": true, "update": true,
	"use": true, "validate": true, "verify": true, "wait": true, "write": true,
}

var stopWords = map[string]bool{
	"a": true, "an": true, "the": true, "any": true, "all": true, "to": true, "be": true, "is": true,
	"are": true, "of": true, "it": true, "its": true, "this": true, "that": true, "these": true,
	"those": true, "their": true, "them": true, "they": true, "and": true, "or": true, "for": true,
	"on": true, "in": true, "at": true, "by": true, "with": true, "from": true, "as": true, "so": true,
	"only": true, "also": true, "you": true, "your": true, "we": true, "our": true, "has": true, "been": true,
	"each": true, "every": true,
}

var (
	listMarker       = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	sentenceBoundary = regexp.MustCompile(`[.!?;]\s+`)
	leadingClause    = regexp.MustCompile(`^(if|when|whenever|while|once|after|before)\b`)
	clauseBoundary   = regexp.MustCompile(`\b(if|when|whenever|while|unless|until|before|after|during|immediately|every|each)\b|[,:;]`)
	actorBeforeCue   = regexp.MustCompile(`\b(?:the|an?)\s+([a-z][a-z0-9-]*)\s*$`)
	conditionClause  = regexp.MustCompile(`\b(?:if|when|whenever|while)\s+([^,.;]+)`)
	exceptionClause  = regexp.MustCompile(`\bunless\s+([^,.;]+)`)
	temporalClause   = regexp.MustCompile(`\b(before|after|until|during)\s+([^,.;]+)`)
	recurrenceClause = regexp.MustCompile(`\b(?:every|each)\s+([a-z][a-z0-9-]*)`)
	immediateCue     = regexp.MustCompile(`\bimmediately\b`)
	wordPattern      = regexp.MustCompile(`[a-z0-9][a-z0-9-]*`)
)

// HeuristicExtractor is an offline, keyword-based baseline. It needs no API key and gives
// a lower bound that LLM extraction must beat.
type HeuristicExtractor struct{}

func NewHeuristicExtractor() *HeuristicExtractor { return &HeuristicExtractor{} }

func (HeuristicExtractor) Name() string { return HeuristicName }

func (HeuristicExtractor) Extract(ctx context.Context, input Input) ([]Candidate, error) {
	var candidates []Candidate
	inFence := false
	for i, rawLine := range input.Lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		text := strings.TrimSpace(strings.TrimLeft(listMarker.ReplaceAllString(trimmed, ""), "> "))
		lineNumber := input.FirstLine + i
		for _, sentence := range sentenceBoundary.Split(text, -1) {
			if candidate, ok := heuristicCandidate(sentence, lineNumber); ok {
				candidates = append(candidates, candidate)
			}
		}
	}
	return candidates, nil
}

func heuristicCandidate(sentence string, lineNumber int) (Candidate, bool) {
	quote := strings.TrimRight(strings.TrimSpace(sentence), ".!?")
	lower := strings.ToLower(quote)
	modality, cueStart, cueEnd, ok := detectModality(lower)
	if !ok {
		return Candidate{}, false
	}
	action := Identifier(strings.Join(contentWords(firstClause(lower[cueEnd:]), maxActionWords), " "))
	if action == "" {
		return Candidate{}, false
	}
	actor := defaultActor
	if match := actorBeforeCue.FindStringSubmatch(lower[:cueStart]); match != nil {
		actor = match[1]
	}
	return Candidate{
		Quote:      quote,
		LineStart:  lineNumber,
		LineEnd:    lineNumber,
		Actor:      actor,
		Modality:   string(modality),
		Action:     action,
		Conditions: clauseConditions(conditionClause, lower),
		Exceptions: clauseConditions(exceptionClause, lower),
		Temporal:   temporalConstraints(lower),
		Confidence: heuristicConfidence,
	}, true
}

// detectModality returns the modality and the byte range of its cue. Imperatives
// ("Resume the workflow", "If X, mark Y") count as MUST with an empty cue before the verb.
func detectModality(lower string) (domain.Modality, int, int, bool) {
	for _, cue := range modalityCues {
		if location := cue.pattern.FindStringIndex(lower); location != nil {
			return cue.modality, location[0], location[1], true
		}
	}
	start := 0
	if leadingClause.MatchString(lower) {
		if comma := strings.Index(lower, ","); comma >= 0 {
			start = comma + 1
		}
	}
	words := wordPattern.FindAllString(lower[start:], 1)
	if len(words) == 1 && imperativeVerbs[words[0]] {
		return domain.ModalityMust, start, start, true
	}
	return "", 0, 0, false
}

func firstClause(text string) string {
	if location := clauseBoundary.FindStringIndex(text); location != nil && location[0] > 0 {
		return text[:location[0]]
	}
	return text
}

func contentWords(text string, limit int) []string {
	var words []string
	for _, word := range wordPattern.FindAllString(text, -1) {
		if stopWords[word] {
			continue
		}
		words = append(words, word)
		if len(words) == limit {
			break
		}
	}
	return words
}

func clauseConditions(pattern *regexp.Regexp, lower string) []domain.Condition {
	var conditions []domain.Condition
	for _, match := range pattern.FindAllStringSubmatch(lower, -1) {
		words := contentWords(match[1], maxPredicateWords)
		negated := false
		filtered := words[:0]
		for _, word := range words {
			if word == "not" || word == "no" {
				negated = true
				continue
			}
			filtered = append(filtered, word)
		}
		if predicate := Identifier(strings.Join(filtered, " ")); predicate != "" {
			conditions = append(conditions, domain.Condition{Predicate: predicate, Negated: negated})
		}
	}
	return conditions
}

func temporalConstraints(lower string) []domain.TemporalConstraint {
	var constraints []domain.TemporalConstraint
	for _, match := range temporalClause.FindAllStringSubmatch(lower, -1) {
		reference := Identifier(strings.Join(contentWords(match[2], maxReferenceWords), " "))
		if reference != "" {
			constraints = append(constraints, domain.TemporalConstraint{Relation: domain.TemporalRelation(match[1]), Reference: reference})
		}
	}
	for _, match := range recurrenceClause.FindAllStringSubmatch(lower, -1) {
		constraints = append(constraints, domain.TemporalConstraint{Relation: domain.TemporalEvery, Reference: Identifier(match[1])})
	}
	if immediateCue.MatchString(lower) {
		constraints = append(constraints, domain.TemporalConstraint{Relation: domain.TemporalImmediately})
	}
	return constraints
}
