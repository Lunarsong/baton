package ticket_test

import (
	"context"
	"slices"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcWalkVerifies (the integrity check over real arc moves): an arc walked through its
// workflow by real moves only, never a row written behind the events,
// passes every check of the app and baton audit verify's after each
// stage: filed as an idea, to shape in Next, claimed and shaped by a
// planner with plan items, its plan approved into Now, children made
// from its plan items and claimed, the plan sent back to shaping while an
// agent holds work under it, approved again, paused and resumed through
// focus.change, its children done, then checked and done. Each stage
// writes the events it names, so none passes for want of them.
func TestArcWalkVerifies(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		planner := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		_, since := w.eventTypesAfter(apitest.PA, 0)
		stage := func(name string, kinds ...string) {
			t.Helper()
			var got []string
			got, since = w.eventTypesAfter(apitest.PA, since)
			for _, k := range kinds {
				if !slices.Contains(got, k) {
					t.Errorf("%s: no %s among its events %q", name, k, got)
				}
			}
			w.Check(t)
			w.Audit(t)
			if t.Failed() {
				t.Fatalf("after %s: the checks fail", name)
			}
		}

		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		stage("an idea", "ticket.created")

		w.move(w.lead, arc, "to-shape", nil)
		w.changeFocus(body{"next": []body{{"arc": arc}}})
		stage("to shape, in Next", "ticket.transitioned", "focus.changed")

		planner.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		w.move(planner, arc, "shaping", nil)
		totals := w.planItem(arc, "Totals for gift cards", "A gift card with a code totals right")
		receipts := w.planItem(arc, "Receipts list the gift card", "")
		w.move(planner, arc, "plan-review", nil)
		stage("shaped by a planner", "claim.taken", "item.added", "ticket.transitioned")

		w.move(w.lead, arc, "building", body{"place": "now:1"})
		stage("the plan approved into Now", "ticket.transitioned", "focus.changed")

		first := w.create(w.lead, apitest.PA, body{"title": "Gift card totals", "parent": arc, "fields": body{"from_item": totals}})
		second := w.create(w.lead, apitest.PA, body{"title": "Gift card on the receipt", "parent": arc, "fields": body{"from_item": receipts}})
		w.walk(w.lead, first, "ready")
		w.walk(w.lead, second, "ready")
		impl.Call("claim.take", apitest.P{"key": first}, body{}).WantSuccess(t)
		stage("children from plan items, one claimed", "ticket.created", "claim.taken")

		w.move(w.lead, arc, "shaping", body{"reason": "The plan leaves out refunds."})
		stage("the plan sent back to shaping", "ticket.transitioned", "ticket.sent_back")

		w.move(planner, arc, "plan-review", nil)
		w.move(w.lead, arc, "building", nil)
		stage("the plan approved again", "ticket.transitioned")

		w.changeFocus(body{"paused": []body{{"arc": arc}}})
		stage("paused", "focus.changed")
		w.changeFocus(body{"now": []body{{"arc": arc}}})
		stage("resumed", "focus.changed")

		w.walk(impl, first, "done")
		impl.Call("claim.take", apitest.P{"key": second}, body{}).WantSuccess(t)
		w.walk(impl, second, "done")
		stage("its children done", "ticket.transitioned")

		w.move(w.lead, arc, "checking", nil)
		w.move(w.lead, arc, "done", nil)
		stage("checked and done", "ticket.transitioned")
		if got := w.get(w.lead, arc, nil).Ticket.State; got != "done" {
			t.Errorf("the arc ends in %s; want done", got)
		}
	})
}

// eventTypesAfter reads the types of ws's events after seq, oldest first,
// and the last seq read (seq when there are none).
func (w *world) eventTypesAfter(ws string, seq int64) ([]string, int64) {
	w.t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), "SELECT seq, type FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq",
		w.WS(ws), seq)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&seq, &s); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out, seq
}
