package ticket_test

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestChildArcBlock (arcs plan, sections 2 and 5; CMA-G1; R238): a ticket
// under an arc carries its arc block on ticket.get, both views, and on
// snapshot.get, the same on each: the nearest arc's key, its goal's first
// line, its no-gos one to a line, the done-when of the plan item the
// ticket was made from (none when it was made from none), and the place
// of the first arc the focus lists at or above it, Later when it lists
// none, and none before any focus is set (R245, B1-G29). A loose ticket and an arc with none above it have no block; a
// smaller arc's is the arc's it sits in. Without the focus's arc place a
// ticket under an arc is not read (500), and a loose one still is.
func TestChildArcBlock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign",
			"fields": body{"no_gos": []any{"No new payment provider", "No schema change"}}})
		w.lead.Call("summary.update", apitest.P{"key": arc},
			w.sumBody(arc, body{"goal": "Checkout totals are right for every discount\nand the receipts agree"})).WantStatus(t, http.StatusOK)
		item := w.planItem(arc, "Discount totals", "Totals match the price list for every discount")
		planned := w.create(w.lead, apitest.PA, body{"title": "Discount totals", "parent": arc, "fields": body{"from_item": item}})
		added := w.child(arc, "Receipt wording")
		smaller := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Refunds", "parent": arc})
		deep := w.child(smaller, "Refund totals")
		loose := w.create(w.lead, apitest.PA, body{"title": "Loose work"})
		w.setState(arc, "building")

		block := func(key string) *api.SnapshotArc {
			t.Helper()
			plain, current := w.get(w.lead, key, nil).Arc, w.get(w.lead, key, url.Values{"view": {"current"}}).Arc
			var s api.Snapshot
			w.lead.CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			if !reflect.DeepEqual(plain, current) || !reflect.DeepEqual(plain, s.Arc) {
				t.Fatalf("%s's arc block: ticket.get %+v, the current view %+v, snapshot.get %+v; want the same on each", key, plain, current, s.Arc)
			}
			return plain
		}
		want := api.SnapshotArc{Key: arc, Goal: "Checkout totals are right for every discount",
			NoGos: "No new payment provider\nNo schema change", DoneWhen: "Totals match the price list for every discount"}
		if got := block(planned); got == nil || *got != want {
			t.Errorf("the planned child's block with no focus: %+v; want %+v, no place before any focus is set (B1-G29)", got, want)
		}
		for _, c := range []struct {
			focus body
			place string
		}{
			{body{"now": []body{{"arc": arc}}}, "Now #1, " + arc},
			{body{"now": []body{}, "next": []body{{"arc": arc}}}, "Next #1, " + arc},
			{body{"next": []body{}, "paused": []body{{"arc": arc}}}, "Paused, " + arc},
		} {
			w.changeFocus(c.focus)
			want.Place = c.place
			if got := block(planned); got == nil || *got != want {
				t.Errorf("the planned child's block: %+v; want %+v", got, want)
			}
		}
		noItem := want
		noItem.DoneWhen = ""
		if got := block(added); got == nil || *got != noItem {
			t.Errorf("a child made from no plan item: %+v; want %+v", got, noItem)
		}
		if got := block(smaller); got == nil || *got != noItem {
			t.Errorf("a smaller arc's block: %+v; want its arc's, %+v", got, noItem)
		}
		w.lead.Call("summary.update", apitest.P{"key": smaller}, w.sumBody(smaller, body{"goal": "Refunds total right"})).
			WantStatus(t, http.StatusOK)
		under := api.SnapshotArc{Key: smaller, Goal: "Refunds total right", Place: "Paused, " + arc}
		if got := block(deep); got == nil || *got != under {
			t.Errorf("the block under a smaller arc the focus does not list: %+v; want %+v", got, under)
		}
		for _, key := range []string{arc, loose} {
			if got := block(key); got != nil {
				t.Errorf("%s has an arc block %+v; want none", key, got)
			}
		}

		w.AllowInternal()
		p0 := ticket.ArcPlaceHook()
		ticket.UseArcPlace(nil)
		t.Cleanup(func() { ticket.UseArcPlace(p0) })
		if r := w.lead.CallQuery("ticket.get", apitest.P{"key": planned}, nil, nil); r.Status != http.StatusInternalServerError {
			t.Errorf("without the arc place, ticket.get under an arc: %d %s; want refused", r.Status, r.Body)
		}
		if r := w.lead.CallQuery("snapshot.get", apitest.P{"key": planned}, nil, nil); r.Status != http.StatusInternalServerError {
			t.Errorf("without the arc place, snapshot.get under an arc: %d %s; want refused", r.Status, r.Body)
		}
		w.get(w.lead, loose, nil)
		ticket.UseArcPlace(p0)
	})
}
