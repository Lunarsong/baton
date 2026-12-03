package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
)

// TestTransitionPlaceRank (R218, arcs B1-G1): place's pattern admits
// now:<one or two digits>, and the rank's range, 1 to 20 without a
// leading zero, is checked in code with the schema's refusal, 400
// validation_failed on place, before anything else is read. A plan's
// approval at a stale version takes each rank in range, refused only for
// its version.
func TestTransitionPlaceRank(t *testing.T) {
	w := newWorld(t, store.SQLite)
	key := w.arcIn("plan-review", "Checkout redesign")
	for _, place := range []string{"now:0", "now:00", "now:05", "now:21", "now:99"} {
		p := w.lead.Call("ticket.transition", apitest.P{"key": key},
			body{"to": "building", "expected_version": 1, "place": place}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "place" {
			t.Errorf("%s: refused on %q, want place", place, p.Field)
		}
	}
	for _, place := range []string{"now:1", "now:20", "next", "later"} {
		r := w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"to": "building", "expected_version": 9, "place": place})
		if r.Status != http.StatusConflict {
			t.Errorf("%s: %d %s, want the rank accepted and the version refused", place, r.Status, r.Body)
		}
	}
}
