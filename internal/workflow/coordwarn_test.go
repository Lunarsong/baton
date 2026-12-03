package workflow

import (
	"strings"
	"testing"
)

// TestCoordinatorMovesAdded: while coordinators are named, config.validate
// warns of each people-only move a change adds, the ticket workflow's and
// the arc workflow's, naming the coordinator power it falls under and
// whether that power is on. An ordinary move, a move already there, and a
// change with no coordinators named say nothing.
func TestCoordinatorMovesAdded(t *testing.T) {
	named := func(powers map[string]bool) Config {
		cfg := Basic()
		cfg.Coordinators = &Coordinators{Agents: []string{"lead-coord"}, Powers: powers}
		return cfg
	}
	add := func(cfg Config) Config {
		cfg.Workflow.Transitions = append(cfg.Workflow.Transitions,
			Transition{From: []string{"ready"}, To: "backlog", Label: "shelve", Guards: Guards{HumanOnly: true}},
			Transition{From: []string{"in-progress"}, To: "backlog"})
		arc := ArcWorkflowSeed()
		arc.Transitions = append(arc.Transitions,
			Transition{From: []string{"plan-review"}, To: "checking", Guards: Guards{HumanOnly: true}})
		cfg.ArcWorkflow = &arc
		return cfg
	}
	said := func(old, next Config) []string {
		var got []string
		for _, v := range CoordinatorMovesAdded(old, next) {
			if v.Code != "coordinator_move_added" {
				t.Fatalf("code %q, want coordinator_move_added", v.Code)
			}
			got = append(got, v.Field+": "+v.Detail)
		}
		return got
	}

	got := said(named(nil), add(named(nil)))
	if len(got) != 2 ||
		!strings.HasPrefix(got[0], "moves.ready->backlog: ") || !strings.Contains(got[0], "review_moves, on in this config") ||
		!strings.HasPrefix(got[1], "arc_workflow.moves.plan-review->checking: ") ||
		!strings.Contains(got[1], `from "Plan review" to "Checking"`) || !strings.Contains(got[1], "review_moves, on in this config") {
		t.Errorf("two people-only moves added with a coordinator named: %q, want ready->backlog and the arc's plan-review->checking, each under review_moves, on", got)
	}
	off := map[string]bool{PowerReviewMoves: false}
	if got := said(named(off), add(named(off))); len(got) != 2 || !strings.Contains(got[0], "review_moves, off in this config") {
		t.Errorf("review_moves set off: %q, want each move named under review_moves, off", got)
	}
	if got := said(add(named(nil)), add(named(nil))); len(got) != 0 {
		t.Errorf("no move added: %q, want nothing", got)
	}
	if got := said(Basic(), add(Basic())); len(got) != 0 {
		t.Errorf("no coordinators named: %q, want nothing", got)
	}
}
