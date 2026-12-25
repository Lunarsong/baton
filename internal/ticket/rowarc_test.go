package ticket_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestListRowsNameArcAndStep (BAT-186): a ticket.list row names its
// ticket's nearest arc, as arc= filters by it, and the step it was made
// from, by its place among the arc's open and done steps and its id; a
// step dropped, or one of the arc the ticket stood under before, by its id
// alone. A row with neither carries no such member. arc=none lists the
// tickets with no arc above them and no arc, pages, and combines with the
// other filters.
func TestListRowsNameArcAndStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		make := func(title, parent, item string) string {
			b := body{"title": title}
			if parent != "" {
				b["parent"] = parent
			}
			if item != "" {
				b["fields"] = body{"from_item": item}
			}
			return w.create(w.lead, apitest.PA, b)
		}
		refund := make("Refund to the card", f.arc, f.b)
		under := make("Refund to an expired card", refund, f.c)
		last := make("Balance on the account page", f.arc, f.d)
		direct := make("Name the feature", f.arc, "")
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift card fraud", "parent": f.arc})
		limits := w.planItem(effort, "A card is refused after five wrong codes", "")
		wrong := make("Count wrong codes", effort, limits)
		moved := make("Index the gift cards", f.other, f.stranger)
		index := make("Index the titles", f.other, f.stranger)
		loose, alone := make("Typo on the help page", "", ""), make("Flaky test of the cart", "", "")
		part := make("Flaky test of the cart, the clock", alone, "")
		// The second step dropped, the third is the plan's second; a
		// done one keeps its place.
		w.setStep(f.arc, f.b, "dropped")
		w.setStep(f.arc, f.a, "done")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET parent_id = (SELECT p.parent_id FROM ticket p WHERE p.id = ?) WHERE id = ?",
			w.id(direct), w.id(moved)); err != nil {
			t.Fatal(err)
		}

		want := map[string]api.TicketRow{
			f.child: {Arc: f.arc, Step: 1, Item: f.a}, refund: {Arc: f.arc, Item: f.b}, under: {Arc: f.arc, Step: 2, Item: f.c},
			last: {Arc: f.arc, Step: 3, Item: f.d}, direct: {Arc: f.arc}, effort: {Arc: f.arc}, wrong: {Arc: effort, Step: 1, Item: limits},
			moved: {Arc: f.arc, Item: f.stranger}, index: {Arc: f.other, Step: 1, Item: f.stranger}, f.arc: {}, f.other: {}, loose: {}, alone: {}, part: {},
		}
		all, rows := w.listKeys(w.lead, url.Values{})
		if len(all) != len(want) {
			t.Fatalf("the workspace lists %v; want the %d tickets made here", all, len(want))
		}
		byArc := map[string][]string{}
		for _, key := range all {
			r, exp := rows[key], want[key]
			if r.Arc != exp.Arc || r.Step != exp.Step || r.Item != exp.Item {
				t.Errorf("%s (%s) lists arc %q, step %d, item %q; want %q, %d, %q", key, r.Title, r.Arc, r.Step, r.Item, exp.Arc, exp.Step, exp.Item)
			}
			switch {
			case r.Arc != "":
				byArc[r.Arc] = append(byArc[r.Arc], key)
			case r.Type != "arc":
				byArc["none"] = append(byArc["none"], key)
			}
		}
		// The rows and the filter agree on every ticket.
		for _, arc := range []string{f.arc, effort, f.other, "none"} {
			if got, _ := w.listKeys(w.lead, url.Values{"arc": {arc}}); !slices.Equal(got, byArc[arc]) {
				t.Errorf("arc=%s lists %v; the rows that say so are %v", arc, got, byArc[arc])
			}
		}
		if got := byArc["none"]; !slices.Equal(got, sorted(loose, alone, part)) {
			t.Errorf("on no arc: %v; want %v", got, sorted(loose, alone, part))
		}
		if got, total := w.list(w.lead, apitest.PA, url.Values{"arc": {"none"}, "limit": {"2"}}); !slices.Equal(got, []string{loose, alone, part}) || total != 3 {
			t.Errorf("arc=none, two a page: %v (total %d); want %v", got, total, []string{loose, alone, part})
		}
		if got, _ := w.list(w.lead, apitest.PA, url.Values{"arc": {"none"}, "parent": {alone}}); !slices.Equal(got, []string{part}) {
			t.Errorf("arc=none with parent=%s: %v; want %s", alone, got, part)
		}
		if got, _ := w.list(w.lead, apitest.PA, url.Values{"arc": {"none"}, "type": {"arc"}}); len(got) != 0 {
			t.Errorf("arc=none with type=arc: %v; want none", got)
		}
		var raw struct{ Tickets []json.RawMessage }
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"arc": {"none"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &raw)
		for _, r := range raw.Tickets {
			for _, name := range []string{`"arc":`, `"step":`, `"item":`} {
				if bytes.Contains(r, []byte(name)) {
					t.Errorf("a row on no arc carries %s: %s", name, r)
				}
			}
		}
	})
}

// id is the id of the ticket key names.
func (w *world) id(key string) string {
	w.t.Helper()
	id, err := ticket.LoadByKey(context.Background(), w.Store().R, w.WS(apitest.PA), key)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

// TestListArcStatements (BAT-186): a page of 50 rows under 13 arcs, some
// made from their steps, takes as many statements as one of 5 under two,
// and so do the pages of arc=none and of an arc's tickets.
func TestListArcStatements(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		first := ""
		for i := range 13 {
			arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": fmt.Sprintf("Checkout redesign %d", i)})
			step := w.planItem(arc, fmt.Sprintf("Totals match the price list %d", i), "")
			kid := w.create(w.lead, apitest.PA, body{"title": fmt.Sprintf("Round the total %d", i), "parent": arc, "fields": body{"from_item": step}})
			w.child(kid, fmt.Sprintf("Round the tax %d", i))
			w.create(w.lead, apitest.PA, body{"title": fmt.Sprintf("Loose work %d", i)})
			if first == "" {
				first = arc
			}
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		read := func(in api.TicketListIn) (rows, n int) {
			t.Helper()
			c := &core.ReadCmd{Actor: lead, WS: w.WS(apitest.PA), WSKey: apitest.PA, Now: w.Clock.NowMs()}
			out, err := ticket.ListThrough(core.WithClock(context.Background(), w.Clock), c, &in, rollupReads{w.Store().R, &n})
			if err != nil {
				t.Fatal(err)
			}
			return len(out.Tickets), n
		}
		few, a := read(api.TicketListIn{Limit: 5})
		many, b := read(api.TicketListIn{Limit: 50})
		if few != 5 || many < 20 {
			t.Fatalf("pages of %d and %d rows; want 5, and what 8 KB holds of 50", few, many)
		}
		t.Logf("%s: %d statements for a page of 5, %d for one of 50 (%d rows sent)", engine, a, b, many)
		if a != b {
			t.Errorf("%d statements for a page of 5, %d for one of 50; want the same", a, b)
		}
		_, one := read(api.TicketListIn{Arc: "none", Limit: 1})
		_, all := read(api.TicketListIn{Arc: "none", Limit: 50})
		_, arc := read(api.TicketListIn{Arc: first, Limit: 50})
		if one != all || all > b || arc > b {
			t.Errorf("arc=none takes %d statements for a page of 1 and %d for all; an arc's tickets %d; want the same two, and none over the %d of the whole list", one, all, arc, b)
		}
	})
}
