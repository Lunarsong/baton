package workflow

import (
	"testing"

	"baton/internal/problem"
)

// TestRefusalsNameLabels (BAT-128, R367): a refused move names the states
// by their labels, the arc workflow's for an arc; a state with no label
// reads as its name; a target the workflow does not hold is named as sent;
// and a move to the state the ticket stands in says it is there already.
func TestRefusalsNameLabels(t *testing.T) {
	cfg, bare := Basic(), Basic()
	for i := range bare.Workflow.States {
		bare.Workflow.States[i].Label = ""
	}
	doing, twice := Basic(), Basic()
	doing.Workflow.States[2].Label = "Doing"
	twice.Workflow.States[2].Label, twice.Workflow.States[3].Label = "Doing", "Doing"
	arc := *cfg.ForType(cfg.ArcType())
	for _, c := range []struct {
		name  string
		cfg   Config
		state string
		to    string
		code  string
		want  string
	}{
		{"arc, no edge", arc, "idea", "building", problem.CodeTransitionNotAllowed, "PA-7 cannot move from Idea to Building."},
		{"arc, there already", arc, "to-shape", "to-shape", problem.CodeTransitionNotAllowed, "PA-7 is in To shape already."},
		{"arc, no state", arc, "idea", "ready", problem.CodeTransitionNotAllowed, `PA-7 cannot move from Idea to ready: the workflow has no state "ready".`},
		{"Basic", cfg, "backlog", "in-progress", problem.CodeTransitionNotAllowed, "PA-7 cannot move from Backlog to In progress."},
		{"no label", bare, "backlog", "done", problem.CodeTransitionNotAllowed, "PA-7 cannot move from backlog to done."},
		{"a label sent", doing, "ready", "doing", problem.CodeTransitionNotAllowed, `PA-7 cannot move from Ready to doing: the workflow has no state "doing"; did you mean "in-progress"?.`},
		{"Basic's label sent", cfg, "backlog", "Won't fix", problem.CodeTransitionNotAllowed, `PA-7 cannot move from Backlog to Won't fix: the workflow has no state "Won't fix"; did you mean "wont-fix"?.`},
		{"two states' label sent", twice, "ready", "Doing", problem.CodeTransitionNotAllowed, `PA-7 cannot move from Ready to Doing: the workflow has no state "Doing".`},
		{"arc, the claim", arc, "to-shape", "shaping", problem.CodeClaimRequired, "Moving PA-7 to Shaping needs your session's claim on it."},
	} {
		r := Evaluate(c.cfg, ticketIn(c.state, nil), Move{To: c.to}, agent, Facts{})
		got := ""
		for _, v := range r.Violations {
			if v.Code == c.code {
				got = v.Detail
			}
		}
		if got != c.want {
			t.Errorf("%s: %q; want %q (violations %v)", c.name, got, c.want, codes(r.Violations))
		}
	}
}
