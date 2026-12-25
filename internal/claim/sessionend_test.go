package claim_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSessionEndHandoff (appendix A2 and A4; plan section 2): a session that
// holds a claim on an active ticket with no hand-off under it cannot end.
// session.end answers 422 handoff_required, one violation per such ticket,
// with the first's hand-off as its fix_call (handoff.write with release); a
// claim outside the active states, or with a hand-off under it, does not
// count. abandon ends the session "ended" and revokes its claims
// "abandoned", so the unhanded ticket is stranded. A guard case turns the
// refusal off.
func TestSessionEndHandoff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		inProgress := func(n int, c *apitest.Client) (string, api.ClaimOut) {
			t.Helper()
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			var out api.ClaimOut
			take(c, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t).JSON(t, &out)
			return key, out
		}
		end := func(c *apitest.Client, b body) *apitest.Response {
			return c.Call("session.end", apitest.P{"id": c.SessionID}, b)
		}
		stranded := func() []string {
			t.Helper()
			var out api.TicketListOut
			lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"flag": {"stranded"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, r := range out.Tickets {
				keys = append(keys, r.Key)
			}
			return keys
		}
		wantFix := func(p *problem.Problem, key string) {
			t.Helper()
			var body map[string]any
			if p.FixCall != nil {
				body, _ = p.FixCall.Body.(map[string]any)
			}
			idem, _ := body["idempotency_key"].(string)
			if p.FixCall == nil || p.FixCall.Method != http.MethodPost || p.FixCall.Path != "/v1/tickets/"+key+"/handoff" ||
				body["release"] != true || !strings.HasPrefix(idem, key+":handoff:") {
				t.Fatalf("handoff_required's fix_call %+v, want handoff.write with release on %s", p.FixCall, key)
			}
		}

		key1, _ := inProgress(1, a)
		key2, c2 := inProgress(2, a)
		key3 := newTicket(t, w, 3)
		take(a, key3, nil).WantSuccess(t)
		p := end(a, body{}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		wantFix(p, key1)
		if len(p.Violations) != 2 || !strings.Contains(p.Violations[0].Detail, key1+" in In progress, an active state") || !strings.Contains(p.Violations[1].Detail, key2) {
			t.Fatalf("two unhanded claims and one on the backlog: violations %+v, want %s's and %s's", p.Violations, key1, key2)
		}
		if claims(t, w, key1, "active") != 1 || claims(t, w, key3, "active") != 1 {
			t.Fatal("a refused end ended a claim")
		}

		// The fix it names releases key1's claim; the end then names key2.
		a.Call("handoff.write", apitest.P{"key": key1}, body{"idempotency_key": "end-1", "stopped_at": "Tests written.", "release": true}).WantSuccess(t)
		p = end(a, body{}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		wantFix(p, key2)

		var out api.SessionEndOut
		end(a, body{"abandon": true}).WantSuccess(t).JSON(t, &out)
		if out.Session.EndReason != "ended" {
			t.Errorf("an abandoned session's end_reason %q, want ended", out.Session.EndReason)
		}
		if got := claimCol[string](t, w, c2.Claim, "end_reason"); got != "abandoned" || claims(t, w, key2, "revoked") != 1 {
			t.Errorf("the abandoned claim: end_reason %q, %d revoked", got, claims(t, w, key2, "revoked"))
		}
		if n, _ := events(t, w, c2.Claim, "claim.revoked"); n != 1 {
			t.Errorf("the abandoned claim: %d claim.revoked", n)
		}
		if got := stranded(); !slices.Equal(got, []string{key2}) {
			t.Errorf("flag=stranded lists %v, want %s", got, key2)
		}

		// A hand-off under the claim, without release: the session ends.
		key4, c4 := inProgress(4, b)
		b.Call("handoff.write", apitest.P{"key": key4}, body{"idempotency_key": "end-4", "stopped_at": "Halfway."}).WantSuccess(t)
		end(b, body{}).WantSuccess(t)
		if got := claimCol[string](t, w, c4.Claim, "end_reason"); got != "ended" {
			t.Errorf("a handed-off claim's end_reason %q, want ended", got)
		}
		if got := stranded(); !slices.Equal(got, []string{key2}) {
			t.Errorf("after a handed-off end, flag=stranded lists %v, want %s alone", got, key2)
		}
	})
}
