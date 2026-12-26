package pickup_test

import (
	"context"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestBuiltProjectIsNotOfferedAgain (BAT-283): the agent assigned a project
// is told of it when its plan is approved into Building, as before, and once
// it has claimed the project there and its claim has ended, nobody is told
// that it did not pick it up: its tickets are where the work is. In
// Shaping, where its agent is still to plan it, the person hears. A new
// assignment in Building is offered. Guard pickup_built.
func TestBuiltProjectIsNotOfferedAgain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		lead, impl := x.w.Lead(), x.impl
		var out api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "arc", "type": "arc", "title": "Gift cards at checkout", "assignees": []string{"impl-1"}}).WantSuccess(t).JSON(t, &out)
		x.key = out.Ticket.Key
		var id string
		if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND type = 'arc'", x.w.WS(apitest.PA)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		move := func(c *apitest.Client, to string) {
			t.Helper()
			x.w.Clock.Advance(time.Second)
			c.Call("ticket.transition", apitest.P{"key": x.key}, body{"to": to, "expected_version": x.ticket().Version}).WantSuccess(t)
		}
		// lapse lets impl-1's claim run out, then waits past the quiet hours
		// and pick-up's, and says whether lead was told of the project.
		lapse := func() bool {
			t.Helper()
			told := false
			for range 30 {
				x.w.Clock.Advance(20 * time.Minute)
				x.w.RunJob(t, "claim.reap")
				x.sweepAfter(0)
				told = told || x.inbox(x.w.Lead())[id].Object != ""
			}
			return told
		}
		take := func(b body) {
			t.Helper()
			x.w.Clock.Advance(time.Second)
			impl = x.w.Agent("impl-1", "box-a", "implementer")
			impl.Call("claim.take", apitest.P{"key": x.key}, b).WantSuccess(t)
			x.sweepAfter(0) // sees the claim, which picks the project up
		}
		move(lead, "to-shape")
		take(body{"move_to": "shaping", "expected_version": x.ticket().Version})
		if !lapse() {
			t.Error("impl-1's claim ran out in Shaping: lead is told nothing")
		}
		take(body{})
		impl.Call("item.add", apitest.P{"key": x.key}, body{"idempotency_key": "step", "text": "Shoppers pay with a card", "done_when": "A shopper does"}).WantSuccess(t)
		move(impl, "plan-review")
		impl.Call("claim.release", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		move(lead, "building")
		x.sweepAfter(0)
		if x.inbox(x.w.Agent("impl-1", "box-a", "implementer"))[id].Object == "" {
			t.Error("its plan is approved: impl-1 is not told of its project")
		}
		take(body{})
		if lapse() {
			t.Error("impl-1's claim ran out in Building: lead is told that nobody picked the project up")
		}
		lead = x.w.Lead()
		for _, who := range [][]string{{}, {"impl-1"}} {
			x.w.Clock.Advance(time.Second)
			lead.Call("ticket.update", apitest.P{"key": x.key}, body{"assignees": who, "expected_version": x.ticket().Version}).WantSuccess(t)
		}
		if !lapse() {
			t.Error("assigned again in Building and not taken: lead is told nothing")
		}
	})
}
