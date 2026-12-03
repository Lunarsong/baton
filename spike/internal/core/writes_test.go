package core_test

import (
	"database/sql"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/spike/internal/canon"
	"baton/spike/internal/core"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// rawWriter opens a separate connection pool, outside the service, for
// statements the tests run by hand.
func (f *fx) rawWriter() *sql.DB {
	f.t.Helper()
	var db *sql.DB
	var err error
	if f.eng == store.SQLite {
		db, err = sql.Open("sqlite", f.dsn+"?_txlock=immediate&_pragma=busy_timeout(20000)&_pragma=journal_mode(WAL)")
	} else {
		db, err = sql.Open("pgx", f.dsn)
	}
	f.must(err)
	f.t.Cleanup(func() { db.Close() })
	return db
}

// waitForLockWaiter returns once another backend waits on a row lock
// (PostgreSQL), or after a pause (SQLite, where the waiter is in its busy
// handler and cannot be observed).
func (f *fx) waitForLockWaiter() {
	f.t.Helper()
	if f.eng == store.SQLite {
		time.Sleep(300 * time.Millisecond)
		return
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f.count("SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()") > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatal("no backend is waiting on a lock")
}

// The claim the design could not verify from documentation (design, Basis
// table; appendix H3): on PostgreSQL under READ COMMITTED, a writer that waited
// on the workspace row lock then sees the earlier commit, both in the lock
// statement's RETURNING values and in its later statements. The same test
// runs on SQLite (appendix H1, check 05, through the Go driver).
func TestLockWaiterSeesEarlierCommit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		tk := f.ticket()
		held, release := make(chan struct{}), make(chan struct{})
		var armed atomic.Bool
		armed.Store(true)
		f.hooks.BeforeCommit = func(op string) {
			if op == "claim.take" && armed.CompareAndSwap(true, false) {
				close(held)
				<-release
			}
		}
		type claimed struct {
			r   *core.ClaimResult
			err error
		}
		first := make(chan claimed, 1)
		go func() {
			r, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
			first <- claimed{r, err}
		}()
		<-held // the claim's event is appended; its transaction holds the lock, uncommitted

		raw := f.rawWriter()
		type locked struct {
			seq  int64
			hash string
			tx   *sql.Tx
			err  error
		}
		second := make(chan locked, 1)
		go func() {
			tx, err := raw.BeginTx(ctx, nil)
			if err != nil {
				second <- locked{err: err}
				return
			}
			var l locked
			l.tx = tx
			l.err = tx.QueryRowContext(ctx, "UPDATE workspace SET lock_count = lock_count + 1 WHERE id = 1 RETURNING event_seq, head_hash").Scan(&l.seq, &l.hash)
			second <- l
		}()
		f.waitForLockWaiter()
		select {
		case l := <-second:
			t.Fatalf("the second writer did not wait for the lock: %+v", l)
		default:
		}
		close(release)
		c := <-first
		f.must(c.err)
		var l locked
		select {
		case l = <-second:
		case <-time.After(10 * time.Second):
			t.Fatal("the second writer never got the lock")
		}
		f.must(l.err)
		defer l.tx.Rollback()
		var wantHash string
		f.must(f.s.DB().R.QueryRowContext(ctx, "SELECT hash FROM event WHERE workspace_id = 1 AND seq = ?", c.r.EventSeq).Scan(&wantHash))
		if l.seq != c.r.EventSeq || l.hash != wantHash {
			t.Fatalf("waiter's lock statement returned (%d, %.8s); the earlier commit left (%d, %.8s)", l.seq, l.hash, c.r.EventSeq, wantHash)
		}
		var n int
		f.must(l.tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM claim WHERE id = '"+c.r.Claim.ID+"' AND state = 'active'").Scan(&n))
		if n != 1 {
			t.Fatal("the waiter's later statement does not see the earlier commit's claim")
		}
		f.must(l.tx.Rollback())
	})
}

// Lock waits over the budget (5 s by default; 300 ms here) return a
// retryable 503 busy, and the identical request later succeeds.
func TestBusyAfterLockTimeout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.LockTimeout = 300 * time.Millisecond })
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		tk, tk2 := f.ticket(), f.ticket()
		held, release := make(chan struct{}), make(chan struct{})
		var armed atomic.Bool
		armed.Store(true)
		f.hooks.BeforeCommit = func(op string) {
			if op == "claim.take" && armed.CompareAndSwap(true, false) {
				close(held)
				<-release
			}
		}
		done := make(chan error, 1)
		go func() { _, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900); done <- err }()
		<-held
		go func() { time.Sleep(1500 * time.Millisecond); close(release) }()
		t0 := time.Now()
		_, err := f.s.TakeClaim(ctx, a.SessionToken, tk2, 900)
		waited := time.Since(t0)
		p := f.wantCode(err, "busy")
		if p.Status != 503 || !p.Retryable || waited < 250*time.Millisecond || waited > 1200*time.Millisecond {
			t.Fatalf("busy after %s: %+v", waited, p)
		}
		f.must(<-done)
		_, err = f.s.TakeClaim(ctx, a.SessionToken, tk2, 900)
		f.must(err)
	})
}

// The lock budget bounds each command's whole wait (design 1.3), however
// many writers queue ahead of it. Three writers queue, 50 ms apart, behind a
// claim that holds the lock; with a 1 s budget each gets 503 busy after about
// 1 s. On PostgreSQL a per-attempt lock_timeout let the second waiter wait
// first on the tuple lock, then afresh on the holder: about 2 s.
func TestBusyBudgetQueuedWaiters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.LockTimeout = time.Second })
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		tks := []string{f.ticket(), f.ticket(), f.ticket(), f.ticket()}
		held, release := holdAt(&f.hooks.BeforeCommit, "claim.take")
		done := make(chan error, 1)
		go func() { _, err := f.s.TakeClaim(ctx, a.SessionToken, tks[0], 900); done <- err }()
		<-held
		type res struct {
			err    error
			waited time.Duration
		}
		var waiters []chan res
		for i := 1; i <= 3; i++ {
			ch := make(chan res, 1)
			waiters = append(waiters, ch)
			go func() {
				t0 := time.Now()
				_, err := f.s.TakeClaim(ctx, a.SessionToken, tks[i], 900)
				ch <- res{err, time.Since(t0)}
			}()
			time.Sleep(50 * time.Millisecond)
		}
		for i, ch := range waiters {
			r := <-ch
			t.Logf("waiter %d: %q after %s", i+1, code(r.err), r.waited.Round(time.Millisecond))
			if code(r.err) != "busy" || r.waited < 900*time.Millisecond || r.waited > 1300*time.Millisecond {
				t.Errorf("waiter %d: %q after %s; want busy after about 1 s", i+1, code(r.err), r.waited)
			}
		}
		close(release)
		f.must(<-done)
	})
}

// sleepAt makes the first command named op sleep d at a hook.
func sleepAt(hook *func(string), op string, d time.Duration) {
	var armed atomic.Bool
	armed.Store(true)
	*hook = func(o string) {
		if o == op && armed.CompareAndSwap(true, false) {
			time.Sleep(d)
		}
	}
}

// The server-side write time-out (task item 8) never leaves a client told
// "busy" for a write that committed. A write whose deadline passes before
// COMMIT changes nothing and gets 503 busy; its identical retry succeeds. A
// write whose deadline passes while it commits is not cancelled: COMMIT runs
// on a context without the deadline, and the client gets its 200. On
// PostgreSQL a deferred trigger makes COMMIT itself take 500 ms; cancelled
// mid-COMMIT, the server would commit while the client heard 503.
func TestWriteTimeout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.WriteTimeout = 300 * time.Millisecond })
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		tk := f.ticket()
		version := func() int64 {
			v, _, err := f.s.Summary(ctx, tk)
			f.must(err)
			return v
		}
		consistent := func(what string, err error, before int64) {
			t.Helper()
			switch v := version(); {
			case err == nil && v != before+1:
				t.Fatalf("%s: 200 but the summary is at %d", what, v)
			case err != nil && v != before:
				t.Fatalf("%s: %q but the summary moved to %d: the client was told a committed write failed", what, code(err), v)
			}
			if head, seq := f.s.FeedHead(1), int64(f.count("SELECT MAX(seq) FROM event WHERE workspace_id = 1")); head != seq {
				t.Fatalf("%s: feed head %d, stream head %d", what, head, seq)
			}
		}

		// The deadline passes before COMMIT.
		sleepAt(&f.hooks.BeforeCommit, "summary.update", 400*time.Millisecond)
		_, err := summaryUpdate(f, a.SessionToken, tk, 1, "late", "PA-1:summary:late")
		if p := f.wantCode(err, "busy"); !p.Retryable {
			t.Fatalf("not retryable: %+v", p)
		}
		consistent("deadline before COMMIT", err, 1)
		_, err = summaryUpdate(f, a.SessionToken, tk, 1, "late", "PA-1:summary:late")
		f.must(err)
		consistent("the retry", err, 1)

		if eng == store.Postgres { // COMMIT itself is slow: a deferred trigger sleeps in it
			raw := f.rawWriter()
			_, err := raw.ExecContext(ctx, `CREATE FUNCTION slow_commit() RETURNS trigger LANGUAGE plpgsql AS
				'BEGIN PERFORM pg_sleep(0.5); RETURN NULL; END';
				CREATE CONSTRAINT TRIGGER slow_commit AFTER UPDATE ON summary DEFERRABLE INITIALLY DEFERRED
				FOR EACH ROW EXECUTE FUNCTION slow_commit()`)
			f.must(err)
			t0 := time.Now()
			_, err = summaryUpdate(f, a.SessionToken, tk, 2, "slow commit", "")
			t.Logf("a 500 ms COMMIT under a 300 ms time-out: %q after %s", code(err), time.Since(t0).Round(time.Millisecond))
			if err != nil {
				time.Sleep(time.Second) // let a COMMIT the client gave up on land before looking
			}
			consistent("a slow COMMIT", err, 2)
			f.must(err)
			_, err = raw.ExecContext(ctx, "DROP TRIGGER slow_commit ON summary")
			f.must(err)
		}

		// The deadline passes while it commits.
		v := version()
		sleepAt(&f.hooks.AtCommit, "summary.update", 400*time.Millisecond)
		_, err = summaryUpdate(f, a.SessionToken, tk, v, "committing", "")
		f.must(err)
		consistent("deadline during COMMIT", err, v)
	})
}

// "now" is read after the lock and never runs backwards: a writer that waited
// while the clock moved on records the later time, and a clock stepped back
// does not move event times back (design 1.3, G1).
func TestNowAfterLockAndMonotonic(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		tk, tk2 := f.ticket(), f.ticket()
		held, release := make(chan struct{}), make(chan struct{})
		var armed atomic.Bool
		armed.Store(true)
		f.hooks.BeforeCommit = func(op string) {
			if op == "claim.take" && armed.CompareAndSwap(true, false) {
				close(held)
				<-release
			}
		}
		done := make(chan error, 1)
		go func() { _, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900); done <- err }()
		<-held
		second := make(chan *core.ClaimResult, 1)
		go func() {
			r, err := f.s.TakeClaim(ctx, a.SessionToken, tk2, 900)
			if err != nil {
				t.Error(err)
			}
			second <- r
		}()
		time.Sleep(200 * time.Millisecond) // the second claim waits for the lock
		f.clock.Advance(time.Minute)
		movedTo := f.clock.NowMs()
		close(release)
		f.must(<-done)
		r := <-second
		var at int64
		f.must(f.s.DB().R.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = 1 AND seq = ?", r.EventSeq).Scan(&at))
		if at < movedTo {
			t.Fatalf("the waiting writer's event is at %d, before the clock it found after the lock (%d)", at, movedTo)
		}

		// The wall clock steps back ten minutes; event times stay put.
		f.clock.Advance(-10 * time.Minute)
		f.ticket()
		var last, prev int64
		f.must(f.s.DB().R.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = 1 ORDER BY seq DESC LIMIT 1").Scan(&last))
		f.must(f.s.DB().R.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = 1 ORDER BY seq DESC LIMIT 1 OFFSET 1").Scan(&prev))
		if last < prev {
			t.Fatalf("event time ran backwards: %d after %d", last, prev)
		}
	})
}

func summaryUpdate(f *fx, token, ticket string, version int64, status, key string) (*core.Reply, error) {
	return f.s.UpdateSummary(ctx, token, ticket, core.SummaryUpdateIn{ExpectedVersion: &version, Status: status, IdempotencyKey: key})
}

// Optimistic versioning (I10, design 4.3): of two writes from one version,
// the second changes no row and gets 409 version_conflict with the current
// version.
func TestVersionConflict(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.agent("impl-2", "implementer")
		a := f.session(ma, "implementer")
		b := f.session(mb, "implementer")
		for round := 0; round < 50; round++ {
			tk := f.ticket()
			var conflict error
			errs := parallel(
				func() error { _, err := summaryUpdate(f, a.SessionToken, tk, 1, "from a", ""); return err },
				func() error { _, err := summaryUpdate(f, b.SessionToken, tk, 1, "from b", ""); return err },
			)
			switch codes(errs) {
			case "ok,version_conflict":
				conflict = errs[1]
			case "version_conflict,ok":
				conflict = errs[0]
			default:
				t.Fatalf("round %d: %s", round, codes(errs))
			}
			p := core.AsProblem(conflict)
			cur := p.Extra["current"].(map[string]any)
			if cur["version"] != int64(2) || len(p.Extra["events_since"].([]map[string]any)) != 1 {
				t.Fatalf("round %d: refusal %+v", round, p.Extra)
			}
			if v, _, _ := f.s.Summary(ctx, tk); v != 2 {
				t.Fatalf("round %d: summary at version %d", round, v)
			}
		}
		tk := f.ticket()
		_, err := summaryUpdate(f, a.SessionToken, tk, 1, "first", "")
		f.must(err)
		_, err = summaryUpdate(f, a.SessionToken, tk, 1, "stale", "")
		f.wantCode(err, "version_conflict")
		_, err = f.s.UpdateSummary(ctx, a.SessionToken, tk, core.SummaryUpdateIn{Status: "no version"})
		f.wantCode(err, "version_required")
	})
}

// A version conflict marks the caller's own events "yours" (B, F6), by
// principal, the scope idempotency keys use: a new session of the same
// principal resending its predecessor's committed change learns that nothing
// is left to resend. A different change from that session, or the same
// change from another principal, is told to merge.
func TestYoursAcrossSessions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m1 := f.agent("impl-1", "implementer")
		_, m2 := f.agent("impl-2", "implementer")
		s1 := f.session(m1, "implementer")
		tk := f.ticket()
		_, err := summaryUpdate(f, s1.SessionToken, tk, 1, "CI running", "")
		f.must(err)
		_, err = f.s.EndSession(ctx, s1.SessionToken, "")
		f.must(err)
		s2 := f.session(m1, "implementer")
		other := f.session(m2, "implementer")
		for _, c := range []struct {
			tok, status string
			yours       bool
			fix         string
		}{
			{s2.SessionToken, "CI running", true, "nothing to resend"},
			{s2.SessionToken, "CI green", true, "Merge"},
			{other.SessionToken, "CI running", false, "Merge"},
		} {
			_, err := summaryUpdate(f, c.tok, tk, 1, c.status, "")
			p := f.wantCode(err, "version_conflict")
			since := p.Extra["events_since"].([]map[string]any)
			if len(since) != 1 || (since[0]["yours"] == true) != c.yours || !strings.Contains(p.Fix, c.fix) {
				t.Fatalf("%q: events_since %v, fix %q; want yours=%v and %q", c.status, since, p.Fix, c.yours, c.fix)
			}
		}
	})
}

// Idempotency (I11, A8, F7): a committed retry replays, from any session of
// the principal; the same key with another request gets 422; keys are scoped
// to (workspace, principal).
func TestIdempotentReplayAndKeyReuse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, ma2 := f.machine("impl-1", "box-b")
		_, mb := f.agent("impl-2", "implementer")
		a, a2, b := f.session(ma, "implementer"), f.session(ma2, "implementer"), f.session(mb, "implementer")
		in := core.CreateTicketIn{Title: "Renderer bug: icons blurry at 150% zoom", IdempotencyKey: "PA-42:followup:renderer-zoom"}

		r1, err := f.s.CreateTicket(ctx, a.SessionToken, "PA", in)
		f.must(err)
		r2, err := f.s.CreateTicket(ctx, a.SessionToken, "PA", in)
		f.must(err)
		r3, err := f.s.CreateTicket(ctx, a2.SessionToken, "PA", in) // a new session retrying its predecessor's write
		f.must(err)
		if r1.Status != 201 || r1.Replayed || r2.Status != 200 || !r2.Replayed || !r3.Replayed {
			t.Fatalf("statuses %d/%v %d/%v %d/%v", r1.Status, r1.Replayed, r2.Status, r2.Replayed, r3.Status, r3.Replayed)
		}
		if !sameResult(r1.Body, r2.Body) || !sameResult(r1.Body, r3.Body) || replayed(r1.Body) || !replayed(r2.Body) || !replayed(r3.Body) {
			t.Fatalf("replay differs (F7: the same result, marked replayed):\n%s\n%s\n%s", r1.Body, r2.Body, r3.Body)
		}
		_, err = f.s.CreateTicket(ctx, a.SessionToken, "PA", core.CreateTicketIn{Title: "Another title", IdempotencyKey: in.IdempotencyKey})
		p := f.wantCode(err, "idempotency_key_reused")
		if orig := p.Extra["original"].(map[string]any); orig["op"] != "ticket.create" {
			t.Fatalf("original %v", orig)
		}
		_, err = f.s.CreateTicket(ctx, a.SessionToken, "PB", in) // another workspace: another scope
		f.must(err)
		r5, err := f.s.CreateTicket(ctx, b.SessionToken, "PA", in) // another principal: another scope
		f.must(err)
		if r5.Status != 201 || string(r5.Body) == string(r1.Body) {
			t.Fatalf("another principal's key replayed impl-1's result: %s", r5.Body)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.created' AND idempotency_key = ?", in.IdempotencyKey); n != 3 {
			t.Fatalf("%d tickets created under the key; want 3 (PA impl-1, PB impl-1, PA impl-2)", n)
		}
		_, err = f.s.CreateTicket(ctx, a.SessionToken, "PA", core.CreateTicketIn{Title: "no key"})
		f.wantCode(err, "idempotency_key_required")

		// A versioned update retried after its response was lost replays,
		// although its expected_version is now stale.
		var tc core.TicketCreated
		f.must(r1.Decode(&tc))
		u1, err := summaryUpdate(f, a.SessionToken, tc.Ticket.ID, 1, "CI running", "PA-1:summary:ci")
		f.must(err)
		u2, err := summaryUpdate(f, a.SessionToken, tc.Ticket.ID, 1, "CI running", "PA-1:summary:ci")
		f.must(err)
		if !u2.Replayed || !sameResult(u1.Body, u2.Body) {
			t.Fatalf("summary retry did not replay: %s / %s", u1.Body, u2.Body)
		}
		if v, _, _ := f.s.Summary(ctx, tc.Ticket.ID); v != 2 {
			t.Fatalf("summary at version %d after a replayed retry", v)
		}
	})
}

// An in-flight duplicate (design 1.1 step 6): two identical keyed requests
// both pass the lookup before the lock; the second waits for the lock, finds
// the first's committed key and replays it. One effect.
func TestInFlightDuplicate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		var armed atomic.Bool
		var bar *barrier
		f.hooks.BeforeLock = func(op string) {
			if op == "ticket.create" && armed.Load() && !bar.wait(5*time.Second) {
				t.Error("the duplicate never reached the lock")
			}
		}
		for round := 0; round < 20; round++ {
			bar = newBarrier(2)
			armed.Store(true)
			in := core.CreateTicketIn{Title: "duplicate", IdempotencyKey: "PA:dup:" + strings.Repeat("x", round+1)}
			replies := make([]*core.Reply, 2)
			errs := parallel(
				func() (err error) { replies[0], err = f.s.CreateTicket(ctx, a.SessionToken, "PA", in); return },
				func() (err error) { replies[1], err = f.s.CreateTicket(ctx, a.SessionToken, "PA", in); return },
			)
			armed.Store(false)
			if codes(errs) != "ok,ok" {
				t.Fatalf("round %d: %s", round, codes(errs))
			}
			if replies[0].Replayed == replies[1].Replayed || !sameResult(replies[0].Body, replies[1].Body) {
				t.Fatalf("round %d: %s (replayed %v) / %s (replayed %v)", round, replies[0].Body, replies[0].Replayed, replies[1].Body, replies[1].Replayed)
			}
			if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.created' AND idempotency_key = ?", in.IdempotencyKey); n != 1 {
				t.Fatalf("round %d: %d effects", round, n)
			}
		}
	})
}

// The verifier catches an edited event (I2's detection side; the spike has
// no triggers): a change to any one hashed column of an event, a payload
// rewritten together with its payload_hash, and an event forged consistently
// (payload, payload_hash and hash recomputed) with the next event relinked to
// it. Only rewriting every later event and the head escapes the chain; that is
// what anchors outside the database are for (E7). The sequence and workspace
// columns are the key, covered by the gap check.
func TestHashChainDetectsTampering(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.skipFinalVerify = true
		for i := 0; i < 5; i++ {
			f.ticket()
		}
		db := f.s.DB().W
		exec := func(q string, args ...any) {
			t.Helper()
			_, err := db.ExecContext(ctx, q, args...)
			f.must(err)
		}
		verify := func() error { return core.NewVerifier().Verify(ctx, f.s.DB().R, 1) }
		detected := func(what, at string) {
			t.Helper()
			if err := verify(); err == nil || !strings.Contains(err.Error(), at+":") {
				t.Fatalf("%s: not detected at %s (%v)", what, at, err)
			}
		}
		f.must(verify())
		page, err := f.s.ReadEvents(ctx, 1, 0, 10)
		f.must(err)
		orig := page.Events[2]
		if orig.Seq != 3 {
			t.Fatalf("event %d", orig.Seq)
		}
		for _, c := range []struct {
			col       string
			val, orig any
		}{
			{"at", orig.At + 1, orig.At},
			{"actor_principal", "forged", orig.ActorPrincipal},
			{"actor_kind", "human", orig.ActorKind},
			{"actor_credential", "web_session", orig.ActorCredential},
			{"actor_machine", "m_forged", orig.ActorMachine},
			{"actor_session", "s_forged", orig.ActorSession},
			{"type", "ticket.deleted", orig.Type},
			{"object_type", "decision", orig.ObjectType},
			{"object_id", "t_forged", orig.ObjectID},
			{"version_after", orig.VersionAfter + 1, orig.VersionAfter},
			{"ticket_ids", `["t_forged"]`, orig.TicketIDs},
			{"idempotency_key", "forged", orig.IdempotencyKey},
			{"lint_ruleset_version", int64(7), orig.LintRulesetVersion},
			{"payload", `{"title":"edited"}`, orig.Payload},
			{"payload_hash", canon.SHA256([]byte("x")), orig.PayloadHash},
			{"prev_hash", canon.SHA256([]byte("x")), orig.PrevHash},
			{"hash", canon.SHA256([]byte("x")), orig.Hash},
		} {
			exec("UPDATE event SET "+c.col+" = ? WHERE workspace_id = 1 AND seq = 3", c.val)
			detected(c.col, "seq 3")
			exec("UPDATE event SET "+c.col+" = ? WHERE workspace_id = 1 AND seq = 3", c.orig)
			f.must(verify())
		}

		// The payload and its payload_hash rewritten together: the chain
		// hash covers payload_hash, so the event no longer matches its hash.
		forged := `{"key":"PA-3","ticket":"x","title":"edited"}`
		exec("UPDATE event SET payload = ?, payload_hash = ? WHERE workspace_id = 1 AND seq = 3", forged, canon.SHA256([]byte(forged)))
		detected("payload with its payload_hash", "seq 3")

		// Seq 3 forged consistently, and seq 4 relinked to it: seq 3 now
		// verifies, but seq 4's hash covers its prev_hash.
		ev := orig
		ev.Payload, ev.PayloadHash = forged, canon.SHA256([]byte(forged))
		ev.Hash = core.ChainHash(&ev)
		exec("UPDATE event SET hash = ? WHERE workspace_id = 1 AND seq = 3", ev.Hash)
		exec("UPDATE event SET prev_hash = ? WHERE workspace_id = 1 AND seq = 4", ev.Hash)
		detected("a forged event with the next one relinked", "seq 4")
	})
}

// Step 2 refuses NUL, invalid UTF-8 and malformed identifiers in every
// string a request carries with 400 validation_failed (design 1.1, B). NUL is
// valid UTF-8 and JSON "\u0000" decodes to it, so any client can send it;
// unrefused, bun cannot quote it and the database gets a malformed query, a
// 500. The fixture also fails the test on any internal error.
func TestNULAndInvalidUTF8Refused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		_, m2 := f.machine("impl-1", "box-b")
		s, s2 := f.session(m, "implementer"), f.session(m2, "implementer")
		tk, held := f.ticket(), f.ticket()
		c, err := f.s.TakeClaim(ctx, s2.SessionToken, held, 900)
		f.must(err)
		_, err = f.s.TakeClaim(ctx, s.SessionToken, tk, 900)
		f.must(err)
		cases := map[string]func() error{
			"create: NUL in title": func() error {
				_, err := f.s.CreateTicket(ctx, s.SessionToken, "PA", core.CreateTicketIn{Title: "t\x00", IdempotencyKey: "PA:nul:1"})
				return err
			},
			"create: invalid UTF-8 in title": func() error {
				_, err := f.s.CreateTicket(ctx, s.SessionToken, "PA", core.CreateTicketIn{Title: "t\xff\xfe", IdempotencyKey: "PA:nul:2"})
				return err
			},
			"create: NUL in workspace": func() error {
				_, err := f.s.CreateTicket(ctx, s.SessionToken, "P\x00A", core.CreateTicketIn{Title: "t", IdempotencyKey: "PA:nul:3"})
				return err
			},
			"summary: NUL in status": func() error { _, err := summaryUpdate(f, s.SessionToken, tk, 1, "a\x00b", ""); return err },
			"summary: NUL in ticket": func() error { _, err := summaryUpdate(f, s.SessionToken, "t\x00", 1, "a", ""); return err },
			"claim: NUL in ticket":   func() error { _, err := f.s.TakeClaim(ctx, s.SessionToken, "t\x00x", 900); return err },
			"renew: NUL in note":     func() error { _, err := f.s.RenewClaim(ctx, s.SessionToken, tk, "n\x00"); return err },
			"release: NUL in ticket": func() error { _, err := f.s.ReleaseClaim(ctx, s.SessionToken, "t\x00"); return err },
			"takeover: NUL in reason": func() error {
				_, err := f.s.Takeover(ctx, s.SessionToken, held, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 1, Reason: "r\x00", Force: true})
				return err
			},
			"takeover: NUL in claim id": func() error {
				_, err := f.s.Takeover(ctx, s.SessionToken, held, core.TakeoverIn{ExpectedClaimID: "c\x00", ExpectedClaimVersion: 1, Reason: "r", Force: true})
				return err
			},
			"session start: NUL in workspace": func() error {
				_, err := f.s.StartSession(ctx, m, map[string]string{"P\x00A": "implementer"})
				return err
			},
			"session end: NUL in reason": func() error { _, err := f.s.EndSession(ctx, s.SessionToken, "e\x00"); return err },
			"feed: NUL in workspace": func() error {
				_, err := f.s.ReadFeed(ctx, s.SessionToken, "P\x00A", 0, 0, 50)
				return err
			},
		}
		for name, run := range cases {
			if got := code(run()); got != "validation_failed" {
				t.Errorf("%s: got %q, want validation_failed", name, got)
			}
		}
	})
}

// The SQLite settings the design relies on, through the Go driver (appendix
// H1 checks 01, 02 and 04): WAL, synchronous=FULL, read-only readers, one
// writer connection whose transactions take the write lock at BEGIN
// (IMMEDIATE), before their first statement, and a second BEGIN IMMEDIATE
// refused while the service holds the write lock.
func TestSQLiteSettingsThroughGoDriver(t *testing.T) {
	// SQLite's settings only; a subtest named for the engine, like every other test.
	t.Run(string(store.SQLite), func(t *testing.T) {
		f := newFx(t, store.SQLite)
		if n := f.s.DB().W.DB.Stats().MaxOpenConnections; n != 1 {
			t.Fatalf("the writer pool allows %d connections, want 1", n)
		}
		probe := func() error {
			other, err := sql.Open("sqlite", f.dsn+"?_txlock=immediate&_pragma=busy_timeout(200)")
			f.must(err)
			defer other.Close()
			tx, err := other.BeginTx(ctx, nil)
			if err == nil {
				tx.Rollback()
			}
			return err
		}
		conn, err := f.s.DB().W.Conn(ctx)
		f.must(err)
		tx, err := conn.BeginTx(ctx, nil) // a writer transaction, no statement yet
		f.must(err)
		if err := probe(); err == nil || !store.IsBusy(err) {
			t.Fatalf("a writer transaction does not hold the write lock before its first statement (not IMMEDIATE): %v", err)
		}
		f.must(tx.Rollback())
		f.must(conn.Close())
		var mode string
		var syncW, syncR, qo int
		f.must(f.s.DB().W.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode))
		f.must(f.s.DB().W.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&syncW))
		f.must(f.s.DB().R.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&syncR))
		f.must(f.s.DB().R.QueryRowContext(ctx, "PRAGMA query_only").Scan(&qo))
		if mode != "wal" || syncW != 2 || syncR != 2 || qo != 1 {
			t.Fatalf("journal_mode=%s synchronous=%d/%d query_only=%d", mode, syncW, syncR, qo)
		}
		v, err := f.s.DB().Version(ctx)
		f.must(err)
		t.Logf("engine: %s", v)
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		held, release := make(chan struct{}), make(chan struct{})
		f.hooks.BeforeCommit = func(op string) {
			if op == "claim.take" {
				close(held)
				<-release
			}
		}
		tk := f.ticket()
		done := make(chan error, 1)
		go func() { _, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900); done <- err }()
		<-held
		other, err := sql.Open("sqlite", f.dsn+"?_txlock=immediate&_pragma=busy_timeout(200)")
		f.must(err)
		defer other.Close()
		_, err = other.BeginTx(ctx, nil)
		if err == nil || !store.IsBusy(err) {
			t.Fatalf("a second BEGIN IMMEDIATE was not refused as busy: %v", err)
		}
		close(release)
		f.must(<-done)
	})
}

// Do writers take the lock in arrival order? Eight writers arrive 30 ms
// apart behind a held lock; their claim.taken events give the order in which
// they took it. On SQLite the one writer connection is not a queue:
// database/sql hands a freed connection to a random waiter
// (connRequests.TakeRandom), so the spike's gate in front of it admits
// writers first come, first served, and the test requires that order. On
// PostgreSQL the row lock is not a queue either: each holder's UPDATE makes
// a new row version and the waiters race for it again, so the order is
// close to random (RESULTS, design problems). There the test records the
// order and requires only that every writer got the lock.
func TestWritersStartInArrivalOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		var tks []string
		for i := 0; i <= 8; i++ {
			tks = append(tks, f.ticket())
		}
		held, release := holdAt(&f.hooks.BeforeCommit, "claim.take")
		done := make(chan error, 1)
		go func() { _, err := f.s.TakeClaim(ctx, a.SessionToken, tks[0], 900); done <- err }()
		<-held
		seqs := make([]int64, 9) // each writer's claim.taken: commit order is lock order
		var wg sync.WaitGroup
		for i := 1; i <= 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, err := f.s.TakeClaim(ctx, a.SessionToken, tks[i], 900)
				if err != nil {
					t.Error(err)
					return
				}
				seqs[i] = r.EventSeq
			}()
			time.Sleep(30 * time.Millisecond)
		}
		close(release)
		f.must(<-done)
		wg.Wait()
		order := make([]int, 0, 8)
		for len(order) < 8 { // writers by the sequence of their event
			next := 0
			for i := 1; i <= 8; i++ {
				if !slices.Contains(order, i) && (next == 0 || seqs[i] < seqs[next]) {
					next = i
				}
			}
			order = append(order, next)
		}
		t.Logf("%s: writers that arrived 1 to 8 took the lock in the order %v", eng, order)
		if eng != store.SQLite {
			return // the error check above: every writer got the lock
		}
		for i, w := range order {
			if w != i+1 {
				t.Fatalf("writers took the lock in the order %v, not as they arrived", order)
			}
		}
	})
}
