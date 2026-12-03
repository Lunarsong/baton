package ticket_test

import (
	"fmt"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReviewByOtherAfterReadyToReview (BAT-D102): a ticket that went from
// ready straight to in-review held no claim, so review_by_other counts the
// move's own actor and session as the ticket's holders. Under true the
// mover's READY review, from either of its sessions, passes nothing and
// another actor's does; under "session" the moving session's passes
// nothing and the same agent's other session's does.
func TestReviewByOtherAfterReadyToReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, kind := range []any{true, "session"} {
			t.Run(fmt.Sprint(kind), func(t *testing.T) {
				w := newWorld(t, engine)
				w.ReviewByOtherAs(t, apitest.PA, kind)
				impl := w.Agent("impl-1", "box-a", "implementer")
				rev := w.Agent("rev-1", "box-b", "reviewer")
				toApproval := func(key string) *apitest.Response {
					return impl.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": w.version(key), "to": "awaiting-approval"})
				}
				review := func(c *apitest.Client, key string) {
					t.Helper()
					c.Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "body": "Checked the change."}).WantSuccess(t)
				}

				key := w.create(impl, apitest.PA, nil)
				w.move(impl, key, "ready", nil)
				w.move(impl, key, "in-review", enter("in-review"))
				if e := w.lastEvent(key); e.Payload["from"] != "ready" {
					t.Fatalf("the move into in-review came from %v, want ready", e.Payload["from"])
				}
				review(impl, key)
				toApproval(key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)

				second := impl.SecondSession(t, "implementer")
				review(second, key)
				if kind == true {
					toApproval(key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)
					review(rev, key)
				}
				toApproval(key).WantStatus(t, http.StatusOK)
			})
		}
	})
}
