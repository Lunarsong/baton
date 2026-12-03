package claim_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestBasicCountsClaims: the Basic workflow limits work in progress by
// claims, not by tickets in a column. Its limits.workspace lets the
// agents hold 6 claims at once and refuses a seventh, and in-progress has
// no column limit, so a seventh ticket moves in with no confirm_wip.
func TestBasicCountsClaims(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		keys := make([]string, 8)
		for i := range keys {
			keys[i] = newTicket(t, w, i)
			move(t, lead, keys[i], 1, "ready")
		}
		for _, key := range keys[:6] {
			take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		}
		p := take(a, keys[6], body{"move_to": "in-progress", "expected_version": 2}).
			WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if !strings.Contains(p.Detail, "the workspace's limit of 6") {
			t.Fatalf("a seventh claim: %s; want the workspace's limit of 6", p.Detail)
		}
		// A person's move is no claim, and no column counts the tickets:
		// the seventh and eighth tickets in in-progress need no confirm_wip.
		move(t, lead, keys[6], 2, "in-progress")
		move(t, lead, keys[7], 2, "in-progress")
	})
}
