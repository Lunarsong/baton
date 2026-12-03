package needs_test

import (
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNeedsReviewSession (R305): an agent that held a ticket and moved it
// into review still owes its review when the review edge takes a review by
// another session ("session"), which it gives through a session that held
// no claim; under true it never does. lead, a person who wrote its own
// ticket, owes neither under either.
func TestNeedsReviewSession(t *testing.T) {
	for _, kind := range []any{true, "session"} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				w := newWorld(t, engine)
				w.ReviewByOtherAs(t, apitest.PA, kind)
				create := func(title string, assignees ...string) string {
					t.Helper()
					var out api.TicketCreateOut
					w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"), "title": title,
						"summary": body{"goal": "The total is right."}, "assignees": assignees}).WantStatus(t, http.StatusCreated).JSON(t, &out)
					return out.Ticket.Key
				}
				fields := body{"head_revision": "4f2a9c1e",
					"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}
				byImpl := create("Export coupons as CSV", "impl-1", "pat")
				w.move(w.lead, byImpl, "ready", nil)
				w.impl.Call("claim.take", apitest.P{"key": byImpl}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
				w.move(w.impl, byImpl, "in-review", body{"fields": fields, "summary": body{"expected_version": 1, "status": "Ready for review."}})
				byLead := create("Gift card balance in the header", "lead", "pat")
				for _, to := range []string{"ready", "in-progress"} {
					w.move(w.lead, byLead, to, nil)
				}
				w.move(w.lead, byLead, "in-review", body{"fields": fields})

				rows := section(t, needs(t, w.impl, nil), api.SectionReview).Rows
				if kind == "session" && (len(rows) != 1 || rows[0].Ticket != byImpl) {
					t.Errorf("impl-1's Review under \"session\": %+v, want %s, which it wrote", rows, byImpl)
				}
				if kind == true && len(rows) != 0 {
					t.Errorf("impl-1's Review under true: %+v, want none", rows)
				}
				if rows := section(t, needs(t, w.lead, nil), api.SectionReview).Rows; len(rows) != 0 {
					t.Errorf("lead's Review: %+v, want none", rows)
				}
			})
		})
	}
}
