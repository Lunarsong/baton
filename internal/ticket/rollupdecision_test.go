package ticket_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestRollupBlockedByDecision (B2-G22): a blocked child that waits on a
// decision carries the decision's key in the arc's rollup, so the arc
// page can name it, and an empty owed_by: the row shows the open
// decision it waits on, even past an older wait on a person, and otherwise who
// owes its oldest open wait. Those that wait on a decision come before one
// that does not (BAT-259). A child waiting on an open decision waits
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
		want := []api.ArcBlockedChild{{Key: both, Decision: d1}, {Key: onDecision, Decision: d2}, {Key: onPerson, OwedBy: "dev-1"}}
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

// TestRollupMostUrgentDecision (R469, BAT-212; guard rollup_urgent_decision):
// of the open decisions a blocked child waits on, the arc's rollup names an
// overdue one first, then the most urgent, then the oldest, so the project
// page's call never names a normal one while a high one holds the same
// ticket. One answered gives way to the next, also where its pending
// ratification holds the ticket past its deadline: it is not overdue, and
// comes last.
func TestRollupMostUrgentDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("building", "Checkout redesign")
		kid := w.child(arc, "Gift card totals")
		to := "lead"
		raise := func(urgency string, deadline time.Duration) string {
			t.Helper()
			f := body{"blocks": []string{kid}, "urgency": urgency, "requires_ratification": to != "lead"}
			if deadline > 0 {
				f["default"] = body{"option": "A", "deadline": w.Clock.NowMs() + deadline.Milliseconds(), "on_deadline": "escalate"}
			}
			var dec api.DecisionRaiseOut
			w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "technical", "addressee": to,
				"question": "With a discount code and a gift card, which applies first?",
				"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
					body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
				"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
				"fields":         f}).WantStatus(t, http.StatusCreated).JSON(t, &dec)
			return dec.Decision.Key
		}
		named := func(when, want string) {
			t.Helper()
			got := w.rollup(arc).Blocked
			if len(got) != 1 || got[0] != (api.ArcBlockedChild{Key: kid, Decision: want}) {
				t.Errorf("%s: blocked %+v; want %s waiting on %s", when, got, kid, want)
			}
		}
		low := raise("low", 0)
		named("a low one alone", low)
		normal := raise("normal", 24*time.Hour)
		named("then a normal one", normal)
		high := raise("high", 0)
		named("then a high one", high)
		raise("high", 0)
		named("then a second high one", high)
		urgent := raise("urgent", 0)
		named("then an urgent one", urgent)
		w.Advance(24*time.Hour - time.Second)
		named("a second before the normal one's deadline", urgent)
		w.Advance(time.Second)
		named("at the normal one's deadline", normal)
		var got api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": normal}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if !got.Decision.Overdue {
			t.Errorf("%s reads overdue %v; want what the rollup's order counts overdue", normal, got.Decision.Overdue)
		}
		withdraw := func(key string) {
			t.Helper()
			w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			w.lead.Call("decision.withdraw", apitest.P{"key": key}, body{"expected_version": got.Decision.Version, "reason": "Settled in review."}).
				WantStatus(t, http.StatusOK)
		}
		withdraw(normal)
		named("once the overdue one is withdrawn", urgent)

		w.changeConfig(apitest.PA, func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if n := c.DecisionKinds[i].Name; n == "process" || n == "technical" {
					c.DecisionKinds[i].RatificationBlocks = true
				}
			}
		})
		rev := w.Agent("rev-1", "box-b", "reviewer", apitest.WithScopes("read", "write", "decide"))
		to = "role:reviewer"
		settled := raise("urgent", 4*time.Hour)
		rev.Call("decision.answer", apitest.P{"key": settled}, body{"expected_version": 1, "kind": "option", "option": "A", "idempotency_key": "answer-1"}).
			WantStatus(t, http.StatusCreated)
		w.Advance(4 * time.Hour)
		named("with one answered, its ratification pending, past its deadline", urgent)
		withdraw(urgent)
		named("with a high one open beside it", high)
	})
}
