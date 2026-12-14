package conflict

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// RuleName identifies findings made by the rule-based detector.
const RuleName = "rules"

// genericActor is the actor extractors use when the text addresses the agent implicitly.
const genericActor = "agent"

// RuleDetector compares the structured fields of directives. It matches actions by exact name,
// so it only finds conflicts whose two sides were extracted with the same terms.
type RuleDetector struct{}

func NewRuleDetector() *RuleDetector {
	return &RuleDetector{}
}

func (*RuleDetector) Name() string {
	return RuleName
}

// Plan returns a single job: the rule check is fast enough to run over all directives at once.
func (*RuleDetector) Plan(input Input) []Job {
	if len(input.Directives) < 2 {
		return nil
	}
	return []Job{{Label: "rule check", First: input.Directives, HeadingPaths: input.HeadingPaths}}
}

func (*RuleDetector) Check(ctx context.Context, job Job) ([]Finding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	findings := opposingModalities(job.First)
	return append(findings, temporalOrders(job.First)...), nil
}

// opposingModalities pairs directives with the same action where one forbids what the other
// requires, recommends or permits.
func opposingModalities(directives []domain.Directive) []Finding {
	var findings []Finding
	for _, group := range groupBy(directives, func(d domain.Directive) string { return d.Action }) {
		for i, a := range group {
			for _, b := range group[i+1:] {
				if a.DocumentID == b.DocumentID || !opposed(a.Modality, b.Modality) || !actorsOverlap(a.Actor, b.Actor) {
					continue
				}
				verdict, ok := jointVerdict(a, b)
				if !ok {
					continue
				}
				findings = append(findings, Finding{
					FirstID: a.ID, SecondID: b.ID, Kind: domain.ConflictOpposingModality, Verdict: verdict,
					Explanation: fmt.Sprintf("%s %s %s, but %s %s it. %s", location(a), modalityVerb(a.Modality),
						humanize(a.Action), location(b), modalityVerb(b.Modality), appliesWhen(a, b)),
					Resolution: precedenceNote(a, b),
					Confidence: min(a.Confidence, b.Confidence),
				})
			}
		}
	}
	return findings
}

// ordering is "before must happen before after", derived from a directive's temporal constraints.
type ordering struct {
	before, after string
	directive     domain.Directive
}

// temporalOrders pairs directives that order the same two actions in opposite directions.
func temporalOrders(directives []domain.Directive) []Finding {
	byPair := map[string][]ordering{}
	for _, directive := range directives {
		for _, order := range orderings(directive) {
			key := order.before + "|" + order.after
			byPair[key] = append(byPair[key], order)
		}
	}
	keys := make([]string, 0, len(byPair))
	for key := range byPair {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var findings []Finding
	for _, key := range keys {
		forward := byPair[key]
		before, after, _ := strings.Cut(key, "|")
		if before >= after {
			continue // each unordered pair is visited once, from its lexically smaller side
		}
		for _, x := range forward {
			for _, y := range byPair[after+"|"+before] {
				a, b := x.directive, y.directive
				if a.DocumentID == b.DocumentID {
					continue
				}
				verdict, ok := jointVerdict(a, b)
				if !ok {
					continue
				}
				findings = append(findings, Finding{
					FirstID: a.ID, SecondID: b.ID, Kind: domain.ConflictTemporalOrder, Verdict: verdict,
					Explanation: fmt.Sprintf("%s puts %s before %s, but %s puts %s before %s. %s",
						location(a), humanize(before), humanize(after), location(b), humanize(after), humanize(before),
						appliesWhen(a, b)),
					Resolution: precedenceNote(a, b),
					Confidence: min(a.Confidence, b.Confidence),
				})
			}
		}
	}
	return findings
}

func orderings(directive domain.Directive) []ordering {
	if !positive(directive.Modality) || directive.Modality == domain.ModalityMay {
		return nil
	}
	var result []ordering
	for _, constraint := range directive.Temporal {
		if constraint.Reference == "" || constraint.Reference == directive.Action {
			continue
		}
		switch constraint.Relation {
		case domain.TemporalBefore:
			result = append(result, ordering{before: directive.Action, after: constraint.Reference, directive: directive})
		case domain.TemporalAfter:
			result = append(result, ordering{before: constraint.Reference, after: directive.Action, directive: directive})
		}
	}
	return result
}

// jointVerdict decides whether both directives can apply in the same state. It returns false
// when their conditions and exceptions contradict each other, so the pair never collides.
// The conflict is definite when one directive's conditions are a subset of the other's.
func jointVerdict(a, b domain.Directive) (domain.ConflictVerdict, bool) {
	required := map[string]bool{}
	require := func(predicate string, holds bool) bool {
		if current, ok := required[predicate]; ok && current != holds {
			return false
		}
		required[predicate] = holds
		return true
	}
	for _, directive := range []domain.Directive{a, b} {
		for _, condition := range directive.Conditions {
			if !require(condition.Predicate, !condition.Negated) {
				return "", false
			}
		}
		// A rule applies only while none of its exceptions hold.
		for _, exception := range directive.Exceptions {
			if !require(exception.Predicate, exception.Negated) {
				return "", false
			}
		}
	}
	if a.Scope != "" && b.Scope != "" && a.Scope != b.Scope {
		return domain.VerdictPossible, true
	}
	if isSubset(a.Conditions, b.Conditions) || isSubset(b.Conditions, a.Conditions) {
		return domain.VerdictConflict, true
	}
	return domain.VerdictPossible, true
}

func isSubset(small, large []domain.Condition) bool {
	for _, condition := range small {
		found := false
		for _, candidate := range large {
			if candidate == condition {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// opposed reports whether one modality forbids what the other asks for. A permission only
// clashes with a strict prohibition, not with advice against the action.
func opposed(x, y domain.Modality) bool {
	if positive(x) == positive(y) {
		return false
	}
	permission, prohibition := x, y
	if !positive(x) {
		permission, prohibition = y, x
	}
	return permission != domain.ModalityMay || prohibition == domain.ModalityMustNot
}

func positive(modality domain.Modality) bool {
	return modality == domain.ModalityMust || modality == domain.ModalityShould || modality == domain.ModalityMay
}

func actorsOverlap(x, y string) bool {
	return x == y || x == "" || y == "" || x == genericActor || y == genericActor
}

func modalityVerb(modality domain.Modality) string {
	switch modality {
	case domain.ModalityMust:
		return "requires"
	case domain.ModalityShould:
		return "recommends"
	case domain.ModalityMay:
		return "permits"
	case domain.ModalityMustNot:
		return "forbids"
	default:
		return "discourages"
	}
}

func appliesWhen(a, b domain.Directive) string {
	var terms []string
	for _, directive := range []domain.Directive{a, b} {
		for _, condition := range directive.Conditions {
			term := humanize(condition.Predicate)
			if condition.Negated {
				term = "not " + term
			}
			terms = appendUnique(terms, term)
		}
	}
	if len(terms) == 0 {
		return "Neither rule has a condition, so both always apply."
	}
	return "Both apply when " + strings.Join(terms, " and ") + "."
}

func precedenceNote(a, b domain.Directive) string {
	var notes []string
	for _, directive := range []domain.Directive{a, b} {
		if directive.Priority != "" {
			notes = append(notes, fmt.Sprintf("%s states precedence: %q.", location(directive), directive.Priority))
		}
	}
	return strings.Join(notes, " ")
}

func groupBy(directives []domain.Directive, key func(domain.Directive) string) [][]domain.Directive {
	groups := map[string][]domain.Directive{}
	var order []string
	for _, directive := range directives {
		k := key(directive)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], directive)
	}
	result := make([][]domain.Directive, 0, len(order))
	for _, k := range order {
		result = append(result, groups[k])
	}
	return result
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func humanize(identifier string) string {
	return strings.ReplaceAll(identifier, "_", " ")
}
