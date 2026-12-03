package item_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSettleWarnsOfTickets (R405): item.settle and handoff.write's settle
// list warn item_has_tickets, as item.update does, for each step they
// drop, move or settle done that tickets still name in fields.from_item:
// on items[i].to, and on settle[i].to in the hand-off's answer. The drop
// warning says who moves a held ticket.
func TestSettleWarnsOfTickets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.ticket(w.lead, body{"type": "arc", "title": "Checkout redesign"})
		step := func(text string) string { return w.item(w.lead, arc, body{"text": text}).Item.ID }
		a, b, c, d, e := step("Totals for gift cards"), step("Refunds to gift cards"), step("Gift cards in the receipt"), step("Gift card balance"), step("Gift card tests")
		made := func(id string) string {
			return w.ticket(w.lead, body{"title": "Made from " + id, "parent": arc, "fields": body{"from_item": id}})
		}
		ka, kb, kc, kd := made(a), made(b), made(c), made(d)
		elsewhere := w.ticket(w.lead, nil)
		var out struct{ Warnings []problem.Violation }
		w.settle(w.lead, arc, body{"id": a, "to": "dropped", "reason": "The plan was rewritten."}, body{"id": b, "to": "done"},
			body{"id": c, "to": "moved", "ticket": elsewhere, "reason": "It belongs to the receipt work."},
			body{"id": e, "to": "dropped", "reason": "Nothing was made from it."}).WantStatus(t, http.StatusOK).JSON(t, &out)
		want := map[string]string{"items[0].to": ka, "items[1].to": kb, "items[2].to": kc}
		if len(out.Warnings) != len(want) {
			t.Errorf("item.settle: warnings %+v; want one for each of %v", out.Warnings, want)
		}
		for _, v := range out.Warnings {
			if key, ok := want[v.Field]; !ok || v.Code != "item_has_tickets" || !strings.Contains(v.Detail, key) || !strings.Contains(v.Detail, "ticket.update") {
				t.Errorf("item.settle: warning %+v; want item_has_tickets on one of %v, naming its ticket and ticket.update", v, want)
			}
		}
		for _, v := range out.Warnings {
			if v.Field == "items[0].to" && !strings.Contains(v.Detail, "whoever may edit the steps of "+arc) {
				t.Errorf("the drop warning %q does not say who moves a held ticket", v.Detail)
			}
		}

		var ho struct{ Warnings []problem.Violation }
		w.handoff(w.lead, arc, body{"stopped_at": "The plan was rewritten.", "settle": []any{body{"id": d, "to": "dropped", "reason": "The plan was rewritten."}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &ho)
		if len(ho.Warnings) != 1 || ho.Warnings[0].Code != "item_has_tickets" || ho.Warnings[0].Field != "settle[0].to" || !strings.Contains(ho.Warnings[0].Detail, kd) {
			t.Errorf("handoff.write's settle list: warnings %+v; want one item_has_tickets on settle[0].to naming %s", ho.Warnings, kd)
		}
	})
}

// TestStepNamesItsTickets (R405): item.get and item.list name, for each
// step, the tickets still made from it, by number: at most five in
// item.get and three in a row of item.list, with the count of them all,
// so an agent finds what a rewritten plan left on a dropped step. A step
// none is made from names none.
func TestStepNamesItsTickets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.ticket(w.lead, body{"type": "arc", "title": "Checkout redesign"})
		step := func(text string) string { return w.item(w.lead, arc, body{"text": text}).Item.ID }
		many, one, none := step("Totals for gift cards"), step("Refunds to gift cards"), step("Gift card balance")
		var kids []string
		for i := range 6 {
			kids = append(kids, w.ticket(w.lead, body{"title": fmt.Sprintf("Gift card totals, part %d", i+1), "parent": arc, "fields": body{"from_item": many}}))
		}
		single := w.ticket(w.lead, body{"title": "Refund to the card", "parent": arc, "fields": body{"from_item": one}})
		w.settleStep(arc, one, "dropped")

		type named struct {
			ID    string   `json:"id"`
			Made  []string `json:"made_tickets"`
			Count int      `json:"made_count"`
		}
		check := func(what string, got named, keys []string, count int) {
			t.Helper()
			if strings.Join(got.Made, ",") != strings.Join(keys, ",") || got.Count != count {
				t.Errorf("%s: made_tickets %v, made_count %d; want %v, %d", what, got.Made, got.Count, keys, count)
			}
		}
		var view struct{ Item named }
		w.lead.CallQuery("item.get", apitest.P{"key": arc, "id": many}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &view)
		check("item.get, six tickets", view.Item, kids[:5], 6)
		w.lead.CallQuery("item.get", apitest.P{"key": arc, "id": one}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &view)
		check("item.get, a dropped step", view.Item, []string{single}, 1)

		var page struct{ Items []json.RawMessage }
		w.lead.CallQuery("item.list", apitest.P{"key": arc}, map[string][]string{"state": {"all"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		rows := map[string]named{}
		for _, raw := range page.Items {
			var r named
			if err := json.Unmarshal(raw, &r); err != nil {
				t.Fatal(err)
			}
			rows[r.ID] = r
			if strings.Contains(string(raw), "made_") && r.ID == none {
				t.Errorf("item.list: the step none is made from reads %s", raw)
			}
		}
		check("item.list, six tickets", rows[many], kids[:3], 6)
		check("item.list, a dropped step", rows[one], []string{single}, 1)
		check("item.list, none", rows[none], nil, 0)
	})
}
