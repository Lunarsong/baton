package core

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"baton/spike/internal/guard"
)

// Actor is the identity behind a write: principal, kind, credential, machine
// and session, plus the session's acting role per workspace (design 3).
type Actor struct {
	SessionID   string
	PrincipalID string
	Kind        string // agent, human or system
	Credential  string // session_token, machine_token or system
	MachineID   string
	Roles       map[int64]string
}

var systemActor = Actor{PrincipalID: "system", Kind: "system", Credential: "system"}

func (a Actor) label() string {
	if a.SessionID == "" {
		return a.PrincipalID
	}
	return a.SessionID
}

// ---- Bookkeeping set-up (configuration is out of the spike's scope) ----

// CreateWorkspace adds a workspace with an explicit id.
func (s *Service) CreateWorkspace(ctx context.Context, id int64, key string) error {
	_, err := s.db.W.ExecContext(ctx, "INSERT INTO workspace (id, key) VALUES (?, ?)", id, key)
	if err == nil {
		s.feed.Advance(id, 0)
	}
	return err
}

// AddPrincipal adds a principal and returns its id (its handle).
func (s *Service) AddPrincipal(ctx context.Context, handle, kind string) (string, error) {
	_, err := s.db.W.ExecContext(ctx, "INSERT INTO principal (id, handle, kind) VALUES (?, ?, ?)", handle, handle, kind)
	return handle, err
}

// AddMember gives a principal role labels in a workspace.
func (s *Service) AddMember(ctx context.Context, ws int64, principal string, roles ...string) error {
	_, err := s.db.W.ExecContext(ctx, "INSERT INTO membership (workspace_id, principal_id, role_labels) VALUES (?, ?, ?)",
		ws, principal, strings.Join(roles, ","))
	return err
}

// SetWIP sets a WIP limit: scope is workspace (subject ""), role (a role
// label) or principal (a principal id).
func (s *Service) SetWIP(ctx context.Context, ws int64, scope, subject string, lim int64) error {
	_, err := s.db.W.ExecContext(ctx, "INSERT INTO wip_limit (workspace_id, scope, subject, lim) VALUES (?, ?, ?, ?)", ws, scope, subject, lim)
	return err
}

// EnrolMachine adds a machine for a principal and returns its id and
// machine token. It locks the instance row and records machine.enrolled.
func (s *Service) EnrolMachine(ctx context.Context, principal, hostLabel string) (id, token string, err error) {
	id, token = newID("m"), ""
	var hash string
	token, hash = newToken()
	err = s.execute(ctx, "machine.enrol", func(ctx context.Context) error {
		w, err := s.begin(ctx, "machine.enrol", true)
		if err != nil {
			return err
		}
		defer w.rollback()
		if _, err := w.tx.ExecContext(ctx, "INSERT INTO machine (id, principal_id, install_id, host_label, token_hash) VALUES (?, ?, ?, ?, ?)",
			id, principal, newID("i"), hostLabel, hash); err != nil {
			return err
		}
		if _, err := w.appendEvent(instanceStream, EventIn{Actor: systemActor, Type: "machine.enrolled", ObjectType: "machine", ObjectID: id,
			VersionAfter: 1, Payload: map[string]any{"machine": id, "principal": principal, "host_label": hostLabel}}); err != nil {
			return err
		}
		return w.commit()
	})
	return id, token, err
}

// ---- Identification ----

func (s *Service) wsByKey(ctx context.Context, key string) (int64, error) {
	var id int64
	err := s.db.R.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = ?", key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound("workspace " + key)
	}
	return id, err
}

// identify resolves a session token outside the lock (pipeline step 1).
func (s *Service) identify(ctx context.Context, token string) (*Actor, error) {
	if token == "" {
		return nil, errUnauthenticated()
	}
	var a Actor
	var ended, revoked sql.NullInt64
	var expires int64
	err := s.db.R.QueryRowContext(ctx, `SELECT s.id, s.principal_id, p.kind, s.machine_id, s.ended_at, s.expires_at, m.revoked_at
		FROM session s JOIN principal p ON p.id = s.principal_id JOIN machine m ON m.id = s.machine_id
		WHERE s.token_hash = ?`, tokenHash(token)).Scan(&a.SessionID, &a.PrincipalID, &a.Kind, &a.MachineID, &ended, &expires, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUnauthenticated()
	}
	if err != nil {
		return nil, err
	}
	switch {
	case revoked.Valid:
		return nil, errTokenRevoked()
	case ended.Valid || s.cfg.Clock.NowMs() >= expires:
		return nil, errSessionEnded(a.SessionID)
	}
	a.Credential = "session_token"
	a.Roles = map[int64]string{}
	rows, err := s.db.R.QueryContext(ctx, "SELECT workspace_id, acting_role FROM session_role WHERE session_id = ?", a.SessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ws int64
		var role string
		if err := rows.Scan(&ws, &role); err != nil {
			return nil, err
		}
		a.Roles[ws] = role
	}
	return &a, rows.Err()
}

// recheck re-reads the session under the lock (pipeline step 5): a session
// ended, or a machine revoked, while the command waited is refused.
func (w *wtx) recheck(a *Actor) error {
	if guard.Off("session_recheck") {
		return nil
	}
	var ended, revoked sql.NullInt64
	var expires int64
	err := w.tx.QueryRowContext(w.ctx, `SELECT s.ended_at, s.expires_at, m.revoked_at FROM session s
		JOIN machine m ON m.id = s.machine_id WHERE s.id = ?`, a.SessionID).Scan(&ended, &expires, &revoked)
	if err != nil {
		return err
	}
	if err := credentialState(a.SessionID, ended, expires, revoked, w.now); err != nil {
		return err
	}
	w.s.hook(w.s.hooks().AfterRecheck, w.op)
	return nil
}

// credentialState refuses a revoked machine's or an ended or expired
// session's credential.
func credentialState(sessionID string, ended sql.NullInt64, expires int64, revoked sql.NullInt64, now int64) error {
	switch {
	case revoked.Valid:
		return errTokenRevoked()
	case ended.Valid || now >= expires:
		return errSessionEnded(sessionID)
	}
	return nil
}

// ---- Sessions ----

// SessionStarted is session.start's reply.
type SessionStarted struct {
	SessionID    string `json:"session_id"`
	SessionToken string `json:"session_token"`
	ExpiresAt    int64  `json:"expires_at"`
}

// StartSession starts a session from a machine token with one acting role
// per workspace key. It locks the instance row and records session.started.
func (s *Service) StartSession(ctx context.Context, machineToken string, roles map[string]string) (*SessionStarted, error) {
	var out *SessionStarted
	err := s.execute(ctx, "session.start", func(ctx context.Context) error {
		var machineID, principal string
		var revoked sql.NullInt64
		err := s.db.R.QueryRowContext(ctx, "SELECT id, principal_id, revoked_at FROM machine WHERE token_hash = ?", tokenHash(machineToken)).
			Scan(&machineID, &principal, &revoked)
		if errors.Is(err, sql.ErrNoRows) {
			return errUnauthenticated()
		}
		if err != nil {
			return err
		}
		if revoked.Valid {
			return errTokenRevoked()
		}
		if len(roles) == 0 {
			return errValidation("acting_roles", "acting_roles names no workspace")
		}
		for key, role := range roles {
			if err := validID("acting_roles", key); err != nil {
				return err
			}
			if err := validID("acting_roles."+key, role); err != nil {
				return err
			}
		}
		wsRoles := map[int64]string{}
		for key, role := range roles {
			ws, err := s.wsByKey(ctx, key)
			if err != nil {
				return err
			}
			var labels string
			err = s.db.R.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND principal_id = ?", ws, principal).Scan(&labels)
			if errors.Is(err, sql.ErrNoRows) {
				return errNotFound("workspace " + key)
			}
			if err != nil {
				return err
			}
			if !contains(strings.Split(labels, ","), role) {
				return errRoleNotHeld(role, key, labels)
			}
			wsRoles[ws] = role
		}
		w, err := s.begin(ctx, "session.start", true)
		if err != nil {
			return err
		}
		defer w.rollback()
		if err := w.tx.QueryRowContext(ctx, "SELECT revoked_at FROM machine WHERE id = ?", machineID).Scan(&revoked); err != nil {
			return err
		}
		if revoked.Valid {
			return errTokenRevoked()
		}
		sid := newID("s")
		token, hash := newToken()
		expires := w.now + s.cfg.SessionTTL.Milliseconds()
		if _, err := w.tx.ExecContext(ctx, "INSERT INTO session (id, principal_id, machine_id, token_hash, started_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
			sid, principal, machineID, hash, w.now, expires); err != nil {
			return err
		}
		payloadRoles := map[string]any{}
		for key, role := range roles {
			payloadRoles[key] = role
		}
		for ws, role := range wsRoles {
			if _, err := w.tx.ExecContext(ctx, "INSERT INTO session_role (session_id, workspace_id, acting_role) VALUES (?, ?, ?)", sid, ws, role); err != nil {
				return err
			}
		}
		actor := Actor{SessionID: sid, PrincipalID: principal, Kind: "agent", Credential: "machine_token", MachineID: machineID}
		if _, err := w.appendEvent(instanceStream, EventIn{Actor: actor, Type: "session.started", ObjectType: "session", ObjectID: sid,
			VersionAfter: 1, Payload: map[string]any{"session": sid, "principal": principal, "machine": machineID, "acting_roles": payloadRoles}}); err != nil {
			return err
		}
		if err := w.commit(); err != nil {
			return err
		}
		out = &SessionStarted{SessionID: sid, SessionToken: token, ExpiresAt: expires}
		return nil
	})
	return out, err
}

// SessionEnded is session.end's reply.
type SessionEnded struct {
	SessionID     string   `json:"session_id"`
	ClaimsRevoked []string `json:"claims_revoked"`
	EventSeq      int64    `json:"event_seq"`
}

// EndSession ends the caller's session. It locks the instance row, then each
// workspace the session acts in, in ascending id order, and only then reads
// the session's claims and revokes them (claim.revoked), so no claim outlives
// its session (appendix A4).
func (s *Service) EndSession(ctx context.Context, token, reason string) (*SessionEnded, error) {
	var out *SessionEnded
	err := s.execute(ctx, "session.end", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		if err := validText("reason", reason, 0, 200); err != nil {
			return err
		}
		if reason == "" {
			reason = "ended_by_client"
		}
		w, err := s.begin(ctx, "session.end", true)
		if err != nil {
			return err
		}
		defer w.rollback()
		if !guard.Off("end_lock_order") {
			if err := w.lockWorkspaces(sortedKeys(a.Roles)); err != nil {
				return err
			}
		}
		revoked, n, err := w.endSessions(*a, []string{a.SessionID}, reason)
		if err != nil {
			return err
		}
		if n == 0 {
			return errSessionEnded(a.SessionID)
		}
		seq := w.streams[instanceStream].seq
		if err := w.commit(); err != nil {
			return err
		}
		out = &SessionEnded{SessionID: a.SessionID, ClaimsRevoked: revoked, EventSeq: seq}
		return nil
	})
	return out, err
}

// MachineRevoked is the reply to RevokeMachine.
type MachineRevoked struct {
	SessionsEnded []string `json:"sessions_ended"`
	ClaimsRevoked []string `json:"claims_revoked"`
}

// RevokeMachine revokes a machine: it locks the instance row, reads the
// machine's open sessions and their workspaces, locks those workspaces in
// ascending id order, then ends the sessions and revokes their claims.
// (Operator action; the spike does not authenticate it.)
func (s *Service) RevokeMachine(ctx context.Context, machineID string) (*MachineRevoked, error) {
	out := &MachineRevoked{}
	err := s.execute(ctx, "machine.revoke", func(ctx context.Context) error {
		w, err := s.begin(ctx, "machine.revoke", true)
		if err != nil {
			return err
		}
		defer w.rollback()
		n, err := rowsAffected(w.tx.ExecContext(ctx, "UPDATE machine SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL", w.now, machineID))
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound("machine " + machineID + " (or already revoked)")
		}
		sessions, err := queryStrings(ctx, w.tx, "SELECT id FROM session WHERE machine_id = ? AND ended_at IS NULL ORDER BY id", machineID)
		if err != nil {
			return err
		}
		if !guard.Off("end_lock_order") && len(sessions) > 0 {
			wss, err := w.sessionWorkspaces(sessions)
			if err != nil {
				return err
			}
			if err := w.lockWorkspaces(wss); err != nil {
				return err
			}
		}
		revoked, _, err := w.endSessions(systemActor, sessions, "machine_revoked")
		if err != nil {
			return err
		}
		if _, err := w.appendEvent(instanceStream, EventIn{Actor: systemActor, Type: "credential.revoked", ObjectType: "machine", ObjectID: machineID,
			VersionAfter: 1, Payload: map[string]any{"machine": machineID, "sessions_ended": sessions, "claims_revoked": revoked}}); err != nil {
			return err
		}
		out.SessionsEnded, out.ClaimsRevoked = sessions, revoked
		return w.commit()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (w *wtx) lockWorkspaces(ids []int64) error {
	for _, id := range ids {
		if err := w.lockWorkspace(id); err != nil {
			return err
		}
	}
	return nil
}

func (w *wtx) sessionWorkspaces(sessions []string) ([]int64, error) {
	seen := map[int64]bool{}
	for _, sid := range sessions {
		rows, err := w.tx.QueryContext(w.ctx, "SELECT workspace_id FROM session_role WHERE session_id = ?", sid)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ws int64
			if err := rows.Scan(&ws); err != nil {
				rows.Close()
				return nil, err
			}
			seen[ws] = true
		}
		rows.Close()
	}
	return sortedKeys(seen), nil
}

// endSessions ends open sessions, then reads and revokes their active claims.
// It returns the revoked claim ids and how many sessions it ended.
func (w *wtx) endSessions(by Actor, sessions []string, reason string) ([]string, int, error) {
	ended := 0
	var endedIDs []string
	for _, sid := range sessions {
		n, err := rowsAffected(w.tx.ExecContext(w.ctx, "UPDATE session SET ended_at = ?, end_reason = ? WHERE id = ? AND ended_at IS NULL", w.now, reason, sid))
		if err != nil {
			return nil, 0, err
		}
		if n == 1 {
			ended++
			endedIDs = append(endedIDs, sid)
		}
	}
	revoked := []string{}
	perSession := map[string]int{}
	for _, sid := range endedIDs {
		claims, err := w.claimsWhere("c.session_id = ? AND c.state = 'active' ORDER BY c.workspace_id, c.id", sid)
		if err != nil {
			return nil, 0, err
		}
		for _, c := range claims {
			if guard.Off("end_lock_order") {
				if err := w.lockWorkspace(c.WS); err != nil {
					return nil, 0, err
				}
			}
			n, err := rowsAffected(w.tx.ExecContext(w.ctx, `UPDATE claim SET state = 'revoked', ended_at = ?, ended_by = ?, end_reason = ?,
				version = version + 1 WHERE id = ? AND state = 'active'`, w.now, by.label(), "session_ended:"+reason, c.ID))
			if err != nil {
				return nil, 0, err
			}
			if n == 0 {
				continue
			}
			if _, err := w.appendEvent(c.WS, EventIn{Actor: by, Type: "claim.revoked", ObjectType: "claim", ObjectID: c.ID,
				VersionAfter: c.Version + 1, TicketIDs: []string{c.TicketID},
				Payload: map[string]any{"claim": c.ID, "ticket": c.TicketID, "session": c.SessionID, "principal": c.PrincipalID,
					"machine": c.MachineID, "reason": "session_ended:" + reason}}); err != nil {
				return nil, 0, err
			}
			revoked = append(revoked, c.ID)
			perSession[sid]++
		}
	}
	for _, sid := range endedIDs {
		if _, err := w.appendEvent(instanceStream, EventIn{Actor: by, Type: "session.ended", ObjectType: "session", ObjectID: sid,
			VersionAfter: 2, Payload: map[string]any{"session": sid, "reason": reason, "claims_revoked": int64(perSession[sid])}}); err != nil {
			return nil, 0, err
		}
	}
	return revoked, ended, nil
}

func queryStrings(ctx context.Context, q queryer, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
