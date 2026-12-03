package workflow

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"baton/internal/problem"
)

// The evaluator's slice 2a guards on made-up facts (slice 2a plan, section
// 4). The ticket package's API tests cover the same guards through real
// summaries and entries.

// TestSummaryRequired: a state's required summary field is real for every
// mover: a ticket without a goal cannot enter ready, a move whose own
// summary edit fills it can, and the refusal names summary.goal with a
// fix_call that adds a summary. next_transitions names it as a need.
// Guard: summary_required.
func TestSummaryRequired(t *testing.T) {
	cfg := Basic()
	bare := ticketIn("backlog", nil)
	bare.Summary = map[string]string{"goal": "  "}
	for _, who := range []Mover{agent, humanWeb} {
		r := Evaluate(cfg, bare, Move{To: "ready"}, who, Facts{})
		if r.Code != problem.CodeRequiredFieldsMissing || !reflect.DeepEqual(codes(r.Violations), []string{"required_fields_missing:summary.goal"}) {
			t.Fatalf("%s: %q %v", who.Kind, r.Code, codes(r.Violations))
		}
	}
	ps := Evaluate(cfg, bare, Move{To: "ready"}, agent, Facts{}).Problems(cfg, 4)
	fc, _ := json.Marshal(ps[0].FixCall)
	if string(fc) != `{"method":"POST","path":"/v1/tickets/PA-7/transition","body":{"expected_version":4,"summary":{"goal":"…"},"to":"ready"}}` {
		t.Errorf("fix_call %s", fc)
	}
	if r := Evaluate(cfg, bare, Move{To: "ready", Summary: map[string]string{"goal": "Totals are right."}}, agent, Facts{}); !r.OK() {
		t.Errorf("with a goal in the move: %q %v", r.Code, codes(r.Violations))
	}
	if next := Next(cfg, bare, agent, Facts{}); !reflect.DeepEqual(next[0].Needs, []string{"summary.goal"}) {
		t.Errorf("next_transitions %+v", next[0])
	}
}

// TestRequiresSummaryEdit: an agent leaving in-progress for in-review needs
// a summary edit, in the call or since the ticket entered in-progress
// (ruling 2); a human is not bound. Guard: requires_summary_edit.
func TestRequiresSummaryEdit(t *testing.T) {
	cfg := Basic()
	have := map[string]any{"head_revision": "9c41e7a", "verification": []any{map[string]any{"check": "c", "result": "r", "evidence": "e"}}}
	tk := ticketIn("in-progress", have)
	r := Evaluate(cfg, tk, Move{To: "in-review"}, agent, Facts{HoldsClaim: true})
	if r.Code != problem.CodeSummaryEditRequired || !reflect.DeepEqual(codes(r.Violations), []string{"summary_edit_required:summary"}) {
		t.Fatalf("agent without an edit: %q %v", r.Code, codes(r.Violations))
	}
	for _, f := range []Facts{{EditsSummary: true, HoldsClaim: true}, {SummaryEdited: true, HoldsClaim: true}} {
		if r := Evaluate(cfg, tk, Move{To: "in-review"}, agent, f); !r.OK() {
			t.Errorf("agent with %+v: %q", f, r.Code)
		}
	}
	if r := Evaluate(cfg, tk, Move{To: "in-review"}, humanWeb, Facts{}); !r.OK() {
		t.Errorf("a human: %q", r.Code)
	}
	// Ranked after the missing fields, before a block: every rule at once.
	r = Evaluate(cfg, ticketIn("in-progress", nil), Move{To: "in-review"}, agent, Facts{OpenWaits: []Wait{{ID: "w_1", Kind: "decision"}}})
	want := []string{"required_fields_missing:fields.head_revision", "required_fields_missing:fields.verification",
		"summary_edit_required:summary", "claim_required:claim", "blocked:waits"}
	if r.Code != problem.CodeRequiredFieldsMissing || !reflect.DeepEqual(codes(r.Violations), want) {
		t.Errorf("every rule: %q %v", r.Code, codes(r.Violations))
	}
	if next := Next(cfg, tk, agent, Facts{HoldsClaim: true}); !reflect.DeepEqual(next[0].Needs, []string{"summary"}) {
		t.Errorf("next_transitions %+v", next[0])
	}
}

// TestRequiresHandoff: an edge with requires_handoff refuses an agent
// without a current hand-off newer than the ticket's entry into its state
// (ruling 3); a human is not bound. Basic has no such edge, so the test
// adds one. Guard: requires_handoff.
func TestRequiresHandoff(t *testing.T) {
	cfg := Basic()
	cfg.Workflow.Transitions[3].Guards.RequiresHandoff = true // in-review → in-progress
	tk := ticketIn("in-review", nil)
	r := Evaluate(cfg, tk, Move{To: "in-progress"}, agent, Facts{HoldsClaim: true})
	if r.Code != problem.CodeHandoffRequired || !reflect.DeepEqual(codes(r.Violations), []string{"handoff_required:handoff"}) {
		t.Fatalf("agent without a hand-off: %q %v", r.Code, codes(r.Violations))
	}
	if r := Evaluate(cfg, tk, Move{To: "in-progress"}, agent, Facts{HandoffSince: true, HoldsClaim: true}); !r.OK() {
		t.Errorf("with a hand-off: %q", r.Code)
	}
	if r := Evaluate(cfg, tk, Move{To: "in-progress"}, humanWeb, Facts{}); !r.OK() {
		t.Errorf("a human: %q", r.Code)
	}
}

// TestColumnWIP: a column's WIP limit counts tickets moving in (design 4.2;
// ruling R34): a move into a full column is refused with 409
// wip_limit_reached naming the column, its limit and its count; one more
// room lets it in. Guard: column_wip.
func TestColumnWIP(t *testing.T) {
	cfg := Basic()
	cfg.Columns = map[string]Column{"in-progress": {WIP: 6}}
	tk := ticketIn("ready", nil)
	r := Evaluate(cfg, tk, Move{To: "in-progress"}, humanWeb, Facts{InState: map[string]int{"in-progress": 6}})
	if r.Code != problem.CodeWIPLimitReached || r.WIP == nil || *r.WIP != (ColumnWIP{State: "in-progress", Limit: 6, Count: 6}) {
		t.Fatalf("a full column: %q %+v", r.Code, r.WIP)
	}
	ps := r.Problems(cfg, 3)
	if len(ps) != 1 || ps[0].Status != 409 || !strings.Contains(ps[0].Detail, "WIP limit") {
		t.Errorf("problems %+v", ps)
	}
	if r := Evaluate(cfg, tk, Move{To: "in-progress"}, humanWeb, Facts{InState: map[string]int{"in-progress": 5}}); !r.OK() {
		t.Errorf("room for one: %q", r.Code)
	}
	// A human in a web session confirms past it, on the record (design
	// 4.2); an agent's or a token's confirmation passes nothing.
	full := Facts{InState: map[string]int{"in-progress": 6}, HoldsClaim: true}
	if r := Evaluate(cfg, tk, Move{To: "in-progress", ConfirmWIP: true}, humanWeb, full); !r.OK() || r.ConfirmedWIP == nil || r.ConfirmedWIP.Count != 6 {
		t.Errorf("a human's confirmation: %q, confirmed %+v", r.Code, r.ConfirmedWIP)
	}
	humanToken := humanWeb
	humanToken.Web = false
	for _, who := range []Mover{agent, humanToken} {
		if r := Evaluate(cfg, tk, Move{To: "in-progress", ConfirmWIP: true}, who, full); r.Code != problem.CodeWIPLimitReached || r.ConfirmedWIP != nil {
			t.Errorf("%s (web %v) confirming: %q, confirmed %+v", who.Kind, who.Web, r.Code, r.ConfirmedWIP)
		}
	}
}

// TestConfigDefaults: a config that predates slice 2a, without severities
// or grants, reads with the defaults (ruling R36), and guards behave
// without them: a no_open guard naming blocker still counts blocker
// findings. Validate refuses a no_open severity the config does not
// declare. Guard: config_defaults.
func TestConfigDefaults(t *testing.T) {
	old := Basic()
	old.Severities, old.Grants = nil, nil
	n := Normalise(old)
	if !reflect.DeepEqual(n.Severities, DefaultSeverities) || n.Grants == nil {
		t.Fatalf("normalised: severities %v, grants %+v", n.Severities, n.Grants)
	}
	if !reflect.DeepEqual(n, Normalise(Basic())) {
		t.Errorf("an upgraded Basic config differs from a new one")
	}
	if vs := Validate(old); len(vs) != 0 {
		t.Errorf("a config without severities: %+v", vs)
	}
	r := Evaluate(old, ticketIn("in-review", nil), Move{To: "awaiting-approval"}, agent,
		Facts{OpenFindings: map[string]int{"blocker": 1}, ReviewedByOther: true})
	if r.Code != problem.CodeBlocked {
		t.Errorf("a blocker finding without severities in the config: %q", r.Code)
	}
	bad := Basic()
	bad.Severities = []string{"critical", "low"}
	vs := Validate(bad)
	if len(vs) == 0 || !strings.Contains(vs[0].Field, "no_open.findings") || !strings.Contains(vs[0].Detail, `"blocker"`) {
		t.Errorf("a no_open severity the config lacks: %+v", vs)
	}
}
