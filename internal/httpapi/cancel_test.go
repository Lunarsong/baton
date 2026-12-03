package httpapi_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// allowedRefusals lists, per operation, the refusals this test's cases may
// meet ("status code"): a key reused with another body, a stale version,
// and busy when a stalled write passes the write time-out or the lock
// budget. Anything else, 5xx included, fails the test.
var allowedRefusals = map[string]map[string]bool{
	"ticket.create": {"422 idempotency_key_reused": true, "503 busy": true},
	"ticket.update": {"409 version_conflict": true, "503 busy": true},
	"ticket.get":    {},
	"ticket.list":   {},
}

// Client disconnects over HTTP (design 1.1, plan section 12's P2
// acceptance): many requests to the real ticket.create, ticket.update and
// reads are cancelled at random points, many of them mid-write, while a
// short server-side write time-out fires on writes that stall holding the
// lock. Writes run detached from the request and COMMIT is never
// cancelled; reads run detached too. Once the server has finished every
// request, every invariant check passes (the chains, one effect per key,
// the tickets against their events), every refusal is one this case
// allows, and:
//   - an identical keyed create retried after a lost response gets the same
//     result, never 422; a different body under a committed key never 2xx;
//   - the write time-out fired, and answered 503 busy, never a 500;
//   - every 503 busy came after the lock budget or the write time-out.
func TestCancellationStress(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const writeTimeout = 150 * time.Millisecond
		jitter := func(op string) {
			if !strings.HasPrefix(op, "ticket.") {
				return
			}
			d := time.Duration(rand.IntN(1500)) * time.Microsecond
			if rand.IntN(40) == 0 { // a stall holding the lock: the time-out fires
				d = time.Duration(rand.IntN(int(2 * writeTimeout)))
			}
			time.Sleep(d)
		}
		w := newWorld(t, engine, withWriteTimeout(writeTimeout), withHooks(&core.Hooks{AfterLock: jitter, BeforeCommit: jitter}))
		const workers = 8
		sessions := make([]string, workers)
		w.id.mu.Lock()
		for i := range sessions {
			a := w.id.actors[sessImpl]
			a.SessionID, a.CredentialID, a.HostLabel = clock.NewID(clock.SessionPrefix), clock.NewID(clock.CredentialPrefix), fmt.Sprintf("box-%d", i)
			sessions[i] = fmt.Sprintf("sess-worker-%d", i)
			w.id.actors[sessions[i]] = a
		}
		w.id.mu.Unlock()

		// Seed tickets, retrying busy: the jitter can stall a set-up write.
		answered := func(q req) resp {
			deadline := time.Now().Add(30 * time.Second)
			for {
				r := w.do(q)
				if r.err == nil && r.code() != problem.CodeBusy || time.Now().After(deadline) {
					return r
				}
				time.Sleep(time.Duration(1+rand.IntN(20)) * time.Millisecond)
			}
		}
		var tickets []string
		for i := 0; i < 12; i++ {
			r := answered(req{method: http.MethodPost, path: "/v1/workspaces/PA/tickets", bearer: sessions[0],
				body: map[string]any{"title": fmt.Sprintf("seed %d", 100+i), "idempotency_key": fmt.Sprintf("PA:seed:%d", i)}}).want(t, 201, "")
			tickets = append(tickets, ticketKey(t, r))
		}

		var mu sync.Mutex
		tally := map[string]int{}
		var bad []string
		fail := func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			if len(bad) < 20 {
				bad = append(bad, fmt.Sprintf(format, args...))
			}
		}
		cancelled := func(r resp) bool { return r.err != nil && errors.Is(r.err, context.Canceled) }
		note := func(op, kind string, r resp) {
			k := "ok"
			switch {
			case cancelled(r):
				k = "cancelled"
			case r.err != nil:
				k = "transport error"
				fail("%s: %v", op, r.err)
			case r.status >= 400:
				k = fmt.Sprintf("%d %s", r.status, r.code())
				if !allowedRefusals[op][k] {
					fail("%s (%s): %s %s", op, kind, k, r.body)
				}
			}
			mu.Lock()
			tally[op+" "+kind+": "+k]++
			mu.Unlock()
		}
		// retry resends a request on an uncancelled context until it is
		// answered: neither cancelled nor busy.
		retry := func(op string, q req, r resp) resp {
			deadline := time.Now().Add(30 * time.Second)
			for cancelled(r) || r.code() == problem.CodeBusy {
				if time.Now().After(deadline) {
					fail("%s %s: still %s after retrying for 30 s", q.method, q.path, r.code())
					return r
				}
				if !cancelled(r) {
					time.Sleep(time.Duration(1+rand.IntN(20)) * time.Millisecond)
				}
				q.ctx = nil
				r = w.do(q)
				note(op, "retry", r)
			}
			return r
		}

		var wg sync.WaitGroup
		for wk := 0; wk < workers; wk++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rng := rand.New(rand.NewPCG(uint64(wk), 7))
				token := sessions[wk]
				type result struct {
					title string
					body  map[string]any
				}
				created := map[string]result{}
				for i := 0; i < 120; i++ {
					ctx, cancel := context.WithCancel(bg)
					if rng.IntN(3) > 0 { // two in three requests are cancelled after 0 to 4 ms
						time.AfterFunc(time.Duration(rng.IntN(4000))*time.Microsecond, cancel)
					}
					tk := tickets[rng.IntN(len(tickets))]
					switch rng.IntN(6) {
					case 0, 1, 2: // a keyed create, retried until it answers
						n := 1000 + 100*wk + rng.IntN(30) // a case number per key, which the find check keeps
						key := fmt.Sprintf("PA:w%d:%d", wk, n%100)
						title := fmt.Sprintf("Checkout flow %s, case %d", key, n)
						if rng.IntN(10) == 0 {
							title = fmt.Sprintf("a different request under the same key, case %d", n)
						}
						q := req{method: http.MethodPost, path: "/v1/workspaces/PA/tickets", bearer: token,
							body: map[string]any{"title": title, "idempotency_key": key}, ctx: ctx}
						r := w.do(q)
						note("ticket.create", "first", r)
						r = retry("ticket.create", q, r)
						var got map[string]any
						if r.status < 300 {
							_ = json.Unmarshal(r.body, &got)
							delete(got, "replayed")
						}
						prior, known := created[key]
						switch {
						case r.status < 300 && !known:
							created[key] = result{title, got}
						case r.status < 300 && prior.title != title:
							fail("ticket.create: key %s, committed with %q, answered %d to %q", key, prior.title, r.status, title)
						case r.status < 300 && !reflect.DeepEqual(prior.body, got):
							fail("ticket.create: key %s: a retry answered %s, first %v", key, r.body, prior.body)
						case r.code() == problem.CodeIdempotencyKeyReused && known && prior.title == title:
							fail("ticket.create: key %s: an identical retry was refused as reused", key)
						}
					case 3: // an update at the version just read, often stale by the time it lands
						var v int64
						if err := w.st.R.QueryRowContext(bg, "SELECT version FROM ticket WHERE workspace_id = 1 AND number = ?", number(t, tk)).Scan(&v); err != nil {
							fail("reading %s: %v", tk, err)
							break
						}
						note("ticket.update", "first", w.do(req{method: http.MethodPatch, path: "/v1/tickets/" + tk, bearer: token, ctx: ctx,
							body: map[string]any{"title": fmt.Sprintf("Checkout flow: w%d step %d", wk, i), "expected_version": v}}))
					case 4:
						note("ticket.get", "first", w.do(req{method: http.MethodGet, path: "/v1/tickets/" + tk, bearer: token, ctx: ctx}))
					case 5:
						note("ticket.list", "first", w.do(req{method: http.MethodGet, path: "/v1/workspaces/PA/tickets?limit=50", bearer: token, ctx: ctx}))
					}
					cancel()
				}
			}()
		}
		wg.Wait()
		// A cancelled request's write may still be committing: the stats
		// and the invariants are read once the server has finished them.
		w.drain()

		keys := make([]string, 0, len(tally))
		for k := range tally {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var lines []string
		cancels := 0
		for _, k := range keys {
			lines = append(lines, fmt.Sprintf("%s=%d", k, tally[k]))
			if strings.HasSuffix(k, ": cancelled") {
				cancels += tally[k]
			}
		}
		t.Logf("outcomes: %s", strings.Join(lines, "; "))
		var mid, timedOut, connLost, commitUnknown, busyEarly int64
		var earlyErrs []string
		w.core.Stats.Read(func(st *core.Stats) {
			mid, timedOut, connLost, commitUnknown = st.CancelledMidWrite, st.TimedOut, st.ConnLost, st.CommitUnknown
			busyEarly, earlyErrs = st.BusyEarly, append([]string(nil), st.BusyEarlyErrors...)
		})
		t.Logf("writes whose caller cancelled while they ran: %d; writes that ran over the %s time-out: %d", mid, writeTimeout, timedOut)
		if mid < 50 {
			t.Errorf("only %d cancellations landed mid-write", mid)
		}
		if timedOut < 3 {
			t.Errorf("the write time-out fired only %d times", timedOut)
		}
		if cancels < 100 {
			t.Errorf("only %d requests were cancelled", cancels)
		}
		if connLost != 0 || commitUnknown != 0 {
			t.Errorf("%d connections lost, %d commits of unknown outcome", connLost, commitUnknown)
		}
		if busyEarly != 0 {
			t.Errorf("%d busy refusals before the lock budget ran out, first: %v", busyEarly, earlyErrs[:min(3, len(earlyErrs))])
		}
		for _, b := range bad {
			t.Error(b)
		}
		if err := check.Run(bg, w.st.R, append(check.Foundation(), ticket.Checks()...)); err != nil {
			t.Errorf("invariants: %v", err)
		}
	})
}

// A cancelled request's write runs on after its client has given up, and
// the invariant checks read the ticket events and the ticket rows in
// separate statements. Here a cancelled ticket.update is held just before
// COMMIT, and commits a second later or once the check has read the ticket
// events, whichever comes first. The test drains the server before the
// check, as TestCancellationStress does, so the check reads after the
// write has committed and finds the row and its events agree; a check
// that did not wait would find the row a version ahead of its events.
func TestInvariantsAfterCancelledWrite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		reached, held, committed := make(chan struct{}), make(chan struct{}), make(chan struct{})
		release := sync.OnceFunc(func() { close(held) })
		w := newWorld(t, engine, withHooks(&core.Hooks{
			AtCommit: func(op string) {
				if op == "ticket.update" && armed.Load() {
					close(reached)
					<-held
				}
			},
			BeforeAdvance: func(op string) {
				if op == "ticket.update" && armed.Load() {
					close(committed)
				}
			},
		}))
		tk := ticketKey(t, w.do(req{method: http.MethodPost, path: "/v1/workspaces/PA/tickets", bearer: sessImpl,
			body: map[string]any{"title": "before", "idempotency_key": "PA:held"}}).want(t, 201, ""))
		armed.Store(true)
		ctx, cancel := context.WithCancel(bg)
		gone := make(chan resp, 1)
		go func() {
			gone <- w.do(req{method: http.MethodPatch, path: "/v1/tickets/" + tk, bearer: sessImpl, ctx: ctx,
				body: map[string]any{"title": "after", "expected_version": 1}})
		}()
		select {
		case <-reached:
		case r := <-gone:
			t.Fatalf("the update answered %d %s before COMMIT", r.status, r.body)
		}
		cancel()
		if r := <-gone; !errors.Is(r.err, context.Canceled) {
			t.Fatalf("the update answered %d %s, want its client cancelled", r.status, r.body)
		}
		timer := time.AfterFunc(time.Second, release)
		defer timer.Stop()
		w.drain()
		q := &afterEvents{Queryer: w.st.R, then: func() { release(); <-committed }}
		if err := check.Run(bg, q, ticket.Checks()); err != nil {
			t.Errorf("invariants: %v", err)
		}
		if !q.done {
			t.Error("the check never read past the ticket events")
		}
		var title string
		var version int64
		if err := w.st.R.QueryRowContext(bg, "SELECT title, version FROM ticket WHERE workspace_id = 1 AND number = ?",
			number(t, tk)).Scan(&title, &version); err != nil {
			t.Fatal(err)
		}
		if title != "after" || version != 2 {
			t.Errorf("the ticket is %q at version %d, want the cancelled update's \"after\" at version 2", title, version)
		}
	})
}

// afterEvents runs then once, before the first query that follows the
// ticket replay's read of the ticket events: between that read and the
// replay's read of the ticket rows.
type afterEvents struct {
	store.Queryer
	then       func()
	seen, done bool
}

func (a *afterEvents) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	a.step(query)
	return a.Queryer.QueryContext(ctx, query, args...)
}

func (a *afterEvents) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	a.step(query)
	return a.Queryer.QueryRowContext(ctx, query, args...)
}

func (a *afterEvents) step(query string) {
	switch {
	case a.seen && !a.done:
		a.done = true
		a.then()
	// The ticket check's event read, whatever columns it adds after payload.
	case strings.HasPrefix(query, "SELECT workspace_id, seq, at, type, object_id, version_after, payload") && strings.Contains(query, "FROM event"):
		a.seen = true
	}
}
