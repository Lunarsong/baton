package workflow

import (
	"slices"
	"testing"

	"baton/internal/problem"
)

// TestBasicReadyToReview (BAT-D102): the Basic workflow lets a finished
// ticket go from ready straight to in-review with no claim. The move is
// gated as in-progress → in-review is: in-review's fields, the agent's
// summary edit and settled items, and no open stop-work wait. Nothing
// else changes: an agent still passes no human-only move from ready.
func TestBasicReadyToReview(t *testing.T) {
	cfg := Basic()
	codes := func(r Result) []string {
		var out []string
		for _, v := range r.Violations {
			out = append(out, v.Code)
		}
		return out
	}

	// An agent with no claim, nothing filled, an open wait and an
	// unsettled item: refused on every one of the edge's gates.
	bare := ticketIn("ready", nil)
	r := Evaluate(cfg, bare, Move{To: "in-review"}, agent,
		Facts{OpenWaits: []Wait{{ID: "W-1", Kind: "decision"}}, UnsettledItems: 1})
	got := codes(r)
	for _, want := range []string{problem.CodeRequiredFieldsMissing, problem.CodeSummaryEditRequired,
		problem.CodeItemsUnsettled, problem.CodeBlocked} {
		if !slices.Contains(got, want) {
			t.Errorf("ready → in-review with nothing done: violations %v, want %s among them", got, want)
		}
	}
	if slices.Contains(got, problem.CodeClaimRequired) {
		t.Errorf("ready → in-review asks an agent for a claim: %v", got)
	}

	// Done right, the agent's move goes through with no claim.
	done := filledTicket(cfg, "ready")
	if r := Evaluate(cfg, done, Move{To: "in-review"}, agent, Facts{SummaryEdited: true}); !r.OK() {
		t.Errorf("ready → in-review, filled, summary edited, no claim: %q %+v", r.Code, r.Violations)
	}
	// The move list names the edge, with what it needs.
	var needs []string
	found := false
	for _, tg := range Next(cfg, bare, agent, Facts{}) {
		if tg.To == "in-review" {
			found, needs = true, tg.Needs
		}
	}
	if !found || !slices.Contains(needs, "fields.head_revision") || !slices.Contains(needs, "summary") {
		t.Errorf("Next from ready: in-review listed %v, needs %v", found, needs)
	}
	// Every human-only move from ready stays human-only.
	if r := Evaluate(cfg, done, Move{To: "wont-fix"}, agent, Facts{SummaryEdited: true, HoldsClaim: true}); !r.HumanOnly {
		t.Errorf("ready → wont-fix is not human-only: %+v", r)
	}
}
