package pickup_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// exec runs a statement on the world's store.
func (x *world) exec(q string, args ...any) {
	x.t.Helper()
	if _, err := x.w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
		x.t.Fatal(err)
	}
}

// records counts the world's pick-up records of kind in state.
func (x *world) records(kind, state string) int {
	x.t.Helper()
	var n int
	if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM pickup WHERE item_kind = ? AND state = ?",
		kind, state).Scan(&n); err != nil {
		x.t.Fatal(err)
	}
	return n
}

// TestReviewAssignedPassesAtReviewTime: a ticket in a review state that
// is assigned to an agent and that nobody holds goes the assigned way,
// with the review time from its move into review, though the agent's
// earlier record was closed by its claim: on, it is reassigned to the
// agent's person review_s after the move.
func TestReviewAssignedPassesAtReviewTime(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 7200, "review_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		x.impl.Call("claim.take", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if n := x.records(api.PickupAssigned, api.PickupClosed); n != 1 {
			t.Fatalf("after impl-1's claim, %d closed assigned records; want 1", n)
		}
		// The claim ended, and the ticket went back to ready, before the work
		// began: the lead starts it again and moves it into review, so the
		// review is impl-1's to give.
		x.w.Clock.Idle(time.Minute)
		x.exec(`UPDATE claim SET state = 'released', ended_at = ? WHERE ticket_id = ? AND state = 'active'`, x.w.Clock.NowMs(), id)
		// A claim moves the ticket into work only where claim_moves is on;
		// either way the lead brings it back to ready first.
		if cur := x.ticket(); cur.State != "ready" {
			x.w.Lead().Call("ticket.transition", apitest.P{"key": x.key}, body{"to": "ready", "expected_version": cur.Version}).WantSuccess(t)
		}
		x.w.Clock.Idle(time.Minute)
		x.w.Lead().Call("ticket.transition", apitest.P{"key": x.key}, body{"to": "in-progress", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.w.Clock.Idle(time.Minute)
		at := x.w.Clock.NowMs()
		x.exec(`UPDATE ticket SET state = 'in-review', state_entered_at = ? WHERE id = ?`, at, id)
		x.sweepAfter(9 * time.Minute)
		if it := x.inbox(x.impl)[id]; it.Kind != api.PickupAssigned || it.State != api.PickupWaiting || it.ClockFrom != at || it.DueAt != at+600_000 {
			t.Fatalf("in review, impl-1's item is %+v; want waiting, its clock from the move (%d), due review_s after it", it, at)
		}
		x.sweepAfter(2 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed {
			t.Fatalf("the lead's item is %+v; want passed at review_s", it)
		}
		if got := x.ticket().Assignees; !slices.Equal(got, []string{apitest.LeadHandle}) {
			t.Fatalf("assignees %v; want the lead", got)
		}
	})
}

// TestReviewOwnWorkGetsNoRecord: an agent that held its ticket since the
// work began, moved it into review and released it is still its
// assignee, but the review is not its to give: it gets no assigned
// record, so nobody hears it did not pick up its own review, and the
// ticket is not reassigned to its person.
func TestReviewOwnWorkGetsNoRecord(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 7200, "review_s": 600})
		x.ready("impl-1")
		x.sweepAfter(time.Minute)
		x.impl.Call("claim.take", apitest.P{"key": x.key}, body{"move_to": "in-progress", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if n := x.records(api.PickupAssigned, api.PickupClosed); n != 1 {
			t.Fatalf("after impl-1's claim, %d closed assigned records; want 1", n)
		}
		x.impl.Call("ticket.transition", apitest.P{"key": x.key}, body{"expected_version": x.ticket().Version, "to": "in-review",
			"summary": body{"expected_version": 1, "status": "The net total shows; ready for review."}, "fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
			WantSuccess(t)
		x.impl.Call("claim.release", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		x.sweepAfter(20 * time.Minute)
		var open int
		if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM pickup WHERE state <> 'closed'").Scan(&open); err != nil || open != 0 {
			t.Fatalf("%d open records (%v); impl-1's own review gets none", open, err)
		}
		if got := x.ticket().Assignees; !slices.Equal(got, []string{"impl-1"}) {
			t.Fatalf("assignees %v; want impl-1 still", got)
		}
	})
}

// TestReviewerReleaseReopensRecord: the agent assigned a ticket's review
// that claims it in review and releases it without a review did none of
// the ticket's work: its record opens again from the claim's end (R481),
// and its person hears it was not picked up review_s later.
func TestReviewerReleaseReopensRecord(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		rev := x.w.Agent("rev-1", "box-b", "reviewer")
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 7200, "review_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		x.impl.Call("claim.take", apitest.P{"key": x.key}, body{"move_to": "in-progress", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.impl.Call("ticket.transition", apitest.P{"key": x.key}, body{"expected_version": x.ticket().Version, "to": "in-review",
			"summary": body{"expected_version": 1, "status": "The net total shows; ready for review."}, "fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
			WantSuccess(t)
		x.impl.Call("claim.release", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.w.Lead().Call("ticket.update", apitest.P{"key": x.key}, body{"assignees": []string{"rev-1"}, "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		rev.Call("claim.take", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		rev.Call("handoff.write", apitest.P{"key": x.key}, body{"idempotency_key": "ho-rev", "stopped_at": "Read the diff."}).WantSuccess(t)
		rev.Call("claim.release", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		at := x.w.Clock.NowMs()
		x.sweepAfter(time.Minute)
		if it := x.inbox(rev)[id]; it.Kind != api.PickupAssigned || it.State != api.PickupWaiting || it.ClockFrom != at {
			t.Fatalf("after rev-1's release its item is %+v; want assigned and waiting, its clock from the release (%d)", it, at)
		}
		x.sweepAfter(10 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed {
			t.Fatalf("eleven minutes after rev-1's release the lead's item is %+v; want passed", it)
		}
	})
}

// TestReviewByRoleGetsNoRecord: a ticket in review with no agent assignee
// gets no record: the review is owed by a role, and shows to everyone
// holding it already.
func TestReviewByRoleGetsNoRecord(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.exec(`UPDATE ticket SET state = 'in-review', state_entered_at = ? WHERE id = ?`, x.w.Clock.NowMs(), x.ticketID())
		x.sweepAfter(5 * time.Hour)
		var n int
		if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM pickup").Scan(&n); err != nil || n != 0 {
			t.Fatalf("%d records (%v); a review owed by a role has none", n, err)
		}
	})
}

// TestEditDoesNotRestartClock: an assigned ticket's clock runs from its
// assignment: an edit before the sweep first sees the ticket does not
// restart it, nor does one after.
func TestEditDoesNotRestartClock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 600})
		x.ready("impl-1")
		id, assigned := x.ticketID(), x.w.Clock.NowMs()
		x.w.Clock.Idle(5 * time.Minute)
		x.w.Lead().Call("ticket.update", apitest.P{"key": x.key}, body{"title": "Receipt total, net first", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.impl)[id]; it.State != api.PickupWaiting || it.ClockFrom > assigned {
			t.Fatalf("impl-1's item is %+v; want waiting, its clock from the assignment (%d), not the edit", it, assigned)
		}
		x.w.Lead().Call("ticket.update", apitest.P{"key": x.key}, body{"title": "Receipt total, tax shown", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(5 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed {
			t.Fatalf("eleven minutes after the assignment the lead's item is %+v; want passed", it)
		}
	})
}

// TestReassignUnderHumanOnlyAssignees: with human_only_fields naming
// assignees, the sweep still reassigns the ticket to the agent's person,
// as the person's own assignment of it would be allowed.
func TestReassignUnderHumanOnlyAssignees(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["human_only_fields"] = []string{"assignees"} })
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(11 * time.Minute)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed {
			t.Fatalf("the lead's item is %+v; want passed", it)
		}
		if got := x.ticket().Assignees; !slices.Equal(got, []string{apitest.LeadHandle}) {
			t.Fatalf("assignees %v; want the lead", got)
		}
	})
}

// TestDecisionToSeveralAgents: a decision addressed to two agents gets
// one record per agent, and the first answer, impl-2's, closes both.
func TestDecisionToSeveralAgents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		impl2 := x.w.Agent("impl-2", "box-b", "implementer", apitest.WithScopes("read", "write", "decide"))
		var out api.DecisionRaiseOut
		x.ana.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": x.idem("raise"),
			"question": "Which total does the receipt show first?", "kind": "technical", "addressees": []string{"impl-1", "impl-2"},
			"options": []any{body{"key": "A", "label": "Net first", "explanation": "Net, then tax.", "trade_off": "Matches the till"},
				body{"key": "B", "label": "Gross first", "explanation": "Gross, then net.", "trade_off": "Matches the bank"}},
			"recommendation": body{"option": "A", "reason": "Matches the till."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		x.sweepAfter(time.Minute)
		var id string
		for _, c := range []*apitest.Client{x.impl, impl2} {
			for obj, it := range x.inbox(c) {
				if it.Kind == api.PickupDecision && it.Agent == c.Handle {
					id = obj
				}
			}
		}
		if n := x.records(api.PickupDecision, api.PickupWaiting); n != 2 || id == "" {
			t.Fatalf("%d waiting decision records; want one for each agent", n)
		}
		impl2.Call("decision.answer", apitest.P{"key": out.Decision.Key}, body{"expected_version": 1, "kind": "option", "option": "A"}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		if n := x.records(api.PickupDecision, api.PickupClosed); n != 2 {
			t.Fatalf("after impl-2's answer %d decision records are closed; want both", n)
		}
		if it := x.inbox(x.impl)[id]; it.Object != "" {
			t.Fatalf("impl-1 still has %+v after impl-2's answer", it)
		}
	})
}

// TestReviewerRecordAfterReject: a reject back to review is no new
// review: the reviewer that claimed the ticket in the first round and
// released it did none of its work, so in the second round, still
// assigned, its record opens, from the reject, while the author that
// did the work still gets none.
func TestReviewerRecordAfterReject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		rev := x.w.Agent("rev-1", "box-b", "reviewer")
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 7200, "review_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		x.impl.Call("claim.take", apitest.P{"key": x.key}, body{"move_to": "in-progress", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		x.impl.Call("ticket.transition", apitest.P{"key": x.key}, body{"expected_version": x.ticket().Version, "to": "in-review",
			"summary": body{"expected_version": 1, "status": "The net total shows; ready for review."}, "fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
			WantSuccess(t)
		x.impl.Call("claim.release", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.w.Lead().Call("ticket.update", apitest.P{"key": x.key}, body{"assignees": []string{"impl-1", "rev-1"}, "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		rev.Call("claim.take", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		rev.Call("claim.release", apitest.P{"key": x.key}, body{}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		x.w.Lead().Call("ticket.transition", apitest.P{"key": x.key}, body{"to": "awaiting-approval", "expected_version": x.ticket().Version}).WantSuccess(t)
		x.sweepAfter(time.Minute)
		x.w.Lead().Call("ticket.transition", apitest.P{"key": x.key}, body{"to": "in-review", "expected_version": x.ticket().Version}).WantSuccess(t)
		at := x.w.Clock.NowMs()
		x.sweepAfter(time.Minute)
		if it := x.inbox(rev)[id]; it.Kind != api.PickupAssigned || it.State != api.PickupWaiting || it.ClockFrom != at {
			t.Fatalf("after the reject rev-1's item is %+v; want assigned and waiting, its clock from the reject (%d)", it, at)
		}
		if it, ok := x.inbox(x.impl)[id]; ok {
			t.Fatalf("after the reject impl-1 has item %+v; its own review gets none", it)
		}
	})
}

// TestReviewOwnWorkClosesOpenRecord: the assignee that moves its ticket
// straight into review with no claim did its work, so the record it had
// while the ticket waited is closed: the ticket is not reassigned to its
// person at the old record's due time, as it would be for an assignee
// that never picked it up. A claim that a sweep never saw ends the same.
func TestReviewOwnWorkClosesOpenRecord(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"assigned_s": 7200, "review_s": 600})
		x.ready("impl-1")
		id := x.ticketID()
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.impl)[id]; it.State != api.PickupWaiting {
			t.Fatalf("in ready impl-1's item is %+v; want waiting", it)
		}
		x.w.Clock.Idle(time.Minute)
		x.impl.Call("ticket.transition", apitest.P{"key": x.key}, body{"expected_version": x.ticket().Version, "to": "in-review",
			"summary": body{"expected_version": 1, "status": "Done before it was claimed; ready for review."}, "fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
			WantSuccess(t)
		x.sweepAfter(time.Minute)
		if it, ok := x.inbox(x.impl)[id]; ok {
			t.Fatalf("in review impl-1 has item %+v; its own review gets none", it)
		}
		x.sweepAfter(2 * time.Hour)
		if got := x.ticket().Assignees; !slices.Equal(got, []string{"impl-1"}) {
			t.Fatalf("assignees %v; want impl-1 still", got)
		}
	})
}
