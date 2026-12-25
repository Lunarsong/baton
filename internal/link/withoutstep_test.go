package link_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestLinkWithoutStep (guard ticket_without_step): an agent's child-of or
// parent-of that leaves a ticket under an arc whose plan has open steps, on
// none of them, replies with ticket.create's warning, for the child at its
// new version, and the ticket.update it gives works as sent. A child that
// names a live step of the plan, or goes under a ticket that does, a
// person's link, a smaller arc, the parent already set and a link of
// another kind reply without the member warnings.
func TestLinkWithoutStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		planned := func(title, step string) (string, string) {
			t.Helper()
			arc := w.ticket(w.lead, body{"type": "arc", "title": title})
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'building' WHERE workspace_id = ? AND number = ?",
				w.WS(apitest.PA), strings.TrimPrefix(arc, "PA-")); err != nil {
				t.Fatal(err)
			}
			var out api.ItemAddOut
			w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": step}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return arc, out.Item.ID
		}
		arc, step := planned("Gift cards at checkout", "A shopper pays with a gift card")
		other, otherStep := planned("Search", "A shopper finds a book by its title")
		on := w.ticket(w.lead, body{"parent": arc, "fields": body{"from_item": step}})
		off := w.ticket(w.lead, body{"parent": arc})
		loose := func() string { return w.ticket(w.impl, nil) }
		family := loose()
		w.ticket(w.lead, body{"parent": family})
		// Made from a step of the arc, then taken out from under it.
		back := w.ticket(w.lead, body{"parent": arc, "fields": body{"from_item": step}})
		w.lead.Call("link.remove", apitest.P{"key": back, "id": "parent"}, body{"expected_version": w.ticketVersion(back)}).WantSuccess(t)
		moved := w.ticket(w.lead, body{"parent": other, "fields": body{"from_item": otherStep}})
		same := loose()
		w.link(w.lead, same, body{"kind": "child-of", "target": arc})
		effort := w.ticket(w.lead, body{"type": "arc", "title": "Gift card emails"})

		for _, c := range []struct {
			what              string
			as                *apitest.Client
			key, kind, target string
			child             string // the ticket the warning names, "" for none
		}{
			{"child-of the arc", w.impl, loose(), "child-of", arc, "key"},
			{"parent-of from the arc, a ticket with a child of its own", w.impl, arc, "parent-of", family, "target"},
			{"child-of a ticket of the arc on no step", w.impl, loose(), "child-of", off, "key"},
			{"child-of the arc, on another arc's step", w.impl, moved, "child-of", arc, "key"},
			{"child-of a ticket on a step", w.impl, loose(), "child-of", on, ""},
			{"child-of the arc, on its step", w.impl, back, "child-of", arc, ""},
			{"child-of the parent it has", w.impl, same, "child-of", arc, ""},
			{"a person's child-of", w.pat, loose(), "child-of", arc, ""},
			{"a smaller arc", w.impl, effort, "child-of", arc, ""},
			{"relates-to", w.impl, loose(), "relates-to", arc, ""},
		} {
			r := w.addLink(c.as, c.key, body{"kind": c.kind, "target": c.target}).WantSuccess(t)
			var out api.LinkAddOut
			r.JSON(t, &out)
			if c.child == "" {
				if strings.Contains(string(r.Body), "warnings") {
					t.Errorf("%s: %s; want no warnings", c.what, r.Body)
				}
				continue
			}
			child := c.key
			if c.child == "target" {
				child = c.target
			}
			version := w.ticketVersion(child)
			want := fmt.Sprintf("%s is on no step of %s's plan, so the plan does not show this work. Its one open step is step 1 “A shopper pays with a gift card” (%s). If it is work on that step, put it there with ticket.update (PATCH /v1/tickets/%s): expected_version %d and fields.from_item the step's id. If it does not fit, leave it.",
				child, arc, step, child, version)
			if len(out.Warnings) != 1 || out.Warnings[0].Code != "ticket_without_step" || out.Warnings[0].Field != "fields.from_item" || out.Warnings[0].Detail != want {
				t.Errorf("%s: warnings %+v; want ticket_without_step on fields.from_item, %q", c.what, out.Warnings, want)
				continue
			}
			// The call as the warning gives it, by the agent it warned.
			c.as.Call("ticket.update", apitest.P{"key": child}, body{"expected_version": version, "fields": body{"from_item": step}}).WantStatus(t, http.StatusOK)
		}
	})
}
