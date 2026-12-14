package conflict

import (
	"context"
	"testing"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

func directive(id, documentID int64, modality domain.Modality, action string) domain.Directive {
	return domain.Directive{
		ID: id, DocumentID: documentID, DocumentPath: map[int64]string{1: "A.md", 2: "B.md", 3: "C.md"}[documentID],
		LineStart: int(id), Actor: "agent", Modality: modality, Action: action, Confidence: 0.8,
	}
}

func runRules(t *testing.T, directives ...domain.Directive) []domain.Conflict {
	t.Helper()
	detector := NewRuleDetector()
	jobs := detector.Plan(Input{Directives: directives})
	var conflicts []domain.Conflict
	for _, job := range jobs {
		findings, err := detector.Check(context.Background(), job)
		if err != nil {
			t.Fatalf("check: %v", err)
		}
		conflicts = append(conflicts, Normalize(job, findings)...)
	}
	return conflicts
}

func TestRulesOpposingModality(t *testing.T) {
	tests := []struct {
		name    string
		a, b    domain.Directive
		want    int
		verdict domain.ConflictVerdict
	}{
		{"must vs must not", directive(1, 1, domain.ModalityMust, "send_notification"),
			directive(2, 2, domain.ModalityMustNot, "send_notification"), 1, domain.VerdictConflict},
		{"should vs should not", directive(1, 1, domain.ModalityShould, "ask_user"),
			directive(2, 2, domain.ModalityShouldNot, "ask_user"), 1, domain.VerdictConflict},
		{"may vs must not", directive(1, 1, domain.ModalityMay, "ask_user"),
			directive(2, 2, domain.ModalityMustNot, "ask_user"), 1, domain.VerdictConflict},
		{"may vs should not is advice, not a clash", directive(1, 1, domain.ModalityMay, "ask_user"),
			directive(2, 2, domain.ModalityShouldNot, "ask_user"), 0, ""},
		{"same file is out of scope", directive(1, 1, domain.ModalityMust, "ask_user"),
			directive(2, 1, domain.ModalityMustNot, "ask_user"), 0, ""},
		{"same polarity agrees", directive(1, 1, domain.ModalityMust, "ask_user"),
			directive(2, 2, domain.ModalityShould, "ask_user"), 0, ""},
		{"different actions", directive(1, 1, domain.ModalityMust, "ask_user"),
			directive(2, 2, domain.ModalityMustNot, "notify_user"), 0, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conflicts := runRules(t, test.a, test.b)
			if len(conflicts) != test.want {
				t.Fatalf("got %d conflicts, want %d: %+v", len(conflicts), test.want, conflicts)
			}
			if test.want == 1 && (conflicts[0].Verdict != test.verdict || conflicts[0].Kind != domain.ConflictOpposingModality) {
				t.Fatalf("got %s/%s, want %s/opposing_modality", conflicts[0].Verdict, conflicts[0].Kind, test.verdict)
			}
		})
	}
}

func TestRulesActors(t *testing.T) {
	a := directive(1, 1, domain.ModalityMust, "release_slot")
	b := directive(2, 2, domain.ModalityMustNot, "release_slot")
	a.Actor, b.Actor = "orchestrator", "scanner"
	if got := runRules(t, a, b); len(got) != 0 {
		t.Fatalf("different named actors should not clash, got %+v", got)
	}
	b.Actor = "agent"
	if got := runRules(t, a, b); len(got) != 1 {
		t.Fatalf("the generic agent actor overlaps every actor, got %d conflicts", len(got))
	}
}

func TestRulesConditions(t *testing.T) {
	active := domain.Condition{Predicate: "workflow_active"}
	inactive := domain.Condition{Predicate: "workflow_active", Negated: true}
	heartbeat := domain.Condition{Predicate: "heartbeat_running"}

	tests := []struct {
		name                   string
		aConditions, bConds    []domain.Condition
		aExceptions, bExcepted []domain.Condition
		want                   int
		verdict                domain.ConflictVerdict
	}{
		{name: "contradicting conditions never co-occur", aConditions: []domain.Condition{active},
			bConds: []domain.Condition{inactive}, want: 0},
		{name: "exception excludes the other rule's condition", aConditions: []domain.Condition{active},
			bExcepted: []domain.Condition{active}, want: 0},
		{name: "subset of conditions is definite", aConditions: []domain.Condition{active},
			bConds: []domain.Condition{active, heartbeat}, want: 1, verdict: domain.VerdictConflict},
		{name: "unrelated conditions may co-occur", aConditions: []domain.Condition{active},
			bConds: []domain.Condition{heartbeat}, want: 1, verdict: domain.VerdictPossible},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a := directive(1, 1, domain.ModalityMust, "resume_workflow")
			b := directive(2, 2, domain.ModalityMustNot, "resume_workflow")
			a.Conditions, b.Conditions = test.aConditions, test.bConds
			a.Exceptions, b.Exceptions = test.aExceptions, test.bExcepted
			conflicts := runRules(t, a, b)
			if len(conflicts) != test.want {
				t.Fatalf("got %d conflicts, want %d", len(conflicts), test.want)
			}
			if test.want == 1 && conflicts[0].Verdict != test.verdict {
				t.Fatalf("got verdict %s, want %s", conflicts[0].Verdict, test.verdict)
			}
		})
	}
}

func TestRulesScopeMakesConflictPossible(t *testing.T) {
	a := directive(1, 1, domain.ModalityMust, "send_notification")
	b := directive(2, 2, domain.ModalityMustNot, "send_notification")
	a.Scope, b.Scope = "engagement", "heartbeat"
	conflicts := runRules(t, a, b)
	if len(conflicts) != 1 || conflicts[0].Verdict != domain.VerdictPossible {
		t.Fatalf("want one possible conflict, got %+v", conflicts)
	}
}

func TestRulesTemporalOrder(t *testing.T) {
	a := directive(1, 1, domain.ModalityMust, "connect_vpn")
	a.Temporal = []domain.TemporalConstraint{{Relation: domain.TemporalBefore, Reference: "start_workflow"}}
	b := directive(2, 2, domain.ModalityMust, "connect_vpn")
	b.Temporal = []domain.TemporalConstraint{{Relation: domain.TemporalAfter, Reference: "start_workflow"}}
	conflicts := runRules(t, a, b)
	if len(conflicts) != 1 || conflicts[0].Kind != domain.ConflictTemporalOrder {
		t.Fatalf("want one temporal conflict, got %+v", conflicts)
	}
	if conflicts[0].FirstDirectiveID != 1 || conflicts[0].SecondDirectiveID != 2 {
		t.Fatalf("pair should be ordered by ID, got %d-%d", conflicts[0].FirstDirectiveID, conflicts[0].SecondDirectiveID)
	}
}

func TestRulesPrecedenceBecomesResolution(t *testing.T) {
	a := directive(1, 1, domain.ModalityMust, "handle_user_command")
	a.Priority = "overrides any workflow rule"
	b := directive(2, 2, domain.ModalityMustNot, "handle_user_command")
	conflicts := runRules(t, a, b)
	if len(conflicts) != 1 || conflicts[0].Resolution == "" {
		t.Fatalf("want a resolution note, got %+v", conflicts)
	}
}
