// Command soak runs mixed concurrent operations against the spike's HTTP API
// for a number of rounds and asserts the invariants after every round:
//
//	go run ./cmd/soak -engine sqlite -rounds 10000
//	scripts/with-postgres.sh go run ./cmd/soak -engine postgres -rounds 10000
//
// Each round, every worker sends one request: a claim, renewal (some with
// progress), takeover (some from a stale version or a stale claim id, some
// forced), release, versioned summary update, idempotent create, feed read,
// session end (of any worker's session), rarely a machine revocation, or a
// reaper pass. A quarter of requests are cancelled after 0 to 3 ms; creates,
// keyed updates, takeovers and releases whose answer was lost are retried
// until answered, and an answered takeover or release is sent once more.
// Sessions last 20 minutes, so some expire and the reaper revokes their
// claims. Writes run under a 500 ms server-side time-out, and one command in
// a thousand stalls for up to a second holding the lock, so the time-out
// fires.
//
// Every refusal must be one appendix B gives that operation in that case
// (allowedRefusals and the checks in step), never a 5xx. Successes are
// checked too: an update or takeover applied only from the version it named,
// at most one effect per version, claim and key, and a retried takeover or
// release returning its result. After every round, at the round's own time,
// the per-round invariant checks run (internal/check); the full checks run
// every -full-check-every rounds and at the end. A follower on each
// workspace's feed checks that the long-poll delivers every sequence number
// in order. The soak stops at the first violation and exits non-zero.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baton/spike/internal/check"
	"baton/spike/internal/core"
	"baton/spike/internal/httpapi"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

var workspaces = []struct {
	id  int64
	key string
}{{1, "PA"}, {2, "PB"}, {3, "PC"}}

type slot struct {
	mu         sync.Mutex
	principal  string
	host       string
	role       string
	machineID  string
	machineTok string
	sessionTok string
	sessionID  string
}

func (s *slot) session() (tok, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessionTok, s.sessionID
}

// dropSession forgets the session token if it is still tok.
func (s *slot) dropSession(tok string) {
	s.mu.Lock()
	if s.sessionTok == tok {
		s.sessionTok, s.sessionID = "", ""
	}
	s.mu.Unlock()
}

type createKey struct {
	ws, key, title string
}

// committed is what the soak learnt of a key's committed request: its body
// (the title) and its answer.
type committed struct {
	title  string
	answer map[string]any
}

type worker struct {
	id      int
	rng     *rand.Rand
	slot    *slot
	held    map[string]bool
	keys    []createKey
	nextKey int
	created map[string]committed // ws/key -> the committed request
}

type soak struct {
	svc     *core.Service
	c       *httpapi.Client
	clock   *core.FakeClock
	slots   []*slot
	tickets []string
	cancelP int

	mu           sync.Mutex
	outcomes     map[string]int // "op kind: status code"
	statuses     map[string]int // "status code"
	checks       map[string]int // case checks that ran, by name
	unexpected   []string
	summaryWins  map[string]int64  // ticket@version -> the event of the update that applied
	takeoverWins map[string]string // claim@version -> the claim the takeover made
	requests     atomic.Int64
	cancelled    atomic.Int64
	reaperRuns   atomic.Int64
	stalls       atomic.Int64
	dumpOnce     sync.Once
}

func main() {
	engine := flag.String("engine", "sqlite", "sqlite or postgres (postgres reads "+testenv.PGEnv+")")
	rounds := flag.Int("rounds", 10000, "rounds to run")
	workers := flag.Int("workers", 16, "concurrent requests per round")
	seed := flag.Uint64("seed", 1, "random seed")
	fullEvery := flag.Int("full-check-every", 500, "run the full checks every n rounds (and at the end)")
	cancelPct := flag.Int("cancel-pct", 25, "percentage of requests cancelled after 0 to 3 ms")
	lockTimeout := flag.Duration("lock-timeout", 5*time.Second, "lock-wait budget before 503 busy")
	writeTimeout := flag.Duration("write-timeout", 500*time.Millisecond, "server-side time-out of a write")
	stallPermille := flag.Int("stall-permille", 1, "commands per thousand that stall holding the lock, for 0 to twice the write time-out")
	sessionTTL := flag.Duration("session-ttl", 20*time.Minute, "session lifetime (at most 24 h)")
	nonDurable := flag.Bool("non-durable", false, "skip SQLite's fullfsync on macOS (for comparison only)")
	out := flag.String("out", "", "write the JSON report to this file")
	flag.Parse()

	ctx := context.Background()
	var dsn string
	switch store.Engine(*engine) {
	case store.SQLite:
		dir, err := os.MkdirTemp("", "baton-soak-")
		fatal(err)
		defer os.RemoveAll(dir)
		dsn = filepath.Join(dir, "baton.db")
	case store.Postgres:
		admin := testenv.PGURL()
		if admin == "" {
			fatal(fmt.Errorf("%s is not set; run under scripts/with-postgres.sh", testenv.PGEnv))
		}
		var drop func()
		var err error
		dsn, drop, err = testenv.FreshPostgres(ctx, admin, "soak")
		fatal(err)
		defer drop()
	default:
		fatal(fmt.Errorf("unknown engine %q", *engine))
	}
	clock := core.NewFakeClock(core.SpikeEpoch)
	s := &soak{clock: clock, cancelP: *cancelPct, outcomes: map[string]int{}, statuses: map[string]int{}, checks: map[string]int{},
		summaryWins: map[string]int64{}, takeoverWins: map[string]string{}}
	var stallOn atomic.Bool // no stalls during set-up
	stall := func(string) {
		if stallOn.Load() && rand.IntN(2000) < *stallPermille { // two hooks per write: per mille per write
			s.stalls.Add(1)
			time.Sleep(time.Duration(rand.Int64N(int64(2 * *writeTimeout))))
		}
	}
	svc, err := core.Open(ctx, core.Config{Engine: store.Engine(*engine), DSN: dsn, Clock: clock, LockTimeout: *lockTimeout,
		WriteTimeout: *writeTimeout, SessionTTL: *sessionTTL, NonDurable: *nonDurable,
		Hooks: &core.Hooks{AfterLock: stall, BeforeCommit: stall}})
	fatal(err)
	defer svc.Close()
	s.svc = svc
	version, err := svc.DB().Version(ctx)
	fatal(err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	fatal(err)
	// inflight counts handlers still running, including those whose client
	// cancelled: their writes go on, detached from the request.
	var inflight atomic.Int64
	api := httpapi.New(svc) // recovers and counts a handler's panic
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inflight.Add(1)
		defer inflight.Add(-1)
		api.ServeHTTP(w, r)
	}), ErrorLog: log.New(errorLog{s}, "", 0)}
	go srv.Serve(ln)
	drain := func() {
		for deadline := time.Now().Add(5 * time.Second); inflight.Load() > 0 && time.Now().Before(deadline); {
			time.Sleep(100 * time.Microsecond)
		}
	}
	// A handler that hangs shows as a transport error after 60 s.
	s.c = &httpapi.Client{Base: "http://" + ln.Addr().String(), HC: &http.Client{Timeout: time.Minute,
		Transport: &http.Transport{MaxIdleConnsPerHost: 4 * *workers}}}
	s.setup(ctx, *workers)
	stallOn.Store(true)

	// Feed followers: each long-polls its workspace and checks sequence order.
	followCtx, stopFollowers := context.WithCancel(ctx)
	var followers sync.WaitGroup
	followed := make([]atomic.Int64, len(workspaces))
	for i, ws := range workspaces {
		followers.Add(1)
		go func() {
			defer followers.Done()
			var after int64
			for followCtx.Err() == nil {
				p, err := svc.LongPoll(followCtx, ws.id, after, 2*time.Second, 500)
				if err != nil {
					if followCtx.Err() == nil {
						s.bad("feed %s: %v", ws.key, err)
					}
					return
				}
				for _, e := range p.Events {
					if e.Seq != after+1 {
						s.bad("feed %s: seq %d after %d", ws.key, e.Seq, after)
					}
					after = e.Seq
				}
				followed[i].Store(after)
			}
		}()
	}

	ws := make([]*worker, *workers)
	for i := range ws {
		ws[i] = &worker{id: i, rng: rand.New(rand.NewPCG(*seed, uint64(i))), slot: s.slots[i], held: map[string]bool{}, created: map[string]committed{}}
	}
	clockRng := rand.New(rand.NewPCG(*seed, 1<<32))
	checker := check.New(svc)
	var opTime, checkTime time.Duration
	roundsRun, roundChecks, fullChecks := 0, 0, 0
	var violations []string
	var series []segment
	seg := segment{FromRound: 1}
	segStart := struct {
		requests, commits, timedOut int64
		waits                       int
		opTime                      time.Duration
	}{}
	t0 := time.Now()
	for round := 1; round <= *rounds; round++ {
		r0 := time.Now()
		var wg sync.WaitGroup
		for _, w := range ws {
			wg.Add(1)
			go func() { defer wg.Done(); s.step(ctx, w) }()
		}
		wg.Wait()
		drain() // cancelled requests' writes finish server-side
		r1 := time.Now()
		opTime += r1.Sub(r0)
		// The checks run at the round's own time: every operation in it read
		// this clock. Then leases run out: usually seconds, sometimes minutes.
		now := clock.NowMs()
		errs := checker.Round(ctx, now)
		roundChecks++
		if round%*fullEvery == 0 {
			errs = append(errs, checker.All(ctx, now)...)
			fullChecks++
		}
		if clockRng.IntN(50) == 0 {
			clock.Advance(time.Duration(180+clockRng.IntN(420)) * time.Second)
		} else {
			clock.Advance(time.Duration(clockRng.IntN(30_000)) * time.Millisecond)
		}
		checkTime += time.Since(r1)
		roundsRun = round
		for _, e := range errs {
			violations = append(violations, fmt.Sprintf("round %d: %v", round, e))
		}
		if round%1000 == 0 || round == *rounds {
			commits, _, _, _, _, _ := svc.Stats.Snapshot()
			var timedOut int64
			svc.Stats.Read(func(st *core.Stats) { timedOut = st.TimedOut })
			lw := svc.Stats.LockWaitsFrom(segStart.waits)
			reqs := s.requests.Load()
			d := opTime - segStart.opTime
			seg.ToRound = round
			seg.RequestsPerS = float64(reqs-segStart.requests) / d.Seconds()
			seg.CommitsPerS = float64(commits-segStart.commits) / d.Seconds()
			seg.LockWaitP50Ms, seg.LockWaitP99Ms, seg.LockWaitMaxMs = ms(lw.P50), ms(lw.P99), ms(lw.Max)
			seg.TimedOut = timedOut - segStart.timedOut
			var events int64
			_ = svc.DB().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&events)
			seg.EventsAtEnd = events
			series = append(series, seg)
			seg = segment{FromRound: round + 1}
			segStart.requests, segStart.commits, segStart.timedOut, segStart.waits, segStart.opTime = reqs, commits, timedOut, svc.Stats.LockWaitCount(), opTime
			fmt.Fprintf(os.Stderr, "soak %s: round %d, %s, %d requests\n", *engine, round, time.Since(t0).Round(time.Second), reqs)
		}
		var early int64
		svc.Stats.Read(func(st *core.Stats) { early = st.BusyEarly })
		if len(violations) > 0 || len(s.unexpectedSnapshot()) > 0 || early > 0 {
			break
		}
	}
	total := time.Since(t0)
	// Stop the server (it waits for running handlers), run the full checks
	// on the quiescent database, and let the followers catch up.
	shutdown, cancelShutdown := context.WithTimeout(ctx, 30*time.Second)
	_ = srv.Shutdown(shutdown)
	cancelShutdown()
	for _, e := range checker.All(ctx, clock.NowMs()) {
		violations = append(violations, fmt.Sprintf("final: %v", e))
	}
	fullChecks++
	deadline := time.Now().Add(10 * time.Second)
	for i, w := range workspaces {
		for followed[i].Load() < svc.FeedHead(w.id) && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if got, head := followed[i].Load(), svc.FeedHead(w.id); got != head {
			violations = append(violations, fmt.Sprintf("feed %s: follower at %d, head %d", w.key, got, head))
		}
	}
	stopFollowers()
	followers.Wait()

	rep := s.report(*engine, version, roundsRun, *rounds, *workers, *seed, *cancelPct, total, opTime, checkTime, roundChecks, fullChecks, violations)
	rep.WriteTimeoutMs, rep.StallPermille, rep.SessionTTLMin, rep.Durable = writeTimeout.Milliseconds(), *stallPermille, sessionTTL.Minutes(), !*nonDurable
	rep.Series = series
	b, _ := json.MarshalIndent(rep, "", "  ")
	if *out != "" {
		fatal(os.WriteFile(*out, append(b, '\n'), 0o644))
	}
	fmt.Println(string(b))
	if !rep.Pass {
		fmt.Fprintln(os.Stderr, "SOAK FAILED")
		os.Exit(1)
	}
}

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "soak:", err)
		os.Exit(2)
	}
}

// errorLog receives what net/http logs (a recovered panic, a write after the
// handler returned): each line is an unexpected error.
type errorLog struct{ s *soak }

func (l errorLog) Write(p []byte) (int, error) {
	l.s.bad("http server: %s", strings.TrimSpace(string(p)))
	return len(p), nil
}

func (s *soak) bad(format string, args ...any) {
	s.mu.Lock()
	if len(s.unexpected) < 100 {
		s.unexpected = append(s.unexpected, fmt.Sprintf(format, args...))
	}
	s.mu.Unlock()
}

func (s *soak) checked(name string) {
	s.mu.Lock()
	s.checks[name]++
	s.mu.Unlock()
}

func (s *soak) unexpectedSnapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.unexpected...)
}

// setup creates workspaces, WIP limits, six agent principals holding the
// implementer and coordinator roles, one machine per worker slot (every
// fourth slot acts as coordinator), and eight tickets per workspace.
func (s *soak) setup(ctx context.Context, n int) {
	svc := s.svc
	for _, w := range workspaces {
		fatal(svc.CreateWorkspace(ctx, w.id, w.key))
	}
	for p := 1; p <= 6; p++ {
		h := fmt.Sprintf("impl-%d", p)
		_, err := svc.AddPrincipal(ctx, h, "agent")
		fatal(err)
		for _, w := range workspaces {
			fatal(svc.AddMember(ctx, w.id, h, "implementer", "coordinator"))
		}
	}
	fatal(svc.SetWIP(ctx, 1, "workspace", "", 6))
	fatal(svc.SetWIP(ctx, 1, "role", "implementer", 4))
	fatal(svc.SetWIP(ctx, 1, "principal", "impl-1", 2))
	fatal(svc.SetWIP(ctx, 2, "workspace", "", 5))
	fatal(svc.SetWIP(ctx, 2, "principal", "impl-2", 2))
	fatal(svc.SetWIP(ctx, 3, "role", "coordinator", 2))
	for i := 0; i < n; i++ {
		sl := &slot{principal: fmt.Sprintf("impl-%d", i%6+1), host: fmt.Sprintf("box-%d", i), role: "implementer"}
		if i%4 == 3 {
			sl.role = "coordinator"
		}
		var err error
		sl.machineID, sl.machineTok, err = svc.EnrolMachine(ctx, sl.principal, sl.host)
		fatal(err)
		s.slots = append(s.slots, sl)
	}
	setup, err := svc.StartSession(ctx, s.slots[0].machineTok, map[string]string{"PA": "implementer", "PB": "implementer", "PC": "implementer"})
	fatal(err)
	for _, w := range workspaces {
		for i := 0; i < 8; i++ {
			r, err := svc.CreateTicket(ctx, setup.SessionToken, w.key, core.CreateTicketIn{Title: "seed", IdempotencyKey: fmt.Sprintf("seed:%s:%d", w.key, i)})
			fatal(err)
			var tc core.TicketCreated
			fatal(r.Decode(&tc))
			s.tickets = append(s.tickets, tc.Ticket.ID)
		}
	}
	_, err = svc.EndSession(ctx, setup.SessionToken, "setup done")
	fatal(err)
}

// allowedRefusals lists, per operation, the refusals appendix B gives it in
// this soak ("status code"). Any session may be ended by another worker, or
// expire, and machines are revoked, so every operation of a session may get
// 401 session_ended or token_revoked; every write may get a retryable 503
// busy, but only once its lock wait passed the budget or the write time-out
// fired (the service counts any other busy, and the report fails on it). step adds the case rules: an
// identical keyed retry is never refused as reused, a coordinator is never
// refused a takeover on authority, a retried takeover or release returns its
// result.
var allowedRefusals = map[string][]string{
	"session.start":  {"401 token_revoked", "503 busy"},
	"session.end":    {"401 session_ended", "401 token_revoked", "503 busy"},
	"claim.take":     {"409 claim_held", "409 wip_limit_reached", "401 session_ended", "401 token_revoked", "503 busy"},
	"claim.renew":    {"409 not_holder", "409 claim_lost", "409 claim_expired", "409 idle", "401 session_ended", "401 token_revoked", "503 busy"},
	"claim.release":  {"409 not_holder", "409 claim_lost", "409 claim_expired", "401 session_ended", "401 token_revoked", "503 busy"},
	"claim.takeover": {"409 claim_changed", "409 claim_held", "409 wip_limit_reached", "403 role_not_held", "401 session_ended", "401 token_revoked", "503 busy"},
	"summary.update": {"409 version_conflict", "401 session_ended", "401 token_revoked", "503 busy"},
	"ticket.create":  {"422 idempotency_key_reused", "401 session_ended", "401 token_revoked", "503 busy"},
	"event.read":     {"401 session_ended", "401 token_revoked"},
}

var allowed = func() map[string]map[string]bool {
	m := map[string]map[string]bool{}
	for op, codes := range allowedRefusals {
		m[op] = map[string]bool{}
		for _, c := range codes {
			m[op][c] = true
		}
	}
	return m
}()

// resultCode returns a refusal's code, looking inside a renewal's results.
func resultCode(r httpapi.Result) string {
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

// record classifies one result of op ("first", "retry" or "again" attempt)
// against op's allowed refusals; it returns its refusal code ("" on success
// or cancellation).
func (s *soak) record(op, attempt string, r httpapi.Result) string {
	s.requests.Add(1)
	label := op
	if attempt != "first" {
		label += " " + attempt
	}
	if r.Cancelled {
		s.cancelled.Add(1)
		s.mu.Lock()
		s.outcomes[label+": cancelled"]++
		s.mu.Unlock()
		return ""
	}
	if r.Err != nil {
		s.bad("%s: transport: %v", label, r.Err)
		return ""
	}
	code := ""
	key := fmt.Sprint(r.Status)
	if !r.OK() {
		code = resultCode(r)
		key += " " + code
		if !allowed[op][key] {
			s.bad("%s: %s, not a refusal appendix B gives it: %s", label, key, r.Raw)
		}
	}
	s.mu.Lock()
	s.outcomes[label+": "+key]++
	s.statuses[key]++
	s.mu.Unlock()
	return code
}

// answer sends a request, then, while it is cancelled or busy, resends the
// identical request on an uncancelled context after a short back-off (a
// client honouring retry_after_ms, shortened), until it is answered. One
// still unanswered after 30 s is reported, not retried for ever.
func (s *soak) answer(ctx context.Context, op, method, path, token string, body any) (httpapi.Result, string) {
	r := s.c.Do(ctx, method, path, token, body)
	code := s.record(op, "first", r)
	deadline := time.Now().Add(30 * time.Second)
	for r.Cancelled || code == "busy" {
		if time.Now().After(deadline) {
			s.bad("%s %s: still %s after retrying for 30 s", method, path, code)
			s.dumpOnce.Do(func() { // what holds the lock: every goroutine, once, on stderr
				fmt.Fprintln(os.Stderr, "soak: a request was busy for 30 s; goroutines:")
				_ = pprof.Lookup("goroutine").WriteTo(os.Stderr, 2)
			})
			return r, code
		}
		if code == "busy" {
			time.Sleep(time.Duration(1+rand.IntN(20)) * time.Millisecond)
		}
		r = s.c.Do(context.Background(), method, path, token, body)
		code = s.record(op, "retry", r)
	}
	return r, code
}

func (s *soak) reqCtx(w *worker) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	if w.rng.IntN(100) < s.cancelP {
		time.AfterFunc(time.Duration(w.rng.IntN(3000))*time.Microsecond, cancel)
	}
	return ctx, cancel
}

// ensureSession starts a session for the worker's slot if it has none.
func (s *soak) ensureSession(w *worker) (tok, id string) {
	for attempt := 0; attempt < 5; attempt++ {
		if tok, id := w.slot.session(); tok != "" {
			return tok, id
		}
		w.slot.mu.Lock()
		mt := w.slot.machineTok
		w.slot.mu.Unlock()
		ctx, cancel := s.reqCtx(w)
		roles := map[string]string{}
		for _, ws := range workspaces {
			roles[ws.key] = w.slot.role
		}
		r := s.c.Do(ctx, "POST", "/v1/sessions", mt, map[string]any{"acting_roles": roles})
		cancel()
		s.record("session.start", "first", r)
		if r.OK() {
			w.slot.mu.Lock()
			if w.slot.machineTok == mt {
				w.slot.sessionTok, w.slot.sessionID = r.Body["session_token"].(string), r.Body["session_id"].(string)
			}
			w.slot.mu.Unlock()
			w.held = map[string]bool{}
		}
	}
	return w.slot.session()
}

func (w *worker) heldOrRandom(s *soak) string {
	if len(w.held) > 0 && w.rng.IntN(5) > 0 {
		keys := make([]string, 0, len(w.held))
		for k := range w.held {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys[w.rng.IntN(len(keys))]
	}
	return s.tickets[w.rng.IntN(len(s.tickets))]
}

var opWeights = []struct {
	op string
	w  int
}{
	{"claim.take", 88}, {"claim.renew", 64}, {"claim.takeover", 32}, {"claim.release", 32}, {"reaper", 24},
	{"summary.update", 56}, {"ticket.create", 64}, {"event.read", 24}, {"session.end", 8}, {"machine.revoke", 1},
}

func (w *worker) pick() string {
	total := 0
	for _, o := range opWeights {
		total += o.w
	}
	n := w.rng.IntN(total)
	for _, o := range opWeights {
		if n < o.w {
			return o.op
		}
		n -= o.w
	}
	return opWeights[0].op
}

// object returns body[name] as an object.
func object(body map[string]any, name string) map[string]any {
	m, _ := body[name].(map[string]any)
	return m
}

func number(m map[string]any, name string) int64 {
	f, _ := m[name].(float64)
	return int64(f)
}

func text(m map[string]any, name string) string {
	v, _ := m[name].(string)
	return v
}

// sameResult reports whether two answers carry the same result, apart from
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

// standsAs reports whether claim id is active and held by session.
func (s *soak) standsAs(ctx context.Context, id, session string) bool {
	cs, err := s.svc.ClaimsWhere(ctx, "c.id = ? AND c.state = 'active'", id)
	if err != nil {
		s.bad("read claim: %v", err)
		return false
	}
	return len(cs) == 1 && cs[0].SessionID == session
}

// step runs one operation for worker w.
func (s *soak) step(bg context.Context, w *worker) {
	op := w.pick()
	switch op {
	case "reaper":
		s.reaperRuns.Add(1)
		if _, err := s.svc.Reap(bg); err != nil {
			if p := core.AsProblem(err); p == nil || p.Code != "busy" {
				s.bad("reaper: %v", err)
			}
		}
		return
	case "machine.revoke":
		s.revoke(bg, w)
		return
	}
	tok, sid := s.ensureSession(w)
	if tok == "" {
		return
	}
	ctx, cancel := s.reqCtx(w)
	defer cancel()
	var code string
	switch op {
	case "claim.take":
		tk := s.tickets[w.rng.IntN(len(s.tickets))]
		r := s.c.Do(ctx, "POST", "/v1/tickets/"+tk+"/claim", tok, map[string]any{"ttl_s": 60 + w.rng.IntN(241)})
		if code = s.record(op, "first", r); r.OK() {
			w.held[tk] = true
		}

	case "claim.renew":
		tk := w.heldOrRandom(s)
		body := map[string]any{"tickets": []string{tk}}
		if w.rng.IntN(5) < 2 {
			body["progress"] = map[string]any{"note": fmt.Sprintf("worker %d progress", w.id)}
		}
		r := s.c.Do(ctx, "POST", "/v1/claims/renew", tok, body)
		code = s.record(op, "first", r)
		if code == "not_holder" || code == "claim_lost" || code == "claim_expired" {
			delete(w.held, tk)
		}

	case "claim.takeover":
		tk := s.tickets[w.rng.IntN(len(s.tickets))]
		cs, err := s.svc.ClaimsWhere(bg, "c.ticket_id = ? AND c.state = 'active'", tk)
		if err != nil {
			s.bad("read claim: %v", err)
			return
		}
		if len(cs) == 0 {
			return
		}
		id, v, stale := cs[0].ID, cs[0].Version, ""
		switch n := w.rng.IntN(10); {
		case n < 2 && v > 1:
			v, stale = v-1, "version" // a stale read of the version
		case n < 3: // a stale claim id: the ticket's newest ended claim, with the active claim's version
			ended, err := s.svc.ClaimsWhere(bg, "c.ticket_id = ? AND c.state <> 'active' ORDER BY c.acquired_at DESC, c.id DESC LIMIT 1", tk)
			if err == nil && len(ended) == 1 {
				id, stale = ended[0].ID, "id"
			}
		}
		path := "/v1/tickets/" + tk + "/claim/takeover"
		body := map[string]any{"expected_claim_id": id, "expected_claim_version": v, "reason": "soak takeover",
			"force": w.rng.IntN(2) == 0, "ttl_s": 60 + w.rng.IntN(241)}
		r, c := s.answer(ctx, op, "POST", path, tok, body)
		code = c
		s.checkTakeover(w, id, v, stale, r, code)
		if code == "claim_changed" { // A4: a retry of its own takeover returns its result
			s.checked("takeover refused claim_changed: not a retry of its own standing takeover")
			// A retry names the claim it took over at the version it took it
			// over from, which the takeover raised by one; the same claim at
			// another version (a stale id, say) is a different request.
			mine, err := s.svc.ClaimsWhere(bg, "c.replaces = ? AND c.session_id = ? AND c.state = 'active'", id, sid)
			prev, err2 := s.svc.ClaimsWhere(bg, "c.id = ?", id)
			if err == nil && err2 == nil && len(mine) > 0 && len(prev) == 1 && prev[0].Version == v+1 {
				s.bad("claim.takeover: its own takeover of %s at version %d stands as %s, yet it got claim_changed", id, v, mine[0].ID)
			}
		}
		if r.OK() && object(r.Body, "claim") != nil && r.Body["unchanged"] != true {
			w.held[tk] = true
			made := text(object(r.Body, "claim"), "id")
			again, c2 := s.answer(bg, op, "POST", path, tok, body) // sent once more by the same session
			s.checked("takeover sent again by its session")
			if !(again.OK() && text(object(again.Body, "claim"), "id") == made) && s.standsAs(bg, made, sid) {
				s.bad("claim.takeover: sent again while its claim %s stands, it got %d %s", made, again.Status, again.Raw)
			}
			code = c2
		}

	case "claim.release":
		tk := w.heldOrRandom(s)
		path := "/v1/tickets/" + tk + "/claim/release"
		r, c := s.answer(ctx, op, "POST", path, tok, nil)
		code = c
		delete(w.held, tk)
		if code == "not_holder" { // A4: a retry of its own release returns its result
			s.checked("release refused not_holder: not its own release")
			mine, err := s.svc.ClaimsWhere(bg, "c.ticket_id = ? AND c.session_id = ? ORDER BY c.acquired_at DESC, c.id DESC LIMIT 1", tk, sid)
			if err == nil && len(mine) == 1 && mine[0].State == "released" && mine[0].EndedBy.String == sid {
				s.bad("claim.release: its session released %s, yet it got not_holder", mine[0].ID)
			}
		}
		if r.OK() {
			released := text(object(r.Body, "claim"), "id")
			again, c2 := s.answer(bg, op, "POST", path, tok, nil)
			s.checked("release sent again by its session")
			if !(again.OK() && text(object(again.Body, "claim"), "id") == released) && c2 != "session_ended" && c2 != "token_revoked" {
				s.bad("claim.release: sent again after releasing %s, it got %d %s", released, again.Status, again.Raw)
			}
			code = c2
		}

	case "summary.update":
		tk := s.tickets[w.rng.IntN(len(s.tickets))]
		v, _, err := s.svc.Summary(bg, tk)
		if err != nil {
			s.bad("read summary: %v", err)
			return
		}
		body := map[string]any{"expected_version": v, "status": fmt.Sprintf("worker %d at %d", w.id, v)}
		keyed := w.rng.IntN(10) < 3
		path := "/v1/tickets/" + tk + "/summary"
		var r httpapi.Result
		if keyed { // a lost answer: retry the identical request
			w.nextKey++
			body["idempotency_key"] = fmt.Sprintf("w%d:sum:%d", w.id, w.nextKey)
			r, code = s.answer(ctx, op, "PATCH", path, tok, body)
		} else {
			r = s.c.Do(ctx, "PATCH", path, tok, body)
			code = s.record(op, "first", r)
		}
		if r.OK() {
			s.checkSummary(tk, v, r)
		}

	case "ticket.create":
		var k createKey
		switch n := w.rng.IntN(10); {
		case n < 7 || len(w.keys) == 0:
			w.nextKey++
			ws := workspaces[w.rng.IntN(len(workspaces))].key
			k = createKey{ws: ws, key: fmt.Sprintf("w%d:create:%d", w.id, w.nextKey), title: fmt.Sprintf("ticket from worker %d", w.id)}
			w.keys = append(w.keys, k)
		case n < 9:
			k = w.keys[w.rng.IntN(len(w.keys))] // a retry of an earlier request
		default:
			k = w.keys[w.rng.IntN(len(w.keys))]
			k.title = "a different request under the same key"
		}
		body := map[string]any{"title": k.title, "idempotency_key": k.key}
		r, c := s.answer(ctx, op, "POST", "/v1/workspaces/"+k.ws+"/tickets", tok, body)
		code = c
		s.checkCreate(w, k, r, code)

	case "event.read":
		wsi := workspaces[w.rng.IntN(len(workspaces))]
		after := max(0, s.svc.FeedHead(wsi.id)-1-int64(w.rng.IntN(60))) // behind the head: a wait returns at once
		r := s.c.Do(ctx, "GET", fmt.Sprintf("/v1/workspaces/%s/events?after=%d&wait=%d&limit=50", wsi.key, after, w.rng.IntN(2)), tok, nil)
		code = s.record(op, "first", r)
		if r.OK() {
			var p core.Page
			if err := json.Unmarshal(r.Raw, &p); err != nil {
				s.bad("event.read: %v", err)
				break
			}
			s.checked("feed page read: gap-free, head not behind")
			for j, e := range p.Events {
				if e.Seq != after+int64(j)+1 {
					s.bad("event.read %s after %d: event %d is seq %d", wsi.key, after, j, e.Seq)
					break
				}
			}
			if p.HeadSeq < p.NextAfter {
				s.bad("event.read %s after %d: head_seq %d < next_after %d", wsi.key, after, p.HeadSeq, p.NextAfter)
			}
		}

	case "session.end":
		target := s.slots[w.rng.IntN(len(s.slots))]
		ttok, _ := target.session()
		if ttok == "" {
			return
		}
		r := s.c.Do(ctx, "POST", "/v1/sessions/x/end", ttok, map[string]any{"reason": "soak"})
		if code = s.record(op, "first", r); r.OK() || code == "session_ended" || code == "token_revoked" {
			target.dropSession(ttok)
		}
		return
	}
	if code == "session_ended" || code == "token_revoked" {
		w.slot.dropSession(tok)
	}
}

// checkTakeover checks a takeover's answer: one sent with the expected claim
// id and version applied only to that claim at that version (I10), at most
// one takeover per claim and version, and another principal's claim only
// from a coordinator (A4).
func (s *soak) checkTakeover(w *worker, id string, v int64, stale string, r httpapi.Result, code string) {
	if code == "role_not_held" {
		s.checked("takeover refused on authority: caller not a coordinator")
		if w.slot.role == "coordinator" {
			s.bad("claim.takeover: a coordinator was refused role_not_held: %s", r.Raw)
		}
	}
	if stale != "" && !r.OK() {
		s.checked("stale takeover (" + stale + ") refused")
	}
	if !r.OK() || r.Body["unchanged"] == true {
		return
	}
	made, prev := object(r.Body, "claim"), object(r.Body, "previous")
	s.checked("takeover applied: to the claim and version it named, once")
	if text(prev, "id") != id || number(prev, "version") != v+1 {
		s.bad("claim.takeover: named %s at version %d, it took over %s, now at version %d (stale %q)", id, v, text(prev, "id"), number(prev, "version"), stale)
	}
	if text(prev, "principal") != w.slot.principal && w.slot.role != "coordinator" {
		s.bad("claim.takeover: %s acting as %s took over %s's claim", w.slot.principal, w.slot.role, text(prev, "principal"))
	}
	key := fmt.Sprintf("%s@%d", id, v)
	s.mu.Lock()
	prior, seen := s.takeoverWins[key]
	if !seen {
		s.takeoverWins[key] = text(made, "id")
	}
	s.mu.Unlock()
	if seen && prior != text(made, "id") {
		s.bad("claim.takeover: two takeovers of %s at version %d applied: %s and %s", id, v, prior, text(made, "id"))
	}
}

// checkSummary checks a versioned update that answered 2xx: it applied to
// the version it named, and at most one update applied per version (I10).
func (s *soak) checkSummary(tk string, v int64, r httpapi.Result) {
	s.checked("summary update applied: from the version it named, once")
	if got := number(object(r.Body, "summary"), "version"); got != v+1 {
		s.bad("summary.update: sent version %d of %s, the summary went to %d", v, tk, got)
	}
	key := fmt.Sprintf("%s@%d", tk, v)
	seq := number(r.Body, "event_seq")
	s.mu.Lock()
	prior, seen := s.summaryWins[key]
	if !seen {
		s.summaryWins[key] = seq
	}
	s.mu.Unlock()
	if seen && prior != seq {
		s.bad("summary.update: two updates from version %d of %s applied (events %d and %d)", v, tk, prior, seq)
	}
}

// checkCreate checks an idempotent create against what the soak knows of its
// key's committed request (I11, A8): the same request gets the same result,
// never 422; a different request never gets a 2xx; a key has one result.
func (s *soak) checkCreate(w *worker, k createKey, r httpapi.Result, code string) {
	id := k.ws + "/" + k.key
	prior, known := w.created[id]
	switch {
	case r.OK() && !known:
		w.created[id] = committed{title: k.title, answer: r.Body}
	case r.OK() && prior.title != k.title:
		s.bad("ticket.create: key %s, committed with %q, answered %d to %q", id, prior.title, r.Status, k.title)
	case r.OK():
		s.checked("identical keyed retry: the same result")
		if !sameResult(prior.answer, r.Body) {
			s.bad("ticket.create: key %s answered %s, and before %v", id, r.Raw, prior.answer)
		}
	case code == "idempotency_key_reused" && known && prior.title == k.title:
		s.bad("ticket.create: key %s: an identical retry was refused as reused", id)
	case code == "idempotency_key_reused" && known:
		s.checked("reused key with another body: refused")
	}
}

// revoke revokes a slot's machine and enrols a replacement.
func (s *soak) revoke(ctx context.Context, w *worker) {
	target := s.slots[w.rng.IntN(len(s.slots))]
	target.mu.Lock()
	defer target.mu.Unlock()
	if _, err := s.svc.RevokeMachine(ctx, target.machineID); err != nil {
		if p := core.AsProblem(err); p == nil || p.Status != 503 {
			s.bad("machine.revoke: %v", err)
		}
		return
	}
	for attempt := 0; ; attempt++ {
		id, tok, err := s.svc.EnrolMachine(ctx, target.principal, target.host)
		if err == nil {
			target.machineID, target.machineTok, target.sessionTok, target.sessionID = id, tok, "", ""
			break
		}
		if p := core.AsProblem(err); p == nil || p.Status != 503 || attempt == 20 {
			s.bad("machine.enrol: %v", err)
			return
		}
	}
	s.mu.Lock()
	s.outcomes["machine.revoke: 200"]++
	s.mu.Unlock()
}

// segment is one stretch of the run, normally 1,000 rounds: the database
// grows as it runs, so throughput and lock waits are reported per segment.
type segment struct {
	FromRound     int     `json:"from_round"`
	ToRound       int     `json:"to_round"`
	RequestsPerS  float64 `json:"requests_per_s"`
	CommitsPerS   float64 `json:"commits_per_s"`
	LockWaitP50Ms float64 `json:"lock_wait_p50_ms"`
	LockWaitP99Ms float64 `json:"lock_wait_p99_ms"`
	LockWaitMaxMs float64 `json:"lock_wait_max_ms"`
	TimedOut      int64   `json:"timed_out"`
	EventsAtEnd   int64   `json:"events_at_end"`
}

// Report is the soak's JSON report.
type Report struct {
	Pass            bool             `json:"pass"`
	Engine          string           `json:"engine"`
	EngineVersion   string           `json:"engine_version"`
	GoVersion       string           `json:"go_version"`
	Durable         bool             `json:"durable_commits"`
	Rounds          int              `json:"rounds"`
	RoundsRequested int              `json:"rounds_requested"`
	Workers         int              `json:"workers"`
	Seed            uint64           `json:"seed"`
	CancelPct       int              `json:"cancel_pct"`
	WriteTimeoutMs  int64            `json:"write_timeout_ms"`
	StallPermille   int              `json:"stall_permille"`
	SessionTTLMin   float64          `json:"session_ttl_min"`
	DurationS       float64          `json:"duration_s"`
	OpsTimeS        float64          `json:"ops_time_s"`
	CheckTimeS      float64          `json:"check_time_s"`
	Requests        int64            `json:"requests"`
	RequestsPerS    float64          `json:"requests_per_s_of_op_time"`
	Commits         int64            `json:"commits"`
	CommitsPerS     float64          `json:"commits_per_s_of_op_time"`
	Cancelled       int64            `json:"client_cancelled"`
	CancelledMid    int64            `json:"cancelled_mid_write"`
	Stalls          int64            `json:"stalls"`
	Busy            int64            `json:"busy_503"`
	TimedOut        int64            `json:"timed_out_503"`
	BusyEarly       int64            `json:"busy_503_before_budget"`
	ConnLost        int64            `json:"conn_lost_503"`
	CommitUnknown   int64            `json:"commit_outcome_unknown"`
	Internal        int64            `json:"internal_errors"`
	InternalErrors  []string         `json:"internal_error_samples,omitempty"`
	ReaperRuns      int64            `json:"reaper_runs"`
	ReaperExpired   int64            `json:"reaper_expired"`
	ReaperRevoked   int64            `json:"reaper_revoked"`
	LockWaitN       int              `json:"lock_wait_n"`
	LockWaitP50Ms   float64          `json:"lock_wait_p50_ms"`
	LockWaitP90Ms   float64          `json:"lock_wait_p90_ms"`
	LockWaitP99Ms   float64          `json:"lock_wait_p99_ms"`
	LockWaitMaxMs   float64          `json:"lock_wait_max_ms"`
	ByStatus        map[string]int   `json:"responses_by_status_and_code"`
	ByOp            map[string]int   `json:"responses_by_operation"`
	Checks          map[string]int   `json:"case_checks"`
	Events          map[string]int64 `json:"events_per_stream"`
	EventTypes      map[string]int64 `json:"events_by_type"`
	Series          []segment        `json:"series"`
	RoundChecks     int              `json:"round_checks"`
	FullChecks      int              `json:"full_checks"`
	Violations      []string         `json:"violations"`
	Unexpected      []string         `json:"unexpected_errors"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (s *soak) report(engine, version string, rounds, requested, workers int, seed uint64, cancelPct int,
	total, opTime, checkTime time.Duration, roundChecks, fullChecks int, violations []string) Report {
	commits, busy, internal, expired, revoked, ierrs := s.svc.Stats.Snapshot()
	lw := s.svc.Stats.LockWaits()
	r := Report{Engine: engine, EngineVersion: version, GoVersion: runtime.Version(), Rounds: rounds, RoundsRequested: requested,
		Workers: workers, Seed: seed, CancelPct: cancelPct, DurationS: total.Seconds(), OpsTimeS: opTime.Seconds(),
		CheckTimeS: checkTime.Seconds(), Requests: s.requests.Load(), Commits: commits, Cancelled: s.cancelled.Load(),
		CancelledMid: s.svc.Stats.MidWriteCancels(), Stalls: s.stalls.Load(), Busy: busy, Internal: internal, InternalErrors: ierrs,
		ReaperRuns: s.reaperRuns.Load(), ReaperExpired: expired, ReaperRevoked: revoked,
		LockWaitN: lw.N, LockWaitP50Ms: ms(lw.P50), LockWaitP90Ms: ms(lw.P90), LockWaitP99Ms: ms(lw.P99), LockWaitMaxMs: ms(lw.Max),
		RoundChecks: roundChecks, FullChecks: fullChecks, Violations: violations, Unexpected: s.unexpectedSnapshot(),
		Events: map[string]int64{}, EventTypes: map[string]int64{}}
	var early []string
	s.svc.Stats.Read(func(st *core.Stats) {
		r.TimedOut, r.ConnLost, r.CommitUnknown = st.TimedOut, st.ConnLost, st.CommitUnknown
		r.BusyEarly, early = st.BusyEarly, append([]string(nil), st.BusyEarlyErrors...)
	})
	// Appendix B gives busy only once the lock wait passed its budget; the
	// spike adds the write time-out. A busy for any other reason (SQLite
	// refusing a write at once, say) is not an expected refusal.
	for _, e := range early[:min(3, len(early))] {
		r.Unexpected = append(r.Unexpected, "503 busy before the lock budget ran out, without the write time-out: "+e)
	}
	r.RequestsPerS = float64(r.Requests) / opTime.Seconds()
	r.CommitsPerS = float64(commits) / opTime.Seconds()
	s.mu.Lock()
	r.ByStatus, r.ByOp, r.Checks = s.statuses, s.outcomes, s.checks
	s.mu.Unlock()
	ctx := context.Background()
	db := s.svc.DB().R
	if rows, err := db.QueryContext(ctx, "SELECT workspace_id, COUNT(*) FROM event GROUP BY workspace_id ORDER BY 1"); err == nil {
		for rows.Next() {
			var ws, n int64
			_ = rows.Scan(&ws, &n)
			r.Events[fmt.Sprint(ws)] = n
		}
		rows.Close()
	}
	if rows, err := db.QueryContext(ctx, "SELECT type, COUNT(*) FROM event GROUP BY type ORDER BY 1"); err == nil {
		for rows.Next() {
			var t string
			var n int64
			_ = rows.Scan(&t, &n)
			r.EventTypes[t] = n
		}
		rows.Close()
	}
	if r.Violations == nil {
		r.Violations = []string{}
	}
	if r.Unexpected == nil {
		r.Unexpected = []string{}
	}
	r.Pass = rounds == requested && len(r.Violations) == 0 && len(r.Unexpected) == 0 && internal == 0 && r.ConnLost == 0 &&
		r.CommitUnknown == 0 && r.BusyEarly == 0
	return r
}
