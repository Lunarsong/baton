package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/uptrace/bun"

	"baton/spike/internal/canon"
	"baton/spike/internal/guard"
	"baton/spike/internal/store"
)

// The one serialisation rule (design 1.3): every write transaction starts
// with this statement, identical on both engines.
const lockWorkspaceSQL = "UPDATE workspace SET lock_count = lock_count + 1 WHERE id = ? RETURNING event_seq, head_hash"

// Identity writes lock the instance row the same way (appendix A4).
const lockInstanceSQL = "UPDATE instance SET lock_count = lock_count + 1 WHERE id = 1 RETURNING event_seq, head_hash"

// instanceStream is the event stream id of the instance; workspaces start at 1.
const instanceStream int64 = 0

type stream struct {
	id      int64
	seq     int64
	hash    string
	lastNow int64
	loaded  bool // head read under the lock (always, unless the "lock" guard is off)
	dirty   bool
}

// wtx is one write transaction holding the instance and/or workspace locks.
type wtx struct {
	s   *Service
	ctx context.Context // the command's: statements run on it
	// txctx is ctx without its deadline: the transaction begins on it, so
	// neither database/sql nor pgx cancels it on its own, and PostgreSQL's
	// lock statements run on it under a server-side statement_timeout.
	txctx   context.Context
	lockDL  time.Time // the lock budget's deadline; zero when unbounded
	byWrite bool      // lockDL is the write time-out's deadline, which comes first
	op      string
	conn    bun.Conn
	tx      bun.Tx
	release func() // gives back the right to write
	t0      time.Time
	streams map[int64]*stream
	order   []int64
	maxWS   int64
	now     int64
	nowSet  bool
	done    bool
}

// errClass is how execute answers an error that is not a refusal.
type errClass int

const (
	classInternal      errClass = iota // a 500, counted: the soak fails on any
	classBusy                          // 503 busy, retryable: nothing was committed
	classConnLost                      // 503 busy too, counted apart
	classCommitUnknown                 // COMMIT failed: a 500, outcome unknown
)

// classify sorts an error that is not a refusal. timedOut reports that the
// server-side write time-out has passed: then nothing was committed (COMMIT
// never starts after the deadline and is never cancelled once started), so
// whatever the driver returned (context.DeadlineExceeded, an interrupted
// SQLite statement, a connection pgx closed on the deadline, sql.ErrTxDone)
// is a retryable 503.
func classify(err error, timedOut bool) errClass {
	var ce *commitError
	switch {
	case errors.As(err, &ce):
		return classCommitUnknown
	case store.IsBusy(err):
		return classBusy
	case timedOut && !guard.Off("timeout_busy"):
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

// execute runs a write on a context detached from the caller's, so a client
// that disconnects mid-write cannot cancel the transaction, under a
// server-side time-out. It also maps errors: refusals pass through; lock
// waits, the time-out and a connection lost before COMMIT become 503 busy;
// anything else is an internal error and is counted.
func (s *Service) execute(ctx context.Context, op string, fn func(ctx context.Context) error) error {
	wctx := ctx
	if !guard.Off("detach") {
		var cancel context.CancelFunc
		wctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), s.cfg.WriteTimeout)
		defer cancel()
	}
	callerLive := ctx.Err() == nil
	err := fn(wctx)
	if callerLive && ctx.Err() != nil {
		s.Stats.add(func(st *Stats) { st.CancelledMidWrite++ })
	}
	if err == nil {
		return nil
	}
	timedOut := errors.Is(wctx.Err(), context.DeadlineExceeded)
	if p := AsProblem(err); p != nil {
		if p.Code == "busy" {
			s.countBusy(op, timedOut || p.atWriteDeadline, p.waited, p.Detail)
		}
		return p
	}
	switch classify(err, timedOut) {
	case classBusy:
		s.countBusy(op, timedOut, 0, err.Error())
		if timedOut {
			return errBusy(fmt.Sprintf("%s ran over the server's %s write time-out and changed nothing: %v", op, s.cfg.WriteTimeout, err))
		}
		return errBusy(op + ": " + err.Error())
	case classConnLost:
		s.Stats.add(func(st *Stats) { st.Busy++; st.ConnLost++ })
		return errBusy(op + " lost its database connection and changed nothing: " + err.Error())
	case classCommitUnknown:
		s.Stats.add(func(st *Stats) { st.CommitUnknown++ })
	}
	s.Stats.add(func(st *Stats) {
		st.Internal++
		if len(st.InternalErrors) < 50 {
			st.InternalErrors = append(st.InternalErrors, op+": "+err.Error())
		}
	})
	return fmt.Errorf("%s: %w", op, err)
}

// countBusy counts a 503 busy. Appendix B gives busy only when the lock wait
// passed its budget, and the spike adds its server-side write time-out. A
// busy for any other reason, such as SQLite refusing a write at once instead
// of queueing it, is counted as early: the tests and the soak fail on it.
func (s *Service) countBusy(op string, timedOut bool, waited time.Duration, detail string) {
	early := !timedOut && waited < s.cfg.LockTimeout*9/10
	s.Stats.add(func(st *Stats) {
		st.Busy++
		if timedOut { // the write ran into the write time-out, not the lock budget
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
// The whole wait is bounded by one lock budget (design 1.3: 5 s); past it the
// command gets 503 busy. "now" is read after the locks.
func (s *Service) begin(ctx context.Context, op string, instance bool, workspaces ...int64) (*wtx, error) {
	s.hook(s.hooks().BeforeLock, op)
	t0 := time.Now()
	acq := ctx
	var budgetDL time.Time
	if !guard.Off("busy_timeout") {
		var cancel context.CancelFunc
		budgetDL = t0.Add(s.cfg.LockTimeout)
		acq, cancel = context.WithDeadline(ctx, budgetDL)
		defer cancel()
	}
	// byWrite: the write time-out comes before the lock budget, so it is
	// what bounds the lock wait.
	writeDL, hasWriteDL := ctx.Deadline()
	byWrite := hasWriteDL && (budgetDL.IsZero() || writeDL.Before(budgetDL))
	busy := func() error { return lockBusy(op, "the write lock", t0, byWrite) }
	release, err := s.db.AcquireWriter(acq)
	if err != nil {
		if ctx.Err() == nil {
			return nil, busy()
		}
		return nil, err
	}
	conn, err := s.db.W.Conn(acq)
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
	if guard.Off("commit_detach") {
		beginCtx = ctx
	}
	tx, err := conn.BeginTx(beginCtx, nil)
	if err != nil {
		conn.Close()
		release()
		if store.IsBusy(err) {
			return nil, errBusyAfter(time.Since(t0), op+" could not begin: "+err.Error())
		}
		return nil, err
	}
	w := &wtx{s: s, ctx: ctx, txctx: txctx, op: op, conn: conn, tx: tx, release: release, t0: t0, byWrite: byWrite, streams: map[int64]*stream{}}
	w.lockDL, _ = acq.Deadline()
	if instance {
		if err := w.lockInstance(); err != nil {
			w.rollback()
			return nil, err
		}
	}
	ws := append([]int64(nil), workspaces...)
	sort.Slice(ws, func(i, j int) bool { return ws[i] < ws[j] })
	for _, id := range ws {
		if err := w.lockWorkspace(id); err != nil {
			w.rollback()
			return nil, err
		}
	}
	if w.wholeBudget() { // the bound was for the lock statements only
		if err := s.db.SetStatementTimeout(w.txctx, w.tx, 0); err != nil {
			w.rollback()
			return nil, err
		}
	}
	s.Stats.addLockWait(time.Since(t0))
	w.setNow()
	s.hook(s.hooks().AfterLock, op)
	return w, nil
}

// wholeBudget reports whether PostgreSQL's lock statements run under a
// statement_timeout of the remaining lock budget (design 1.3: the 5 s bound
// the whole command's wait). SQLite spends its whole wait in AcquireWriter,
// before the transaction, under the same deadline.
func (w *wtx) wholeBudget() bool {
	return w.s.db.Engine == store.Postgres && !w.lockDL.IsZero() && !guard.Off("whole_budget")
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
// budget. (Before, with the whole_budget guard off: lock_timeout, which
// applies to each lock attempt and could let a queued writer wait about
// twice the budget.)
func (w *wtx) budget() error {
	if w.s.db.Engine != store.Postgres || w.lockDL.IsZero() {
		return nil
	}
	if guard.Off("whole_budget") {
		used := time.Since(w.t0)
		if used < 2*time.Millisecond {
			return nil
		}
		return w.s.db.SetLockBudget(w.ctx, w.tx, w.s.cfg.LockTimeout-used)
	}
	remaining := time.Until(w.lockDL)
	if remaining < time.Millisecond {
		return lockBusy(w.op, "the write lock", w.t0, w.byWrite)
	}
	return w.s.db.SetStatementTimeout(w.txctx, w.tx, remaining)
}

// lockBusy is the busy refusal of a lock wait that began at t0 and ran out.
// byWrite reports that the write time-out, not the lock budget, bounded it.
func lockBusy(op, what string, t0 time.Time, byWrite bool) *Problem {
	waited := time.Since(t0)
	limit := "gave up"
	if byWrite {
		limit = "reached the write time-out"
	}
	p := errBusyAfter(waited, fmt.Sprintf("%s waited %s for %s and %s", op, waited.Round(time.Millisecond), what, limit))
	p.atWriteDeadline = byWrite
	return p
}

func (w *wtx) lockErr(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound(what)
	}
	if store.IsBusy(err) {
		return lockBusy(w.op, "the lock on "+what, w.t0, w.byWrite)
	}
	return err
}

func (w *wtx) lockInstance() error {
	st := &stream{id: instanceStream, loaded: true}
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
	w.streams[instanceStream] = st
	w.order = append(w.order, instanceStream)
	return nil
}

// lockWorkspace takes a workspace lock. Workspaces are locked in ascending id
// order within a transaction, after the instance row, so no two writers can
// deadlock. With the "lock" guard off it only reads the head, unlocked.
func (w *wtx) lockWorkspace(id int64) error {
	if _, ok := w.streams[id]; ok {
		return nil
	}
	if id <= w.maxWS {
		panic(fmt.Sprintf("%s: workspace %d locked after %d", w.op, id, w.maxWS))
	}
	w.maxWS = id
	st := &stream{id: id}
	if !guard.Off("lock") {
		if err := w.budget(); err != nil {
			return err
		}
		if err := w.tx.QueryRowContext(w.lockCtx(), lockWorkspaceSQL, id).Scan(&st.seq, &st.hash); err != nil {
			return w.lockErr(err, fmt.Sprintf("workspace %d", id))
		}
		st.loaded = true
		if err := w.tx.QueryRowContext(w.ctx, "SELECT last_now FROM workspace WHERE id = ?", id).Scan(&st.lastNow); err != nil {
			return w.lockErr(err, fmt.Sprintf("workspace %d", id)) // under the budget, as above
		}
	} else if err := w.tx.QueryRowContext(w.ctx, "SELECT last_now FROM workspace WHERE id = ?", id).Scan(&st.lastNow); err != nil {
		return w.lockErr(err, fmt.Sprintf("workspace %d", id))
	}
	w.streams[id] = st
	w.order = append(w.order, id)
	if w.nowSet && st.lastNow > w.now && !guard.Off("monotonic_now") {
		w.now = st.lastNow
	}
	return nil
}

// setNow reads the wall clock once, after the locks: now is the later of the
// wall clock and every locked stream's previous now, so event times never run
// backwards and never precede the newest event.
func (w *wtx) setNow() {
	now := w.s.cfg.Clock.NowMs()
	if !guard.Off("monotonic_now") {
		for _, st := range w.streams {
			if st.lastNow > now {
				now = st.lastNow
			}
		}
	}
	w.now, w.nowSet = now, true
}

// EventIn is one event to append.
type EventIn struct {
	Actor          Actor
	Type           string
	ObjectType     string
	ObjectID       string
	VersionAfter   int64
	TicketIDs      []string
	Payload        map[string]any
	IdempotencyKey string
	// LintRulesetVersion is the rule set the event's text passed; 0 in the
	// spike, which has no lint.
	LintRulesetVersion int64
}

// appendEvent appends an event to a locked stream: the next sequence number,
// the canonical payload and its hash, and the chain hash over the metadata
// and the previous hash.
func (w *wtx) appendEvent(ws int64, in EventIn) (int64, error) {
	st, ok := w.streams[ws]
	if !ok {
		panic(fmt.Sprintf("%s: append to unlocked stream %d", w.op, ws))
	}
	if !st.loaded { // only with the "lock" guard off: read the head as late as possible
		if err := w.tx.QueryRowContext(w.ctx, "SELECT event_seq, head_hash FROM workspace WHERE id = ?", ws).Scan(&st.seq, &st.hash); err != nil {
			return 0, err
		}
		st.loaded = true
	}
	tickets := in.TicketIDs
	if tickets == nil {
		tickets = []string{}
	}
	payload, err := canon.Marshal(in.Payload)
	if err != nil {
		return 0, err
	}
	ticketJSON := canon.MustMarshal(tickets)
	e := Event{
		WS: ws, Seq: st.seq + 1, At: w.now,
		ActorPrincipal: in.Actor.PrincipalID, ActorKind: in.Actor.Kind, ActorCredential: in.Actor.Credential,
		ActorMachine: in.Actor.MachineID, ActorSession: in.Actor.SessionID,
		Type: in.Type, ObjectType: in.ObjectType, ObjectID: in.ObjectID, VersionAfter: in.VersionAfter,
		TicketIDs: string(ticketJSON), Payload: string(payload), PayloadHash: canon.SHA256(payload),
		PrevHash: st.hash, IdempotencyKey: in.IdempotencyKey, LintRulesetVersion: in.LintRulesetVersion,
	}
	e.Hash = chainHash(&e)
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO event (workspace_id, seq, at, actor_principal, actor_kind, actor_credential,
		actor_machine, actor_session, type, object_type, object_id, version_after, ticket_ids, payload, payload_hash,
		prev_hash, hash, idempotency_key, lint_ruleset_version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.WS, e.Seq, e.At, e.ActorPrincipal, e.ActorKind, e.ActorCredential, e.ActorMachine, e.ActorSession,
		e.Type, e.ObjectType, e.ObjectID, e.VersionAfter, e.TicketIDs, e.Payload, e.PayloadHash, e.PrevHash, e.Hash, e.IdempotencyKey,
		e.LintRulesetVersion)
	if err != nil {
		return 0, err
	}
	st.seq, st.hash, st.dirty = e.Seq, e.Hash, true
	return e.Seq, nil
}

// commit writes each stream's head and now, commits, then advances the feed.
// COMMIT never starts after the command's deadline, and once started it is
// not cancelled. If COMMIT fails, the outcome is unknown: the heads are read
// again so long-polls see a commit that did happen. On any error before
// COMMIT it rolls back, so the transaction never outlives it, whatever the
// caller does: a transaction left open would hold the write lock (the SQLite
// gate and connection, or the PostgreSQL row) for good.
func (w *wtx) commit() error {
	w.s.hook(w.s.hooks().BeforeCommit, w.op)
	for _, id := range w.order {
		st := w.streams[id]
		table, key := "workspace", id
		if id == instanceStream {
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
	if !guard.Off("commit_detach") {
		if err := w.ctx.Err(); err != nil {
			w.rollback()
			return err
		}
	}
	w.s.hook(w.s.hooks().AtCommit, w.op)
	err := w.tx.Commit()
	w.done = true
	w.conn.Close()
	w.release()
	if err != nil {
		if errors.Is(err, sql.ErrTxDone) {
			return err // never sent: database/sql had rolled it back (only with the commit_detach guard off)
		}
		w.s.refreshFeed(w.order)
		return &commitError{err}
	}
	w.s.Stats.add(func(st *Stats) { st.Commits++ })
	w.s.hook(w.s.hooks().BeforeAdvance, w.op)
	for _, id := range w.order {
		if st := w.streams[id]; st.dirty {
			w.s.feed.Advance(id, st.seq)
		}
	}
	return nil
}

// refreshFeed reads the heads of streams a failed COMMIT may have advanced.
func (s *Service) refreshFeed(ids []int64) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	for _, id := range ids {
		table, key := "workspace", id
		if id == instanceStream {
			table, key = "instance", 1
		}
		var seq int64
		if s.db.R.QueryRowContext(ctx, "SELECT event_seq FROM "+table+" WHERE id = ?", key).Scan(&seq) == nil {
			s.feed.Advance(id, seq)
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

// rowsAffected returns how many rows an UPDATE changed.
func rowsAffected(res sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
