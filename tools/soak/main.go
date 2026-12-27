// Command soak runs slice 1's operations concurrently over HTTP against one
// Baton server for a number of rounds, and checks the invariants after every
// round (plan section 9, in the slice 0 spike's pattern):
//
//	go run ./tools/soak -engine sqlite -rounds 10000
//	scripts/with-postgres.sh go run ./tools/soak -engine postgres -rounds 10000
//
// The world is built through the real operations: setup.complete,
// workspace.create, config.change, person.create, agent.create,
// password.link_accept, member.add, connection.add, connection.enroll,
// connection.confirm, auth.login and session.start. Its workers are human
// web sessions (lead, an operator and admin; dev-1, a member) and agent
// sessions of impl-1 and impl-2, each on two connections, several sessions
// to a connection.
//
// Each round, every worker sends one request: a keyed ticket.create (some
// resent, some reusing a key with another body, some naming an undeclared
// label); a versioned ticket.update (some stale, some an agent changing the
// human-only priority, some naming an undeclared label or a non-member); a
// ticket.transition (legal moves, moves with missing fields, moves no edge
// allows, agents on human-only edges, humans approving, closing and
// reopening, some stale); event.read, ticket.get, ticket.list or board.get;
// a session start (some with a role the agent does not hold; one refused at
// its connection's bound of live sessions is tried again after lead revokes
// the sessions whose starts were cancelled; after every round, no
// connection holds more live sessions than that bound) or end (of any agent's
// session); a pass of the server's scheduled jobs (the unseen
// session sweep, the touch-table flush); and rarely a connection revocation
// and re-enrolment. Slice 2a adds (entries.go): contended summary.update
// (stale, emptying a required goal, verified without evidence, an edit of
// nothing); entry.append of every type, evidence racing on two keys per
// ticket, and decision entries, refused to every caller; entry.set_state
// races (resolve, decline, withdraw, supersede, moves a type lacks or an
// entry already closed); entry.list and ticket.get?view=current reads; and
// moves that need a goal, an agent's summary edit, a hand-off (PB's review
// edge), no open blocker findings or questions, or room in a column's WIP
// limit, three in four carrying the summary edit they need. A quarter of
// requests are cancelled after 0 to 3 ms; keyed writes whose answer was
// lost or busy are resent until answered. Slice 2b adds (decisions.go):
// decision requests raised by agents and humans, blocking pool tickets,
// superseding decisions in force, or with a default and a deadline the
// fake clock reaches (a drill kind with no minimum deadline); amends;
// answers racing on the same requests, from agents (refused on every
// human-only request) and humans (with words a normaliser would rewrite,
// delegations, finals, overrides, ratifications); batches, some sent twice;
// agents' queues; moves blocked by open decision waits; and the deadline
// job among the scheduled jobs. The slice 2b follow-up adds (followup.go):
// proposals of box-p's scopes and of new agents, withdrawn by their
// proposers and approved (by sending the operation itself) or denied by
// humans, racing; enrolment requests from the agents' own addresses,
// approved with the user code or denied by humans, racing, then polled and
// picked up by devices, racing, as the fake clock runs them out; and grants
// of a few uses each, which agents' sessions race to use up, and which
// lead revokes, with what they made or without. Slice 2c adds (waits.go):
// ticket, actor, role and external waits added to pool tickets, some
// closing a loop; actor, role and external waits closed by either party or
// a person, withdrawn by their adder and cancelled by people; items added
// for the sender and the roles, ticked with and without evidence, dropped
// and reopened; and links and parents between pool tickets, some closing a
// loop; all racing the pool's moves, closes and reopens. After every round
// the app's wait, item and link checks run. Slice 4 adds (attach.go):
// uploads of pictures whose bytes other workers upload at the same time,
// of logs, some holding a word a rule may refuse, and of logs always
// refused; withdrawals, their own and others'; notes citing the same
// pictures, and notes holding a rule's word; decisions whose options show
// a ticket's pictures; and lead's rules for those words, added and
// removed, and redactions of pictures and notes, all racing. After every
// round: nothing cites an attachment withdrawn, or redacted before the
// citing write; nothing holding a word was written while its rule was
// active; one blob per workspace and hash; and the app's attachment
// checks, with the attachment_ref rescan every 20 rounds. Slice 2d adds
// (remap.go), in a workspace of its own whose workflow the races change:
// a state removed with a state map, or with none (refused while it holds
// tickets), raced by moves and hand-offs into it, each order counted;
// awaits_human turned on and off on it while it holds tickets; people
// approving the tickets a remap put in a state that awaits them; and after
// every round the app's config checks (every ticket in a state its config
// has, every remap after its config.changed). At the end, one change
// remaps 1,000 tickets, the most one change moves, timed into the report.
// Slice 3 adds (claims.go): PA and PB with a five-minute lease, a limit of
// six live claims each and two for impl-2, and no review_by_other (its
// guard has tests of its own); agents' claims taken, some with a move,
// renewed, some with a note, and released, some parking; people's
// takeovers, some forced, and breaks of live claims; sessions ended
// holding claims, a third abandoning them; the reaper among the scheduled
// jobs as the fake clock runs leases out; and every agent's move, summary
// edit and hand-off judged against the lease (stage 8) and requires_claim
// (stage 10), PW's agents moving into staging under a claim, refused at
// the Basic seed's workspace limit PW keeps (R480). After every
// round: at most one active claim per ticket (I5); every claim taken by
// one event and ended by at most one, an expiry at its lease's end, and no
// active claim of an ended session (I7); agents' live claims within the
// limits, a person's counted against none (I9); and no active claim on a
// closed or done ticket (I17).
// Writes run under a 500 ms server-side time-out, and one command in a
// thousand stalls up to a second holding the lock, so the time-out fires.
// A fake clock moves 0 to 30 s a round and 3 to 10 minutes about every 50
// rounds, so session tokens reach their 24 hours and end.
//
// Every answer is checked as it comes: each refusal is a code its operation
// declares, and the one that case calls for (computed from the ticket as
// read before the call; when another writer changed the ticket meanwhile,
// only a version conflict, or an agent's human_only, may answer); no 5xx but
// a write's busy after the budget or the write time-out, and a read's busy,
// retryable, which the report counts (busy_reads_503); every 403 names who_can;
// each success applied from the version it named, at most once per ticket
// and version (and per summary version); an identical keyed retry gets its
// first answer; and the event a success recorded names the session that
// sent it, with its host label. A move's answer is predicted from the
// ticket's facts read in one transaction before it (facts.go); an answer
// that differs is accepted only when a second reading, or the events
// recorded between the reading and the write, show a change by another
// writer that explains it. After every round, at the round's own
// time: every chain verifies, head first; one effect per idempotency key;
// at most one current evidence entry per ticket and key, every
// superseded_by naming a newer entry of the same ticket; one effective
// answer per decision, one decision per proposal and per enrolment
// request, an approved request with exactly one connection, no token for it
// without its pickup, no grant used past its max_count, no open wait on
// a closed ticket, no decision
// superseded twice, defaults by the system only, without words, where
// agents may answer and never early, no agent's answer to a human-only
// request, and every answer and decision entry byte-identical to the event
// and answer that wrote it; no internal error and no busy before the
// budget; every ticket's profile and signal rows equal to its sources,
// and each workspace's postings to a rebuild's (similar_consistent). The
// find step's part (find.go) runs after the workers, in PA and PB by
// turns: three agents racing to file one failure by one new fingerprint
// (one files, the others are refused listing it), a person's unmerge of
// the previous round's merge and a person's merge of the race's ticket,
// with similar_consistent after each. Every -full-check-every rounds and
// at the end: every invariant check the app registers, rows against their
// events included.
// A follower long-polls each workspace's feed and checks that every
// sequence number arrives once and in order; a feed read answered busy it
// sends again, as the web does, and the report counts those
// (follower_busy_retries). The soak stops at the first
// violation and exits non-zero.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baton/internal/app"
	"baton/internal/check"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/search"
	"baton/internal/similar"
	"baton/internal/testenv"
)

// options are one run's settings: main's flags, or a test's.
type options struct {
	engine            string // sqlite or postgres
	databaseURL       string // postgres: the database the run uses
	rounds            int
	workers           int
	seed              uint64
	fullEvery         int
	cancelPct         int
	lockTimeout       time.Duration
	writeTimeout      time.Duration
	remapWriteTimeout time.Duration
	stallPermille     int
	nonDurable        bool
	remapAtCap        bool  // after the rounds, time a remap of atCap tickets
	setupFault        error // a fault the set-up meets first (tests)
}

// defaults are the flags' defaults.
func defaults() options {
	return options{engine: "sqlite", rounds: 10000, workers: 16, seed: 1, fullEvery: 500, cancelPct: 25, lockTimeout: 5 * time.Second,
		writeTimeout: 500 * time.Millisecond, remapWriteTimeout: 5 * time.Second, stallPermille: 1, remapAtCap: true}
}

func main() {
	o := defaults()
	flag.StringVar(&o.engine, "engine", o.engine, "sqlite or postgres (postgres reads "+testenv.PGEnv+")")
	flag.IntVar(&o.rounds, "rounds", o.rounds, "rounds to run")
	flag.IntVar(&o.workers, "workers", o.workers, "concurrent requests per round (at least 6: a quarter are web sessions)")
	flag.Uint64Var(&o.seed, "seed", o.seed, "random seed")
	flag.IntVar(&o.fullEvery, "full-check-every", o.fullEvery, "run every invariant check every n rounds (and at the end)")
	flag.IntVar(&o.cancelPct, "cancel-pct", o.cancelPct, "percentage of requests cancelled after 0 to 3 ms")
	flag.DurationVar(&o.lockTimeout, "lock-timeout", o.lockTimeout, "lock-wait budget before 503 busy")
	flag.DurationVar(&o.writeTimeout, "write-timeout", o.writeTimeout, "server-side time-out of a write")
	flag.DurationVar(&o.remapWriteTimeout, "remap-write-timeout", o.remapWriteTimeout, "server-side time-out of the timed remap at the cap, which a 503 there fails")
	flag.IntVar(&o.stallPermille, "stall-permille", o.stallPermille, "commands per thousand that stall holding the lock, for 0 to twice the write time-out")
	flag.BoolVar(&o.nonDurable, "non-durable", o.nonDurable, "skip SQLite's fullfsync on macOS (for comparison only)")
	out := flag.String("out", "", "write the JSON report to this file")
	flag.Parse()
	if o.engine == "postgres" {
		admin := testenv.PGURL()
		if admin == "" {
			fatal(fmt.Errorf("%s is not set; run under scripts/with-postgres.sh", testenv.PGEnv))
		}
		dsn, drop, err := testenv.FreshPostgres(context.Background(), admin, "soak")
		fatal(err)
		defer drop()
		o.databaseURL = dsn
	}
	rep, err := run(o)
	fatal(err)
	b, _ := json.MarshalIndent(rep, "", "  ")
	if *out != "" {
		fatal(os.WriteFile(*out, append(b, '\n'), 0o644))
	}
	fmt.Println(string(b))
	if !rep.Pass {
		fmt.Fprintln(os.Stderr, "SOAK FAILED")
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "soak %s: %d rounds passed\n", o.engine, rep.Rounds)
}

// run runs the soak o describes on a fresh server and returns its report.
// An error is a run that could not start; a run that finds a fault
// reports it, with Pass false.
func run(o options) (Report, error) {
	if o.workers < 6 {
		return Report{}, fmt.Errorf("-workers %d: at least 6", o.workers)
	}

	ctx, stopApp := context.WithCancel(context.Background())
	defer stopApp()
	dir, err := os.MkdirTemp("", "baton-soak-")
	if err != nil {
		return Report{}, err
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Report{}, err
	}
	cfg := config.Default()
	// The soak's workers write as fast as the server lets them, which A13's
	// rate limits would slow to 120 writes a minute a credential.
	cfg.RateRequests, cfg.RateWrites = 0, 0
	// The workers' addresses come as X-Forwarded-For from loopback, as from
	// a proxy the operator named.
	cfg.TrustedProxiesExplicit = true
	cfg.Data = dir
	cfg.Listen = ln.Addr().String()
	cfg.PublicURL = "http://" + cfg.Listen
	cfg.LockTimeout, cfg.WriteTimeout, cfg.NonDurable = o.lockTimeout, o.writeTimeout, o.nonDurable
	switch o.engine {
	case "sqlite":
	case "postgres":
		if o.databaseURL == "" {
			ln.Close()
			return Report{}, fmt.Errorf("postgres: no database to run on")
		}
		cfg.DatabaseURL = o.databaseURL
	default:
		ln.Close()
		return Report{}, fmt.Errorf("unknown engine %q", o.engine)
	}

	s := &soak{cancelP: o.cancelPct, outcomes: map[string]int{}, statuses: map[string]int{}, checks: map[string]int{},
		wins: map[string]int64{}, keysSeen: map[string]int64{}}
	s.clock.ms.Store(time.Now().UnixMilli())
	var stallOn atomic.Bool // no stalls while the world is built
	stall := func(string) {
		if stallOn.Load() && rand.IntN(2000) < o.stallPermille { // two hooks a write: per mille a write
			s.stalls.Add(1)
			time.Sleep(time.Duration(rand.Int64N(int64(2 * o.writeTimeout))))
		}
	}
	logger := slog.New(slog.NewTextHandler(serverLog{s}, &slog.HandlerOptions{Level: slog.LevelWarn}))
	s.rm.writeTimeout = o.remapWriteTimeout
	remapLimit := func(op string) time.Duration {
		if op == "config.change" && s.rm.timing.Load() {
			return s.rm.writeTimeout
		}
		return 0
	}
	a, err := app.New(ctx, cfg, app.Options{Clock: &s.clock, Hooks: &core.Hooks{AfterLock: stall, BeforeCommit: stall, WriteTimeout: remapLimit}, Logger: logger})
	if err != nil {
		ln.Close()
		return Report{}, err
	}
	s.app = a
	for _, m := range a.Modules {
		if m.Jobs == nil {
			continue
		}
		for _, j := range m.Jobs(a.Deps) {
			s.jobs = append(s.jobs, job{name: m.Name + "/" + j.Name, run: j.Run})
		}
	}

	// inflight counts write handlers still running, including those whose
	// client cancelled: their writes go on, detached from the request. Reads
	// change nothing the round's checks read, and the followers' long-polls
	// are always open.
	var inflight atomic.Int64
	h := a.Handler()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			inflight.Add(1)
			defer inflight.Add(-1)
		}
		h.ServeHTTP(w, r)
	}), ErrorLog: log.New(errorLog{s}, "", 0), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	drain := func() {
		for deadline := time.Now().Add(5 * time.Second); inflight.Load() > 0 && time.Now().Before(deadline); {
			time.Sleep(100 * time.Microsecond)
		}
	}
	// A request that hangs shows as a transport error after a minute.
	s.hc = &http.Client{Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 8 * o.workers}}
	s.url = cfg.PublicURL
	if err := s.buildWorld(o); err != nil {
		_ = srv.Close()
		stopApp()
		_ = a.Close()
		return Report{}, err
	}
	stallOn.Store(true)

	// Followers: each long-polls one workspace and checks sequence order.
	followCtx, stopFollowers := context.WithCancel(ctx)
	var followers sync.WaitGroup
	followed := make([]atomic.Int64, len(s.wsKeys))
	for i, key := range s.wsKeys {
		followers.Add(1)
		go func() {
			defer followers.Done()
			s.follow(followCtx, key, &followed[i])
		}()
	}

	ws := make([]*worker, len(s.slots))
	for i := range ws {
		ws[i] = &worker{id: i, rng: rand.New(rand.NewPCG(o.seed, uint64(i)+1)), slot: s.slots[i], created: map[string]committed{}}
	}
	clockRng := rand.New(rand.NewPCG(o.seed, 1<<32))
	verifier := check.NewVerifier()
	st := a.Deps.Store
	var opTime, checkTime time.Duration
	roundsRun, roundChecks, fullChecks := 0, 0, 0
	var violations []string
	var series []segment
	seg := segment{FromRound: 1}
	var segReqs, segCommits, segTimedOut int64
	var segWaits int
	var segOp time.Duration
	finds := newFindSoak(o.seed)
	t0 := time.Now()
	for round := 1; round <= o.rounds; round++ {
		r0 := time.Now()
		var wg sync.WaitGroup
		for _, w := range ws {
			wg.Add(1)
			go func() { defer wg.Done(); s.step(w) }()
		}
		wg.Wait()
		drain() // cancelled requests' writes finish server-side
		// The find step's racing creates, merge and unmerge, each with
		// similar_consistent after it (find.go).
		found := finds.round(s, ws, round)
		r1 := time.Now()
		opTime += r1.Sub(r0)

		// The checks run at the round's own time, in one snapshot; then
		// time moves on.
		errs := s.snapshot(ctx, func(q queryer) []error {
			var errs []error
			if err := verifier.VerifyAll(ctx, q); err != nil {
				errs = append(errs, fmt.Errorf("chain: %w", err))
			}
			errs = append(errs, s.checkKeys(ctx, q, verifier)...)
			errs = append(errs, s.checkEntries(ctx, q)...)
			errs = append(errs, s.checkClaims(ctx, q)...)
			errs = append(errs, s.checkDecisions(ctx, q)...)
			errs = append(errs, s.checkFollowup(ctx, q)...)
			errs = append(errs, s.checkWaits(ctx, q)...)
			errs = append(errs, s.checkRemaps(ctx, q)...)
			errs = append(errs, s.checkAttachments(ctx, q, round)...)
			errs = append(errs, s.checkArcs(ctx, q)...)
			errs = append(errs, s.checkDocs(ctx, q)...)
			errs = append(errs, s.checkSessionBound(ctx, q)...)
			// Every ticket's derived rows equal its sources, and the
			// process's postings a rebuild's.
			if err := similar.Consistent(ctx, q, true); err != nil {
				errs = append(errs, err)
			}
			// Every text's folded copy equals the text.
			if err := search.Consistent(ctx, q); err != nil {
				errs = append(errs, err)
			}
			errs = append(errs, found...)
			if round%o.fullEvery == 0 {
				if err := check.Run(ctx, q, a.Checks()); err != nil {
					errs = append(errs, err)
				}
				fullChecks++
			}
			return errs
		})
		roundChecks++
		if round%10 == 0 {
			s.at.epoch.Add(1) // the uploads' pictures move on
		}
		if clockRng.IntN(50) == 0 {
			s.clock.Advance(time.Duration(180+clockRng.IntN(420)) * time.Second)
		} else {
			s.clock.Advance(time.Duration(clockRng.IntN(30_000)) * time.Millisecond)
		}
		checkTime += time.Since(r1)
		roundsRun = round
		for _, e := range errs {
			violations = append(violations, fmt.Sprintf("round %d: %v", round, e))
		}
		if round%1000 == 0 || round == o.rounds {
			stats := s.stats()
			lw := a.Deps.Core.Stats.LockWaitsFrom(segWaits)
			reqs := s.requests.Load()
			d := (opTime - segOp).Seconds()
			seg.ToRound = round
			seg.RequestsPerS = float64(reqs-segReqs) / d
			seg.CommitsPerS = float64(stats.Commits-segCommits) / d
			seg.LockWaitP50Ms, seg.LockWaitP99Ms, seg.LockWaitMaxMs = ms(lw.P50), ms(lw.P99), ms(lw.Max)
			seg.TimedOut = stats.TimedOut - segTimedOut
			var events int64
			_ = st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&events)
			seg.EventsAtEnd = events
			series = append(series, seg)
			seg = segment{FromRound: round + 1}
			segReqs, segCommits, segTimedOut, segWaits, segOp = reqs, stats.Commits, stats.TimedOut, a.Deps.Core.Stats.LockWaitCount(), opTime
			fmt.Fprintf(os.Stderr, "soak %s: round %d, %s, %d requests\n", o.engine, round, time.Since(t0).Round(time.Second), reqs)
		}
		if stats := s.stats(); len(violations) > 0 || len(s.unexpectedSnapshot()) > 0 || stats.BusyEarly > 0 || stats.Internal > 0 {
			break
		}
	}
	total := time.Since(t0)
	stallOn.Store(false)
	if o.remapAtCap && len(violations) == 0 && len(s.unexpectedSnapshot()) == 0 {
		s.remapTimed()
	}

	// Let the followers catch up, stop them and the server (Shutdown waits
	// for running handlers), then run every check on the quiet database.
	deadline := time.Now().Add(10 * time.Second)
	for i, key := range s.wsKeys {
		head := a.Deps.Watermark.Head(s.ws[key])
		for followed[i].Load() < head && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if got := followed[i].Load(); got != head {
			violations = append(violations, fmt.Sprintf("feed %s: the follower reached %d, the head is %d", key, got, head))
		}
	}
	stopFollowers()
	followers.Wait()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	_ = srv.Shutdown(shutdown)
	cancelShutdown()
	if err := check.Run(ctx, st.R, a.Checks()); err != nil {
		violations = append(violations, fmt.Sprintf("final: %v", err))
	}
	fullChecks++
	// Every round ran the documents' checks (docs.go).
	if ran := s.checks[docChecksRan]; ran != roundChecks {
		violations = append(violations, fmt.Sprintf("docs: the document checks ran in %d of %d rounds", ran, roundChecks))
	}

	rep := s.report(o.engine, roundsRun, o.rounds, len(ws), o.seed, o.cancelPct, total, opTime, checkTime, roundChecks, fullChecks, violations)
	rep.WriteTimeoutMs, rep.StallPermille, rep.Durable = o.writeTimeout.Milliseconds(), o.stallPermille, !o.nonDurable
	rep.Series = series
	rep.RemapAtCap = s.rm.timed
	stopApp()
	if err := a.Close(); err != nil {
		rep.Unexpected = append(rep.Unexpected, "closing the app: "+err.Error())
		rep.Pass = false
	}
	return rep, nil
}

// building is set while run builds the world, on run's goroutine: a fault
// then panics a setupFault, which buildWorld returns to run as its error,
// so a test that calls run fails alone, not with the whole test binary.
// Outside the set-up, a fault ends the process as before.
var building atomic.Bool

// setupFault carries a set-up fault from fatal to build.
type setupFault struct{ err error }

func fatal(err error) {
	if err != nil {
		if building.Load() {
			panic(setupFault{err})
		}
		fmt.Fprintln(os.Stderr, "soak:", err)
		os.Exit(2)
	}
}

// buildWorld builds the world, returning a set-up fault as its error.
func (s *soak) buildWorld(o options) (err error) {
	building.Store(true)
	defer func() {
		building.Store(false)
		if r := recover(); r != nil {
			f, ok := r.(setupFault)
			if !ok {
				panic(r)
			}
			err = f.err
		}
	}()
	fatal(o.setupFault)
	s.build(o.workers, o.seed)
	return nil
}

// fakeClock is the clock every write reads; it moves only between rounds.
type fakeClock struct{ ms atomic.Int64 }

func (c *fakeClock) NowMs() int64            { return c.ms.Load() }
func (c *fakeClock) Advance(d time.Duration) { c.ms.Add(d.Milliseconds()) }

// job is one of the server's scheduled jobs, which the soak runs itself.
type job struct {
	name string
	run  func(context.Context) error
}

// errorLog receives what net/http logs (a recovered panic, a write after
// the handler returned): each line is an unexpected error.
type errorLog struct{ s *soak }

func (l errorLog) Write(p []byte) (int, error) {
	l.s.bad("http server: %s", strings.TrimSpace(string(p)))
	return len(p), nil
}

// serverLog receives the app's log at warning and above: an error line is
// unexpected; a warning is passed on to standard error.
type serverLog struct{ s *soak }

func (l serverLog) Write(p []byte) (int, error) {
	line := strings.TrimSpace(string(p))
	if strings.Contains(line, "level=ERROR") {
		l.s.bad("server log: %s", line)
	}
	_, _ = io.WriteString(os.Stderr, line+"\n")
	return len(p), nil
}

// counters is a snapshot of core's counters.
type counters struct {
	Commits, Busy, TimedOut, BusyEarly, ConnLost, CommitUnknown, Internal, CancelledMidWrite, Undeclared int64
	InternalErrors, BusyEarlyErrors, BusyInternal                                                        []string
}

func (s *soak) stats() counters {
	var c counters
	s.app.Deps.Core.Stats.Read(func(st *core.Stats) {
		c = counters{Commits: st.Commits, Busy: st.Busy, TimedOut: st.TimedOut, BusyEarly: st.BusyEarly, ConnLost: st.ConnLost,
			CommitUnknown: st.CommitUnknown, Internal: st.Internal, CancelledMidWrite: st.CancelledMidWrite, Undeclared: st.Undeclared,
			InternalErrors: append([]string(nil), st.InternalErrors...), BusyEarlyErrors: append([]string(nil), st.BusyEarlyErrors...),
			BusyInternal: append([]string(nil), st.BusyInternal...)}
	})
	return c
}

// queryer is what the round's checks read through: the methods the reader
// pool and a read transaction on it share (store.Queryer's; tools do not
// import store).
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// snapshot runs a round's checks in one read-only transaction on the reader
// pool: a snapshot on SQLite's WAL, repeatable read on PostgreSQL, as
// `baton audit verify` reads (R190). The drain waits only for the write
// handlers already running, and gives up after 5 s; a write it misses, such
// as a cancelled request the server had not yet started, then commits
// wholly before the checks' reads or wholly after them, never between two
// of them, where a row would read as one its events do not rebuild.
func (s *soak) snapshot(ctx context.Context, fn func(q queryer) []error) []error {
	st := s.app.Deps.Store
	opts := &sql.TxOptions{ReadOnly: true}
	if st.Engine == "postgres" { // the store's Engine; tools may not import store
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := st.R.BeginTx(ctx, opts)
	if err != nil {
		return []error{fmt.Errorf("the checks' snapshot: %w", err)}
	}
	defer tx.Rollback()
	return fn(tx)
}

// checkKeys checks the round's new keyed events: one effect per
// idempotency key (I11), across rounds.
func (s *soak) checkKeys(ctx context.Context, q queryer, v *check.Verifier) []error {
	streams, err := check.Streams(ctx, q)
	if err != nil {
		return []error{err}
	}
	var errs []error
	for _, stream := range streams {
		upTo := v.Verified(stream)
		from := s.keysChecked[stream]
		if upTo <= from {
			continue
		}
		rows, err := q.QueryContext(ctx, `SELECT seq, actor_id, idempotency_key FROM event
			WHERE workspace_id = ? AND seq > ? AND seq <= ? AND idempotency_key <> ''`, stream, from, upTo)
		if err != nil {
			return append(errs, err)
		}
		for rows.Next() {
			var seq int64
			var actor, key string
			if err := rows.Scan(&seq, &actor, &key); err != nil {
				rows.Close()
				return append(errs, err)
			}
			id := fmt.Sprintf("%d/%s/%s", stream, actor, key)
			if prior, seen := s.keysSeen[id]; seen {
				errs = append(errs, fmt.Errorf("idempotency key %s took effect twice: events %d and %d", id, prior, seq))
			}
			s.keysSeen[id] = seq
		}
		rows.Close()
		if s.keysChecked == nil {
			s.keysChecked = map[int64]int64{}
		}
		s.keysChecked[stream] = upTo
	}
	return errs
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
	FakeHours       float64          `json:"fake_clock_hours"`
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
	BusyReads       int64            `json:"busy_reads_503"`
	FollowRetries   int64            `json:"follower_busy_retries"`
	Busy            int64            `json:"busy_503"`
	TimedOut        int64            `json:"timed_out_503"`
	BusyEarly       int64            `json:"busy_503_before_budget"`
	ConnLost        int64            `json:"conn_lost_503"`
	CommitUnknown   int64            `json:"commit_outcome_unknown"`
	Internal        int64            `json:"internal_errors"`
	Undeclared      int64            `json:"undeclared_codes"`
	InternalErrors  []string         `json:"internal_error_samples,omitempty"`
	BusyInternal    []string         `json:"busy_from_internal_samples,omitempty"`
	JobRuns         int64            `json:"job_passes"`
	Revocations     int64            `json:"connection_revocations"`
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
	EndReasons      map[string]int64 `json:"sessions_by_end_reason"`
	Series          []segment        `json:"series"`
	RemapAtCap      *RemapTiming     `json:"remap_at_cap,omitempty"`
	RoundChecks     int              `json:"round_checks"`
	FullChecks      int              `json:"full_checks"`
	Violations      []string         `json:"violations"`
	Unexpected      []string         `json:"unexpected_errors"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// into fills the report's counts from core's counters. Each early busy, a
// failure, joins the unexpected errors (the first three); an internal
// problem the write time-out made busy is no failure, and the report keeps
// a sample of at most 5 of their texts, which no answer carries (R289 S2).
func (c counters) into(r *Report) {
	r.Commits, r.CancelledMid, r.Busy, r.TimedOut, r.BusyEarly = c.Commits, c.CancelledMidWrite, c.Busy, c.TimedOut, c.BusyEarly
	r.ConnLost, r.CommitUnknown, r.Internal, r.Undeclared, r.InternalErrors = c.ConnLost, c.CommitUnknown, c.Internal, c.Undeclared, c.InternalErrors
	r.BusyInternal = c.BusyInternal[:min(5, len(c.BusyInternal))]
	for _, e := range c.BusyEarlyErrors[:min(3, len(c.BusyEarlyErrors))] {
		r.Unexpected = append(r.Unexpected, "503 busy before the lock budget ran out, without the write time-out: "+e)
	}
}

func (s *soak) report(engine string, rounds, requested, workers int, seed uint64, cancelPct int,
	total, opTime, checkTime time.Duration, roundChecks, fullChecks int, violations []string) Report {
	c := s.stats()
	lw := s.app.Deps.Core.Stats.LockWaitsFrom(0)
	r := Report{Engine: engine, GoVersion: runtime.Version(), Rounds: rounds, RoundsRequested: requested, Workers: workers, Seed: seed,
		CancelPct: cancelPct, FakeHours: float64(s.clock.NowMs()-s.startMs) / 3.6e6, DurationS: total.Seconds(), OpsTimeS: opTime.Seconds(),
		CheckTimeS: checkTime.Seconds(), Requests: s.requests.Load(), Cancelled: s.cancelled.Load(), Stalls: s.stalls.Load(),
		BusyReads: s.busyReads.Load(), FollowRetries: s.retries.Load(), JobRuns: s.jobRuns.Load(), Revocations: s.revocations.Load(),
		LockWaitN: lw.N, LockWaitP50Ms: ms(lw.P50), LockWaitP90Ms: ms(lw.P90), LockWaitP99Ms: ms(lw.P99), LockWaitMaxMs: ms(lw.Max),
		RoundChecks: roundChecks, FullChecks: fullChecks, Violations: violations, Unexpected: s.unexpectedSnapshot(),
		Events: map[string]int64{}, EventTypes: map[string]int64{}, EndReasons: map[string]int64{}}
	c.into(&r)
	r.RequestsPerS = float64(r.Requests) / opTime.Seconds()
	r.CommitsPerS = float64(c.Commits) / opTime.Seconds()
	s.mu.Lock()
	r.ByStatus, r.ByOp, r.Checks = s.statuses, s.outcomes, s.checks
	s.mu.Unlock()
	ctx := context.Background()
	db := s.app.Deps.Store.R
	if s.app.Deps.Store.Engine == "postgres" {
		_ = db.QueryRowContext(ctx, "SHOW server_version").Scan(&r.EngineVersion)
	} else {
		_ = db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&r.EngineVersion)
	}
	count := func(into map[string]int64, q string) {
		rows, err := db.QueryContext(ctx, q)
		if err != nil {
			r.Unexpected = append(r.Unexpected, "report: "+err.Error())
			return
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var n int64
			if rows.Scan(&k, &n) == nil {
				into[k] = n
			}
		}
	}
	count(r.Events, "SELECT CAST(workspace_id AS TEXT), COUNT(*) FROM event GROUP BY workspace_id ORDER BY 1")
	count(r.EventTypes, "SELECT type, COUNT(*) FROM event GROUP BY type ORDER BY 1")
	count(r.EndReasons, "SELECT COALESCE(end_reason, 'live'), COUNT(*) FROM session GROUP BY end_reason ORDER BY 1")
	if r.Violations == nil {
		r.Violations = []string{}
	}
	if r.Unexpected == nil {
		r.Unexpected = []string{}
	}
	r.Pass = rounds == requested && len(r.Violations) == 0 && len(r.Unexpected) == 0 && c.Internal == 0 && c.ConnLost == 0 &&
		c.CommitUnknown == 0 && c.BusyEarly == 0 && c.Undeclared == 0
	return r
}
