package needs_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCheckStrandedProject: an agent whose session ends still holding a
// project it shapes leaves its person a claim_stranded row once its quiet
// hours are over, as on a ticket in progress: Shaping is an active state of the projects' own workflow.
func TestCheckStrandedProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		planner := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "arcs"))
		var out api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("project"), "title": "Checkout", "type": "arc"}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'to-shape' WHERE type = 'arc'"); err != nil {
			t.Fatal(err)
		}
		planner.Call("claim.take", apitest.P{"key": out.Ticket.Key}, body{"move_to": "shaping", "expected_version": 1}).WantSuccess(t)
		planner.Call("session.end", apitest.P{"id": planner.SessionID}, body{"abandon": true}).WantSuccess(t)
		w.Advance(4 * time.Hour)
		var got []api.CheckRow
		for _, r := range section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
			if r.Source == api.CheckClaimStranded {
				got = append(got, r)
			}
		}
		if len(got) != 1 || got[0].Ticket != out.Ticket.Key || got[0].Actor != "plan-1" || got[0].State != "shaping" {
			t.Errorf("lead's claim_stranded rows: %+v; want one, plan-1's on %s in shaping", got, out.Ticket.Key)
		}
	})
}
