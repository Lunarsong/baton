package core

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	guardLongRead = guard.Declare("read_long",
		"a read that asks for more than the read limit is stopped at it, however long it asked for")
	guardLongReadOne = guard.Declare("read_long_one",
		"one caller's long reads run side by side, taking no turns")
	guardLongReadHalf = guard.Declare("read_long_half",
		"long reads may hold every connection of the read pool at once")
	guardLongReadLeave = guard.Declare("read_long_leave",
		"a long read runs to its end after its caller has left")
	guardLongReadAside = guard.Declare("read_long_aside",
		"a long read of one section reads the other sections' counts on the long limit too")
	guardLongReadRecheck = guard.Declare("read_long_recheck",
		"a long read that waited its turn reads for a credential that ended meanwhile")
)

// A long read is one that asks for more than the read limit (the
// Baton-Read-Limit header; CredentialInput.ReadLimit): a page's quiet
// retry of a read the server stopped at its limit, which on a busy
// computer arrives late instead of never. It costs what the read limit
// protects, a reader connection for a long time, so:
//
//   - only a caller who is signed in gets one, for Config.LongRead at most,
//     and never less than the read limit;
//   - a caller has one at a time, and all callers together have half the
//     read pool, so the other half (4 of 8) stays free for every other read;
//   - the next one waits its turn, first come, first served, holding no
//     connection, for as long as it asked; when its turn comes it has its
//     whole time, and when no turn comes it runs on the read limit;
//   - it ends when its caller leaves, as no other read does (G16): on
//     SQLite its statement is interrupted; on PostgreSQL pgx cancels the
//     statement and closes the connection, which costs one reconnection
//     and saves up to half a minute of work for no one.

// longReads gives long reads their turns.
type longReads struct {
	mu      sync.Mutex
	most    int             // how many run at once
	running map[string]int  // each caller's, by actor id
	n       int             // all of them
	waiting []*longReadTurn // in the order they came
}

type longReadTurn struct {
	actor string
	come  chan struct{} // closed when its turn comes
}

// newLongReads shares half of st's read pool, at least one connection,
// among the long reads.
func newLongReads(st *store.Store) *longReads {
	most := 1
	if st != nil && st.R != nil {
		most = max(most, st.R.Raw().Stats().MaxOpenConnections/2)
	}
	return &longReads{most: most, running: map[string]int{}}
}

// take waits for actor's turn, for as long as wait or until ctx ends, and
// reports whether it came. A turn taken is given back with give.
func (l *longReads) take(ctx context.Context, actor string, wait time.Duration) bool {
	t := &longReadTurn{actor: actor, come: make(chan struct{})}
	l.mu.Lock()
	l.waiting = append(l.waiting, t)
	l.next()
	l.mu.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-t.come:
		return true
	case <-ctx.Done():
	case <-timer.C:
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if i := slices.Index(l.waiting, t); i >= 0 {
		l.waiting = slices.Delete(l.waiting, i, i+1)
		return false
	}
	// The turn came as the wait ended.
	if ctx.Err() == nil {
		return true
	}
	l.drop(actor)
	return false
}

// give ends actor's turn.
func (l *longReads) give(actor string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drop(actor)
}

func (l *longReads) drop(actor string) {
	l.n--
	if l.running[actor]--; l.running[actor] <= 0 {
		delete(l.running, actor)
	}
	l.next()
}

// next gives each waiting read its turn, in order, while there is room; a
// caller with one running is passed over, so its reads hold up nobody
// else's.
func (l *longReads) next() {
	l.waiting = slices.DeleteFunc(l.waiting, func(t *longReadTurn) bool {
		if l.n >= l.most && !guardLongReadHalf.Off() || l.running[t.actor] > 0 && !guardLongReadOne.Off() {
			return false
		}
		l.n++
		l.running[t.actor]++
		close(t.come)
		return true
	})
}

// longLimit is how long a's read may run when that is longer than the read
// limit: what its request asked for, Config.LongRead at most; else 0.
func (e *Engine) longLimit(a *Actor, cred CredentialInput) time.Duration {
	d := min(cred.ReadLimit, e.cfg.LongRead)
	if d <= e.cfg.ReadTimeout || a == nil || e.long == nil || guardLongRead.Off() {
		return 0
	}
	switch credKind(a) {
	case registry.Web, registry.CLISession, registry.AgentSession, registry.Connection, registry.Personal:
		return d
	}
	return 0
}

// takeTurn waits for c's turn at a long read of d and sets how long c may
// then read; done gives the turn back. With no turn in that time c reads on
// the read limit. A caller whose credential ended while it waited is
// refused, and one that left gets its context's error.
func (c *ReadCmd) takeTurn(ctx context.Context, d time.Duration) (done func(), err error) {
	begin := time.Now()
	ok := c.e.long.take(ctx, c.Actor.ID, d)
	notePoolWait(ctx, time.Since(begin))
	if !ok {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		done = func() {}
	} else {
		done = func() { c.e.long.give(c.Actor.ID) }
	}
	if !guardLongReadRecheck.Off() {
		if err := c.Recheck(ctx); err != nil {
			done()
			return nil, err
		}
	}
	c.Now = c.e.cfg.Clock.NowMs()
	if ok {
		c.long, c.longEnd = d, time.Now().Add(d)
	}
	return done, nil
}

// readCtx returns the context one Read of c runs on: the engine's, unless c
// is a long read with more time left than the read limit, whose context
// ends with its time or when its caller leaves.
func (c *ReadCmd) readCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.long == 0 || time.Until(c.longEnd) <= c.e.cfg.ReadTimeout {
		return c.e.readCtx(ctx)
	}
	ctx = withClock(ctx, c.e.cfg.Clock)
	if guardLongReadLeave.Off() {
		ctx = context.WithoutCancel(ctx)
	}
	return context.WithDeadline(ctx, c.longEnd)
}

// left returns err as the caller's own cancellation when c is a long read
// whose caller has left, whatever the driver made of it.
func (c *ReadCmd) left(ctx context.Context, err error) error {
	if c.long == 0 || ctx.Err() == nil || guardLongReadLeave.Off() {
		return err
	}
	if err == nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %v", ctx.Err(), err)
}

// PartAside is Part for what a read reads beside what its caller asked for,
// as the counts of the sections a section's read does not page: on a long
// read it has only the time the read limit would have left it, so the long
// limit goes to what was asked for. One with no time left does not run,
// and, unlike Part, stops no later part.
func (c *ReadCmd) PartAside(ctx context.Context, q store.Queryer, fn func(ctx context.Context, q store.Queryer) error) (bool, error) {
	if c.long == 0 || guardLongReadAside.Off() {
		return c.Part(ctx, q, fn)
	}
	limit := c.e.cfg.ReadTimeout
	end := c.began.Add(limit)
	if !time.Now().Before(end.Add(-limit / 5)) {
		return false, nil
	}
	actx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	return c.Part(actx, q, fn)
}
