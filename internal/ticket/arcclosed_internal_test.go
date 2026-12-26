package ticket

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"baton/internal/workflow"
)

// TestBuiltMoves (BAT-283): the move that a person's tickets_closed line
// names, for each workflow and state of testdata/built_moves.json, over
// which the web's test of the project page's button runs too.
func TestBuiltMoves(t *testing.T) {
	raw, err := os.ReadFile("testdata/built_moves.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name, State, To string
			Workflow        workflow.Workflow
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) == 0 {
		t.Fatalf("%d cases: %v", len(fixture.Cases), err)
	}
	for _, c := range fixture.Cases {
		sp := &space{Config: workflow.Config{ArcWorkflow: &c.Workflow}}
		to := ""
		if slices.Contains(buildingStates(sp.forType("")), any(c.State)) {
			to = closedMove(sp, c.State, true)
		}
		if to != c.To {
			t.Errorf("%s: from %s the line names %q, want %q", c.Name, c.State, to, c.To)
		}
	}
}
