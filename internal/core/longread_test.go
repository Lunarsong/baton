package core_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/watermark"
)

// endless is a statement that never ends on its own, on eng.
func endless(eng store.Engine) string {
	if eng == store.Postgres {
		return "SELECT pg_sleep(60)"
	}
	return "WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT count(*) FROM n"
}

// longFx is a stage fixture whose engine has a read limit and a long read's
// limit of its own; who reads stage.read, asking for a long read of ask.
type longFx struct {
	*sfx
	e *core.Engine
}

func newLongFx(t *testing.T, eng store.Engine, limit, long time.Duration) *longFx {
	t.Helper()
	return newLongFxUntil(ctx, t, eng, limit, long)
}

// newLongFxUntil is newLongFx on a server that stops when serving ends.
func newLongFxUntil(serving context.Context, t *testing.T, eng store.Engine, limit, long time.Duration) *longFx {
	t.Helper()
	f := newSfx(t, eng)
	reg := registry.New()
	f.declare(reg)
	// stage.peek is another operation, a quick one.
	reg.Declare(registry.Spec{Name: "stage.peek", Method: "GET", Path: "/v1/workspaces/{ws}/stage-peek", Summary: "Look at a workspace",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Stream: registry.Workspace("ws"),
		In: stageReadIn{}, Out: stageReadOut{}, Errors: stageErrors})
	core.BindRead(reg, "stage.peek", func(ctx context.Context, c *core.ReadCmd, _ *stageReadIn) (*stageReadOut, error) {
		return &stageReadOut{}, c.Read(ctx, takes(0))
	})
	e, err := core.New(serving, f.st, reg, watermark.New(), f.id, f.sec, core.Config{Clock: clock.NewFake(clock.TestEpoch), ReadTimeout: limit, LongRead: long})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if n, _, msgs := e.Stats.Failures(); n != 0 {
			t.Errorf("%d internal errors: %v", n, msgs)
		}
	})
	return &longFx{sfx: f, e: e}
}

func (f *longFx) read(ctx context.Context, who string, ask time.Duration) error {
	return f.readBy(ctx, "stage.read", who, ask)
}

func (f *longFx) readBy(ctx context.Context, op, who string, ask time.Duration) error {
	cred := f.cred(who)
	cred.Method, cred.ReadLimit = "GET", ask
	ws := "PA"
	if who == "adm" {
		ws = "PB"
	}
	_, err := f.e.Execute(ctx, op, cred, &stageReadIn{WS: ws})
	return err
}

// begin starts who's long read of ask and returns once started says that its
// body runs, with where its end will come. A busy computer can use up the
// read limit in the sign-in check, before the body: that read is asked again,
// so the caller never waits for a body that will not run.
func (f *longFx) begin(ctx context.Context, who string, ask time.Duration, started <-chan struct{}) <-chan error {
	f.t.Helper()
	for range 40 {
		got := make(chan error, 1)
		go func() { got <- f.read(ctx, who, ask) }()
		select {
		case <-started:
			return got
		case err := <-got:
			f.want(err, problem.CodeBusy)
		}
	}
	f.t.Fatal("40 long reads ended before their bodies ran")
	return nil
}

// takes is a read that needs d, and stops when its context ends.
func takes(d time.Duration) func(context.Context, store.Queryer) error {
	return func(ctx context.Context, q store.Queryer) error {
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return ctx.Err()
		}
		var one int
		return q.QueryRowContext(ctx, "SELECT 1").Scan(&one)
	}
}

// A read that needs more than the read limit fails without asking for more
// time, and arrives when it asks: up to what it asked, up to the server's
// most, never under the read limit, and for a signed-in caller of any kind.
func TestLongReadArrives(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newLongFx(t, eng, 400*time.Millisecond, 3*time.Second)
		f.readFn = takes(800 * time.Millisecond)
		p := f.want(f.read(ctx, "view", 0), problem.CodeBusy)
		if !strings.Contains(p.Detail, "the server's read limit") {
			t.Errorf("a read past the read limit answers %q", p.Detail)
		}
		for _, who := range []string{"view", "impl", "impl-connection", "lead-cli"} {
			if err := f.read(ctx, who, 30*time.Second); err != nil {
				t.Errorf("%s asked for a long read and got %v", who, err)
			}
		}
		// Never under the read limit.
		f.readFn = takes(200 * time.Millisecond)
		if err := f.read(ctx, "view", time.Millisecond); err != nil {
			t.Errorf("a read that asked for less than the read limit got %v", err)
		}
		// No longer than it asked, and no longer than the server's most.
		f.readFn = takes(time.Minute)
		for _, c := range []struct{ ask, most time.Duration }{{time.Second, time.Second}, {time.Hour, 3 * time.Second}} {
			begin := time.Now()
			p = f.want(f.read(ctx, "view", c.ask), problem.CodeBusy)
			if d := time.Since(begin); d < c.most || d > c.most+2*time.Second {
				t.Errorf("a read that asked for %v ended after %v, want about %v", c.ask, d, c.most)
			}
			if want := map[time.Duration]string{time.Second: "the 1 s it asked for", 3 * time.Second: "the 3 s it asked for"}[c.most]; !strings.Contains(p.Detail, want) {
				t.Errorf("a read that asked for %v answers %q, want %q", c.ask, p.Detail, want)
			}
		}
	})
}

// One person's long reads of one operation run one at a time, in the order they came, each
// with its whole time; another person's runs beside them. All together hold
// half the reader connections at most, so the other half answers everyone
// else at once.
func TestLongReadsTakeTurns(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newLongFx(t, eng, 300*time.Millisecond, 10*time.Second)
		pool := f.st.R.Raw()
		if n := pool.Stats().MaxOpenConnections; n != 8 {
			t.Fatalf("the read pool holds %d connections; this test knows it as 8", n)
		}
		var now, most atomic.Int32
		counted := func(ctx context.Context, q store.Queryer) error {
			for n := now.Add(1); ; {
				if m := most.Load(); n <= m || most.CompareAndSwap(m, n) {
					break
				}
			}
			defer now.Add(-1)
			return takes(500*time.Millisecond)(ctx, q)
		}
		f.readFn = counted
		run := func(who ...string) time.Duration {
			t.Helper()
			most.Store(0)
			begin := time.Now()
			var wg sync.WaitGroup
			for _, w := range who {
				wg.Go(func() {
					if err := f.read(ctx, w, 10*time.Second); err != nil {
						t.Errorf("%s: %v", w, err)
					}
				})
			}
			wg.Wait()
			return time.Since(begin)
		}
		// Two tabs, a page and its count in each: four in turn.
		if d := run("view", "view", "view", "view"); most.Load() != 1 || d < 2*time.Second {
			t.Errorf("one person's four long reads: %d at once, %v in all; want one at a time, 2 s", most.Load(), d)
		}
		// A quick read of theirs, which asks too when every connection was
		// taken at its first try, does not wait behind their slow ones.
		slow := make(chan time.Duration, 1)
		go func() { slow <- run("view", "view", "view") }()
		for end := time.Now().Add(5 * time.Second); now.Load() < 1 && time.Now().Before(end); {
			time.Sleep(5 * time.Millisecond)
		}
		begin := time.Now()
		if err := f.readBy(ctx, "stage.peek", "view", 10*time.Second); err != nil || time.Since(begin) > 400*time.Millisecond {
			t.Errorf("a quick read beside the same person's three slow ones: %v after %v, want it at once", err, time.Since(begin))
		}
		<-slow
		// A person waiting for their own turn holds up nobody else's.
		if d := run("view", "view", "dev"); most.Load() != 2 || d > 1400*time.Millisecond {
			t.Errorf("two people's long reads: %d at once, %v in all; want 2 at once, about 1 s", most.Load(), d)
		}
		// A read that waited has its whole time from its turn: two of 1.5 s,
		// each asking for 2.5 s.
		f.readFn = takes(1500 * time.Millisecond)
		second := make(chan error, 1)
		go func() { second <- f.read(ctx, "view", 2500*time.Millisecond) }()
		if err := errors.Join(f.read(ctx, "view", 2500*time.Millisecond), <-second); err != nil {
			t.Errorf("two long reads that fit their time only one after the other: %v", err)
		}
		f.readFn = counted
		// Five people: four at once, held until an ordinary read has answered.
		// The fifth holds a connection for its sign-in check and none while it
		// waits, so the count is right once that check is over.
		hold := make(chan struct{})
		f.readFn = func(ctx context.Context, q store.Queryer) error {
			for n := now.Add(1); ; {
				if m := most.Load(); n <= m || most.CompareAndSwap(m, n) {
					break
				}
			}
			defer now.Add(-1)
			<-hold
			return takes(0)(ctx, q)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			run("view", "dev", "lead", "impl", "adm")
		}()
		settled := func() bool { return now.Load() == 4 && pool.Stats().InUse == 4 }
		for end := time.Now().Add(5 * time.Second); !settled() && time.Now().Before(end); {
			time.Sleep(5 * time.Millisecond)
		}
		if !settled() {
			t.Errorf("%d long reads run and %d reader connections are held, want 4 and 4 of 8", now.Load(), pool.Stats().InUse)
		}
		if n := f.count("SELECT COUNT(*) FROM workspace"); n != 2 {
			t.Errorf("an ordinary read beside four long ones counted %d workspaces, want 2", n)
		}
		close(hold)
		<-done
		if most.Load() != 4 {
			t.Errorf("five people's long reads: %d at once, want 4", most.Load())
		}
	})
}

// A long read whose turn does not come in the time it asked for runs on the
// read limit, as one that never asked does: it waits, holding no
// connection, and is not refused for it. One whose credential ended while it
// waited is refused.
func TestLongReadTurnNeverComes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newLongFx(t, eng, 300*time.Millisecond, 10*time.Second)
		hold, held := make(chan struct{}), make(chan struct{})
		f.readFn = func(ctx context.Context, q store.Queryer) error {
			close(held)
			<-hold
			return nil
		}
		first := f.begin(ctx, "lead", 10*time.Second, held)
		f.readFn = takes(100 * time.Millisecond)
		time.AfterFunc(400*time.Millisecond, func() {
			if n := f.st.R.Raw().Stats().InUse; n != 1 {
				t.Errorf("%d reader connections in use while one long read runs and one waits, want 1", n)
			}
		})
		begin := time.Now()
		if err := f.read(ctx, "lead-cli", time.Second); err != nil {
			t.Errorf("the waiting read got %v", err)
		}
		if d := time.Since(begin); d < time.Second || d > 2*time.Second {
			t.Errorf("the waiting read took %v, want its wait of 1 s and its own 100 ms", d)
		}
		f.readFn = takes(500 * time.Millisecond)
		p := f.want(f.read(ctx, "lead-cli", time.Second), problem.CodeBusy)
		if !strings.Contains(p.Detail, "the server's read limit") {
			t.Errorf("a waiting read past the read limit answers %q", p.Detail)
		}
		f.readFn = takes(0)
		time.AfterFunc(200*time.Millisecond, func() { f.kill("lead-cli") })
		f.want(f.read(ctx, "lead-cli", time.Second), problem.CodeSessionEnded)
		close(hold)
		if err := <-first; err != nil {
			t.Errorf("the first read got %v", err)
		}
	})
}

// A caller who leaves ends its long read on the server, in the middle of a
// statement, uncounted, and gives its turn and its connection back; one who
// leaves while waiting gives its place back. Any other read runs on to its
// end (G16; TestCancelledReadsKeepConnections). The read limit, which is over
// what a read does before it waits too, is longer here than a loaded computer
// needs, so that only the caller's leaving ends one.
func TestLongReadEndsWhenItsCallerLeaves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newLongFx(t, eng, 10*time.Second, 20*time.Second)
		started := make(chan struct{}, 1)
		f.readFn = func(ctx context.Context, q store.Queryer) error {
			started <- struct{}{}
			var x any
			return q.QueryRowContext(ctx, endless(eng)).Scan(&x)
		}
		cctx, leave := context.WithCancel(ctx)
		gone := f.begin(cctx, "view", 20*time.Second, started)
		// A second one waits, and its caller leaves first.
		wctx, leaveWait := context.WithCancel(ctx)
		time.AfterFunc(100*time.Millisecond, leaveWait)
		if err := f.read(wctx, "view", 20*time.Second); !errors.Is(err, context.Canceled) {
			t.Errorf("a waiting read whose caller left got %v", err)
		}
		time.Sleep(200 * time.Millisecond) // into the statement
		begin := time.Now()
		leave()
		if err := <-gone; !errors.Is(err, context.Canceled) {
			t.Errorf("a long read whose caller left got %v, want its cancellation", err)
		}
		if d := time.Since(begin); d > 3*time.Second {
			t.Errorf("the read ended %v after its caller left", d)
		}
		if n := f.st.R.Raw().Stats().InUse; n != 0 {
			t.Errorf("%d reader connections still in use", n)
		}
		if eng == store.Postgres {
			end := time.Now().Add(5 * time.Second)
			for f.count("SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND state = 'active' AND query LIKE 'SELECT pg_sleep(60)%'") > 0 {
				if time.Now().After(end) {
					t.Fatal("the statement still runs on the server")
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		// Whatever the driver made of it: SQLite can answer its own interrupt.
		cctx, leave = context.WithCancel(ctx)
		f.readFn = func(ctx context.Context, _ store.Queryer) error {
			leave()
			<-ctx.Done()
			return errors.New("interrupted (9)")
		}
		if err := f.read(cctx, "view", 20*time.Second); !errors.Is(err, context.Canceled) {
			t.Errorf("a long read whose caller left got %v, want its cancellation", err)
		}
		// The turn is free.
		f.readFn = takes(500 * time.Millisecond)
		begin = time.Now()
		if err := f.read(ctx, "view", 20*time.Second); err != nil || time.Since(begin) > 3*time.Second {
			t.Errorf("the next long read got %v after %v", err, time.Since(begin))
		}
	})
}

// A server that stops ends its long reads at once, the one that runs and the
// one that waits its turn: its shutdown waits 5 s for the requests in flight,
// and a long read may need 30 more. Each is answered busy, uncounted.
func TestLongReadsEndWhenTheServerStops(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		serving, stop := context.WithCancel(ctx)
		defer stop()
		f := newLongFxUntil(serving, t, eng, 300*time.Millisecond, 20*time.Second)
		started := make(chan struct{}, 2)
		f.readFn = func(ctx context.Context, q store.Queryer) error {
			started <- struct{}{}
			var x any
			return q.QueryRowContext(ctx, endless(eng)).Scan(&x)
		}
		first, second := f.begin(ctx, "view", 4*time.Second, started), make(chan error, 1)
		go func() { second <- f.read(ctx, "view", 4*time.Second) }()
		time.Sleep(200 * time.Millisecond) // the first into its statement, the second waiting
		begin := time.Now()
		stop()
		for _, got := range []<-chan error{first, second} {
			if p := f.want(<-got, problem.CodeBusy); !strings.Contains(p.Detail, "The server is stopping") {
				t.Errorf("a long read of a server that stops answers %q", p.Detail)
			}
		}
		if d := time.Since(begin); d > 2*time.Second {
			t.Errorf("the long reads ended %v after the server stopped", d)
		}
		if n := f.st.R.Raw().Stats().InUse; n != 0 {
			t.Errorf("%d reader connections still in use", n)
		}
	})
}

// A long read refused with its turn in hand, as its credential ended while it
// waited, gives the turn back: the person's next one has its time.
func TestLongReadRefusedGivesItsTurnBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newLongFx(t, eng, 300*time.Millisecond, 10*time.Second)
		hold, held := make(chan struct{}), make(chan struct{})
		f.readFn = func(context.Context, store.Queryer) error {
			close(held)
			<-hold
			return nil
		}
		first, second := f.begin(ctx, "lead", 10*time.Second, held), make(chan error, 1)
		go func() { second <- f.read(ctx, "lead-cli", 10*time.Second) }()
		time.Sleep(200 * time.Millisecond) // the second waits
		f.kill("lead-cli")
		f.readFn = takes(500 * time.Millisecond)
		close(hold)
		if err := <-first; err != nil {
			t.Errorf("the first read got %v", err)
		}
		f.want(<-second, problem.CodeSessionEnded)
		if err := f.read(ctx, "lead", time.Second); err != nil {
			t.Errorf("the next long read after a refused one got %v", err)
		}
	})
}
