package restart_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/restart"
	"baton/internal/store"
	"baton/internal/testenv"
)

// events reads workspace ws's events of type typ, oldest first, as their
// payloads.
func events(t *testing.T, w *apitest.World, ws, typ string) []map[string]any {
	t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq`, w.WS(ws), typ)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(p), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

// TestStopAndRestart (A4's Restarts; B3-G9): a stop records server.stopped
// in the workspace with a live claim, saying how many; a start 20 minutes
// later records server.restarted there and extends the claim to a third of
// its lease past the start, so its holder renews it; a workspace with no
// live claim records neither. Guards server_stopped, server_restarted.
func TestStopAndRestart(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "restart-1",
			"title": "A ticket held over a restart", "summary": map[string]any{"goal": "A ticket to claim."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		a.Call("claim.take", apitest.P{"key": created.Ticket.Key}, map[string]any{"ttl_s": 300}).WantSuccess(t)

		if err := restart.Stopped(ctx, w.App.Deps.Core, w.Store()); err != nil {
			t.Fatal(err)
		}
		if got := events(t, w, apitest.PA, restart.EventStopped); len(got) != 1 || got[0]["live"] != float64(1) {
			t.Fatalf("server.stopped in PA: %v; want one, with live 1", got)
		}

		w.Clock.Advance(20 * time.Minute)
		start := w.Clock.NowMs()
		if err := restart.Restarted(ctx, w.App.Deps.Core, w.Store(), start, nil); err != nil {
			t.Fatal(err)
		}
		if got := events(t, w, apitest.PA, restart.EventRestarted); len(got) != 1 || got[0]["extended"] != float64(1) {
			t.Fatalf("server.restarted in PA: %v; want one, with extended 1", got)
		}
		var expires int64
		if err := w.Store().R.QueryRowContext(ctx, `SELECT expires_at FROM claim WHERE state = 'active'`).Scan(&expires); err != nil {
			t.Fatal(err)
		}
		if expires < start+100_000 {
			t.Fatalf("the claim expires %d ms after the start; want at least 100000 (a third of 300 s)", expires-start)
		}
		a.Call("claim.renew", nil, map[string]any{"tickets": []string{created.Ticket.Key}}).WantSuccess(t)
		for _, typ := range []string{restart.EventStopped, restart.EventRestarted} {
			if got := events(t, w, apitest.PB, typ); len(got) != 0 {
				t.Fatalf("%s in PB, which holds no claim: %v", typ, got)
			}
		}
		w.Check(t)
	})
}

// TestClockJumped (G1; B3-G9): the clock watcher's first reading sets its
// base; a wall clock step of 10 s with no time passing records clock.jumped
// in each workspace with the step; a step of 1 s records nothing. Guard
// clock_jumped.
func TestClockJumped(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.RunJob(t, restart.JobClock)
		w.Clock.Advance(10 * time.Second)
		w.RunJob(t, restart.JobClock)
		for _, ws := range []string{apitest.PA, apitest.PB} {
			got := events(t, w, ws, restart.EventJumped)
			if len(got) != 1 {
				t.Fatalf("clock.jumped in %s after a 10 s step: %v; want one", ws, got)
			}
			if j, _ := got[0]["jump_ms"].(float64); j < 9_000 || j > 10_000 {
				t.Fatalf("clock.jumped in %s says jump_ms %v; want about 10000", ws, got[0]["jump_ms"])
			}
		}
		w.Clock.Advance(time.Second)
		w.RunJob(t, restart.JobClock)
		if got := events(t, w, apitest.PA, restart.EventJumped); len(got) != 1 {
			t.Fatalf("clock.jumped after a 1 s step: %d events; want the first only", len(got))
		}
		w.Check(t)
	})
}

// TestStartWaitsWhileBusy: a start whose server.restart runs over the write
// time-out, as on a busy computer, runs it again and goes on, with the
// claims extended and one server.restarted recorded, each wait in the log;
// one that stays busy
// fails after BusyTries. Guard start_waits_busy.
func TestStartWaitsWhileBusy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		var left, tries atomic.Int64
		w := apitest.New(t, engine, apitest.WithHooks(&core.Hooks{WriteTimeout: func(op string) time.Duration {
			if op != "server.restart" {
				return 0
			}
			tries.Add(1)
			if left.Add(-1) >= 0 {
				return -1 // over before it starts, however fast the write
			}
			return 0
		}}))
		a := w.Agent("impl-1", "host-1", "implementer")
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "busy-1",
			"title": "A ticket held over a slow start", "summary": map[string]any{"goal": "A ticket to claim."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		a.Call("claim.take", apitest.P{"key": created.Ticket.Key}, map[string]any{"ttl_s": 300}).WantSuccess(t)
		w.Clock.Advance(20 * time.Minute)

		var said strings.Builder
		log := slog.New(slog.NewTextHandler(&said, nil))
		left.Store(3)
		if err := restart.Restarted(ctx, w.App.Deps.Core, w.Store(), w.Clock.NowMs(), log); err != nil {
			t.Fatalf("a start that was busy three times: %v", err)
		}
		if got := events(t, w, apitest.PA, restart.EventRestarted); len(got) != 1 || got[0]["extended"] != float64(1) || tries.Load() != 4 {
			t.Fatalf("server.restarted in PA: %v after %d tries; want one, with extended 1, at the fourth", got, tries.Load())
		}

		if n := strings.Count(said.String(), "the start waits: the database is busy"); n != 3 {
			t.Fatalf("the start logs %d waits, want 3:\n%s", n, said.String())
		}

		left.Store(1000)
		tries.Store(0)
		err := restart.Restarted(ctx, w.App.Deps.Core, w.Store(), w.Clock.NowMs(), log)
		if p := problem.As(err); p == nil || p.Code != problem.CodeBusy || tries.Load() != restart.BusyTries {
			t.Fatalf("a start that stays busy: %v after %d tries; want busy after %d", err, tries.Load(), restart.BusyTries)
		}
		w.Check(t)
	})
}

// A stop on a busy computer: server.stop runs over the write time-out and
// changes nothing, and is run again, so the stop is recorded; past the
// stop's own time it is not. Guard
// stop_waits_busy.
func TestStopWaitsWhileBusy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var left atomic.Int64
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := apitest.New(t, engine, apitest.WithHooks(&core.Hooks{WriteTimeout: func(op string) time.Duration {
			if n := left.Load(); op == "server.stop" && left.Add(-1) >= 0 {
				if n == 999 {
					cancel()
				}
				return -1 // over before it starts, however fast the write
			}
			return 0
		}}))
		a := w.Agent("impl-1", "host-1", "implementer")
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "busy-1",
			"title": "A ticket held over a slow stop", "summary": map[string]any{"goal": "A ticket to claim."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		a.Call("claim.take", apitest.P{"key": created.Ticket.Key}, map[string]any{"ttl_s": 300}).WantSuccess(t)
		left.Store(3)
		if err := restart.Stopped(ctx, w.App.Deps.Core, w.Store()); err != nil {
			t.Fatalf("a stop that was busy three times: %v", err)
		}
		if got := events(t, w, apitest.PA, restart.EventStopped); len(got) != 1 || got[0]["live"] != float64(1) {
			t.Fatalf("server.stopped in PA: %v; want one, with live 1", got)
		}

		// Its time ends during the second try of a stop that stays busy.
		left.Store(1000)
		if err := restart.Stopped(ctx, w.App.Deps.Core, w.Store()); err == nil || left.Load() != 998 {
			t.Fatalf("a stop whose time ended: %v after %d tries; want an error after two", err, 1000-left.Load())
		}
		w.Check(t)
	})
}

// TestOnlyBusyRunsAgain: a start or a stop runs its command again only when
// it was busy, which changed nothing. One whose COMMIT failed may have
// recorded its event, which a second run could record twice.
func TestOnlyBusyRunsAgain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "once-1",
			"title": "A ticket held over a start", "summary": map[string]any{"goal": "A ticket to claim."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		a.Call("claim.take", apitest.P{"key": created.Ticket.Key}, map[string]any{"ttl_s": 300}).WantSuccess(t)
		tries := 0
		t.Cleanup(func() { restart.UseExtender(claim.ExtendAll) })
		restart.UseExtender(func(*core.Cmd, int64) (int, error) {
			tries++
			return 0, problem.OutcomeUnknown("server.restart", false)
		})
		err := restart.Restarted(context.Background(), w.App.Deps.Core, w.Store(), w.Clock.NowMs(), nil)
		if p := problem.As(err); p == nil || p.Code != problem.CodeOutcomeUnknown || tries != 1 {
			t.Fatalf("a start whose outcome is unknown: %v after %d tries; want outcome_unknown after one", err, tries)
		}
	})
}
