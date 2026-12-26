package apitest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"baton/internal/clock"
)

// Access is a human's access to a workspace.
type Access string

// The access levels a human may hold (agents hold agent).
const (
	Admin  Access = "admin"
	Member Access = "member"
	Viewer Access = "viewer"
)

// Session limits (plan section 4): a web session lasts 30 days, an agent
// session 24 hours.
const (
	webSessionLife   = 30 * 24 * time.Hour
	agentSessionLife = 24 * time.Hour
)

// Human adds a human with a web session and access to each workspace named,
// and returns its web client. Its role labels are none unless roles are
// given with WithRoles.
func (w *World) Human(handle string, access Access, workspaces ...string) *Client {
	w.T.Helper()
	if w.real {
		return w.realHuman(handle, access, nil, workspaces...)
	}
	return w.newHuman(context.Background(), handle, access, false, nil, workspaces...)
}

// HumanWithRoles is Human with role labels in every workspace named.
func (w *World) HumanWithRoles(handle string, access Access, roles []string, workspaces ...string) *Client {
	w.T.Helper()
	if w.real {
		return w.realHuman(handle, access, roles, workspaces...)
	}
	return w.newHuman(context.Background(), handle, access, false, roles, workspaces...)
}

func (w *World) newHuman(ctx context.Context, handle string, access Access, operator bool, roles []string, workspaces ...string) *Client {
	w.T.Helper()
	now := w.Clock.NowMs()
	pid := w.actor(ctx, handle, "human", operator)
	for _, ws := range workspaces {
		w.member(ctx, ws, pid, string(access), roles)
	}
	cookie := clock.NewToken("w")
	sid, cid := clock.NewID(clock.SessionPrefix), clock.NewID(clock.CredentialPrefix)
	expires := now + webSessionLife.Milliseconds()
	w.exec(ctx, `INSERT INTO credential (id, kind, actor_id, session_id, issued_by, issued_at, expires_at, secret_hash,
		bound_address, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'web_session', ?, ?, ?, ?, ?, ?, '127.0.0.1', ?, ?, ?, ?)`,
		cid, pid, sid, pid, now, expires, clock.TokenHash(cookie), now, pid, now, pid)
	w.exec(ctx, `INSERT INTO session (id, kind, actor_id, credential_id, started_at, expires_at, address, client,
		created_at, created_by, updated_at, updated_by)
		VALUES (?, 'web', ?, ?, ?, ?, '127.0.0.1', 'web', ?, ?, ?, ?)`,
		sid, pid, cid, now, expires, now, pid, now, pid)
	return &Client{w: w, Handle: handle, Kind: "human", web: true, secret: cookie, csrf: csrfToken(""), SessionID: sid, CredentialID: cid}
}

// actor returns an actor's id, adding it first if it is new.
func (w *World) actor(ctx context.Context, handle, kind string, operator bool) string {
	w.T.Helper()
	w.mu.Lock()
	id, ok := w.actors[handle]
	w.mu.Unlock()
	if ok {
		return id
	}
	id = clock.NewID(clock.ActorPrefix)
	now := w.Clock.NowMs()
	w.exec(ctx, `INSERT INTO actor (id, kind, handle, display_name, operator, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, 'system', ?, 'system')`, id, kind, handle, handle, boolInt(operator), now, now)
	w.mu.Lock()
	w.actors[handle] = id
	w.mu.Unlock()
	return id
}

// member adds a membership, or adds role labels to an existing one.
func (w *World) member(ctx context.Context, ws, pid, access string, roles []string) {
	w.T.Helper()
	id := w.WS(ws)
	now := w.Clock.NowMs()
	var held string
	err := w.store.R.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", id, pid).Scan(&held)
	if err == nil {
		merged := mergeRoles(w.T, held, roles)
		w.exec(ctx, "UPDATE membership SET role_labels = ?, version = version + 1, updated_at = ? WHERE workspace_id = ? AND actor_id = ?",
			rolesJSON(w.T, merged), now, id, pid)
		return
	}
	w.exec(ctx, `INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, id, pid, access, rolesJSON(w.T, roles), now, now)
}

// AgentOption changes how Agent adds a connection.
type AgentOption func(*agentSpec)

type agentSpec struct {
	workspaces  []string
	binding     string
	scopes      []string
	responsible string
}

// RunBy names the connection's responsible human, a person already in the
// world (lead when not given).
func RunBy(handle string) AgentOption { return func(s *agentSpec) { s.responsible = handle } }

// OnWorkspaces names the workspaces the agent's membership, connection and
// session span (PA when not given).
func OnWorkspaces(keys ...string) AgentOption {
	return func(s *agentSpec) { s.workspaces = keys }
}

// WithBinding sets the connection's address binding: subnet (the default),
// exact or off.
func WithBinding(b string) AgentOption { return func(s *agentSpec) { s.binding = b } }

// WithScopes sets the connection's token scopes (read and write when not
// given).
func WithScopes(scopes ...string) AgentOption { return func(s *agentSpec) { s.scopes = scopes } }

// connectionAddr is the client address of the world's nth connection: each on
// its own /24, so that the subnet binding tells them apart.
func connectionAddr(n int) string { return fmt.Sprintf("10.%d.0.10", n) }

// Agent adds an agent, if new, as an agent member with role in
// each workspace; a connection for it with host label host, enrolled with its
// own install id and confirmed by lead; its connection token; and a session
// acting with role in each workspace. It returns the session's client. Each
// connection gets its own client address, 10.N.0.10, sent as X-Forwarded-For.
func (w *World) Agent(handle, host, role string, opts ...AgentOption) *Client {
	w.T.Helper()
	ctx := context.Background()
	spec := agentSpec{workspaces: []string{PA}, binding: "subnet", scopes: []string{"read", "write"}, responsible: LeadHandle}
	for _, o := range opts {
		o(&spec)
	}
	if w.real {
		return w.realAgent(handle, host, role, spec)
	}
	now := w.Clock.NowMs()
	pid := w.actor(ctx, handle, "agent", false)
	lead, runBy := w.ActorID(LeadHandle), w.ActorID(spec.responsible)
	var wsIDs []int64
	acting := map[int64]string{}
	for _, ws := range spec.workspaces {
		w.member(ctx, ws, pid, "agent", []string{role})
		id := w.WS(ws)
		wsIDs = append(wsIDs, id)
		acting[id] = role
	}
	w.mu.Lock()
	w.connections++
	addr := connectionAddr(w.connections)
	w.mu.Unlock()

	mid, install := clock.NewID(clock.ConnectionPrefix), clock.Secret(16)
	w.exec(ctx, `INSERT INTO connection (id, agent_id, install_id, host_label, address_binding, workspaces, scopes, responsible_human,
		responsible_confirmed_at, enrolled_at, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		mid, pid, install, host, spec.binding, idsJSON(w.T, wsIDs), rolesJSON(w.T, spec.scopes), runBy, now, now, now, lead, now, lead)
	connectionToken, mcid := clock.NewToken("m"), clock.NewID(clock.CredentialPrefix)
	w.exec(ctx, `INSERT INTO credential (id, kind, actor_id, connection_id, scopes, workspaces, issued_by, issued_at, secret_hash,
		bound_address, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'connection_token', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		mcid, pid, mid, rolesJSON(w.T, spec.scopes), idsJSON(w.T, wsIDs), lead, now, clock.TokenHash(connectionToken), addr, now, lead, now, lead)

	sessionToken, sid, scid := clock.NewToken("s"), clock.NewID(clock.SessionPrefix), clock.NewID(clock.CredentialPrefix)
	expires := now + agentSessionLife.Milliseconds()
	w.exec(ctx, `INSERT INTO credential (id, kind, actor_id, connection_id, session_id, scopes, workspaces, issued_by, issued_at,
		expires_at, secret_hash, bound_address, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'session_token', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		scid, pid, mid, sid, rolesJSON(w.T, spec.scopes), idsJSON(w.T, wsIDs), pid, now, expires, clock.TokenHash(sessionToken), addr,
		now, pid, now, pid)
	w.exec(ctx, `INSERT INTO session (id, kind, actor_id, connection_id, credential_id, acting_roles, responsible_human, started_at,
		expires_at, address, client, client_version, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'agent_run', ?, ?, ?, ?, ?, ?, ?, ?, 'cli', 'apitest', ?, ?, ?, ?)`,
		sid, pid, mid, scid, actingJSON(w.T, acting), runBy, now, expires, addr, now, pid, now, pid)

	connection := &Client{w: w, Handle: handle, Kind: "agent", secret: connectionToken, Addr: addr, ConnectionID: mid, InstallID: install,
		HostLabel: host, CredentialID: mcid}
	return &Client{w: w, Handle: handle, Kind: "agent", secret: sessionToken, Addr: addr, SessionID: sid, ConnectionID: mid,
		InstallID: install, HostLabel: host, CredentialID: scid, connection: connection}
}

// mergeRoles adds roles to a canonical list of role labels.
func mergeRoles(t testing.TB, held string, roles []string) []string {
	t.Helper()
	var out []string
	if err := json.Unmarshal([]byte(held), &out); err != nil {
		t.Fatalf("apitest: role_labels %s: %v", held, err)
	}
	for _, r := range roles {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}
