package ticket_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestTicketWithoutStep (guard ticket_without_step): an agent's ticket
// under an arc whose plan has open steps, made from none of them, is kept
// with a warning that names the open steps, five and a count, by place,
// words and id, and the ticket.update that puts it on one, which works as
// the warning gives it. The arc is the nearest one above the ticket. A
// person's ticket, a smaller arc, a ticket made from a step, and one under
// an arc that is closed or has no open step are not warned. The warning
// is at most 1 KB, and the same command sent again answers the same.
func TestTicketWithoutStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		arc := w.arcIn("building", "Gift cards at checkout")
		done := w.planItem(arc, "Support finds a gift card by its number", "")
		gone := w.planItem(arc, "Gift cards by post", "")
		var open []string
		for _, text := range []string{
			"A shopper pays with a gift card at checkout",
			"A refund returns to the gift card that paid for the order, whatever else was in the basket",
			strings.Repeat("ギフトカード", 30),
			"Finance sees every gift card charge",
			"The receipt says what the card paid",
			"A shopper sees the balance left",
			"A lost card is replaced",
		} {
			open = append(open, w.planItem(arc, text, ""))
		}
		w.setStep(arc, done, "done")
		w.setStep(arc, gone, "dropped")
		task := w.create(w.lead, apitest.PA, body{"title": "Card number field", "parent": arc, "fields": body{"from_item": open[0]}})
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift card emails", "parent": arc})
		one := w.arcIn("shaping", "Search")
		w.planItem(one, "A shopper finds a book by its title", "")
		settled := w.arcIn("building", "Receipts by email")
		w.setStep(settled, w.planItem(settled, "A shopper gets the receipt by email", ""), "done")
		closed := map[string]string{}
		for _, state := range []string{"done", "dropped"} {
			closed[state] = w.arcIn("building", "Checkout "+state)
			w.planItem(closed[state], "A step left open", "")
			w.setState(closed[state], state)
		}
		loose := w.create(w.lead, apitest.PA, nil)

		n := 0
		create := func(c *apitest.Client, b body) api.TicketCreateOut {
			t.Helper()
			n++
			b["title"], b["summary"] = apitest.NextTitle(t), body{"goal": "The order total is right."}
			b["idempotency_key"] = fmt.Sprintf("PA:without-step:%d", n)
			var out api.TicketCreateOut
			c.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		for _, c := range []struct {
			what string
			as   *apitest.Client
			b    body
			arc  string // the arc the warning names, "" for no warning
		}{
			{"an agent's under the arc", impl, body{"parent": arc}, arc},
			{"an agent's under a ticket of the arc", impl, body{"parent": task}, arc},
			{"an agent's under an arc with one step", impl, body{"parent": one}, one},
			{"an agent's made from a step", impl, body{"parent": arc, "fields": body{"from_item": open[1]}}, ""},
			{"a person's", w.lead, body{"parent": arc}, ""},
			{"an agent's smaller arc", impl, body{"parent": arc, "type": "arc"}, ""},
			{"an agent's under a smaller arc with no plan", impl, body{"parent": effort}, ""},
			{"an agent's under an arc with no open step", impl, body{"parent": settled}, ""},
			{"an agent's under a done arc", impl, body{"parent": closed["done"]}, ""},
			{"an agent's under a dropped arc", impl, body{"parent": closed["dropped"]}, ""},
			{"an agent's under a ticket in no arc", impl, body{"parent": loose}, ""},
			{"an agent's with no parent", impl, body{}, ""},
		} {
			out := create(c.as, c.b)
			want := ""
			if c.arc != "" {
				want = "ticket_without_step:fields.from_item"
			}
			if got := codes(out.Warnings); got != want {
				t.Errorf("%s: warnings %q; want %q", c.what, got, want)
				continue
			}
			if c.arc != "" && !strings.HasPrefix(out.Warnings[0].Detail, out.Ticket.Key+" is on no step of "+c.arc+"'s plan") {
				t.Errorf("%s: %q does not name %s and %s", c.what, out.Warnings[0].Detail, out.Ticket.Key, c.arc)
			}
		}
		if t.Failed() {
			return
		}

		b := body{"parent": arc}
		out := create(impl, b)
		key := out.Ticket.Key
		want := key + " is on no step of " + arc + "'s plan, so the plan does not show this work. Its open steps are " +
			"2 “A shopper pays with a gift card at checkout” (" + open[0] + "), " +
			"3 “A refund returns to the gift card that paid for the order,…” (" + open[1] + "), " +
			"4 “" + strings.Repeat("ギフトカード", 4) + "ギ…” (" + open[2] + "), " +
			"5 “Finance sees every gift card charge” (" + open[3] + "), " +
			"6 “The receipt says what the card paid” (" + open[4] + ") and " +
			"2 more, which item.list (GET /v1/tickets/" + arc + "/items) lists. " +
			"If it is work on one of them, put it there with ticket.update (PATCH /v1/tickets/" + key + "): expected_version 1 and fields.from_item the step's id. If no step fits, leave it."
		if got := out.Warnings[0].Detail; got != want {
			t.Errorf("the warning reads\n%s\nwant\n%s", got, want)
		}
		sent, _ := json.Marshal(out.Warnings)
		if t.Logf("the warning is %d bytes", len(sent)); len(sent) > 1024 {
			t.Errorf("the warning is %d bytes; at most 1,024", len(sent))
		}
		var again api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusOK).JSON(t, &again)
		if again.Ticket.Key != key || !reflect.DeepEqual(again.Warnings, out.Warnings) {
			t.Errorf("sent again: %s with %+v; want %s with %+v", again.Ticket.Key, again.Warnings, key, out.Warnings)
		}
		// The call as the warning gives it, by the agent it warned.
		impl.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "fields": body{"from_item": open[1]}}).WantStatus(t, http.StatusOK)

		var made api.ItemMakeTicketsOut
		impl.Call("item.make_tickets", apitest.P{"key": arc}, body{"idempotency_key": "PA:without-step:all"}).WantSuccess(t).JSON(t, &made)
		if len(made.Tickets) != len(open)-2 || strings.Contains(codes(made.Warnings), "ticket_without_step") {
			t.Errorf("item.make_tickets: %d tickets, warnings %q; want %d and no ticket_without_step", len(made.Tickets), codes(made.Warnings), len(open)-2)
		}
	})
}
