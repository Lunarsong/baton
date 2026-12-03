package core_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Reads run detached from their caller (G16): a client that cancels a read
// never interrupts a query, so PostgreSQL's pool keeps its connections
// (a cancelled pgx query closes its connection and the pool reconnects;
// in the spike's review a burst of them overflowed the server's accept
// queue). 800 reads, most of them cancelled at random points, beside
// uncancelled reads and writes; afterwards the pool has opened at most a
// handful of connections, and no read or write failed.
func TestCancelledReadsKeepConnections(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		for i := 0; i < 30; i++ {
			f.ticket()
		}
		read := func(ctx context.Context, after int64) error {
			_, err := f.e.Execute(ctx, "test.events", core.CredentialInput{Method: "GET", Bearer: tok}, &eventsIn{WS: "PA", After: after, Limit: 500})
			return err
		}
		// Warm the pool, so the count covers only replacements.
		var warm sync.WaitGroup
		for i := 0; i < 16; i++ {
			warm.Add(1)
			go func() { defer warm.Done(); _ = read(ctx, 0) }()
		}
		warm.Wait()
		before := f.st.Connects()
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
					err := read(rctx, int64(rng.IntN(20)))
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
					if err := read(ctx, 0); err != nil {
						fail("uncancelled read: %v", err)
					}
					if _, err := f.create(tok, "PA", "beside the reads", fmt.Sprintf("PA:beside:%d:%d", g, i)); err != nil {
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
		opened := f.st.Connects() - before
		t.Logf("%d of 800 reads ended cancelled; connections opened meanwhile: %d", cancelled.Load(), opened)
		if eng == store.Postgres && opened > 8 {
			t.Errorf("the pool opened %d connections while reads were cancelled", opened)
		}
	})
}

// Reads do not queue behind writers (design 1.3: reads take no locks; G16:
// reads have their own pool). Forty writers wait on PA's lock, more than the
// PostgreSQL writer pool holds; a read of PB still answers at once.
func TestReadsDoNotQueueBehindWriters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		var keys []string
		for i := 0; i < 41; i++ {
			keys = append(keys, f.ticket())
		}
		f.ticketIn("PB")
		held, release := holdAt(&f.hooks.BeforeCommit, "test.ticket_update")
		var mon *sql.Conn // a connection of its own, taken before the pools fill
		if eng == store.Postgres {
			db, err := sql.Open("pgx", f.st.DSN())
			f.must(err)
			defer db.Close()
			mon, err = db.Conn(ctx)
			f.must(err)
			defer mon.Close()
		}
		var arrived atomic.Int32
		f.hooks.BeforeLock = func(op string) {
			if op == "test.ticket_update" {
				arrived.Add(1)
			}
		}
		var wg sync.WaitGroup
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = f.update(tok, keys[0], 1, "holder", "") }()
		<-held
		for _, k := range keys[1:] {
			wg.Add(1)
			go func() { defer wg.Done(); _, _ = f.update(tok, k, 1, "queued", "") }()
		}
		// Every writer is queued: each writer connection is the holder's or
		// waits on PA's lock (on SQLite the holder has the one writer
		// connection), and all 41 writers have begun. With read_pool off on
		// PostgreSQL reads share the writers' pool, so a writer whose reads
		// before the lock need a connection waits for one instead. The
		// deadline is well inside the writers' 5 s lock budget, so no queued
		// writer has given its connection back yet.
		stop := func(format string, args ...any) {
			close(release)
			wg.Wait()
			t.Fatalf(format, args...)
		}
		w0 := time.Now()
		for {
			s := f.st.W.Stats()
			stuck := s.InUse
			if mon != nil {
				if err := mon.QueryRowContext(ctx, `SELECT 1 + count(*) FROM pg_stat_activity
					WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&stuck); err != nil {
					stop("pg_stat_activity: %v", err)
				}
			}
			if stuck == s.MaxOpenConnections && (arrived.Load() == 41 || f.st.R == f.st.W) {
				break
			}
			if time.Since(w0) > 3*time.Second {
				stop("after 3s %d of 41 writers had begun and %d of %d writer connections were the holder's or waited on PA's lock", arrived.Load(), stuck, s.MaxOpenConnections)
			}
			time.Sleep(2 * time.Millisecond)
		}
		t.Logf("41 writers queued in %s", time.Since(w0))
		t0 := time.Now()
		p, err := f.events(tok, "PB", 0)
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
