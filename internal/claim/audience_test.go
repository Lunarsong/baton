package claim_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestHolderInAudience (ruling 7, R109g #5): the holder joins the audience
// of the events on its ticket beside the assignees, so a note the lead
// appends to a held ticket is addressed to its holder; once the claim ends,
// a later note is not.
func TestHolderInAudience(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		key := newTicket(t, w, 1)
		note := func(n int) {
			w.Lead().Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "aud-note-" + string(rune('0'+n)),
				"type": "note", "body": "A note for whoever holds it."}).WantStatus(t, http.StatusCreated)
		}
		addressed := func() int {
			t.Helper()
			var out api.EventReadOut
			a.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"addressed_to": {"me"}, "after": {"0"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			n := 0
			for _, e := range out.Events {
				if e.Type == "entry.appended" {
					n++
				}
			}
			return n
		}
		// Assigned to the lead first, so the claim assigns no one (R367) and only the holder rule addresses impl-1.
		w.Lead().Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "assignees": []string{apitest.LeadHandle}}).WantSuccess(t)
		take(a, key, nil).WantSuccess(t)
		note(1)
		if n := addressed(); n != 1 {
			t.Fatalf("the holder is addressed %d notes on its ticket, want 1", n)
		}
		a.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		note(2)
		if n := addressed(); n != 1 {
			t.Fatalf("after its release the actor is addressed %d notes, want the 1 from while it held the ticket", n)
		}
	})
}
