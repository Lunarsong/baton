package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

var guardEndLockOrder = guard.Declare("end_lock_order",
	"ending a session locks only the instance, not the workspaces it acts in, so an in-flight write there commits after the end")

// actorRow is a person's or an agent's row in the actor table.
// Theme, Palette and Shortcuts are a person's look and keyboard settings,
// NeedsGroup how their Dashboard groups its rows, and FoldSteps which
// steps a project's page folds for them; an agent's row
// carries them unused.
type actorRow struct {
	ID, Kind, Handle, DisplayName, PasswordHash, Theme, Palette, NeedsGroup, FoldSteps string
	Operator, Shortcuts                                                                bool
	DisabledAt                                                                         sql.NullInt64
	Version                                                                            int64
}

const actorCols = "id, kind, handle, display_name, password_hash, theme, palette, shortcuts, needs_group, fold_steps, operator, disabled_at, version"

func scanActor(row interface{ Scan(...any) error }) (*actorRow, error) {
	var p actorRow
	var op, keys int64
	if err := row.Scan(&p.ID, &p.Kind, &p.Handle, &p.DisplayName, &p.PasswordHash, &p.Theme, &p.Palette, &keys, &p.NeedsGroup, &p.FoldSteps, &op, &p.DisabledAt, &p.Version); err != nil {
		return nil, err
	}
	p.Operator, p.Shortcuts = op == 1, keys == 1
	return &p, nil
}

// actorBy reads an actor by "id" or "handle"; nil when there is none.
func actorBy(ctx context.Context, q store.Queryer, col, v string) (*actorRow, error) {
	p, err := scanActor(q.QueryRowContext(ctx, "SELECT "+actorCols+" FROM actor WHERE "+col+" = ?", v))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return p, err
}

// personView is a person as their own account, or an operator, sees them.
func (p *actorRow) personView() api.PersonView {
	return api.PersonView{Handle: p.Handle, DisplayName: p.DisplayName, Operator: p.Operator,
		Theme: p.Theme, Palette: p.Palette, Shortcuts: p.Shortcuts, NeedsGroup: p.NeedsGroup, FoldSteps: p.FoldSteps, Disabled: p.DisabledAt.Valid, Version: p.Version}
}

// agentView is an agent as an operator, or an admin of a workspace it is
// in, sees it.
func (p *actorRow) agentView() api.AgentView {
	return api.AgentView{Handle: p.Handle, DisplayName: p.DisplayName, Disabled: p.DisabledAt.Valid, Version: p.Version}
}

// kindWord is the word for an actor's kind in the names of its operations,
// events, object type and payload key: person for a human, agent for an
// agent (R115a, ruling 16).
func kindWord(kind string) string {
	if kind == core.KindHuman {
		return "person"
	}
	return "agent"
}

// kindTitle is kindWord capitalised, as a refusal's detail starts.
func kindTitle(kind string) string {
	if kind == core.KindHuman {
		return "Person"
	}
	return "Agent"
}

// workspace is one workspace's id, key and name.
type workspace struct {
	ID        int64
	Key, Name string
}

// workspaces reads every workspace, by id. An instance has few.
func workspaces(ctx context.Context, q store.Queryer) (map[int64]workspace, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, key, name FROM workspace ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]workspace{}
	for rows.Next() {
		var w workspace
		if err := rows.Scan(&w.ID, &w.Key, &w.Name); err != nil {
			return nil, err
		}
		out[w.ID] = w
	}
	return out, rows.Err()
}

// byKey looks workspace keys up: their ids, and the keys that name none.
func byKey(all map[int64]workspace, keys []string) (ids []int64, unknown []string) {
	idx := map[string]int64{}
	for id, w := range all {
		idx[w.Key] = id
	}
	seen := map[string]bool{}
	for _, k := range keys {
		// A key named twice counts once (finding r-25).
		if seen[k] {
			continue
		}
		seen[k] = true
		if id, ok := idx[k]; ok {
			ids = append(ids, id)
		} else {
			unknown = append(unknown, k)
		}
	}
	sortIDs(ids)
	return ids, unknown
}

// keysOf returns the keys of workspace ids, sorted; ids that no longer name
// a workspace are left out.
func keysOf(all map[int64]workspace, ids []int64) []string {
	out := []string{}
	for _, id := range ids {
		if w, ok := all[id]; ok {
			out = append(out, w.Key)
		}
	}
	sort.Strings(out)
	return out
}

// membership is one of an actor's memberships.
type membership struct {
	WS        int64
	Key, Name string
	Access    string
	Roles     []string
	// Arcs is the stored arcs level: "", propose or edit.
	Arcs string
}

// membershipsOf reads an actor's memberships in live workspaces, by
// workspace key: an archived workspace's are left out, as from every list
// across workspaces (R364).
func membershipsOf(ctx context.Context, q store.Queryer, actorID string) ([]membership, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.workspace_id, w.key, w.name, m.access, m.role_labels, m.arcs FROM membership m
		JOIN workspace w ON w.id = m.workspace_id WHERE m.actor_id = ? AND `+core.LiveWorkspace("w")+` ORDER BY w.key`, actorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []membership{}
	for rows.Next() {
		var m membership
		var labels string
		if err := rows.Scan(&m.WS, &m.Key, &m.Name, &m.Access, &labels, &m.Arcs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(labels), &m.Roles); err != nil {
			return nil, fmt.Errorf("membership role_labels: %w", err)
		}
		if m.Roles == nil {
			m.Roles = []string{}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// apiMemberships are a person's memberships as the session reads them,
// each with its arcs level (R257).
func apiMemberships(ms []membership) []api.Membership {
	out := make([]api.Membership, 0, len(ms))
	for _, m := range ms {
		out = append(out, api.Membership{Workspace: m.Key, Name: m.Name, Access: m.Access, Arcs: arcsLevel(m.Access, m.Arcs), Roles: m.Roles})
	}
	return out
}

// arcsLevel is a membership's arcs level as a page reads it (arcs plan,
// ruling 6; BAT-D40): an admin's is edit, a person's other membership its
// stored level, and an agent's none, its level being its connection's.
func arcsLevel(access, stored string) string {
	switch access {
	case "admin":
		return core.ArcsEdit
	case "agent":
		return ""
	}
	return stored
}

// adminOf returns the workspace ids an actor administers.
func adminOf(ms []membership) map[int64]bool {
	out := map[int64]bool{}
	for _, m := range ms {
		if m.Access == "admin" {
			out[m.WS] = true
		}
	}
	return out
}

// session is a session row.
type session struct {
	ID, Kind, ActorID, ConnectionID, CredentialID string
	ActingRoles                                   map[int64]string
	Responsible                                   string // the responsible human's id
	StartedAt, ExpiresAt                          int64
	EndedAt                                       sql.NullInt64
	EndReason, Address                            string
	Client, ClientVersion, Model, Harness         string
	HarnessVersion, ReportedHostLabel             string
	Version                                       int64
}

const sessionCols = `id, kind, actor_id, COALESCE(connection_id, ''), COALESCE(credential_id, ''), acting_roles,
	COALESCE(responsible_human, ''), started_at, expires_at, ended_at, COALESCE(end_reason, ''), address, client, client_version,
	model, harness, harness_version, reported_host_label, version`

func scanSession(row interface{ Scan(...any) error }) (*session, error) {
	var s session
	var roles string
	if err := row.Scan(&s.ID, &s.Kind, &s.ActorID, &s.ConnectionID, &s.CredentialID, &roles, &s.Responsible, &s.StartedAt,
		&s.ExpiresAt, &s.EndedAt, &s.EndReason, &s.Address, &s.Client, &s.ClientVersion, &s.Model, &s.Harness,
		&s.HarnessVersion, &s.ReportedHostLabel, &s.Version); err != nil {
		return nil, err
	}
	var err error
	if s.ActingRoles, err = auth.ActingRoles(roles); err != nil {
		return nil, fmt.Errorf("session %s acting_roles: %w", s.ID, err)
	}
	return &s, nil
}

// sessionsWhere reads the sessions a condition selects, oldest first.
func sessionsWhere(ctx context.Context, q store.Queryer, where string, args ...any) ([]*session, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+sessionCols+" FROM session WHERE "+where+" ORDER BY started_at, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// sessionByID reads one session; nil when there is none.
func sessionByID(ctx context.Context, q store.Queryer, id string) (*session, error) {
	s, err := scanSession(q.QueryRowContext(ctx, "SELECT "+sessionCols+" FROM session WHERE id = ?", id))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return s, err
}

// actsIn returns the workspace ids a session acts in: an agent run's acting
// roles; for a human's session, every workspace the human belongs to, since
// a human acts with all its labels.
func actsIn(ctx context.Context, q store.Queryer, s *session) ([]int64, error) {
	if s.Kind == "agent_run" {
		ids := make([]int64, 0, len(s.ActingRoles))
		for id := range s.ActingRoles {
			ids = append(ids, id)
		}
		sortIDs(ids)
		return ids, nil
	}
	ms, err := membershipsOf(ctx, q, s.ActorID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(ms))
	for _, m := range ms {
		ids = append(ids, m.WS)
	}
	sortIDs(ids)
	return ids, nil
}

// lockFor locks every workspace the live sessions act in, after the
// instance and in ascending id order (the spike's end_lock_order): a write
// one of them has in flight there commits before the session ends, and none
// starts after. It is called from Load.
func lockFor(c *core.Cmd, sessions []*session, extra ...int64) error {
	if guardEndLockOrder.Off() {
		return nil
	}
	set := map[int64]bool{}
	for _, id := range extra {
		set[id] = true
	}
	for _, s := range sessions {
		if s.EndedAt.Valid {
			continue
		}
		ids, err := actsIn(c.Ctx, c.Q, s)
		if err != nil {
			return err
		}
		for _, id := range ids {
			set[id] = true
		}
	}
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sortIDs(ids)
	if len(ids) == 0 {
		return nil
	}
	return c.LockWorkspaces(ids)
}

// endSessions ends each live session for reason, revokes its token or web
// session credential in the same command, so that a credential is live
// exactly while its session is, and records session.ended; then the claim
// ender ends the ended sessions' claims (A4), in the workspaces lockFor
// locked. It returns how many sessions it ended and the last
// session.ended's sequence number.
func endSessions(c *core.Cmd, sessions []*session, reason string) (n int, seq int64, err error) {
	return endSessionsWhy(c, sessions, reason, reason)
}

// endSessionsWhy is endSessions with why the claims it revokes end, when
// that is not the sessions' end reason: session.end's abandon ends the
// session "ended" and its claims "abandoned".
func endSessionsWhy(c *core.Cmd, sessions []*session, reason, why string) (n int, seq int64, err error) {
	var ended []string
	defer func() {
		if err != nil || len(ended) == 0 {
			return
		}
		if f := ClaimEnder(); f != nil {
			_, err = f(c, ended, why)
		}
	}()
	for _, s := range sessions {
		if s.EndedAt.Valid {
			continue
		}
		res, err := c.Tx.ExecContext(c.Ctx, `UPDATE session SET ended_at = ?, end_reason = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND ended_at IS NULL`, c.Now, reason, c.Now, by(c), s.ID)
		if err != nil {
			return n, seq, err
		}
		if k, _ := res.RowsAffected(); k != 1 {
			continue
		}
		if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET revoked_at = ?, revoked_by = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE session_id = ? AND revoked_at IS NULL`, c.Now, by(c), c.Now, by(c), s.ID); err != nil {
			return n, seq, err
		}
		s.EndedAt, s.EndReason, s.Version = sql.NullInt64{Int64: c.Now, Valid: true}, reason, s.Version+1
		payload := map[string]any{"session": s.ID, "kind": s.Kind, "actor": s.ActorID, "end_reason": reason}
		if s.ConnectionID != "" {
			payload["connection"] = s.ConnectionID
		}
		if seq, err = c.Emit(core.EventIn{Stream: core.Instance, Type: "session.ended", ObjectType: "session", ObjectID: s.ID,
			VersionAfter: s.Version, Payload: payload}); err != nil {
			return n, seq, err
		}
		n++
		ended = append(ended, s.ID)
	}
	return n, seq, nil
}

// cred is a credential row to insert.
type cred struct {
	ID, Kind, ActorID, ConnectionID, SessionID, ParentID, Label string
	Scopes                                                      []string
	Workspaces                                                  []int64
	ExpiresAt                                                   int64 // 0 for none
	SecretHash, BoundAddress                                    string
}

// insertCred inserts a credential issued by the command's actor at now.
func insertCred(c *core.Cmd, r cred) error {
	scopes := r.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	ws := r.Workspaces
	if ws == nil {
		ws = []int64{}
	}
	var expires sql.NullInt64
	if r.ExpiresAt > 0 {
		expires = sql.NullInt64{Int64: r.ExpiresAt, Valid: true}
	}
	_, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO credential (id, kind, actor_id, connection_id, session_id, parent_id, label, scopes,
		workspaces, issued_by, issued_at, expires_at, secret_hash, bound_address, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.Kind, nullable(r.ActorID), nullable(r.ConnectionID), nullable(r.SessionID), r.ParentID, r.Label,
		jsonText(scopes), jsonText(ws), by(c), c.Now, expires, r.SecretHash, r.BoundAddress, c.Now, by(c), c.Now, by(c))
	return err
}

// issued records credential.issued for a credential: its kind and what it
// is for, never its secret.
func issued(c *core.Cmd, r cred, extra map[string]any) (int64, error) {
	payload := map[string]any{"credential": r.ID, "kind": r.Kind}
	if r.ActorID != "" {
		payload["actor"] = r.ActorID
	}
	if r.ConnectionID != "" {
		payload["connection"] = r.ConnectionID
	}
	if r.ExpiresAt > 0 {
		payload["expires_at"] = r.ExpiresAt
	}
	for k, v := range extra {
		payload[k] = v
	}
	return c.Emit(core.EventIn{Stream: core.Instance, Type: "credential.issued", ObjectType: "credential", ObjectID: r.ID,
		VersionAfter: 1, Payload: payload})
}

// revokeCreds revokes every live credential a condition selects, records
// credential.revoked for each, and returns how many and the last event's
// sequence number.
func revokeCreds(c *core.Cmd, reason, where string, args ...any) (n int, seq int64, err error) {
	rows, err := c.Tx.QueryContext(c.Ctx, "SELECT id, kind, version FROM credential WHERE revoked_at IS NULL AND ("+where+") ORDER BY id", args...)
	if err != nil {
		return 0, 0, err
	}
	type hit struct {
		id, kind string
		version  int64
	}
	var hits []hit
	for rows.Next() {
		var h hit
		if err := rows.Scan(&h.id, &h.kind, &h.version); err != nil {
			rows.Close()
			return 0, 0, err
		}
		hits = append(hits, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	for _, h := range hits {
		if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET revoked_at = ?, revoked_by = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND revoked_at IS NULL`, c.Now, by(c), c.Now, by(c), h.id); err != nil {
			return n, seq, err
		}
		if seq, err = c.Emit(core.EventIn{Stream: core.Instance, Type: "credential.revoked", ObjectType: "credential", ObjectID: h.id,
			VersionAfter: h.version + 1, Payload: map[string]any{"credential": h.id, "kind": h.kind, "reason": reason}}); err != nil {
			return n, seq, err
		}
		n++
	}
	return n, seq, nil
}

// by is who a row records as its writer: the actor's actor, or system.
func by(c *core.Cmd) string {
	if c.Actor == nil || c.Actor.ID == "" {
		return "system"
	}
	return c.Actor.ID
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// jsonText is v as canonical JSON text.
func jsonText(v any) string {
	b, err := canon.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("identity: canonical JSON: %v", err))
	}
	return string(b)
}

// rolesText is acting roles as stored: workspace id (as text) to role.
func rolesText(roles map[int64]string) string {
	m := map[string]any{}
	for id, r := range roles {
		m[strconv.FormatInt(id, 10)] = r
	}
	return jsonText(m)
}

func sortIDs(ids []int64) { sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] }) }

// handles maps actor ids to handles.
func handles(ctx context.Context, q store.Queryer, ids ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if id == "" || out[id] != "" {
			continue
		}
		var h string
		err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h)
		if err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		out[id] = h
	}
	return out, nil
}

// sessionView is a session as the API shows it.
func sessionView(ctx context.Context, q store.Queryer, a *auth.Auth, all map[int64]workspace, s *session) (api.SessionView, error) {
	hs, err := handles(ctx, q, s.ActorID, s.Responsible)
	if err != nil {
		return api.SessionView{}, err
	}
	v := api.SessionView{ID: s.ID, Kind: s.Kind, Actor: hs[s.ActorID], Connection: s.ConnectionID, Responsible: hs[s.Responsible],
		ActingRoles: map[string]string{}, StartedAt: s.StartedAt, ExpiresAt: s.ExpiresAt, EndReason: s.EndReason,
		Client: s.Client, ClientVersion: s.ClientVersion, Model: s.Model, Harness: s.Harness, HarnessVersion: s.HarnessVersion}
	for id, r := range s.ActingRoles {
		if w, ok := all[id]; ok {
			v.ActingRoles[w.Key] = r
		}
	}
	if s.EndedAt.Valid {
		v.EndedAt = s.EndedAt.Int64
	}
	if s.ConnectionID != "" {
		if err := q.QueryRowContext(ctx, "SELECT host_label FROM connection WHERE id = ?", s.ConnectionID).Scan(&v.HostLabel); err != nil && !store.IsNoRows(err) {
			return v, err
		}
	} else if s.ReportedHostLabel != "" {
		v.HostLabel, v.HostLabelReported = s.ReportedHostLabel, true
	}
	seen, listened, err := a.Touches.Sighting(ctx, q, s.ID, s.StartedAt)
	if err != nil {
		return v, err
	}
	if seen > s.StartedAt {
		v.LastSeenAt = seen
	}
	v.ListenedAt = listened
	return v, nil
}

// notFound is the 404 of an unknown id, which an object outside the
// caller's scope gets too.
func notFound(what, id string) *problem.Problem {
	return problem.NotFound(what + " " + id)
}

// newID returns a new prefixed id.
func newID(prefix string) string { return clock.NewID(prefix) }

// unmarshal decodes a JSON column; empty text decodes as nothing.
func unmarshal(s string, v any) error {
	if s == "" {
		return nil
	}
	return json.Unmarshal([]byte(s), v)
}
