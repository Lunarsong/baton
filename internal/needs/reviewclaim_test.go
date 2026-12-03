package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNeedsReviewClaimAssigned (R367, R368): a claim that makes its
// author the ticket's assignee leaves review routing as the review rule
// has it. Under review by another actor impl-1, its ticket's assignee by
// its claim, is offered no review of its own work and coord-1 is; under
// review by another session impl-1 reviews it through a second session.
// An agent assignee that can't submit a review (no write) is not offered
// it, and its row goes where it would go without that assignee (BAT-151,
// R358): impl-1's to coord-1, and coord-1's own assignment under true to
// impl-1, the reviewer left, under "session" to no one, since a person
// wrote it. needs.get and ready_for=me agree. Guard review_assignee_able.
func TestNeedsReviewClaimAssigned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, kind := range []any{true, "session"} {
			t.Run(fmt.Sprint(kind), func(t *testing.T) {
				w := newWorld(t, engine)
				w.ReviewByOtherAs(t, apitest.PA, kind)
				var made api.TicketCreateOut
				w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"),
					"title": "Coupon codes in the receipt", "summary": body{"goal": "The total is right."}}).
					WantStatus(t, http.StatusCreated).JSON(t, &made)
				solo := made.Ticket.Key
				w.move(w.lead, solo, "ready", nil)
				w.impl.Call("claim.take", apitest.P{"key": solo}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
				w.move(w.impl, solo, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
					"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}},
					"summary": body{"expected_version": 1, "status": "Ready for review."}})
				var got api.TicketGetOut
				w.lead.Call("ticket.get", apitest.P{"key": solo}, nil).WantSuccess(t).JSON(t, &got)
				if !slices.Equal(got.Ticket.Assignees, []string{"impl-1"}) {
					t.Fatalf("%s's assignees: %v, want impl-1 by its claim", solo, got.Ticket.Assignees)
				}
				check := func(when string, want map[string][]string) {
					t.Helper()
					for name, c := range map[string]*apitest.Client{"impl-1": w.impl, "coord-1": w.coord} {
						keys := []string{}
						for _, r := range section(t, needs(t, c, nil), api.SectionReview).Rows {
							keys = append(keys, r.Ticket)
						}
						if !slices.Equal(keys, want[name]) {
							t.Errorf("%s's Review %s: %v, want %v", name, when, keys, want[name])
						}
						var rl api.TicketListOut
						c.Call("ticket.list", apitest.P{"ws": apitest.PA, "ready_for": "me"}, nil).WantStatus(t, http.StatusOK).JSON(t, &rl)
						// A ticket the agent's session still holds is listed as
						// held, ahead of its review.
						ready, all, held := []string{}, []string{}, map[string]bool{}
						for _, r := range rl.Tickets {
							if r.Why == "review it with review.submit" || r.Why == "review it through a second session" {
								ready = append(ready, r.Key)
							}
							held[r.Key] = r.Why == "held by this session; resume it first"
							all = append(all, r.Key+": "+r.Why)
						}
						exp := slices.DeleteFunc(slices.Clone(want[name]), func(k string) bool { return held[k] })
						if !slices.Equal(ready, exp) {
							t.Errorf("%s's ready_for=me reviews %s: %v, want %v; it lists %q", name, when, ready, exp, all)
						}
					}
				}
				scopes := func(handle, scopes string) {
					t.Helper()
					if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE connection SET scopes = ? WHERE agent_id = ?`, scopes, w.ActorID(handle)); err != nil {
						t.Fatal(err)
					}
				}
				if kind == true {
					check("by its claim", map[string][]string{"impl-1": {}, "coord-1": {solo}})
				} else {
					check("by its claim", map[string][]string{"impl-1": {solo}, "coord-1": {}})
				}
				scopes("impl-1", `["read"]`)
				check("once impl-1 lacks write", map[string][]string{"impl-1": {}, "coord-1": {solo}})
				scopes("impl-1", `["read","write","decide"]`)

				// coord-1, assigned by lead, who did the work, can't review it.
				w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"),
					"title": "Tax per line", "summary": body{"goal": "The tax is right."}, "assignees": []string{"coord-1"}}).
					WantStatus(t, http.StatusCreated).JSON(t, &made)
				theirs := made.Ticket.Key
				for _, to := range []string{"ready", "in-progress"} {
					w.move(w.lead, theirs, to, nil)
				}
				w.move(w.lead, theirs, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
					"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
				scopes("coord-1", `["read"]`)
				if kind == true {
					check("once coord-1 lacks write", map[string][]string{"impl-1": {theirs}, "coord-1": {}})
				} else {
					check("once coord-1 lacks write", map[string][]string{"impl-1": {solo}, "coord-1": {}})
				}
			})
		}
	})
}
