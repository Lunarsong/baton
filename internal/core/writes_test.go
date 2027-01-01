package core_test

import (
	"database/sql"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rawWriter opens a separate connection pool, outside the engine, for
// statements a test runs by hand.
func (f *fx) rawWriter() *sql.DB {
	f.t.Helper()
	var db *sql.DB
	var err error
	if f.eng == store.SQLite {
		db, err = sql.Open("sqlite", f.st.DSN()+"?_txlock=immediate&_pragma=busy_timeout(20000)&_pragma=journal_mode(WAL)")
	} else {
		db, err = sql.Open("pgx", f.st.DSN())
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

// The lock statement serialises every write to a stream (design 1.3, I3):
// 16 writers creating at once each get their own number and their own
// sequence, gap-free, with no error. The test create reads the highest
// number without a row lock of its own, so without the lock statement two
// creates read the same head and the same number (on PostgreSQL a 500 from
// the event's primary key); on SQLite the one writer connection and its
// gate serialise writes too, and only without all three does it fail.
func TestConcurrentWritesSerialised(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		toks := []string{f.token("impl-1"), f.token("impl-2"), f.token("impl-1"), f.token("impl-2")}
		const writers, each = 16, 5
		var wg sync.WaitGroup
		errs := make(chan error, writers*each)
		start := make(chan struct{})
		for w := 0; w < writers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for i := 0; i < each; i++ {
					_, err := f.create(toks[w%len(toks)], "PA", fmt.Sprintf("writer %d, ticket %d", w, i), "")
					errs <- err
				}
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("a concurrent create failed: %s", code(err))
			}
		}
		if n := f.count("SELECT COUNT(DISTINCT number) FROM ticket WHERE workspace_id = 1"); n != writers*each {
			t.Fatalf("%d distinct ticket numbers for %d creates", n, writers*each)
		}
		if head := f.e.Hub().Head(1); head != writers*each {
			t.Fatalf("PA's head is %d after %d creates", head, writers*each)
		}
	})
}

// The question the design could not settle from documentation (design 13,
// appendix H3): on PostgreSQL under READ COMMITTED, a writer that waited on
// the workspace row lock then sees the earlier commit, both in the lock
// statement's RETURNING values and in its later statements. The same holds
// on SQLite (appendix H1, check 05).
func TestLockWaiterSeesEarlierCommit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		held, release := holdAt(&f.hooks.BeforeCommit, "test.ticket_create")
		type created struct {
			r   *core.Reply
			err error
		}
		first := make(chan created, 1)
		go func() {
			r, err := f.create(tok, "PA", "first", "")
			first <- created{r, err}
		}()
		<-held // the create's event is appended; its transaction holds the lock, uncommitted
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
			l := locked{tx: tx}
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
		out := c.r.Value.(*ticketOut)
		var wantHash string
		f.must(f.st.R.QueryRowContext(ctx, "SELECT hash FROM event WHERE workspace_id = 1 AND seq = ?", out.EventSeq).Scan(&wantHash))
		if l.seq != out.EventSeq || l.hash != wantHash {
			t.Fatalf("the waiter's lock statement returned (%d, %.8s); the earlier commit left (%d, %.8s)", l.seq, l.hash, out.EventSeq, wantHash)
		}
		var n int
		q := "SELECT COUNT(*) FROM ticket WHERE id = ?"
		if eng == store.Postgres {
			q = "SELECT COUNT(*) FROM ticket WHERE id = $1"
		}
		f.must(l.tx.QueryRowContext(ctx, q, out.Ticket.ID).Scan(&n))
		if n != 1 {
			t.Fatal("the waiter's later statement does not see the earlier commit's ticket")
		}
		f.must(l.tx.Rollback())
	})
}

// Lock waits over the budget (5 s by default; 300 ms here) get a retryable
// 503 busy, and the identical request later succeeds (design 1.3).
func TestBusyAfterLockTimeout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.LockTimeout = 300 * time.Millisecond })
		tok := f.token("impl-1")
		held, release := holdAt(&f.hooks.BeforeCommit, "test.ticket_create")
		done := make(chan error, 1)
		go func() { _, err := f.create(tok, "PA", "holder", ""); done <- err }()
		<-held
		go func() { time.Sleep(1500 * time.Millisecond); close(release) }()
		t0 := time.Now()
		_, err := f.create(tok, "PA", "waiter", "PA:busy:waiter")
		waited := time.Since(t0)
		p := f.wantCode(err, "busy")
		if p.Status != 503 || !p.Retryable || waited < 250*time.Millisecond || waited > 1200*time.Millisecond {
			t.Fatalf("busy after %s: %+v", waited, p)
		}
		f.must(<-done)
		r, err := f.create(tok, "PA", "waiter", "PA:busy:waiter")
		f.must(err)
		if r.Replayed || r.Status != 201 {
			t.Fatalf("the retry after busy: status %d, replayed %v; the busy write must have changed nothing", r.Status, r.Replayed)
		}
	})
}

// The lock budget bounds each command's whole wait (design 1.3, G16),
// however many writers queue ahead of it. Three writers queue, 50 ms apart,
// behind a create that holds the lock; with a 1 s budget each gets 503 busy
// after about 1 s. On PostgreSQL a per-attempt lock_timeout let the second
// waiter wait first on the tuple lock, then afresh on the holder: about 2 s.
func TestBusyBudgetQueuedWaiters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.LockTimeout = time.Second })
		tok := f.token("impl-1")
		held, release := holdAt(&f.hooks.BeforeCommit, "test.ticket_create")
		done := make(chan error, 1)
		go func() { _, err := f.create(tok, "PA", "holder", ""); done <- err }()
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
				_, err := f.create(tok, "PA", fmt.Sprintf("waiter %d", i), "")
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

// An operation may have its own write time-out (Hooks.WriteTimeout, which
// the soak's timed remap uses, R189): a stall that runs out the configured
// time-out commits under the operation's longer one, and other operations
// keep the configured one. The set-up's create has a time-out of its own,
// so a create slowed by load still commits.
func TestWriteTimeoutByOperation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.WriteTimeout = 100 * time.Millisecond })
		tok := f.token("impl-1")
		f.hooks.WriteTimeout = func(op string) time.Duration {
			if op == "test.ticket_create" {
				return 10 * time.Second
			}
			return 0
		}
		key := f.ticket()
		sleepAt(&f.hooks.BeforeCommit, "test.ticket_update", 250*time.Millisecond)
		_, err := f.update(tok, key, 1, "late", "")
		f.wantCode(err, "busy")
		f.hooks.WriteTimeout = func(op string) time.Duration {
			if op == "test.ticket_update" {
				return 5 * time.Second
			}
			return 0
		}
		sleepAt(&f.hooks.BeforeCommit, "test.ticket_update", 250*time.Millisecond)
		_, err = f.update(tok, key, 1, "late", "")
		f.must(err)
		if v := f.version(key); v != 2 {
			t.Fatalf("the ticket is at version %d, want 2", v)
		}
		f.hooks.WriteTimeout = func(string) time.Duration { return 0 }
		sleepAt(&f.hooks.BeforeCommit, "test.ticket_update", 250*time.Millisecond)
		_, err = f.update(tok, key, 2, "late again", "")
		f.wantCode(err, "busy")
	})
}

// The server-side write time-out never leaves a caller told "busy" for a
// write that committed (design 1.3, G16). A write whose deadline passes
// before COMMIT changes nothing and gets 503 busy; its identical retry
// succeeds. A write whose deadline passes while it commits is not
// cancelled: COMMIT runs without the deadline, and the caller gets its 200.
// On PostgreSQL a deferred trigger makes COMMIT itself take 500 ms;
// cancelled mid-COMMIT, the server would commit while the caller heard 503.
// Only the writes it measures, test.ticket_update's, run under its 300 ms
// time-out; its set-up keeps the default, so a set-up slowed by load, as
// the stall here stands for, still commits.
func TestWriteTimeout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		sleepAt(&f.hooks.BeforeCommit, "test.ticket_create", 400*time.Millisecond)
		key := f.ticket()
		f.hooks.WriteTimeout = func(op string) time.Duration {
			if op == "test.ticket_update" {
				return 300 * time.Millisecond
			}
			return 0
		}
		consistent := func(what string, err error, before int64) {
			t.Helper()
			switch v := f.version(key); {
			case err == nil && v != before+1:
				t.Fatalf("%s: 200 but the ticket is at version %d", what, v)
			case err != nil && v != before:
				t.Fatalf("%s: %q but the ticket moved to version %d: the caller was told a committed write failed", what, code(err), v)
			}
			if head, seq := f.e.Hub().Head(1), int64(f.count("SELECT MAX(seq) FROM event WHERE workspace_id = 1")); head != seq {
				t.Fatalf("%s: watermark %d, stream head %d", what, head, seq)
			}
		}

		// The deadline passes before COMMIT.
		sleepAt(&f.hooks.BeforeCommit, "test.ticket_update", 400*time.Millisecond)
		_, err := f.update(tok, key, 1, "late", "PA-1:update:late")
		if p := f.wantCode(err, "busy"); !p.Retryable {
			t.Fatalf("not retryable: %+v", p)
		}
		consistent("deadline before COMMIT", err, 1)
		_, err = f.update(tok, key, 1, "late", "PA-1:update:late")
		f.must(err)
		consistent("the retry", err, 1)

		if eng == store.Postgres { // COMMIT itself is slow: a deferred trigger sleeps in it
			raw := f.rawWriter()
			for _, q := range []string{
				`CREATE FUNCTION slow_commit() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN PERFORM pg_sleep(0.5); RETURN NULL; END'`,
				`CREATE CONSTRAINT TRIGGER slow_commit AFTER UPDATE ON ticket DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION slow_commit()`,
			} {
				_, err := raw.ExecContext(ctx, q)
				f.must(err)
			}
			t0 := time.Now()
			_, err := f.update(tok, key, 2, "slow commit", "")
			t.Logf("a 500 ms COMMIT under a 300 ms time-out: %q after %s", code(err), time.Since(t0).Round(time.Millisecond))
			if err != nil {
				time.Sleep(time.Second) // let a COMMIT the caller gave up on land before looking
			}
			consistent("a slow COMMIT", err, 2)
			f.must(err)
			_, err = raw.ExecContext(ctx, "DROP TRIGGER slow_commit ON ticket")
			f.must(err)
		}

		// The deadline passes while it commits.
		v := f.version(key)
		sleepAt(&f.hooks.AtCommit, "test.ticket_update", 400*time.Millisecond)
		_, err = f.update(tok, key, v, "committing", "")
		f.must(err)
		consistent("deadline during COMMIT", err, v)
	})
}

// "now" is read after the lock and never runs backwards: a writer that
// waited while the clock moved on records the later time, and a clock stepped
// back does not move event times back (design 1.3, G1).
func TestNowAfterLockAndMonotonic(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		held, release := holdAt(&f.hooks.BeforeCommit, "test.ticket_create")
		done := make(chan error, 1)
		go func() { _, err := f.create(tok, "PA", "holder", ""); done <- err }()
		<-held
		second := make(chan *core.Reply, 1)
		go func() {
			r, err := f.create(tok, "PA", "waiter", "")
			if err != nil {
				t.Error(err)
			}
			second <- r
		}()
		time.Sleep(200 * time.Millisecond) // the second create waits for the lock
		f.clock.Advance(time.Minute)
		movedTo := f.clock.NowMs()
		close(release)
		f.must(<-done)
		r := <-second
		var at int64
		f.must(f.st.R.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = 1 AND seq = ?", r.Value.(*ticketOut).EventSeq).Scan(&at))
		if at < movedTo {
			t.Fatalf("the waiting writer's event is at %d, before the clock it found after the lock (%d)", at, movedTo)
		}

		// The wall clock steps back ten minutes; event times stay put.
		f.clock.Advance(-10 * time.Minute)
		f.ticket()
		var last, prev int64
		f.must(f.st.R.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = 1 ORDER BY seq DESC LIMIT 1").Scan(&last))
		f.must(f.st.R.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = 1 ORDER BY seq DESC LIMIT 1 OFFSET 1").Scan(&prev))
		if last < prev {
			t.Fatalf("event time ran backwards: %d after %d", last, prev)
		}
	})
}

// Optimistic versioning (I10, design 4.3): of two writes from one version,
// the second changes no row and gets 409 version_conflict with the current
// object and the event since, naming its actor; a write without a version
// gets 428 version_required.
func TestVersionConflict(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a, b := f.token("impl-1"), f.token("impl-2")
		for round := 0; round < 30; round++ {
			key := f.ticket()
			errs := parallel(
				func() error { _, err := f.update(a, key, 1, "from a", ""); return err },
				func() error { _, err := f.update(b, key, 1, "from b", ""); return err },
			)
			var conflict error
			switch codes(errs) {
			case "ok,version_conflict":
				conflict = errs[1]
			case "version_conflict,ok":
				conflict = errs[0]
			default:
				t.Fatalf("round %d: %s", round, codes(errs))
			}
			p := problemOf(t, conflict)
			cur, _ := p.Current.(map[string]any)
			if cur == nil || cur["version"] != int64(2) || len(p.EventsSince) != 1 || p.EventsSince[0].Type != "ticket.updated" {
				t.Fatalf("round %d: current %v, events_since %+v", round, p.Current, p.EventsSince)
			}
			if h := p.EventsSince[0].Actor["handle"]; h != "impl-1" && h != "impl-2" {
				t.Fatalf("round %d: the event since names %v", round, p.EventsSince[0].Actor)
			}
			if v := f.version(key); v != 2 {
				t.Fatalf("round %d: ticket at version %d", round, v)
			}
		}
		key := f.ticket()
		_, err := f.update(a, key, 1, "first", "")
		f.must(err)
		_, err = f.update(a, key, 1, "stale", "")
		p := f.wantCode(err, "version_conflict")
		if !p.EventsSince[0].Yours || !strings.Contains(p.Fix, "yours") {
			t.Fatalf("the caller's own change is not marked yours: %+v, fix %q", p.EventsSince, p.Fix)
		}
		_, err = f.update(b, key, 1, "stale", "")
		if p := f.wantCode(err, "version_conflict"); p.EventsSince[0].Yours {
			t.Fatal("another actor's change is marked yours")
		}
	})
}

// An update that names no expected_version is refused with 428
// version_required (appendix A1, plan section 3), and changes nothing: the
// caller must say which version its change was made against.
func TestUpdateWithoutVersionIs428(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		key := f.ticket()
		_, err := f.e.Execute(ctx, "test.ticket_update", bearer(tok), &ticketUpdateIn{Key: key, Body: ticketUpdateBody{Title: "no version"}})
		p := f.wantCode(err, "version_required")
		if p.Status != 428 || p.Field != "expected_version" || p.Retryable {
			t.Fatalf("refusal %+v", p)
		}
		if v := f.version(key); v != 1 {
			t.Fatalf("the ticket moved to version %d", v)
		}
	})
}

// Idempotency (I11, A8, F7): a committed retry replays, from any session of
// the actor, marked replayed; the same key with another request gets
// 422 idempotency_key_reused naming the original; keys are scoped to
// (workspace, actor).
func TestIdempotentReplayAndKeyReuse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a, a2, b := f.token("impl-1"), f.token("impl-1"), f.token("impl-2")
		const title, key = "Checkout flow: wrong total with a discount code", "PA:followup:checkout-total"
		r1, err := f.create(a, "PA", title, key)
		f.must(err)
		r2, err := f.create(a, "PA", title, key)
		f.must(err)
		r3, err := f.create(a2, "PA", title, key) // a new session retrying its predecessor's write
		f.must(err)
		if r1.Status != 201 || r1.Replayed || r2.Status != 200 || !r2.Replayed || !r3.Replayed {
			t.Fatalf("statuses %d/%v %d/%v %d/%v", r1.Status, r1.Replayed, r2.Status, r2.Replayed, r3.Status, r3.Replayed)
		}
		if !sameResult(r1.Body, r2.Body) || !sameResult(r1.Body, r3.Body) || replayed(r1.Body) || !replayed(r2.Body) || !replayed(r3.Body) {
			t.Fatalf("replay differs (F7: the same result, marked replayed):\n%s\n%s\n%s", r1.Body, r2.Body, r3.Body)
		}
		_, err = f.create(a, "PA", "Another title", key)
		p := f.wantCode(err, "idempotency_key_reused")
		if orig, _ := p.Extra["original"].(map[string]any); orig["op"] != "test.ticket_create" {
			t.Fatalf("original %v", p.Extra["original"])
		}
		_, err = f.create(a, "PB", title, key) // another workspace: another scope
		f.must(err)
		r5, err := f.create(b, "PA", title, key) // another actor: another scope
		f.must(err)
		if r5.Status != 201 || sameResult(r5.Body, r1.Body) {
			t.Fatalf("another actor's key replayed impl-1's result: %s", r5.Body)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.created' AND idempotency_key = ?", key); n != 3 {
			t.Fatalf("%d tickets created under the key; want 3 (PA impl-1, PB impl-1, PA impl-2)", n)
		}

		// A versioned update retried after its response was lost replays,
		// although its expected_version is now stale.
		tk := r1.Value.(*ticketOut).Ticket.Key
		u1, err := f.update(a, tk, 1, "CI running", "PA-1:update:ci")
		f.must(err)
		u2, err := f.update(a, tk, 1, "CI running", "PA-1:update:ci")
		f.must(err)
		if !u2.Replayed || !sameResult(u1.Body, u2.Body) {
			t.Fatalf("the update's retry did not replay: %s / %s", u1.Body, u2.Body)
		}
		if v := f.version(tk); v != 2 {
			t.Fatalf("ticket at version %d after a replayed retry", v)
		}
	})
}

// An in-flight duplicate (design 1.1 stage 6): two identical keyed requests
// both pass the first lookup before the lock; the second waits for the
// lock, finds the first's committed key and replays it. One effect.
func TestInFlightDuplicate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		var mu sync.Mutex
		var bar *barrier
		f.hooks.BeforeLock = func(op string) {
			mu.Lock()
			b := bar
			mu.Unlock()
			if op == "test.ticket_create" && b != nil && !b.wait(5*time.Second) {
				t.Error("the duplicate never reached the lock")
			}
		}
		for round := 0; round < 20; round++ {
			mu.Lock()
			bar = newBarrier(2)
			mu.Unlock()
			key := "PA:dup:" + strings.Repeat("x", round+1)
			replies := make([]*core.Reply, 2)
			errs := parallel(
				func() (err error) { replies[0], err = f.create(tok, "PA", "duplicate", key); return },
				func() (err error) { replies[1], err = f.create(tok, "PA", "duplicate", key); return },
			)
			mu.Lock()
			bar = nil
			mu.Unlock()
			if codes(errs) != "ok,ok" {
				t.Fatalf("round %d: %s", round, codes(errs))
			}
			if replies[0].Replayed == replies[1].Replayed || !sameResult(replies[0].Body, replies[1].Body) {
				t.Fatalf("round %d: %s (replayed %v) / %s (replayed %v)", round, replies[0].Body, replies[0].Replayed, replies[1].Body, replies[1].Replayed)
			}
			if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.created' AND idempotency_key = ?", key); n != 1 {
				t.Fatalf("round %d: %d effects", round, n)
			}
		}
	})
}

// A secret shown once never enters the idempotency record (plan section 3):
// the first response carries the token; a keyed replay returns the stored
// response without it, says it was withheld, and names the operation that
// issues a new one. The stored body holds no bt_ secret.
func TestReplayWithholdsSecret(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		lead := f.token("lead")
		issue := func() (*core.Reply, error) {
			return f.e.Execute(ctx, "test.token_issue", bearer(lead), &tokenIssueIn{Body: tokenIssueBody{IdempotencyKey: "me:token:laptop", Label: "laptop"}})
		}
		r1, err := issue()
		f.must(err)
		out := r1.Value.(*tokenOut)
		if !strings.HasPrefix(out.Token, "bt_p_") || !strings.Contains(string(r1.Body), out.Token) {
			t.Fatalf("the first response does not show the token: %s", r1.Body)
		}
		r2, err := issue()
		f.must(err)
		if !r2.Replayed || strings.Contains(string(r2.Body), "bt_") || !slices.Equal(r2.Withheld, []string{"token"}) {
			t.Fatalf("the replay: replayed %v, withheld %v, body %s", r2.Replayed, r2.Withheld, r2.Body)
		}
		if !strings.Contains(string(r2.Body), `"withheld":["token"]`) || !strings.Contains(string(r2.Body), "test.token_issue issues new ones") {
			t.Fatalf("the replay does not say what was withheld or how to get a new one: %s", r2.Body)
		}
		if !strings.Contains(string(r2.Body), out.ID) {
			t.Fatalf("the replay lost the rest of the response: %s", r2.Body)
		}
		if n := f.containing("bt_", "SELECT response_body FROM idempotency"); n != 0 {
			t.Fatalf("%d idempotency records hold a bt_ secret", n)
		}
		if n := f.containing("bt_", "SELECT payload FROM event"); n != 0 {
			t.Fatalf("%d events hold a bt_ secret", n)
		}
	})
}

// Every write rechecks its credential under the lock (design 1.1 stage 5):
// the credential is revoked after the write identified it and before it
// locks. The write gets 401 session_ended and changes nothing.
func TestEveryWriteRechecksCredential(t *testing.T) {
	cases := []struct {
		op  string
		who string
		run func(f *fx, tok, ticket string) error
	}{
		{"test.ticket_create", "impl-1", func(f *fx, tok, _ string) error {
			_, err := f.create(tok, "PA", "after the end", "PA:recheck:create")
			return err
		}},
		{"test.ticket_update", "impl-1", func(f *fx, tok, ticket string) error {
			_, err := f.update(tok, ticket, 1, "after the end", "PA:recheck:update")
			return err
		}},
		{"test.token_issue", "lead", func(f *fx, tok, _ string) error {
			_, err := f.e.Execute(ctx, "test.token_issue", bearer(tok), &tokenIssueIn{Body: tokenIssueBody{Label: "after the end"}})
			return err
		}},
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for _, tc := range cases {
			t.Run(tc.op, func(t *testing.T) {
				f := newFx(t, eng)
				tok := f.token(tc.who)
				ticket := f.ticket()
				before := f.count("SELECT COUNT(*) FROM event")
				held, release := holdAt(&f.hooks.BeforeLock, tc.op)
				done := make(chan error, 1)
				go func() { done <- tc.run(f, tok, ticket) }()
				<-held
				f.revoke(tok)
				close(release)
				f.wantCode(<-done, "session_ended")
				if n := f.count("SELECT COUNT(*) FROM event") - before; n != 0 {
					t.Fatalf("%d events recorded by a write whose credential was revoked", n)
				}
				if v := f.version(ticket); v != 1 {
					t.Fatalf("the ticket moved to version %d", v)
				}
			})
		}
	})
}

// waitForWriters returns once n writers wait for the one writer connection
// (SQLite), however long a loaded computer takes to bring them there; or
// after a pause (PostgreSQL, where they wait on the lock row).
func (f *fx) waitForWriters(n int) {
	f.t.Helper()
	if f.eng != store.SQLite {
		time.Sleep(30 * time.Millisecond)
		return
	}
	buf := make([]byte, 1<<22)
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		waiting := 0
		for _, g := range strings.Split(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
			head, calls, _ := strings.Cut(g, "\n")
			if strings.Contains(head, "[select") && strings.Contains(calls, "core.(*Engine).begin(") {
				waiting++
			}
		}
		if waiting >= n {
			return
		}
	}
	f.t.Fatalf("%d writers never waited for the connection", n)
}

// Do writers take the lock in arrival order? Eight writers arrive one after
// the other behind a held lock; their events give the order in which they took it. On
// SQLite the one writer connection is not a queue: database/sql hands a
// freed connection to a random waiter, so the gate in front of it admits
// writers first come, first served, and the test requires that order (G16).
// On PostgreSQL the row lock is not a queue either; there the test records
// the order and requires only that every writer got the lock.
func TestWritersStartInArrivalOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		// The eight wait at once, so the first one's wait is as long as all take to arrive.
		f := newFx(t, eng, func(c *core.Config) { c.LockTimeout = time.Minute })
		tok := f.token("impl-1")
		held, release := holdAt(&f.hooks.BeforeCommit, "test.ticket_create")
		done := make(chan error, 1)
		go func() { _, err := f.create(tok, "PA", "holder", ""); done <- err }()
		<-held
		seqs := make([]int64, 9)
		var wg sync.WaitGroup
		for i := 1; i <= 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, err := f.create(tok, "PA", fmt.Sprintf("writer %d", i), "")
				if err != nil {
					t.Error(err)
					return
				}
				seqs[i] = r.Value.(*ticketOut).EventSeq
			}()
			f.waitForWriters(i)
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
			return
		}
		for i, w := range order {
			if w != i+1 {
				t.Fatalf("writers took the lock in the order %v, not as they arrived", order)
			}
		}
	})
}

// A command that writes to several streams locks the instance row, then its
// workspaces in ascending id order whatever order it names them in, and
// appends to each (A4). An event for a stream the command has not locked is
// a bug: the command fails as an internal error and changes nothing.
func TestLockWorkspacesAndEmit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		lead := f.token("lead")
		touch := func(body touchBody) (*core.Reply, error) {
			return f.e.Execute(ctx, "test.touch", bearer(lead), &touchIn{Body: body})
		}
		r, err := touch(touchBody{Workspaces: []string{"PB", "PA"}})
		f.must(err)
		seqs := r.Value.(*touchOut).Seqs
		if seqs["instance"] != 1 || seqs["PA"] != 1 || seqs["PB"] != 1 {
			t.Fatalf("seqs %v", seqs)
		}
		if f.e.Hub().Head(0) != 1 || f.e.Hub().Head(1) != 1 || f.e.Hub().Head(2) != 1 {
			t.Fatal("a stream's watermark did not move")
		}
		before := f.count("SELECT COUNT(*) FROM event")
		f.allowInternal = 1
		_, err = touch(touchBody{Workspaces: []string{"PA"}, Unlocked: "PB"})
		f.wantCode(err, "internal")
		if n := f.count("SELECT COUNT(*) FROM event"); n != before {
			t.Fatalf("a command that emitted to an unlocked stream left %d events", n-before)
		}
		_, _, msgs := f.e.Stats.Failures()
		if len(msgs) != 1 || !strings.Contains(msgs[0], "has not locked") {
			t.Fatalf("internal errors: %v", msgs)
		}
	})
}
