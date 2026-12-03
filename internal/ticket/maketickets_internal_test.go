package ticket

import (
	"testing"

	"baton/internal/problem"
)

// TestRefusedOnceOtherProblem (R408): when the tickets made from the steps
// are refused for a reason other than a missing field, item.make_tickets's
// one refusal is the create's own detail after the steps it names, keeps
// the create's code and fix, and drops its fix_call, which makes one ticket.
func TestRefusedOnceOtherProblem(t *testing.T) {
	p := problem.InvalidReference("The label urgent is not in the config.", "Leave the label out.")
	p.FixCall = &problem.FixCall{Method: "POST", Path: "/v1/workspaces/PA/tickets"}
	for _, c := range []struct {
		ns    []int
		which string
	}{{[]int{4}, "step 4"}, {[]int{2, 3}, "steps 2 and 3"}, {[]int{1, 2, 3, 4, 5, 6}, "6 steps"}} {
		refused := make([]makeStep, len(c.ns))
		for i, n := range c.ns {
			refused[i] = makeStep{n: n}
		}
		q := refusedOnce(p, refused, "PA-5")
		if want := "No ticket is made from " + c.which + " of PA-5: The label urgent is not in the config."; q.Detail != want {
			t.Errorf("detail %q; want %q", q.Detail, want)
		}
		if q.Code != problem.CodeInvalidReference || q.Fix != "Leave the label out." || q.FixCall != nil {
			t.Errorf("%s: code %q, fix %q, fix_call %v; want invalid_reference, the create's fix and no fix_call", c.which, q.Code, q.Fix, q.FixCall)
		}
	}
	if p.FixCall == nil || p.Detail != "The label urgent is not in the config." {
		t.Errorf("the create's problem changed: %+v", p)
	}
}
