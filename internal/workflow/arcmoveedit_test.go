package workflow

import "testing"

// TestArcMoveNeedsEdit (BAT-141): an arc's move needs the arcs permission
// at edit along a human-only edge, or out of a state the arcs approvers
// approve, and no other: an arc's own work moves, and any move of another
// type, even along the same edges, need none.
func TestArcMoveNeedsEdit(t *testing.T) {
	c := &Config{Workflow: ArcWorkflowSeed()}
	for _, m := range []struct {
		typ, from, to string
		want          bool
	}{
		{"arc", "idea", "to-shape", true}, {"arc", "plan-review", "building", true}, {"arc", "checking", "done", true},
		{"arc", "to-shape", "shaping", false}, {"arc", "shaping", "plan-review", false}, {"task", "idea", "to-shape", false},
	} {
		if got := c.ArcMoveNeedsEdit(m.typ, m.from, m.to); got != m.want {
			t.Errorf("ArcMoveNeedsEdit(%s, %s, %s) = %v; want %v", m.typ, m.from, m.to, got, m.want)
		}
	}
}
