package claim_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestClaimedBy (slice 3 plan, section 2; guard claimed_by): ticket.list's
// claimed_by= lists the tickets whose live claim the handle holds, me for
// the caller, nothing for a handle that holds none or does not exist, and
// drops a ticket once its claim ends.
func TestClaimedBy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		k1, k2 := newTicket(t, w, 1), newTicket(t, w, 2)
		newTicket(t, w, 3)
		take(a, k1, nil).WantSuccess(t)
		take(b, k2, nil).WantSuccess(t)
		keys := func(c *apitest.Client, by string) []string {
			t.Helper()
			var out api.TicketListOut
			c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"claimed_by": {by}, "limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			var ks []string
			for _, r := range out.Tickets {
				ks = append(ks, r.Key)
			}
			return ks
		}
		for _, tc := range []struct {
			name string
			c    *apitest.Client
			by   string
			want []string
		}{
			{"the holder's me", a, "me", []string{k1}},
			{"another agent's me", b, "me", []string{k2}},
			{"by handle", w.Lead(), "impl-2", []string{k2}},
			{"a person holding none", w.Lead(), "me", nil},
			{"an unknown handle", w.Lead(), "nobody-here", nil},
		} {
			if got := keys(tc.c, tc.by); !slices.Equal(got, tc.want) {
				t.Errorf("%s: claimed_by=%s lists %v, want %v", tc.name, tc.by, got, tc.want)
			}
		}
		a.Call("session.end", apitest.P{"id": a.SessionID}, body{}).WantSuccess(t)
		if got := keys(w.Lead(), "impl-1"); len(got) != 0 {
			t.Errorf("after the holder's session ended, claimed_by=impl-1 lists %v, want none", got)
		}
	})
}
