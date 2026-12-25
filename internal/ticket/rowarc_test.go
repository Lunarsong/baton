package ticket_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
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
// made from their steps, takes as many statements as one of 5 under two.
// The pages of arc=none take the same however long, and those of an arc's
// tickets as many, at most one over: the filter reads the workspace's key.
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
		// The filter's tree reads the workspace's key first.
		if one != all || all > b+1 || arc > b+1 {
			t.Errorf("arc=none takes %d statements for a page of 1 and %d for all; an arc's tickets %d; want the same two, and at most one over the %d of the whole list", one, all, arc, b)
		}
	})
}

// saidReads keeps the text of the statements a read makes.
type saidReads struct {
	store.Queryer
	said *[]string
}

func (r saidReads) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	*r.said = append(*r.said, q)
	return r.Queryer.QueryContext(ctx, q, args...)
}

// TestListReadsArcsAbove (BAT-186): a page of ticket.list reads the
// tickets above its rows up to their nearest arcs, and nothing beside or
// above those: not the workspace's arc tree, which reads every ticket it
// has and which only arc= needs. Parent links that cycle end the read.
func TestListReadsArcsAbove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		top := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout"})
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": top})
		mid := w.child(arc, "Gift card totals")
		low := w.child(mid, "Round the total")
		w.child(low, "Round the tax")
		other := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Search"})
		w.child(other, "Index the titles")
		loose := w.create(w.lead, apitest.PA, body{"title": "Flaky tests"})
		part := w.child(loose, "Flaky test of the cart")

		ctx, ws := core.WithClock(context.Background(), w.Clock), w.WS(apitest.PA)
		above := func(parents ...string) []string {
			t.Helper()
			ids := make([]string, len(parents))
			for i, k := range parents {
				ids[i] = w.id(k)
			}
			keys, err := ticket.ArcsAbove(ctx, w.Store().R, ws, apitest.PA, ids...)
			if err != nil {
				t.Fatal(err)
			}
			return slices.Sorted(maps.Keys(keys))
		}
		if got := above(low, mid, loose); !slices.Equal(got, sorted(low, mid, arc, loose)) {
			t.Errorf("for rows under %s, %s and %s a page reads %v; want them and %s alone", low, mid, loose, got, arc)
		}

		var said []string
		q := saidReads{w.Store().R, &said}
		if err := ticket.WholeTree(ctx, q, ws); err != nil || len(said) != 1 {
			t.Fatalf("the whole tree's statement: %v, %v", said, err)
		}
		whole := said[0]
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		for _, in := range []api.TicketListIn{{Limit: 50}, {Limit: 50, ChangedSinceSeq: 1}, {Limit: 50, Arc: "none"}} {
			said = nil
			out, err := ticket.ListThrough(ctx, &core.ReadCmd{Actor: lead, WS: ws, WSKey: apitest.PA, Now: w.Clock.NowMs()}, &in, q)
			if err != nil || len(out.Tickets) == 0 {
				t.Fatalf("%+v: %d rows, %v", in, len(out.Tickets), err)
			}
			if got, want := slices.Contains(said, whole), in.Arc != ""; got != want {
				t.Errorf("arc=%q, changed_since_seq=%d: the page reads the whole arc tree: %v; want %v", in.Arc, in.ChangedSinceSeq, got, want)
			}
		}

		if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET parent_id = ? WHERE id = ?", w.id(part), w.id(loose)); err != nil {
			t.Fatal(err)
		}
		if got := above(loose); !slices.Equal(got, sorted(loose, part)) {
			t.Errorf("above a cycle: %v; want %s and %s, once", got, loose, part)
		}
	})
}

// TestListArcTangle (BAT-186): over a tangle of a board, each row's arc is
// what NearestArc's own walk says, and its step the place item.list gives
// it among the arc's open and done steps; arc= and arc=none list the rows
// that say so, with every other filter and over a cursor's pages. The
// tangle: tickets two tickets below their arc, a smaller arc under a
// ticket on none, a done arc, merged and done tickets on an arc and on
// none, a step of the arc above the nearest one, a step placed before
// those already there, at the place of one of them, and one dropped.
func TestListArcTangle(t *testing.T) {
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
		merge := func(dup, into string) {
			w.lead.Call("ticket.mark_duplicate", apitest.P{"key": dup}, body{"idempotency_key": "PA:tangle:" + dup, "expected_version": w.version(dup),
				"of": into, "reason": "The same as " + into}).WantSuccess(t)
		}
		refund := make("Refund to the card", f.arc, f.b)
		below := make("Refund to an expired card", refund, "")
		deep := make("Say when the card expired", below, f.d)
		first := make("Totals with a code", f.arc, f.a)
		merge(make("Card totals are wrong", f.arc, f.a), first)
		var placed api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": f.arc}, body{"text": "Name what a gift card is", "position": 1}).WantStatus(t, http.StatusCreated).JSON(t, &placed)
		name := make("Name the gift card", f.arc, placed.Item.ID)
		w.setStep(f.arc, f.c, "dropped")
		w.setStep(f.arc, f.b, "done")

		desk := make("Look after the help desk", "", "")
		note := make("Write the note for the desk", desk, "")
		merge(make("The desk has no note", "", ""), note)
		w.setState(make("Typo on the help page", "", ""), "done")
		small := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Desk tools", "parent": desk})
		tool := make("Search the notes", small, w.planItem(small, "The desk finds a note in ten seconds", ""))
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift card fraud", "parent": f.arc})
		up := make("Count wrong codes", f.arc, f.a)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET parent_id = ? WHERE id = ?", w.id(effort), w.id(up)); err != nil {
			t.Fatal(err)
		}
		indexed := make("Index the titles", f.other, f.stranger)
		w.setState(f.other, "done")
		for _, key := range []string{note, tool, deep} {
			w.setState(key, "ready")
		}

		ctx, ws := context.Background(), w.WS(apitest.PA)
		all, rows := w.listKeys(w.lead, url.Values{})
		type place struct {
			arc  string
			step int
		}
		places, nearest := map[string]place{}, map[string]string{}
		for _, arc := range []string{f.arc, f.other, small, effort} {
			var plan api.ItemListOut
			w.lead.CallQuery("item.list", apitest.P{"key": arc}, url.Values{"state": {"all"}, "limit": {"50"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &plan)
			n := 0
			for _, it := range plan.Items {
				if it.State != "dropped" {
					n++
					places[it.ID] = place{arc, n}
				}
			}
		}
		for _, key := range all {
			arc, err := ticket.NearestArc(ctx, w.Store().R, ws, key)
			if err != nil {
				t.Fatal(err)
			}
			nearest[key] = arc
			item, _ := w.get(w.lead, key, nil).Ticket.Fields["from_item"].(string)
			step := 0
			if p := places[item]; p.arc == arc {
				step = p.step
			}
			if r := rows[key]; r.Arc != arc || r.Step != step || r.Item != item {
				t.Errorf("%s (%s, %s) lists arc %q, step %d, item %q; want %q, %d, %q", key, r.Title, r.State, r.Arc, r.Step, r.Item, arc, step, item)
			}
		}
		for key, want := range map[string]place{name: {f.arc, 1}, first: {f.arc, 2}, refund: {f.arc, 3}, below: {f.arc, 0}, deep: {f.arc, 4},
			note: {}, tool: {small, 1}, up: {effort, 0}, indexed: {f.other, 1}} {
			if r := rows[key]; (place{r.Arc, r.Step}) != want {
				t.Errorf("%s (%s) lists arc %q, step %d; want %+v", key, r.Title, r.Arc, r.Step, want)
			}
		}

		// Every other filter, with arc= and without it.
		since := strconv.FormatInt(rows[below].UpdatedSeq, 10)
		for _, q := range []url.Values{{}, {"status": {"open"}}, {"status": {"done"}}, {"state": {"duplicate"}}, {"type": {"arc"}}, {"parent": {desk}},
			{"created_by": {"me"}}, {"changed_since_seq": {since}}, {"changed_since_seq": {since}, "status": {"open"}}, {"ready_for": {"me"}}} {
			c := w.lead
			if q.Has("ready_for") {
				c = w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
			}
			with := func(arc string) []string {
				qq := url.Values{"limit": {"2"}}
				maps.Copy(qq, q)
				if arc != "" {
					qq.Set("arc", arc)
				}
				keys, total := w.list(c, apitest.PA, qq)
				if len(keys) != total {
					t.Errorf("%v: %d keys over its pages; total %d", qq, len(keys), total)
				}
				return keys
			}
			listed := with("")
			for _, arc := range []string{"none", f.arc, f.other, small, effort} {
				var want []string
				for _, key := range listed {
					if arc == "none" && nearest[key] == "" && rows[key].Type != "arc" || nearest[key] == arc {
						want = append(want, key)
					}
				}
				if got := with(arc); !slices.Equal(got, want) {
					t.Errorf("%v with arc=%s lists %v; want %v", q, arc, got, want)
				}
				if arc == "none" && (len(want) == 0) != (q.Get("type") == "arc") {
					t.Errorf("%v: %d tickets, %d on no arc; want some, and none among the arcs", q, len(listed), len(want))
				}
			}
		}
	})
}
