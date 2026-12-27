package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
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
		question := w.appendEntry(w.lead, task, body{"type": "question", "body": "Which colour is the total?", "fields": body{"addressee": "role:designer"}}).Entry.ID
		w.lead.Call("wait.add", apitest.P{"key": task}, body{"idempotency_key": "colour", "kind": "question", "target": question, "reason": "The colour decides the total's look."}).WantStatus(t, http.StatusCreated)
		inner := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": task})
		w.child(inner, "Balance check")

		w.Advance(time.Minute) // so that their last changes differ
		w.arcIn("idea", "Search by colour")
		w.arcIn("done", "Login page")
		w.arcIn("dropped", "Fax orders")
		w.setState(w.arcIn("building", "Receipts"), "checking") // no wait: it entered by its row alone

		review := w.arcIn("shaping", "Loyalty points")
		before := w.Agent("plan-0", "box-q", "planner", apitest.WithScopes("read", "write", "arcs"))
		before.Call("claim.take", apitest.P{"key": review}, body{}).WantSuccess(t)
		before.Call("handoff.write", apitest.P{"key": review}, body{"idempotency_key": "plan-0-stops", "release": true, "stopped_at": "No step is written yet."}).WantSuccess(t)
		w.Advance(time.Minute)
		plan.Call("claim.take", apitest.P{"key": review}, body{}).WantSuccess(t)
		made, _, dropped := w.planItem(review, "Points are earned", "A paid order adds points"), w.planItem(review, "Points are spent", ""), w.planItem(review, "Points expire", "")
		w.create(w.lead, apitest.PA, body{"title": "Earn points", "parent": review, "fields": body{"from_item": made}})
		w.setStep(review, dropped, "dropped")
		friends := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Points for friends", "parent": review})
		w.move(plan, review, "plan-review", nil)
		w.Advance(time.Minute)
		approved := w.arcIn("shaping", "Coupons")
		w.planItem(approved, "A coupon applies once", "A second use is refused")
		w.child(approved, "Coupon codes")
		w.move(dev, approved, "plan-review", nil)
		w.move(w.lead, approved, "building", nil)
		w.child(approved, "Coupon emails") // after its plan's approval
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
		_, vouchers := splitKey(t, w.child(building, "Vouchers")) // made from a step another project dropped
		if _, err := w.Store().W.ExecContext(t.Context(), "UPDATE ticket SET fields = ? WHERE workspace_id = ? AND number = ?", `{"from_item":"`+dropped+`"}`, w.WS(apitest.PA), vouchers); err != nil {
			t.Fatal(err)
		}
		w.create(dev, apitest.PA, body{"title": "Points on the receipt", "parent": review})
		w.Advance(time.Minute)
		w.appendEntry(dev, friends, body{"type": "note", "body": "Friends share one balance."}) // a change on the project under review alone

		readers := map[string]*apitest.Client{"lead": w.lead, "dev-1": dev, "dee": dee, "vic": vic, "impl-1": impl, "plan-1": plan, "lead's CLI": w.humanCLI(apitest.LeadHandle, apitest.PA)}
		seen, named := map[string]int{}, map[string]bool{}
		for who, c := range readers {
			_, plain := w.listKeys(c, url.Values{"type": {"arc"}})
			keys, rows := w.listKeys(c, url.Values{"type": {"arc"}, "with": {"project"}})
			if len(keys) != 10 || len(plain) != 10 {
				t.Fatalf("%s lists %d projects, %d without the block; want 10", who, len(keys), len(plain))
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
					"approval": want.ApprovalOwedBy != "", "by": want.Plan != nil && want.Plan.By != "", "without": want.Plan != nil && want.Plan.WithoutTicket > 0,
					"after": want.Rollup.AddedAfterPlan > 0} {
					if has {
						seen[part]++
					}
				}
				if key == building {
					named[want.Rollup.Blocked[0].Decision] = true
				}
			}
			// A project under another is its parent's child as well as itself.
			own, above := rows[friends].Project, rows[review].Project
			if at := own.Rollup.LastAt; at != own.ChangedAt || above.Rollup.LastAt != at || above.ChangedAt == at {
				t.Errorf("%s: %s, under %s, changed at %d; its last_at is %d and that of %s, itself changed at %d, is %d; want the same", who, friends, review, own.ChangedAt, at, review, above.ChangedAt, above.Rollup.LastAt)
			}
			if s := above.SinceSeen; s != nil && who != "dev-1" && (s.Count != 2 || !slices.Contains(s.Keys, friends)) {
				t.Errorf("%s: since they looked at %s, %d changed, %v; want 2, %s among them", who, review, s.Count, s.Keys, friends)
			}
			if _, rows := w.listKeys(c, url.Values{"parent": {building}, "with": {"project"}}); rows[task].Key == "" || rows[task].Project != nil {
				t.Errorf("%s: a ticket that is no project lists %+v", who, rows[task])
			}
		}
		// The parts are there to compare, and differ by reader.
		if len(named) < 3 {
			t.Errorf("the readers' first decisions under %s are %v; want three or more, each its reader's own", building, named)
		}
		for _, part := range []string{"title", "parent", "since", "approval", "by", "without", "after"} {
			if seen[part] == 0 {
				t.Errorf("no reader was shown a %s, so the comparison says nothing of it", part)
			}
		}
	})
}

// projectTrio makes a building project, whose key it gives, an effort under it whose plan waits
// for approval, and another project, and has each of them read all that a
// project may need read: decisions of two people, a ticket made from a
// dropped step, a question to a role an agent alone holds, and changes by
// dev since lead looked.
func (w *world) projectTrio(dev *apitest.Client, name string) string {
	w.t.Helper()
	building := w.blockedArc(name, 2)
	step := w.planItem(building, "The total counts the discount", "")
	w.create(w.lead, apitest.PA, body{"title": "Count the discount", "parent": building, "fields": body{"from_item": step}})
	w.setStep(building, step, "dropped")
	effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": name + ", gift cards", "parent": building})
	w.setState(effort, "shaping")
	w.planItem(effort, "A gift card pays", "The card is charged")
	w.move(dev, effort, "plan-review", nil)
	asking := w.arcIn("building", name+", receipts")
	kid := w.child(asking, "Print the total")
	question := w.appendEntry(w.lead, kid, body{"type": "question", "body": "Which font does the receipt use?", "fields": body{"addressee": "role:implementer"}}).Entry.ID
	w.lead.Call("wait.add", apitest.P{"key": kid}, body{"idempotency_key": "trio-" + kid, "kind": "question", "target": question, "reason": "The font decides the width."}).
		WantStatus(w.t, http.StatusCreated)
	for _, key := range []string{building, effort, asking} {
		w.lead.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": key, "seq": w.get(w.lead, key, nil).ReadSeq}).WantSuccess(w.t)
		w.create(dev, apitest.PA, body{"title": "Totals of " + key, "parent": key})
	}
	return building
}

// readProjects is lead reading a page of PA's projects through q, with their
// blocks or without.
func (w *world) readProjects(q store.Queryer, in api.TicketListIn) *api.TicketListOut {
	w.t.Helper()
	lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
	in.Type, in.Limit = "arc", 200
	c := &core.ReadCmd{Actor: lead, WS: w.WS(apitest.PA), WSKey: apitest.PA, Now: w.Clock.NowMs()}
	out, err := ticket.ListThrough(core.WithClock(context.Background(), w.Clock), c, &in, q)
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

// TestListWithProjectCost (BAT-293): the blocks of a page of projects take as
// many statements for 24 projects as for 3 that need every kind of read, since
// each kind is one statement for all, past those the list makes without them;
// a page stops at ProjectPageBudget, its next going on from it; and a list
// longer than ProjectsAtOnce reads no more of them once its page is full.
func TestListWithProjectCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		w.Agent("impl-1", "box-k", "implementer")
		read := func(in api.TicketListIn) (*api.TicketListOut, int) {
			t.Helper()
			n, plain := 0, 0
			out := w.readProjects(rollupReads{w.Store().R, &n}, in)
			w.readProjects(rollupReads{w.Store().R, &plain}, api.TicketListIn{Cursor: in.Cursor})
			return out, n - plain
		}
		in := api.TicketListIn{With: ticket.WithProject}
		w.projectTrio(dev, "Checkout redesign")
		small, few := read(in)
		for _, r := range small.Tickets {
			p := r.Project
			if p.SinceSeen == nil || p.SinceSeen.Count == 0 {
				t.Errorf("%s: nothing changed since lead looked", r.Key)
			}
			if r.State == "plan-review" != (p.Plan != nil) || r.State == "plan-review" != (p.ApprovalOwedBy != "") {
				t.Errorf("%s in %s: plan %+v, its approval owed by %q", r.Key, r.State, p.Plan, p.ApprovalOwedBy)
			}
		}
		for i := range 7 {
			w.projectTrio(dev, fmt.Sprintf("Refunds redesign %d", i))
		}
		all, many := read(in)
		t.Logf("%s: the blocks of %d projects take %d statements, of %d %d", engine, len(small.Tickets), few, len(all.Tickets), many)
		if len(small.Tickets) != 3 || len(all.Tickets) != 24 || all.NextCursor != "" || many != few {
			t.Errorf("%d projects take %d statements and %d, cursor %q, take %d; want 3 and 24, each in one page, and as many for both",
				len(small.Tickets), few, len(all.Tickets), all.NextCursor, many)
		}

		restore := ticket.SetProjectPageBudget(8 << 10)
		var got []api.TicketRow
		for next, pages := in, 0; pages < 30; pages++ {
			page := w.readProjects(w.Store().R, next)
			got = append(got, page.Tickets...)
			if next.Cursor = page.NextCursor; next.Cursor == "" {
				if pages == 0 {
					t.Error("under 8 KB: 24 projects fill no page")
				}
				break
			}
		}
		if a, b := jsonOf(t, got), jsonOf(t, all.Tickets); a != b {
			t.Errorf("the pages under 8 KB hold %s\nwant what one page holds, %s", a, b)
		}
		restore()

		for i := range ticket.ProjectsAtOnce + 1 - len(all.Tickets) {
			w.arcIn("done", fmt.Sprintf("Finished %02d", i))
		}
		long, twice := read(in)
		for i, r := range long.Tickets { // the 51st is of a second round
			if p := r.Project; p == nil || p.Rollup == nil || r.State == "done" && len(p.Rollup.States) > 0 || i < len(all.Tickets) && jsonOf(t, r) != jsonOf(t, all.Tickets[i]) {
				t.Errorf("of %d projects, %s, number %d, lists %s", len(long.Tickets), r.Key, i+1, jsonOf(t, r))
			}
		}
		defer ticket.SetProjectPageBudget(8 << 10)()
		if _, once := read(in); len(long.Tickets) != ticket.ProjectsAtOnce+1 || once != many || twice <= many {
			t.Errorf("the blocks of %d projects take %d statements, and %d under 8 KB; want more than %d, and %d", len(long.Tickets), twice, once, many, many)
		}
	})
}

// everyOne is a plan step, SQLite's or PostgreSQL's, that reads every row a
// workspace has of a table a project's figures come from. The tests'
// PostgreSQL has rows enough for tickets and events alone (manyMore).
var everyOne = regexp.MustCompile(`INDEX (sqlite_autoindex_)?(ticket|event|claim|wait|entry|item|decision)_\w+ \(workspace_id=\?\)|SCAN (ticket|event|claim|wait|entry|item|decision|[a-w]|da)\b` +
	`|INDEX wait_target_state \(workspace_id=\? AND kind=\?\)|Seq Scan on (ticket|event)\b|(using|on) (ticket|event)_\w+ .*\n\s*Index Cond: \(workspace_id = \S+\)\n`)

// TestListWithProjectReadsItsOwn (BAT-293): the statements that read a page
// of projects start at the projects, whether it has 6 or 27, and those of a
// project read alone at that one, and never read
// every ticket, event, claim, wait, entry or step of the workspace: SQLite,
// with no statistics, takes some lengths of a list of ids for more work than
// that. PostgreSQL plans by its own, with many more tickets and moves. One
// statement does read every ticket that has a step, once a page with a plan
// that waits: stepsWithoutTickets', since a ticket made from a step may be
// anywhere.
func TestListWithProjectReadsItsOwn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		w.Agent("impl-1", "box-k", "implementer")
		pages := map[int][][]any{}
		page := func(with string) (kept [][]any, n int) {
			out := w.readProjects(keptAll{keptReads{w.Store().R, &kept}}, api.TicketListIn{With: with})
			return kept, len(out.Tickets)
		}
		for i := range 8 {
			w.projectTrio(dev, fmt.Sprintf("Checkout redesign %d", i))
			if i == 0 {
				var kept [][]any
				lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
				if _, err := ticket.ArcRollup(core.WithClock(context.Background(), w.Clock), w.Store().R, keptAll{keptReads{w.Store().R, &kept}}, w.WS(apitest.PA), w.Clock.NowMs(), lead,
					w.projectTrio(dev, "Search")); err != nil {
					t.Fatal(err)
				}
				pages[1] = kept
			}
			if i == 0 || i == 7 {
				kept, n := page(ticket.WithProject)
				pages[n] = kept
			}
		}
		// The list's own statements, whose plans are not the blocks'.
		plain, list := map[string]bool{}, regexp.MustCompile(`\?(, \?)*`)
		shape := func(q any) string { return list.ReplaceAllString(q.(string), "?") }
		kept, _ := page("")
		for _, k := range kept {
			plain[shape(k[0])] = true
		}
		tx, err := w.Store().W.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		explain := "EXPLAIN QUERY PLAN "
		if engine == store.Postgres {
			explain = "EXPLAIN "
			manyMore(t, w, tx)
		}
		for n, kept := range pages {
			var all strings.Builder
			held := 0
			for _, k := range kept {
				if plain[shape(k[0])] || strings.Contains(k[0].(string), "fields LIKE") {
					continue
				}
				held++
				plan := planOf(t, tx, engine, explain, k)
				all.WriteString(plan)
				if step := everyOne.FindString(plan); step != "" {
					t.Errorf("a page of %d projects reads every row of the workspace (%s):\n%s\nits plan:\n%s", n, step, k[0], plan)
				}
			}
			want := []string{"SEARCH t USING INDEX ticket_parent (workspace_id=? AND parent_id=?)", "SEARCH e USING INDEX event_object (workspace_id=? AND object_id=?)",
				"SEARCH c USING INDEX claim_ticket (workspace_id=? AND ticket_id=?)", "SEARCH w USING INDEX wait_ticket_state (workspace_id=? AND ticket_id=? AND state=?)"}
			if engine == store.Postgres {
				want = []string{"ticket_parent", "event_object"}
			}
			for _, step := range want {
				if !strings.Contains(all.String(), step) {
					t.Errorf("a page of %d projects: no step %q in the plans of %d statements:\n%s", n, step, held, all.String())
				}
			}
		}
		if len(pages) != 3 || len(pages[1]) == 0 || len(pages[6]) == 0 || len(pages[27]) == 0 {
			t.Errorf("pages of %d sizes; want a project alone, one of 6 projects and one of 27", len(pages))
		}
	})
}

// planOf is the engine's plan of a statement kept, its steps a line each.
func planOf(t *testing.T, tx *store.Tx, engine store.Engine, explain string, kept []any) string {
	t.Helper()
	rows, err := tx.QueryContext(context.Background(), explain+kept[0].(string), kept[1:]...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var step string
		into := []any{&id, &parent, &unused, &step}
		if engine == store.Postgres {
			into = into[3:]
		}
		if err := rows.Scan(into...); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(step + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return plan.String()
}
