package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var guardReadDetach = guard.Declare("read_detach", "reads run on the caller's context")

var guardReadTimeOutBusy = guard.Declare("read_time_out_busy",
	"a read whose statement or lock wait runs out of time inside the read limit answers 500 internal")

var guardReadConnLostBusy = guard.Declare("read_conn_lost_busy",
	"a read whose database connection is lost answers 500 internal")

var guardReadSelfLock = guard.Declare("read_self_lock_counted",
	"a read that meets a lock its own connection holds (SQLITE_LOCKED) answers 503 busy, uncounted")

// ReadCmd is one read, as its handler sees it.
type ReadCmd struct {
	Spec  *registry.Spec
	Actor *Actor
	// WS is the workspace the spec's stream names, or -1 when it names
	// none; WSKey is its key.
	WS    int64
	WSKey string
	// Now is the time the read started (UTC milliseconds).
	Now int64
	// Cred is the credential the read was identified by.
	Cred CredentialInput

	e     *Engine
	scope *scope // the spec's workspace as stage 2a found it, for Recheck
	// partial is set when a part of Read's fn ran out (Part).
	partial bool
	// long is a long read's own limit, 0 for any other read, longEnd when
	// it ends, and began when its Read did (longread.go).
	long           time.Duration
	longEnd, began time.Time
}

// Engine returns the engine running the read.
func (c *ReadCmd) Engine() *Engine { return c.e }

// Read runs fn in one short read transaction on the reader pool, detached
// from ctx's cancellation and bounded by the read limit (G16: 5 s): a client
// that leaves never interrupts a query. An ordinary read calls it once; a
// long-poll calls it once per batch and waits between calls, never inside
// one (design 1.3). A long read has its own limit, and ends when its client
// leaves (longread.go).
func (c *ReadCmd) Read(ctx context.Context, fn func(ctx context.Context, q store.Queryer) error) (err error) {
	c.began = time.Now()
	rctx, cancel := c.readCtx(ctx)
	defer cancel()
	defer func() { err = c.left(ctx, pastLimit(rctx, err, c.long)) }()
	var opts *sql.TxOptions
	if c.e.st.Engine == store.Postgres {
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	// The transaction lives readRollbackSlack past the read limit, and its
	// statements run on rctx: a read that ends past its limit rolls back on
	// a live context. database/sql rolls a transaction back on the context
	// it began on when that context ends, and pgx closes the connection
	// when a rollback fails, as one on an ended context does (BAT-96).
	tctx, tcancel := rollbackCtx(rctx)
	defer tcancel()
	begin := time.Now()
	tx, err := c.e.st.R.BeginTx(tctx, opts)
	notePoolWait(ctx, time.Since(begin))
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c.partial = false
	if err := fn(rctx, tx); err != nil {
		return err
	}
	if c.partial {
		// A part ran out: PostgreSQL has aborted the transaction, whose
		// COMMIT would answer that it rolled back. The read rolls it back
		// and keeps what it read (R290); past the slack, database/sql has
		// rolled it back already (sql.ErrTxDone).
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			return err
		}
		return nil
	}
	if err := rctx.Err(); err != nil {
		return err // past the read limit: the deferred rollback ends it
	}
	return tx.Commit()
}

// readRollbackSlack is how long past the read limit a read's transaction
// may still roll back on a live context (BAT-96). Two seconds is a chosen
// bound, not a measured one: a rollback is one round trip, so two seconds
// covers a slow database, and a read that the database still holds two
// seconds past its limit gives its connection up rather than wait longer.
const readRollbackSlack = 2 * time.Second

// rollbackCtx is the context a read's transaction begins on: rctx's values,
// ending readRollbackSlack after rctx's deadline, or rctx itself when it has
// none.
func rollbackCtx(rctx context.Context) (context.Context, context.CancelFunc) {
	d, ok := rctx.Deadline()
	if !ok {
		return rctx, func() {}
	}
	return context.WithDeadline(context.WithoutCancel(rctx), d.Add(readRollbackSlack))
}

// lateError is an error a read met once its limit had passed. Whatever the
// driver answered then (context.DeadlineExceeded, an interrupted SQLite
// statement, a connection pgx closed, sql.ErrTxDone from a transaction
// database/sql ended), the read ran out of time (R290).
type lateError struct {
	err error
	// long is the limit a long read ran past, 0 for the read limit.
	long time.Duration
}

func (e *lateError) Error() string { return e.err.Error() }
func (e *lateError) Unwrap() error { return e.err }

// pastLimit marks err as late when rctx, a read's own context, has passed
// its deadline.
func pastLimit(rctx context.Context, err error, long time.Duration) error {
	if err != nil && errors.Is(rctx.Err(), context.DeadlineExceeded) {
		return &lateError{err, long}
	}
	return err
}

// guardReadParts is ruling R225's: a read's later parts share what is left
// of the read limit, and one that runs out is left out.
var guardReadParts = guard.Declare("read_parts",
	"a read's later part runs to the read limit, and one that runs out fails the whole read")

// Part runs fn, a later part of a read inside Read's fn, with q its
// transaction, on the read limit's remaining time less a reserve of a fifth
// of the limit (ruling R225). It reports whether fn read: a part with no
// time left does not run, and one that runs out of time is stopped and
// reports false with no error. A long read's reserve is the same fifth of
// the read limit: what follows its last part takes no longer. Once a part runs out, no later part has time
// to run, and Read ends the transaction with a rollback.
//
// A part is stopped without closing its connection. On SQLite its context
// interrupts it, which leaves the transaction open. On PostgreSQL a
// cancelled context makes pgx close the connection, so the server stops the
// part instead: each statement runs under a statement_timeout, local to the
// transaction, that ends by the part's end (pgPart), which aborts the
// transaction and keeps the connection.
func (c *ReadCmd) Part(ctx context.Context, q store.Queryer, fn func(ctx context.Context, q store.Queryer) error) (bool, error) {
	limit := c.e.cfg.ReadTimeout
	end, ok := ctx.Deadline()
	if !ok || guardReadParts.Off() {
		return true, fn(ctx, q)
	}
	end = end.Add(-limit / 5)
	// After a part ran out, even one the server stopped a moment early, no
	// later part reads: PostgreSQL has aborted the transaction.
	if c.partial || !time.Now().Before(end) {
		c.partial = true
		return false, nil
	}
	pctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	var pg *pgPart
	pq := q
	if c.e.st.Engine == store.Postgres {
		pg = &pgPart{q: q, outer: ctx, end: end, slack: limit / 10}
		pq = pg
	}
	err := fn(pctx, pq)
	if err == nil && pg != nil && pg.set != 0 {
		// The statements after the part, COMMIT among them, run without it.
		_, err = q.ExecContext(ctx, "SET LOCAL statement_timeout TO DEFAULT")
	}
	if err == nil || problem.As(err) != nil {
		return true, err
	}
	// The server's own clock may stop a statement a moment before ours
	// reaches the part's end: its cancellation (57014) counts as running out.
	// A lock the part's own connection holds (SQLITE_LOCKED) does not: the
	// read fails, and readErr counts it.
	if pctx.Err() != nil || !time.Now().Before(end) || store.IsBusy(err) && !store.IsSelfLocked(err) {
		c.partial = true
		return false, nil
	}
	return true, err
}

// pgPart runs a part's statements on PostgreSQL (ReadCmd.Part): on the
// read's own context, so the client never cancels one; each under a
// statement_timeout that ends it by the part's end, plus a slack of a tenth
// of the limit, set again only when the one set would let a statement run
// past that; and none at all once the part's end has passed.
type pgPart struct {
	q     store.Queryer
	outer context.Context
	end   time.Time
	slack time.Duration
	set   time.Duration // the statement_timeout set; 0 before the first
}

// done is a context already cancelled: database/sql answers a statement on
// it with the context's error, before it touches the connection.
var done = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

// ctx returns the context a statement runs on: done once the part's end has
// passed, else the read's, with the statement_timeout set first if needed.
func (p *pgPart) ctx(ctx context.Context) (context.Context, error) {
	now := time.Now()
	if ctx.Err() != nil || !now.Before(p.end) {
		return done, nil
	}
	if p.set == 0 || now.Add(p.set).After(p.end.Add(p.slack)) {
		p.set = p.end.Sub(now)
		ms := max((p.set+time.Millisecond-1)/time.Millisecond, 1)
		if _, err := p.q.ExecContext(p.outer, "SELECT set_config('statement_timeout', ?, true)", strconv.FormatInt(int64(ms), 10)); err != nil {
			return p.outer, err
		}
	}
	return p.outer, nil
}

func (p *pgPart) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	c, err := p.ctx(ctx)
	if err != nil {
		return nil, err
	}
	return p.q.ExecContext(c, query, args...)
}

func (p *pgPart) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c, err := p.ctx(ctx)
	if err != nil {
		return nil, err
	}
	return p.q.QueryContext(c, query, args...)
}

// QueryRowContext runs the query even when setting the timeout failed: the
// transaction's state then answers it.
func (p *pgPart) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c, _ := p.ctx(ctx)
	return p.q.QueryRowContext(c, query, args...)
}

// Recheck re-reads the read's credential through the reader pool, so a
// long-poll whose credential has ended closes (A3: within 1 s); then the
// caller's membership of the read's workspace, so a long-poll of a removed
// member closes too, with the 404 a new read would get. It passes the
// identifier a Cmd with Tx nil and Q the reader pool.
func (c *ReadCmd) Recheck(ctx context.Context) error {
	if c.Actor.IsSystem() || c.Actor.Cred == CredNone {
		return nil
	}
	rctx, cancel := c.e.readCtx(ctx)
	defer cancel()
	cmd := &Cmd{Ctx: rctx, Spec: c.Spec, Actor: c.Actor, Now: c.e.cfg.Clock.NowMs(), Q: c.e.st.R, WS: c.WS, WSKey: c.WSKey, Cred: c.Cred, e: c.e, scope: c.scope}
	if c.e.id != nil {
		if err := c.e.id.Recheck(rctx, cmd); err != nil {
			return err
		}
	}
	if guardRoleRecheck.Off() || c.scope == nil || c.WS <= 0 {
		return nil
	}
	m, err := c.e.membershipOf(rctx, cmd.Q, c.WS, c.Actor.ID)
	if err != nil {
		return err
	}
	if !m.ok || !tokenAllows(c.Actor, c.WS) {
		return problem.NotFound(c.scope.missing)
	}
	return nil
}

// readCtx returns the context one short read runs on: detached from the
// caller's, so a client that disconnects mid-read cannot interrupt a query
// (pgx would close the connection and the pool reconnect; modernc can return
// a raw SQLITE_INTERRUPT), under the read limit.
func (e *Engine) readCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx = withClock(ctx, e.cfg.Clock)
	if guardReadDetach.Off() {
		return ctx, func() {}
	}
	return context.WithTimeout(context.WithoutCancel(ctx), e.cfg.ReadTimeout)
}

// read runs stages 1, 2 and 2a, detached from the caller under the read
// limit, then the handler, which waits on the caller's context and reads
// detached from it.
func (e *Engine) read(ctx context.Context, spec *registry.Spec, b *registry.Binding, shape *registry.Shape,
	cred CredentialInput, given *Actor, in any, at *attempt) (*Reply, error) {
	rctx, cancel := e.readCtx(ctx)
	a, err := e.identify(rctx, spec, shape, cred, given, in, at)
	at.actor = a
	if err == nil {
		err = e.validate(spec, shape, a, in)
	}
	var sc *scope
	if err == nil {
		sc, err = e.preauthorize(rctx, e.st.R, spec, shape, a, in, at)
	}
	err = pastLimit(rctx, err, 0)
	cancel()
	if err != nil {
		return nil, e.readErr(spec.Name, ctx, a, err)
	}
	ws := sc.ws
	if spec.Stream.Kind == registry.StreamInstance || ws == 0 {
		ws = -1 // a read names a workspace, or none
	}
	c := &ReadCmd{Spec: spec, Actor: a, WS: ws, WSKey: sc.key, Now: e.cfg.Clock.NowMs(), Cred: cred, e: e, scope: sc}
	if d := e.longLimit(a, cred); d > 0 {
		done, err := c.takeTurn(ctx, d)
		if err != nil {
			return nil, e.readErr(spec.Name, ctx, a, err)
		}
		defer done()
	}
	out, err := b.Handler.(readRunner).run(ctx, c, in)
	if err != nil {
		return nil, e.readErr(spec.Name, ctx, a, err)
	}
	return &Reply{Status: spec.SuccessStatus(), Value: out}, nil
}

// readErr maps a read's error: refusals pass through, as does the caller's
// own cancellation (no one is left to answer); a read that ran past its
// limit, whatever error it met there (lateError), is 503 busy, as a write
// past its time-out is (classify), whose fix is to retry and, for an
// operator (a, when known), names the read limit's setting (rulings R225,
// R290); a statement or lock wait that ran out of time inside the limit
// (store.IsBusy: PostgreSQL's statement_timeout or lock_timeout, SQLite's
// busy time-out on another connection's lock) is 503 busy too, as for a
// write (BAT-171); so is a read whose database connection was lost
// (store.IsConnLost), as a write's before COMMIT is. Both busy answers keep
// the driver's code in the log, at Warn. A lock the read's own connection
// holds (store.IsSelfLocked, SQLITE_LOCKED) is a bug, not a busy host: it
// is 500 internal, counted, as is anything else.
func (e *Engine) readErr(op string, ctx context.Context, a *Actor, err error) error {
	if p := problem.As(err); p != nil {
		return p
	}
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return err
	}
	var late *lateError
	if errors.As(err, &late) || errors.Is(err, context.DeadlineExceeded) {
		code := store.DriverCode(err)
		if code == "" {
			code = "deadline"
		}
		limit, detail := e.cfg.ReadTimeout, " ran past the server's read limit; nothing was changed."
		if late != nil && late.long > 0 {
			limit = late.long
			detail = fmt.Sprintf(" ran past the %d s it asked for; nothing was changed.", int(limit.Round(time.Second)/time.Second))
		}
		e.log().Warn("a read ran past the read limit and answered 503 busy", "op", op, "limit", limit.String(), "code", code, "err", err)
		p := problem.Busy(op + detail)
		p.Fix = "Retry in a moment."
		if a != nil && a.Operator {
			p.Fix = fmt.Sprintf("Retry in a moment. If reads keep running past it, raise the read limit (%d s) with baton serve's --read-timeout.",
				int(e.cfg.ReadTimeout.Round(time.Second)/time.Second))
		}
		return p
	}
	if store.IsBusy(err) && !guardReadTimeOutBusy.Off() {
		if store.IsSelfLocked(err) && !guardReadSelfLock.Off() {
			return e.internal(op, err)
		}
		// The answer drops the driver's error, so the log keeps it.
		e.log().Warn("a read waited too long for the database and answered 503 busy", "op", op, "code", store.DriverCode(err), "err", err)
		p := problem.Busy(op + " waited too long for the database; nothing was changed.")
		p.Fix = "Retry in a moment."
		return p
	}
	if store.IsConnLost(err) && !guardReadConnLostBusy.Off() {
		e.log().Warn("a read lost its database connection and answered 503 busy", "op", op, "code", store.DriverCode(err), "err", err)
		p := problem.Busy(op + " lost its database connection; nothing was changed.")
		p.Fix = "Retry in a moment."
		return p
	}
	return e.internal(op, err)
}
