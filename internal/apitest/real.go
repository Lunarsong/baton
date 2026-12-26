package apitest

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/registry"
	"baton/internal/store"
)

// NewReal builds the world New builds, through the real operations (plan
// section 9): workspaces PA and PB are made as the first start's seed makes
// its workspaces; lead completes setup with the setup link the server wrote
// to its data directory, which makes lead an operator and admin with role
// owner of every workspace; people are created with person.create and
// accept their invitation; agents are created with agent.create, added
// with member.add, given a connection with connection.add, enrolled with
// connection.enroll from their own address and install id, confirmed by
// lead, and start their session with session.start. Its Check runs every check, the identity and member
// checks included.
//
// While member.add is not yet built by its work package, memberships are
// inserted directly, and the world says so in the test log.
func NewReal(t testing.TB, engine store.Engine, opts ...Option) *World {
	t.Helper()
	w := start(t, engine, true, opts)
	if !w.Built("workspace.create") {
		t.Logf("apitest: workspace.create is not built yet, so PA and PB are inserted directly")
		w.insertWorkspaces(context.Background())
		w.skip = append(w.skip, "config")
		w.lead = w.setupLead()
		return w
	}
	w.lead = w.setupLead()
	w.createWorkspaces()
	return w
}

// NewBare serves the app on a fresh database with no cast and no
// operator: what a first start leaves, no workspace and the setup link in
// the data directory. Lead is nil until a test completes setup itself.
func NewBare(t testing.TB, engine store.Engine, opts ...Option) *World {
	t.Helper()
	w := start(t, engine, true, opts)
	return w
}

// DataDir returns the server's data directory.
func (w *World) DataDir() string { return w.dataDir }

// createWorkspaces makes PA and PB with workspace.create, lead their first
// admin with role owner, and with config.change declares PA's labels and
// turns both workspaces' claim_moves and release_moves_back off.
func (w *World) createWorkspaces() {
	t := w.T
	t.Helper()
	ctx := context.Background()
	for _, ws := range []struct{ key, name string }{{PA, "Project A"}, {PB, "Project B"}} {
		w.lead.Call("workspace.create", nil, map[string]any{"key": ws.key, "name": ws.name, "admin": LeadHandle}).WantStatus(t, http.StatusCreated)
		var id int64
		if err := w.store.R.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = ?", ws.key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		w.mu.Lock()
		w.ws[ws.key] = id
		w.mu.Unlock()
	}
	if !w.Built("config.change") {
		t.Logf("apitest: config.change is not built yet, so PA's labels are written directly")
		var cfg string
		if err := w.store.R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", PA).Scan(&cfg); err != nil {
			t.Fatal(err)
		}
		w.exec(ctx, "UPDATE workspace SET config = ? WHERE key = ?", withLabels(t, cfg, []string{"checkout", "docs"}), PA)
		w.skip = append(w.skip, "config")
		return
	}
	// Both leave claim_moves and release_moves_back off (absent), as New's
	// inserted workspaces do: a test that wants a claim or a release to
	// move its ticket turns them on (FlowMovesOn).
	for _, ws := range []string{PA, PB} {
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		delete(got.Config, "claim_moves")
		delete(got.Config, "release_moves_back")
		if ws == PA {
			got.Config["labels"] = []string{"checkout", "docs"}
		}
		w.lead.Call("config.change", P{"ws": ws}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)
	}
}

// Built reports whether a feature module binds the operation, rather than
// its stub answering it: tests of an operation another work package owns
// skip until it is built.
func (w *World) Built(op string) bool {
	w.mu.Lock()
	b, ok := w.built[op]
	w.mu.Unlock()
	if ok {
		return b
	}
	r := registry.New()
	api.Register(r)
	for _, m := range w.App.Modules {
		if m.Bind != nil {
			m.Bind(r, w.App.Deps)
		}
	}
	_, b = r.Binding(op)
	w.mu.Lock()
	w.built[op] = b
	w.mu.Unlock()
	return b
}

// Real reports whether the world was built through the real operations.
func (w *World) Real() bool { return w.real }

// Clock is the world's fake clock. Advance moves it as if every live
// session had kept making requests, so a test that moves time on (a board
// that hides done tickets after 7 days) keeps its cast signed in, short of
// the sessions' absolute limits: 24 hours for a session token, 30 days for
// a web session. Idle moves it with no one seen, for the tests of the idle
// limits themselves.
type Clock struct {
	*clock.Fake
	w *World
}

// Advance moves the clock forward by d and marks every live session as
// seen at the new time.
func (c *Clock) Advance(d time.Duration) {
	c.w.T.Helper()
	c.Fake.Advance(d)
	now := c.Fake.NowMs()
	c.w.exec(context.Background(), `INSERT INTO session_seen (session_id, last_seen_at)
		SELECT id, ? FROM session WHERE ended_at IS NULL
		ON CONFLICT (session_id) DO UPDATE SET last_seen_at = excluded.last_seen_at
		WHERE session_seen.last_seen_at < excluded.last_seen_at`, now)
}

// Idle moves the clock forward by d with no session seen: what the idle
// limits (12 hours for a web session, 30 minutes for a session token) and
// the expiry of codes and links measure.
func (c *Clock) Idle(d time.Duration) { c.Fake.Advance(d) }

// Advance is w.Clock.Advance.
func (w *World) Advance(d time.Duration) {
	w.T.Helper()
	w.Clock.Advance(d)
}

// SetupLink returns the setup link the server wrote to its data directory,
// while no operator exists.
func (w *World) SetupLink() string {
	w.T.Helper()
	b, err := os.ReadFile(filepath.Join(w.dataDir, "setup-link"))
	if err != nil {
		w.T.Fatalf("apitest: the setup-link file: %v", err)
	}
	return strings.TrimSpace(string(b))
}

// LinkToken returns the token a link carries: what follows "#", up to any
// "&" (an invitation or reset link names its handle after the token).
func LinkToken(link string) string {
	_, frag, _ := strings.Cut(link, "#")
	tok, _, _ := strings.Cut(frag, "&")
	return tok
}

// password is a cast member's password: random for each world.
func password() string { return "apitest-" + clock.Secret(10) }

// setupLead completes setup as lead with the setup link.
func (w *World) setupLead() *Client {
	t := w.T
	t.Helper()
	pw := password()
	r := w.Anonymous().WithToken(LinkToken(w.SetupLink())).Call("setup.complete", nil,
		map[string]any{"handle": LeadHandle, "password": pw, "workspace_key": "BASIC", "workspace_name": "Basic"}).WantStatus(t, http.StatusCreated)
	c := w.signedIn(r, LeadHandle, pw)
	return c
}

// SignedIn returns the web client of a sign-in's response
// (setup.complete, auth.login or password.link_accept): its cookie, CSRF
// token and session.
func (w *World) SignedIn(r *Response, handle, pw string) *Client {
	w.T.Helper()
	return w.signedIn(r, handle, pw)
}

// signedIn returns the web client of a sign-in's response.
func (w *World) signedIn(r *Response, handle, pw string) *Client {
	t := w.T
	t.Helper()
	var in api.SignedIn
	r.JSON(t, &in)
	cookie := cookieValue(r.Header)
	if cookie == "" {
		t.Fatalf("%s: no session cookie in %v", r.Op, r.Header.Values("Set-Cookie"))
	}
	var pid, cid string
	if err := w.store.R.QueryRowContext(context.Background(), "SELECT actor_id, credential_id FROM session WHERE id = ?", in.Session.ID).
		Scan(&pid, &cid); err != nil {
		t.Fatalf("apitest: %s's session: %v", handle, err)
	}
	w.mu.Lock()
	w.actors[handle] = pid
	w.passwords[handle] = pw
	w.mu.Unlock()
	return &Client{w: w, Handle: handle, Kind: "human", web: true, secret: cookie, csrf: csrfToken(in.CSRFToken), SessionID: in.Session.ID,
		CredentialID: cid, Password: pw}
}

// cookieValue reads the web session cookie a response sets.
func cookieValue(h http.Header) string {
	for _, ck := range (&http.Response{Header: h}).Cookies() {
		if (ck.Name == "baton_session" || ck.Name == "__Host-baton_session") && ck.Value != "" {
			return ck.Value
		}
	}
	return ""
}

// realHuman creates a person through person.create, accepts their
// invitation, and adds it to each workspace. A human the world already has
// signs in again with auth.login, as New's gives it another web session.
func (w *World) realHuman(handle string, access Access, roles []string, workspaces ...string) *Client {
	t := w.T
	t.Helper()
	w.mu.Lock()
	pw, known := w.passwords[handle]
	w.mu.Unlock()
	var c *Client
	if known {
		r := w.Anonymous().Call("auth.login", nil, map[string]any{"handle": handle, "password": pw}).WantStatus(t, http.StatusOK)
		c = w.signedIn(r, handle, pw)
	} else {
		var created api.PersonCreateOut
		w.lead.Call("person.create", nil, map[string]any{"handle": handle}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		pw = password()
		r := w.Anonymous().WithToken(LinkToken(created.InvitationLink)).Call("password.link_accept", nil,
			map[string]any{"password": pw}).WantStatus(t, http.StatusOK)
		c = w.signedIn(r, handle, pw)
	}
	for _, ws := range workspaces {
		w.addMember(ws, handle, string(access), roles)
	}
	return c
}

// realAgent adds an agent, its connection and its session through the real
// operations.
func (w *World) realAgent(handle, host, role string, spec agentSpec) *Client {
	t := w.T
	t.Helper()
	ctx := context.Background()
	w.mu.Lock()
	_, known := w.actors[handle]
	w.connections++
	addr := connectionAddr(w.connections)
	w.mu.Unlock()
	if !known {
		w.lead.Call("agent.create", nil, map[string]any{"handle": handle}).WantStatus(t, http.StatusCreated)
		var pid string
		if err := w.store.R.QueryRowContext(ctx, "SELECT id FROM actor WHERE handle = ?", handle).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		w.mu.Lock()
		w.actors[handle] = pid
		w.mu.Unlock()
	}
	acting := map[string]string{}
	for _, ws := range spec.workspaces {
		w.addMember(ws, handle, "agent", []string{role})
		acting[ws] = role
	}
	// lead adds the connection; its responsible human confirms it, signed in.
	confirmer := w.lead
	if spec.responsible != LeadHandle {
		w.mu.Lock()
		pw, ok := w.passwords[spec.responsible]
		w.mu.Unlock()
		if !ok {
			t.Fatalf("RunBy(%q): no person of that handle in the world", spec.responsible)
		}
		r := w.Anonymous().Call("auth.login", nil, map[string]any{"handle": spec.responsible, "password": pw}).WantStatus(t, http.StatusOK)
		confirmer = w.signedIn(r, spec.responsible, pw)
	}
	var added api.ConnectionAddOut
	w.lead.Call("connection.add", P{"handle": handle}, map[string]any{"host_label": host, "workspaces": spec.workspaces,
		"scopes": spec.scopes, "confirm": Powers(spec.scopes), "address_binding": spec.binding, "responsible": spec.responsible}).
		WantStatus(t, http.StatusCreated).JSON(t, &added)
	install := clock.Secret(16)
	var enrolled api.ConnectionEnrollOut
	w.Token(added.EnrolmentCode).From(addr).Call("connection.enroll", nil, map[string]any{"install_id": install, "host_label": host,
		"client_version": ClientVersion}).
		WantStatus(t, http.StatusCreated).JSON(t, &enrolled)
	confirmer.Call("connection.confirm", P{"handle": handle, "id": added.Connection.ID}, map[string]any{"expected_version": enrolled.Connection.Version}).
		WantStatus(t, http.StatusOK)
	connection := &Client{w: w, Handle: handle, Kind: "agent", secret: enrolled.ConnectionToken, Addr: addr, ConnectionID: added.Connection.ID,
		InstallID: install, HostLabel: host}
	if err := w.store.R.QueryRowContext(ctx, "SELECT id FROM credential WHERE connection_id = ? AND kind = 'connection_token' AND revoked_at IS NULL",
		added.Connection.ID).Scan(&connection.CredentialID); err != nil {
		t.Fatal(err)
	}
	var started api.SessionStartOut
	connection.Call("session.start", nil, map[string]any{"acting_roles": acting, "install_id": install, "host_label": host,
		"client_version": ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &started)
	c := &Client{w: w, Handle: handle, Kind: "agent", secret: started.SessionToken, Addr: addr, SessionID: started.Session.ID,
		ConnectionID: added.Connection.ID, InstallID: install, HostLabel: host, connection: connection}
	if err := w.store.R.QueryRowContext(ctx, "SELECT credential_id FROM session WHERE id = ?", c.SessionID).Scan(&c.CredentialID); err != nil {
		t.Fatal(err)
	}
	return c
}

// Powers returns the scopes among scopes that connection.add and
// connection.update need confirmed: decide, propose, provision and the
// arcs permission's levels, each listed in confirm (R95(a)). It is never
// nil, so a body sends a list.
func Powers(scopes []string) []string {
	out := []string{}
	for _, s := range scopes {
		switch s {
		case "decide", "propose", "provision", "arcs_propose", "arcs", "arcs_approve":
			out = append(out, s)
		}
	}
	return out
}

// addMember adds an actor to a workspace through member.add; a member
// that lacks some of the roles gains them through member.update. While
// those operations are not built, the membership row is written directly,
// and the member check is skipped.
func (w *World) addMember(ws, handle, access string, roles []string) {
	t := w.T
	t.Helper()
	ctx := context.Background()
	pid := w.ActorID(handle)
	var held string
	var version int64
	err := w.store.R.QueryRowContext(ctx, "SELECT role_labels, version FROM membership WHERE workspace_id = ? AND actor_id = ?",
		w.WS(ws), pid).Scan(&held, &version)
	member := err == nil
	if err != nil && !store.IsNoRows(err) {
		t.Fatal(err)
	}
	op := "member.add"
	if member {
		merged := mergeRoles(t, held, roles)
		if len(merged) == len(mergeRoles(t, held, nil)) {
			return // it holds every role already
		}
		roles, op = merged, "member.update"
	}
	if !w.Built(op) {
		t.Logf("apitest: %s is not built yet, so %s joins %s by a direct write", op, handle, ws)
		w.member(ctx, ws, pid, access, roles)
		w.skip = append(w.skip, "member")
		return
	}
	if member {
		w.lead.Call(op, P{"ws": ws, "handle": handle}, map[string]any{"expected_version": version, "roles": roles}).WantStatus(t, http.StatusOK)
		return
	}
	body := map[string]any{"handle": handle, "access": access}
	if len(roles) > 0 {
		body["roles"] = roles
	}
	w.lead.Call(op, P{"ws": ws}, body).WantStatus(t, http.StatusCreated)
}
