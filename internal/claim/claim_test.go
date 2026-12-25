package claim_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

type body = map[string]any

// newTicket creates a ticket in PA as the lead and returns its key.
func newTicket(t *testing.T, w *apitest.World, n int) string {
	t.Helper()
	var out api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("claim-test-%d", n),
		"title": fmt.Sprintf("Claims test ticket %d", n), "summary": body{"goal": "A ticket to claim."}}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Ticket.Key
}

// setLimits sets workspace PA's limits through config.change.
func setLimits(t *testing.T, w *apitest.World, l workflow.Limits) {
	t.Helper()
	var got api.ConfigGetOut
	w.Lead().Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	got.Config.Limits = &l
	w.Lead().Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
		WantSuccess(t)
}

func take(c *apitest.Client, key string, b body) *apitest.Response {
	if b == nil {
		b = body{}
	}
	return c.Call("claim.take", apitest.P{"key": key}, b)
}

func renew(t *testing.T, c *apitest.Client, b body) api.ClaimRenewOut {
	t.Helper()
	var out api.ClaimRenewOut
	c.Call("claim.renew", nil, b).WantSuccess(t).JSON(t, &out)
	return out
}

// claims counts a ticket's claims in a state.
func claims(t *testing.T, w *apitest.World, key, state string) int {
	t.Helper()
	var n int
	number := key[strings.Index(key, "-")+1:]
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM claim c JOIN ticket t ON t.id = c.ticket_id
		AND t.workspace_id = c.workspace_id WHERE c.workspace_id = ? AND t.number = ? AND c.state = ?`, w.WS(apitest.PA), number, state).
		Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestClaimRace (I5): two sessions claiming one ticket at once end with
// one claim and one claim_held, round after round. Guard cases turn off
// the read under the lock or the unique index; either alone keeps it.
func TestClaimRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		// Each round's claim stays held, so the workspace's limit allows them all.
		const rounds = 20
		setLimits(t, w, workflow.Limits{Workspace: rounds})
		for round := 0; round < rounds; round++ {
			key := newTicket(t, w, round)
			var wg sync.WaitGroup
			got := make([]*apitest.Response, 2)
			for i, c := range []*apitest.Client{a, b} {
				wg.Add(1)
				go func() { defer wg.Done(); got[i] = take(c, key, nil) }()
			}
			wg.Wait()
			ok, held := 0, 0
			for _, r := range got {
				switch {
				case r.Status == http.StatusCreated || r.Status == http.StatusOK:
					ok++
				case r.Status == http.StatusConflict && strings.Contains(string(r.Body), problem.CodeClaimHeld):
					held++
				default:
					t.Fatalf("round %d: %d %s", round, r.Status, r.Body)
				}
			}
			if ok != 1 || held != 1 || claims(t, w, key, "active") != 1 {
				t.Fatalf("round %d: %d claimed, %d held, %d active claims", round, ok, held, claims(t, w, key, "active"))
			}
		}
	})
}

// TestClaimTake: a claim's acknowledgement; a re-claim by its holder
// records nothing; another session gets claim_held naming the holder; a
// person claims on the web for the workspace's human claim; move_to is
// refused until it is built (R173).
func TestClaimTake(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		key := newTicket(t, w, 1)
		now := w.Clock.NowMs()
		var out api.ClaimOut
		take(a, key, body{"ttl_s": 600}).WantSuccess(t).JSON(t, &out)
		if out.Claim == "" || out.Version != 1 || out.ExpiresAt != now+600_000 || out.EventSeq == 0 || out.Unchanged {
			t.Fatalf("claim: %+v", out)
		}
		var again api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &again)
		if again.Claim != out.Claim || !again.Unchanged || again.EventSeq != 0 {
			t.Fatalf("re-claim: %+v", again)
		}
		p := take(b, key, nil).WantProblem(t, http.StatusConflict, problem.CodeClaimHeld)
		if h, _ := p.Extra["holder"].(map[string]any); h == nil || h["handle"] != "impl-1" || h["claim"] != out.Claim {
			t.Fatalf("claim_held: %s %+v", p.Detail, p.Extra)
		}

		key2 := newTicket(t, w, 2)
		var mine api.ClaimOut
		take(w.Lead(), key2, nil).WantSuccess(t).JSON(t, &mine)
		if mine.ExpiresAt != w.Clock.NowMs()+int64(workflow.DefaultHumanClaimS)*1000 {
			t.Fatalf("a person's claim runs out at %d, want 8 hours on", mine.ExpiresAt)
		}
		take(a, key2, nil).WantProblem(t, http.StatusConflict, problem.CodeClaimHeld)
	})
}

// TestClaimTakeMoveTo (F2, B1-G20): claim.take's move_to makes the move
// under the new claim in the same command, with ticket.transition's rules.
// An agent sends the version it read (428 without it), a person may leave
// it out; expected_version alone takes the claim only at that version,
// after the claim's own refusals; a claim-only token cannot move; any
// refused move leaves no claim behind.
func TestClaimTakeMoveTo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		claimOnly := w.Agent("impl-2", "host-2", "implementer", apitest.WithScopes("read", "claim"))
		key := newTicket(t, w, 1)
		state := func(key string) (string, int64) {
			var out api.TicketGetOut
			w.Lead().Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &out)
			return out.Ticket.State, out.Ticket.Version
		}

		take(a, key, body{"move_to": "ready"}).WantProblem(t, http.StatusPreconditionRequired, problem.CodeVersionRequired)
		// expected_version alone (BAT-110): the claim only at that version.
		take(a, key, body{"expected_version": 9}).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		take(a, key, body{"move_to": "ready", "expected_version": 9}).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if p := take(a, key, body{"move_to": "done", "expected_version": 1}).WantProblem(t, http.StatusUnprocessableEntity,
			problem.CodeTransitionNotAllowed); p.Field != "" && p.Field != "move_to" {
			t.Fatalf("the refused move names %q, want move_to", p.Field)
		}
		take(claimOnly, key, body{"move_to": "ready", "expected_version": 1}).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		var recorded int
		w.RunJob(t, "secevent.flush")
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COALESCE(SUM(count), 0) FROM security_event
			WHERE code = 'scope_missing' AND operation = 'claim.take'`).Scan(&recorded); err != nil || recorded != 1 {
			t.Fatalf("the security-event stream recorded %d scope_missing refusals of claim.take, want 1 (%v)", recorded, err)
		}
		if s, v := state(key); s != "backlog" || v != 1 || claims(t, w, key, "active") != 0 {
			t.Fatalf("refused moves left %s at version %d with %d claims", s, v, claims(t, w, key, "active"))
		}

		var out api.ClaimOut
		take(a, key, body{"move_to": "ready", "expected_version": 1}).WantSuccess(t).JSON(t, &out)
		// The move, then the claim's assignment (R367): version 3.
		if s, v := state(key); s != "ready" || out.Ticket != v || v != 3 || out.Claim == "" || claims(t, w, key, "active") != 1 {
			t.Fatalf("move_to: %+v; the ticket is %s at version %d", out, s, v)
		}
		take(claimOnly, newTicket(t, w, 2), nil).WantSuccess(t)

		key3 := newTicket(t, w, 3)
		take(w.Lead(), key3, body{"move_to": "ready"}).WantSuccess(t).JSON(t, &out)
		if s, v := state(key3); s != "ready" || out.Ticket != v {
			t.Fatalf("a person's move_to without a version: %+v; the ticket is %s at version %d", out, s, v)
		}

		key4 := newTicket(t, w, 4)
		take(a, key4, body{"expected_version": 1}).WantSuccess(t).JSON(t, &out)
		if s, v := state(key4); s != "backlog" || v != 2 || out.Ticket != 2 || claims(t, w, key4, "active") != 1 {
			t.Fatalf("expected_version alone at the ticket's version: %+v; the ticket is %s at version %d", out, s, v)
		}
		// Another session's live claim answers before a stale version, with move_to or without it.
		other := w.Agent("impl-3", "host-3", "implementer")
		take(other, key4, body{"expected_version": 9}).WantProblem(t, http.StatusConflict, problem.CodeClaimHeld)
		take(other, key4, body{"move_to": "ready", "expected_version": 9}).WantProblem(t, http.StatusConflict, problem.CodeClaimHeld)
	})
}

// TestExpiryAndRenewal (I6, I7): only the holder renews; a plain renewal
// moves the lease and records nothing, one with progress raises the
// claim's version; once the lease ran out the holder's renewal is
// claim_expired, and the next claim ends the dead one once, with
// claim.expired; a revoked session's claim is ended as claim.revoked.
func TestExpiryAndRenewal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		key := newTicket(t, w, 1)
		var out api.ClaimOut
		take(a, key, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &out)

		w.Clock.Advance(100 * time.Second)
		got := renew(t, b, body{"tickets": []string{key}})
		if len(got.Renewed) != 0 || len(got.Failed) != 1 || got.Failed[0].Code != problem.CodeNotHolder {
			t.Fatalf("another session's renewal: %+v", got)
		}
		got = renew(t, a, body{"tickets": []string{key, key}})
		if len(got.Renewed) != 1 || got.ExpiresAt != w.Clock.NowMs()+300_000 || got.FailedCount != 0 {
			t.Fatalf("the holder's renewal: %+v", got)
		}
		got = renew(t, a, body{"tickets": []string{key}, "progress": body{"note": "Tests written."}})
		var version int64
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT version FROM claim WHERE id = ?`, out.Claim).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if len(got.Renewed) != 1 || version != 2 {
			t.Fatalf("a renewal with progress: %+v, version %d", got, version)
		}

		w.Clock.Advance(301 * time.Second)
		got = renew(t, a, body{"tickets": []string{key}})
		if len(got.Failed) != 1 || got.Failed[0].Code != problem.CodeClaimExpired {
			t.Fatalf("a renewal after the lease: %+v", got)
		}
		take(b, key, nil).WantSuccess(t)
		if claims(t, w, key, "expired") != 1 || claims(t, w, key, "active") != 1 {
			t.Fatalf("expired %d, active %d", claims(t, w, key, "expired"), claims(t, w, key, "active"))
		}
		got = renew(t, a, body{"tickets": []string{key}})
		if len(got.Failed) != 1 || got.Failed[0].Code != problem.CodeClaimExpired {
			t.Fatalf("a renewal of an expired claim: %+v", got)
		}

		key2 := newTicket(t, w, 2)
		take(b, key2, nil).WantSuccess(t)
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE session SET ended_at = ?, end_reason = 'ended' WHERE id = ?`,
			w.Clock.NowMs(), b.SessionID); err != nil {
			t.Fatal(err)
		}
		take(a, key2, nil).WantSuccess(t)
		if claims(t, w, key2, "revoked") != 1 {
			t.Fatalf("a claim of an ended session: revoked %d", claims(t, w, key2, "revoked"))
		}
	})
}

// TestClaimWIP (I9): the limits count after the command, an ended claim
// left out: the workspace's, the role's and the agent's.
func TestClaimWIP(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		c := w.Agent("rev-1", "host-3", "reviewer")
		keys := make([]string, 6)
		for i := range keys {
			keys[i] = newTicket(t, w, i)
		}

		setLimits(t, w, workflow.Limits{Agents: map[string]int{"impl-1": 1}})
		take(a, keys[0], body{"ttl_s": 60}).WantSuccess(t)
		p := take(a, keys[1], nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if !strings.Contains(p.Detail, "impl-1's limit of 1") || claims(t, w, keys[1], "active") != 0 {
			t.Fatalf("the agent's limit: %s", p.Detail)
		}
		w.Clock.Advance(61 * time.Second)
		take(a, keys[1], nil).WantSuccess(t)

		setLimits(t, w, workflow.Limits{Roles: map[string]int{"implementer": 2}})
		take(b, keys[2], nil).WantSuccess(t)
		p = take(b, keys[3], nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if !strings.Contains(p.Detail, "the implementer role's limit of 2") {
			t.Fatalf("the role's limit: %s", p.Detail)
		}

		setLimits(t, w, workflow.Limits{Workspace: 3})
		take(c, keys[4], nil).WantSuccess(t)
		p = take(c, keys[5], nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if !strings.Contains(p.Detail, "the workspace's limit of 3") {
			t.Fatalf("the workspace's limit: %s", p.Detail)
		}
	})
}

// TestClaimWIPAgentsOnly (slice 3's ruling 3; R229, B1-G19): the limits
// count agents' claims only. A person's claim leaves an agent's claim
// within the workspace's limit, and a person's claim is checked against
// none, even with the agents at the limit. Guard wip_agents_only.
func TestClaimWIPAgentsOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		got.Config.Limits = &workflow.Limits{Workspace: 1}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantSuccess(t)
		keys := make([]string, 4)
		for i := range keys {
			keys[i] = newTicket(t, w, i)
		}

		take(lead, keys[0], nil).WantSuccess(t)
		take(a, keys[1], nil).WantSuccess(t)
		p := take(b, keys[2], nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if !strings.Contains(p.Detail, "would make 2 held against the workspace's limit of 1") {
			t.Fatalf("impl-2's claim: %s; want 2 held, lead's claim not counted", p.Detail)
		}
		take(lead, keys[3], nil).WantSuccess(t)
		if n := claims(t, w, keys[3], "active"); n != 1 {
			t.Fatalf("lead's second claim, with the agents at the limit: %d active, want 1", n)
		}
		// board.get's claims_held counts as the limit does (R226 item 7):
		// impl-1's claim, never lead's two.
		var raw map[string]any
		lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &raw)
		if raw["claims_held"] != float64(1) {
			t.Errorf("board.get's claims_held %v with impl-1's claim and lead's two; want 1", raw["claims_held"])
		}
	})
}

// TestWorkspaceLease: a claim that names no lease, taken or taken over,
// lasts the workspace's timings.lease_s; one that names a lease lasts it.
func TestWorkspaceLease(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-1", "host-2", "implementer")
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		got.Config.Timings = &workflow.Timings{LeaseS: 60}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantSuccess(t)
		now := w.Clock.NowMs()
		var out api.ClaimOut
		take(a, newTicket(t, w, 1), nil).WantSuccess(t).JSON(t, &out)
		if out.ExpiresAt != now+60_000 {
			t.Fatalf("a claim naming no lease expires at %d, want the workspace's 60 s, %d", out.ExpiresAt, now+60_000)
		}
		take(a, newTicket(t, w, 2), body{"ttl_s": 120}).WantSuccess(t).JSON(t, &out)
		if out.ExpiresAt != now+120_000 {
			t.Fatalf("a claim naming 120 s expires at %d, want %d", out.ExpiresAt, now+120_000)
		}
		key := newTicket(t, w, 3)
		var held api.ClaimOut
		take(a, key, body{"ttl_s": 600}).WantSuccess(t).JSON(t, &held)
		b.Call("claim.takeover", apitest.P{"key": key}, body{"expected_claim_id": held.Claim, "expected_claim_version": held.Version,
			"reason": "Moving to host-2.", "force": true}).WantSuccess(t).JSON(t, &out)
		if out.ExpiresAt != now+60_000 {
			t.Fatalf("a takeover naming no lease expires at %d, want the workspace's 60 s, %d", out.ExpiresAt, now+60_000)
		}
	})
}

// TestClaimClosedNamesLabel (BAT-75): a claim or a takeover of a closed
// ticket names its state by the label, and by the key where it has none.
func TestClaimClosedNamesLabel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		key := newTicket(t, w, 1)
		w.Lead().Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "wont-fix",
			"fields": body{"wont_fix_reason": "No budget this quarter"}}).WantSuccess(t)
		refused := func(state string) {
			t.Helper()
			for what, r := range map[string]*apitest.Response{
				"claim.take": take(a, key, nil),
				"claim.takeover": a.Call("claim.takeover", apitest.P{"key": key}, body{"expected_claim_id": "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y",
					"expected_claim_version": 1, "reason": "The holder left."}),
			} {
				if p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed); p.Detail != key+" is "+state+", so it cannot be claimed." {
					t.Errorf("%s: %q; want the state named %q", what, p.Detail, state)
				}
			}
		}
		refused("Won't fix")
		changeConfig(t, w.Lead(), func(cfg *workflow.Config) {
			for i := range cfg.Workflow.States {
				cfg.Workflow.States[i].Label = ""
			}
		})
		refused("wont-fix")
		w.Check(t)
	})
}
