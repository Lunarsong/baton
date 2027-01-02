package proposal_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRedactedRequestSaysSo (BAT-329): a pending proposal whose body was
// redacted says so in proposal.list and proposal.get, to its approver and to
// its proposer, by the rule that refuses its approval; may_approve stays true,
// so it goes on waiting on those who deny it. One that held a marker's words
// when it was made, one redacted in its reason alone and a decided one don't.
// Guards proposal_redacted_said, proposal_redacted_hash.
func TestRedactedRequestSaysSo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ask := func(pattern string) string {
			return w.proposed(w.coord, apitest.PA, "lint_allow.add", map[string]string{"ws": apitest.PA},
				body{"rule": "email", "kind": "literal", "pattern": pattern, "reason": "The receipts name it"})
		}
		open, like, reason, denied := ask("rosa.quill@customer.example"), ask("redacted by hand"), ask("help@shop.example"), ask("rosa@customer.example")
		w.lead.Call("proposal.deny", apitest.P{"key": denied}, body{"reason": "Not this one"}).WantStatus(t, http.StatusOK)
		says := func(when string, want ...string) {
			t.Helper()
			listed := map[string]api.ProposalRow{}
			for _, state := range []string{"pending", "denied"} {
				var list api.ProposalListOut
				w.lead.Call("proposal.list", apitest.P{"workspace": apitest.PA, "state": state}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
				for _, r := range list.Proposals {
					listed[r.Key] = r
				}
			}
			for _, key := range []string{open, like, reason, denied} {
				redacted := strings.Contains(" "+strings.Join(want, " ")+" ", " "+key+" ")
				r, ok := listed[key]
				v, mine := w.get(w.lead, key), w.get(w.coord, key)
				if !ok || r.Redacted != redacted || v.Redacted != redacted || mine.Redacted != redacted {
					t.Errorf("%s, %s (listed %v) says redacted %v in the list, %v to its approver, %v to its proposer; want %v", when, key, ok, r.Redacted, v.Redacted, mine.Redacted, redacted)
				}
				if may := key != denied; r.MayApprove != may || v.MayApprove != may {
					t.Errorf("%s, %s says may_approve %v in the list and %v alone; want %v", when, key, r.MayApprove, v.MayApprove, may)
				}
			}
		}
		says("before the redaction")

		targets := []body{{"object": "proposal", "id": open, "field": "body.pattern"}, {"object": "proposal", "id": denied, "field": "body.pattern"}, {"object": "proposal", "id": reason, "field": "reason"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "an address", "idempotency_key": "r", "as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)
		says("after it", open)

		// What they say is what an approval meets.
		w.lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, w.approval(open)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		for _, key := range []string{like, reason} {
			w.lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusCreated)
		}
		w.lead.Call("proposal.deny", apitest.P{"key": open}, body{"reason": "Ask again without the address"}).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, open); v.Redacted || v.State != "denied" {
			t.Errorf("once denied, %s says redacted %v, state %s", open, v.Redacted, v.State)
		}
		w.Check(t)
	})
}
