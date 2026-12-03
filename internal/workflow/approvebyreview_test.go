package workflow

import (
	"slices"

	"baton/internal/problem"
	"testing"
)

// TestApproveByReviewDefaults (BAT-249): absent, the setting is off and
// covers normal and low priorities, every type, never a ticket labelled
// security; a present setting's empty lists cover everything.
func TestApproveByReviewDefaults(t *testing.T) {
	c := Basic()
	if c.ApprovesByReview() {
		t.Fatal("absent, approve_by_review is off")
	}
	s := c.ApproveByReviewSettings()
	if !slices.Equal(s.Priorities, []string{"normal", "low"}) || !slices.Equal(s.ExcludeLabels, []string{"security"}) || len(s.Types) != 0 {
		t.Fatalf("defaults: %+v", s)
	}
	if ok, why := s.Covers("task", "low", []string{"security"}); ok || why != "labelled security" {
		t.Errorf("security is excluded by default: %v %q", ok, why)
	}
	if ok, why := s.Covers("bug", "urgent", nil); ok || why != "priority urgent" {
		t.Errorf("urgent is out of the default scope: %v %q", ok, why)
	}
	c.ApproveByReview = &ApproveByReview{On: true}
	if ok, _ := c.ApproveByReviewSettings().Covers("bug", "urgent", []string{"security"}); !ok {
		t.Error("a present setting's empty lists cover every type, priority and label")
	}
}

// TestApproveByReviewValidate: its lists name the config's types and
// priorities; on, every approving state needs its send-back move
// (approve_by_review_needs_send_back); an unknown excluded label warns.
func TestApproveByReviewValidate(t *testing.T) {
	c := Basic()
	c.ApproveByReview = &ApproveByReview{On: true, Types: []string{"epic"}, Priorities: []string{"normal"}, ExcludeLabels: []string{"security"}}
	vs := Validate(c)
	if !abrHasField(vs, "approve_by_review.types") {
		t.Errorf("an unknown type is refused: %v", vs)
	}
	if abrHasCode(vs, ProblemNeedsSendBack) {
		t.Errorf("Basic has its send back move: %v", vs)
	}
	if !abrHasCode(Warnings(c, nil), WarnUnknownExcludedLabel) {
		t.Error("an excluded label the config does not declare warns")
	}
	c.ApproveByReview.Types = nil
	var kept []Transition
	for _, e := range c.Workflow.Transitions {
		if e.Label != "send back" {
			kept = append(kept, e)
		}
	}
	c.Workflow.Transitions = kept
	if !abrHasCode(Validate(c), ProblemNeedsSendBack) {
		t.Error("on, with no send back move, is refused")
	}
	c.ApproveByReview.On = false
	if abrHasCode(Validate(c), ProblemNeedsSendBack) {
		t.Error("off, the send back move is not needed")
	}
}

// TestApproveByReviewFloor (approve_by_review_web_only): turning it on or
// widening its scope is a floor change; narrowing is not.
func TestApproveByReviewFloor(t *testing.T) {
	off := Basic()
	on := Basic()
	on.ApproveByReview = &ApproveByReview{On: true, Priorities: []string{"normal", "low"}, ExcludeLabels: []string{"security"}}
	floor := func(cur, next Config) bool {
		for _, ch := range FloorChanges(cur, next) {
			if ch.Path == "approve_by_review" {
				return true
			}
		}
		return false
	}
	if !floor(off, on) {
		t.Error("turning it on lowers the floor")
	}
	wider := Basic()
	wider.ApproveByReview = &ApproveByReview{On: true, Priorities: nil, ExcludeLabels: []string{"security"}}
	if !floor(on, wider) {
		t.Error("covering every priority widens it")
	}
	unlabelled := Basic()
	unlabelled.ApproveByReview = &ApproveByReview{On: true, Priorities: []string{"normal", "low"}}
	if !floor(on, unlabelled) {
		t.Error("no longer excluding security widens it")
	}
	narrow := Basic()
	narrow.ApproveByReview = &ApproveByReview{On: true, Priorities: []string{"low"}, ExcludeLabels: []string{"security", "infra"}}
	if floor(on, narrow) || floor(on, off) {
		t.Error("narrowing or turning it off is no floor change")
	}
}

func abrHasCode(vs []problem.Violation, code string) bool {
	for _, v := range vs {
		if v.Code == code {
			return true
		}
	}
	return false
}

func abrHasField(vs []problem.Violation, field string) bool {
	for _, v := range vs {
		if v.Field == field {
			return true
		}
	}
	return false
}

// TestApproveByReviewArcEdges: no approving state of the seeded arc
// workflow, nor the document workflow, has a move labelled approve, so
// approve by review finds no edge on an arc even before it refuses arcs
// and documents outright; a config's own arc workflow could name one.
func TestApproveByReviewArcEdges(t *testing.T) {
	for name, w := range map[string]Workflow{"arc": ArcWorkflowSeed(), "document": DesignWorkflow()} {
		for _, s := range w.States {
			if e, ok := ApproveEdge(w, s.Name); ok {
				t.Errorf("the %s workflow's %s has an approve move to %s", name, s.Name, e.To)
			}
		}
	}
}
