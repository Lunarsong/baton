package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRollupBlockedByDecision (B2-G22): a blocked child that waits on a
// decision carries the decision's key in the arc's rollup, so the arc
// page can name it, and an empty owed_by: the row shows its oldest open
// decision wait, even past an older wait on a person, and otherwise who
// owes its oldest open wait. A child waiting on an open decision waits
// on a person, the decision's addressee, so the arc is uphill.
func TestRollupBlockedByDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout redesign")
		onPerson, both, onDecision := w.child(arc, "Receipts"), w.child(arc, "Gift card totals"), w.child(arc, "Refunds")
		raise := func(key string) string {
			t.Helper()
			var dec api.DecisionRaiseOut
			w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "technical", "addressee": "lead",
				"question": "With a discount code and a gift card, which applies first?",
				"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
					body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
				"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
				"fields":         body{"blocks": []string{key}}}).WantStatus(t, http.StatusCreated).JSON(t, &dec)
			return dec.Decision.Key
		}
		// A child waiting on an open decision alone waits on a person, its
		// addressee, so the arc is uphill.
		d2 := raise(onDecision)
		if got := w.rollup(arc); len(got.Blocked) != 1 || got.Hill != "uphill" {
			t.Errorf("with %s waiting on %s alone: blocked %+v, hill %q; want it blocked, uphill", onDecision, d2, got.Blocked, got.Hill)
		}
		for _, key := range []string{onPerson, both} {
			w.lead.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": "rollup-" + key, "kind": "actor",
				"target": "dev-1"}).WantStatus(t, http.StatusCreated)
		}
		d1 := raise(both)
		want := []api.ArcBlockedChild{{Key: onPerson, OwedBy: "dev-1"}, {Key: both, Decision: d1}, {Key: onDecision, Decision: d2}}
		got := w.rollup(arc).Blocked
		if len(got) != len(want) {
			t.Fatalf("blocked %+v; want %+v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("blocked %+v; want %+v", got, want)
				break
			}
		}
	})
}
