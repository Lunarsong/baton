package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/spike/internal/check"
	"baton/spike/internal/core"
	"baton/spike/internal/httpapi"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// code returns a result's refusal code, looking inside a renewal's
// per-ticket results.
func code(r httpapi.Result) string {
	if r.Code != "" {
		return r.Code
	}
	if res, ok := r.Body["results"].([]any); ok && len(res) > 0 {
		if m, ok := res[0].(map[string]any); ok {
			if c, ok := m["code"].(string); ok {
				return c
			}
		}
	}
	return ""
}

// allowedRefusals lists, per operation, the refusals appendix B gives in
// this test's cases ("status code"). Sessions end only by their own worker
// and nobody revokes a machine, so no 401 is expected; every worker is an
// implementer, so a takeover of another principal's claim is 403
// role_not_held; no WIP limits are set. Anything else, 5xx included, fails
// the test.
var allowedRefusals = map[string][]string{
	"session.start":  {"503 busy"},
	"ticket.create":  {"422 idempotency_key_reused", "503 busy"},
	"claim.take":     {"409 claim_held", "503 busy"},
	"claim.renew":    {"409 not_holder", "409 claim_lost", "409 claim_expired", "503 busy"},
	"claim.release":  {"409 not_holder", "409 claim_lost", "409 claim_expired", "503 busy"},
	"claim.takeover": {"409 claim_changed", "403 role_not_held", "503 busy"},
	"summary.update": {"409 version_conflict", "503 busy"},
	"session.end":    {"503 busy"},
	"event.read":     {},
}

// claimID returns the "claim" id of a claim result's body.
func claimID(r httpapi.Result) string {
	if c, ok := r.Body["claim"].(map[string]any); ok {
		id, _ := c["id"].(string)
		return id
	}
	return ""
}

// sameResult reports whether two responses carry the same result, apart from
// the "replayed" flag a replay adds (F7).
func sameResult(a, b map[string]any) bool {
	strip := func(m map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range m {
			if k != "replayed" {
				out[k] = v
			}
		}
		return out
	}
	return reflect.DeepEqual(strip(a), strip(b))
}

// Client disconnects (design 1.1, task item 8): many HTTP requests are
// cancelled at random points, many of them mid-write, while a short
// server-side write time-out fires on writes that stall holding the lock.
// Writes run on a context detached from the request's and are never
// cancelled at COMMIT; feed reads run detached too. Afterwards there is no
// partial state, the hash chain verifies, every refusal is one appendix B
// gives that operation in this case, and:
//   - a takeover or release retried after a lost response returns its
//     result, and retried again returns the same claim (A4);
//   - an identical keyed create gets the same result, never 422, and a
//     different body under a committed key never gets a 2xx (A8);
//   - the write time-out fired, and answered 503 busy, never a 500;
//   - every 503 busy came after the lock budget or the write time-out;
//   - a page read from the feed is gap-free and its head never behind it.
func TestCancellationStress(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		const writeTimeout = 150 * time.Millisecond
		jitter := func(string) {
			d := time.Duration(rand.IntN(1500)) * time.Microsecond
			if rand.IntN(40) == 0 { // a stall holding the lock: the time-out fires
				d = time.Duration(rand.IntN(int(2 * writeTimeout)))
			}
			time.Sleep(d)
		}
		clock := core.NewFakeClock(core.SpikeEpoch)
		svc, err := core.Open(context.Background(), core.Config{Engine: eng, DSN: testenv.DSN(t, eng), Clock: clock,
			WriteTimeout: writeTimeout, Hooks: &core.Hooks{AfterLock: jitter, BeforeCommit: jitter}})
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()
		ctx := context.Background()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(svc.CreateWorkspace(ctx, 1, "PA"))
		const workers = 8
		var machines [workers]string
		for _, p := range []string{"impl-1", "impl-2"} {
			_, err := svc.AddPrincipal(ctx, p, "agent")
			must(err)
			must(svc.AddMember(ctx, 1, p, "implementer"))
		}
		// The jitter can stall a set-up write past the time-out: retry busy.
		retryBusy := func(f func() error) {
			t.Helper()
			for attempt := 0; ; attempt++ {
				err := f()
				if err == nil || problemCode(err) != "busy" || attempt == 20 {
					must(err)
					return
				}
				time.Sleep(time.Duration(1+rand.IntN(20)) * time.Millisecond)
			}
		}
		for i := range machines {
			retryBusy(func() (err error) {
				_, machines[i], err = svc.EnrolMachine(ctx, fmt.Sprintf("impl-%d", i%2+1), fmt.Sprintf("box-%d", i))
				return err
			})
		}
		var setup *core.SessionStarted
		retryBusy(func() (err error) {
			setup, err = svc.StartSession(ctx, machines[0], map[string]string{"PA": "implementer"})
			return err
		})
		var tickets []string
		for i := 0; i < 12; i++ {
			var r *core.Reply
			retryBusy(func() (err error) {
				r, err = svc.CreateTicket(ctx, setup.SessionToken, "PA", core.CreateTicketIn{Title: "seed", IdempotencyKey: fmt.Sprintf("seed:%d", i)})
				return err
			})
			var tc core.TicketCreated
			must(r.Decode(&tc))
			tickets = append(tickets, tc.Ticket.ID)
		}

		srv := httptest.NewServer(httpapi.New(svc))
		// A handler that hangs shows as a transport error after 60 s.
		c := &httpapi.Client{Base: srv.URL, HC: &http.Client{Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 64}}}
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
		allowed := map[string]map[string]bool{}
		for op, codes := range allowedRefusals {
			allowed[op] = map[string]bool{}
			for _, c := range codes {
				allowed[op][c] = true
			}
		}
		note := func(op, kind string, r httpapi.Result) {
			k := "ok"
			switch {
			case r.Cancelled:
				k = "cancelled"
			case r.Err != nil:
				k = "transport error"
				fail("%s: %v", op, r.Err)
			case !r.OK():
				k = fmt.Sprintf("%d %s", r.Status, code(r))
				if !allowed[op][k] {
					fail("%s (%s): %s %s", op, kind, k, r.Raw)
				}
			}
			mu.Lock()
			tally[op+" "+kind+": "+k]++
			mu.Unlock()
		}
		// answered retries a request on an uncancelled context until it is
		// answered: neither cancelled nor busy. After a busy it backs off for
		// a few milliseconds, as a client honouring retry_after_ms would
		// (shortened for the test).
		// A request still unanswered after 30 s fails the test rather than
		// hanging it.
		answered := func(op, method, path, token string, body any, r httpapi.Result) httpapi.Result {
			deadline := time.Now().Add(30 * time.Second)
			for r.Cancelled || code(r) == "busy" {
				if time.Now().After(deadline) {
					fail("%s %s: still %s after retrying for 30 s", method, path, code(r))
					return r
				}
				if !r.Cancelled {
					time.Sleep(time.Duration(1+rand.IntN(20)) * time.Millisecond)
				}
				r = c.Do(context.Background(), method, path, token, body)
				note(op, "retry", r)
			}
			return r
		}
		// standsAs reports whether claim id is active and held by session.
		standsAs := func(id, session string) bool {
			cs, err := svc.ClaimsWhere(context.Background(), "c.id = ? AND c.state = 'active'", id)
			must(err)
			return len(cs) == 1 && cs[0].SessionID == session
		}

		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rng := rand.New(rand.NewPCG(uint64(w), 7))
				var token, session string
				created := map[string]map[string]any{} // key -> {title, result}
				start := func() {
					for token == "" {
						r := c.Do(context.Background(), "POST", "/v1/sessions", machines[w], map[string]any{"acting_roles": map[string]string{"PA": "implementer"}})
						note("session.start", "first", r)
						if r.OK() {
							token, session = r.Body["session_token"].(string), r.Body["session_id"].(string)
						}
					}
				}
				start()
				for i := 0; i < 150; i++ {
					reqCtx, cancel := context.WithCancel(context.Background())
					if rng.IntN(3) > 0 { // two in three requests are cancelled after 0 to 4 ms
						d := time.Duration(rng.IntN(4000)) * time.Microsecond
						time.AfterFunc(d, cancel)
					}
					tk := tickets[rng.IntN(len(tickets))]
					switch op := rng.IntN(9); op {
					case 0, 1: // an idempotent create, retried until it answers
						key := fmt.Sprintf("w%d:create:%d", w, rng.IntN(30))
						body := map[string]any{"title": "ticket " + key, "idempotency_key": key}
						if rng.IntN(10) == 0 {
							body["title"] = "a different request under the same key"
						}
						path := "/v1/workspaces/PA/tickets"
						r := c.Do(reqCtx, "POST", path, token, body)
						note("ticket.create", "first", r)
						r = answered("ticket.create", "POST", path, token, body, r)
						prior, known := created[key]
						switch {
						case r.OK() && !known:
							created[key] = map[string]any{"title": body["title"], "result": r.Body}
						case r.OK() && prior["title"] != body["title"]:
							fail("ticket.create: key %s, committed with %q, answered %d to %q", key, prior["title"], r.Status, body["title"])
						case r.OK() && !sameResult(prior["result"].(map[string]any), r.Body):
							fail("ticket.create: key %s: a retry answered %s, first %v", key, r.Raw, prior["result"])
						case code(r) == "idempotency_key_reused" && known && prior["title"] == body["title"]:
							fail("ticket.create: key %s: an identical retry was refused as reused", key)
						}
					case 2:
						note("claim.take", "first", c.Do(reqCtx, "POST", "/v1/tickets/"+tk+"/claim", token, map[string]any{"ttl_s": 120}))
					case 3:
						body := map[string]any{"tickets": []string{tk}}
						if rng.IntN(2) == 0 {
							body["progress"] = map[string]any{"note": "step " + fmt.Sprint(i)}
						}
						note("claim.renew", "first", c.Do(reqCtx, "POST", "/v1/claims/renew", token, body))
					case 4: // a release, retried until it answers, then once more (A4)
						path := "/v1/tickets/" + tk + "/claim/release"
						r := c.Do(reqCtx, "POST", path, token, nil)
						note("claim.release", "first", r)
						r = answered("claim.release", "POST", path, token, nil, r)
						if r.OK() {
							again := c.Do(context.Background(), "POST", path, token, nil)
							note("claim.release", "again", again)
							again = answered("claim.release", "POST", path, token, nil, again)
							if !again.OK() || claimID(again) != claimID(r) {
								fail("claim.release: retried by its session after %s, it got %d %s", claimID(r), again.Status, again.Raw)
							}
						}
					case 5: // a takeover, retried until it answers, then once more (A4)
						cs, err := svc.ClaimsWhere(context.Background(), "c.ticket_id = ? AND c.state = 'active'", tk)
						if err != nil || len(cs) == 0 {
							break
						}
						path := "/v1/tickets/" + tk + "/claim/takeover"
						body := map[string]any{"expected_claim_id": cs[0].ID, "expected_claim_version": cs[0].Version, "reason": "stress", "force": true}
						r := c.Do(reqCtx, "POST", path, token, body)
						note("claim.takeover", "first", r)
						r = answered("claim.takeover", "POST", path, token, body, r)
						if code(r) == "claim_changed" {
							if mine, _ := svc.ClaimsWhere(context.Background(), "c.replaces = ? AND c.session_id = ? AND c.state = 'active'", cs[0].ID, session); len(mine) > 0 {
								fail("claim.takeover: its own takeover of %s stands as %s, yet a retry got claim_changed", cs[0].ID, mine[0].ID)
							}
						}
						if r.OK() {
							again := c.Do(context.Background(), "POST", path, token, body)
							note("claim.takeover", "again", again)
							again = answered("claim.takeover", "POST", path, token, body, again)
							if (!again.OK() || claimID(again) != claimID(r)) && standsAs(claimID(r), session) {
								fail("claim.takeover: retried by its session while %s stands, it got %d %s", claimID(r), again.Status, again.Raw)
							}
						}
					case 6:
						v, _, err := svc.Summary(context.Background(), tk)
						if err == nil {
							note("summary.update", "first", c.Do(reqCtx, "PATCH", "/v1/tickets/"+tk+"/summary", token, map[string]any{
								"expected_version": v, "status": fmt.Sprintf("w%d step %d", w, i)}))
						}
					case 7:
						if rng.IntN(4) == 0 {
							note("session.end", "first", c.Do(reqCtx, "POST", "/v1/sessions/x/end", token, nil))
							token = ""
							start()
						} else {
							clock.Advance(time.Duration(rng.IntN(30)) * time.Second)
							if _, err := svc.Reap(context.Background()); err != nil && problemCode(err) != "busy" {
								fail("reaper: %v", err)
							}
						}
					case 8: // a feed read, often cancelled; detached, it never interrupts a query
						after := max(0, svc.FeedHead(1)-int64(rng.IntN(40)))
						wait := rng.IntN(2)
						r := c.Do(reqCtx, "GET", fmt.Sprintf("/v1/workspaces/PA/events?after=%d&wait=%d&limit=50", after, wait), token, nil)
						note("event.read", "first", r)
						if r.OK() {
							var p core.Page
							must(json.Unmarshal(r.Raw, &p))
							for j, e := range p.Events {
								if e.Seq != after+int64(j)+1 {
									fail("event.read after %d: event %d is seq %d", after, j, e.Seq)
								}
							}
							if p.HeadSeq < p.NextAfter {
								fail("event.read after %d: head_seq %d < next_after %d", after, p.HeadSeq, p.NextAfter)
							}
						}
					}
					cancel()
				}
			}()
		}
		wg.Wait()
		srv.Close() // waits for every handler still running
		svc.Close()

		// Reopen and check the quiescent database.
		svc2, err := core.Open(context.Background(), core.Config{Engine: eng, DSN: svc.DSN(), Clock: clock})
		must(err)
		defer svc2.Close()
		keys := make([]string, 0, len(tally))
		for k := range tally {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var lines []string
		for _, k := range keys {
			lines = append(lines, fmt.Sprintf("%s=%d", k, tally[k]))
		}
		t.Logf("outcomes: %s", strings.Join(lines, "; "))
		mid := svc.Stats.MidWriteCancels()
		var timedOut, connLost, commitUnknown, busyEarly int64
		var earlyErrs []string
		svc.Stats.Read(func(st *core.Stats) {
			timedOut, connLost, commitUnknown = st.TimedOut, st.ConnLost, st.CommitUnknown
			busyEarly, earlyErrs = st.BusyEarly, append([]string(nil), st.BusyEarlyErrors...)
		})
		t.Logf("commands whose caller cancelled while they ran: %d; writes that ran over the %s time-out: %d", mid, writeTimeout, timedOut)
		if mid < 50 {
			t.Errorf("only %d cancellations landed mid-write", mid)
		}
		if timedOut < 10 {
			t.Errorf("the write time-out fired only %d times", timedOut)
		}
		if connLost != 0 || commitUnknown != 0 {
			t.Errorf("%d connections lost, %d commits of unknown outcome", connLost, commitUnknown)
		}
		if busyEarly != 0 { // B: busy only once the lock wait passed its budget, or the write time-out fired
			t.Errorf("%d busy refusals before the lock budget ran out, first: %v", busyEarly, earlyErrs[:min(3, len(earlyErrs))])
		}
		_, _, internal, _, _, ierrs := svc.Stats.Snapshot()
		if internal != 0 {
			t.Errorf("%d internal errors, first: %v", internal, ierrs[:min(3, len(ierrs))])
		}
		for _, b := range bad {
			t.Error(b)
		}
		cancelled := 0
		for k, n := range tally {
			if strings.HasSuffix(k, ": cancelled") {
				cancelled += n
			}
		}
		if cancelled < 100 {
			t.Errorf("only %d requests were cancelled", cancelled)
		}
		for _, e := range check.New(svc2).All(context.Background(), clock.NowMs()) {
			t.Error(e)
		}
	})
}

// problemCode returns an error's refusal code, or "".
func problemCode(err error) string {
	if p := core.AsProblem(err); p != nil {
		return p.Code
	}
	return ""
}
