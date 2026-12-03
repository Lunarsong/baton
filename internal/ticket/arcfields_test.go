package ticket_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// planItem adds an item to key's plan as lead and returns its id.
func (w *world) planItem(key, text, doneWhen string) string {
	w.t.Helper()
	var out api.ItemAddOut
	w.lead.Call("item.add", apitest.P{"key": key}, body{"text": text, "done_when": doneWhen}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Item.ID
}

// refusedOn checks r is refused status and code on field, alone or among
// its violations.
func refusedOn(t *testing.T, what string, r *apitest.Response, status int, code, field string) {
	t.Helper()
	p := r.WantProblem(t, status, code)
	if p.Field == field {
		return
	}
	for _, v := range p.Violations {
		if v.Field == field {
			return
		}
	}
	t.Errorf("%s: refused on %q %v; want %s", what, p.Field, p.Violations, field)
}

// TestArcNoGosAndFromItem (R238, B1-G24): an arc carries no_gos, at most
// 10 lines of at most 120 bytes, written at creation and changed by the
// arc's edit, and refused on another type; a ticket made from a plan item
// names it in from_item at creation, an item of its nearest arc, and moves
// only onto another of that arc's items (TestFromItemMoves).
func TestArcNoGosAndFromItem(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign",
			"fields": body{"no_gos": []any{"No new payment provider", "No schema change"}}})
		if got := w.get(w.lead, arc, nil).Ticket.Fields["no_gos"]; len(got.([]any)) != 2 {
			t.Errorf("the arc's no_gos after its creation: %v; want its 2 lines", got)
		}
		item := w.planItem(arc, "Totals for gift cards", "A gift card with a code totals right")
		child := w.create(w.lead, apitest.PA, body{"title": "Gift card totals", "parent": arc, "fields": body{"from_item": item}})
		if got := w.get(w.lead, child, nil).Ticket.Fields["from_item"]; got != item {
			t.Errorf("the child's from_item: %v; want %s", got, item)
		}
		w.create(w.lead, apitest.PA, body{"title": "Gift card totals, the tests", "parent": child, "fields": body{"from_item": item}})

		other := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Search"})
		stranger := w.planItem(other, "Index the titles", "")
		create := func(b body) *apitest.Response {
			w.keys++
			b["idempotency_key"] = "fields:" + strings.Repeat("x", w.keys)
			return w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b)
		}
		refusedOn(t, "another arc's item", create(body{"title": "Wrong plan", "parent": arc, "fields": body{"from_item": stranger}}),
			http.StatusUnprocessableEntity, problem.CodeInvalidReference, "fields.from_item")
		refusedOn(t, "an item with no arc above", create(body{"title": "No arc", "fields": body{"from_item": item}}),
			http.StatusUnprocessableEntity, problem.CodeInvalidReference, "fields.from_item")
		refusedOn(t, "from_item no id", create(body{"title": "Not an id", "parent": arc, "fields": body{"from_item": "gift cards"}}),
			http.StatusBadRequest, problem.CodeValidationFailed, "fields.from_item")
		refusedOn(t, "no_gos on a task", create(body{"title": "A task", "fields": body{"no_gos": []any{"No new provider"}}}),
			http.StatusUnprocessableEntity, problem.CodeInvalidReference, "fields.no_gos")

		edit := func(key string, fields body) *apitest.Response {
			return w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": w.version(key), "fields": fields})
		}
		refusedOn(t, "from_item onto another arc's item", edit(child, body{"from_item": stranger}),
			http.StatusUnprocessableEntity, problem.CodeInvalidReference, "fields.from_item")
		eleven := make([]any, 11)
		for i := range eleven {
			eleven[i] = "No new payment provider"
		}
		refusedOn(t, "11 no-gos", edit(arc, body{"no_gos": eleven}), http.StatusBadRequest, problem.CodeValidationFailed, "fields.no_gos")
		refusedOn(t, "a no-go of 121 bytes", edit(arc, body{"no_gos": []any{strings.Repeat("é", 60) + "x"}}),
			http.StatusBadRequest, problem.CodeValidationFailed, "fields.no_gos")
		edit(arc, body{"no_gos": eleven[:10]}).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, arc, nil).Ticket.Fields["no_gos"]; len(got.([]any)) != 10 {
			t.Errorf("the arc's no_gos after its edit: %v; want 10 lines", got)
		}
	})
}
