package claim_test

import (
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestClaimTakeWarnsUnmoved (R382, R384): an agent's claim.take without
// move_to on a ticket in a ready state answers with a warning,
// claimed_unmoved, whose detail names the move_to into the active state
// and the ticket's version, and that fix moves it; in Basic's backlog it
// names the move into ready first. A claim with move_to, and a person's
// claim, carry none; the claim is taken either way.
func TestClaimTakeWarnsUnmoved(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()

		key := newTicket(t, w, 1)
		move(t, lead, key, 1, "ready")
		var c api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &c)
		if c.Claim == "" || len(c.Warnings) != 1 || c.Warnings[0].Code != api.BehindClaimed || c.Warnings[0].Field != "move_to" ||
			!strings.Contains(c.Warnings[0].Detail, fmt.Sprintf(`claim.take again with move_to "in-progress" and expected_version %d`, c.Ticket)) {
			t.Fatalf("an agent's claim in ready without move_to: %+v", c)
		}
		var fixed api.ClaimOut
		take(a, key, body{"move_to": "in-progress", "expected_version": c.Ticket}).WantSuccess(t).JSON(t, &fixed)
		var tk api.TicketGetOut
		a.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &tk)
		if len(fixed.Warnings) != 0 || tk.Ticket.State != "in-progress" {
			t.Fatalf("the warning's fix: %+v, state %s", fixed, tk.Ticket.State)
		}

		backlog := newTicket(t, w, 2)
		var b api.ClaimOut
		take(a, backlog, nil).WantSuccess(t).JSON(t, &b)
		if len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0].Detail,
			fmt.Sprintf(`ticket.transition to "ready" with expected_version %d, then claim.take again with move_to "in-progress"`, b.Ticket)) {
			t.Fatalf("an agent's claim in backlog without move_to: %+v", b)
		}

		moved := newTicket(t, w, 3)
		move(t, lead, moved, 1, "ready")
		var m api.ClaimOut
		take(a, moved, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t).JSON(t, &m)
		person := newTicket(t, w, 4)
		move(t, lead, person, 1, "ready")
		var p api.ClaimOut
		take(lead, person, nil).WantSuccess(t).JSON(t, &p)
		if len(m.Warnings) != 0 || len(p.Warnings) != 0 || p.Claim == "" {
			t.Fatalf("a claim with move_to: %+v; a person's claim: %+v", m, p)
		}
	})
}
