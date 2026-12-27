package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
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

// projectOf is a project's block as ticket.get, item.list, ticket.list by
// parent and snapshot.get answer c, one request each and more: what
// ticket.list with=project must say in one.
func (w *world) projectOf(c *apitest.Client, row api.TicketRow) *api.RowProject {
	w.t.Helper()
	get := w.get(c, row.Key, nil)
	want := &api.RowProject{Parent: get.Ticket.Parent, ChangedAt: get.Ticket.Changed.At, Rollup: get.Rollup, SinceSeen: get.SinceSeen}
	if get.Ticket.Title != row.Title {
		want.Title = get.Ticket.Title
	}
	if row.State != "plan-review" && row.State != "checking" {
		return want
	}
	for _, x := range w.get(c, row.Key, url.Values{"view": {"current"}}).Current.Waits.Waits {
		if x.Kind == "approval" && want.ApprovalOwedBy == "" {
			want.ApprovalOwedBy = x.OwedBy
		}
	}
	if row.State == "checking" {
		return want
	}
	want.Plan = &api.RowPlan{}
	var items api.ItemListOut
	c.CallQuery("item.list", apitest.P{"key": row.Key}, url.Values{"state": {"all"}, "limit": {"200"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &items)
	for _, i := range items.Items {
		if i.State == "dropped" {
			continue
		}
		want.Plan.Steps++
		if i.State == "open" && i.MadeCount == 0 {
			want.Plan.WithoutTicket++
		}
	}
	_, kids := w.listKeys(c, url.Values{"parent": {row.Key}})
	for _, k := range kids {
		if k.Type != "arc" {
			want.Plan.Tickets++
		}
	}
	var snap api.Snapshot
	c.Call("snapshot.get", apitest.P{"key": row.Key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &snap)
	if b := snap.Claim.Active; b != nil {
		want.Plan.By = b.Actor
	} else if b := snap.Claim.Last; b != nil {
		want.Plan.By = b.Actor
	}
	return want
}

// TestListWithProject (BAT-293): ticket.list with=project gives each arc's
// row what the reader's own ticket.get says of it, for every kind of
// reader: its rollup with the decision that is theirs, what changed since
// they looked, its whole title, its parent, whom its approval waits on and
// its plan's count. A row of another type has none, and no row has one
// unless it is asked for.
func TestListWithProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		vic := w.Human("vic", apitest.Viewer, apitest.PA)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write", "decide"))
		plan := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "arcs"))

		building := w.arcIn("building", strings.Repeat("Größe ", 32)+"am Ende")
		for _, who := range []string{"dev-1", "lead", "role:designer", "any_human"} {
			w.holding(w.child(building, "Totals for "+who), who, "high", nil)
		}
		task := w.child(building, "Totals")
		inner := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": task})
		w.child(inner, "Balance check")

		w.Advance(time.Minute) // so that their last changes differ
		w.arcIn("idea", "Search by colour")
		w.arcIn("done", "Login page")
		w.arcIn("dropped", "Fax orders")
		w.setState(w.arcIn("building", "Receipts"), "checking") // no wait: it entered by its row alone

		review := w.arcIn("shaping", "Loyalty points")
		plan.Call("claim.take", apitest.P{"key": review}, body{}).WantSuccess(t)
		made, _, dropped := w.planItem(review, "Points are earned", "A paid order adds points"), w.planItem(review, "Points are spent", ""), w.planItem(review, "Points expire", "")
		w.create(w.lead, apitest.PA, body{"title": "Earn points", "parent": review, "fields": body{"from_item": made}})
		w.setStep(review, dropped, "dropped")
		w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Points for friends", "parent": review})
		w.move(plan, review, "plan-review", nil)
		w.Advance(time.Minute)
		asked := w.arcIn("shaping", "Returns desk")
		w.planItem(asked, "A return is booked", "The desk prints a label")
		w.move(dev, asked, "plan-review", nil)

		// Each person but vic has looked at two, and others changed them since.
		for _, c := range []*apitest.Client{w.lead, dev, dee} {
			for _, key := range []string{building, review} {
				c.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": key, "seq": w.get(c, key, nil).ReadSeq}).WantSuccess(t)
			}
		}
		w.child(building, "Vouchers")
		w.create(dev, apitest.PA, body{"title": "Points on the receipt", "parent": review})

		readers := map[string]*apitest.Client{"lead": w.lead, "dev-1": dev, "dee": dee, "vic": vic, "impl-1": impl, "plan-1": plan, "lead's CLI": w.humanCLI(apitest.LeadHandle, apitest.PA)}
		seen, named := map[string]int{}, map[string]bool{}
		for who, c := range readers {
			_, plain := w.listKeys(c, url.Values{"type": {"arc"}})
			keys, rows := w.listKeys(c, url.Values{"type": {"arc"}, "with": {"project"}})
			if len(keys) != 9 || len(plain) != 9 {
				t.Fatalf("%s lists %d projects, %d without the block; want 9", who, len(keys), len(plain))
			}
			for _, key := range keys {
				row := rows[key]
				if plain[key].Project != nil {
					t.Errorf("%s: %s carries a project block unasked", who, key)
				}
				want := w.projectOf(c, row)
				if got, want := jsonOf(t, row.Project), jsonOf(t, want); got != want {
					t.Errorf("%s: %s lists %s\nwant, as read one by one, %s", who, key, got, want)
				}
				for part, has := range map[string]bool{"title": want.Title != "", "parent": want.Parent != "", "since": want.SinceSeen != nil && want.SinceSeen.Count > 0,
					"approval": want.ApprovalOwedBy != "", "by": want.Plan != nil && want.Plan.By != "", "without": want.Plan != nil && want.Plan.WithoutTicket > 0} {
					if has {
						seen[part]++
					}
				}
				if key == building {
					named[want.Rollup.Blocked[0].Decision] = true
				}
			}
			if _, rows := w.listKeys(c, url.Values{"parent": {building}, "with": {"project"}}); rows[task].Key == "" || rows[task].Project != nil {
				t.Errorf("%s: a ticket that is no project lists %+v", who, rows[task])
			}
		}
		// The parts are there to compare, and differ by reader.
		if len(named) < 3 {
			t.Errorf("the readers' first decisions under %s are %v; want three or more, each its reader's own", building, named)
		}
		for _, part := range []string{"title", "parent", "since", "approval", "by", "without"} {
			if seen[part] == 0 {
				t.Errorf("no reader was shown a %s, so the comparison says nothing of it", part)
			}
		}
	})
}

// TestListWithProjectCost (BAT-293): a page of projects takes one request's
// worth of shared reads and then only what each project's own rollup,
// since_seen and approval take, so 12 more projects cost 12 times what one
// does; and a page stops at ProjectPageBudget, its next going on from it,
// with no project past the budget read.
func TestListWithProjectCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		more := func(n int) {
			for i := range n {
				arc := w.arcIn("building", fmt.Sprintf("Checkout redesign %03d", i))
				w.child(arc, "Round the total")
			}
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		read := func(in api.TicketListIn) (*api.TicketListOut, int) {
			t.Helper()
			n := 0
			c := &core.ReadCmd{Actor: lead, WS: w.WS(apitest.PA), WSKey: apitest.PA, Now: w.Clock.NowMs()}
			out, err := ticket.ListThrough(core.WithClock(context.Background(), w.Clock), c, &in, rollupReads{w.Store().R, &n})
			if err != nil {
				t.Fatal(err)
			}
			return out, n
		}
		in := api.TicketListIn{Type: "arc", With: ticket.WithProject, Limit: 200}
		more(1)
		_, one := read(in)
		more(1)
		_, two := read(in)
		more(11)
		all, many := read(in)
		_, plain := read(api.TicketListIn{Type: "arc", Limit: 200})
		each := two - one
		t.Logf("%s: %d statements for 1 project, %d for 2, %d for %d; %d without their blocks", engine, one, two, many, len(all.Tickets), plain)
		if len(all.Tickets) != 13 || all.NextCursor != "" || many != one+12*each {
			t.Errorf("%d projects take %d statements, cursor %q; want 13 in one page, at %d and %d for each past the first", len(all.Tickets), many, all.NextCursor, one, each)
		}
		if each > 9 || one-each-plain > 1 {
			t.Errorf("a project takes %d statements and a page %d past the plain list's; want at most 9 and 1", each, one-each-plain)
		}
		defer ticket.SetProjectPageBudget(4 << 10)()
		first, n := read(in)
		if len(first.Tickets) == 0 || len(first.Tickets) >= 13 || first.NextCursor == "" || n > plain+1+(len(first.Tickets)+1)*each {
			t.Errorf("under 4 KB: %d projects, cursor %q, %d statements; want some of the 13, a cursor, and at most one project read past them", len(first.Tickets), first.NextCursor, n)
		}
		got := len(first.Tickets)
		for next := first.NextCursor; next != "" && got < 50; {
			in.Cursor = next
			page, _ := read(in)
			got, next = got+len(page.Tickets), page.NextCursor
		}
		if got != 13 {
			t.Errorf("the pages hold %d projects; want 13", got)
		}
	})
}
