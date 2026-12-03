package item_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// settleStep sets an arc's step to state as lead and returns the update's
// warnings.
func (w *world) settleStep(arc, id, state string) []problem.Violation {
	w.t.Helper()
	extra := body{}
	if state == "dropped" {
		extra["reason"] = "The plan was rewritten."
	}
	var out struct{ Warnings []problem.Violation }
	w.tick(w.lead, arc, id, state, extra).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Warnings
}

// TestStepDropWarnsOfTickets (BAT-183): item.update that drops a step the
// arc's tickets still name in fields.from_item keeps the drop and warns,
// naming the tickets, five and a count, and how to move them; marking a
// step done warns of its tickets still open alone. A step no ticket names
// warns of nothing.
func TestStepDropWarnsOfTickets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.ticket(w.lead, body{"type": "arc", "title": "Checkout redesign"})
		step := func(text string) string {
			return w.item(w.lead, arc, body{"text": text}).Item.ID
		}
		rewritten, finished, settled, empty := step("Totals for gift cards"), step("Refunds to gift cards"), step("Gift cards in the receipt"), step("Gift card balance")
		var kids []string
		for i := range 7 {
			kids = append(kids, w.ticket(w.lead, body{"title": fmt.Sprintf("Gift card totals, part %d", i+1), "parent": arc, "fields": body{"from_item": rewritten}}))
		}
		open := w.ticket(w.lead, body{"title": "Refund to the card", "parent": arc, "fields": body{"from_item": finished}})
		closed := w.ticket(w.lead, body{"title": "Receipt line for the card", "parent": arc, "fields": body{"from_item": settled}})
		n, err := strconv.ParseInt(strings.TrimPrefix(closed, apitest.PA+"-"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'done' WHERE workspace_id = ? AND number = ?",
			w.WS(apitest.PA), n); err != nil {
			t.Fatal(err)
		}
		// One warning on state, so each check below reads it.
		warned := func(what string, got []problem.Violation, says ...string) {
			t.Helper()
			if len(got) != 1 || got[0].Code != "item_has_tickets" || got[0].Field != "state" {
				t.Fatalf("%s: warnings %+v; want one item_has_tickets on state", what, got)
			}
			for _, s := range says {
				if !strings.Contains(got[0].Detail, s) {
					t.Errorf("%s: the warning %q does not say %q", what, got[0].Detail, s)
				}
			}
		}

		got := w.settleStep(arc, rewritten, "dropped")
		warned("a dropped step", got, append(kids[:5:5], "and 2 more", "ticket.update", "fields.from_item", "open step of "+arc)...)
		if strings.Contains(got[0].Detail, kids[5]+",") || strings.Contains(got[0].Detail, kids[5]+" ") {
			t.Errorf("a dropped step: the warning %q names a sixth ticket", got[0].Detail)
		}
		if s := w.getItem(arc, rewritten).State; s != "dropped" {
			t.Errorf("the step warned of is %s; want dropped all the same", s)
		}
		warned("a step done with a ticket open", w.settleStep(arc, finished, "done"), open, "still open", "ticket.update", "fields.from_item")
		if got := w.settleStep(arc, settled, "done"); len(got) != 0 {
			t.Errorf("a step done with its ticket done: warnings %+v; want none", got)
		}
		// Dropped, the step counts none of its tickets, done ones too: the warning names them.
		warned("a done step dropped, its ticket done", w.settleStep(arc, settled, "dropped"), closed, "ticket.update")
		if got := w.settleStep(arc, empty, "dropped"); len(got) != 0 {
			t.Errorf("a step no ticket names, dropped: warnings %+v; want none", got)
		}
	})
}
