package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// asRead is row as c's ticket.get answers of its ticket, one request each:
// what ticket.list with=child must say in one. What ticket.get does not say
// is row's own.
func (w *world) asRead(c *apitest.Client, row api.TicketRow) api.TicketRow {
	w.t.Helper()
	get := w.get(c, row.Key, nil)
	k := get.Ticket
	row.Title, row.Type, row.State, row.Category, row.Priority, row.Labels, row.Assignees = k.Title, k.Type, k.State, k.Category, k.Priority, k.Labels, k.Assignees
	if len(row.Labels) == 0 {
		row.Labels = nil
	}
	if len(row.Assignees) == 0 {
		row.Assignees = nil
	}
	row.CreatedBy = &api.Actor{Handle: k.CreatedBy.Handle, Kind: k.CreatedBy.Kind, HostLabel: k.CreatedBy.HostLabel, HostLabelReported: k.CreatedBy.HostLabelReported}
	row.Item, _ = k.Fields["from_item"].(string)
	row.Truncated = false
	row.Child = &api.RowChild{CreatedAt: k.CreatedAt, AssigneeResponsible: get.AssigneeResponsible}
	if get.Rollup != nil {
		n := 0
		for _, x := range get.Rollup.States {
			n += x
		}
		row.Child.Tickets = &n
	}
	if why, ok := k.Fields["wont_fix_reason"]; ok && k.State == "wont-fix" {
		row.Child.Fields = map[string]any{"wont_fix_reason": why}
	}
	return row
}

// TestListWithChild (BAT-293): ticket.list with=child gives each ticket's
// row whole, with what the reader's own ticket.get says of it that the
// project's page shows: who filed it and on which host, when, its
// assignees' people, an effort's count and a closed ticket's reason. A
// plain row stays as small as it was, and a reader who may not read the
// tickets is refused as ticket.get refuses them.
func TestListWithChild(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, h := range []string{"sam", "pat"} {
			w.Human(h, apitest.Member, apitest.PA)
		}
		vic := w.Human("vic", apitest.Viewer, apitest.PA)
		out := w.Human("kim", apitest.Member, apitest.PB)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.RunBy("sam"))
		w.Agent("plan-1", "box-p", "planner", apitest.RunBy("pat"))

		arc := w.arcIn("building", "Checkout redesign")
		step := w.planItem(arc, "The total counts the discount", "Both codes apply")
		long := strings.Repeat("Größe ", 32) + "am Ende"
		filed := w.create(impl, apitest.PA, body{"title": long, "parent": arc, "labels": []string{"checkout"}, "assignees": []string{"impl-1", "lead", "plan-1"},
			"fields": body{"from_item": step}})
		plain := w.child(arc, "Print the total")
		other := w.create(w.lead, apitest.PA, body{"title": "Plan the receipts", "parent": arc, "assignees": []string{"plan-1"}, "fields": body{"head_revision": "4f2c9ab"}})
		w.setState(other, "in-review") // which requires that field, as a closed state requires its reason
		dropped := w.planItem(arc, "The total is read aloud", "")
		aloud := w.create(w.lead, apitest.PA, body{"title": "Read the total aloud", "parent": arc, "fields": body{"from_item": dropped}})
		w.setStep(arc, dropped, "dropped")
		done := w.child(arc, "Round the total")
		w.setState(done, "done")
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": arc})
		w.setState(w.child(effort, "Balance check"), "done")
		w.child(effort, "Balance in the basket")
		w.setState(w.child(effort, "Balance by fax"), "wont-fix")
		w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Cards for staff", "parent": effort}) // its count takes closed tickets and efforts too
		empty := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Vouchers", "parent": arc})
		closed := w.create(w.lead, apitest.PA, body{"title": "Fax the receipt", "parent": arc, "fields": body{"head_revision": "4f2c9ab"}})
		why := strings.Repeat("Nobody owns a fax. ", 30)
		w.move(w.lead, closed, "wont-fix", body{"fields": body{"wont_fix_reason": "Nobody owns a fax."}})
		_, number := splitKey(t, closed) // a config may let the reason be longer than ticket.get's cut
		if _, err := w.Store().W.ExecContext(t.Context(), "UPDATE ticket SET fields = ? WHERE workspace_id = ? AND number = ?",
			jsonOf(t, body{"head_revision": "4f2c9ab", "wont_fix_reason": why}), w.WS(apitest.PA), number); err != nil {
			t.Fatal(err)
		}
		hidden := w.child(arc, "Use the key of the till")
		target := []map[string]string{{"object": "ticket", "id": hidden, "field": "title"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key in the title", "as_of_seq": plan.AsOfSeq}).WantSuccess(t)

		q := func(with string) url.Values {
			v := url.Values{"parent": {arc}}
			if with != "" {
				v.Set("with", with)
			}
			return v
		}
		for who, c := range map[string]*apitest.Client{"lead": w.lead, "vic": vic, "impl-1": impl} {
			keys, rows := w.listKeys(c, q(ticket.WithChild))
			if len(keys) != 9 {
				t.Fatalf("%s lists %v; want the project's 9 tickets", who, keys)
			}
			for _, key := range keys {
				if got, want := jsonOf(t, rows[key]), jsonOf(t, w.asRead(c, rows[key])); got != want {
					t.Errorf("%s: %s lists %s\nwant, as read by itself, %s", who, key, got, want)
				}
			}
			// What the comparison compares is there, each ticket's own.
			if r := rows[aloud]; r.Item != dropped || r.Step != 0 {
				t.Errorf("%s: a ticket of a dropped step lists %s; want the step's id and no place", who, jsonOf(t, r))
			}
			f := rows[filed]
			if f.Title != long || f.CreatedBy.HostLabel != "box-k" || f.Item != step || f.Step != 1 || !slices.Equal(f.Assignees, []string{"impl-1", "lead", "plan-1"}) {
				t.Errorf("%s: the ticket impl-1 filed lists %s; want it whole", who, jsonOf(t, f))
			}
			for key, want := range map[string]map[string][]string{filed: {"impl-1": {"sam"}, "plan-1": {"pat"}}, other: {"plan-1": {"pat"}}, plain: nil} {
				if got := rows[key].Child.AssigneeResponsible; !reflect.DeepEqual(got, want) {
					t.Errorf("%s: %s names its assignees' people %v; want %v", who, key, got, want)
				}
			}
			for key, want := range map[string]string{effort: "4", empty: "0", plain: "null", closed: "null"} {
				if got := jsonOf(t, rows[key].Child.Tickets); got != want {
					t.Errorf("%s: %s counts %s tickets; want %s", who, key, got, want)
				}
			}
			if got, _ := rows[closed].Child.Fields["wont_fix_reason"].(string); !strings.HasPrefix(got, "Nobody owns a fax.") || len(got) >= len(why) || len(rows[closed].Child.Fields) != 1 {
				t.Errorf("%s: the closed ticket's fields are %v; want its reason alone, cut as ticket.get cuts it", who, rows[closed].Child.Fields)
			}
			if got := rows[hidden].Title; strings.Contains(got, "till") {
				t.Errorf("%s: a redacted title reads %q", who, got)
			}
			// Asked for by nobody, none of it is sent.
			_, few := w.listKeys(c, q(""))
			for _, key := range keys {
				if r := few[key]; r.Child != nil || r.CreatedBy.HostLabel != "" || core.EncodedLen(r) > ticket.RowBudget {
					t.Errorf("%s: a plain list's row of %s is %s", who, key, jsonOf(t, r))
				}
			}
			if !few[filed].Truncated {
				t.Errorf("%s: the plain row of %s is whole, so the comparison says nothing of a cut one", who, filed)
			}
		}
		list, get := out.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q(ticket.WithChild), nil), out.Call("ticket.get", apitest.P{"key": plain}, nil)
		if list.Status != get.Status || list.Status < 400 {
			t.Errorf("a person of another workspace is answered %d by the list and %d by ticket.get; want both to refuse", list.Status, get.Status)
		}
	})
}

// TestListWithChildCost (BAT-293): a page of a project's tickets takes as
// many statements for 51 tickets as for one, each ticket with what is its
// own; its statements start at the rows, never at the workspace's every
// ticket; a page stops at ProjectPageBudget and its next goes
// on from it; and its cursor is no plain list's.
func TestListWithChildCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for i := range 3 {
			who := fmt.Sprintf("dev-%d", i)
			w.Human(who, apitest.Member, apitest.PA)
			w.Agent(fmt.Sprintf("impl-%d", i), "box-k", "implementer", apitest.RunBy(who))
		}
		arc := w.arcIn("building", "Checkout redesign")
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		read := func(q store.Queryer, in api.TicketListIn) *api.TicketListOut {
			t.Helper()
			in.Parent, in.Limit = arc, 200
			c := &core.ReadCmd{Actor: lead, WS: w.WS(apitest.PA), WSKey: apitest.PA, Now: w.Clock.NowMs()}
			out, err := ticket.ListThrough(core.WithClock(context.Background(), w.Clock), c, &in, q)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		in := api.TicketListIn{With: ticket.WithChild}
		type kid struct {
			people  map[string][]string
			tickets string
		}
		want := map[string]kid{}
		var statements [][][]any
		var all *api.TicketListOut
		for _, n := range []int{1, 50, 51} {
			for i := len(want); i < n; i++ {
				agent, dev := fmt.Sprintf("impl-%d", i%3), fmt.Sprintf("dev-%d", i%3)
				k := kid{people: map[string][]string{agent: {dev}}, tickets: "null"}
				b := body{"title": fmt.Sprintf("Part %02d", i), "parent": arc, "assignees": []string{agent}}
				if i%5 == 0 { // the first and the 51st are efforts
					b["type"], k.tickets = "arc", fmt.Sprint(i%2+1)
				}
				key := w.create(w.lead, apitest.PA, b)
				for range map[bool]int{true: i%2 + 1}[i%5 == 0] {
					w.child(key, "A part of "+key)
				}
				want[key] = k
			}
			var kept [][]any
			all = read(keptAll{keptReads{w.Store().R, &kept}}, in)
			statements = append(statements, kept)
			if len(all.Tickets) != n || all.NextCursor != "" {
				t.Fatalf("a project of %d tickets lists %d, cursor %q", n, len(all.Tickets), all.NextCursor)
			}
			for i, r := range all.Tickets {
				if k := want[r.Key]; !reflect.DeepEqual(r.Child.AssigneeResponsible, k.people) || jsonOf(t, r.Child.Tickets) != k.tickets {
					t.Errorf("of %d tickets, %s, number %d, says %s; want %v and %s tickets", n, r.Key, i+1, jsonOf(t, r.Child), k.people, k.tickets)
				}
			}
		}
		var plain [][]any
		read(keptAll{keptReads{w.Store().R, &plain}}, api.TicketListIn{})
		one, most := len(statements[0]), len(statements[2])
		t.Logf("%s: a page of one ticket takes %d statements, of 50 %d, of 51 %d; a plain list of 51 %d", engine, one, len(statements[1]), most, len(plain))
		if one != most || len(statements[1]) != most || most > len(plain)+2 {
			t.Errorf("a page of 1, 50 and 51 tickets takes %d, %d and %d statements, a plain list %d; want as many for each, and at most two more than a plain list",
				one, len(statements[1]), most, len(plain))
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
		known := map[string]bool{}
		for _, k := range plain {
			known[k[0].(string)] = true
		}
		own := 0
		for _, k := range statements[2] {
			if known[k[0].(string)] {
				continue
			}
			own++
			if plan := planOf(t, tx, engine, explain, k); everyOne.MatchString(plan) {
				t.Errorf("a page of 51 tickets reads every row of the workspace:\n%s\nits plan:\n%s", k[0], plan)
			}
		}
		if own != 2 {
			t.Errorf("a page of 51 tickets has %d statements a plain list has not; want 2, its efforts' counts and its assignees' people", own)
		}

		defer ticket.SetProjectPageBudget(8 << 10)()
		var got []api.TicketRow
		next := in
		for pages := 1; ; pages++ {
			page := read(w.Store().R, next)
			got = append(got, page.Tickets...)
			if next.Cursor = page.NextCursor; next.Cursor == "" || pages > 30 {
				if pages < 2 {
					t.Error("under 8 KB: 51 tickets fill no page")
				}
				break
			}
			w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"parent": {arc}, "limit": {"200"}, "cursor": {next.Cursor}}, nil).WantStatus(t, http.StatusBadRequest)
		}
		if a, b := jsonOf(t, got), jsonOf(t, all.Tickets); a != b {
			t.Errorf("the pages under 8 KB hold %s\nwant what one page holds, %s", a, b)
		}
	})
}
