package workflow

import (
	"strings"
	"testing"
)

// TestShapeMoveMissing: with agents_may_shape on, config.validate warns
// when the arc workflow in force has no move from idea to to-shape, the
// one move the switch opens, naming it; the seed's arc workflow has it, and
// with the switch off nothing is said.
func TestShapeMoveMissing(t *testing.T) {
	on, off := true, false
	shapeOf := func(cfg Config) []string {
		var got []string
		for _, v := range Warnings(cfg, nil) {
			if v.Code == "shape_move_missing" {
				got = append(got, v.Field+": "+v.Detail)
			}
		}
		return got
	}
	// sketch is the arc workflow with to-shape named sketch.
	sketch := func() *Workflow {
		wf := ArcWorkflowSeed()
		name := func(s string) string {
			if s == "to-shape" {
				return "sketch"
			}
			return s
		}
		for i := range wf.States {
			wf.States[i].Name = name(wf.States[i].Name)
		}
		for i := range wf.Transitions {
			wf.Transitions[i].To = name(wf.Transitions[i].To)
			for j := range wf.Transitions[i].From {
				wf.Transitions[i].From[j] = name(wf.Transitions[i].From[j])
			}
		}
		return &wf
	}
	seedOn := Basic()
	seedOn.AgentsMayShape = &on
	if got := shapeOf(seedOn); len(got) != 0 {
		t.Errorf("the seed's arc workflow with agents_may_shape on: %q, want no shape_move_missing", got)
	}
	named := Basic()
	named.AgentsMayShape, named.ArcWorkflow = &on, sketch()
	got := shapeOf(named)
	if len(got) != 1 || !strings.HasPrefix(got[0], "agents_may_shape: ") || !strings.Contains(got[0], `from "idea" to "to-shape"`) {
		t.Errorf("an arc workflow with no idea->to-shape and agents_may_shape on: %q, want one shape_move_missing on agents_may_shape naming the move", got)
	}
	named.AgentsMayShape = &off
	if got := shapeOf(named); len(got) != 0 {
		t.Errorf("agents_may_shape off: %q, want no shape_move_missing", got)
	}
}
