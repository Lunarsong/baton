package ticket_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestStepMoveByArcWriter (R405; guard step_lease): whoever may write a
// ticket's arc moves the ticket between the arc's steps without holding
// it, agents included: the arc's holder moves and clears the step of a
// ticket another agent holds, and the holder hears each move. Any other
// field in the same update keeps the ticket's lease, and an agent that
// may write neither is refused, told who moves a held ticket.
func TestStepMoveByArcWriter(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		w.changeFocus(body{"now": []body{{"arc": f.arc}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl.Call("claim.take", apitest.P{"key": f.child}, body{}).WantSuccess(t)
		planner := w.Agent("plan-1", "box-p", "coordinator")
		planner.Call("claim.take", apitest.P{"key": f.arc}, body{}).WantSuccess(t)
		var head api.EventReadOut
		w.lead.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {"0"}, "limit": {"1"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &head)

		w.moveStep(planner, f.child, f.b).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != f.b {
			t.Errorf("after the arc holder's move: from_item %v; want %s", got, f.b)
		}
		w.moveStep(planner, f.child, nil).WantStatus(t, http.StatusOK)
		var page api.EventReadOut
		impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {strconv.FormatInt(head.HeadSeq, 10)},
			"addressed_to": {"me"}, "limit": {"500"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		heard := 0
		for _, e := range page.Events {
			if e.Type == "ticket.updated" && e.Object == f.child && e.Actor.Handle == "plan-1" {
				heard++
			}
		}
		if heard != 2 {
			t.Errorf("the holder's addressed_to=me reads %d of the arc holder's two moves of %s; want both", heard, f.child)
		}

		// Another field in the same update keeps the ticket's lease.
		r := planner.Call("ticket.update", apitest.P{"key": f.child}, body{"expected_version": w.version(f.child),
			"fields": body{"from_item": f.c, "severity": "high"}})
		r.WantProblem(t, http.StatusConflict, problem.CodeNotHolder)

		// An agent that holds neither is refused, told who moves it.
		other := w.Agent("plan-2", "box-q", "coordinator")
		r = w.moveStep(other, f.child, f.c)
		p := r.WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		for _, s := range []string{f.arc, "holder", "person"} {
			if !strings.Contains(p.Detail+" "+p.Fix, s) {
				t.Errorf("an agent holding neither: %q / %q does not say %q", p.Detail, p.Fix, s)
			}
		}
		if strings.Contains(p.Fix, "claim the ticket first") {
			t.Errorf("an agent holding neither: the fix %q says to claim the held ticket", p.Fix)
		}
		if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != nil {
			t.Errorf("after the refusals: from_item %v; want none", got)
		}
	})
}

// TestStepMoveByStepOwner (R405; guard step_owner): an agent that may
// item.update a step, its owner or a holder of its role, moves onto it a
// ticket another agent holds, without the claim of the ticket or of its
// arc, unheld in Building, an active state. Onto a step it may not edit,
// or off its step with null, the arc's lease refuses it, saying who moves
// a held ticket.
func TestStepMoveByStepOwner(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		w.changeFocus(body{"now": []body{{"arc": f.arc}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl.Call("claim.take", apitest.P{"key": f.child}, body{}).WantSuccess(t)
		planner := w.Agent("plan-2", "box-q", "coordinator")
		for id, owner := range map[string]string{f.b: "plan-2", f.c: "role:coordinator", f.d: "impl-1"} {
			w.lead.Call("item.update", apitest.P{"key": f.arc, "id": id}, body{"expected_version": 1, "fields": body{"owner": owner}}).
				WantStatus(t, http.StatusOK)
		}

		for _, to := range []string{f.b, f.c} {
			w.moveStep(planner, f.child, to).WantStatus(t, http.StatusOK)
			if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != to {
				t.Errorf("after the move by the step's owner: from_item %v; want %s", got, to)
			}
		}
		// A level down, held too: its arc is the nearest above it, not its parent.
		grand := w.create(w.lead, apitest.PA, body{"title": "Gift card totals, the tests", "parent": f.child})
		w.Agent("impl-2", "box-m", "implementer", apitest.WithScopes("read", "write")).Call("claim.take", apitest.P{"key": grand}, body{}).WantSuccess(t)
		w.moveStep(planner, grand, f.b).WantStatus(t, http.StatusOK)

		// A step it may not edit, or none: the arc's lease refuses.
		for what, to := range map[string]any{"onto another's step": f.d, "off its step": nil} {
			r := w.moveStep(planner, f.child, to)
			p := r.WantProblem(t, http.StatusConflict, problem.CodeClaimRequired)
			for _, s := range []string{f.arc, "owner", "holder", "person"} {
				if !strings.Contains(p.Detail+" "+p.Fix, s) {
					t.Errorf("%s: %q / %q does not say %q", what, p.Detail, p.Fix, s)
				}
			}
		}
		if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != f.c {
			t.Errorf("after the refusals: from_item %v; want %s", got, f.c)
		}
	})
}
