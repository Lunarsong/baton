// Package apitest is the API test harness (plan section 9): a world on a
// fresh database with a fake clock, the design's cast in it, and clients
// that call operations by name through the real HTTP handler.
//
//	w := apitest.New(t, engine)                    // server, fake clock, workspaces PA and PB; lead is operator, admin and owner
//	lead := w.Lead()                               // a web client: cookie, CSRF token, Origin header
//	a := w.Agent("impl-1", "box-a", "implementer") // added, enrolled with its own install id, session started
//	h := w.Human("dev-1", apitest.Member, "PA")    // another human with a web session
//	r := a.Call("ticket.transition", apitest.P{"key": "PA-1"}, body)
//	r.WantProblem(t, 403, "human_only")            // checks who_can and fix too
//
// New inserts the cast's rows directly through the store: actors,
// memberships, workspaces, connections, credentials whose secrets the harness
// keeps, and sessions; auth's identifier reads them as it reads any
// other. NewReal builds the same world through the real
// operations: setup.complete, person.create, agent.create, password.link_accept,
// member.add, connection.add, connection.enroll, connection.confirm and
// session.start. BATON_APITEST_REAL=1 makes New behave as NewReal, so no
// test passes only because of rows the operations would never write. An
// operation no feature package has bound yet answers through its stub.
//
// The server sees each client's address as the harness sends it in
// X-Forwarded-For, through the HTTP layer's own trusted-proxy rule: the
// harness's loopback peer is a trusted proxy by default (plan section 4).
package apitest

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"

	"baton/internal/app"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/registry"
	"baton/internal/search"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// The workspaces every world has.
const (
	PA = "PA"
	PB = "PB"
)

// LeadHandle is the operator's handle.
const LeadHandle = "lead"

// ClientVersion is the client version the world's agents send when they
// enrol and start sessions: the CLI's own (cli.Version), which a database
// whose minimum client version is the CLI's accepts.
const ClientVersion = "0.2.0-dev"

// SkipForNew lists the check groups a world built by New skips: its
// identity, member and config rows were inserted, so they have no events
// (plan section 9). The packages that register those checks name their
// groups so.
var SkipForNew = []string{"identity", "member", "config"}

// World is one server on a fresh database, with its cast.
type World struct {
	T      testing.TB
	Engine store.Engine
	App    *app.App
	// Clock is the fake clock every write reads. Its Advance keeps the
	// cast's live sessions seen; Idle moves time with no one seen.
	Clock *Clock
	// URL is the server's public URL: http://127.0.0.1:PORT.
	URL string

	server   *httptest.Server
	store    *store.Store
	registry *registry.Registry

	mu          sync.Mutex
	ws          map[string]int64  // workspace ids by key
	actors      map[string]string // actor ids by handle
	passwords   map[string]string // humans' passwords by handle, in a real world
	lead        *Client
	connections int
	allowInt    bool
	real        bool            // built through the real operations
	skip        []string        // check groups whose rows a real world still inserts
	dataDir     string          // the server's data directory
	cfg         config.Config   // the server's configuration
	built       map[string]bool // whether a feature module binds an operation
}

// New builds a world on engine: the app as baton serve builds it, with a
// fake clock at clock.TestEpoch, serving on a loopback port; workspaces PA
// and PB with the Basic workflow, PA declaring the labels checkout and docs;
// and lead, an operator who is admin with role owner of both, signed in.
// It fails the test at once when the app does not serve the API.
//
// At cleanup it fails the test if the server answered any request with
// 500 internal, unless AllowInternal was called.
func New(t testing.TB, engine store.Engine, opts ...Option) *World {
	t.Helper()
	if os.Getenv(RealEnv) == "1" {
		return NewReal(t, engine, opts...)
	}
	w := start(t, engine, false, opts)
	w.insertWorkspaces(context.Background())
	w.lead = w.newHuman(context.Background(), LeadHandle, Admin, true, []string{"owner"}, PA, PB)
	return w
}

// RealEnv set to 1 makes New behave as NewReal.
const RealEnv = "BATON_APITEST_REAL"

// Option changes how a world is built.
type Option func(*options)

type options struct {
	hooks         *core.Hooks
	modules       []any
	drop          map[string]bool
	implicitProxy bool
	config        []func(*config.Config)
	log           io.Writer
	firstWS       int64
}

// WorkspaceIDsFrom gives the world's workspaces ids from n on, so a test
// can measure rows whose ids have several digits: PA n and PB n+1, or, in
// a world built through the real operations, where setup's own workspace
// takes n, PA n+1 and PB n+2. A test reads the ids with WS.
func WorkspaceIDsFrom(n int64) Option { return func(o *options) { o.firstWS = n } }

// ImplicitProxyTrust serves the world with the default loopback trust, as
// baton serve has it without --trusted-proxy: an address a client names in
// X-Forwarded-For is then marked as named by a local process (finding
// r-11).
func ImplicitProxyTrust() Option { return func(o *options) { o.implicitProxy = true } }

// WithConfig changes the server's configuration after the world's own
// defaults: a public URL other than the loopback one it listens on, the
// forwarding header, the long-poll cap. The world's web clients send the
// public URL's origin, and its session cookie under the name that URL
// gives it.
func WithConfig(f func(*config.Config)) Option {
	return func(o *options) { o.config = append(o.config, f) }
}

// WithLog sends the server's log to w, as text, instead of discarding it.
func WithLog(w io.Writer) Option { return func(o *options) { o.log = w } }

// WithHooks gives core's test-only pause points to the world's engine.
func WithHooks(h *core.Hooks) Option { return func(o *options) { o.hooks = h } }

// WithModule adds a feature module (a deps.Module) to the app, after the
// others and before the stubs are bound, leaving out the modules named in
// replacing: a test binds a fake handler for an operation another work
// package owns.
func WithModule(m any, replacing ...string) Option {
	return func(o *options) {
		o.modules = append(o.modules, m)
		for _, n := range replacing {
			o.drop[n] = true
		}
	}
}

// start builds the app and serves it, with no cast.
func start(t testing.TB, engine store.Engine, real bool, opts []Option) *World {
	t.Helper()
	o := &options{drop: map[string]bool{}}
	for _, f := range opts {
		f(o)
	}
	ctx := context.Background()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	cfg := config.Default()
	// Each client's address comes as X-Forwarded-For from loopback, as from
	// a proxy the operator named (--trusted-proxy), so it is believed as
	// the client's own; a test that wants the default trust says so
	// (ImplicitProxyTrust).
	cfg.TrustedProxiesExplicit = !o.implicitProxy
	cfg.Data = t.TempDir()
	cfg.Listen = ln.Addr().String()
	cfg.PublicURL = url
	cfg.NonDurable = true
	// A13's rate limits are off: a world's clock stands still while a test
	// sends hundreds of calls. A test of the limits turns them on
	// (WithConfig).
	cfg.RateRequests, cfg.RateWrites = 0, 0
	if engine == store.Postgres {
		cfg.DatabaseURL = testenv.MigratedDSN(t, engine)
	}
	// The limits on one read and one write (5 s and 15 s) are ten times as
	// long: under the race detector, or on a computer that stalls, a test
	// would meet them, which it does not test. One that tests a limit sets
	// its own.
	cfg.ReadTimeout *= 10
	cfg.WriteTimeout *= 10
	for _, f := range o.config {
		f(&cfg)
	}
	if cfg.Engine() == string(store.SQLite) {
		testenv.MigratedSQLite(t, cfg.DSN())
	}
	fake := clock.NewFake(clock.TestEpoch)
	w := &World{T: t, Engine: engine, URL: url, ws: map[string]int64{}, actors: map[string]string{}, passwords: map[string]string{}, real: real,
		dataDir: cfg.Data, cfg: cfg, built: map[string]bool{}}
	w.Clock = &Clock{Fake: fake, w: w}

	all := app.Modules()
	mods := all[:0]
	for _, m := range all {
		if !o.drop[m.Name] {
			mods = append(mods, m)
		}
	}
	mv := reflect.ValueOf(&mods).Elem()
	for _, m := range o.modules {
		mv.Set(reflect.Append(mv, reflect.ValueOf(m)))
	}
	logTo := io.Discard
	if o.log != nil {
		logTo = o.log
	}
	a, err := app.New(ctx, cfg, app.Options{Clock: fake, Modules: mods, Hooks: o.hooks, Logger: slog.New(slog.NewTextHandler(logTo, nil))})
	if err != nil {
		ln.Close()
		t.Fatalf("apitest: the app does not start: %v", err)
	}
	w.App, w.store, w.registry = a, a.Deps.Store, a.Registry
	if len(a.Registry.Specs()) == 0 {
		a.Close()
		ln.Close()
		t.Fatalf("apitest: the app declares no operations: internal/app does not yet wire the API contract and the HTTP layer (surface.go)")
	}
	if o.firstWS > 0 {
		w.exec(ctx, "UPDATE instance SET next_workspace_id = ? WHERE id = 1", o.firstWS)
	}
	w.server = &httptest.Server{Listener: ln, Config: &http.Server{Handler: a.Handler()}}
	w.server.Start()
	t.Cleanup(w.close)
	return w
}

// OpenReadOnly opens the world's database as baton audit verify does,
// beside its running server: read only, with no instance lock and no
// migration. The store is closed at the test's end.
func (w *World) OpenReadOnly(t testing.TB) *store.Store {
	t.Helper()
	st, err := app.OpenStoreReadOnly(context.Background(), w.cfg)
	if err != nil {
		t.Fatalf("apitest: opening the database read-only: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// Config returns the world's server's configuration.
func (w *World) Config() config.Config { return w.cfg }

func (w *World) close() {
	w.server.Close()
	if w.App != nil {
		internal, _, msgs := w.App.Deps.Core.Stats.Failures()
		if internal > 0 && !w.allowInt {
			say := w.T.Errorf
			if w.T.Failed() {
				say = w.T.Logf // why, where the test told only of the 500
			}
			say("apitest: the server answered %d requests with 500 internal: %v", internal, msgs)
		}
		w.App.Close()
	}
}

// AllowInternal lets the world's requests end in 500 internal without
// failing the test: a test that calls an operation's stub on purpose.
func (w *World) AllowInternal() { w.allowInt = true }

// Registry returns the operation registry the server was built from.
func (w *World) Registry() *registry.Registry { return w.registry }

// Store returns the world's database.
func (w *World) Store() *store.Store { return w.store }

// WS returns a workspace's id by its key: one of the cast's, or any other
// the database holds, such as the one setup made.
func (w *World) WS(key string) int64 {
	w.T.Helper()
	w.mu.Lock()
	id, ok := w.ws[key]
	w.mu.Unlock()
	if ok {
		return id
	}
	if err := w.store.R.QueryRowContext(context.Background(), "SELECT id FROM workspace WHERE key = ?", key).Scan(&id); err != nil {
		w.T.Fatalf("apitest: no workspace %s: %v", key, err)
	}
	return id
}

// ActorID returns an actor's id by its handle.
func (w *World) ActorID(handle string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.actors[handle]
	if !ok {
		w.T.Fatalf("apitest: no actor %s", handle)
	}
	return id
}

// Lead returns lead's web client.
func (w *World) Lead() *Client { return w.lead }

// Check runs every invariant check of the app on the world's database, and
// holds every text's folded copy to the text, skipping the groups a world
// built by New has no events for, and fails the test on a violation.
func (w *World) Check(t testing.TB) {
	t.Helper()
	skip := w.skipped()
	for _, c := range w.App.Checks() {
		if skip[c.Group] {
			continue
		}
		if err := c.Run(context.Background(), w.store.R); err != nil {
			t.Errorf("check %q: %v", c.Name, err)
		}
	}
	if err := search.Consistent(context.Background(), w.store.R); err != nil {
		t.Error(err)
	}
}

// Audit runs baton audit verify (app.AuditVerify) on a read-only open of
// the world's database, as the command does beside a running server, and
// fails the test on a stream whose chain does not verify or a check that
// fails, but for the groups Check skips.
func (w *World) Audit(t testing.TB) {
	t.Helper()
	r, err := app.AuditVerify(context.Background(), w.OpenReadOnly(t), w.cfg)
	if err != nil {
		t.Fatalf("app.AuditVerify: %v", err)
	}
	skip := w.skipped()
	for _, s := range r.Streams {
		if s.Err != nil {
			t.Errorf("audit: the %s stream: %v", s.Name, s.Err)
		}
	}
	for _, c := range r.Checks {
		if c.Err != nil && !skip[c.Group] {
			t.Errorf("audit: check %q: %v", c.Name, c.Err)
		}
	}
}

// skipped is the check groups Check and Audit skip: a world built by New
// has no events for SkipForNew's rows, and a real world none for the
// groups whose rows it still inserts.
func (w *World) skipped() map[string]bool {
	skip := map[string]bool{}
	if !w.real {
		for _, g := range SkipForNew {
			skip[g] = true
		}
	}
	for _, g := range w.skip {
		skip[g] = true
	}
	return skip
}

// RunJob runs one module's scheduled job once by name (the server's
// scheduler does not run in a world): the session sweep, the touch-table
// flush.
func (w *World) RunJob(t testing.TB, name string) {
	t.Helper()
	for _, m := range w.App.Modules {
		if m.Jobs == nil {
			continue
		}
		for _, j := range m.Jobs(w.App.Deps) {
			if j.Name == name {
				if err := j.Run(context.Background()); err != nil {
					t.Fatalf("job %s: %v", name, err)
				}
				return
			}
		}
	}
	t.Fatalf("apitest: no module has a job %q", name)
}

// exec runs one statement on the writer pool, failing the test on error.
func (w *World) exec(ctx context.Context, q string, args ...any) sql.Result {
	w.T.Helper()
	res, err := w.store.W.ExecContext(ctx, q, args...)
	if err != nil {
		w.T.Fatalf("apitest: %v\n%s", err, q)
	}
	return res
}

// insertWorkspaces adds PA and PB with the Basic config, normalised as
// workspace.create stores it, but for claim_moves and release_moves_back,
// left off (absent) as in a workspace made before them: a test that wants
// a claim or a release to move its ticket turns them on (FlowMovesOn).
func (w *World) insertWorkspaces(ctx context.Context) {
	t := w.T
	now := w.Clock.NowMs()
	basic := workflow.Basic()
	basic.ClaimMoves, basic.ReleaseMovesBack = nil, nil
	b, err := canon.Marshal(workflow.Normalise(basic))
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(b)
	var next int64
	if err := w.store.R.QueryRowContext(ctx, "SELECT next_workspace_id FROM instance WHERE id = 1").Scan(&next); err != nil {
		t.Fatal(err)
	}
	for i, ws := range []struct {
		key, name string
		labels    []string
	}{{PA, "Project A", []string{"checkout", "docs"}}, {PB, "Project B", nil}} {
		id := next + int64(i)
		w.exec(ctx, `INSERT INTO workspace (id, key, name, config, config_version, next_ticket_no, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, 1, 1, ?, 'system', ?, 'system')`, id, ws.key, ws.name, withLabels(t, cfg, ws.labels), now, now)
		for v := 1; v <= 2; v++ { // the lint's rulesets, as workspace.create records them
			w.exec(ctx, `INSERT INTO lint_ruleset (workspace_id, version, defaults_version, rules_hash, created_seq, created_at)
				VALUES (?, ?, ?, '', 0, ?)`, id, v, v, now)
		}
		w.ws[ws.key] = id
	}
	w.exec(ctx, "UPDATE instance SET next_workspace_id = ? WHERE id = 1", next+2)
}

// withLabels returns the canonical config with its labels replaced.
func withLabels(t testing.TB, cfg string, labels []string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(cfg), &m); err != nil {
		t.Fatalf("apitest: the Basic config: %v", err)
	}
	list := []any{}
	for _, l := range labels {
		list = append(list, l)
	}
	m["labels"] = list
	b, err := canon.Marshal(m)
	if err != nil {
		t.Fatalf("apitest: the Basic config: %v", err)
	}
	return string(b)
}

// rolesJSON is a canonical list of role labels.
func rolesJSON(t testing.TB, roles []string) string {
	t.Helper()
	list := []any{}
	for _, r := range roles {
		list = append(list, r)
	}
	b, err := canon.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// idsJSON is a canonical list of workspace ids.
func idsJSON(t testing.TB, ids []int64) string {
	t.Helper()
	list := []any{}
	for _, id := range ids {
		list = append(list, id)
	}
	b, err := canon.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// actingJSON is a session's acting roles: workspace id to role.
func actingJSON(t testing.TB, roles map[int64]string) string {
	t.Helper()
	m := map[string]any{}
	for id, r := range roles {
		m[strconv.FormatInt(id, 10)] = r
	}
	b, err := canon.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// FlowMovesOn turns workspace ws's claim_moves and release_moves_back on,
// as a new workspace has them.
func (w *World) FlowMovesOn(t testing.TB, ws string) {
	w.EditConfig(t, ws, func(cfg map[string]any) { cfg["claim_moves"], cfg["release_moves_back"] = true, true })
}
