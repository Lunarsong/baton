package item_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// cardOf is key's card on PA's board.
func (w *world) cardOf(key string) api.Card {
	w.t.Helper()
	var b api.BoardGetOut
	w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &b)
	for _, col := range b.Columns {
		for _, c := range col.Cards {
			if c.Key == key {
				return c
			}
		}
	}
	w.t.Fatalf("%s has no card", key)
	return api.Card{}
}

// TestApprovedToDo (BAT-187; guard approved_to_do; fake clock): an approved
// ticket's open items are what is still to do. Its card counts them from the
// moment it is approved; a ticket in review with an open item, and an
// approved one with none, say nothing. After the hour its agent is told how
// many are left and to settle them before it closes the ticket. Settling the
// last takes the count off the card and names the move to done, not one back
// into review. After a day the person responsible for the agent reads how
// many are left.
func TestApprovedToDo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key, clear, review, later := w.ticket(w.lead, nil), w.ticket(w.lead, nil), w.ticket(w.lead, nil), w.ticket(w.lead, nil)
		w.walk(key, "approved")
		w.walk(clear, "approved")
		w.walk(review, "in-review")
		w.walk(later, "approved")
		it := w.item(w.lead, key, body{"text": "Hide the code in the plain-text email too", "owner": "impl-1"}).Item
		w.item(w.lead, review, body{"text": "Name the sender", "owner": "impl-1"})
		w.item(w.lead, later, body{"text": "Say what a refund costs", "owner": "impl-1"})
		w.item(w.lead, later, body{"text": "Round the total down", "owner": "impl-1"})
		for _, k := range []string{key, clear, review, later} {
			w.impl.Call("claim.release", apitest.P{"key": k}, body{})
		}
		if got, none, rev := w.cardOf(key).ToDo, w.cardOf(clear).ToDo, w.cardOf(review).ToDo; got != 1 || none != 0 || rev != 0 {
			t.Errorf("to_do is %d on the approved card with an open item, %d on the one with none, %d in review; want 1, 0, 0", got, none, rev)
		}
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		row := w.behindRow(w.impl, key)
		if row == nil || row.Code != api.BehindApproved || row.ToDo != 1 || row.What != key+" was approved, with 1 to do" ||
			row.Move != "do its open item, settle it, then move it to done" {
			t.Errorf("its agent reads %+v; want approved_unmoved with 1 to do, and to settle it first", row)
		}
		if row := w.behindRow(w.impl, clear); row == nil || row.ToDo != 0 || row.What != clear+" was approved and is not closed" ||
			row.Move != "move it to done; if more was asked, add that as an item first" {
			t.Errorf("with nothing to do its agent reads %+v; want it asked to close it", row)
		}
		w.settle(w.impl, key, body{"id": it.ID, "to": "done"}).WantStatus(t, http.StatusOK)
		if c := w.cardOf(key); c.ToDo != 0 {
			t.Errorf("its last item settled, the card still says %d to do", c.ToDo)
		}
		if b := w.behindOf(key); b == nil || !slices.Contains(b.Reasons, api.BehindItemsSettled) {
			t.Fatalf("its last item settled, it is flagged %+v; want items_settled_unmoved", b)
		}
		if row := w.behindRow(w.impl, key); row == nil || row.Code != api.BehindItemsSettled || row.Move != "move it to done" {
			t.Errorf("its last item settled, its agent reads %+v; want it sent to done, not back to review", row)
		}
		for _, k := range []string{key, clear} {
			w.move(w.lead, k, "done", nil)
		}
		w.Advance(ticket.BehindCheckAfter)
		if row := w.behindRow(w.lead, later); row == nil || row.ToDo != 2 || row.What != "impl-1 still has 2 to do on it since it was approved" {
			t.Errorf("a day later the agent's person reads %+v; want how much is left to do", row)
		}
	})
}
