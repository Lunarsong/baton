package pickup_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/pickup"
	"baton/internal/store"
	"baton/internal/testenv"
)

// ready moves the world's ticket to ready and assigns it to handles, as
// the lead.
func (x *world) ready(handles ...string) {
	x.t.Helper()
	x.w.Lead().Call("ticket.transition", apitest.P{"key": x.key}, body{"to": "ready", "expected_version": x.ticket().Version}).WantSuccess(x.t)
	x.w.Lead().Call("ticket.update", apitest.P{"key": x.key}, body{"assignees": handles, "expected_version": x.ticket().Version}).WantSuccess(x.t)
}

// ticketID is the world's ticket's id, an assigned item's object.
func (x *world) ticketID() string {
	x.t.Helper()
	var id string
	if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = 1",
		x.w.WS(apitest.PA)).Scan(&id); err != nil {
		x.t.Fatal(err)
	}
	return id
}

// ticket reads the world's ticket.
func (x *world) ticket() api.TicketView {
	x.t.Helper()
	var out struct {
		Ticket api.TicketView `json:"ticket"`
	}
	x.w.Lead().Call("ticket.get", apitest.P{"key": x.key}, nil).WantSuccess(x.t).JSON(x.t, &out)
	return out.Ticket
}

// TestUnclaimedTicketReassigned: on, a ready ticket assigned to impl-1
// and not claimed in its assigned time is reassigned to impl-1's person,
// the lead, and to nobody else: not impl-2, an agent in the same role,
// nor ana, impl-2's person (D112: the next is the agent's person only).
// It is sent once; the agent still sees it was passed.
func TestUnclaimedTicketReassigned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		impl2 := x.w.Agent("impl-2", "box-b", "implementer")
		x.runBy("box-b", "ana", 1)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(9 * time.Minute)
		if it := x.inbox(x.impl)[id]; it.Kind != api.PickupAssigned || it.State != api.PickupWaiting {
			t.Fatalf("before its time, impl-1's item is %+v; want an assigned item, waiting", it)
		}
		x.sweepAfter(2 * time.Minute)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed || it.PassedAt == 0 || it.Agent != "impl-1" {
			t.Fatalf("on, the lead's item is %+v; want passed", it)
		}
		if got := x.ticket().Assignees; !slices.Equal(got, []string{apitest.LeadHandle}) {
			t.Fatalf("assignees %v; want the lead alone", got)
		}
		if it := x.inbox(x.impl)[id]; it.State != api.PickupPassed {
			t.Fatalf("impl-1's item is %+v; want it to see the pass", it)
		}
		for _, c := range []*apitest.Client{impl2, x.ana} {
			if it := x.inbox(c)[id]; it.Object != "" {
				t.Fatalf("%s has the item %+v; only the agent's person is next", c.Handle, it)
			}
			if n := x.events(c, pickup.EventPassed); n != 0 {
				t.Fatalf("pickup.passed addressed to %s %d times", c.Handle, n)
			}
		}
		if n := x.events(x.w.Lead(), pickup.EventPassed); n != 1 {
			t.Fatalf("pickup.passed addressed to the lead %d times, want 1", n)
		}
	})
}

// TestAssignedOffTellsThenClaimCloses: off, an assigned ticket not
// claimed in two hours is told to the agent's person and stays the
// agent's; the agent's claim then closes the item.
func TestAssignedOffTellsThenClaimCloses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.ready("impl-1")
		id := x.ticketID()
		// impl-1 keeps its session (a session unseen 30 minutes ends) but
		// does not claim.
		for range 5 {
			x.sweepAfter(20 * time.Minute)
			x.inbox(x.impl)
		}
		x.sweepAfter(19 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.Object != "" {
			t.Fatalf("before two hours the lead has %+v", it)
		}
		x.sweepAfter(2 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupTold || it.ToldAt == 0 {
			t.Fatalf("off, the lead's item is %+v; want told", it)
		}
		if got := x.ticket().Assignees; !slices.Equal(got, []string{"impl-1"}) {
			t.Fatalf("off, assignees %v; want impl-1 still", got)
		}
		x.impl.Call("claim.take", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.impl)[id]; it.Object != "" {
			t.Fatalf("after impl-1's claim its inbox still has %+v", it)
		}
	})
}

// TestQuietTicketIsNotOffered (BAT-D121): while a ticket waits quiet for
// the agent whose claim ran out, nobody is told that the agent did not
// pick it up; its clock starts when the quiet hours, here 4, are over and
// it goes back to ready. Guard pickup_quiet_clock.
func TestQuietTicketIsNotOffered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.ready("impl-1")
		id := x.ticketID()
		x.impl.Call("claim.take", apitest.P{"key": x.key}, body{"move_to": "in-progress", "expected_version": x.ticket().Version}).WantSuccess(t)
		told := func() bool {
			x.w.RunJob(t, "claim.reap")
			x.sweepAfter(0)
			x.inbox(x.impl)
			return x.inbox(x.w.Lead())[id].Object != ""
		}
		// The claim's 15 minutes, 4 quiet hours, then pick-up's 2.
		for m := 20; m <= 6*60+10; m += 10 {
			if m == 20 {
				x.w.Clock.Advance(10 * time.Minute)
			}
			x.w.Clock.Advance(10 * time.Minute)
			if told() {
				t.Fatalf("the lead is told %d minutes after the claim, want none before 6 hours 15", m)
			}
		}
		x.w.Clock.Advance(10 * time.Minute)
		told()
		x.w.Clock.Advance(10 * time.Minute)
		if !told() {
			t.Error("two hours after the ticket went back to ready the lead is told nothing")
		}
	})
}

// TestUnassignedBeforeDueIsNotTold: an agent taken off its ticket before
// the due time leaves nothing to tell: its record closes, and its person
// is never told.
func TestUnassignedBeforeDueIsNotTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		x.w.Lead().Call("ticket.update", apitest.P{"key": x.key}, body{"assignees": []string{}, "expected_version": x.ticket().Version}).WantSuccess(t)
		for range 7 {
			x.sweepAfter(20 * time.Minute)
			if it := x.inbox(x.w.Lead())[id]; it.Object != "" {
				t.Fatalf("unassigned before its due time, the lead has %+v", it)
			}
		}
	})
}

// raise raises a decision addressed to impl-1 as ana, with fields, and
// returns its id.
func (x *world) raise(fields body) string {
	x.t.Helper()
	b := body{"idempotency_key": x.idem("raise"), "question": "Which total does the receipt show first?", "addressee": "impl-1",
		"options": []any{body{"key": "A", "label": "Net first", "explanation": "Net, then tax.", "trade_off": "Matches the till"},
			body{"key": "B", "label": "Gross first", "explanation": "Gross, then net.", "trade_off": "Matches the bank"}},
		"recommendation": body{"option": "A", "reason": "Matches the till."}}
	if fields != nil {
		b["fields"] = fields
	}
	var out api.DecisionRaiseOut
	x.ana.Call("decision.raise", apitest.P{"ws": apitest.PA}, b).WantStatus(x.t, http.StatusCreated).JSON(x.t, &out)
	var id string
	if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM decision WHERE workspace_id = ? AND ? = 'PA-D' || CAST(number AS TEXT)",
		x.w.WS(apitest.PA), out.Decision.Key).Scan(&id); err != nil {
		x.t.Fatal(err)
	}
	return id
}

// runBy makes person the responsible human of the connection with host
// label host, created n milliseconds after the world's first connection:
// the real operations' world confirms every connection as the lead.
func (x *world) runBy(host, person string, n int64) {
	x.t.Helper()
	if _, err := x.w.Store().W.ExecContext(context.Background(), `UPDATE connection SET responsible_human = ?,
		created_at = created_at + ? WHERE host_label = ?`, x.w.ActorID(person), n, host); err != nil {
		x.t.Fatal(err)
	}
}

// TestDecisionNoDeadlineToldOnly: on, a decision to an agent with no
// deadline, or one that keeps waiting at its deadline, is only told to
// the agent's person and never moves (D108); one that escalates at its
// deadline gets no record at all.
func TestDecisionNoDeadlineToldOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		later := x.w.Clock.NowMs() + (48 * time.Hour).Milliseconds()
		none := x.raise(nil)
		waits := x.raise(body{"default": body{"option": "A", "deadline": later, "on_deadline": api.OnDeadlineKeepWaiting}})
		moves := x.raise(body{"default": body{"option": "A", "deadline": later, "on_deadline": api.OnDeadlineEscalate}})
		x.sweepAfter(11 * time.Minute)
		x.sweepAfter(time.Minute)
		lead := x.inbox(x.w.Lead())
		for _, id := range []string{none, waits} {
			if it := lead[id]; it.Kind != api.PickupDecision || it.State != api.PickupTold || it.PassedAt != 0 {
				t.Fatalf("on, the lead's item for decision %s is %+v; want told, never passed", id, it)
			}
		}
		if it := x.inbox(x.impl)[moves]; it.Object != "" {
			t.Fatalf("a decision with a deadline that escalates has a record: %+v", it)
		}
		for _, c := range []*apitest.Client{x.w.Lead(), x.impl, x.ana} {
			if n := x.events(c, pickup.EventPassed); n != 0 {
				t.Fatalf("pickup.passed addressed to %s %d times; a decision never moves", c.Handle, n)
			}
		}
		if n := x.events(x.w.Lead(), pickup.EventTold); n != 2 {
			t.Fatalf("pickup.told addressed to the lead %d times, want 2", n)
		}
	})
}

// TestPersonIsNewestWriterConnection: an agent with several live
// connections has as its person the human of its newest connection whose
// human may write in the workspace: a viewer's newer connection is passed
// over.
func TestPersonIsNewestWriterConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.Agent("impl-1", "box-b", "implementer")
		vic := x.w.Human("vic", apitest.Viewer, apitest.PA)
		x.w.Agent("impl-1", "box-c", "implementer")
		x.runBy("box-b", "ana", 1)
		x.runBy("box-c", "vic", 2)
		id := x.ask(x.w.Lead(), "impl-1")
		x.sweepAfter(31 * time.Minute)
		if it := x.inbox(x.ana)[id]; it.State != api.PickupTold || it.Person != "ana" {
			t.Fatalf("ana's item is %+v; want told to ana, the newest connection's writing human", it)
		}
		for _, c := range []*apitest.Client{x.w.Lead(), vic} {
			if it := x.inbox(c)[id]; it.Object != "" {
				t.Fatalf("%s has %+v; only the newest writing person is told", c.Handle, it)
			}
		}
	})
}

// TestDueExactlyAtItsTime: an item is acted on at its due time, not a
// second before.
func TestDueExactlyAtItsTime(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(10*time.Minute - time.Second)
		if it := x.inbox(x.w.Lead())[id]; it.Object != "" {
			t.Fatalf("a second before its time the lead has %+v", it)
		}
		x.sweepAfter(time.Second)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed {
			t.Fatalf("at its time the lead's item is %+v; want passed", it)
		}
	})
}
