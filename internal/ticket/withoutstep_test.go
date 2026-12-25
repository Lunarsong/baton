package ticket_test

import (
	"context"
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
// person's ticket, a smaller arc, a ticket made from a live step or below
// one that is, and one under an arc that is closed or has no open step are
// not warned. The warning is at most 1 KB, and the same command sent again
// answers the same.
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
		found := w.create(w.lead, apitest.PA, body{"title": "Card number search", "parent": arc, "fields": body{"from_item": done}})
		w.setStep(arc, done, "done")
		posted := w.create(w.lead, apitest.PA, body{"title": "Card in an envelope", "parent": arc, "fields": body{"from_item": gone}})
		w.setStep(arc, gone, "dropped")
		task := w.create(w.lead, apitest.PA, body{"title": "Card number field", "parent": arc, "fields": body{"from_item": open[0]}})
		below := w.child(task, "Card number checksum")
		stray := w.child(arc, "Card artwork")
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift card emails", "parent": arc})
		one := w.arcIn("shaping", "Search")
		title := w.planItem(one, "A shopper finds a book by its title", "")
		few := w.arcIn("idea", "Wish lists")
		var wish []string
		for _, text := range []string{"A shopper saves a book for later", "A friend sees the list", "A bought book leaves the list"} {
			wish = append(wish, w.planItem(few, text, ""))
		}
		// Steps whose words are cut at their most bytes, one past the five
		// named: the longest warning.
		wide := w.arcIn("building", "Gift cards abroad")
		var widest []string
		for i := range 6 {
			first := string(rune('ア' + 2*i))
			id := w.planItem(wide, first+strings.Repeat("ギフトカード", 30), "")
			widest = append(widest, fmt.Sprintf("%d “%sギフトカードギフトカードギフトカードギ…” (%s)", i+1, first, id))
		}
		// Two steps at one position, in the order item.list gives them.
		twins := w.arcIn("building", "Order history")
		for _, text := range []string{"A shopper sees past orders", "A shopper orders again", "A shopper hides an order"} {
			w.planItem(twins, text, "")
		}
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE item SET position = (SELECT MIN(i.position) FROM item i WHERE i.ticket_id = item.ticket_id)
			WHERE ticket_id = ? AND text = 'A shopper orders again'`, w.ticketID(twins)); err != nil {
			t.Fatal(err)
		}
		var listed api.ItemListOut
		w.lead.Call("item.list", apitest.P{"key": twins}, nil).WantStatus(t, http.StatusOK).JSON(t, &listed)
		var twin []string
		for i, it := range listed.Items {
			twin = append(twin, fmt.Sprintf("%d “%s” (%s)", i+1, it.Text, it.ID))
		}
		if len(twin) != 3 || listed.Items[0].Text != "A shopper orders again" {
			t.Fatalf("item.list: %q; want the step changed last first", twin)
		}
		settled := w.arcIn("building", "Receipts by email")
		w.setStep(settled, w.planItem(settled, "A shopper gets the receipt by email", ""), "done")
		closed := map[string]string{}
		for _, state := range []string{"done", "dropped"} {
			closed[state] = w.arcIn("building", "Checkout "+state)
			w.planItem(closed[state], "A step left open", "")
			w.setState(closed[state], state)
		}
		loose := w.create(w.lead, apitest.PA, nil)

		many := []string{"Its open steps, by place in the plan: " +
			"2 “A shopper pays with a gift card at checkout” (" + open[0] + "), " +
			"3 “A refund returns to the gift card that paid for the order,…” (" + open[1] + "), " +
			"4 “" + strings.Repeat("ギフトカード", 3) + "ギフ…” (" + open[2] + "), " +
			"5 “Finance sees every gift card charge” (" + open[3] + "), " +
			"6 “The receipt says what the card paid” (" + open[4] + ") and " +
			"2 more, which item.list (GET /v1/tickets/" + arc + "/items) lists", "one of them", "If no step fits, leave it."}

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
			arc  string   // the arc the warning names, "" for no warning
			says []string // the warning's words on the steps, on which it fits and on leaving it
		}{
			{"an agent's under the arc", impl, body{"parent": arc}, arc, many},
			{"an agent's under a ticket of the arc on no step", impl, body{"parent": stray}, arc, many},
			{"an agent's under a ticket on a dropped step", impl, body{"parent": posted}, arc, many},
			{"an agent's under an arc with two steps at one position", impl, body{"parent": twins}, twins, []string{"Its open steps, by place in the plan: " +
				twin[0] + ", " + twin[1] + " and " + twin[2], "one of them", "If no step fits, leave it."}},
			{"an agent's under an arc with three steps", impl, body{"parent": few}, few, []string{"Its open steps, by place in the plan: 1 “A shopper saves a book for later” (" + wish[0] +
				"), 2 “A friend sees the list” (" + wish[1] + ") and 3 “A bought book leaves the list” (" + wish[2] + ")", "one of them", "If no step fits, leave it."}},
			{"an agent's under an arc with one step", impl, body{"parent": one}, one, []string{"Its one open step is step 1 “A shopper finds a book by its title” (" + title + ")", "that step", "If it does not fit, leave it."}},
			{"an agent's under an arc with long steps", impl, body{"parent": wide}, wide, []string{"Its open steps, by place in the plan: " +
				strings.Join(widest[:5], ", ") + " and 1 more, which item.list (GET /v1/tickets/" + wide + "/items) lists", "one of them", "If no step fits, leave it."}},
			{"an agent's made from a step", impl, body{"parent": arc, "fields": body{"from_item": open[1]}}, "", nil},
			{"an agent's under a ticket on a step", impl, body{"parent": task}, "", nil},
			{"an agent's under a ticket on a done step", impl, body{"parent": found}, "", nil},
			{"an agent's two below a ticket on a step", impl, body{"parent": below}, "", nil},
			{"a person's", w.lead, body{"parent": arc}, "", nil},
			{"an agent's smaller arc", impl, body{"parent": arc, "type": "arc"}, "", nil},
			{"an agent's under a smaller arc with no plan", impl, body{"parent": effort}, "", nil},
			{"an agent's under an arc with no open step", impl, body{"parent": settled}, "", nil},
			{"an agent's under a done arc", impl, body{"parent": closed["done"]}, "", nil},
			{"an agent's under a dropped arc", impl, body{"parent": closed["dropped"]}, "", nil},
			{"an agent's under a ticket in no arc", impl, body{"parent": loose}, "", nil},
			{"an agent's with no parent", impl, body{}, "", nil},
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
			if c.arc == "" {
				continue
			}
			want = fmt.Sprintf("%s is on no step of %s's plan, so the plan does not show this work. %s. If it is work on %s, put it there with ticket.update (PATCH /v1/tickets/%s): expected_version 1 and fields.from_item the step's id. %s",
				out.Ticket.Key, c.arc, c.says[0], c.says[1], out.Ticket.Key, c.says[2])
			if got := out.Warnings[0].Detail; got != want {
				t.Errorf("%s: the warning reads\n%s\nwant\n%s", c.what, got, want)
			}
			// 1 KB, less what its four keys of up to 16 characters add to
			// this world's.
			sent, _ := json.Marshal(out.Warnings)
			if most := 1024 - 4*(16-len("PA-1")); len(sent) > most {
				t.Errorf("%s: the warning is %d bytes; at most %d", c.what, len(sent), most)
			}
			t.Logf("%s: %d bytes", c.what, len(sent))
		}
		if t.Failed() {
			return
		}

		b := body{"parent": arc}
		out := create(impl, b)
		key := out.Ticket.Key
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
