package wait_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestApprovalLeanUnchanged (BAT-209): an approval.lean whose lean and
// line equal the caller's current leaning writes nothing: no
// approval.leaned, no change to the leaning's row, the ticket untouched;
// it answers 200 with unchanged and event_seq 0. Another line, or the
// other lean, is recorded. Guard approval_lean_unchanged.
func TestApprovalLeanUnchanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "awaiting-approval")
		w.lead.Call("approval.share", apitest.P{"key": tk}, body{"idempotency_key": w.key("share"), "to": []string{"dee"}, "level": "weigh_in"}).
			WantStatus(t, http.StatusOK)
		lean := func(how, line string) api.ApprovalLeanOut {
			t.Helper()
			var out api.ApprovalLeanOut
			dee.Call("approval.lean", apitest.P{"key": tk}, body{"idempotency_key": w.key("lean"), "lean": how, "line": line}).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		// state is what a lean may change: the approval.leaned events, the
		// leaning's version and sequence number, and the workspace's head.
		type state struct{ events, version, seq, head int64 }
		now := func() state {
			t.Helper()
			return state{w.count(`SELECT COUNT(*) FROM event WHERE type = 'approval.leaned'`),
				w.count(`SELECT version FROM leaning WHERE subject = 'approval'`),
				w.count(`SELECT seq FROM leaning WHERE subject = 'approval'`), w.head(apitest.PA)}
		}
		same := func(how, line string) {
			t.Helper()
			before := now()
			if out := lean(how, line); !out.Unchanged || out.EventSeq != 0 || out.Replaced != "" {
				t.Errorf("%s %q again: %+v; want unchanged, event_seq 0, nothing replaced", how, line, out)
			}
			if after := now(); after != before {
				t.Errorf("%s %q again: %+v, then %+v; want nothing written", how, line, before, after)
			}
		}
		changed := func(how, line string) {
			t.Helper()
			before := now()
			if out := lean(how, line); out.Unchanged || out.EventSeq == 0 {
				t.Errorf("%s %q: %+v; want it recorded", how, line, out)
			}
			if after := now(); after.events != before.events+1 || after.version != before.version+1 {
				t.Errorf("%s %q: %+v, then %+v; want one approval.leaned and the leaning's next version", how, line, before, after)
			}
		}

		lean("approve", "The totals match.")
		same("approve", "The totals match.")
		changed("approve", "The totals and the rounding match.")
		changed("send_back", "The totals and the rounding match.")
		changed("send_back", "")
		same("send_back", "")
		w.Check(t)
	})
}
