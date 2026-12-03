package ticket_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// moveStep sends ticket.update of key's fields.from_item as c, at the
// ticket's version; to is an item's id, or nil to clear it.
func (w *world) moveStep(c *apitest.Client, key string, to any) *apitest.Response {
	w.t.Helper()
	return c.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": w.version(key), "fields": body{"from_item": to}})
}

// stepRefused checks r is refused 422 invalid_reference on
// fields.from_item, its detail saying why and its fix naming each of
// names; it returns the refusal.
func stepRefused(t *testing.T, what string, r *apitest.Response, why string, names ...string) *problem.Problem {
	t.Helper()
	p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
	if p.Field != "fields.from_item" {
		t.Errorf("%s: refused on %q; want fields.from_item", what, p.Field)
	}
	if !strings.Contains(p.Detail, why) {
		t.Errorf("%s: the detail %q does not say %q", what, p.Detail, why)
	}
	for _, n := range names {
		if !strings.Contains(p.Fix, n) {
			t.Errorf("%s: the fix %q does not name %q", what, p.Fix, n)
		}
	}
	return p
}

// fromItemArc builds an approved arc with steps a to d, a's ticket made
// from a, and another arc with a step of its own.
type fromItemArc struct {
	arc, child, other    string
	a, b, c, d, stranger string
}

func (w *world) fromItemArc() fromItemArc {
	w.t.Helper()
	var f fromItemArc
	f.arc = w.arcIn("plan-review", "Checkout redesign")
	f.a = w.planItem(f.arc, "Totals for gift cards", "A gift card with a code totals right")
	f.b = w.planItem(f.arc, "Refunds to gift cards", "A refund returns to the card it came from")
	f.c = w.planItem(f.arc, "Gift cards in the receipt", "")
	f.d = w.planItem(f.arc, "Gift card balance on the account page", "")
	w.lead.Call("ticket.transition", apitest.P{"key": f.arc}, body{"to": "building", "expected_version": w.version(f.arc)}).
		WantStatus(w.t, http.StatusOK)
	f.child = w.create(w.lead, apitest.PA, body{"title": "Gift card totals", "parent": f.arc, "fields": body{"from_item": f.a}})
	f.other = w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Search"})
	f.stranger = w.planItem(f.other, "Index the titles", "")
	return f
}

// TestFromItemMoves (BAT-183): ticket.update moves a ticket onto another
// open step of its arc, or clears its step, as an event; the step counts
// follow: the ticket names its new step, the event says what it was, and
// a ticket cleared of its step counts as added after the plan. A move
// carrying from_item is refused: ticket.update alone moves a step.
func TestFromItemMoves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		if got := w.rollup(f.arc).AddedAfterPlan; got != 0 {
			t.Errorf("before the move: added_after_plan %d; want 0", got)
		}
		v := w.version(f.child)
		w.moveStep(w.lead, f.child, f.b).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, f.child, nil).Ticket; got.Fields["from_item"] != f.b || got.Version != v+1 {
			t.Errorf("after the move: from_item %v at version %d; want %s at %d", got.Fields["from_item"], got.Version, f.b, v+1)
		}
		e := w.lastEvent(f.child)
		set, _ := e.Payload["set"].(map[string]any)["fields"].(map[string]any)
		was, _ := e.Payload["was"].(map[string]any)["fields"].(map[string]any)
		if e.Type != "ticket.updated" || set["from_item"] != f.b || was["from_item"] != f.a {
			t.Errorf("the move's event: %s set %v was %v; want ticket.updated from %s to %s", e.Type, set, was, f.a, f.b)
		}
		// The same step again changes nothing.
		w.moveStep(w.lead, f.child, f.b).WantStatus(t, http.StatusOK)
		if got := w.version(f.child); got != v+1 {
			t.Errorf("the same step again: version %d; want %d", got, v+1)
		}
		// Cleared, the ticket is from none of the plan's steps.
		w.moveStep(w.lead, f.child, nil).WantStatus(t, http.StatusOK)
		if got, ok := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; ok {
			t.Errorf("after the clear: from_item %v; want none", got)
		}
		if got := w.rollup(f.arc).AddedAfterPlan; got != 1 {
			t.Errorf("after the clear: added_after_plan %d; want 1", got)
		}
		w.moveStep(w.lead, f.child, f.c).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != f.c {
			t.Errorf("onto a step again: from_item %v; want %s", got, f.c)
		}
		if got := w.rollup(f.arc).AddedAfterPlan; got != 0 {
			t.Errorf("onto a step again: added_after_plan %d; want 0", got)
		}

		// A move sets no step: ticket.update alone does.
		r := w.lead.Call("ticket.transition", apitest.P{"key": f.child},
			body{"to": "ready", "expected_version": w.version(f.child), "fields": body{"from_item": f.a}})
		refusedOn(t, "a move with from_item", r, http.StatusBadRequest, problem.CodeValidationFailed, "fields.from_item")
	})
}

// TestFromItemMoveRefused (BAT-183): a ticket moves only onto an open step
// of its own arc: a dropped or done step, an unknown id, no id at all, or
// a ticket with no arc above it is refused, each naming the arc's open
// steps, at most five and a count, and how to list them.
func TestFromItemMoveRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		drop := func(id, state string) {
			t.Helper()
			var it struct{ Item struct{ Version int64 } }
			w.lead.Call("item.get", apitest.P{"key": f.arc, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &it)
			b := body{"expected_version": it.Item.Version, "state": state}
			if state == "dropped" {
				b["reason"] = "Not needed now."
			}
			w.lead.Call("item.update", apitest.P{"key": f.arc, "id": id}, b).WantStatus(t, http.StatusOK)
		}
		drop(f.c, "dropped")
		drop(f.d, "done")
		list := "GET /v1/tickets/" + f.arc + "/items"
		stepRefused(t, "a dropped step", w.moveStep(w.lead, f.child, f.c), f.c+", a step of "+f.arc+", is dropped", f.a, f.b, list)
		p := stepRefused(t, "a done step", w.moveStep(w.lead, f.child, f.d), f.d+", a step of "+f.arc+", is done", f.a, f.b, list)
		if strings.Contains(p.Fix, f.c) || strings.Contains(p.Fix, f.d) {
			t.Errorf("the fix %q names a step that is not open", p.Fix)
		}
		unknown := "i_" + strings.Repeat("Z", 26)
		stepRefused(t, "an unknown id", w.moveStep(w.lead, f.child, unknown), unknown+" is no step of any plan here", f.a, f.b, list)
		refusedOn(t, "no id", w.moveStep(w.lead, f.child, "gift cards"), http.StatusBadRequest, problem.CodeValidationFailed, "fields.from_item")
		loose := w.create(w.lead, apitest.PA, body{"title": "A task on no arc"})
		stepRefused(t, "no arc above", w.moveStep(w.lead, loose, f.a), loose+" has no arc above it")
		if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != f.a {
			t.Errorf("after the refusals: from_item %v; want %s", got, f.a)
		}

		// Past five open steps the fix names the first five and a count.
		var more []string
		for i := range 4 {
			more = append(more, w.planItem(f.arc, fmt.Sprintf("Gift card step %d", i+1), ""))
		}
		p = stepRefused(t, "seven open steps", w.moveStep(w.lead, f.child, f.c), "is dropped", f.a, f.b, more[0], more[2], "and 1 more", list)
		if strings.Contains(p.Fix, more[3]) {
			t.Errorf("the fix %q names a sixth open step", p.Fix)
		}
	})
}

// TestFromItemMoveOwnArc (BAT-183; guard from_item_arc): a ticket moves
// only onto a step of its own arc, the nearest above it: another arc's
// open step is refused, naming its own arc's open steps.
func TestFromItemMoveOwnArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		stepRefused(t, "another arc's step", w.moveStep(w.lead, f.child, f.stranger),
			f.stranger+" is a step of "+f.other+", not of "+f.arc, f.a, f.b, f.c, f.d)
		// A ticket under a ticket of the arc moves among the arc's steps.
		grand := w.create(w.lead, apitest.PA, body{"title": "Gift card totals, the tests", "parent": f.child})
		w.moveStep(w.lead, grand, f.b).WantStatus(t, http.StatusOK)
		stepRefused(t, "another arc's step, a level down", w.moveStep(w.lead, grand, f.stranger), "not of "+f.arc)
	})
}

// TestFromItemMoveByAgent (BAT-183): an agent that may write the ticket
// moves it between steps of its arc, as a person does; it is no
// human-only field, and the event is the agent's.
func TestFromItemMoveByAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		planner := w.Agent("plan-1", "box-p", "coordinator")
		w.moveStep(planner, f.child, f.b).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, f.child, nil).Ticket.Fields["from_item"]; got != f.b {
			t.Errorf("after the agent's move: from_item %v; want %s", got, f.b)
		}
		if e := w.lastEvent(f.child); e.Type != "ticket.updated" || e.Actor["handle"] != "plan-1" {
			t.Errorf("the agent's move: %s by %v; want ticket.updated by plan-1", e.Type, e.Actor)
		}
		stepRefused(t, "the agent onto another arc's step", w.moveStep(planner, f.child, f.stranger), "not of "+f.arc, f.a)
	})
}
