package proposal_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCoordinatorDenyNeedsApprove (design section 5, proposal.deny): a
// coordinator denies only a proposal it could approve. Its edge names a
// role lead-coord holds none of, so with pass_roles off the deny is the
// floor's human_only and the proposal stays pending; on, it denies it.
func TestCoordinatorDenyNeedsApprove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		deny := func(key string) *apitest.Response {
			return w.lc.Call("proposal.deny", apitest.P{"key": key}, body{"idempotency_key": w.key("deny"), "reason": "Not this quarter."})
		}
		w.wontFixEdge(func(e, _ map[string]any) { e["allowed_roles"] = []any{"reviewer"} })
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.wontFixEdge(func(e, _ map[string]any) { delete(e, "allowed_roles") })
		w.name(nil)
		deny(key).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if s := w.state(key); s != "pending" {
			t.Fatalf("%s is %s after a refused deny, want pending", key, s)
		}
		w.name(body{"pass_roles": true})
		deny(key).WantStatus(t, http.StatusOK)
		if s := w.state(key); s != "denied" || !w.marked("proposal.denied") {
			t.Fatalf("%s is %s after the coordinator's deny, or the deny carries no mark", key, s)
		}
	})
}
