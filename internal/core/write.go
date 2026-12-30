package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

var (
	guardLock         = guard.Declare("lock", "skip the lock statement; read the stream's head lazily at append")
	guardDetach       = guard.Declare("detach", "run the write transaction on the caller's context")
	guardCommitDetach = guard.Declare("commit_detach", "the transaction begins on the deadline's context, so the write time-out can cancel COMMIT")
	guardTimeoutBusy  = guard.Declare("timeout_busy", "after the write time-out, only context.DeadlineExceeded maps to 503 busy")
	guardMonotonicNow = guard.Declare("monotonic_now", "now is the wall clock alone")
	guardAfterBody    = guard.Declare("write_limit_after_body", "a write's time-out runs while its request's body still arrives, so an upload slower than it is always refused as busy")
	guardWholeBudget  = guard.Declare("whole_budget", "PostgreSQL bounds each lock attempt (lock_timeout), not the lock statement's whole wait")
)

// The one serialisation rule (design 1.3): every write transaction starts
// with this statement, identical on both engines.
const lockWorkspaceSQL = "UPDATE workspace SET lock_count = lock_count + 1 WHERE id = ? RETURNING event_seq, head_hash"

// Identity writes lock the instance row the same way (appendix A4).
const lockInstanceSQL = "UPDATE instance SET lock_count = lock_count + 1 WHERE id = 1 RETURNING event_seq, head_hash"

type stream struct {
	id      int64
	seq     int64
	hash    string
	lastNow int64
	loaded  bool // head read under the lock (always, unless the lock guard is off)
	dirty   bool
}

// wtx is one write transaction holding the instance and/or workspace locks.
type wtx struct {
	e   *Engine
	ctx context.Context // the command's: statements run on it
	// txctx is ctx without its deadline: the transaction begins on it, so
	// neither database/sql nor pgx cancels it on its own, and PostgreSQL's
	// lock statements run on it under a server-side statement_timeout.
	txctx   context.Context
	lockDL  time.Time // the lock budget's deadline; zero when unbounded
	byWrite bool      // lockDL is the write time-out's deadline, which comes first
	op      string
	conn    *store.Conn
	tx      *store.Tx
	release func() // gives back the right to write
	t0      time.Time
	streams map[int64]*stream
	order   []int64
	maxWS   int64
	now     int64
	nowSet  bool
	done    bool
	// labels caches, per workspace, the role labels a human actor held
	// there when the command's events were recorded (I4).
	labels map[int64][]string
	// lintVersions caches, per workspace, the ruleset version its events
	// record.
	lintVersions map[int64]int64
}

// busyErr is a 503 busy with how long its command waited for the lock, so
// that the busy can be told apart from one given before the budget ran out.
type busyErr struct {
	p *problem.Problem
	// waited is the command's wait for the write lock.
	waited time.Duration
	// atWriteDeadline marks a lock wait cut short by the write time-out,
	// which came before the lock budget. PostgreSQL's statement_timeout,
	// whole milliseconds rounded down, can end it just before the Go
	// deadline passes.
	atWriteDeadline bool
}

func (b *busyErr) Error() string { return b.p.Error() }
func (b *busyErr) Unwrap() error { return b.p }

func busyAfter(waited time.Duration, detail string) *busyErr {
	return &busyErr{p: problem.Busy(detail), waited: waited}
}

// lockBusy is the busy refusal of a lock wait that began at t0 and ran out.
// byWrite reports that the write time-out, not the lock budget, bounded it.
func lockBusy(op, what string, t0 time.Time, byWrite bool) *busyErr {
	waited := time.Since(t0)
	limit := "gave up"
	if byWrite {
		limit = "reached the write time-out"
	}
	b := busyAfter(waited, fmt.Sprintf("%s waited %s for %s and %s", op, waited.Round(time.Millisecond), what, limit))
	b.atWriteDeadline = byWrite
	return b
}

// errClass is how a write answers an error that is not a refusal.
type errClass int

const (
	classInternal      errClass = iota // a 500, counted: the tests and the soak fail on any
	classBusy                          // 503 busy, retryable: nothing was committed
	classConnLost                      // 503 busy too, counted apart
	classCommitUnknown                 // COMMIT failed: 500 outcome_unknown
)

// classify sorts an error that is not a refusal. timedOut reports that the
// write time-out has passed: then nothing was committed (COMMIT never starts
// after the deadline and is never cancelled once started), so whatever the
// driver returned (context.DeadlineExceeded, an interrupted SQLite
// statement, a connection pgx closed on the deadline, sql.ErrTxDone) is a
// retryable 503.
func classify(err error, timedOut bool) errClass {
	var ce *commitError
	switch {
	case errors.As(err, &ce):
		return classCommitUnknown
	case store.IsBusy(err):
		return classBusy
	case timedOut && !guardTimeoutBusy.Off():
		return classBusy
	case timedOut && errors.Is(err, context.DeadlineExceeded): // the guard's old rule
		return classBusy
	case store.IsConnLost(err):
		return classConnLost
	}
	return classInternal
}

// commitError is a failed COMMIT: whether the transaction committed is
// unknown (a lost connection while the server committed, for example).
type commitError struct{ err error }

func (e *commitError) Error() string { return "commit outcome unknown: " + e.err.Error() }
func (e *commitError) Unwrap() error { return e.err }

// runWrite runs a write on a context detached from the caller's, so a client
// that disconnects mid-write cannot cancel the transaction, under the
// server-side write time-out. It maps errors: refusals pass through; lock
// waits, the time-out and a connection lost before COMMIT become 503 busy; a
// failed COMMIT is 500 outcome_unknown; anything else is 500 internal and is
// counted. keyed reports whether the request carried an idempotency key,
// which makes outcome_unknown retryable (ruling R6). afresh starts the
// time-out again (Pre.Received): it ends the context fn had and returns the
// one fn uses from there on.
func (e *Engine) runWrite(ctx context.Context, op string, keyed func() bool, fn func(ctx context.Context, afresh func() context.Context) error) error {
	wctx := ctx
	limit := e.cfg.WriteTimeout
	if h := e.hooks().WriteTimeout; h != nil {
		if d := h(op); d != 0 {
			limit = d
		}
	}
	cancel := func() {}
	defer func() { cancel() }()
	afresh := func() context.Context {
		if !guardDetach.Off() {
			cancel()
			wctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), limit)
		}
		return wctx
	}
	callerLive := ctx.Err() == nil
	err := fn(afresh(), afresh)
	if callerLive && ctx.Err() != nil {
		e.Stats.add(func(st *Stats) { st.CancelledMidWrite++ })
	}
	if err == nil {
		return nil
	}
	timedOut := errors.Is(wctx.Err(), context.DeadlineExceeded)
	var be *busyErr
	if errors.As(err, &be) {
		e.countBusy(op, timedOut || be.atWriteDeadline, be.waited, be.p.Detail)
		return be.p
	}
	// A refusal passes through, but for one carrying an internal problem
	// that classify makes busy: a Rules phase, which cannot return an
	// error, keeps a failed statement's error as an internal violation's
	// text, which hides the deadline in it, beside any rule it found
	// broken. After the write time-out nothing was committed and the rules
	// did not finish, so the refusal may be incomplete: it answers busy as
	// any error then does (R289 S1), and the internal text, which the
	// answer drops, is logged and sampled (S2).
	if p := problem.As(err); p != nil {
		text, internal := internalText(p)
		if !internal || classify(err, timedOut) != classBusy {
			if p.Code == problem.CodeBusy {
				e.countBusy(op, timedOut, 0, p.Detail)
			}
			return p
		}
		e.log().Warn("an internal problem past the write time-out answered 503 busy", "op", op, "detail", text)
		e.Stats.add(func(st *Stats) {
			if len(st.BusyInternal) < busyInternalSample {
				st.BusyInternal = append(st.BusyInternal, op+": "+text)
			}
		})
	}
	switch classify(err, timedOut) {
	case classBusy:
		e.countBusy(op, timedOut, 0, err.Error())
		if timedOut {
			return problem.Busy(fmt.Sprintf("%s ran over the server's %s write time-out and changed nothing.", op, limit))
		}
		return problem.Busy(op + " waited too long for the database and changed nothing.")
	case classConnLost:
		e.Stats.add(func(st *Stats) { st.Busy++; st.ConnLost++ })
		return problem.Busy(op + " lost its database connection and changed nothing.")
	case classCommitUnknown:
		e.Stats.add(func(st *Stats) { st.CommitUnknown++ })
		e.recordInternal(op + ": " + err.Error())
		return problem.OutcomeUnknown(op, keyed())
	}
	e.recordInternal(op + ": " + err.Error())
	return problem.Internal(op + " failed inside the server; nothing is known to have changed.").MarkCounted()
}

// busyInternalSample bounds Stats.BusyInternal.
const busyInternalSample = 5

// internalText reports whether p carries an internal problem, as its code
// or as a violation merged beside a refusal, and that problem's text.
func internalText(p *problem.Problem) (string, bool) {
	var parts []string
	internal := p.Code == problem.CodeInternal
	if internal {
		parts = append(parts, p.Detail)
	}
	for _, v := range p.Violations {
		if v.Code != problem.CodeInternal {
			continue
		}
		internal = true
		if !slices.Contains(parts, v.Detail) {
			parts = append(parts, v.Detail)
		}
	}
	return strings.Join(parts, "; "), internal
}

func (e *Engine) recordInternal(msg string) {
	e.Stats.add(func(st *Stats) {
		st.Internal++
		if len(st.InternalErrors) < 50 {
			st.InternalErrors = append(st.InternalErrors, msg)
		}
	})
}

// countBusy counts a 503 busy. Appendix B gives busy only when the lock wait
// passed its budget or the write time-out stopped the command. A busy for
// any other reason, such as SQLite refusing a write at once instead of
// queueing it, is counted as early: the tests and the soak fail on it.
func (e *Engine) countBusy(op string, timedOut bool, waited time.Duration, detail string) {
	early := !timedOut && waited < e.cfg.LockTimeout*9/10
	e.Stats.add(func(st *Stats) {
		st.Busy++
		if timedOut {
			st.TimedOut++
		}
		if early {
			st.BusyEarly++
			if len(st.BusyEarlyErrors) < 20 {
				st.BusyEarlyErrors = append(st.BusyEarlyErrors, fmt.Sprintf("%s after %s: %s", op, waited.Round(time.Millisecond), detail))
			}
		}
	})
}

// begin starts a write. It waits for the right to write (SQLite: the FIFO
// gate in front of the one writer connection), begins the transaction (SQLite:
// BEGIN IMMEDIATE; PostgreSQL: READ COMMITTED), then runs the lock statement
// on the instance row if asked and on each workspace in ascending id order.
// One lock budget bounds the whole wait, less the time a clear of the
// database file took of it; past it the command gets 503 busy.
// now is read after the locks.
func (e *Engine) begin(ctx context.Context, op string, instance bool, workspaces ...int64) (*wtx, error) {
	e.hook(e.hooks().BeforeLock, op)
	t0 := time.Now()
	var budgetDL time.Time
	if !store.BusyTimeout.Off() {
		budgetDL = t0.Add(e.cfg.LockTimeout)
	}
	// byWrite: the write time-out comes before the lock budget, so it is
	// what bounds the lock wait.
	writeDL, hasWriteDL := ctx.Deadline()
	byWrite := hasWriteDL && (budgetDL.IsZero() || writeDL.Before(budgetDL))
	busy := func() error { return lockBusy(op, "the write lock", t0, byWrite) }
	acq := ctx
	var release func()
	var err error
	if budgetDL.IsZero() {
		release, err = e.st.AcquireWriter(ctx)
	} else {
		// The time in which the database file is cleared after a redaction
		// (store.Clear) is outside the budget: a write that would have been
		// served a moment later is served then, and not refused.
		var cleared time.Duration
		release, cleared, err = e.st.AcquireWriterWithin(ctx, e.cfg.LockTimeout)
		var cancel context.CancelFunc
		budgetDL = budgetDL.Add(cleared)
		acq, cancel = context.WithDeadline(ctx, budgetDL)
		defer cancel()
	}
	if err != nil {
		if ctx.Err() == nil {
			return nil, busy()
		}
		return nil, err
	}
	conn, err := e.st.W.Conn(acq)
	if err != nil {
		release()
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, busy()
		}
		return nil, err
	}
	// The transaction begins without the command's deadline: database/sql
	// would otherwise roll it back on its own when the deadline passes (even
	// between commit's checks), and pgx's Commit would be cancelled
	// mid-flight, after which the server may have committed.
	txctx := context.WithoutCancel(ctx)
	beginCtx := txctx
	if guardCommitDetach.Off() {
		beginCtx = ctx
	}
	tx, err := conn.BeginTx(beginCtx, nil)
	if err != nil {
		conn.Close()
		release()
		if store.IsBusy(err) {
			return nil, busyAfter(time.Since(t0), op+" could not begin: "+err.Error())
		}
		return nil, err
	}
	w := &wtx{e: e, ctx: ctx, txctx: txctx, op: op, conn: conn, tx: tx, release: release, t0: t0, byWrite: byWrite, streams: map[int64]*stream{}}
	w.lockDL, _ = acq.Deadline()
	if instance {
		if err := w.lockInstance(); err != nil {
			w.rollback()
			return nil, err
		}
	}
	if err := w.lockWorkspaces(workspaces); err != nil {
		w.rollback()
		return nil, err
	}
	e.Stats.addLockWait(time.Since(t0))
	w.setNow()
	e.hook(e.hooks().AfterLock, op)
	return w, nil
}

// lockWorkspaces locks workspaces in ascending id order, after any already
// locked, within the lock budget. Locking a lower id than one already held
// would break the lock order (instance row, then workspaces ascending), which
// prevents deadlocks; it is refused as a bug.
func (w *wtx) lockWorkspaces(ids []int64) error {
	ws := append([]int64(nil), ids...)
	sort.Slice(ws, func(i, j int) bool { return ws[i] < ws[j] })
	var todo []int64
	for _, id := range ws {
		if _, ok := w.streams[id]; ok {
			continue
		}
		if id <= 0 {
			return fmt.Errorf("%s: workspace id %d cannot be locked", w.op, id)
		}
		if id <= w.maxWS {
			return fmt.Errorf("%s: lock order broken: workspace %d after %d", w.op, id, w.maxWS)
		}
		todo = append(todo, id)
	}
	if len(todo) == 0 {
		return nil
	}
	for _, id := range todo {
		if err := w.lockWorkspace(id); err != nil {
			return err
		}
	}
	if w.wholeBudget() { // the bound was for the lock statements only
		if err := w.e.st.SetStatementTimeout(w.txctx, w.tx, 0); err != nil {
			return err
		}
	}
	return nil
}

// wholeBudget reports whether PostgreSQL's lock statements run under a
// statement_timeout of the remaining lock budget (design 1.3). SQLite spends
// its whole wait in AcquireWriter, before the transaction, under the same
// deadline.
func (w *wtx) wholeBudget() bool {
	return w.e.st.Engine == store.Postgres && !w.lockDL.IsZero() && !guardWholeBudget.Off()
}

// lockCtx is the context a lock statement runs on. On PostgreSQL under the
// whole budget it is txctx: the server's statement_timeout ends the wait
// cleanly, rather than a Go deadline making pgx close the connection.
func (w *wtx) lockCtx() context.Context {
	if w.wholeBudget() {
		return w.txctx
	}
	return w.ctx
}

// budget bounds the next lock statement by what is left of the lock budget.
// PostgreSQL waits inside the transaction: the statement as a whole, however
// many waiters queue ahead of it, gets statement_timeout set to the remaining
// budget. (With the whole_budget guard off: lock_timeout, which applies to
// each lock attempt and lets a queued writer wait about twice the budget.)
func (w *wtx) budget() error {
	if w.e.st.Engine != store.Postgres || w.lockDL.IsZero() {
		return nil
	}
	if guardWholeBudget.Off() {
		used := time.Since(w.t0)
		if used < 2*time.Millisecond {
			return nil
		}
		return w.e.st.SetLockTimeout(w.ctx, w.tx, w.e.cfg.LockTimeout-used)
	}
	remaining := time.Until(w.lockDL)
	if remaining < time.Millisecond {
		return lockBusy(w.op, "the write lock", w.t0, w.byWrite)
	}
	return w.e.st.SetStatementTimeout(w.txctx, w.tx, remaining)
}

func (w *wtx) lockErr(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return problem.NotFound(what)
	}
	if store.IsBusy(err) {
		return lockBusy(w.op, "the lock on "+what, w.t0, w.byWrite)
	}
	return err
}

func (w *wtx) lockInstance() error {
	st := &stream{id: store.InstanceStream, loaded: true}
	if err := w.budget(); err != nil {
		return err
	}
	if err := w.tx.QueryRowContext(w.lockCtx(), lockInstanceSQL).Scan(&st.seq, &st.hash); err != nil {
		return w.lockErr(err, "the instance")
	}
	// Still under the lock budget's statement_timeout on PostgreSQL: a
	// time-out here is the budget running out, as in the lock statement.
	if err := w.tx.QueryRowContext(w.ctx, "SELECT last_now FROM instance WHERE id = 1").Scan(&st.lastNow); err != nil {
		return w.lockErr(err, "the instance")
	}
	w.streams[store.InstanceStream] = st
	w.order = append(w.order, store.InstanceStream)
	if w.wholeBudget() && len(w.order) == 1 {
		// Workspaces may follow; lockWorkspaces removes the bound after
		// the last. With none to follow it is removed here.
		if err := w.e.st.SetStatementTimeout(w.txctx, w.tx, 0); err != nil {
			return err
		}
	}
	return nil
}

// lockWorkspace takes a workspace lock. With the lock guard off it only
// reads the stream's last time, unlocked, and the head lazily at append.
func (w *wtx) lockWorkspace(id int64) error {
	w.maxWS = id
	st := &stream{id: id}
	if !guardLock.Off() {
		if err := w.budget(); err != nil {
			return err
		}
		if err := w.tx.QueryRowContext(w.lockCtx(), lockWorkspaceSQL, id).Scan(&st.seq, &st.hash); err != nil {
			return w.lockErr(err, fmt.Sprintf("workspace %d", id))
		}
		st.loaded = true
	}
	if err := w.tx.QueryRowContext(w.ctx, "SELECT last_now FROM workspace WHERE id = ?", id).Scan(&st.lastNow); err != nil {
		return w.lockErr(err, fmt.Sprintf("workspace %d", id)) // under the budget, as above
	}
	w.streams[id] = st
	w.order = append(w.order, id)
	if w.nowSet && st.lastNow > w.now && !guardMonotonicNow.Off() {
		w.now = st.lastNow
	}
	return nil
}

// setNow reads the wall clock once, after the locks: now is the later of the
// wall clock and every locked stream's previous now, so event times never
// run backwards and never precede the newest event.
func (w *wtx) setNow() {
	now := w.e.cfg.Clock.NowMs()
	if !guardMonotonicNow.Off() {
		for _, st := range w.streams {
			if st.lastNow > now {
				now = st.lastNow
			}
		}
	}
	w.now, w.nowSet = now, true
}

// commit writes each stream's head and now, commits, then advances the
// watermark. COMMIT never starts after the command's deadline, and once
// started it is not cancelled. If COMMIT fails, the outcome is unknown: the
// heads are read again so long-polls see a commit that did happen. On any
// error before COMMIT it rolls back, so the transaction never outlives the
// command: one left open would hold the write lock (the SQLite gate and
// connection, or the PostgreSQL row) for good.
func (w *wtx) commit() error {
	w.e.hook(w.e.hooks().BeforeCommit, w.op)
	for _, id := range w.order {
		st := w.streams[id]
		table, key := "workspace", id
		if id == store.InstanceStream {
			table, key = "instance", 1
		}
		var err error
		switch {
		case st.dirty:
			_, err = w.tx.ExecContext(w.ctx, "UPDATE "+table+" SET event_seq = ?, head_hash = ?, last_now = ? WHERE id = ?", st.seq, st.hash, w.now, key)
		case w.now > st.lastNow:
			_, err = w.tx.ExecContext(w.ctx, "UPDATE "+table+" SET last_now = ? WHERE id = ? AND last_now < ?", w.now, key, w.now)
		}
		if err != nil {
			w.rollback()
			return err
		}
	}
	if !guardCommitDetach.Off() {
		if err := w.ctx.Err(); err != nil {
			w.rollback()
			return err
		}
	}
	w.e.hook(w.e.hooks().AtCommit, w.op)
	err := w.tx.Commit()
	w.done = true
	w.conn.Close()
	w.release()
	if err != nil {
		if errors.Is(err, sql.ErrTxDone) {
			return err // never sent: database/sql had rolled it back (only with commit_detach off)
		}
		w.e.refreshHeads(w.order)
		return &commitError{err}
	}
	w.e.Stats.add(func(st *Stats) { st.Commits++ })
	w.e.hook(w.e.hooks().BeforeAdvance, w.op)
	for _, id := range w.order {
		if st := w.streams[id]; st.dirty {
			w.e.hub.Advance(id, st.seq)
		}
	}
	return nil
}

// refreshHeads reads the heads of streams a failed COMMIT may have advanced.
func (e *Engine) refreshHeads(ids []int64) {
	ctx, cancel := context.WithTimeout(context.Background(), e.cfg.ReadTimeout)
	defer cancel()
	for _, id := range ids {
		if seq, _, err := store.StreamHead(ctx, e.st.R, id); err == nil {
			e.hub.Advance(id, seq)
		}
	}
}

func (w *wtx) rollback() {
	if w.done {
		return
	}
	w.done = true
	_ = w.tx.Rollback()
	w.conn.Close()
	w.release()
}
