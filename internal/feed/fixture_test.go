package feed_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/feed"
	"baton/internal/httpapi"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/watermark"
)

var ctx = context.Background()

// fx is one test's server on a fresh database. Its registry declares every
// operation of the contract; the feed binds event.read; the writes the tests
// need (ticket.create, ticket.update, session.end, connection.revoke) are bound
// to small test handlers, and every other operation to a stub. The engine
// runs with a fake clock, core's test hooks, and a fake identifier that
// reads the same credential, session, connection and actor rows the
// identity package writes. The feed's code is the real one; nothing else
// the tests touch belongs to another work package.
type fx struct {
	t     *testing.T
	eng   store.Engine
	st    *store.Store
	reg   *registry.Registry
	e     *core.Engine
	hub   *watermark.Hub
	feed  *feed.Feed
	clock *clock.Fake
	hooks *core.Hooks
	ws    map[string]int64
	// lead is an operator, admin with role owner of PA and PB, in a web
	// session.
	lead *who

	keys atomic.Int64
	srv  *httptest.Server
}

func newFx(t *testing.T, eng store.Engine) *fx {
	t.Helper()
	return newFxConfig(t, eng, config.Config{})
}

// newFxConfig is newFx with the server's settings cfg, which the feed's
// Bind reads (its --max-poll-wait).
func newFxConfig(t *testing.T, eng store.Engine, cfg config.Config) *fx {
	t.Helper()
	f := &fx{t: t, eng: eng, clock: clock.NewFake(clock.TestEpoch), hooks: &core.Hooks{}, ws: map[string]int64{}}
	f.st = testenv.Open(t, eng, func(o *store.Options) { o.NonDurable = true })
	f.reg = registry.New()
	api.Register(f.reg)
	f.feed = feed.New()
	f.feed.Module().Bind(f.reg, deps.Deps{Config: cfg})
	bindTestWrites(f.reg)
	f.must(httpapi.BindStubs(f.reg, nil))
	f.must(f.reg.Validate())
	f.hub = watermark.New()
	e, err := core.New(ctx, f.st, f.reg, f.hub, fakeID{f.clock}, nil, core.Config{Clock: f.clock, Hooks: f.hooks})
	f.must(err)
	f.e = e
	t.Cleanup(func() {
		if f.srv != nil {
			f.srv.Close()
		}
		if err := check.Run(ctx, f.st.R, check.Foundation()); err != nil {
			t.Errorf("invariant checks: %v", err)
		}
		if internal, early, msgs := e.Stats.Failures(); internal > 0 || early > 0 {
			t.Errorf("%d internal errors and %d early busy refusals: %v", internal, early, msgs)
		}
	})
	now := f.clock.NowMs()
	for i, k := range []string{"PA", "PB"} {
		id := int64(i + 1)
		f.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, '{}', ?, 'system', ?, 'system')`, id, k, "Project "+k[1:], now, now)
		f.ws[k] = id
	}
	f.exec("UPDATE instance SET next_workspace_id = 3 WHERE id = 1")
	f.lead = f.human("lead", true, map[string]string{"PA": "admin", "PB": "admin"})
	return f
}

func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.st.W.ExecContext(ctx, q, args...)
	f.must(err)
}

// epoch returns the instance's epoch.
func (f *fx) epoch() string {
	f.t.Helper()
	var ep string
	f.must(f.st.R.QueryRowContext(ctx, "SELECT epoch FROM instance WHERE id = 1").Scan(&ep))
	return ep
}

// head returns a workspace's committed head, as its row holds it.
func (f *fx) head(ws string) int64 {
	f.t.Helper()
	seq, _, err := store.StreamHead(ctx, f.st.R, f.ws[ws])
	f.must(err)
	return seq
}

// who is one credential of the cast.
type who struct {
	f      *fx
	handle string
	// token is the bearer token, or the web session's cookie when web.
	token string
	web   bool
	// actorID, sessionID, connectionID and credentialID identify it.
	actorID, sessionID, connectionID, credentialID string
	host                                           string
	// connection is an agent session's connection token.
	connection *who
}

func (f *fx) actor(handle, kind string, operator bool) string {
	f.t.Helper()
	var id string
	err := f.st.R.QueryRowContext(ctx, "SELECT id FROM actor WHERE handle = ?", handle).Scan(&id)
	if err == nil {
		return id
	}
	if !store.IsNoRows(err) {
		f.t.Fatal(err)
	}
	id = clock.NewID(clock.ActorPrefix)
	now := f.clock.NowMs()
	op := 0
	if operator {
		op = 1
	}
	f.exec(`INSERT INTO actor (id, kind, handle, display_name, operator, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, 'system', ?, 'system')`, id, kind, handle, handle, op, now, now)
	return id
}

// member adds a membership, if there is none.
func (f *fx) member(ws, pid, access string, roles ...string) {
	f.t.Helper()
	var n int
	f.must(f.st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ?", f.ws[ws], pid).Scan(&n))
	if n > 0 {
		return
	}
	labels, _ := json.Marshal(append([]string{}, roles...))
	now := f.clock.NowMs()
	f.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, f.ws[ws], pid, access, string(labels), now, now)
}

// human adds a human with access to each workspace named and a web session.
func (f *fx) human(handle string, operator bool, access map[string]string) *who {
	f.t.Helper()
	pid := f.actor(handle, "human", operator)
	for ws, a := range access {
		roles := []string{}
		if a == "admin" {
			roles = []string{"owner"}
		}
		f.member(ws, pid, a, roles...)
	}
	now := f.clock.NowMs()
	cookie, sid, cid := clock.NewToken("w"), clock.NewID(clock.SessionPrefix), clock.NewID(clock.CredentialPrefix)
	expires := now + (30 * 24 * time.Hour).Milliseconds()
	f.exec(`INSERT INTO credential (id, kind, actor_id, session_id, issued_by, issued_at, expires_at, secret_hash,
		created_at, created_by, updated_at, updated_by) VALUES (?, 'web_session', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cid, pid, sid, pid, now, expires, clock.TokenHash(cookie), now, pid, now, pid)
	f.exec(`INSERT INTO session (id, kind, actor_id, credential_id, started_at, expires_at, client,
		created_at, created_by, updated_at, updated_by) VALUES (?, 'web', ?, ?, ?, ?, 'web', ?, ?, ?, ?)`,
		sid, pid, cid, now, expires, now, pid, now, pid)
	return &who{f: f, handle: handle, token: cookie, web: true, actorID: pid, sessionID: sid, credentialID: cid}
}

// agent adds an agent, if new, as an agent member with role in
// each workspace of acting; a connection with host label host whose token lists
// those workspaces; and a session acting there with role. It returns the
// session's credential; its connection token is .connection.
func (f *fx) agent(handle, host, role string, acting ...string) *who {
	f.t.Helper()
	if len(acting) == 0 {
		acting = []string{"PA"}
	}
	pid := f.actor(handle, "agent", false)
	var ids []int64
	roles := map[string]string{}
	for _, ws := range acting {
		f.member(ws, pid, "agent", role)
		ids = append(ids, f.ws[ws])
		roles[strconv.FormatInt(f.ws[ws], 10)] = role
	}
	wsJSON, _ := json.Marshal(ids)
	rolesJSON := string(canon.MustMarshal(map[string]any{}))
	if len(roles) > 0 {
		m := map[string]any{}
		for k, v := range roles {
			m[k] = v
		}
		rolesJSON = string(canon.MustMarshal(m))
	}
	now := f.clock.NowMs()
	lead := f.lead.actorID
	mid := clock.NewID(clock.ConnectionPrefix)
	f.exec(`INSERT INTO connection (id, agent_id, install_id, host_label, workspaces, scopes, responsible_human,
		responsible_confirmed_at, enrolled_at, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, '["read","write"]', ?, ?, ?, ?, ?, ?, ?)`,
		mid, pid, clock.Secret(16), host, string(wsJSON), lead, now, now, now, lead, now, lead)
	mtok, mcid := clock.NewToken("m"), clock.NewID(clock.CredentialPrefix)
	f.exec(`INSERT INTO credential (id, kind, actor_id, connection_id, scopes, workspaces, issued_by, issued_at, secret_hash,
		created_at, created_by, updated_at, updated_by) VALUES (?, 'connection_token', ?, ?, '["read","write"]', ?, ?, ?, ?, ?, ?, ?, ?)`,
		mcid, pid, mid, string(wsJSON), lead, now, clock.TokenHash(mtok), now, lead, now, lead)
	stok, sid, scid := clock.NewToken("s"), clock.NewID(clock.SessionPrefix), clock.NewID(clock.CredentialPrefix)
	expires := now + (24 * time.Hour).Milliseconds()
	f.exec(`INSERT INTO credential (id, kind, actor_id, connection_id, session_id, scopes, workspaces, issued_by, issued_at,
		expires_at, secret_hash, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'session_token', ?, ?, ?, '["read","write"]', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		scid, pid, mid, sid, string(wsJSON), pid, now, expires, clock.TokenHash(stok), now, pid, now, pid)
	f.exec(`INSERT INTO session (id, kind, actor_id, connection_id, credential_id, acting_roles, responsible_human, started_at,
		expires_at, client, client_version, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'agent_run', ?, ?, ?, ?, ?, ?, ?, 'cli', 'test', ?, ?, ?, ?)`,
		sid, pid, mid, scid, rolesJSON, lead, now, expires, now, pid, now, pid)
	connection := &who{f: f, handle: handle, token: mtok, actorID: pid, connectionID: mid, credentialID: mcid, host: host}
	return &who{f: f, handle: handle, token: stok, actorID: pid, sessionID: sid, connectionID: mid, credentialID: scid,
		host: host, connection: connection}
}

func (w *who) cred(method string) core.CredentialInput {
	c := core.CredentialInput{Method: method, Host: "127.0.0.1"}
	if w.web {
		c.Cookie = w.token
	} else {
		c.Bearer = w.token
	}
	return c
}

// execute runs an operation as w and returns its reply or refusal.
func (w *who) execute(c context.Context, op string, in any) (*core.Reply, error) {
	spec, ok := w.f.reg.Spec(op)
	if !ok {
		w.f.t.Fatalf("no operation %s", op)
	}
	return w.f.e.Execute(c, op, w.cred(spec.Method), in)
}

// create makes a ticket in ws and returns its key.
func (w *who) create(ws, title string) string {
	w.f.t.Helper()
	key := fmt.Sprintf("%s:test:%d", ws, w.f.keys.Add(1))
	r, err := w.execute(ctx, "ticket.create", &api.TicketCreateIn{WS: ws, Body: api.TicketCreateBody{IdempotencyKey: key, Title: title}})
	if err != nil {
		w.f.t.Fatalf("ticket.create as %s: %v", w.handle, err)
	}
	return r.Value.(*api.TicketCreateOut).Ticket.Key
}

// update retitles a ticket.
func (w *who) update(key, title string) {
	w.f.t.Helper()
	if _, err := w.execute(ctx, "ticket.update", &api.TicketUpdateIn{Key: key, Body: api.TicketUpdateBody{Title: title}}); err != nil {
		w.f.t.Fatalf("ticket.update as %s: %v", w.handle, err)
	}
}

// read runs event.read as w.
func (w *who) read(c context.Context, in api.EventReadIn) (*api.EventReadOut, error) {
	r, err := w.execute(c, "event.read", &in)
	if err != nil {
		return nil, err
	}
	return r.Value.(*api.EventReadOut), nil
}

// mustRead is read, failing the test on a refusal.
func (w *who) mustRead(in api.EventReadIn) *api.EventReadOut {
	w.f.t.Helper()
	p, err := w.read(ctx, in)
	if err != nil {
		w.f.t.Fatalf("event.read %+v as %s: %v", in, w.handle, err)
	}
	return p
}

// server serves the fixture's registry over HTTP, configured as baton serve
// configures it: the defaults, with the server's own loopback URL as
// public_url, which names the session cookie and the same origin.
func (f *fx) server() *httptest.Server {
	if f.srv == nil {
		f.srv = httptest.NewUnstartedServer(nil)
		cfg := config.Default()
		cfg.PublicURL = "http://" + f.srv.Listener.Addr().String()
		f.srv.Config.Handler = httpapi.New(deps.Deps{Store: f.st, Core: f.e, Clock: f.clock, Config: cfg, Watermark: f.hub}, f.reg)
		f.srv.Start()
	}
	return f.srv
}

// get sends GET path as w and returns the status, headers and body.
func (w *who) get(path string) (int, http.Header, []byte) {
	w.f.t.Helper()
	srv := w.f.server()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	w.f.must(err)
	if w.web {
		req.AddCookie(&http.Cookie{Name: httpapi.SessionCookieLoopback, Value: w.token})
		req.Header.Set("Origin", srv.URL)
	} else {
		req.Header.Set("Authorization", "Bearer "+w.token)
	}
	res, err := srv.Client().Do(req)
	w.f.must(err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	w.f.must(err)
	return res.StatusCode, res.Header, b
}

// code returns a refusal's code, or "".
func code(err error) string { return problem.CodeOf(err) }

// bindTestWrites binds the writes the feed's tests make to small handlers:
// enough to record the events a real handler records, in the same streams.
func bindTestWrites(r *registry.Registry) {
	bindDecisionWrites(r)
	bindAddressedWrites(r)
	core.BindWrite(r, "ticket.create", core.Write[api.TicketCreateIn, struct{}, api.TicketCreateOut]{
		Apply: func(c *core.Cmd, in *api.TicketCreateIn, _ *struct{}) (*api.TicketCreateOut, error) {
			var n int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT next_ticket_no FROM workspace WHERE id = ?", c.WS).Scan(&n); err != nil {
				return nil, err
			}
			id, key := clock.NewID(clock.TicketPrefix), c.WSKey+"-"+strconv.FormatInt(n, 10)
			seq, err := c.Emit(core.EventIn{Type: "ticket.created", ObjectType: "ticket", ObjectID: id, VersionAfter: 1,
				TicketIDs: []string{id}, Payload: map[string]any{"title": in.Body.Title, "state": "backlog"}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority,
				state_entered_at, updated_seq, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, 'task', ?, 'backlog', 'normal', ?, ?, ?, ?, ?, ?)`,
				id, c.WS, n, in.Body.Title, c.Now, seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET next_ticket_no = ? WHERE id = ?", n+1, c.WS); err != nil {
				return nil, err
			}
			return &api.TicketCreateOut{Ticket: api.TicketRef{Key: key, Version: 1}, EventSeq: seq}, nil
		},
	})
	type ticket struct {
		id      string
		version int64
	}
	core.BindWrite(r, "ticket.update", core.Write[api.TicketUpdateIn, ticket, api.TicketUpdateOut]{
		Load: func(c *core.Cmd, in *api.TicketUpdateIn) (*ticket, error) {
			_, n, _ := core.SplitTicketKey(in.Key)
			var t ticket
			err := c.Q.QueryRowContext(c.Ctx, "SELECT id, version FROM ticket WHERE workspace_id = ? AND number = ?", c.WS, n).Scan(&t.id, &t.version)
			if store.IsNoRows(err) {
				return nil, problem.NotFound("Ticket " + in.Key)
			}
			c.SetTarget("ticket", t.id)
			return &t, err
		},
		Apply: func(c *core.Cmd, in *api.TicketUpdateIn, t *ticket) (*api.TicketUpdateOut, error) {
			seq, err := c.Emit(core.EventIn{Type: "ticket.updated", ObjectType: "ticket", ObjectID: t.id, VersionAfter: t.version + 1,
				TicketIDs: []string{t.id}, Payload: map[string]any{"title": in.Body.Title}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, "UPDATE ticket SET title = ?, version = ?, updated_seq = ? WHERE id = ?",
				in.Body.Title, t.version+1, seq, t.id); err != nil {
				return nil, err
			}
			return &api.TicketUpdateOut{Ticket: api.TicketRef{Key: in.Key, Version: t.version + 1}, EventSeq: seq}, nil
		},
	})
	// session.end and connection.revoke commit to the instance stream, where
	// a waiting long-poll's recheck wakes.
	core.BindWrite(r, "session.end", core.Write[api.SessionEndIn, struct{}, api.SessionEndOut]{
		Apply: func(c *core.Cmd, in *api.SessionEndIn, _ *struct{}) (*api.SessionEndOut, error) {
			if _, err := c.Q.ExecContext(c.Ctx, "UPDATE session SET ended_at = ?, end_reason = 'ended', version = version + 1 WHERE id = ?", c.Now, in.ID); err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, "UPDATE credential SET revoked_at = ? WHERE session_id = ? AND kind = 'session_token'", c.Now, in.ID); err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: "session.ended", ObjectType: "session", ObjectID: in.ID, Payload: map[string]any{"end_reason": "ended"}})
			if err != nil {
				return nil, err
			}
			return &api.SessionEndOut{Session: api.SessionEnded{ID: in.ID, EndReason: "ended"}, EventSeq: seq}, nil
		},
	})
	core.BindWrite(r, "connection.revoke", core.Write[api.ConnectionRevokeIn, struct{}, api.ConnectionRevokeOut]{
		Apply: func(c *core.Cmd, in *api.ConnectionRevokeIn, _ *struct{}) (*api.ConnectionRevokeOut, error) {
			for _, q := range []string{
				"UPDATE connection SET revoked_at = ?, version = version + 1 WHERE id = ?",
				"UPDATE credential SET revoked_at = ? WHERE connection_id = ? AND revoked_at IS NULL",
			} {
				if _, err := c.Q.ExecContext(c.Ctx, q, c.Now, in.ID); err != nil {
					return nil, err
				}
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE session SET ended_at = ?, end_reason = 'connection_revoked', version = version + 1
				WHERE connection_id = ? AND ended_at IS NULL`, c.Now, in.ID)
			if err != nil {
				return nil, err
			}
			ended, _ := res.RowsAffected()
			seq, err := c.Emit(core.EventIn{Type: "connection.revoked", ObjectType: "connection", ObjectID: in.ID, VersionAfter: 2,
				Payload: map[string]any{"reason": in.Body.Reason}})
			if err != nil {
				return nil, err
			}
			return &api.ConnectionRevokeOut{Connection: api.ConnectionRevoked{ID: in.ID, Version: 2, Revoked: true}, SessionsEnded: int(ended), EventSeq: seq}, nil
		},
	})
}

// fakeID identifies a bearer token or the session cookie by its hash, from
// the rows the fixture inserts, and refuses a dead one with the 401 plan
// section 4 names; Recheck re-reads the same rows at the command's time.
type fakeID struct{ clock clock.Clock }

func (f fakeID) Identify(ctx context.Context, q store.Queryer, in core.CredentialInput) (*core.Actor, error) {
	secret := in.Bearer
	if secret == "" {
		secret = in.Cookie
	}
	if secret == "" {
		return nil, problem.Unauthenticated("")
	}
	var id string
	err := q.QueryRowContext(ctx, "SELECT id FROM credential WHERE secret_hash = ?", clock.TokenHash(secret)).Scan(&id)
	if store.IsNoRows(err) {
		return nil, problem.Unauthenticated("")
	}
	if err != nil {
		return nil, err
	}
	return actor(ctx, q, id, f.clock.NowMs())
}

func (fakeID) Recheck(ctx context.Context, c *core.Cmd) error {
	_, err := actor(ctx, c.Q, c.Actor.CredentialID, c.Now)
	return err
}

// actor reads credential id and what it hangs from, as at now.
func actor(ctx context.Context, q store.Queryer, id string, now int64) (*core.Actor, error) {
	var kind string
	var actor, connection, session sql.NullString
	var expires, revoked sql.NullInt64
	if err := q.QueryRowContext(ctx, "SELECT kind, actor_id, connection_id, session_id, expires_at, revoked_at FROM credential WHERE id = ?", id).
		Scan(&kind, &actor, &connection, &session, &expires, &revoked); err != nil {
		return nil, err
	}
	a := &core.Actor{CredentialID: id, ID: actor.String, ConnectionID: connection.String, SessionID: session.String}
	switch kind {
	case "web_session":
		a.Cred = core.CredWebSession
	case "session_token":
		a.Cred = core.CredSessionToken
	case "connection_token":
		a.Cred = core.CredConnectionToken
	default:
		return nil, problem.Unauthenticated("")
	}
	sessioned := a.SessionID != ""
	if sessioned {
		var acting string
		var ended sql.NullInt64
		var reason sql.NullString
		var sexpires int64
		if err := q.QueryRowContext(ctx, "SELECT acting_roles, ended_at, end_reason, expires_at, client FROM session WHERE id = ?", a.SessionID).
			Scan(&acting, &ended, &reason, &sexpires, &a.Client); err != nil {
			return nil, err
		}
		switch {
		case ended.Valid:
			return nil, problem.SessionEnded(a.SessionID, reason.String)
		case now >= sexpires:
			return nil, problem.SessionEnded(a.SessionID, "expired")
		}
		var roles map[string]string
		if err := json.Unmarshal([]byte(acting), &roles); err != nil {
			return nil, err
		}
		a.Roles = map[int64]string{}
		for ws, r := range roles {
			n, err := strconv.ParseInt(ws, 10, 64)
			if err != nil {
				return nil, err
			}
			a.Roles[n] = r
		}
	}
	switch {
	case revoked.Valid && sessioned:
		return nil, problem.SessionEnded(a.SessionID, "revoked")
	case revoked.Valid:
		return nil, problem.TokenRevoked("")
	case expires.Valid && now >= expires.Int64:
		return nil, problem.Unauthenticated("The credential has expired.")
	}
	if a.ConnectionID != "" {
		var mrevoked sql.NullInt64
		if err := q.QueryRowContext(ctx, "SELECT host_label, revoked_at FROM connection WHERE id = ?", a.ConnectionID).Scan(&a.HostLabel, &mrevoked); err != nil {
			return nil, err
		}
		if mrevoked.Valid {
			if sessioned {
				return nil, problem.SessionEnded(a.SessionID, "connection_revoked")
			}
			return nil, problem.TokenRevoked("")
		}
	}
	var operator int64
	if err := q.QueryRowContext(ctx, "SELECT handle, kind, operator FROM actor WHERE id = ?", a.ID).Scan(&a.Handle, &a.Kind, &operator); err != nil {
		return nil, err
	}
	a.Operator = operator == 1
	return a, nil
}

// within fails the test unless got arrives before d.
func within[T any](t *testing.T, d time.Duration, what string, got <-chan T) T {
	t.Helper()
	select {
	case v := <-got:
		return v
	case <-time.After(d):
		t.Fatalf("%s: nothing within %s", what, d)
	}
	var zero T
	return zero
}

// waitFor polls cond every 5 ms for up to 5 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("waited 5 s for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func seqs(p *api.EventReadOut) []int64 {
	var out []int64
	for _, e := range p.Events {
		out = append(out, e.Seq)
	}
	return out
}

func types(p *api.EventReadOut) string {
	var out []string
	for _, e := range p.Events {
		out = append(out, e.Type)
	}
	return strings.Join(out, ",")
}

var _ = testenv.ForEach
