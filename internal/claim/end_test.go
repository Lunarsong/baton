package claim_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// sibling starts another session on a's connection, acting as an
// implementer in PA.
func sibling(t *testing.T, a *apitest.Client) *apitest.Client {
	t.Helper()
	var out api.SessionStartOut
	a.Connection().Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
		"install_id": a.InstallID, "host_label": a.HostLabel, "client_version": "1.0.0"}).WantSuccess(t).JSON(t, &out)
	return a.WithToken(out.SessionToken)
}

// claimCol reads one column of a claim's row.
func claimCol[T any](t *testing.T, w *apitest.World, id, col string) T {
	t.Helper()
	var v T
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT `+col+` FROM claim WHERE id = ?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func move(t *testing.T, c *apitest.Client, key string, version int64, to string) {
	t.Helper()
	c.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": version, "to": to}).WantSuccess(t)
}

func takeover(c *apitest.Client, key string, b body) *apitest.Response {
	if _, ok := b["reason"]; !ok {
		b["reason"] = "Its holder stopped."
	}
	return c.Call("claim.takeover", apitest.P{"key": key}, b)
}

// TestReleaseAndPark (A4): only the holder releases; from an active state
// a hand-off under the claim comes first; parking needs an open wait.
func TestReleaseAndPark(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		release := func(c *apitest.Client, key string, b body) *apitest.Response {
			if b == nil {
				b = body{}
			}
			return c.Call("claim.release", apitest.P{"key": key}, b)
		}

		key := newTicket(t, w, 1)
		var got api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &got)
		release(b, key, nil).WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		var out api.ClaimOut
		release(a, key, nil).WantSuccess(t).JSON(t, &out)
		if out.Claim != got.Claim || out.Version != 2 || out.EventSeq == 0 || claims(t, w, key, "released") != 1 {
			t.Fatalf("a release: %+v, released %d", out, claims(t, w, key, "released"))
		}
		release(a, key, nil).WantProblem(t, http.StatusConflict, problem.CodeNotHolder)

		key2 := newTicket(t, w, 2)
		move(t, w.Lead(), key2, 1, "ready")
		move(t, w.Lead(), key2, 2, "in-progress")
		take(a, key2, nil).WantSuccess(t)
		p := release(a, key2, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		if fc := p.FixCall; fc == nil || fc.Path != "/v1/tickets/"+key2+"/handoff" || fc.Body.(map[string]any)["release"] != true {
			t.Fatalf("handoff_required's fix_call %+v, want handoff.write with release on %s", fc, key2)
		}
		if want := key2 + " is in In progress, an active state"; !strings.HasPrefix(p.Detail, want) {
			t.Errorf("handoff_required's detail %q, want it to say %q", p.Detail, want)
		}
		b.Call("handoff.write", apitest.P{"key": key2}, body{"idempotency_key": "ho-b", "stopped_at": "Notes from another session."}).
			WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		w.Lead().Call("handoff.write", apitest.P{"key": key2}, body{"idempotency_key": "ho-lead", "stopped_at": "Notes from a person."}).WantSuccess(t)
		release(a, key2, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		a.Call("handoff.write", apitest.P{"key": key2}, body{"idempotency_key": "ho-a", "stopped_at": "Tests written; the fix is next."}).WantSuccess(t)
		release(a, key2, nil).WantSuccess(t)

		key3 := newTicket(t, w, 3)
		take(a, key3, nil).WantSuccess(t).JSON(t, &got)
		release(a, key3, body{"park": true}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeParkNeedsWait)
		a.Call("wait.add", apitest.P{"key": key3}, body{"idempotency_key": "wait-a", "kind": "ticket", "target": key2}).WantSuccess(t)
		release(a, key3, body{"park": true}).WantSuccess(t)
		if r := claimCol[string](t, w, got.Claim, "end_reason"); r != "parked" {
			t.Fatalf("a parked release's end_reason %q", r)
		}
	})
}

// TestPersonTakeoverForced (R226, B2-G5): a person's takeover of a holder
// that still renews is recorded as forced, on the claim and in
// claim.taken_over, as an agent's is; from a holder that missed two
// renewals it is not.
func TestPersonTakeoverForced(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()
		var held, out api.ClaimOut
		key := newTicket(t, w, 1)
		take(a, key, nil).WantSuccess(t).JSON(t, &held)
		takeover(lead, key, body{"expected_claim_id": held.Claim, "expected_claim_version": 1}).WantSuccess(t).JSON(t, &out)
		if !claimCol[bool](t, w, out.Claim, "forced") {
			t.Fatal("a person's takeover of a holder that still renews is not recorded as forced")
		}
		var payload string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT payload FROM event WHERE type = 'claim.taken_over'
			AND object_id = ?`, out.Claim).Scan(&payload); err != nil || !strings.Contains(payload, `"forced":true`) {
			t.Fatalf("claim.taken_over's payload %s (%v), want forced", payload, err)
		}
		key2 := newTicket(t, w, 2)
		take(a, key2, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &held)
		w.Clock.Advance(201 * time.Second)
		takeover(lead, key2, body{"expected_claim_id": held.Claim, "expected_claim_version": 1}).WantSuccess(t).JSON(t, &out)
		if claimCol[bool](t, w, out.Claim, "forced") {
			t.Fatal("a person's takeover from a holder that missed two renewals is flagged forced")
		}
	})
}

// TestTakeoverOrder (A4): authority first, so a refusal reveals nothing
// of the claim; then the claim read; then the holder's health, which binds
// agents but not people or a resume on the holder's connection, unless
// forced. A takeover that finds no live claim is a plain claim.
func TestTakeoverOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		coord := w.Agent("coord-1", "host-3", "coordinator")
		const stale = "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"

		key := newTicket(t, w, 1)
		var held api.ClaimOut
		take(a, key, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &held)
		p := takeover(b, key, body{"expected_claim_id": stale, "expected_claim_version": 9}).
			WantProblem(t, http.StatusForbidden, problem.CodeRoleNotHeld)
		if p.Extra["claim"] != nil {
			t.Fatalf("role_not_held reveals the claim: %+v", p.Extra)
		}
		p = takeover(coord, key, body{"expected_claim_id": held.Claim, "expected_claim_version": 2}).
			WantProblem(t, http.StatusConflict, problem.CodeClaimChanged)
		if p.Extra["claim"] == nil {
			t.Fatal("claim_changed names no current claim")
		}
		p = takeover(coord, key, body{"expected_claim_id": held.Claim, "expected_claim_version": 1}).
			WantProblem(t, http.StatusConflict, problem.CodeClaimHeld)
		if p.Extra["holder_health"] == nil {
			t.Fatal("claim_held carries no holder_health")
		}
		var out api.ClaimOut
		takeover(coord, key, body{"expected_claim_id": held.Claim, "expected_claim_version": 1, "force": true}).
			WantSuccess(t).JSON(t, &out)
		if out.Previous != held.Claim || !claimCol[bool](t, w, out.Claim, "forced") || claims(t, w, key, "taken_over") != 1 {
			t.Fatalf("a forced takeover: %+v", out)
		}
		if got := renew(t, a, body{"tickets": []string{key}}); len(got.Failed) != 1 {
			t.Fatalf("the old holder's renewal: %+v", got)
		}
		takeover(lead, key, body{"expected_claim_id": out.Claim, "expected_claim_version": 1}).WantSuccess(t)

		key2 := newTicket(t, w, 2)
		take(lead, key2, nil).WantSuccess(t).JSON(t, &held)
		takeover(coord, key2, body{"expected_claim_id": held.Claim, "expected_claim_version": 1, "force": true}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		key3 := newTicket(t, w, 3)
		take(a, key3, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &held)
		w.Clock.Advance(201 * time.Second)
		takeover(coord, key3, body{"expected_claim_id": held.Claim, "expected_claim_version": 1}).WantSuccess(t).JSON(t, &out)
		if claimCol[bool](t, w, out.Claim, "forced") {
			t.Fatal("a takeover from a holder that missed two renewals is flagged forced")
		}

		key4 := newTicket(t, w, 4)
		take(a, key4, nil).WantSuccess(t).JSON(t, &held)
		a2 := sibling(t, a)
		takeover(a2, key4, body{"expected_claim_id": held.Claim, "expected_claim_version": 1}).
			WantProblem(t, http.StatusConflict, problem.CodeClaimHeld)
		takeover(a2, key4, body{"expected_claim_id": held.Claim, "expected_claim_version": 1, "resume": true}).WantSuccess(t).JSON(t, &out)
		if !claimCol[bool](t, w, out.Claim, "resumed") || claimCol[bool](t, w, out.Claim, "forced") {
			t.Fatal("a resume on the holder's connection is not marked resumed, or is marked forced")
		}
		// The replaced session seen again: its renewal is refused claim_lost
		// and flags the resume forced (guard takeover_resume_seen).
		if r := renew(t, a, body{"tickets": []string{key4}}); len(r.Failed) != 1 || r.Failed[0].Code != problem.CodeClaimLost {
			t.Fatalf("the replaced session's renewal: %+v", r)
		}
		if !claimCol[bool](t, w, out.Claim, "forced") || !claimCol[bool](t, w, out.Claim, "resumed") {
			t.Fatal("a resume whose replaced session renews again is not flagged forced")
		}

		key5 := newTicket(t, w, 5)
		take(a, key5, body{"ttl_s": 60}).WantSuccess(t).JSON(t, &held)
		w.Clock.Advance(61 * time.Second)
		takeover(b, key5, body{"expected_claim_id": stale, "expected_claim_version": 1}).WantSuccess(t).JSON(t, &out)
		if out.Previous != held.Claim || claims(t, w, key5, "expired") != 1 || claims(t, w, key5, "active") != 1 {
			t.Fatalf("a takeover of a dead claim: %+v", out)
		}
	})
}

// TestBreak: a person ends another session's claim with a reason, against
// the claim read, and may add a wait in the same command.
func TestBreak(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		key, other := newTicket(t, w, 1), newTicket(t, w, 2)
		var held api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &held)
		brk := func(version int64, wait body) *apitest.Response {
			b := body{"expected_claim_id": held.Claim, "expected_claim_version": version, "reason": "Needed elsewhere."}
			if wait != nil {
				b["wait"] = wait
			}
			return lead.Call("claim.break", apitest.P{"key": key}, b)
		}
		brk(2, nil).WantProblem(t, http.StatusConflict, problem.CodeClaimChanged)
		// The floor: only a person on the web breaks a claim; the claim
		// stays at version 1 for the break below.
		a.Call("claim.break", apitest.P{"key": key}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"reason": "Done here."}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		// Its wait is refused as wait.add's is, with a code the operation
		// declares, and the claim stays.
		for code, wait := range map[string]body{
			problem.CodeReservedWaitKind:   {"kind": "approval", "target": "lead"},
			problem.CodeInvalidReference:   {"kind": "ticket", "target": "PA-999"},
			problem.CodeNotMember:          {"kind": "actor", "target": "nobody"},
			problem.CodeNoEligibleAnswerer: {"kind": "role", "target": "night-watch"},
		} {
			brk(1, wait).WantProblem(t, http.StatusUnprocessableEntity, code)
		}
		var out api.ClaimOut
		brk(1, body{"kind": "ticket", "target": other}).WantSuccess(t).JSON(t, &out)
		var open int
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM wait WHERE state = 'open'`).Scan(&open); err != nil {
			t.Fatal(err)
		}
		if out.Version != 2 || claims(t, w, key, "broken") != 1 || open != 1 {
			t.Fatalf("a break: %+v, broken %d, open waits %d", out, claims(t, w, key, "broken"), open)
		}
		brk(2, nil).WantProblem(t, http.StatusConflict, problem.CodeClaimChanged)
	})
}
