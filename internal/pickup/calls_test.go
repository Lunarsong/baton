package pickup_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/pickup"
	"baton/internal/store"
	"baton/internal/testenv"
)

// assignedRecord reads the world's assigned record for impl-1: its state,
// how it was picked up, its person's id and its note.
func (x *world) assignedRecord() (state, how, person, note string) {
	x.t.Helper()
	if err := x.w.Store().R.QueryRowContext(context.Background(), `SELECT state, picked_up_how, person_id, note FROM pickup
		WHERE item_kind = 'assigned' AND agent_id = ?`, x.w.ActorID("impl-1")).Scan(&state, &how, &person, &note); err != nil {
		x.t.Fatal(err)
	}
	return state, how, person, note
}

// TestWaitCloseReopens: an assigned record closed because a wait opened
// on its ticket waits again once the wait closes, its clock from the
// close, and is sent on at assigned_s after it.
func TestWaitCloseReopens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		var w api.WaitAddOut
		x.w.Lead().Call("wait.add", apitest.P{"key": x.key}, body{"idempotency_key": "pk:wait", "kind": "actor", "target": "ana",
			"reason": "Needs ana's word on the total"}).WantSuccess(t).JSON(t, &w)
		x.sweepAfter(time.Minute)
		if state, _, _, _ := x.assignedRecord(); state != api.PickupClosed {
			t.Fatalf("with a wait open, the record is %s; want closed", state)
		}
		x.w.Clock.Idle(time.Minute)
		closed := x.w.Clock.NowMs()
		x.w.Lead().Call("wait.close", apitest.P{"key": x.key, "id": w.Wait.ID}, body{"expected_version": w.Wait.Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.impl)[id]; it.State != api.PickupWaiting || it.ClockFrom != closed || it.DueAt != closed+600_000 {
			t.Fatalf("after the wait closed, impl-1's item is %+v; want waiting, its clock from the close (%d)", it, closed)
		}
		x.sweepAfter(10 * time.Minute)
		if got := x.ticket().Assignees; !slices.Equal(got, []string{apitest.LeadHandle}) {
			t.Fatalf("assignees %v; want the lead, assigned_s after the wait closed", got)
		}
	})
}

// TestReviewSubmitPicksUp: the agent's review.submit on a ticket in
// review that is assigned to it picks it up, with no claim: the record
// closes, picked up by review, at the next sweep, and nothing is sent on.
func TestReviewSubmitPicksUp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"review_s": 600})
		x.ready("impl-1")
		x.exec(`UPDATE ticket SET state = 'in-review', state_entered_at = ? WHERE id = ?`, x.w.Clock.NowMs(), x.ticketID())
		x.sweepAfter(time.Minute)
		x.impl.Call("review.submit", apitest.P{"key": x.key}, body{"idempotency_key": "pk:review", "verdict": "READY",
			"body": "The total is the net one."}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if state, how, _, _ := x.assignedRecord(); state != api.PickupClosed || how != "review" {
			t.Fatalf("after impl-1's review the record is %s, picked up by %q; want closed, by review", state, how)
		}
		x.sweepAfter(10 * time.Minute)
		if got := x.ticket().Assignees; !slices.Equal(got, []string{"impl-1"}) {
			t.Fatalf("assignees %v; want impl-1 still", got)
		}
	})
}

// TestPersonResolvedAtDue: the agent's person is found at the due time,
// not when the record opened: the item goes to the person responsible
// for the agent then.
func TestPersonResolvedAtDue(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.runBy("box-a", "ana", 1)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		x.runBy("box-a", apitest.LeadHandle, 1)
		x.sweepAfter(10 * time.Minute)
		if got := x.ticket().Assignees; !slices.Equal(got, []string{apitest.LeadHandle}) {
			t.Fatalf("assignees %v; want the lead, the agent's person at the due time", got)
		}
		if it := x.inbox(x.ana)[id]; it.Object != "" {
			t.Fatalf("ana, no longer the agent's person, has %+v", it)
		}
	})
}

// TestPersonLeftBeforeDue: when the agent's person left the workspace
// before the due time and no other person qualifies, the record closes
// with a note, and nobody is told: not the person who left.
func TestPersonLeftBeforeDue(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.runBy("box-a", "ana", 1)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		x.exec(`DELETE FROM membership WHERE actor_id = ?`, x.w.ActorID("ana"))
		x.sweepAfter(11 * time.Minute)
		if state, _, person, note := x.assignedRecord(); state != api.PickupClosed || person != "" || !strings.Contains(note, "no person") {
			t.Fatalf("the record is %s, person %q, note %q; want closed with no person and a note saying so", state, person, note)
		}
		if it := x.inbox(x.ana)[id]; it.Object != "" {
			t.Fatalf("ana, who left, has %+v", it)
		}
		if got := x.ticket().Assignees; !slices.Equal(got, []string{"impl-1"}) {
			t.Fatalf("assignees %v; want impl-1 still", got)
		}
	})
}

// why is the why of the first event of type typ addressed to c.
func (x *world) why(c *apitest.Client, typ string) string {
	x.t.Helper()
	var out api.EventReadOut
	c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"addressed_to": {"me"}, "after": {"0"}}, nil).
		WantStatus(x.t, http.StatusOK).JSON(x.t, &out)
	for _, e := range out.Events {
		if e.Type == typ {
			return e.Why
		}
	}
	return ""
}

// team is impl-1's connection row on Team, as the lead lists it.
func (x *world) team() api.ConnectionRow {
	x.t.Helper()
	var out api.ConnectionListOut
	x.w.Lead().Call("connection.list", nil, nil).WantStatus(x.t, http.StatusOK).JSON(x.t, &out)
	for _, r := range out.Connections {
		if r.Agent == "impl-1" {
			return r
		}
	}
	x.t.Fatalf("the lead's connection.list has no row for impl-1: %+v", out.Connections)
	return api.ConnectionRow{}
}

// TestPassedReadSide: an item not picked up in time reads as such where
// each party looks: Team's row counts it waiting, then overdue; the
// person's wake says it was passed to them, the agent's and the asker's
// that it was not picked up; the agent's digest lists it under
// passed_on.
func TestPassedReadSide(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(time.Minute)
		if r := x.team(); r.WaitingPickup != 1 || r.OverduePickup != 0 {
			t.Fatalf("before its time, impl-1's row counts %d waiting, %d overdue; want 1, 0", r.WaitingPickup, r.OverduePickup)
		}
		x.sweepAfter(10 * time.Minute)
		if r := x.team(); r.WaitingPickup != 0 || r.OverduePickup != 1 {
			t.Fatalf("once passed, impl-1's row counts %d waiting, %d overdue; want 0, 1", r.WaitingPickup, r.OverduePickup)
		}
		for c, want := range map[*apitest.Client]string{x.w.Lead(): "passed to you", x.impl: "not picked up", x.ana: "not picked up"} {
			if got := x.why(c, pickup.EventPassed); got != want {
				t.Fatalf("%s's pickup.passed says %q; want %q", c.Handle, got, want)
			}
		}
		var d api.Digest
		x.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if p := d.PassedOn; p.Count != 1 || len(p.Rows) != 1 || p.Rows[0].Entry != id || p.Rows[0].Ticket != x.key ||
			p.Rows[0].Why != "not picked up" || !strings.Contains(p.Rows[0].Text, "sent on to "+apitest.LeadHandle) || p.Call != "inbox.list" {
			t.Fatalf("impl-1's digest passed_on is %+v; want its question, sent on to the lead", p)
		}
		x.answer(x.w.Lead(), id, http.StatusCreated)
		x.sweepAfter(time.Minute)
		if r := x.team(); r.WaitingPickup != 0 || r.OverduePickup != 0 {
			t.Fatalf("once answered, impl-1's row counts %d waiting, %d overdue; want none", r.WaitingPickup, r.OverduePickup)
		}
	})
}
