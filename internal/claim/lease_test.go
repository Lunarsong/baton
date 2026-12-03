package claim_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// ticketVersion and summaryVersion read a ticket's and its summary's
// versions as c.
func ticketVersion(t *testing.T, c *apitest.Client, key string) int64 {
	t.Helper()
	var out api.TicketGetOut
	c.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &out)
	return out.Ticket.Version
}

func summaryVersion(t *testing.T, c *apitest.Client, key string) int64 {
	t.Helper()
	var out api.SummaryGetOut
	c.Call("summary.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &out)
	return out.Summary.Version
}

// wantClaimFix asserts that p sends its caller to claim.take on key.
func wantClaimFix(t *testing.T, p *problem.Problem, key string) {
	t.Helper()
	if p.FixCall == nil || p.FixCall.Method != http.MethodPost || p.FixCall.Path != "/v1/tickets/"+key+"/claim" {
		t.Fatalf("%s's fix_call %+v, want claim.take on %s", p.Code, p.FixCall, key)
	}
}

// TestLeaseGuardsWrites (design 4.1, I15): on a claimed or active ticket
// an agent's summary, field and hand-off writes need its session's live
// claim. Without one each is refused claim_required, with claim.take as
// its fix_call; another session's claim answers not_holder, naming the
// holder; the caller's own claim broken answers claim_lost, and run out
// claim_expired. Notes, evidence, questions and waits need no claim, an
// unclaimed ticket outside the active states needs none, and a person is
// never refused. A guard case turns the lease off.
func TestLeaseGuardsWrites(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		lead := w.Lead()
		key := newTicket(t, w, 1)
		move(t, lead, key, 1, "ready")
		move(t, lead, key, 2, "in-progress")
		n := 0
		writes := func(c *apitest.Client) map[string]*apitest.Response {
			n++
			return map[string]*apitest.Response{
				"summary": c.Call("summary.update", apitest.P{"key": key},
					body{"expected_version": summaryVersion(t, c, key), "status": fmt.Sprintf("Status %d.", n)}),
				"fields": c.Call("ticket.update", apitest.P{"key": key},
					body{"expected_version": ticketVersion(t, c, key), "fields": body{"head_revision": fmt.Sprintf("abc%04d", n)}}),
				"hand-off": c.Call("handoff.write", apitest.P{"key": key},
					body{"idempotency_key": fmt.Sprintf("lease-ho-%d", n), "stopped_at": "Halfway through the fix."}),
				// A hand-off written through entry.append needs the claim as
				// handoff.write's does (R211, B1-G42).
				"appended hand-off": c.Call("entry.append", apitest.P{"key": key},
					body{"idempotency_key": fmt.Sprintf("lease-ah-%d", n), "type": "handoff", "body": "Where the fix stands.",
						"fields": body{"stopped_at": "Halfway through the fix."}}),
			}
		}
		refused := func(c *apitest.Client, code string) map[string]*problem.Problem {
			t.Helper()
			out := map[string]*problem.Problem{}
			for write, r := range writes(c) {
				if r.Status != http.StatusConflict {
					t.Fatalf("%s's %s write without its claim: %d %s, want 409 %s", c.Handle, write, r.Status, r.Body, code)
				}
				out[write] = r.WantProblem(t, http.StatusConflict, code)
			}
			return out
		}
		passed := func(c *apitest.Client) {
			t.Helper()
			for write, r := range writes(c) {
				if r.Status/100 != 2 {
					t.Fatalf("%s's %s write: %d %s, want it to pass", c.Handle, write, r.Status, r.Body)
				}
			}
		}

		for _, p := range refused(a, problem.CodeClaimRequired) {
			wantClaimFix(t, p, key)
		}
		other := newTicket(t, w, 2)
		a.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "lease-note", "type": "note", "body": "A note."}).
			WantStatus(t, http.StatusCreated)
		a.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "lease-evidence", "type": "evidence", "body": "CI run 12 passed.",
			"fields": body{"evidence_key": "ci-12"}}).
			WantStatus(t, http.StatusCreated)
		a.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "lease-question", "type": "question", "body": "Which total is right?"}).
			WantStatus(t, http.StatusCreated)
		a.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": "lease-wait", "kind": "ticket", "target": other}).WantSuccess(t)
		passed(lead)

		var held api.ClaimOut
		take(b, key, nil).WantSuccess(t).JSON(t, &held)
		for write, p := range refused(a, problem.CodeNotHolder) {
			if h, _ := p.Extra["holder"].(map[string]any); h == nil || h["handle"] != "impl-2" {
				t.Fatalf("%s's not_holder names %+v, want impl-2", write, p.Extra["holder"])
			}
		}
		passed(b)
		passed(lead)

		version := claimCol[int64](t, w, held.Claim, "version")
		lead.Call("claim.break", apitest.P{"key": key}, body{"expected_claim_id": held.Claim, "expected_claim_version": version,
			"reason": "Needed elsewhere."}).WantSuccess(t)
		refused(b, problem.CodeClaimLost)

		take(a, key, body{"ttl_s": 600}).WantSuccess(t)
		passed(a)
		// The claim is the session's, not the agent's (I6): impl-1 on a
		// second connection is not its holder.
		refused(w.Agent("impl-1", "host-2", "implementer"), problem.CodeNotHolder)
		w.Clock.Advance(601 * time.Second)
		refused(a, problem.CodeClaimExpired)

		// Outside the active states, a ticket another session holds is
		// guarded, and an unclaimed one is not.
		key3 := newTicket(t, w, 3)
		take(b, key3, nil).WantSuccess(t)
		a.Call("summary.update", apitest.P{"key": key3}, body{"expected_version": summaryVersion(t, a, key3), "status": "Looked."}).
			WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		a.Call("summary.update", apitest.P{"key": other}, body{"expected_version": summaryVersion(t, a, other), "status": "Looked."}).
			WantSuccess(t)
		w.Check(t)
	})
}

// TestLeaseGuardsWorkNotNameOrPeople (design 4.1, R292): the lease guards
// a ticket's work, not its title or its assignees. On an active ticket
// another session holds, an agent's template-field update, summary edit,
// move and hand-off are refused not_holder, and a title written beside a
// template field is refused with it; its title and assignees writes land,
// since reassigning is how coordination moves work and a coordinator never
// holds every claim. The holder's claim is untouched by either.
func TestLeaseGuardsWorkNotNameOrPeople(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		lead := w.Lead()
		key := newTicket(t, w, 1)
		move(t, lead, key, 1, "ready")
		move(t, lead, key, 2, "in-progress")
		var held api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &held)
		claimVersion := claimCol[int64](t, w, held.Claim, "version")

		v := ticketVersion(t, b, key)
		for _, tc := range []struct {
			write string
			r     *apitest.Response
		}{
			{"template-field", b.Call("ticket.update", apitest.P{"key": key},
				body{"expected_version": v, "fields": body{"head_revision": "abc1234"}})},
			{"title beside a template field", b.Call("ticket.update", apitest.P{"key": key},
				body{"expected_version": v, "title": "Written with a field", "fields": body{"head_revision": "abc1234"}})},
			{"summary", b.Call("summary.update", apitest.P{"key": key},
				body{"expected_version": summaryVersion(t, b, key), "status": "Another session's status."})},
			{"move", b.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": v, "to": "ready"})},
			{"hand-off", b.Call("handoff.write", apitest.P{"key": key},
				body{"idempotency_key": "scope-ho", "stopped_at": "Halfway through the fix."})},
		} {
			if tc.r.Status != http.StatusConflict {
				t.Fatalf("a non-holder's %s write: %d %s, want 409 not_holder", tc.write, tc.r.Status, tc.r.Body)
			}
			tc.r.WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		}
		if got := ticketVersion(t, b, key); got != v {
			t.Fatalf("the ticket moved from version %d to %d under refused writes", v, got)
		}

		for i, set := range []body{{"title": "Another session's title"}, {"assignees": []string{"impl-2"}}} {
			set["expected_version"] = v + int64(i)
			if r := b.Call("ticket.update", apitest.P{"key": key}, set); r.Status/100 != 2 {
				t.Fatalf("a non-holder's write %v on a held ticket: %d %s, want it to land", set, r.Status, r.Body)
			}
		}
		var out api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &out)
		if out.Ticket.Version != v+2 || out.Ticket.Title != "Another session's title" || !slices.Equal(out.Ticket.Assignees, []string{"impl-2"}) {
			t.Fatalf("after the title and assignees writes: version %d, title %q, assignees %v; want %d, the new title, [impl-2]",
				out.Ticket.Version, out.Ticket.Title, out.Ticket.Assignees, v+2)
		}
		if got := claimCol[string](t, w, held.Claim, "state"); got != "active" {
			t.Fatalf("the holder's claim is %s, want active", got)
		}
		if got := claimCol[int64](t, w, held.Claim, "version"); got != claimVersion {
			t.Fatalf("the holder's claim moved from version %d to %d", claimVersion, got)
		}
		w.Check(t)
	})
}

// TestRequiresClaim (I15, stage 10): an agent moving along an edge that
// requires the claim, or into or out of an active state, holds its
// session's live claim, or the move is refused claim_required with
// claim.take as its fix_call, listed with the move's other refusals. A
// move between states that are not active, on an edge that does not
// require it, needs no claim, and a person needs none. A guard case
// turns it off.
func TestRequiresClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		key := newTicket(t, w, 1)
		move(t, a, key, 1, "ready")
		p := a.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 2, "to": "in-progress"}).
			WantProblem(t, http.StatusConflict, problem.CodeClaimRequired)
		wantClaimFix(t, p, key)
		take(a, key, nil).WantSuccess(t) // assigns impl-1, raising the version (R367)
		move(t, a, key, 3, "in-progress")

		a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "rc-ho", "stopped_at": "Halfway.", "release": true}).
			WantSuccess(t)
		p = a.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": ticketVersion(t, a, key), "to": "in-review"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if !slices.ContainsFunc(p.Violations, func(v problem.Violation) bool { return v.Code == problem.CodeClaimRequired }) {
			t.Fatalf("leaving in-progress without the claim: violations %+v, want claim_required among them", p.Violations)
		}

		key2 := newTicket(t, w, 2)
		move(t, w.Lead(), key2, 1, "ready")
		move(t, w.Lead(), key2, 2, "in-progress")
		w.Check(t)
	})
}
