package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/httpapi"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/watermark"
	"baton/internal/workflow"
)

// The HTTP layer's tests run the real API (internal/api's registry, Huma,
// every layer and core) on a fresh database per engine, with a fake
// identifier in place of the auth package (plan section 12: P2 tests
// against a fake Identifier), the ticket package's real ticket operations,
// and a stub bound to every other operation, which succeeds.

var bg = context.Background()

// The cast's secrets: each names one credential the fake identifier knows.
// A cookie's CSRF token is "csrf:" and its secret.
const (
	webLead        = "web-lead"        // lead: human, operator, admin and owner of PA and PB, web session
	webDev         = "web-dev"         // dev-1: human member of PA, web session
	webView        = "web-view"        // view-1: human viewer of PA, web session
	webOut         = "web-out"         // out-1: human, member of PB only, web session
	sessImpl       = "sess-impl"       // impl-1: agent of PA, session token acting as implementer, with every token scope
	sessImplRO     = "sess-impl-ro"    // impl-1's session whose token has the read scope only
	sessNoRole     = "sess-no-role"    // impl-1's session acting as reviewer, a role it does not hold
	cliLead        = "cli-lead"        // lead's human CLI session token
	connectionImpl = "connection-impl" // impl-1's connection token
	personalLead   = "personal-lead"   // lead's personal token
	setupLink      = "setup-link"      // a setup link
	enrolCode      = "enrol-code"      // an enrolment code
	sessDead       = "sess-dead"       // impl-1's ended session: 401 session_ended
	connectionDead = "connection-dead" // a revoked connection token: 401 token_revoked
)

// fakeID is the identifier: it knows the cast's secrets. It reads the
// cookie first when one is present, as a naive identifier would, so that
// the HTTP layer's rule that Authorization hides the cookie shows. It
// records every credential input it is given.
type fakeID struct {
	mu     sync.Mutex
	actors map[string]core.Actor
	seen   []core.CredentialInput
}

func (f *fakeID) Identify(_ context.Context, _ store.Queryer, in core.CredentialInput) (*core.Actor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, in)
	secret, cookie := in.Cookie, true
	if secret == "" {
		secret, cookie = in.Bearer, false
	}
	switch secret {
	case "":
		return nil, problem.Unauthenticated("The request carries no credential.")
	case sessDead:
		return nil, problem.SessionEnded("s_dead", "connection_revoked")
	case connectionDead:
		return nil, problem.TokenRevoked("")
	}
	a, ok := f.actors[secret]
	if !ok || (cookie != (a.Cred == core.CredWebSession)) {
		return nil, problem.Unauthenticated("The credential is not known.")
	}
	if cookie && in.Method != http.MethodGet && in.CSRF != "csrf:"+secret {
		return nil, problem.CSRFFailed("A cookie's write needs its CSRF token.")
	}
	a.Roles = copyRoles(a.Roles)
	return &a, nil
}

func (f *fakeID) Recheck(context.Context, *core.Cmd) error { return nil }

// last returns the credential input of the latest identification.
func (f *fakeID) last() core.CredentialInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.seen) == 0 {
		return core.CredentialInput{}
	}
	return f.seen[len(f.seen)-1]
}

func (f *fakeID) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.seen)
}

func copyRoles(m map[int64]string) map[int64]string {
	if m == nil {
		return nil
	}
	out := map[int64]string{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// world is one served API on a fresh database.
type world struct {
	t      *testing.T
	engine store.Engine
	st     *store.Store
	reg    *registry.Registry
	core   *core.Engine
	sec    *core.MemSecEvents
	id     *fakeID
	clock  *clock.Fake
	url    string
	srv    *httptest.Server
	client *http.Client
	ws     map[string]int64
	ids    map[string]string // actor ids by handle

	allowInternal bool
}

type options struct {
	hooks        *core.Hooks
	trusted      []netip.Prefix
	proxyHeader  string
	devOrigins   []string
	cliDir       string
	publicURL    func(served string) string
	writeTimeout time.Duration
	answer       func(*registry.Spec) error
	bind         []func(r *registry.Registry)
	logger       *slog.Logger
}

type option func(*options)

func withHooks(h *core.Hooks) option { return func(o *options) { o.hooks = h } }

func withTrusted(p ...string) option {
	return func(o *options) {
		o.trusted = nil
		for _, s := range p {
			o.trusted = append(o.trusted, netip.MustParsePrefix(s))
		}
	}
}

func withProxyHeader(h string) option { return func(o *options) { o.proxyHeader = h } }

func withDevOrigin(s string) option {
	return func(o *options) { o.devOrigins = append(o.devOrigins, s) }
}

func withCLIDir(dir string) option { return func(o *options) { o.cliDir = dir } }

func withPublicURL(f func(served string) string) option { return func(o *options) { o.publicURL = f } }

func withWriteTimeout(d time.Duration) option { return func(o *options) { o.writeTimeout = d } }

func withAnswer(f func(*registry.Spec) error) option { return func(o *options) { o.answer = f } }

func withLogger(l *slog.Logger) option { return func(o *options) { o.logger = l } }

// withBind binds a test's own handler before the stubs are bound.
func withBind(f func(r *registry.Registry)) option {
	return func(o *options) { o.bind = append(o.bind, f) }
}

func newWorld(t *testing.T, engine store.Engine, opts ...option) *world {
	t.Helper()
	o := &options{trusted: config.Default().TrustedProxies, answer: func(*registry.Spec) error { return nil }}
	for _, f := range opts {
		f(o)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := "http://" + ln.Addr().String()
	cfg := config.Default()
	cfg.Data = t.TempDir()
	cfg.PublicURL = served
	if o.publicURL != nil {
		cfg.PublicURL = o.publicURL(served)
	}
	cfg.TrustedProxies = o.trusted
	if o.proxyHeader != "" {
		cfg.TrustedProxyHeader = o.proxyHeader
	}
	cfg.DevOrigins = o.devOrigins
	cfg.CLIDir = o.cliDir

	st := testenv.Open(t, engine, func(so *store.Options) { so.NonDurable = true })
	fake := clock.NewFake(clock.TestEpoch)
	w := &world{t: t, engine: engine, st: st, sec: core.NewMemSecEvents(), id: &fakeID{actors: map[string]core.Actor{}}, clock: fake,
		url: served, ws: map[string]int64{}, ids: map[string]string{}}
	w.cast()

	w.reg = registry.New()
	api.Register(w.reg)
	hub := watermark.New()
	w.core, err = core.New(bg, st, w.reg, hub, w.id, w.sec, core.Config{Clock: fake, Hooks: o.hooks, WriteTimeout: o.writeTimeout})
	if err != nil {
		t.Fatal(err)
	}
	d := deps.Deps{Store: st, Core: w.core, Clock: fake, Config: cfg, Watermark: hub, Identifier: w.id, SecEvents: w.sec, Logger: o.logger,
		CLIDownload: app.CLIDownloads(cfg.CLIDownloadRate)}
	ticket.Module().Bind(w.reg, d)
	for _, f := range o.bind {
		f(w.reg)
	}
	if err := httpapi.BindStubs(w.reg, o.answer); err != nil {
		t.Fatal(err)
	}
	if err := w.reg.Validate(); err != nil {
		t.Fatal(err)
	}
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: httpapi.New(d, w.reg)}}
	srv.Start()
	w.srv = srv
	w.client = &http.Client{Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	t.Cleanup(func() {
		srv.Close()
		internal, early, msgs := w.core.Stats.Failures()
		if (internal > 0 && !w.allowInternal || early > 0) && !t.Failed() {
			t.Errorf("the server counted %d internal errors and %d early busy refusals: %v", internal, early, msgs)
		}
	})
	return w
}

// drain closes the server and waits for every request it is still running.
// A request whose client gave up runs on to COMMIT or rollback (design
// 1.1), so a test that cancels requests drains before it reads the
// database: the invariant checks read the tables in separate statements,
// and a write committing between them reads as a row its events do not
// rebuild. No request can be sent after it.
func (w *world) drain() { w.srv.Close() }

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.st.W.ExecContext(bg, q, args...); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
}

func (w *world) count(q string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.st.R.QueryRowContext(bg, q, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// containing runs a query for one text column on the reader and counts the
// rows that hold s, compared in Go: exact and case-sensitive on both
// engines. In SQL LIKE, "_" matches any one character and SQLite's LIKE
// ignores case, so '%bt_%' also matches an id holding "BT".
func (w *world) containing(s, q string, args ...any) int {
	w.t.Helper()
	rows, err := w.st.R.QueryContext(bg, q, args...)
	if err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			w.t.Fatalf("%s: %v", q, err)
		}
		if strings.Contains(v, s) {
			n++
		}
	}
	if err := rows.Err(); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// cast adds the workspaces PA and PB with the Basic workflow (PA declaring
// the labels checkout and docs), the actors and their memberships, and
// teaches the fake identifier their credentials.
func (w *world) cast() {
	now := w.clockNow()
	for i, ws := range []struct {
		key, name string
		labels    []string
	}{{"PA", "Project A", []string{"checkout", "docs"}}, {"PB", "Project B", []string{}}} {
		cfg := workflow.Basic()
		cfg.Labels = ws.labels
		b, err := canon.Marshal(cfg)
		if err != nil {
			w.t.Fatal(err)
		}
		id := int64(i + 1)
		w.exec(`INSERT INTO workspace (id, key, name, config, config_version, next_ticket_no, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, 1, 1, ?, 'system', ?, 'system')`, id, ws.key, ws.name, string(b), now, now)
		w.ws[ws.key] = id
	}
	w.exec("UPDATE instance SET next_workspace_id = 3 WHERE id = 1")
	actor := func(handle, kind string, operator bool) string {
		id := clock.NewID(clock.ActorPrefix)
		op := 0
		if operator {
			op = 1
		}
		w.exec(`INSERT INTO actor (id, kind, handle, display_name, operator, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, 'system', ?, 'system')`, id, kind, handle, handle, op, now, now)
		w.ids[handle] = id
		return id
	}
	member := func(ws, pid, access, roles string) {
		w.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, w.ws[ws], pid, access, roles, now, now)
	}
	lead := actor("lead", core.KindHuman, true)
	dev := actor("dev-1", core.KindHuman, false)
	view := actor("view-1", core.KindHuman, false)
	out := actor("out-1", core.KindHuman, false)
	impl := actor("impl-1", core.KindAgent, false)
	member("PA", lead, "admin", `["owner"]`)
	member("PB", lead, "admin", `["owner"]`)
	member("PA", dev, "member", `["developer"]`)
	member("PA", view, "viewer", `[]`)
	member("PB", out, "member", `["developer"]`)
	member("PA", impl, "agent", `["implementer"]`)

	rw := []string{"read", "write"}
	pa := w.ws["PA"]
	id := func(p string) string { return clock.NewID(p) }
	w.id.actors = map[string]core.Actor{
		webLead: {ID: lead, Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), Operator: true, Client: "web"},
		webDev: {ID: dev, Handle: "dev-1", Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), Client: "web"},
		webView: {ID: view, Handle: "view-1", Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), Client: "web"},
		webOut: {ID: out, Handle: "out-1", Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), Client: "web"},
		sessImpl: {ID: impl, Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), ConnectionID: id(clock.ConnectionPrefix), HostLabel: "box-a", Roles: map[int64]string{pa: "implementer"},
			// Every token scope, so that an operation needing decide, propose
			// or provision (the follow-up's proposal.create) reaches its
			// workspace checks in the generated wrong-credential test.
			Responsible: "lead", Scopes: []string{"read", "write", "decide", "propose", "provision"}, Client: "cli"},
		sessImplRO: {ID: impl, Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), ConnectionID: id(clock.ConnectionPrefix), HostLabel: "box-b", Roles: map[int64]string{pa: "implementer"},
			Responsible: "lead", Scopes: []string{"read"}, Client: "cli"},
		sessNoRole: {ID: impl, Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), ConnectionID: id(clock.ConnectionPrefix), HostLabel: "box-c", Roles: map[int64]string{pa: "reviewer"},
			Responsible: "lead", Scopes: rw, Client: "cli"},
		cliLead: {ID: lead, Handle: "lead", Kind: core.KindHuman, Cred: core.CredSessionToken, CredentialID: id(clock.CredentialPrefix),
			SessionID: id(clock.SessionPrefix), HostLabel: "box-d", HostReported: true, Operator: true, Scopes: rw, Client: "cli"},
		connectionImpl: {ID: impl, Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredConnectionToken, CredentialID: id(clock.CredentialPrefix),
			ConnectionID: id(clock.ConnectionPrefix), HostLabel: "box-a", Responsible: "lead", Scopes: rw},
		personalLead: {ID: lead, Handle: "lead", Kind: core.KindHuman, Cred: core.CredPersonalToken, CredentialID: id(clock.CredentialPrefix),
			Operator: true, Scopes: rw},
		setupLink: {Kind: core.KindHuman, Cred: core.CredSetupLink, CredentialID: id(clock.CredentialPrefix)},
		enrolCode: {ID: impl, Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredEnrolmentCode, CredentialID: id(clock.CredentialPrefix),
			ConnectionID: id(clock.ConnectionPrefix)},
	}
}

func (w *world) clockNow() int64 { return clock.TestEpoch }

// req is one HTTP request as a test builds it.
type req struct {
	method, path string
	body         any               // marshalled as JSON unless raw is set
	raw          []byte            // sent as is
	bearer       string            // Authorization: Bearer
	cookie       string            // the session cookie, with its CSRF token and the server's Origin
	header       map[string]string // more headers, set last
	lines        [][2]string       // header lines added after header, each a line of its own
	ctx          context.Context
}

// resp is a response, with its body read.
type resp struct {
	status int
	header http.Header
	body   []byte
	err    error // a transport error, or the cancellation
}

func (r resp) problem(t *testing.T) *problem.Problem {
	t.Helper()
	var p problem.Problem
	if err := json.Unmarshal(r.body, &p); err != nil {
		t.Fatalf("not a problem document (%d): %s", r.status, r.body)
	}
	return &p
}

func (r resp) code() string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(r.body, &p)
	return p.Code
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("%d %s: %v", r.status, r.body, err)
	}
}

// want checks a response's status and, for a refusal, its code.
func (r resp) want(t *testing.T, status int, code string) resp {
	t.Helper()
	if r.err != nil {
		t.Fatalf("transport: %v", r.err)
	}
	if r.status != status || code != "" && r.code() != code {
		t.Fatalf("got %d %s, want %d %s", r.status, r.body, status, code)
	}
	return r
}

// cookieName is the session cookie's name on the loopback servers tests
// start.
const cookieName = httpapi.SessionCookieLoopback

func (w *world) do(q req) resp {
	w.t.Helper()
	var rd io.Reader
	switch {
	case q.raw != nil:
		rd = bytes.NewReader(q.raw)
	case q.body != nil:
		b, err := json.Marshal(q.body)
		if err != nil {
			w.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	ctx := q.ctx
	if ctx == nil {
		ctx = bg
	}
	r, err := http.NewRequestWithContext(ctx, q.method, w.url+q.path, rd)
	if err != nil {
		w.t.Fatal(err)
	}
	if rd != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if q.bearer != "" {
		r.Header.Set("Authorization", "Bearer "+q.bearer)
	}
	if q.cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: q.cookie})
		r.Header.Set("X-CSRF-Token", "csrf:"+q.cookie)
		r.Header.Set("Origin", w.url)
	}
	for k, v := range q.header {
		if v == "" {
			r.Header.Del(k)
			continue
		}
		r.Header.Set(k, v)
	}
	for _, l := range q.lines {
		r.Header.Add(l[0], l[1])
	}
	res, err := w.client.Do(r)
	if err != nil {
		return resp{err: err}
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, header: res.Header, body: b, err: err}
}

// create creates a ticket in ws as a session token's or a web session's
// caller and returns its key.
func (w *world) create(ws string, q req, title, key string) resp {
	w.t.Helper()
	body := map[string]any{"title": title}
	if key != "" {
		body["idempotency_key"] = key
	}
	q.method, q.path, q.body = http.MethodPost, "/v1/workspaces/"+ws+"/tickets", body
	return w.do(q)
}

func ticketKey(t *testing.T, r resp) string {
	t.Helper()
	var out api.TicketCreateOut
	r.json(t, &out)
	if out.Ticket.Key == "" {
		t.Fatalf("no ticket key in %s", r.body)
	}
	return out.Ticket.Key
}

func hasPrefix(b []byte, s string) bool { return strings.HasPrefix(string(b), s) }
