package restart

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// The events the server's own commands record (A4, G1).
const (
	EventRestarted = "server.restarted"
	EventStopped   = "server.stopped"
	EventJumped    = "clock.jumped"
	// ObjectServer is the object their events are about.
	ObjectServer = "server"
)

// JobClock is the job that watches the wall clock against the monotonic
// clock, and ClockWatchEvery how often it reads them.
const (
	JobClock        = "restart.clock_watch"
	ClockWatchEvery = time.Second
	// JumpMin is the step between two readings past which a jump is
	// recorded (G1).
	JumpMin = 2 * time.Second
)

var (
	guardRestarted = guard.Declare("server_restarted",
		"the start records no server.restarted, so a claim live before a long stop is not extended")
	guardStopped = guard.Declare("server_stopped",
		"a stop records no server.stopped")
	guardJumped = guard.Declare("clock_jumped",
		"a wall clock step of more than 2 s against the monotonic clock is not recorded")
)

// Extender extends a workspace's claims live at the last event before
// start: claim.ExtendAll, which app sets (restart may not import claim).
type Extender func(c *core.Cmd, start int64) (int, error)

var extender atomic.Pointer[Extender]

// UseExtender sets the claim extender server.restart calls; nil removes it.
func UseExtender(f Extender) {
	if f == nil {
		extender.Store(nil)
		return
	}
	extender.Store(&f)
}

// ExtenderSet reports whether UseExtender set one, which app checks before
// it starts.
func ExtenderSet() bool { return extender.Load() != nil }

// Module binds server.restart, server.stop and clock.jump, runs the first
// at start and the second at a stop, and watches the clock.
func Module() deps.Module {
	w := &watch{}
	return deps.Module{Name: "restart",
		Bind: func(r *registry.Registry, _ deps.Deps) {
			core.BindWrite(r, "server.restart", core.Write[api.ServerRestartIn, struct{}, api.ServerRestartOut]{Apply: restartApply})
			core.BindWrite(r, "server.stop", core.Write[api.ServerStopIn, struct{}, api.ServerStopOut]{Apply: stopApply})
			core.BindWrite(r, "clock.jump", core.Write[api.ClockJumpIn, struct{}, api.ClockJumpOut]{Apply: jumpApply})
		},
		Start: func(ctx context.Context, d deps.Deps) error {
			return Restarted(ctx, d.Core, d.Store, d.Clock.NowMs(), d.Logger)
		},
		Stop: func(ctx context.Context, d deps.Deps) error { return Stopped(ctx, d.Core, d.Store) },
		Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: JobClock, Every: ClockWatchEvery, Run: func(ctx context.Context) error {
				return w.tick(ctx, d.Core, d.Store, d.Clock.NowMs(), time.Now())
			}}}
		}}
}

// withLiveClaims lists the workspaces holding an active claim.
func withLiveClaims(ctx context.Context, q store.Queryer) ([]string, error) {
	return keys(ctx, q, `SELECT DISTINCT w.key FROM claim c JOIN workspace w ON w.id = c.workspace_id WHERE c.state = 'active' ORDER BY w.key`)
}

func keys(ctx context.Context, q store.Queryer, query string) ([]string, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Restarted runs server.restart, at start, in each workspace with live
// claims (A4's Restarts). log, slog's default when nil, says when it waits.
func Restarted(ctx context.Context, e *core.Engine, st *store.Store, start int64, log *slog.Logger) error {
	if guardRestarted.Off() {
		return nil
	}
	if log == nil {
		log = slog.Default()
	}
	list, err := withLiveClaims(ctx, st.R)
	if err != nil {
		return err
	}
	var errs []error
	for _, ws := range list {
		if err := restarted(ctx, e, ws, start, log); err != nil {
			errs = append(errs, fmt.Errorf("server.restart in %s: %w", ws, err))
		}
	}
	return errors.Join(errs...)
}

// BusyTries is how many times a start runs server.restart in a workspace,
// and a stop server.stop, while it answers busy: a busy computer makes them
// slow, not fail.
const BusyTries = 8

var guardStartWaits = guard.Declare("start_waits_busy",
	"a start whose server.restart runs over the write time-out fails, and the server does not start")

var guardStopWaits = guard.Declare("stop_waits_busy",
	"a stop whose server.stop runs over the write time-out records no server.stopped")

// restarted runs server.restart in workspace ws, again while it answers
// busy. A start waits for it rather than going on without it: the claims
// live before the stop would expire. The server serves nothing until then,
// so each wait is logged.
func restarted(ctx context.Context, e *core.Engine, ws string, start int64, log *slog.Logger) error {
	return whileBusy(ctx, e, "server.restart", &api.ServerRestartIn{WS: ws, Start: start}, func(try int, detail string) bool {
		log.Warn("the start waits: the database is busy", "workspace", ws, "try", try, "of", BusyTries, "detail", detail)
		return !guardStartWaits.Off()
	})
}

// whileBusy runs one of the server's own commands, again while it answers
// busy, which changed nothing: BusyTries times at most, and while ctx
// lasts and again, told of each busy answer, agrees.
func whileBusy(ctx context.Context, e *core.Engine, op string, in any, again func(try int, detail string) bool) error {
	for try := 1; ; try++ {
		_, err := e.ExecuteAs(ctx, op, core.System(""), in)
		p := problem.As(err)
		if p == nil || p.Code != problem.CodeBusy || try == BusyTries || ctx.Err() != nil || !again(try, p.Detail) {
			return err
		}
	}
}

// Stopped runs server.stop in each workspace with live claims, once the
// requests in flight have finished (A4's Restarts), again while the
// database is busy.
func Stopped(ctx context.Context, e *core.Engine, st *store.Store) error {
	if guardStopped.Off() {
		return nil
	}
	list, err := withLiveClaims(ctx, st.R)
	if err != nil {
		return err
	}
	var errs []error
	for _, ws := range list {
		if err := whileBusy(ctx, e, "server.stop", &api.ServerStopIn{WS: ws}, func(int, string) bool { return !guardStopWaits.Off() }); err != nil {
			errs = append(errs, fmt.Errorf("server.stop in %s: %w", ws, err))
		}
	}
	return errors.Join(errs...)
}

func restartApply(c *core.Cmd, in *api.ServerRestartIn, _ *struct{}) (*api.ServerRestartOut, error) {
	f := extender.Load()
	if f == nil {
		return nil, errors.New("server.restart has no claim extender: app sets it with restart.UseExtender")
	}
	n, err := (*f)(c, in.Start)
	if err != nil {
		return nil, err
	}
	_, err = c.Emit(core.EventIn{Type: EventRestarted, ObjectType: ObjectServer, ObjectID: ObjectServer,
		Payload: map[string]any{"start": in.Start, "extended": n}})
	return &api.ServerRestartOut{Extended: n}, err
}

func stopApply(c *core.Cmd, _ *api.ServerStopIn, _ *struct{}) (*api.ServerStopOut, error) {
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND state = 'active' AND expires_at > ?`,
		c.WS, c.Now).Scan(&n); err != nil {
		return nil, err
	}
	_, err := c.Emit(core.EventIn{Type: EventStopped, ObjectType: ObjectServer, ObjectID: ObjectServer, Payload: map[string]any{"live": n}})
	return &api.ServerStopOut{Live: n}, err
}

func jumpApply(c *core.Cmd, in *api.ClockJumpIn, _ *struct{}) (*api.ClockJumpOut, error) {
	_, err := c.Emit(core.EventIn{Type: EventJumped, ObjectType: ObjectServer, ObjectID: ObjectServer, Payload: map[string]any{"jump_ms": in.JumpMs}})
	return &api.ClockJumpOut{}, err
}

// watch is the clock watcher's last reading: the wall clock's time and the
// monotonic clock's.
type watch struct {
	mu   sync.Mutex
	wall int64
	mono time.Time
}

// tick compares the wall clock's step since the last reading with the
// monotonic clock's, and records clock.jump in each workspace when they
// differ by more than JumpMin (G1). The first reading only sets the base.
func (w *watch) tick(ctx context.Context, e *core.Engine, st *store.Store, wall int64, mono time.Time) error {
	w.mu.Lock()
	first := w.mono.IsZero()
	jump := (wall - w.wall) - mono.Sub(w.mono).Milliseconds()
	w.wall, w.mono = wall, mono
	w.mu.Unlock()
	if first || guardJumped.Off() || (jump <= JumpMin.Milliseconds() && jump >= -JumpMin.Milliseconds()) {
		return nil
	}
	list, err := keys(ctx, st.R, `SELECT key FROM workspace ORDER BY key`)
	if err != nil {
		return err
	}
	var errs []error
	for _, ws := range list {
		if _, err := e.ExecuteAs(ctx, "clock.jump", core.System(""), &api.ClockJumpIn{WS: ws, JumpMs: jump}); err != nil {
			errs = append(errs, fmt.Errorf("clock.jump in %s: %w", ws, err))
		}
	}
	return errors.Join(errs...)
}
