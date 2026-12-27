package ticket_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// rollup reads an arc's rollup on ticket.get and on snapshot.get as lead,
// and checks the two agree.
func (w *world) rollup(arc string) *api.ArcRollup {
	w.t.Helper()
	got := w.get(w.lead, arc, nil).Rollup
	var s api.Snapshot
	w.lead.CallQuery("snapshot.get", apitest.P{"key": arc}, nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &s)
	if got == nil || s.Rollup == nil || core.EncodedLen(got) != core.EncodedLen(s.Rollup) {
		w.t.Fatalf("%s's rollup: ticket.get %+v, snapshot.get %+v; want one, the same on both", arc, got, s.Rollup)
	}
	return got
}

// TestChildBeforeApprovalFlagged (R238, B1-G25; guard child_before_plan):
// an arc's rollup flags a child created before its plan's first approval,
// and counts one created after it from none of its items as added after
// the plan; a child made from a plan item after the approval is neither.
// The rollup counts by state category, lists the blocked children with
// who owes them, is uphill while a child waits on a person and downhill
// once only building is left, and quiet after 24 hours with no change.
func TestChildBeforeApprovalFlagged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("plan-review", "Checkout redesign")
		item := w.planItem(arc, "Totals for gift cards", "A gift card with a code totals right")
		early := w.child(arc, "Gift card totals, early")
		if got := w.rollup(arc); got.MadeBeforeApproval != 1 || got.AddedAfterPlan != 0 {
			t.Errorf("before the approval: made_before_approval %d, added_after_plan %d; want 1, 0", got.MadeBeforeApproval, got.AddedAfterPlan)
		}
		w.lead.Call("ticket.transition", apitest.P{"key": arc}, body{"to": "building", "expected_version": w.version(arc)}).
			WantStatus(t, http.StatusOK)
		w.create(w.lead, apitest.PA, body{"title": "Gift card totals", "parent": arc, "fields": body{"from_item": item}})
		late := w.child(arc, "Gift card refunds")
		got := w.rollup(arc)
		if got.MadeBeforeApproval != 1 || got.AddedAfterPlan != 1 {
			t.Errorf("after the approval: made_before_approval %d, added_after_plan %d; want 1, 1", got.MadeBeforeApproval, got.AddedAfterPlan)
		}
		n := 0
		for cat, k := range got.States {
			if cat != "backlog" && cat != "ready" {
				t.Errorf("states %v: a category %q; want only the config's first", got.States, cat)
			}
			n += k
		}
		if n != 3 || got.Hill != "downhill" || len(got.Blocked) != 0 || got.Quiet {
			t.Errorf("rollup %+v; want 3 children by category, downhill, none blocked, not quiet", got)
		}
		w.setState(arc, "plan-review")
		w.move(w.lead, arc, "building", nil)
		if got := w.rollup(arc); got.MadeBeforeApproval != 1 || got.AddedAfterPlan != 1 {
			t.Errorf("approved a second time: made_before_approval %d, added_after_plan %d; want 1, 1, by the first approval", got.MadeBeforeApproval, got.AddedAfterPlan)
		}

		w.lead.Call("wait.add", apitest.P{"key": late}, body{"idempotency_key": "rollup-wait", "kind": "actor",
			"target": "dev-1"}).WantStatus(t, http.StatusCreated)
		got = w.rollup(arc)
		if len(got.Blocked) != 1 || !strings.HasSuffix(got.Blocked[0].Key, strings.TrimPrefix(late, apitest.PA)) ||
			got.Blocked[0].OwedBy != "dev-1" || got.Hill != "uphill" {
			t.Errorf("with %s waiting on dev-1: blocked %+v, hill %q; want %s owed by dev-1, uphill", late, got.Blocked, got.Hill, late)
		}
		last := w.get(w.lead, late, nil).Ticket.Changed.At
		for _, later := range []int64{ticket.RollupQuietMs - 60_000, ticket.RollupQuietMs + 60_000} {
			s, err := ticket.SnapshotAt(context.Background(), w.Store().R, w.WS(apitest.PA), last+later, arc,
				&core.Actor{Handle: "lead", Kind: core.KindHuman}, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if want := later > ticket.RollupQuietMs; s.Rollup == nil || s.Rollup.Quiet != want {
				t.Errorf("%d ms with no change: rollup %+v; want quiet %v", later, s.Rollup, want)
			}
		}
		if w.get(w.lead, early, nil).Rollup != nil {
			t.Errorf("%s, no arc, has a rollup", early)
		}
	})
}

// TestRollupOffered: an arc's rollup counts the children agents are
// offered, as an agent's claim under the arc judges ready work: a ready
// child and an active one nobody holds; not a ready one with an open wait
// or one an agent holds, nor one in backlog or a smaller arc.
func TestRollupOffered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout")
		ready, waiting, held, active := w.child(arc, "Fix the total"), w.child(arc, "Fix the tax"), w.child(arc, "Fix the refund"), w.child(arc, "Fix the receipt")
		w.child(arc, "Fix the coupon")
		smaller := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": arc})
		for _, k := range []string{ready, waiting, held} {
			w.setState(k, "ready")
		}
		w.setState(active, "in-progress")
		w.setState(smaller, "building")
		if got := w.rollup(arc); got.Offered != 4 {
			t.Errorf("three ready, one active, none withheld: offered %d; want 4", got.Offered)
		}
		w.lead.Call("wait.add", apitest.P{"key": waiting}, body{"idempotency_key": "offered-wait", "kind": "actor", "target": "dev-1"}).
			WantStatus(t, http.StatusCreated)
		w.changeFocus(body{"now": []body{{"arc": arc}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl.Call("claim.take", apitest.P{"key": held}, body{}).WantSuccess(t)
		if got := w.rollup(arc); got.Offered != 2 || got.States["ready"] != 3 {
			t.Errorf("%s waiting on dev-1 and %s held by impl-1: offered %d, states %v; want 2 offered, 3 ready", waiting, held, got.Offered, got.States)
		}
	})
}

// TestRollupBudget (CMA-G2; B2-G22): the rollup at its largest, six
// categories, five blocked children with 29-character keys and every
// count at five digits, is within 800 bytes, whether each child is owed
// by 40 characters or waits on a decision with a 30-character key (a row
// carries one or the other, TestRollupBlockedByDecision).
func TestRollupBudget(t *testing.T) {
	key := "ABCDEFGHIJ-" + strings.Repeat("9", 18)
	for _, row := range []api.ArcBlockedChild{{Key: key, OwedBy: "role:" + strings.Repeat("r", ticket.RollupOwedBy-5)},
		{Key: key, Decision: "ABCDEFGHIJ-D" + strings.Repeat("9", 18)}} {
		r := api.ArcRollup{States: map[string]int{}, Offered: 99999, BlockedCount: 99999, AddedAfterPlan: 99999, OnDroppedStep: 99999, MadeBeforeApproval: 99999,
			Hill: "downhill", Quiet: true, LastAt: 9999999999999}
		for _, c := range []string{"backlog", "ready", "active", "review", "done", "closed"} {
			r.States[c] = 99999
		}
		for i := 0; i < ticket.RollupBlocked; i++ {
			r.Blocked = append(r.Blocked, row)
		}
		if n := core.EncodedLen(&r); n > ticket.RollupMaxBytes {
			t.Errorf("the rollup at its largest, rows like %+v: %d bytes; want at most %d", row, n, ticket.RollupMaxBytes)
		} else {
			t.Logf("the rollup at its largest, rows like %+v: %d bytes", row, n)
		}
	}
}

// TestArcQuietReadsEveryEvent (R239, B1-G27): an arc's quiet spell ends
// with the latest event on the arc or a child, not only its last change:
// an entry on a child, and a claim taken on one, whose events leave the
// child's updated_seq.
func TestArcQuietReadsEveryEvent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout")
		kid := w.child(arc, "Fix the total")
		w.Advance(25 * time.Hour)
		if !w.rollup(arc).Quiet {
			t.Errorf("25 hours with no event: not quiet")
		}
		w.appendEntry(dev, kid, body{"type": "note", "body": "Looking at the totals."})
		if w.rollup(arc).Quiet {
			t.Errorf("an entry on %s now: quiet", kid)
		}
		w.Advance(25 * time.Hour)
		dev.Call("claim.take", apitest.P{"key": kid}, body{}).WantSuccess(t)
		if w.rollup(arc).Quiet {
			t.Errorf("a claim taken on %s now, its last change 25 hours ago: quiet", kid)
		}
	})
}

// TestArcRollupLastAt (R410): an arc's rollup gives the time of the newest
// event on the arc or a direct child, as quiet reads them: an entry on a
// child, then a claim taken on one, whose events leave its updated_seq.
func TestArcRollupLastAt(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout")
		kid := w.child(arc, "Fix the total")
		w.Advance(3 * time.Hour)
		w.appendEntry(dev, kid, body{"type": "note", "body": "Looking at the totals."})
		if got, want := w.rollup(arc).LastAt, w.Clock.NowMs(); got != want {
			t.Errorf("an entry on %s now: last_at %d; want %d", kid, got, want)
		}
		w.Advance(2 * time.Hour)
		dev.Call("claim.take", apitest.P{"key": kid}, body{}).WantSuccess(t)
		if got, want := w.rollup(arc).LastAt, w.Clock.NowMs(); got != want {
			t.Errorf("a claim taken on %s now: last_at %d; want %d", kid, got, want)
		}
	})
}
