package decision_test

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDecisionListAbout (R469, R472): each decision.list row names the
// ticket it is about: the first ticket it blocks, else the first it is
// about, by number; one with neither names none. The page lists each
// ticket its rows name once, in the order they name it, with its title cut
// to 80 characters and marked, and its nearest arc; then arcs lists those
// arcs once each, and each effort's parent. A page lists only what its own
// rows name. Guard decision_list_about.
func TestDecisionListAbout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		create := func(title string, extra body) string {
			t.Helper()
			b := body{"idempotency_key": w.key("PA:ticket"), "title": title}
			for k, v := range extra {
				b[k] = v
			}
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": "PA"}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		project := create("Checkout", body{"type": "arc"})
		effort := create("Gift cards", body{"type": "arc", "parent": project})
		discount := create("Apply the discount code before the gift card", body{"parent": effort,
			"summary": body{"goal": "Totals follow the decided order."}})
		long := strings.Repeat("Receipts show the gift card balance left ", 3)
		receipt := create(long, body{"parent": project})
		loose := create("Totals round half up", nil)
		w.move(w.lead, discount, "ready", nil).WantStatus(t, http.StatusOK)
		raise := func(blocks, about []string) string {
			t.Helper()
			var f body
			if len(about) > 0 {
				f = body{"about": about}
			}
			return w.raise(w.impl, w.request("technical", "role:owner", blocks, f)).Decision.Key
		}
		// Raised oldest first; the list shows the newest first.
		neither := raise(nil, nil)
		onlyLoose := raise(nil, []string{loose})
		aboutTwo := raise(nil, []string{loose, receipt}) // receipt has the lower number
		blocks := raise([]string{discount}, []string{receipt})
		again := raise([]string{discount}, nil)

		page := w.list(w.lead, url.Values{"limit": {"20"}})
		want := map[string]string{again: discount, blocks: discount, aboutTwo: receipt, onlyLoose: loose, neither: ""}
		got := map[string]string{}
		for _, r := range page.Decisions {
			got[r.Key] = r.Ticket
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the rows' tickets: %v; want %v (the first it blocks, else the first it is about)", got, want)
		}
		cut := string([]rune(long)[:80])
		wantTickets := []api.DecisionTicket{
			{Key: discount, Title: "Apply the discount code before the gift card", Arc: effort},
			{Key: receipt, Title: cut, Arc: project, Truncated: true},
			{Key: loose, Title: "Totals round half up"},
		}
		if !reflect.DeepEqual(page.Tickets, wantTickets) {
			t.Errorf("the page's tickets: %+v; want %+v", page.Tickets, wantTickets)
		}
		effortBrief := api.ArcBrief{Key: effort, Title: "Gift cards", Parent: project}
		projectBrief := api.ArcBrief{Key: project, Title: "Checkout"}
		if !reflect.DeepEqual(page.Arcs, []api.ArcBrief{effortBrief, projectBrief}) {
			t.Errorf("the page's arcs: %+v; want the effort, then its project, once each", page.Arcs)
		}

		// A page of one row lists its ticket and arcs alone: the effort's
		// project comes as its parent, though no ticket on the page names
		// it.
		first := w.list(w.lead, url.Values{"limit": {"1"}})
		if len(first.Decisions) != 1 || first.Decisions[0].Ticket != discount || !reflect.DeepEqual(first.Tickets, wantTickets[:1]) ||
			!reflect.DeepEqual(first.Arcs, []api.ArcBrief{effortBrief, projectBrief}) {
			t.Errorf("a page of one row: %+v, tickets %+v, arcs %+v; want %s's ticket %s, the effort and its project", first.Decisions,
				first.Tickets, first.Arcs, again, discount)
		}
		last := w.list(w.lead, url.Values{"limit": {"1"}, "cursor": {w.list(w.lead, url.Values{"limit": {"4"}}).NextCursor}})
		if len(last.Decisions) != 1 || last.Decisions[0].Key != neither || last.Decisions[0].Ticket != "" || last.Tickets != nil || last.Arcs != nil {
			t.Errorf("the page of the decision about nothing: %+v, tickets %+v, arcs %+v; want %s naming no ticket, no tickets, no arcs",
				last.Decisions, last.Tickets, last.Arcs, neither)
		}
	})
}
