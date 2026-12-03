package workflow_test

import (
	"testing"

	"baton/internal/workflow"
)

// TestArcSeedRestore (BAT-D45 A; design section 4): the arc seed has four
// Restores out of Dropped, to Idea, To shape, Shaping and Building, each a
// person's, needing a reason, labelled restore, and opened to coordinators
// under reopen.
func TestArcSeedRestore(t *testing.T) {
	seed := workflow.ArcWorkflowSeed()
	cfg := workflow.Config{Workflow: seed}
	for _, to := range []string{"idea", "to-shape", "shaping", "building"} {
		e := cfg.Edge("dropped", to)
		if e == nil {
			t.Errorf("no move from dropped to %s", to)
			continue
		}
		if !e.Guards.HumanOnly || !e.Guards.RequiresReason || e.Label != "restore" {
			t.Errorf("dropped to %s: %+v, want a person's restore that needs a reason", to, *e)
		}
		if p := workflow.EdgePower(seed, "dropped", to); p != workflow.PowerReopen {
			t.Errorf("dropped to %s falls under %s, want %s", to, p, workflow.PowerReopen)
		}
	}
	for _, to := range []string{"plan-review", "checking", "done"} {
		if cfg.Edge("dropped", to) != nil {
			t.Errorf("a move from dropped to %s, an approval or done", to)
		}
	}
}
