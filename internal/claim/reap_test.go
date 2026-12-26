package claim_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// events counts a claim's events of a type and returns the last payload.
func events(t *testing.T, w *apitest.World, claimID, typ string) (int, map[string]any) {
	t.Helper()
	rs, err := w.Store().R.QueryContext(context.Background(), `SELECT payload FROM event WHERE object_id = ? AND type = ? ORDER BY seq`, claimID, typ)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	n, last := 0, map[string]any{}
	for rs.Next() {
		var p string
		if err := rs.Scan(&p); err != nil {
			t.Fatal(err)
		}
		n, last = n+1, map[string]any{}
		if err := json.Unmarshal([]byte(p), &last); err != nil {
			t.Fatal(err)
		}
	}
	return n, last
}

func endSessionRow(t *testing.T, w *apitest.World, session string) {
	t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE session SET ended_at = ?, end_reason = 'ended' WHERE id = ?`,
		w.Clock.NowMs(), session); err != nil {
		t.Fatal(err)
	}
}

// TestExpiryOnce (I7): the reaper ends a dead claim once, at its expiry,
// with its holder, last progress and whether a hand-off exists; a reap of
// a claim another command ended records nothing (expire_once); an ended
// session's live claim is revoked (revoke_dead_session); a claim whose
// lease ran out before its session ended is expired, not revoked (A4).
func TestExpiryOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		key1, key2, key3 := newTicket(t, w, 1), newTicket(t, w, 2), newTicket(t, w, 3)
		var c1, c2, c3 api.ClaimOut
		take(a, key1, body{"ttl_s": 60}).WantSuccess(t).JSON(t, &c1)
		take(a, key2, body{"ttl_s": 60}).WantSuccess(t).JSON(t, &c2)
		renew(t, a, body{"tickets": []string{key2}, "progress": body{"note": "Halfway."}})
		progressAt := w.Clock.NowMs()
		released := newTicket(t, w, 4)
		var gone api.ClaimOut
		take(a, released, body{"ttl_s": 60}).WantSuccess(t).JSON(t, &gone)
		a.Call("claim.release", apitest.P{"key": released}, body{}).WantSuccess(t)
		w.Clock.Advance(61 * time.Second)

		// The reaper read it as its lease ran out; its holder released it before the reaper's command ran.
		if r, err := w.App.Deps.Core.ExecuteAs(context.Background(), "claim.reap", core.System(""), &api.ClaimReapIn{Key: released, Claim: gone.Claim}); err != nil {
			t.Fatal(err)
		} else if n, _ := events(t, w, gone.Claim, "claim.expired"); n != 0 || r.Value.(*api.ClaimReapOut).Ended != "" || claims(t, w, released, "released") != 1 {
			t.Fatalf("a reap after claim.release ended the claim: %d claim.expired, reap %s", n, r.Body)
		}

		take(b, key1, nil).WantSuccess(t)
		r, err := w.App.Deps.Core.ExecuteAs(context.Background(), "claim.reap", core.System(""), &api.ClaimReapIn{Key: key1, Claim: c1.Claim})
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := events(t, w, c1.Claim, "claim.expired"); n != 1 || r.Value.(*api.ClaimReapOut).Ended != "" {
			t.Fatalf("a reap after claim.take ended the claim: %d claim.expired, reap %s", n, r.Body)
		}

		w.RunJob(t, claim.JobReap)
		w.RunJob(t, claim.JobReap)
		n, p := events(t, w, c2.Claim, "claim.expired")
		if n != 1 || p["actor"] != w.ActorID("impl-1") || p["handoff_exists"] != false || int64(p["last_progress_at"].(float64)) != progressAt {
			t.Fatalf("the reaper's expiry: %d events, payload %v", n, p)
		}
		if at := claimCol[int64](t, w, c2.Claim, "ended_at"); at != c2.ExpiresAt {
			t.Fatalf("ended at %d, its lease ran out at %d", at, c2.ExpiresAt)
		}

		take(b, key3, nil).WantSuccess(t).JSON(t, &c3)
		endSessionRow(t, w, b.SessionID)
		w.RunJob(t, claim.JobReap)
		if n, _ := events(t, w, c3.Claim, "claim.revoked"); n != 1 || claims(t, w, key3, "revoked") != 1 {
			t.Fatalf("an ended session's claim after the reaper: %d claim.revoked, %d revoked", n, claims(t, w, key3, "revoked"))
		}

		key4 := newTicket(t, w, 5)
		var c4 api.ClaimOut
		take(a, key4, body{"ttl_s": 60}).WantSuccess(t).JSON(t, &c4)
		w.Clock.Advance(61 * time.Second)
		endSessionRow(t, w, a.SessionID)
		w.RunJob(t, claim.JobReap)
		if claims(t, w, key4, "expired") != 1 || claimCol[int64](t, w, c4.Claim, "ended_at") != c4.ExpiresAt {
			t.Fatalf("a claim whose lease ran out before its session ended: expired %d, revoked %d", claims(t, w, key4, "expired"),
				claims(t, w, key4, "revoked"))
		}
	})
}

// TestEndsClaims (I17): a session's end ends its claims, revoked, and a
// ticket moved into a closed state releases its claim (close_ends_claim).
func TestEndsClaims(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		key1, key2 := newTicket(t, w, 1), newTicket(t, w, 2)
		var c1, c2 api.ClaimOut
		take(a, key1, nil).WantSuccess(t).JSON(t, &c1)
		take(b, key2, nil).WantSuccess(t).JSON(t, &c2)

		a.Call("session.end", apitest.P{"id": a.SessionID}, body{}).WantSuccess(t)
		if n, _ := events(t, w, c1.Claim, "claim.revoked"); n != 1 || claims(t, w, key1, "revoked") != 1 {
			t.Fatalf("a claim after its session ended: %d claim.revoked, %d revoked", n, claims(t, w, key1, "revoked"))
		}

		w.Lead().Call("ticket.transition", apitest.P{"key": key2}, body{"expected_version": 2, "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Not needed."}}).WantSuccess(t)
		n, p := events(t, w, c2.Claim, "claim.released")
		if n != 1 || p["ticket_closed"] != true || claims(t, w, key2, "active") != 0 {
			t.Fatalf("a claim after its ticket closed: %d claim.released (%v), %d active", n, p, claims(t, w, key2, "active"))
		}
	})
}

// extendIn is the restart probe's input: a workspace and the start time.
type extendIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body struct {
		Start int64 `json:"start"`
	}
}

type extendOut struct {
	Extended int `json:"extended"`
}

// TestSweepSparesHolders (I17, design 1.3): a session unseen 30 minutes
// ends, and its calls are refused, only when it holds no live claim. A
// holder quiet past them keeps its session and its claim, and is answered,
// while its lease runs; a session whose claim was released or has run out,
// or whose agent's other session holds the claim, is refused, and once a holder's lease has run out, it is refused and the
// sweep ends its session and the claim expires.
func TestSweepSparesHolders(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		// The claims here hold their tickets where they are: impl-4's
		// release needs no hand-off.
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["claim_moves"] = false })
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		short := w.Agent("impl-3", "host-3", "implementer")
		released := w.Agent("impl-4", "host-4", "implementer")
		key := newTicket(t, w, 1)
		var c api.ClaimOut
		take(a, key, body{"ttl_s": 3600}).WantSuccess(t).JSON(t, &c)
		take(short, newTicket(t, w, 2), body{"ttl_s": 1800}).WantSuccess(t)
		key3 := newTicket(t, w, 3)
		take(released, key3, body{"ttl_s": 3600}).WantSuccess(t)
		released.Call("claim.release", apitest.P{"key": key3}, body{}).WantSuccess(t)
		second := a.SecondSession(t, "implementer")
		w.RunJob(t, "auth.touch_flush")
		open := func(session string) bool {
			var n int
			if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM session WHERE id = ? AND ended_at IS NULL`,
				session).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n == 1
		}
		refusedUnseen := func(who string, cl *apitest.Client) {
			t.Helper()
			if p := cl.Call("ticket.get", apitest.P{"key": key}, nil).WantProblem(t, 401, problem.CodeSessionEnded); !strings.Contains(p.Detail, "unseen") {
				t.Fatalf("%s: refused, but not as unseen: %s", who, p.Detail)
			}
		}

		// The refusals come from auth before the sweep ends those sessions;
		// the holder calls only after the sweep, as its call marks it seen.
		w.Clock.Idle(31 * time.Minute)
		refusedUnseen("a session unseen 31 minutes whose claim ran out at 30", short)
		refusedUnseen("a session unseen 31 minutes whose claim was released", released)
		refusedUnseen("a second session of the holder's agent, unseen 31 minutes", second)
		w.RunJob(t, "identity.session_sweep")
		if open(b.SessionID) || open(second.SessionID) {
			t.Fatal("the sweep left a session unseen 31 minutes with no claim of its own open")
		}
		if !open(a.SessionID) || claimCol[string](t, w, c.Claim, "state") != claim.StateActive {
			t.Fatalf("a holder unseen 31 minutes with 29 left on its lease: session open %v, claim %s",
				open(a.SessionID), claimCol[string](t, w, c.Claim, "state"))
		}
		a.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t)

		w.Clock.Idle(31 * time.Minute)
		refusedUnseen("a holder unseen 31 minutes whose lease ran out a minute ago", a)
		w.RunJob(t, "identity.session_sweep")
		if open(a.SessionID) || claimCol[string](t, w, c.Claim, "state") != claim.StateExpired {
			t.Fatalf("a holder whose lease ran out: session open %v, claim %s", open(a.SessionID), claimCol[string](t, w, c.Claim, "state"))
		}
	})
}

// restartProbe binds a system command that calls ExtendAll, as B3's
// server.restarted does.
func restartProbe() deps.Module {
	return deps.Module{Name: "test.restart_probe", Bind: func(r *registry.Registry, _ deps.Deps) {
		r.Declare(registry.Spec{Name: "test.restart_probe", SystemOnly: true, Summary: "Extend the live claims as a restart does",
			Access: registry.System, Scope: registry.NoScope, Stream: registry.Workspace("ws"), Key: registry.KeyNone,
			In: extendIn{}, Out: extendOut{}, Events: []string{"test.extended"}, Errors: []string{problem.CodeNotFound}})
		core.BindWrite(r, "test.restart_probe", core.Write[extendIn, struct{}, extendOut]{
			Apply: func(c *core.Cmd, in *extendIn, _ *struct{}) (*extendOut, error) {
				n, err := claim.ExtendAll(c, in.Body.Start)
				return &extendOut{Extended: n}, err
			}})
	}}
}

// TestRestartExtends (A4's Restarts): a claim live at the last event before
// a 20-minute stop is extended to a third of its lease past the start, and
// renews; a claim dead before the stop is not (restart_extend).
func TestRestartExtends(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine, apitest.WithModule(restartProbe()))
		a := w.Agent("impl-1", "host-1", "implementer")
		key1, key2 := newTicket(t, w, 1), newTicket(t, w, 2)
		var c1, c2 api.ClaimOut
		take(a, key2, body{"ttl_s": 60}).WantSuccess(t).JSON(t, &c2)
		w.Clock.Advance(61 * time.Second)
		take(a, key1, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &c1)

		w.Clock.Advance(20 * time.Minute)
		start := w.Clock.NowMs()
		in := &extendIn{WS: apitest.PA}
		in.Body.Start = start
		r, err := w.App.Deps.Core.ExecuteAs(context.Background(), "test.restart_probe", core.System(""), in)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Value.(*extendOut).Extended; got != 1 || claimCol[int64](t, w, c1.Claim, "expires_at") != start+100_000 {
			t.Fatalf("extended %d; the live claim expires at %d, want %d", got, claimCol[int64](t, w, c1.Claim, "expires_at"), start+100_000)
		}
		if got := renew(t, a, body{"tickets": []string{key1}}); len(got.Renewed) != 1 {
			t.Fatalf("a renewal after the restart: %+v", got)
		}
		if claimCol[int64](t, w, c2.Claim, "expires_at") != c2.ExpiresAt {
			t.Fatal("a claim dead before the stop was extended")
		}
		take(a, key2, nil).WantSuccess(t)
	})
}
