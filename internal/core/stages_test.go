package core_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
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

// The stage tests (plan section 9's core guards) run their own operations,
// so each stage can be made to refuse on request: a create that agents must
// key, an update whose phases refuse when asked, an admin and an operator
// operation, an instance admin operation, one that takes no credential, and
// a read.

type stageCreateIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body stageCreateBody
}

type stageCreateBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	Title          string `json:"title" lint:"text"`
}

type stageUpdateIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body stageUpdateBody
}

type stageUpdateBody struct {
	ExpectedVersion *int64 `json:"expected_version,omitempty"`
	Title           string `json:"title" lint:"text"`
	// HumanOnly makes stage 7 refuse all but a human in a web session
	// (c.RequireHuman); Role makes it refuse anyone not acting in that role
	// (c.RequireRole); OwnRefusal makes it return a human_only the handler
	// built itself; BreakRule makes stage 10 report a broken rule.
	HumanOnly  bool   `json:"human_only,omitempty"`
	Role       string `json:"role,omitempty" lint:"identifier"`
	OwnRefusal bool   `json:"own_refusal,omitempty"`
	BreakRule  bool   `json:"break_rule,omitempty"`
	// LateRule makes stage 10 run a statement the write time-out stops, its
	// error kept as an internal violation's text.
	LateRule bool `json:"late_rule,omitempty"`
}

type stageOut struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Version int64  `json:"version"`
}

type stageNoteIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body stageNoteBody
}

type stageNoteBody struct {
	Note string `json:"note" lint:"text"`
}

type stageInstanceIn struct {
	Body stageNoteBody
}

type stageLoginOut struct {
	Anonymous bool `json:"anonymous"`
	// Addr and Origin are what the command saw of its credential input
	// (Cmd.Cred).
	Addr   string `json:"addr,omitempty"`
	Origin string `json:"origin,omitempty"`
}

type stageReadIn struct {
	WS string `path:"ws"`
}

type stageReadOut struct {
	WS string `json:"ws"`
}

// stageErrors is every code the stage operations may return.
var stageErrors = []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeTokenRevoked, problem.CodeAccessRequired,
	problem.CodeHumanOnly, problem.CodeScopeMissing, problem.CodeRoleNotHeld, problem.CodeNotFound, problem.CodeValidationFailed,
	problem.CodeRedactionLint, problem.CodeIdempotencyKeyRequired, problem.CodeIdempotencyKeyReused, problem.CodeVersionRequired,
	problem.CodeVersionConflict, problem.CodeRequiredFieldsMissing}

// memID identifies bearer tokens and cookies from actors held in memory, so
// a test can give a credential any kind, scope or workspace limit. A token
// marked dead is refused with 401 session_ended by Identify and Recheck.
type memID struct {
	mu         sync.Mutex
	actors     map[string]*core.Actor // by secret
	dead       map[string]bool        // by credential id
	identified int
}

func (m *memID) Identify(_ context.Context, _ store.Queryer, in core.CredentialInput) (*core.Actor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.identified++
	secret := in.Bearer
	if secret == "" {
		secret = in.Cookie
	}
	a, ok := m.actors[secret]
	if !ok {
		return nil, problem.Unauthenticated("The credential is not known.")
	}
	if m.dead[a.CredentialID] {
		return nil, problem.SessionEnded(a.SessionID, "revoked")
	}
	cp := *a
	return &cp, nil
}

func (m *memID) Recheck(_ context.Context, c *core.Cmd) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dead[c.Actor.CredentialID] {
		return problem.SessionEnded(c.Actor.SessionID, "revoked")
	}
	return nil
}

func (m *memID) calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.identified
}

// sfx is one stage test's engine on a fresh database: workspaces PA (1) and
// PB (2); lead, a human operator and admin with role owner of both; dev, a
// human member of PA with role reviewer; view, a human viewer of PA; adm, a
// human admin of PB only; impl, an agent of both acting as implementer.
// Tokens are made per test and never stored.
type sfx struct {
	t     *testing.T
	st    *store.Store
	e     *core.Engine
	id    *memID
	sec   *core.MemSecEvents
	hooks *core.Hooks
	toks  map[string]string

	mu    sync.Mutex
	trace []string
	n     int
	// late is the error of LateRule's statement.
	late string
	// logs is the engine's log.
	logs strings.Builder
	// readFn, when set, is what stage.read reads in its transaction.
	readFn func(ctx context.Context, q store.Queryer) error
}

// clientAddr is the client address the stage tests send (a documentation
// address, RFC 5737).
var clientAddr = netip.MustParseAddr("192.0.2.10")

func newSfx(t *testing.T, eng store.Engine) *sfx {
	t.Helper()
	f := &sfx{t: t, id: &memID{actors: map[string]*core.Actor{}, dead: map[string]bool{}}, sec: core.NewMemSecEvents(),
		hooks: &core.Hooks{}, toks: map[string]string{}}
	f.st = testenv.Open(t, eng)
	reg := registry.New()
	f.declare(reg)
	if err := reg.Validate(); err != nil {
		t.Fatal(err)
	}
	fake := clock.NewFake(clock.TestEpoch)
	e, err := core.New(ctx, f.st, reg, watermark.New(), f.id, f.sec, core.Config{Clock: fake, Hooks: f.hooks, LockTimeout: 5 * time.Second,
		Logger: slog.New(slog.NewTextHandler(&f.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	f.e = e
	t.Cleanup(func() {
		internal, early, msgs := e.Stats.Failures()
		if internal != 0 || early != 0 {
			t.Errorf("%d internal errors, %d early busy: %v", internal, early, msgs)
		}
	})
	now := clock.TestEpoch
	for i, k := range []string{"PA", "PB"} {
		f.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, '{}', ?, 'system', ?, 'system')`, i+1, k, "Project "+k[1:], now, now)
	}
	for _, p := range []struct {
		handle, kind string
		operator     int
	}{{"lead", "human", 1}, {"dev", "human", 0}, {"view", "human", 0}, {"adm", "human", 0}, {"impl", "agent", 0}} {
		f.exec(`INSERT INTO actor (id, kind, handle, operator, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, "p_"+p.handle, p.kind, p.handle, p.operator, now, now)
	}
	for _, m := range []struct {
		ws             int
		handle, access string
		labels         string
	}{{1, "lead", "admin", `["owner"]`}, {2, "lead", "admin", `["owner"]`}, {1, "dev", "member", `["reviewer"]`},
		{1, "view", "viewer", `[]`}, {2, "adm", "admin", `["owner"]`}, {1, "impl", "agent", `["implementer"]`}, {2, "impl", "agent", `["implementer"]`}} {
		f.member(m.ws, m.handle, m.access, m.labels)
	}
	both := []string{"read", "write"}
	f.actor("lead", core.Actor{Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession, Operator: true})
	f.actor("lead-cli", core.Actor{Handle: "lead", Kind: core.KindHuman, Cred: core.CredSessionToken, Operator: true, Scopes: both,
		HostLabel: "box-d", HostReported: true})
	f.actor("lead-personal", core.Actor{Handle: "lead", Kind: core.KindHuman, Cred: core.CredPersonalToken, Operator: true, Scopes: both})
	f.actor("dev", core.Actor{Handle: "dev", Kind: core.KindHuman, Cred: core.CredWebSession})
	f.actor("view", core.Actor{Handle: "view", Kind: core.KindHuman, Cred: core.CredWebSession})
	f.actor("adm", core.Actor{Handle: "adm", Kind: core.KindHuman, Cred: core.CredWebSession})
	roles := map[int64]string{1: "implementer", 2: "implementer"}
	f.actor("impl", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredSessionToken, Roles: roles, Scopes: both,
		ConnectionID: "m_box-a", HostLabel: "box-a", Responsible: "lead"})
	f.actor("impl-ro", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredSessionToken, Roles: roles, Scopes: []string{"read"},
		ConnectionID: "m_box-a", HostLabel: "box-a", Responsible: "lead"})
	f.actor("impl-pb", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredSessionToken, Roles: map[int64]string{2: "implementer"},
		Scopes: both, Workspaces: []int64{2}, ConnectionID: "m_box-b", HostLabel: "box-b", Responsible: "lead"})
	f.actor("impl-connection", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredConnectionToken, Scopes: both,
		ConnectionID: "m_box-a", HostLabel: "box-a", Responsible: "lead"})
	f.actor("setup-link", core.Actor{Kind: core.KindHuman, Cred: core.CredSetupLink})
	f.actor("code", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredEnrolmentCode})
	return f
}

func (f *sfx) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.st.W.ExecContext(ctx, q, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *sfx) member(ws int, handle, access, labels string) {
	f.t.Helper()
	now := clock.TestEpoch
	f.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, ws, "p_"+handle, access, labels, now, now)
}

// actor makes a credential named name for a, with a fresh secret.
func (f *sfx) actor(name string, a core.Actor) {
	if a.Handle != "" {
		a.ID = "p_" + a.Handle
	}
	a.CredentialID = clock.NewID(clock.CredentialPrefix)
	if a.Cred == core.CredSessionToken || a.Cred == core.CredWebSession {
		a.SessionID = clock.NewID(clock.SessionPrefix)
	}
	tok := clock.NewToken("s")
	f.id.mu.Lock()
	f.id.actors[tok] = &a
	f.id.mu.Unlock()
	f.toks[name] = tok
}

// kill makes a credential dead: 401 session_ended from then on.
func (f *sfx) kill(name string) {
	f.id.mu.Lock()
	defer f.id.mu.Unlock()
	f.id.dead[f.id.actors[f.toks[name]].CredentialID] = true
}

// cred is the credential input of the token named name, sent from
// clientAddr: a cookie for a web session, else a bearer token.
func (f *sfx) cred(name string) core.CredentialInput {
	f.t.Helper()
	if name == "" {
		return core.CredentialInput{Method: "POST", Addr: clientAddr}
	}
	tok, ok := f.toks[name]
	if !ok {
		f.t.Fatalf("no credential %q", name)
	}
	if f.id.actors[tok].Cred == core.CredWebSession {
		return core.CredentialInput{Method: "POST", Cookie: tok, Addr: clientAddr}
	}
	return core.CredentialInput{Method: "POST", Bearer: tok, Addr: clientAddr}
}

func (f *sfx) phase(name string) {
	f.mu.Lock()
	f.trace = append(f.trace, name)
	f.mu.Unlock()
}

func (f *sfx) phases() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := strings.Join(f.trace, ",")
	f.trace = nil
	return out
}

func (f *sfx) count(q string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.st.R.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *sfx) create(who, ws, title, key string) (*core.Reply, error) {
	return f.e.Execute(ctx, "stage.create", f.cred(who), &stageCreateIn{WS: ws, Body: stageCreateBody{IdempotencyKey: key, Title: title}})
}

func (f *sfx) update(who, key string, b stageUpdateBody) (*core.Reply, error) {
	return f.e.Execute(ctx, "stage.update", f.cred(who), &stageUpdateIn{Key: key, Body: b})
}

func (f *sfx) mustCreate(who, ws string) string {
	f.t.Helper()
	f.mu.Lock()
	f.n++
	key := fmt.Sprintf("%s:setup:%d", ws, f.n)
	f.mu.Unlock()
	r, err := f.create(who, ws, "a ticket", key)
	if err != nil {
		f.t.Fatal(err)
	}
	return r.Value.(*stageOut).Key
}

func (f *sfx) declare(r *registry.Registry) {
	r.Declare(registry.Spec{Name: "stage.create", Method: "POST", Path: "/v1/workspaces/{ws}/stage-tickets", Summary: "Create a ticket",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Workspace("ws"),
		Key: registry.KeyRequiredForAgents, In: stageCreateIn{}, Out: stageOut{}, Status: 201, Events: []string{"ticket.created"}, Errors: stageErrors})
	r.Declare(registry.Spec{Name: "stage.update", Method: "PATCH", Path: "/v1/stage-tickets/{key}", Summary: "Update a ticket",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Ticket("key"), Key: registry.KeyNone,
		Versioned: true, In: stageUpdateIn{}, Out: stageOut{}, Events: []string{"ticket.updated"}, Errors: stageErrors})
	r.Declare(registry.Spec{Name: "stage.admin", Method: "POST", Path: "/v1/workspaces/{ws}/stage-admin", Summary: "An admin operation that lists tokens",
		Creds: registry.WriteCreds | registry.Connection, Access: registry.Admin, Scope: registry.Write, Stream: registry.Workspace("ws"),
		Key: registry.KeyNone, In: stageNoteIn{}, Out: stageReadOut{}, Events: []string{"stage.noted"}, Errors: stageErrors})
	r.Declare(registry.Spec{Name: "stage.operator", Method: "POST", Path: "/v1/stage-operator", Summary: "An operator operation",
		Creds: registry.WriteCreds, Access: registry.Operator, Scope: registry.Write, Stream: registry.Instance,
		Key: registry.KeyNone, In: stageInstanceIn{}, Out: stageReadOut{}, Events: []string{"stage.noted"}, Errors: stageErrors})
	r.Declare(registry.Spec{Name: "stage.instance_admin", Method: "POST", Path: "/v1/stage-instance-admin", Summary: "An admin operation on the instance",
		Creds: registry.Web, Access: registry.Admin, Scope: registry.NoScope, Stream: registry.Instance,
		Key: registry.KeyNone, In: stageInstanceIn{}, Out: stageReadOut{}, Events: []string{"stage.noted"}, Errors: stageErrors})
	r.Declare(registry.Spec{Name: "stage.login", Method: "POST", Path: "/v1/stage-login", Summary: "An operation that takes no credential",
		Creds: registry.None, Access: registry.Public, Scope: registry.NoScope, Stream: registry.Instance,
		Key: registry.KeyNone, In: stageInstanceIn{}, Out: stageLoginOut{}, Events: []string{"stage.logged_in"}, Errors: stageErrors})
	r.Declare(registry.Spec{Name: "stage.read", Method: "GET", Path: "/v1/workspaces/{ws}/stage-read", Summary: "Read a workspace",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Stream: registry.Workspace("ws"),
		In: stageReadIn{}, Out: stageReadOut{}, Errors: stageErrors})

	core.BindWrite(r, "stage.create", core.Write[stageCreateIn, struct{}, stageOut]{
		Apply: func(c *core.Cmd, in *stageCreateIn, _ *struct{}) (*stageOut, error) {
			var n int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(number), 0) + 1 FROM ticket WHERE workspace_id = ?", c.WS).Scan(&n); err != nil {
				return nil, err
			}
			id, key := clock.NewID(clock.TicketPrefix), c.WSKey+"-"+strconv.FormatInt(n, 10)
			seq, err := c.Emit(core.EventIn{Type: "ticket.created", ObjectType: "ticket", ObjectID: id, VersionAfter: 1,
				TicketIDs: []string{id}, Payload: map[string]any{"key": key, "title": in.Body.Title}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority,
				state_entered_at, updated_seq, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, 'task', ?, 'backlog', 'normal', ?, ?, ?, ?, ?, ?)`,
				id, c.WS, n, in.Body.Title, c.Now, seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			return &stageOut{ID: id, Key: key, Version: 1}, nil
		},
	})
	core.BindWrite(r, "stage.update", core.Write[stageUpdateIn, ticketRow, stageOut]{
		Load: func(c *core.Cmd, in *stageUpdateIn) (*ticketRow, error) {
			f.phase("load")
			t, err := loadTicket(c.Ctx, c.Q, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget("ticket", t.id)
			return t, nil
		},
		Authorize: func(c *core.Cmd, in *stageUpdateIn, t *ticketRow) error {
			f.phase("authorize")
			if in.Body.OwnRefusal {
				return problem.HumanOnly("A refusal the handler built itself.", problem.WhoCan{Kind: core.KindHuman})
			}
			if in.Body.HumanOnly {
				if err := c.RequireHuman("Changing the title of " + t.key); err != nil {
					return err
				}
			}
			if in.Body.Role != "" {
				return c.RequireRole([]string{in.Body.Role})
			}
			return nil
		},
		Version: func(c *core.Cmd, in *stageUpdateIn, t *ticketRow) error {
			f.phase("version")
			return c.CheckVersion(in.Body.ExpectedVersion, t.version, compact(t))
		},
		Rules: func(c *core.Cmd, in *stageUpdateIn, t *ticketRow, v *core.Violations) {
			f.phase("rules")
			if in.Body.BreakRule {
				v.Add(problem.RequiredFieldsMissing("Updating "+t.key+" needs 1 field.",
					[]problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: "fields.verification"}}, nil))
			}
			if in.Body.LateRule {
				// As link.add's rules keep a failed statement's error. On
				// PostgreSQL pgx cuts pg_sleep at the deadline; on SQLite the
				// statement starts once the deadline has passed.
				q := "SELECT pg_sleep(5)"
				if f.st.Engine != store.Postgres {
					select {
					case <-c.Ctx.Done():
					case <-time.After(5 * time.Second):
					}
					q = "SELECT COUNT(*) FROM ticket"
				}
				var x any
				if err := c.Q.QueryRowContext(c.Ctx, q).Scan(&x); err != nil {
					f.late = err.Error()
					v.Add(problem.Internal(err.Error()))
				}
			}
		},
		Apply: func(c *core.Cmd, in *stageUpdateIn, t *ticketRow) (*stageOut, error) {
			f.phase("apply")
			seq, err := c.Emit(core.EventIn{Type: "ticket.updated", ObjectType: "ticket", ObjectID: t.id, VersionAfter: t.version + 1,
				TicketIDs: []string{t.id}, Payload: map[string]any{"key": t.key, "title": in.Body.Title}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET title = ?, version = version + 1, updated_seq = ?, updated_at = ?, updated_by = ?
				WHERE id = ? AND version = ?`, in.Body.Title, seq, c.Now, c.Actor.ID, t.id, t.version); err != nil {
				return nil, err
			}
			return &stageOut{ID: t.id, Key: t.key, Version: t.version + 1}, nil
		},
	})
	note := func(c *core.Cmd) (*stageReadOut, error) {
		if _, err := c.Emit(core.EventIn{Type: "stage.noted", ObjectType: "test", ObjectID: "note"}); err != nil {
			return nil, err
		}
		return &stageReadOut{WS: c.WSKey}, nil
	}
	core.BindWrite(r, "stage.admin", core.Write[stageNoteIn, struct{}, stageReadOut]{
		Apply: func(c *core.Cmd, _ *stageNoteIn, _ *struct{}) (*stageReadOut, error) { return note(c) },
	})
	for _, op := range []string{"stage.operator", "stage.instance_admin"} {
		core.BindWrite(r, op, core.Write[stageInstanceIn, struct{}, stageReadOut]{
			Apply: func(c *core.Cmd, _ *stageInstanceIn, _ *struct{}) (*stageReadOut, error) { return note(c) },
		})
	}
	core.BindWrite(r, "stage.login", core.Write[stageInstanceIn, struct{}, stageLoginOut]{
		Apply: func(c *core.Cmd, _ *stageInstanceIn, _ *struct{}) (*stageLoginOut, error) {
			out := &stageLoginOut{Anonymous: c.Actor.Cred == core.CredNone && c.Actor.ID == "", Origin: c.Cred.Origin}
			if c.Cred.Addr.IsValid() {
				out.Addr = c.Cred.Addr.String()
			}
			return out, nil
		},
	})
	core.BindRead(r, "stage.read", func(ctx context.Context, c *core.ReadCmd, _ *stageReadIn) (*stageReadOut, error) {
		if f.readFn != nil {
			if err := c.Read(ctx, f.readFn); err != nil {
				return nil, err
			}
		}
		return &stageReadOut{WS: c.WSKey}, nil
	})
}

// want fails the test unless err is a refusal with code, or a success when
// code is "".
func (f *sfx) want(err error, code string) *problem.Problem {
	f.t.Helper()
	got := ""
	if err != nil {
		got = "internal: " + err.Error()
		if p := problem.As(err); p != nil {
			got = p.Code
		}
	}
	if got != code {
		f.t.Fatalf("got %q, want %q (%v)", got, code, err)
	}
	return problem.As(err)
}

// wantWhoCan fails the test unless a 403 carries who_can naming the
// credential and the actors.
func (f *sfx) wantWhoCan(p *problem.Problem, credential string, actors ...string) {
	f.t.Helper()
	if p.WhoCan == nil {
		f.t.Fatalf("%s carries no who_can", p.Code)
	}
	if credential != "" && p.WhoCan.Credential != credential {
		f.t.Errorf("%s: who_can.credential %q, want %q", p.Code, p.WhoCan.Credential, credential)
	}
	if actors != nil && !slices.Equal(p.WhoCan.Actors, actors) {
		f.t.Errorf("%s: who_can.actors %v, want %v", p.Code, p.WhoCan.Actors, actors)
	}
	if p.Fix == "" {
		f.t.Errorf("%s carries no fix", p.Code)
	}
}

func asJSON(t *testing.T, p *problem.Problem) string {
	t.Helper()
	b, err := p.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Design 1.1: every write runs the stages in order, so a request that
// breaks several rules gets the earliest stage's refusal: identification,
// then validation, preauthorization, the lint, and under the lock authority
// (stage 7), then the version (9), then the rules (10), then apply (11).
// Authority comes before the version because a conflict reveals the current
// object; the phases run load, authorize, version, rules, apply.
func TestStagesRunInOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		key := f.mustCreate("impl", "PA")
		f.actor("dead", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredSessionToken, Scopes: []string{"read", "write"}})
		f.kill("dead")
		stale, cur := int64(7), int64(1)
		secret := "deploy with " + clock.NewToken("s")
		f.phases()
		for _, c := range []struct {
			name, who, ticket string
			body              stageUpdateBody
			want, phases      string
		}{
			{"identify before everything", "dead", "PZ-1", stageUpdateBody{Title: "a\x00b", HumanOnly: true}, problem.CodeSessionEnded, ""},
			{"validate before preauthorize", "impl", "PZ-1", stageUpdateBody{Title: "a\x00b"}, problem.CodeValidationFailed, ""},
			{"preauthorize before the lint", "impl", "PZ-1", stageUpdateBody{Title: secret}, problem.CodeNotFound, ""},
			{"the lint before the lock and authority", "impl", key,
				stageUpdateBody{Title: secret, HumanOnly: true, ExpectedVersion: &stale, BreakRule: true}, problem.CodeRedactionLint, ""},
			{"authority before version and rules", "impl", key,
				stageUpdateBody{Title: "t", HumanOnly: true, ExpectedVersion: &stale, BreakRule: true}, problem.CodeHumanOnly, "load,authorize"},
			{"authority before a missing version", "impl", key, stageUpdateBody{HumanOnly: true}, problem.CodeHumanOnly, "load,authorize"},
			{"the role before the version", "impl", key, stageUpdateBody{Role: "reviewer", ExpectedVersion: &stale}, problem.CodeRoleNotHeld, "load,authorize"},
			{"version before rules", "impl", key, stageUpdateBody{ExpectedVersion: &stale, BreakRule: true}, problem.CodeVersionConflict,
				"load,authorize,version"},
			{"a missing version before rules", "impl", key, stageUpdateBody{BreakRule: true}, problem.CodeVersionRequired, "load,authorize,version"},
			{"rules before apply", "impl", key, stageUpdateBody{ExpectedVersion: &cur, BreakRule: true}, problem.CodeRequiredFieldsMissing,
				"load,authorize,version,rules"},
			{"every phase in order", "lead", key, stageUpdateBody{Title: "t", ExpectedVersion: &cur, HumanOnly: true, Role: "owner"}, "",
				"load,authorize,version,rules,apply"},
		} {
			_, err := f.update(c.who, c.ticket, c.body)
			if got := problem.CodeOf(err); got != c.want {
				t.Errorf("%s: got %q, want %q (%v)", c.name, got, c.want, err)
			}
			if got := f.phases(); got != c.phases {
				t.Errorf("%s: phases %q, want %q", c.name, got, c.phases)
			}
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.updated'"); n != 1 {
			t.Errorf("%d ticket.updated events; only the last request should have written", n)
		}
	})
}

// Appendix A8: an agent's create must carry an idempotency key, so a retry
// after a lost answer cannot make a second ticket; a human's need not.
func TestAgentCreateNeedsKey(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		_, err := f.create("impl", "PA", "no key", "")
		p := f.want(err, problem.CodeIdempotencyKeyRequired)
		if p.Field != "idempotency_key" || p.Status != 422 {
			t.Errorf("refusal: %d field %q", p.Status, p.Field)
		}
		if n := f.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Fatalf("%d tickets stored by a refused create", n)
		}
		_, err = f.create("impl", "PA", "keyed", "PA:create:1")
		f.want(err, "")
		_, err = f.create("lead", "PA", "a human's", "")
		f.want(err, "")
		_, err = f.create("lead-cli", "PA", "a human's CLI session", "")
		f.want(err, "")
	})
}

// Appendix B: an object outside the caller's scope gets exactly the body of
// an unknown key's 404, from the same lookups in the same order: a
// workspace the caller is no member of, a ticket in it, and a workspace
// the caller's token does not reach although the caller is a member.
func TestOutOfScopeIsNotFound(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		type call struct {
			name string
			run  func() error
		}
		calls := []call{
			{"create in PC", func() error { _, err := f.create("impl", "PC", "t", "PC:t:1"); return err }},
			{"update PC-1", func() error {
				v := int64(1)
				_, err := f.update("impl", "PC-1", stageUpdateBody{Title: "t", ExpectedVersion: &v})
				return err
			}},
			{"read PC", func() error {
				_, err := f.e.Execute(ctx, "stage.read", f.cred("impl"), &stageReadIn{WS: "PC"})
				return err
			}},
		}
		unknown := map[string]string{}
		for _, c := range calls {
			unknown[c.name] = asJSON(t, f.want(c.run(), problem.CodeNotFound))
		}
		// PC now exists, with ticket PC-1, and impl is no member of it.
		now := clock.TestEpoch
		f.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (3, 'PC', 'Project C', '{}', ?, 'system', ?, 'system')`, now, now)
		f.member(3, "adm", "admin", `["owner"]`)
		if _, err := f.e.ExecuteAs(ctx, "stage.create", core.System(""), &stageCreateIn{WS: "PC", Body: stageCreateBody{Title: "PC's"}}); err != nil {
			t.Fatal(err)
		}
		for _, c := range calls {
			got := asJSON(t, f.want(c.run(), problem.CodeNotFound))
			if got != unknown[c.name] {
				t.Errorf("%s: outside the caller's scope:\n%s\nunknown:\n%s", c.name, got, unknown[c.name])
			}
		}
		// impl is a member of PA, but impl-pb's token reaches PB only.
		_, err := f.create("impl-pb", "PA", "t", "PA:t:1")
		if got, want := asJSON(t, f.want(err, problem.CodeNotFound)), asJSON(t, problem.NotFound("Workspace PA")); got != want {
			t.Errorf("a workspace the token does not reach:\n%s\nwant:\n%s", got, want)
		}
		_, err = f.e.Execute(ctx, "stage.read", f.cred("impl-pb"), &stageReadIn{WS: "PA"})
		f.want(err, problem.CodeNotFound)
		_, err = f.create("impl-pb", "PB", "t", "PB:t:1")
		f.want(err, "")
		if n := f.count("SELECT COUNT(*) FROM ticket WHERE workspace_id = 3"); n != 1 {
			t.Errorf("PC holds %d tickets, want 1", n)
		}
	})
}

// Stage 2a: the access an operation needs. A viewer may read but not
// write; a member may not call an admin operation; a non-operator may not
// call an operator one; an admin operation on the instance needs an
// operator or an admin of some workspace. Each refusal is 403
// access_required with who_can naming who could.
func TestAccessLevels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		_, err := f.create("view", "PA", "a viewer's", "")
		p := f.want(err, problem.CodeAccessRequired)
		f.wantWhoCan(p, "", "lead", "dev")
		_, err = f.e.Execute(ctx, "stage.read", f.cred("view"), &stageReadIn{WS: "PA"})
		f.want(err, "")

		_, err = f.e.Execute(ctx, "stage.admin", f.cred("dev"), &stageNoteIn{WS: "PA", Body: stageNoteBody{Note: "n"}})
		f.wantWhoCan(f.want(err, problem.CodeAccessRequired), core.CredWebSession, "lead")
		_, err = f.e.Execute(ctx, "stage.operator", f.cred("dev"), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.wantWhoCan(f.want(err, problem.CodeAccessRequired), core.CredWebSession, "lead")
		_, err = f.e.Execute(ctx, "stage.instance_admin", f.cred("dev"), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.wantWhoCan(f.want(err, problem.CodeAccessRequired), core.CredWebSession, "lead")
		if n := f.count("SELECT COUNT(*) FROM event"); n != 0 {
			t.Fatalf("%d events after refusals", n)
		}

		_, err = f.e.Execute(ctx, "stage.instance_admin", f.cred("adm"), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.want(err, "")
		_, err = f.e.Execute(ctx, "stage.admin", f.cred("lead"), &stageNoteIn{WS: "PA", Body: stageNoteBody{Note: "n"}})
		f.want(err, "")
		_, err = f.e.Execute(ctx, "stage.operator", f.cred("lead"), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.want(err, "")
		_, err = f.create("dev", "PA", "a member's", "")
		f.want(err, "")
	})
}

// Stage 2a: a token's scopes are checked against the operation's: a
// read-only token reads, and its write gets 403 scope_missing with who_can.
func TestTokenScopeMissing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		_, err := f.create("impl-ro", "PA", "t", "PA:t:1")
		p := f.want(err, problem.CodeScopeMissing)
		f.wantWhoCan(p, core.CredWebSession, "lead")
		if p.Extra["scope"] != "write" {
			t.Errorf("scope member %v", p.Extra["scope"])
		}
		if n := f.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Fatalf("%d tickets stored", n)
		}
		_, err = f.e.Execute(ctx, "stage.read", f.cred("impl-ro"), &stageReadIn{WS: "PA"})
		f.want(err, "")
	})
}

// I14: only a human's web session passes the floor. A floor operation that
// lists tokens still refuses an agent session, a human CLI session and a
// connection token before the lock, with 403 human_only whose who_can names a
// web session and the humans who could. The operators are never named to a
// token, even the operator's own (guard whocan_operators: a handle is half
// of a sign-in).
func TestFloorOpsRefuseTokens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		for _, who := range []string{"impl", "lead-cli", "impl-connection"} {
			_, err := f.e.Execute(ctx, "stage.admin", f.cred(who), &stageNoteIn{WS: "PA", Body: stageNoteBody{Note: "n"}})
			p := f.want(err, problem.CodeHumanOnly)
			f.wantWhoCan(p, core.CredWebSession, "lead")
			if p.WhoCan.Kind != core.KindHuman {
				t.Errorf("%s: who_can.kind %q", who, p.WhoCan.Kind)
			}
		}
		for _, who := range []string{"lead-cli", "impl"} {
			_, err := f.e.Execute(ctx, "stage.operator", f.cred(who), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
			f.wantWhoCan(f.want(err, problem.CodeHumanOnly), core.CredWebSession, []string{}...)
		}
		// A human in a web session who is no operator is told who is.
		_, err := f.e.Execute(ctx, "stage.operator", f.cred("dev"), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.wantWhoCan(f.want(err, problem.CodeAccessRequired), core.CredWebSession, "lead")
		if n := f.count("SELECT COUNT(*) FROM event"); n != 0 {
			t.Fatalf("%d events after refusals", n)
		}
		_, err = f.e.Execute(ctx, "stage.admin", f.cred("lead"), &stageNoteIn{WS: "PA", Body: stageNoteBody{Note: "n"}})
		f.want(err, "")
	})
}

// Appendix B at the floor: a floor operation refused to a token names its
// workspace, and who_can the humans there, only when the caller is a member
// whose token reaches it. A workspace the caller is no member of, or one
// its token does not reach, gets exactly the refusal of an unknown key, so
// the refusal never tells which keys exist (guard floor_scope; findings
// security-floor-refusal-workspace-oracle and
// semantics-floor-refusal-leaks-workspace-existence).
func TestFloorRefusalOutOfScopeIsUnknown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		now := clock.TestEpoch
		f.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (3, 'PC', 'Project C', '{}', ?, 'system', ?, 'system')`, now, now)
		f.member(3, "adm", "admin", `["owner"]`)
		refusal := func(who, ws string) string {
			t.Helper()
			_, err := f.e.Execute(ctx, "stage.admin", f.cred(who), &stageNoteIn{WS: ws, Body: stageNoteBody{Note: "n"}})
			p := f.want(err, problem.CodeHumanOnly)
			if p.WhoCan == nil || len(p.WhoCan.Actors) != 0 {
				t.Errorf("%s on %s: who_can %+v names actors outside the caller's scope", who, ws, p.WhoCan)
			}
			return asJSON(t, p)
		}
		// impl is no member of PC; impl-pb's token reaches PB only.
		for _, c := range []struct{ who, ws string }{{"impl", "PC"}, {"impl-pb", "PA"}} {
			if got, unknown := refusal(c.who, c.ws), refusal(c.who, "ZZ"); got != unknown {
				t.Errorf("%s on %s, outside its scope:\n%s\nan unknown key:\n%s", c.who, c.ws, got, unknown)
			}
		}
		// In scope, the workspace is named, with the humans who could.
		_, err := f.e.Execute(ctx, "stage.admin", f.cred("impl"), &stageNoteIn{WS: "PA", Body: stageNoteBody{Note: "n"}})
		p := f.want(err, problem.CodeHumanOnly)
		f.wantWhoCan(p, core.CredWebSession, "lead")
		if !strings.Contains(p.Detail, "human-only in PA;") {
			t.Errorf("in scope: detail %q does not name PA", p.Detail)
		}
	})
}

// Plan section 9's credential mapping at stage 1: a link or a code used for
// another operation is 401; a credential kind the operation does not list
// is 403 access_required, whose fix names the credential that would pass:
// a connection token only starts sessions and reads, and a personal token is
// never used directly (decision 10; guard cred_kind).
func TestCredentialKindAdmitted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		for _, who := range []string{"setup-link", "code"} {
			_, err := f.create(who, "PA", "t", "")
			f.want(err, problem.CodeUnauthenticated)
		}
		for _, c := range []struct{ who, fix string }{
			{"impl-connection", "session"}, {"lead-personal", "session"},
		} {
			_, err := f.create(c.who, "PA", "t", "PA:t:1")
			p := f.want(err, problem.CodeAccessRequired)
			f.wantWhoCan(p, core.CredSessionToken)
			if !strings.Contains(p.Fix, c.fix) {
				t.Errorf("%s: fix %q does not name a %s", c.who, p.Fix, c.fix)
			}
		}
		_, err := f.e.Execute(ctx, "stage.read", f.cred("impl-connection"), &stageReadIn{WS: "PA"})
		f.want(err, "")
	})
}

// Stage 4 (appendix D): the lint refuses a write whose text matches a rule,
// with 422 redaction_lint and the match masked, and stores nothing: no row,
// no event, no idempotency record. The refusal is recorded by rule id only.
func TestLintRefusesAndStoresNothing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		tok := clock.NewToken("s")
		_, err := f.create("impl", "PA", "run it with "+tok, "PA:lint:1")
		p := f.want(err, problem.CodeRedactionLint)
		body := asJSON(t, p)
		if strings.Contains(body, tok) {
			t.Errorf("the refusal shows the token: %s", body)
		}
		if !strings.Contains(body, `"token-baton"`) {
			t.Errorf("the refusal does not name the rule: %s", body)
		}
		for _, q := range []string{"SELECT COUNT(*) FROM ticket", "SELECT COUNT(*) FROM event", "SELECT COUNT(*) FROM idempotency"} {
			if n := f.count(q); n != 0 {
				t.Errorf("%s: %d after a lint refusal", q, n)
			}
		}
		var got []core.SecEvent
		for _, e := range f.sec.Events() {
			if e.Code == problem.CodeRedactionLint {
				got = append(got, e)
			}
		}
		if len(got) != 1 || got[0].RuleID != "token-baton" || got[0].Actor == nil || got[0].Actor.Handle != "impl" || got[0].Addr != clientAddr {
			t.Errorf("security events: %+v", got)
		}
		_, err = f.create("impl", "PA", "run it with the stored token", "PA:lint:2")
		f.want(err, "")
	})
}

// Stage 5 (A3): membership, access and an agent's acting role are rechecked
// under the lock, so a change made while the command waited refuses it: a
// member removed gets the 404 of stage 2a, an agent whose role label was
// taken away 403 role_not_held, a member made viewer 403 access_required.
func TestRemovedMemberWritesRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for _, c := range []struct {
			name, who, change, want string
		}{
			{"removed", "impl", "DELETE FROM membership WHERE workspace_id = 1 AND actor_id = 'p_impl'", problem.CodeNotFound},
			{"role taken away", "impl", `UPDATE membership SET role_labels = '["reviewer"]' WHERE workspace_id = 1 AND actor_id = 'p_impl'`,
				problem.CodeRoleNotHeld},
			{"made viewer", "dev", "UPDATE membership SET access = 'viewer' WHERE workspace_id = 1 AND actor_id = 'p_dev'",
				problem.CodeAccessRequired},
		} {
			f := newSfx(t, eng)
			held, release := holdAt(&f.hooks.BeforeLock, "stage.create")
			errc := make(chan error, 1)
			go func() {
				_, err := f.create(c.who, "PA", "while it changed", "PA:"+c.who+":1")
				errc <- err
			}()
			select {
			case <-held:
			case err := <-errc:
				t.Fatalf("%s: the create ended before the lock: %v", c.name, err)
			}
			f.exec(c.change)
			close(release)
			if got := problem.CodeOf(<-errc); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
			if n := f.count("SELECT COUNT(*) FROM ticket"); n != 0 {
				t.Errorf("%s: %d tickets stored by a refused write", c.name, n)
			}
		}
	})
}

// An operation that takes no credential at all (auth.login) runs
// anonymously and never asks the identifier, ignoring any cookie or token
// the request carries: a browser sends its old cookie, which may have
// ended, and that must not stop the human signing in again.
func TestAnonymousOperationIgnoresCredential(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		f.kill("lead")
		for _, c := range []core.CredentialInput{
			{Method: "POST"},
			{Method: "POST", Cookie: f.toks["lead"]},
			{Method: "POST", Bearer: "bt_s_unknown"},
			{Method: "POST", Bearer: f.toks["impl"]},
		} {
			r, err := f.e.Execute(ctx, "stage.login", c, &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
			f.want(err, "")
			if !r.Value.(*stageLoginOut).Anonymous {
				t.Errorf("%+v: not run anonymously", c)
			}
		}
		if n := f.id.calls(); n != 0 {
			t.Errorf("the identifier was asked %d times", n)
		}
	})
}

// Cmd.Cred is the credential input the write was identified by, filled in
// Execute's write path as ReadCmd.Cred is for reads, so a handler sees the
// client address (address binding, throttles) and the origin headers; a
// system write through ExecuteAs has none.
func TestCmdCarriesCredentialInput(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		in := core.CredentialInput{Method: "POST", Origin: "http://localhost:8080", Addr: clientAddr}
		r, err := f.e.Execute(ctx, "stage.login", in, &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.want(err, "")
		if out := r.Value.(*stageLoginOut); out.Addr != clientAddr.String() || out.Origin != in.Origin {
			t.Errorf("the command saw address %q and origin %q, want %s and %s", out.Addr, out.Origin, clientAddr, in.Origin)
		}
		r, err = f.e.ExecuteAs(ctx, "stage.login", core.System(""), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
		f.want(err, "")
		if out := r.Value.(*stageLoginOut); out.Addr != "" || out.Origin != "" {
			t.Errorf("a system write saw address %q and origin %q", out.Addr, out.Origin)
		}
	})
}

// A write whose time-out passes while a rule's statement runs answers 503
// busy, retryable, counted as timed out, and changes nothing (BAT-94). A
// Rules phase cannot return an error, so link.add's rules, as this one,
// keep a failed statement's error as an internal violation's text: the
// soak's PostgreSQL run got 500 internal "timeout: context deadline
// exceeded" from link.add so. So does one whose broken rule's refusal
// carries the internal violation beside it: the rules did not finish, so
// the refusal may be incomplete, and a retry gets the whole answer (R289
// S1). Each conversion logs one line with the operation and the internal
// text, which no answer carries, and Stats samples it (R289 S2). The same
// update in time then commits.
func TestRuleStatementPastTimeOutIsBusy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		key := f.mustCreate("lead", "PA")
		limit := 200 * time.Millisecond
		f.hooks.WriteTimeout = func(op string) time.Duration {
			if op == "stage.update" {
				return limit
			}
			return 0
		}
		v1 := int64(1)
		cases := []struct {
			name string
			body stageUpdateBody
		}{
			{"a rule's statement stopped", stageUpdateBody{Title: "late", ExpectedVersion: &v1, LateRule: true}},
			{"beside a broken rule's refusal", stageUpdateBody{Title: "late", ExpectedVersion: &v1, BreakRule: true, LateRule: true}},
		}
		writes := int64(0)
		for i, c := range cases {
			// On a busy computer the time-out can pass before the rules
			// start: that write is busy without a rule's statement, so the
			// next has twice the time, up to 3.2 of the statement's 5 s.
			var err error
			for f.late, limit = "", 200*time.Millisecond; f.late == "" && limit < 5*time.Second; limit *= 2 {
				_, err = f.update("lead", key, c.body)
				writes++
			}
			t.Logf("%s: the rule's statement: %s", c.name, f.late)
			if p := problem.As(err); p == nil || p.Code != problem.CodeBusy || p.Status != 503 || !p.Retryable {
				t.Errorf("%s: %v, want a retryable 503 busy", c.name, err)
			}
			if got, want := strings.Count(f.logs.String(), "level=WARN"), i+1; got != want {
				t.Errorf("%s: %d warnings logged, want %d: %s", c.name, got, want, f.logs.String())
			}
		}
		var timedOut int64
		var sample []string
		f.e.Stats.Read(func(st *core.Stats) { timedOut, sample = st.TimedOut, slices.Clone(st.BusyInternal) })
		if timedOut != writes {
			t.Errorf("%d writes counted as timed out, want %d", timedOut, writes)
		}
		if len(sample) != 2 || !strings.HasPrefix(sample[1], "stage.update: ") || !strings.Contains(sample[1], f.late) {
			t.Errorf("the sample %q, want two, each stage.update with %q", sample, f.late)
		}
		for _, line := range strings.Split(strings.TrimSpace(f.logs.String()), "\n") {
			if !strings.Contains(line, "op=stage.update") || !strings.Contains(line, f.late) {
				t.Errorf("a line without the operation or %q: %s", f.late, line)
			}
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.updated'"); n != 0 {
			t.Fatalf("%d ticket.updated events stored", n)
		}
		limit = 0
		if _, err := f.update("lead", key, stageUpdateBody{Title: "in time", ExpectedVersion: &v1}); err != nil {
			t.Fatal(err)
		}
	})
}

// Security events are recorded by whoever originates the refusal: core
// records the refusals it makes itself (stage 1's floor and kind, stage
// 2a's scope and access, the recheck's role, and Cmd.RequireHuman and
// RequireRole), once each, with the actor and the client address; not what
// the identifier refused, nor a refusal a handler built itself.
func TestCoreRecordsItsOwnRefusals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		key := f.mustCreate("impl", "PA")
		v := int64(1)
		f.actor("dead", core.Actor{Handle: "impl", Kind: core.KindAgent, Cred: core.CredSessionToken})
		f.kill("dead")
		for _, c := range []struct {
			name, who, want string
			recorded        bool
			run             func(who string) error
		}{
			{"the floor at stage 1", "impl", problem.CodeHumanOnly, true, func(who string) error {
				_, err := f.e.Execute(ctx, "stage.admin", f.cred(who), &stageNoteIn{WS: "PA", Body: stageNoteBody{Note: "n"}})
				return err
			}},
			{"a kind not listed", "impl-connection", problem.CodeAccessRequired, true, func(who string) error {
				_, err := f.create(who, "PA", "t", "PA:t:1")
				return err
			}},
			{"access at stage 2a", "dev", problem.CodeAccessRequired, true, func(who string) error {
				_, err := f.e.Execute(ctx, "stage.operator", f.cred(who), &stageInstanceIn{Body: stageNoteBody{Note: "n"}})
				return err
			}},
			{"scope at stage 2a", "impl-ro", problem.CodeScopeMissing, true, func(who string) error {
				_, err := f.create(who, "PA", "t", "PA:t:2")
				return err
			}},
			{"RequireHuman at stage 7", "impl", problem.CodeHumanOnly, true, func(who string) error {
				_, err := f.update(who, key, stageUpdateBody{HumanOnly: true, ExpectedVersion: &v})
				return err
			}},
			{"RequireRole at stage 7", "impl", problem.CodeRoleNotHeld, true, func(who string) error {
				_, err := f.update(who, key, stageUpdateBody{Role: "reviewer", ExpectedVersion: &v})
				return err
			}},
			{"the identifier's refusal", "dead", problem.CodeSessionEnded, false, func(who string) error {
				_, err := f.create(who, "PA", "t", "PA:t:3")
				return err
			}},
			{"a handler's own refusal", "impl", problem.CodeHumanOnly, false, func(who string) error {
				_, err := f.update(who, key, stageUpdateBody{OwnRefusal: true, ExpectedVersion: &v})
				return err
			}},
			{"not a security refusal", "impl", problem.CodeVersionRequired, false, func(who string) error {
				_, err := f.update(who, key, stageUpdateBody{})
				return err
			}},
		} {
			before := len(f.sec.Events())
			if got := problem.CodeOf(c.run(c.who)); got != c.want {
				t.Fatalf("%s: got %q, want %q", c.name, got, c.want)
			}
			evs := f.sec.Events()[before:]
			switch {
			case !c.recorded && len(evs) != 0:
				t.Errorf("%s: core recorded %+v", c.name, evs)
			case c.recorded && len(evs) != 1:
				t.Errorf("%s: %d events recorded, want 1", c.name, len(evs))
			case c.recorded:
				e := evs[0]
				if e.Code != c.want || e.Actor == nil || e.Actor.Handle != "impl" && e.Actor.Handle != "dev" || e.Addr != clientAddr {
					t.Errorf("%s: recorded %+v (actor %+v)", c.name, e, e.Actor)
				}
			}
		}
	})
}

// Stage 2: every string a request carries, in its path and its body, is
// valid UTF-8 without NUL, which Baton never stores.
func TestStage2RefusesNULAndInvalidUTF8(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		for _, c := range []struct {
			name, ws, title, field string
		}{
			{"NUL in the body", "PA", "a\x00b", "title"},
			{"invalid UTF-8 in the body", "PA", "a\xffb", "title"},
			{"invalid UTF-8 in the path", "P\xff", "t", "ws"},
		} {
			_, err := f.create("lead", c.ws, c.title, "")
			p := f.want(err, problem.CodeValidationFailed)
			if !strings.Contains(p.Field, c.field) {
				t.Errorf("%s: field %q, want %q", c.name, p.Field, c.field)
			}
		}
		if n := f.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Errorf("%d tickets stored", n)
		}
	})
}

// TestStagesPastTheReadLimit (R290): an error stages 1 to 2a meet once the
// read limit has passed is 503 busy; the same error in time is 500
// internal. A closed reader pool fails stage 2a's read either way.
func TestStagesPastTheReadLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		var es []*core.Engine // under read limits of their own
		for _, limit := range []time.Duration{time.Nanosecond, time.Minute} {
			reg := registry.New()
			f.declare(reg)
			e, err := core.New(ctx, f.st, reg, watermark.New(), f.id, f.sec, core.Config{Clock: clock.NewFake(clock.TestEpoch), ReadTimeout: limit})
			if err != nil {
				t.Fatal(err)
			}
			es = append(es, e)
		}
		f.st.R.Close()
		for i, code := range []string{problem.CodeBusy, problem.CodeInternal} {
			_, err := es[i].Execute(ctx, "stage.read", f.cred("view"), &stageReadIn{WS: "PA"})
			f.want(err, code)
		}
	})
}

// TestReadTimeOutIsBusy (BAT-171): a read whose statement runs out of time
// well inside the read limit, as one on a busy host does, is 503 busy and
// retryable, never a counted 500. On PostgreSQL the statement runs past a
// statement_timeout (57014); on SQLite, which has none, it is interrupted
// when its own context runs out.
func TestReadTimeOutIsBusy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		f.readFn = func(ctx context.Context, q store.Queryer) error {
			if eng == store.Postgres {
				if _, err := q.ExecContext(ctx, "SET LOCAL statement_timeout = 1"); err != nil {
					return err
				}
				_, err := q.ExecContext(ctx, "SELECT pg_sleep(1)")
				return err
			}
			sctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
			defer cancel()
			rows, err := q.QueryContext(sctx, "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c) SELECT x FROM c")
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
			}
			return rows.Err()
		}
		_, err := f.e.Execute(ctx, "stage.read", f.cred("view"), &stageReadIn{WS: "PA"})
		p := f.want(err, problem.CodeBusy)
		if p.Status != 503 || !p.Retryable || p.RetryAfterMs <= 0 {
			t.Errorf("status %d, retryable %v, retry_after_ms %d; want 503, retryable, with a retry_after", p.Status, p.Retryable, p.RetryAfterMs)
		}
		if f.e.Stats.Internal != 0 {
			t.Errorf("%d internal errors counted, want 0", f.e.Stats.Internal)
		}
		if eng == store.Postgres && !strings.Contains(f.logs.String(), "57014") {
			t.Errorf("the log does not keep the driver's error: %q", f.logs.String())
		}
	})
}

// TestReadConnLostIsBusy: a read whose database connection is lost
// (store.IsConnLost) is 503 busy and retryable, as a write's is, never a
// counted 500. On PostgreSQL another session ends the read's backend inside
// its transaction, and the read answers with what its next statement meets:
// the server's FATAL 57P01 (admin_shutdown), or, when the connection is
// already seen closed, driver.ErrBadConn. SQLite, in the server's own
// process, has no connection to lose, so its read meets that error as a
// driver gives it.
func TestReadConnLostIsBusy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		f.readFn = func(ctx context.Context, q store.Queryer) error {
			if eng != store.Postgres {
				return fmt.Errorf("reading: %w", driver.ErrBadConn)
			}
			var pid int64
			if err := q.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			if _, err := f.st.W.ExecContext(ctx, "SELECT pg_terminate_backend(?)", pid); err != nil {
				return err
			}
			_, err := q.ExecContext(ctx, "SELECT 1")
			if err == nil {
				return errors.New("the read's statement ran on a backend that was ended")
			}
			t.Logf("after its backend ended, the read met %v", err)
			return err
		}
		_, err := f.e.Execute(ctx, "stage.read", f.cred("view"), &stageReadIn{WS: "PA"})
		p := f.want(err, problem.CodeBusy)
		if p.Status != 503 || !p.Retryable || p.RetryAfterMs <= 0 {
			t.Errorf("status %d, retryable %v, retry_after_ms %d; want 503, retryable, with a retry_after", p.Status, p.Retryable, p.RetryAfterMs)
		}
		if f.e.Stats.Internal != 0 {
			t.Errorf("%d internal errors counted, want 0", f.e.Stats.Internal)
		}
	})
}
