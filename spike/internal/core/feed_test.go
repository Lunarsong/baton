package core_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// The reader pages events after a cursor, gap-free and in order (A9).
func TestEventPaging(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		for i := 0; i < 7; i++ {
			f.ticket()
		}
		head := f.s.FeedHead(1)
		var after int64
		var seen []int64
		for pages := 0; ; pages++ {
			p, err := f.s.ReadEvents(ctx, 1, after, 3)
			f.must(err)
			for _, e := range p.Events {
				seen = append(seen, e.Seq)
			}
			if p.HeadSeq != head {
				t.Fatalf("head_seq %d, want %d", p.HeadSeq, head)
			}
			after = p.NextAfter
			if !p.HasMore {
				break
			}
			if pages > 10 {
				t.Fatal("paging does not end")
			}
		}
		for i, s := range seen {
			if s != int64(i+1) {
				t.Fatalf("sequence %v is not 1..%d", seen, head)
			}
		}
		if int64(len(seen)) != head {
			t.Fatalf("read %d events, head %d", len(seen), head)
		}
	})
}

// A long-poll wakes on commit (design 1.1 step 13).
func TestLongPollWakesOnCommit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		after := f.s.FeedHead(1)
		got := make(chan *core.Page, 1)
		go func() {
			p, err := f.s.LongPoll(ctx, 1, after, 10*time.Second, 50)
			if err != nil {
				t.Error(err)
			}
			got <- p
		}()
		time.Sleep(100 * time.Millisecond)
		t0 := time.Now()
		f.ticket()
		select {
		case p := <-got:
			if len(p.Events) != 1 || p.Events[0].Seq != after+1 || p.Events[0].Type != "ticket.created" {
				t.Fatalf("woke with %+v", p)
			}
			t.Logf("woke %s after the commit", time.Since(t0))
		case <-time.After(2 * time.Second):
			t.Fatal("the long-poll did not wake within 2 s of the commit")
		}
	})
}

// No lost wake-ups (A9): a commit between the poller's read and its wait is
// seen through the watermark re-check, not after the time-out.
func TestLongPollCommitBetweenReadAndWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		after := f.s.FeedHead(1)
		var armed atomic.Bool
		armed.Store(true)
		f.hooks.FeedAfterRead = func(ws int64) {
			if armed.CompareAndSwap(true, false) {
				f.ticket() // commits after the empty read, before the wait
			}
		}
		t0 := time.Now()
		p, err := f.s.LongPoll(ctx, 1, after, 3*time.Second, 50)
		f.must(err)
		if len(p.Events) != 1 || time.Since(t0) > time.Second {
			t.Fatalf("after %s: %d events; the wake-up was lost", time.Since(t0), len(p.Events))
		}
	})
}

// Ending a session or revoking its machine closes its long-polls with 401
// within 1 s (A3), and an ended session's poll never returns an event, here
// one committed by another session right after the end.
func TestLongPollEndsWithSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		mid, m := f.agent("impl-1", "implementer")
		for _, how := range []string{"session.end", "machine.revoke"} {
			s := f.session(m, "implementer")
			type res struct {
				p   *core.Page
				err error
				at  time.Time
			}
			got := make(chan res, 1)
			go func() {
				p, err := f.s.ReadFeed(ctx, s.SessionToken, "PA", f.s.FeedHead(1), 5*time.Second, 50)
				got <- res{p, err, time.Now()}
			}()
			time.Sleep(100 * time.Millisecond) // the poll is waiting
			t0 := time.Now()
			want := "session_ended"
			if how == "session.end" {
				_, err := f.s.EndSession(ctx, s.SessionToken, "")
				f.must(err)
			} else {
				_, err := f.s.RevokeMachine(ctx, mid)
				f.must(err)
				want = "token_revoked"
			}
			f.ticket() // another session commits in PA after the end
			r := <-got
			if code(r.err) != want {
				t.Fatalf("%s: the poll got %q (%v), want %s", how, code(r.err), r.p, want)
			}
			if d := r.at.Sub(t0); d > time.Second {
				t.Fatalf("%s: the poll ended %s after it, over 1 s", how, d)
			}
			t.Logf("%s: the poll ended %s after it", how, r.at.Sub(t0))
		}
	})
}

// Cancelled feed reads (task item 8, A9): 800 reads cancelled after 0 to
// 1.5 ms, beside uncancelled reads and writes. The reads run detached from
// the caller, so a cancellation never interrupts a query: on PostgreSQL pgx
// would close the connection and the pool reconnect (one new server backend
// per cancelled query, enough in a burst to refuse unrelated connections);
// on SQLite modernc can surface a raw SQLITE_INTERRUPT. No uncancelled
// request may fail, and the PostgreSQL pool opens no more connections than
// its size.
func TestCancelledReadsKeepConnections(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		s := f.session(m, "implementer")
		for i := 0; i < 30; i++ {
			f.ticket()
		}
		// Warm the pool, so connects counts only replacements.
		var warm sync.WaitGroup
		for i := 0; i < 16; i++ {
			warm.Add(1)
			go func() { defer warm.Done(); _, _ = f.s.ReadFeed(ctx, s.SessionToken, "PA", 0, 0, 500) }()
		}
		warm.Wait()
		before := f.s.DB().Connects()
		var mu sync.Mutex
		var bad []string
		fail := func(format string, args ...any) {
			mu.Lock()
			if len(bad) < 5 {
				bad = append(bad, fmt.Sprintf(format, args...))
			}
			mu.Unlock()
		}
		var cancelled atomic.Int64
		var wg sync.WaitGroup
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rng := rand.New(rand.NewPCG(uint64(g), 3))
				for i := 0; i < 100; i++ {
					rctx, cancel := context.WithCancel(ctx)
					time.AfterFunc(time.Duration(rng.IntN(1500))*time.Microsecond, cancel)
					_, err := f.s.ReadFeed(rctx, s.SessionToken, "PA", int64(rng.IntN(20)), 0, 500)
					if rctx.Err() != nil {
						cancelled.Add(1)
					}
					cancel()
					if err != nil && !errors.Is(err, context.Canceled) {
						fail("cancelled read: %v", err)
					}
				}
			}()
		}
		stop := make(chan struct{})
		var bg sync.WaitGroup
		for g := 0; g < 2; g++ {
			bg.Add(1)
			go func() {
				defer bg.Done()
				for i := 0; ; i++ {
					select {
					case <-stop:
						return
					default:
					}
					if _, err := f.s.ReadFeed(ctx, s.SessionToken, "PA", 0, 0, 50); err != nil {
						fail("uncancelled read: %v", err)
					}
					if _, err := f.s.CreateTicket(ctx, s.SessionToken, "PA", core.CreateTicketIn{Title: "beside the reads",
						IdempotencyKey: fmt.Sprintf("PA:beside:%d:%d", g, i)}); err != nil {
						fail("uncancelled write: %v", err)
					}
				}
			}()
		}
		wg.Wait()
		close(stop)
		bg.Wait()
		for _, b := range bad {
			t.Error(b)
		}
		t.Logf("%d of 800 reads ended cancelled; connections opened meanwhile: %d", cancelled.Load(), f.s.DB().Connects()-before)
		if eng == store.Postgres {
			if n := f.s.DB().Connects() - before; n > 8 {
				t.Errorf("the pool opened %d connections while reads were cancelled", n)
			}
		}
	})
}

// A page's head_seq is never behind its cursor (A9), even while a commit has
// returned but not yet moved the in-memory watermark: a reader gets the new
// event, then pages on from it and must not see head_seq below next_after.
func TestHeadSeqNeverBehindCursor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.ticket()
		before := f.s.FeedHead(1)
		held, release := holdAt(&f.hooks.BeforeAdvance, "ticket.create")
		done := make(chan struct{})
		go func() { defer close(done); f.ticket() }()
		<-held // committed; the watermark still says before
		p1, err := f.s.ReadEvents(ctx, 1, before, 50)
		f.must(err)
		p2, err := f.s.ReadEvents(ctx, 1, p1.NextAfter, 50)
		f.must(err)
		close(release)
		<-done
		if len(p1.Events) != 1 || p1.HeadSeq < p1.NextAfter || p2.HeadSeq < p2.NextAfter {
			t.Fatalf("page 1: %d events, head_seq %d, next_after %d; page 2: head_seq %d, next_after %d",
				len(p1.Events), p1.HeadSeq, p1.NextAfter, p2.HeadSeq, p2.NextAfter)
		}
	})
}

// Feed parameters out of range are refused, not silently replaced (A9:
// limit at most 500, wait at most 600 s).
func TestFeedParameterLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		s := f.session(m, "implementer")
		for _, c := range []struct {
			after int64
			wait  time.Duration
			limit int
			want  string
		}{
			{0, 0, 500, ""}, {0, 0, 0, ""}, {0, 600 * time.Second, 1, "timeout"},
			{0, 0, 501, "validation_failed"}, {0, 0, -1, "validation_failed"},
			{0, 601 * time.Second, 50, "validation_failed"}, {-1, 0, 50, "validation_failed"},
		} {
			rctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
			_, err := f.s.ReadFeed(rctx, s.SessionToken, "PA", c.after, c.wait, c.limit)
			cancel()
			got := code(err)
			if c.want == "timeout" && errors.Is(err, context.DeadlineExceeded) {
				got = "timeout"
			}
			if got != c.want {
				t.Errorf("after=%d wait=%s limit=%d: got %q, want %q", c.after, c.wait, c.limit, got, c.want)
			}
		}
	})
}

// Reads do not queue behind writers (design 1.3: reads take no locks). Forty
// writers wait on PA's lock, more than the PostgreSQL writer pool holds; a
// read of PB still answers at once, because reads have their own pool.
func TestReadsDoNotQueueBehindWriters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		var tks []string
		for i := 0; i < 41; i++ {
			tks = append(tks, f.ticket())
		}
		f.ticketIn("PB")
		held, release := holdAt(&f.hooks.BeforeCommit, "claim.take")
		var wg sync.WaitGroup
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = f.s.TakeClaim(ctx, a.SessionToken, tks[0], 900) }()
		<-held
		for _, tk := range tks[1:] {
			wg.Add(1)
			go func() { defer wg.Done(); _, _ = f.s.TakeClaim(ctx, a.SessionToken, tk, 900) }()
		}
		time.Sleep(300 * time.Millisecond) // every writer is queued
		t0 := time.Now()
		p, err := f.s.ReadFeed(ctx, a.SessionToken, "PB", 0, 0, 50)
		took := time.Since(t0)
		close(release)
		wg.Wait()
		f.must(err)
		t.Logf("a PB read beside 40 queued PA writers took %s", took)
		if len(p.Events) != 1 || took > 200*time.Millisecond {
			t.Fatalf("the read took %s and returned %d events", took, len(p.Events))
		}
	})
}
