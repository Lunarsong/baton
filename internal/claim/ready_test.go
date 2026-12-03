package claim_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadyForMeGroups (slice 3 plan, ruling 20): ready_for=me lists the
// tickets the caller's session holds first, then active work nobody holds
// that was parked in the caller's role and whose wait closed, then ready
// work; a ticket another session holds is never ready for the caller.
func TestReadyForMeGroups(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		k1, k2, k3, k4 := newTicket(t, w, 1), newTicket(t, w, 2), newTicket(t, w, 3), newTicket(t, w, 4)
		for _, k := range []string{k1, k2, k3, k4} {
			move(t, w.Lead(), k, 1, "ready")
		}
		take(a, k2, nil).WantSuccess(t)
		take(b, k3, nil).WantSuccess(t)
		// b moves k4 into work, waits on the lead, hands off and parks it;
		// the lead closes the wait.
		take(b, k4, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		var wa api.WaitAddOut
		b.Call("wait.add", apitest.P{"key": k4}, body{"idempotency_key": "ready-w4", "kind": "actor", "target": w.Lead().Handle}).
			WantSuccess(t).JSON(t, &wa)
		b.Call("handoff.write", apitest.P{"key": k4}, body{"idempotency_key": "ready-h4", "stopped_at": "Waiting on the lead's answer."}).
			WantSuccess(t)
		b.Call("claim.release", apitest.P{"key": k4}, body{"park": true}).WantSuccess(t)
		w.Lead().Call("wait.close", apitest.P{"key": k4, "id": wa.Wait.ID}, body{"expected_version": wa.Wait.Version}).WantSuccess(t)

		list := func(c *apitest.Client) []string {
			t.Helper()
			var out api.TicketListOut
			c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, r := range out.Tickets {
				why := r.Why
				if strings.HasPrefix(why, "ready, unassigned") {
					why = "ready, unassigned"
				}
				got = append(got, r.Key+": "+why)
			}
			return got
		}
		for _, tc := range []struct {
			c    *apitest.Client
			want []string
		}{
			{a, []string{k2 + ": held by this session; resume it first", k4 + ": wait closed, parked by role implementer", k1 + ": ready, unassigned"}},
			// b parked k4 and is its assignee since its claim (R367): it is b's as assigned, a's by the role.
			{b, []string{k3 + ": held by this session; resume it first", k4 + ": active, no open wait, assigned to me", k1 + ": ready, unassigned"}},
		} {
			if got := list(tc.c); strings.Join(got, " | ") != strings.Join(tc.want, " | ") {
				t.Errorf("%s's ready_for=me:\n got  %s\n want %s", tc.c.Handle, strings.Join(got, " | "), strings.Join(tc.want, " | "))
			}
		}
	})
}
