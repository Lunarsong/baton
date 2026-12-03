package decision_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestLeanUnchanged (BAT-209): a decision.lean whose option, line and
// Other words equal the caller's current leaning writes nothing: no
// decision.leaned, no change to the leaning's row or the decision's
// version; it answers 200 with unchanged and event_seq 0. A leaning that
// differs in any of the three is recorded, replacing the one before.
// Guard decision_lean_unchanged.
func TestLeanUnchanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		key := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		w.share(w.lead, key, "weigh_in", false, "ines").WantStatus(t, http.StatusOK)

		lean := func(b body) api.DecisionLeanOut {
			t.Helper()
			b["idempotency_key"] = w.key("lean")
			var out api.DecisionLeanOut
			ines.Call("decision.lean", apitest.P{"key": key}, b).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		// state is what a lean may change: the decision.leaned events, the
		// leaning's version and sequence number, and the decision's version.
		type state struct{ events, version, seq, decision int }
		now := func() state {
			t.Helper()
			return state{w.count(`SELECT COUNT(*) FROM event WHERE type = 'decision.leaned'`),
				w.count(`SELECT version FROM leaning WHERE subject = 'decision'`),
				w.count(`SELECT seq FROM leaning WHERE subject = 'decision'`), int(w.get(w.lead, key).Version)}
		}
		same := func(what string, b body) {
			t.Helper()
			before := now()
			out := lean(b)
			if !out.Unchanged || out.EventSeq != 0 || out.Replaced != "" || out.ReplacedOther {
				t.Errorf("%s again: %+v; want unchanged, event_seq 0, nothing replaced", what, out)
			}
			if after := now(); after != before {
				t.Errorf("%s again: %+v, then %+v; want nothing written", what, before, after)
			}
		}
		changed := func(what string, b body) {
			t.Helper()
			before := now()
			if out := lean(b); out.Unchanged || out.EventSeq == 0 {
				t.Errorf("%s: %+v; want it recorded", what, out)
			}
			if after := now(); after.events != before.events+1 || after.version != before.version+1 {
				t.Errorf("%s: %+v, then %+v; want one decision.leaned and the leaning's next version", what, before, after)
			}
		}

		lean(body{"option": "B", "line": "A new shop sees what an order looks like."})
		same("B with the same line", body{"option": "B", "line": "A new shop sees what an order looks like."})
		changed("B with another line", body{"option": "B", "line": "Smaller change."})
		changed("A with that line", body{"option": "A", "line": "Smaller change."})
		changed("A with no line", body{"option": "A"})
		same("A with no line", body{"option": "A"})
		changed("Other's words", body{"other": "Neither: a link to the shop."})
		same("the same words", body{"other": "Neither: a link to the shop."})
		changed("other words", body{"other": "Neither: the shop's best seller."})
		if l := w.get(w.lead, key).Leanings; len(l) != 1 || l[0].Other != "Neither: the shop's best seller." {
			t.Errorf("the leanings %+v; want ines's last words", l)
		}
		w.Check(t)
	})
}
