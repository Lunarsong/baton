package apitest_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDesignTicket: the helper makes tickets of the design type in the
// design workflow's one state, numbered after the workspace's last ticket,
// without ticket.create, which refuses the type; the world's checks pass
// but for the ticket group, which the helper's rows skip.
func TestDesignTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		var made struct {
			Ticket struct {
				Key string `json:"key"`
			} `json:"ticket"`
		}
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:design-test:1", "title": "Checkout flow"}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		for i, title := range []string{"Checkout design", "Search design"} {
			key := w.DesignTicket(t, apitest.PA, title)
			if want := []string{"PA-2", "PA-3"}[i]; key != want {
				t.Fatalf("after %s, the design ticket is %s, want %s", made.Ticket.Key, key, want)
			}
			var got struct {
				Ticket struct {
					Type  string `json:"type"`
					Title string `json:"title"`
					State string `json:"state"`
				} `json:"ticket"`
			}
			w.Lead().Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if got.Ticket.Type != "design" || got.Ticket.Title != title || got.Ticket.State != "document" {
				t.Fatalf("%s: type %q, title %q, state %q, want design, %q and document", key, got.Ticket.Type, got.Ticket.Title, got.Ticket.State, title)
			}
		}
		w.Check(t)
	})
}
