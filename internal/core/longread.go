package core

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	guardLongRead = guard.Declare("read_long",
		"a read that asks for more than the read limit is stopped at it, however long it asked for")
	guardLongReadOne = guard.Declare("read_long_one",
		"one caller's long reads of one operation run side by side, taking no turns")
	guardLongReadHalf = guard.Declare("read_long_half",
		"long reads may hold every connection of the read pool at once")
	guardLongReadLeave = guard.Declare("read_long_leave",
		"a long read runs to its end after its caller has left")
	guardLongReadAside = guard.Declare("read_long_aside",
		"a long read of one section reads the other sections' counts on the long limit too")
	guardLongReadRecheck = guard.Declare("read_long_recheck",
		"a long read that waited its turn reads for a credential that ended meanwhile")
	guardLongReadStop = guard.Declare("read_long_stop",
		"a server that stops waits for its long reads, past the time its shutdown gives them")
)

// A long read is one that asks for more than the read limit (the
// Baton-Read-Limit header; CredentialInput.ReadLimit): a page's quiet
// retry of a read the server stopped at its limit, which on a busy
// computer arrives late instead of never. It costs what the read limit
// protects, a reader connection for a long time, so:
//
//   - only a caller who is signed in gets one, for Config.LongRead at most,
//     and never less than the read limit;
//   - a caller has one of each operation at a time, so two tabs of a slow
//     page take turns and a quick page beside them does not wait for them;
//     all callers together have half the read pool, so the other half (4 of
//     8) stays free for every other read;
//   - the next one waits its turn, first come, first served, holding no
//     connection, for as long as it asked; when its turn comes it has its
//     whole time, and when no turn comes it runs on the read limit;
//   - it ends when its caller leaves, as no other read does (G16): on
//     SQLite its statement is interrupted; on PostgreSQL pgx cancels the
//     statement and closes the connection, which costs one reconnection
//     and saves up to half a minute of work for no one;
//   - it ends when the server stops, busy: a shutdown waits 5 s for the
//     requests in flight, which any other read fits.

// longReads gives long reads their turns.
type longReads struct {
	mu      sync.Mutex
	most    int             // how many run at once
	running map[string]int  // each caller's of each operation, by turnOf
	n       int             // all of them
	waiting []*longReadTurn // in the order they came
	stopped context.Context // ends when the server stops
}

type longReadTurn struct {
	who  string        // turnOf
	come chan struct{} // closed when its turn comes
}

// turnOf names whose turn c takes: its caller's, for its operation.
func turnOf(c *ReadCmd) string { return c.Actor.ID + " " + c.Spec.Name }

// newLongReads shares half of st's read pool, at least one connection,
// among the long reads, until serving ends.
func newLongReads(serving context.Context, st *store.Store) *longReads {
	most := 1
	if st != nil && st.R != nil {
		most = max(most, st.R.Raw().Stats().MaxOpenConnections/2)
	}
	return &longReads{most: most, running: map[string]int{}, stopped: serving}
}

// stopping refuses a long read once the server stops.
func (l *longReads) stopping() error {
	if l.stopped.Err() == nil || guardLongReadStop.Off() {
		return nil
	}
	return problem.Busy(stopping)
}

const stopping = "The server is stopping; nothing was changed."

// take waits for who's turn, for as long as wait or until ctx or the
// server ends, and reports whether it came. A turn taken is given back with give.
func (l *longReads) take(ctx context.Context, who string, wait time.Duration) bool {
	return l.await(ctx, l.join(who), wait)
}

// join puts who in the queue; the turn may have come when it returns.
func (l *longReads) join(who string) *longReadTurn {
	t := &longReadTurn{who: who, come: make(chan struct{})}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waiting = append(l.waiting, t)
	l.next()
	return t
}

// await is take for a turn already joined.
func (l *longReads) await(ctx context.Context, t *longReadTurn, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-t.come:
		return true
	case <-ctx.Done():
	case <-l.stopped.Done():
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
	l.drop(t.who)
	return false
}

// give ends who's turn.
func (l *longReads) give(who string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drop(who)
}

func (l *longReads) drop(who string) {
	l.n--
	if l.running[who]--; l.running[who] <= 0 {
		delete(l.running, who)
	}
	l.next()
}

// next gives each waiting read its turn, in order, while there is room; a
// caller with one of the operation running is passed over, so its reads hold
// up nobody else's, nor its own of another operation.
func (l *longReads) next() {
	l.waiting = slices.DeleteFunc(l.waiting, func(t *longReadTurn) bool {
		if l.n >= l.most && !guardLongReadHalf.Off() || l.running[t.who] > 0 && !guardLongReadOne.Off() {
			return false
		}
		l.n++
		l.running[t.who]++
		close(t.come)
		return true
	})
}

// Turns gives an operation's reads their turns as the long reads', in a
// queue of its own: so many at once on a server and one of each caller; the
// next one waits, holding no connection, and one whose caller has a turn is
// passed over, so nobody's many reads keep the others waiting.
type Turns struct{ long longReads }

// NewTurns is a queue that lets most reads run at once.
func NewTurns(most int) *Turns {
	return &Turns{longReads{most: most, running: map[string]int{}, stopped: context.Background()}}
}

// TakeTurn waits for who's turn in t until ctx ends, which gives ctx's
// error, or the server stops; done gives the turn back. After a wait, which
// the request's note counts, a caller whose credential ended is refused.
func (c *ReadCmd) TakeTurn(ctx context.Context, t *Turns, who string) (done func(), err error) {
	turn := t.long.join(who)
	done = func() { t.long.give(who) }
	select {
	case <-turn.come:
		return done, nil
	default:
	}
	begin := time.Now()
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(c.e.long.stopped, cancel)()
	ok := t.long.await(wctx, turn, math.MaxInt64)
	notePoolWait(ctx, time.Since(begin))
	switch {
	case ok:
	case ctx.Err() != nil:
		return nil, ctx.Err()
	default:
		return nil, problem.Busy(stopping)
	}
	if err := c.Recheck(ctx); err != nil {
		done()
		return nil, err
	}
	return done, nil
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
	ok := c.e.long.take(ctx, turnOf(c), d)
	notePoolWait(ctx, time.Since(begin))
	if !ok {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := c.e.long.stopping(); err != nil {
			return nil, err
		}
		done = func() {}
	} else {
		done = func() { c.e.long.give(turnOf(c)) }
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
// ends with its time, when its caller leaves or when the server stops.
func (c *ReadCmd) readCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.long == 0 || time.Until(c.longEnd) <= c.e.cfg.ReadTimeout {
		return c.e.readCtx(ctx)
	}
	ctx = withClock(ctx, c.e.cfg.Clock)
	if guardLongReadLeave.Off() {
		ctx = context.WithoutCancel(ctx)
	}
	rctx, cancel := context.WithDeadline(ctx, c.longEnd)
	if guardLongReadStop.Off() {
		return rctx, cancel
	}
	stop := context.AfterFunc(c.e.long.stopped, cancel)
	return rctx, func() { stop(); cancel() }
}

// left returns err as the caller's own cancellation when c is a long read
// whose caller has left, and as busy when the server's stop ended it,
// whatever the driver made of either.
func (c *ReadCmd) left(ctx context.Context, err error) error {
	if c.long == 0 {
		return err
	}
	if ctx.Err() == nil || guardLongReadLeave.Off() {
		if stop := c.e.long.stopping(); stop != nil && err != nil && problem.As(err) == nil {
			return stop
		}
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
