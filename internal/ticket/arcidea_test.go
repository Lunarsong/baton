package ticket_test

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcRowsNameFiler (R224, B1-G16): ticket.list type=arc, the Arcs
// page's read, carries each arc's filer with its kind, so the page lists
// an agent's ideas apart; a row of another type carries its filer too
// (BAT-244).
func TestArcRowsNameFiler(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		agents := w.create(impl, apitest.PA, body{"type": "arc", "title": "Cache the tax table"})
		lead := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		task := w.create(impl, apitest.PA, body{"title": "Fix the total"})
		var out api.TicketListOut
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"limit": {"200"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		want := map[string]string{agents: "impl-1/agent", lead: w.lead.Handle + "/human", task: "impl-1/agent"}
		for _, r := range out.Tickets {
			by, ok := want[r.Key]
			if !ok {
				continue
			}
			got := ""
			if r.CreatedBy != nil {
				got = r.CreatedBy.Handle + "/" + r.CreatedBy.Kind
			}
			if got != by {
				t.Errorf("%s (%s) lists created_by %q; want %q", r.Key, r.Type, got, by)
			}
			delete(want, r.Key)
		}
		if len(want) > 0 {
			t.Errorf("rows missing: %v", want)
		}
	})
}

// TestAgentIdeaQuiet (arcs plan, sections 2 and 4; BAT-D14): an agent with
// write and no arcs permission files an arc, which starts in Idea, and the
// idea reaches no person's Waiting on you: no needs.get section and no owed.list
// row names it, where an arc in Plan review is named.
func TestAgentIdeaQuiet(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		idea := w.create(impl, apitest.PA, body{"type": "arc", "title": "Cache the tax table"})
		got := w.get(w.lead, idea, nil).Ticket
		if got.State != "idea" || got.CreatedBy.Kind != "agent" {
			t.Fatalf("%s is %s, filed by a %s; want idea, by an agent", idea, got.State, got.CreatedBy.Kind)
		}
		review := w.arcIn("shaping", "Checkout redesign")
		w.move(w.lead, review, "plan-review", nil)
		for _, c := range []*apitest.Client{w.lead, dev} {
			needs := c.CallQuery("needs.get", nil, nil, nil).WantStatus(t, http.StatusOK)
			owed := c.CallQuery("owed.list", nil, url.Values{"dir": {"by"}}, nil).WantStatus(t, http.StatusOK)
			for _, r := range []*apitest.Response{needs, owed} {
				names := func(key string) bool { return strings.Contains(string(r.Body), strconv.Quote(key)) }
				if names(idea) || !names(review) {
					t.Errorf("%s's %s names the agent's idea %s: %v, the arc in Plan review %s: %v; want false, true",
						c.Handle, r.Op, idea, names(idea), review, names(review))
				}
			}
		}
	})
}

// TestArcRowsNameFinisher (R409; guard arc_row_finisher): ticket.list
// type=arc, the Arcs page's read, carries a done or dropped arc's entry
// into its state, when and by whom, from the event at its
// state_entered_seq, so the page's Finished recently says who accepted or
// dropped it with no read of its own; an open arc's row carries neither.
func TestArcRowsNameFinisher(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		done, dropped, open := w.arcIn("checking", "Checkout redesign"), w.arcIn("building", "Search revamp"), w.arcIn("building", "Refunds")
		w.move(w.lead, done, "done", nil)
		w.move(w.lead, dropped, "dropped", body{"reason": "Not needed."})
		var out api.TicketListOut
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"type": {"arc"}, "limit": {"200"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		got := map[string]api.TicketRow{}
		for _, r := range out.Tickets {
			got[r.Key] = r
		}
		for _, k := range []string{done, dropped} {
			var g api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": k}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			r := got[k]
			if r.StateEnteredAt != g.Ticket.StateEnteredAt || r.StateEnteredBy == nil || r.StateEnteredBy.Handle != w.lead.Handle || r.StateEnteredBy.Kind != "human" {
				t.Errorf("%s (%s) lists state_entered_at %d by %+v; want %d by %s, human", k, r.State, r.StateEnteredAt, r.StateEnteredBy, g.Ticket.StateEnteredAt, w.lead.Handle)
			}
		}
		if r := got[open]; r.StateEnteredAt != 0 || r.StateEnteredBy != nil {
			t.Errorf("open %s lists state_entered_at %d by %+v; want neither", open, r.StateEnteredAt, r.StateEnteredBy)
		}
	})
}

// TestChildRowsNameFinisher (BAT-82): under with=child a project's done and
// closed tickets carry when each was finished and by whom, as ticket.get and
// its move say, also after a later edit; an open one carries neither, nor
// does any ticket's row without with=child.
func TestChildRowsNameFinisher(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		sam := w.Human("sam", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout redesign")
		built, unbuilt, open := w.child(arc, "Round the total"), w.child(arc, "Fax the receipt"), w.child(arc, "Print the total")
		w.setState(built, "approved")
		w.move(w.lead, built, "done", body{"fields": body{"merged_revision": "4f2c9ab"}})
		w.move(sam, unbuilt, "wont-fix", body{"fields": body{"wont_fix_reason": "Nobody owns a fax."}})
		w.lead.Call("ticket.update", apitest.P{"key": built}, body{"expected_version": w.version(built), "title": "Round the total up"}).WantStatus(t, http.StatusOK)
		rows := func(q url.Values) map[string]api.TicketRow {
			t.Helper()
			var out api.TicketListOut
			q["parent"] = []string{arc}
			w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			got := map[string]api.TicketRow{}
			for _, r := range out.Tickets {
				got[r.Key] = r
			}
			return got
		}
		got := rows(url.Values{"with": {"child"}})
		for k, by := range map[string]string{built: w.lead.Handle, unbuilt: "sam"} {
			var g api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": k}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			if r := got[k]; r.StateEnteredAt == 0 || r.StateEnteredAt != g.Ticket.StateEnteredAt || r.StateEnteredBy == nil || r.StateEnteredBy.Handle != by || r.StateEnteredBy.Kind != "human" {
				t.Errorf("%s (%s) lists state_entered_at %d by %+v; want %d by %s, human", k, r.State, r.StateEnteredAt, r.StateEnteredBy, g.Ticket.StateEnteredAt, by)
			}
		}
		if r := got[open]; r.Key == "" || r.StateEnteredAt != 0 || r.StateEnteredBy != nil {
			t.Errorf("open %s lists state_entered_at %d by %+v; want neither", open, r.StateEnteredAt, r.StateEnteredBy)
		}
		for k, r := range rows(url.Values{}) {
			if r.StateEnteredAt != 0 || r.StateEnteredBy != nil {
				t.Errorf("%s without with=child lists state_entered_at %d by %+v; want neither", k, r.StateEnteredAt, r.StateEnteredBy)
			}
		}
	})
}
