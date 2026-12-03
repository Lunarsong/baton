package apitest_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAssignSuggest: assignee.suggest through the real operations. Agents
// claim, hand off and release on done-alike history; a viewer asks; the
// pick names whom, why and from which tickets, within its budget; for an
// existing ticket it ranks that ticket's own text; an unknown ticket or
// type is refused.
func TestAssignSuggest(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		viewer := w.Human("vic", apitest.Viewer, apitest.PA)
		impl1 := w.Agent("impl-1", "host-1", "implementer")
		impl2 := w.Agent("impl-2", "host-2", "implementer")
		type m = map[string]any
		ws := apitest.P{"ws": apitest.PA}
		suggest := func(b m) api.AssigneeSuggestOut {
			t.Helper()
			var out api.AssigneeSuggestOut
			r := viewer.Call("assignee.suggest", ws, b).WantSuccess(t)
			if n := len(r.Body); n > api.AssignSuggestMax {
				t.Fatalf("assignee.suggest's reply is %d bytes, over %d: %s", n, api.AssignSuggestMax, r.Body)
			}
			r.JSON(t, &out)
			return out
		}
		file := func(title, path string) string {
			t.Helper()
			var out api.TicketCreateOut
			lead.Call("ticket.create", ws, m{"title": title, "type": "task", "summary": m{"goal": "It works again."},
				"signals": m{"paths": []string{path}}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		gift := m{"text": "Gift card balance is stale after a refund", "paths": []string{"giftcards/balance.go"}, "type": "task"}

		if v := suggest(gift).AssignedView; v.Reason != api.AssignNoHistory || v.To != "" || v.Detail != "" {
			t.Fatalf("a board with no tickets: got %+v, want no_history with no detail", v)
		}

		for _, f := range [][2]string{{"Export columns in the wrong order", "exports/orders.go"}, {"Shipping label prints twice", "shipping/label.go"},
			{"Discount code rejected at checkout", "discounts/codes.go"}, {"Password reset mail never arrives", "accounts/reset.go"},
			{"Receipt footer shows the wrong address", "receipts/footer.go"}} {
			file(f[0], f[1])
		}
		var gifts []string
		for i, title := range []string{"Gift card balance is stale after a refund", "Gift card balance shows the old amount after a refund",
			"Refunded gift card keeps its stale balance"} {
			k := file(title, "giftcards/balance.go")
			gifts = append(gifts, k)
			impl2.Call("claim.take", apitest.P{"key": k}, m{}).WantSuccess(t)
			impl2.Call("entry.append", apitest.P{"key": k}, m{"idempotency_key": "h-" + k, "type": "handoff",
				"fields": m{"stopped_at": "Balance reads the ledger; checks green."}}).WantStatus(t, http.StatusCreated)
			impl2.Call("claim.release", apitest.P{"key": k}, m{}).WantSuccess(t)
			if i == 0 {
				impl1.Call("entry.append", apitest.P{"key": k}, m{"idempotency_key": "h1-" + k, "type": "handoff",
					"fields": m{"stopped_at": "Looked at the cache; handed to impl-2."}}).WantStatus(t, http.StatusCreated)
			}
		}

		out := suggest(gift)
		v := out.AssignedView
		if !v.Sure || v.To != "impl-2" || v.Reason != api.AssignSimilar || v.N < 2 || len(v.Tickets) != v.N || v.Best != "" || out.AsOfSeq == 0 {
			t.Fatalf("impl-2 worked on all three: got %+v (as of %d), want a sure pick of impl-2 from its tickets", v, out.AsOfSeq)
		}
		for _, k := range v.Tickets {
			if !contains(gifts, k) {
				t.Fatalf("the pick's tickets %v name %s, not one of %v", v.Tickets, k, gifts)
			}
		}

		// For an existing ticket: its own text and signals are ranked, and
		// the ticket itself is not evidence.
		asked := file("Gift card balance is stale after a refund", "giftcards/balance.go")
		if v := suggest(m{"for": asked}).AssignedView; v.To != "impl-2" || contains(v.Tickets, asked) {
			t.Fatalf("for %s: got %+v, want impl-2 from the other tickets", asked, v)
		}

		for _, bad := range []m{{"for": "PA-999"}, {"text": "x", "type": "epic"}} {
			var p struct{ Code string }
			r := viewer.Call("assignee.suggest", ws, bad).WantStatus(t, http.StatusUnprocessableEntity)
			if err := json.Unmarshal(r.Body, &p); err != nil || p.Code != "invalid_reference" {
				t.Fatalf("assignee.suggest %v: %s, want invalid_reference", bad, r.Body)
			}
		}
	})
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
