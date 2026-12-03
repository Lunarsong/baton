package needs

import (
	"context"
	"sync"
	"testing"
	"time"

	"baton/internal/core"
	"baton/internal/store"
)

// CheckReads reads a's Check and FYI rows through q at now, as needs.get's
// Check part does, words and all.
func CheckReads(ctx context.Context, q store.Queryer, a *core.Actor, now int64) error {
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return err
	}
	_, _, _, err = checkRows(ctx, q, &core.ReadCmd{Actor: a, Now: now}, spaces, true, true, nil)
	return err
}

// NotifyReads reads a's notification.list event rows through q at now, as
// notification.list reads them, workspace by workspace.
func NotifyReads(ctx context.Context, q store.Queryer, a *core.Actor, now int64) error {
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return err
	}
	n := notifier{q: q, me: a, now: now, handles: map[string]string{}}
	for _, s := range spaces {
		if err := n.space(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// SlowPart makes needs.get's part (owed, asked or check) start with a
// statement that never ends on its own, until the test ends: on SQLite a
// count without end, which its context interrupts; on PostgreSQL pg_sleep,
// which the server's statement_timeout or the read's context stops; the
// statements before, if any, run first.
func SlowPart(t testing.TB, engine store.Engine, part string, before ...string) {
	stmt := "WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT count(*) FROM n"
	if engine == store.Postgres {
		stmt = "SELECT pg_sleep(60)"
	}
	f := func(ctx context.Context, q store.Queryer, p string) error {
		if p != part {
			return nil
		}
		var x any
		for _, s := range before {
			if err := q.QueryRowContext(ctx, s).Scan(&x); err != nil {
				return err
			}
		}
		return q.QueryRowContext(ctx, stmt).Scan(&x)
	}
	slowPart.Store(&f)
	t.Cleanup(func() { slowPart.Store(nil) })
}

// PartStart is when one of needs.get's parts started.
type PartStart struct {
	Part string
	At   time.Time
}

// PartStarts records when each of needs.get's parts starts, until the test
// ends; the func returned hands back the starts recorded since its last
// call, in order.
func PartStarts(t testing.TB) func() []PartStart {
	var mu sync.Mutex
	var got []PartStart
	f := func(_ context.Context, _ store.Queryer, p string) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, PartStart{p, time.Now()})
		return nil
	}
	slowPart.Store(&f)
	t.Cleanup(func() { slowPart.Store(nil) })
	return func() []PartStart {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}
