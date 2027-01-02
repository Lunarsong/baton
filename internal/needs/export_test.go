package needs

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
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
	days := checkSince(now)
	_, _, _, err = checkRows(ctx, q, &core.ReadCmd{Actor: a, Now: now}, spaces, true, true, nil, days, actsOnce(a, spaces, days))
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

// SlowPart makes needs.get's part (owed, review, asked or check) start with a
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

// PartTakes makes each of parts take d, until the test ends or calls it
// again; the func returned hands back those that took it whole since its last
// call, not stopped on the way.
func PartTakes(t testing.TB, d time.Duration, parts ...string) func() []string {
	var mu sync.Mutex
	var whole []string
	f := func(ctx context.Context, _ store.Queryer, p string) error {
		if !slices.Contains(parts, p) {
			return nil
		}
		select {
		case <-time.After(d):
			mu.Lock()
			defer mu.Unlock()
			whole = append(whole, p)
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	slowPart.Store(&f)
	t.Cleanup(func() { slowPart.Store(nil) })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := whole
		whole = nil
		return out
	}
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

// MayTakeRead is what one read of may_take cost and found.
type MayTakeRead struct {
	// Took is mayTake's own time, Owed the time of the read of the rows
	// before it.
	Took, Owed time.Duration
	// Rows counts the Decide and Approve rows it judged, by kind; Taken,
	// those of them that name an agent.
	Rows, Taken map[string]int
	// Names are the agents each row names, by takeKey.
	Names map[string][]string
}

// MayTakeReads reads a's own Decide and Approve rows through q at now and
// fills their may_take, as needs.get's owed part does, timing each.
func MayTakeReads(ctx context.Context, q store.Queryer, a *core.Actor, now int64) (MayTakeRead, error) {
	out := MayTakeRead{Rows: map[string]int{}, Taken: map[string]int{}, Names: map[string][]string{}}
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return out, err
	}
	p := partyOf(a, spaces)
	start := time.Now()
	rows, err := owedRows(ctx, q, p, api.OwedDirBy, now)
	if err != nil {
		return out, err
	}
	out.Owed = time.Since(start)
	start = time.Now()
	if err := mayTake(ctx, q, a, spaces, rows, now); err != nil {
		return out, err
	}
	out.Took = time.Since(start)
	for _, r := range rows {
		if takeKey(r) == "" {
			continue
		}
		out.Rows[r.Kind]++
		out.Names[takeKey(r)] = r.MayTake
		if len(r.MayTake) > 0 {
			out.Taken[r.Kind]++
		}
	}
	return out, nil
}

// FinishedReads reads a's Finished rows through q at now, as needs.get's
// Finished part does.
func FinishedReads(ctx context.Context, q store.Queryer, a *core.Actor, now int64) ([]api.FinishedRow, error) {
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return nil, err
	}
	days := checkSince(now)
	return finishedRows(ctx, q, a, spaces, days, actsOnce(a, spaces, days))
}

// CheckAndFinished is the ids of a's Check, FYI and Finished rows through q
// at now, by source, Finished's under "finished".
func CheckAndFinished(ctx context.Context, q store.Queryer, a *core.Actor, now int64) (map[string][]string, error) {
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return nil, err
	}
	days := checkSince(now)
	acts := actsOnce(a, spaces, days)
	checks, fyis, _, err := checkRows(ctx, q, &core.ReadCmd{Actor: a, Now: now}, spaces, true, true, nil, days, acts)
	if err != nil {
		return nil, err
	}
	finished, err := finishedRows(ctx, q, a, spaces, days, acts)
	out := map[string][]string{}
	for _, r := range slices.Concat(checks, fyis) {
		out[r.Source] = append(out[r.Source], r.ID)
	}
	for _, r := range finished {
		out["finished"] = append(out["finished"], r.ID)
	}
	return out, err
}

// ActsTwice reads the acts coordinators did for a through q at now, twice,
// as Check and Finished each ask for them in one needs.get.
func ActsTwice(ctx context.Context, q store.Queryer, a *core.Actor, now int64) error {
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return err
	}
	acted := actsOnce(a, spaces, checkSince(now))
	first, err := acted(ctx, q)
	if err != nil {
		return err
	}
	again, err := acted(ctx, q)
	if err == nil && len(again) != len(first) {
		err = fmt.Errorf("the second read gave %d acts, the first %d", len(again), len(first))
	}
	return err
}

// NewsReads reads a's news through q after since, KEY:seq,... or session,
// limit rows of it, as needs.get's news part does.
func NewsReads(ctx context.Context, q store.Queryer, a *core.Actor, since string, limit int) ([]api.CheckRow, error) {
	at, err := parseNews(since)
	if err != nil {
		return nil, err
	}
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return nil, err
	}
	n, err := readNews(ctx, q, a, spaces, at, &api.NeedsGetIn{}, limit)
	if err != nil {
		return nil, err
	}
	return n.rows, nil
}
