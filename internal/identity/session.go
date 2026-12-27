package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardInstallBinding     = guard.Declare("install_binding", "session.start accepts an install id and host label that differ from the connection record")
	guardActingRole         = guard.Declare("acting_role", "session.start accepts an acting role the actor does not hold")
	guardClientVersion      = guard.Declare("client_version", "session.start accepts a client below the server's minimum version")
	guardUnseenSweep        = guard.Declare("unseen_sweep", "the session sweep never ends a session that has gone unseen")
	guardListenLapse        = guard.Declare("listen_lapse", "the session sweep never tells an agent's person that its live session stopped listening")
	guardListenLapseOnce    = guard.Declare("listen_lapse_once", "the session sweep tells an agent's person again every minute of one lapse in listening, not once")
	guardSweepSparesHolders = guard.Declare("sweep_spares_holders", "the session sweep ends a session unseen past its idle limit though it holds a live claim, so a holder quiet in a long build loses its claim")
	guardSessionBound       = guard.Declare("session_bound", "session.start starts a session on a connection that already holds its most live sessions, so a connection's sessions are unbounded")
	guardStartGone          = guard.Declare("session_start_gone", "session.start's refusal of a workspace archived, or not the caller's, says which one in its detail alone, so a caller that names several cannot tell which to leave out")
	guardKeysetCursor       = guard.Declare("keyset_cursor", "session.list and connection.list find their cursor's row by equality, so a page after a row that left the list (a session ended between pages) comes back empty and says the list is complete")
)

type startTarget struct {
	all     map[int64]workspace
	m       *connection // nil for a human CLI session
	min     string
	roles   map[int64]string
	expires int64 // the parent token's expiry, or 0
	live    int   // the connection's live sessions, for a connection token
}

func (s *svc) bindSession(r *registry.Registry) {
	core.BindWrite(r, "session.start", core.Write[api.SessionStartIn, startTarget, api.SessionStartOut]{
		Load: func(c *core.Cmd, in *api.SessionStartIn) (*startTarget, error) {
			t := &startTarget{roles: map[int64]string{}}
			var err error
			if t.all, err = workspaces(c.Ctx, c.Q); err != nil {
				return nil, err
			}
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT min_client_version FROM instance WHERE id = 1").Scan(&t.min); err != nil {
				return nil, err
			}
			var exp sql.NullInt64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT expires_at FROM credential WHERE id = ?", c.Actor.CredentialID).Scan(&exp); err != nil {
				return nil, err
			}
			t.expires = exp.Int64
			if c.Actor.Cred == core.CredConnectionToken {
				if t.m, err = connectionByID(c.Ctx, c.Q, c.Actor.ConnectionID); err != nil {
					return nil, err
				}
				if t.m == nil || t.m.RevokedAt.Valid {
					return nil, problem.TokenRevoked("The connection token's connection was revoked.")
				}
				// The sessions not ended and not past their limit (R305).
				// Starts on one connection take turns, so two at once can't
				// both pass the bound: PostgreSQL locks the connection's row;
				// SQLite's one writer already serialises them.
				if c.Engine().Store().Engine == store.Postgres {
					var id string
					if err := c.Q.QueryRowContext(c.Ctx, "SELECT id FROM connection WHERE id = ? FOR UPDATE", t.m.ID).Scan(&id); err != nil {
						return nil, err
					}
				}
				if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM session WHERE connection_id = ? AND ended_at IS NULL AND expires_at > ?",
					t.m.ID, c.Now).Scan(&t.live); err != nil {
					return nil, err
				}
			}
			return t, nil
		},
		Authorize: func(c *core.Cmd, in *api.SessionStartIn, t *startTarget) error {
			b := in.Body
			if t.min != "" && versionLess(b.ClientVersion, t.min) && !guardClientVersion.Off() {
				return problem.ClientTooOld(t.min, b.ClientVersion)
			}
			if t.m != nil && (b.InstallID != t.m.InstallID || b.HostLabel != t.m.HostLabel) && !guardInstallBinding.Off() {
				what := fmt.Sprintf("install id %s", b.InstallID)
				if b.InstallID == t.m.InstallID {
					what = "host label " + b.HostLabel
				}
				hs, _ := handles(c.Ctx, c.Q, t.m.Responsible)
				return s.refuse(c, problem.ConnectionMismatch(
					fmt.Sprintf("This connection token belongs to %s (install %s); the session start reports %s.", t.m.HostLabel, shortInstall(t.m.InstallID), what),
					"Start sessions from the configuration directory the connection was enrolled with; enrol this one with its own code.",
					problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}, Actors: nonEmpty(hs[t.m.Responsible])}))
			}
			keys := make([]string, 0, len(b.ActingRoles))
			for k := range b.ActingRoles {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, key := range keys {
				role := b.ActingRoles[key]
				ids, _ := byKey(t.all, []string{key})
				if len(ids) == 0 || !containsID(c.Actor.Workspaces, ids[0]) {
					return startGone(problem.NotFound("Workspace "+key), key)
				}
				if err := core.RefuseArchived(c.Ctx, c.Q, ids[0], key); err != nil {
					return startGone(err, key)
				}
				ws := ids[0]
				var labels string
				err := c.Q.QueryRowContext(c.Ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, c.Actor.ID).Scan(&labels)
				if store.IsNoRows(err) {
					return startGone(problem.NotFound("Workspace "+key), key)
				}
				if err != nil {
					return err
				}
				var held []string
				if err := unmarshal(labels, &held); err != nil {
					return err
				}
				if !contains(held, role) && !guardActingRole.Off() {
					who := c.WhoCan(core.WhoCanQuery{Workspace: ws, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}})
					h := c.Actor.Handle
					p := problem.RoleNotHeldFix(fmt.Sprintf("%s does not hold the role %s in %s; %s holds %s there.", h, role, key, h, heldWords(held)),
						fmt.Sprintf("Start the session in a role %s holds, or have an admin of %s give %s the role %s on Team (its row's Edit, Roles)", h, key, h, role), who)
					return s.refuse(c, problem.As(startGone(p, key)))
				}
				t.roles[ws] = role
			}
			if t.m != nil && t.live >= api.MaxConnectionSessions && !guardSessionBound.Off() {
				return problem.New(problem.CodeTooManySessions, fmt.Sprintf("Connection %s (%s) holds %d live sessions, the most a connection holds at once.",
					t.m.ID, t.m.HostLabel, t.live), fmt.Sprintf("End a session it no longer uses with baton session end (--name NAME for a named one), then start one again, or replace an agent run's session with baton session start --rotate, which keeps its claims; a session unseen for %d minutes ends by itself unless it holds a live claim.",
					int(auth.Unseen.Minutes())))
			}
			return nil
		},
		Apply: func(c *core.Cmd, in *api.SessionStartIn, t *startTarget) (*api.SessionStartOut, error) {
			return s.startSession(c, in, t)
		},
		After: startDigest,
	})

	core.BindWrite(r, "session.end", core.Write[api.SessionEndIn, endTarget, api.SessionEndOut]{
		Load: func(c *core.Cmd, in *api.SessionEndIn) (*endTarget, error) {
			sess, err := sessionByID(c.Ctx, c.Q, in.ID)
			if err != nil {
				return nil, err
			}
			if sess == nil || (!c.Actor.IsSystem() && sess.ID != c.Actor.SessionID) {
				return nil, notFound("Session", in.ID)
			}
			c.SetTarget("session", sess.ID)
			if err := lockFor(c, []*session{sess}); err != nil {
				return nil, err
			}
			t := &endTarget{sess: sess}
			// The caller's own end, under the locks lockFor took: the
			// system's sweep ends only sessions with no live claim, or
			// past their 24 hours.
			if f := Unhanded(); f != nil && !c.Actor.IsSystem() && !sess.EndedAt.Valid {
				if t.unhanded, err = f(c, sess.ID); err != nil {
					return nil, err
				}
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.SessionEndIn, t *endTarget, v *core.Violations) {
			if in.Body.Abandon {
				return
			}
			for _, p := range t.unhanded {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.SessionEndIn, t *endTarget) (*api.SessionEndOut, error) {
			sess := t.sess
			reason := auth.EndEnded
			if c.Actor.IsSystem() {
				var err error
				if reason, err = s.dueReason(c.Ctx, c.Q, sess, c.Now); err != nil {
					return nil, err
				}
			}
			if sess.EndedAt.Valid || reason == "" {
				return &api.SessionEndOut{Session: api.SessionEnded{ID: sess.ID, EndReason: sess.EndReason}}, nil
			}
			// An abandon revokes the claims it was told of as abandoned,
			// so their tickets are stranded (A4); the session ends "ended".
			why := reason
			if in.Body.Abandon && len(t.unhanded) > 0 {
				why = ClaimAbandoned
			}
			_, seq, err := endSessionsWhy(c, []*session{sess}, reason, why)
			if err != nil {
				return nil, err
			}
			return &api.SessionEndOut{Session: api.SessionEnded{ID: sess.ID, EndReason: reason}, EventSeq: seq}, nil
		},
	})

	core.BindRead(r, "session.list", func(ctx context.Context, c *core.ReadCmd, in *api.SessionListIn) (*api.SessionListOut, error) {
		out := &api.SessionListOut{Sessions: []api.SessionRow{}}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			*out = api.SessionListOut{Sessions: []api.SessionRow{}}
			return s.listSessions(ctx, q, c.Actor, in, out)
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})

	core.BindRead(r, "session.get", func(ctx context.Context, c *core.ReadCmd, in *api.SessionGetIn) (*api.SessionGetOut, error) {
		var out *api.SessionGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			sess, err := sessionByID(ctx, q, in.ID)
			if err != nil {
				return err
			}
			ok := sess != nil
			if ok && !guardGetScope.Off() {
				if ok, err = sessionVisible(ctx, q, c.Actor, sess); err != nil {
					return err
				}
			}
			if !ok {
				return notFound("Session", in.ID)
			}
			all, err := workspaces(ctx, q)
			if err != nil {
				return err
			}
			v, err := sessionView(ctx, q, s.a, all, sess)
			if err != nil {
				return err
			}
			d, err := sessionDetail(ctx, q, c.Actor, sess, v)
			if err != nil {
				return err
			}
			out = &api.SessionGetOut{Session: d}
			return nil
		})
		return out, err
	})

	core.BindWrite(r, "session.revoke", core.Write[api.SessionRevokeIn, session, api.SessionRevokeOut]{
		Load: func(c *core.Cmd, in *api.SessionRevokeIn) (*session, error) {
			sess, err := sessionByID(c.Ctx, c.Q, in.ID)
			if err != nil {
				return nil, err
			}
			if sess == nil {
				return nil, notFound("Session", in.ID)
			}
			if sess.ActorID != c.Actor.ID && !c.Actor.Operator {
				acts, err := actsIn(c.Ctx, c.Q, sess)
				if err != nil {
					return nil, err
				}
				cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
				if err != nil {
					return nil, err
				}
				if !cs.sees(acts) {
					return nil, notFound("Session", in.ID)
				}
			}
			c.SetTarget("session", sess.ID)
			return sess, lockFor(c, []*session{sess})
		},
		Authorize: func(c *core.Cmd, in *api.SessionRevokeIn, sess *session) error {
			if sess.ActorID == c.Actor.ID || c.Actor.Operator {
				return nil
			}
			acts, err := actsIn(c.Ctx, c.Q, sess)
			if err != nil {
				return err
			}
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return err
			}
			if !cs.covers(acts) {
				all, _ := workspaces(c.Ctx, c.Q)
				return s.needAll(c, "Session "+clock.ShortID(sess.ID), keysOf(all, acts),
					"Ask an operator; or act on your own workspaces alone: member.remove takes the actor out of one, and connection.revoke removes your workspaces from its connection.")
			}
			return nil
		},
		Apply: func(c *core.Cmd, in *api.SessionRevokeIn, sess *session) (*api.SessionRevokeOut, error) {
			if sess.EndedAt.Valid {
				return &api.SessionRevokeOut{Session: api.SessionEnded{ID: sess.ID, EndReason: sess.EndReason}}, nil
			}
			_, seq, err := endSessions(c, []*session{sess}, auth.EndRevoked)
			if err != nil {
				return nil, err
			}
			return &api.SessionRevokeOut{Session: api.SessionEnded{ID: sess.ID, EndReason: auth.EndRevoked}, EventSeq: seq}, nil
		},
	})
}

// startGone is err, the refusal of a workspace the start names, archived,
// not the caller's or one where it does not hold the role, with its key in
// the workspace member: the caller can leave it out and start in the others.
func startGone(err error, key string) error {
	p := problem.As(err)
	if p == nil || guardStartGone.Off() {
		return err
	}
	return p.With("workspace", key)
}

// startSession inserts the session and its token: bound to the client
// address seen here, valid 24 hours or until the token it was started from
// expires, acting in the workspaces of its acting roles.
func (s *svc) startSession(c *core.Cmd, in *api.SessionStartIn, t *startTarget) (*api.SessionStartOut, error) {
	b := in.Body
	sid, cid := newID(clock.SessionPrefix), newID(clock.CredentialPrefix)
	expires := c.Now + auth.SessionLife.Milliseconds()
	if t.expires > 0 && t.expires < expires {
		expires = t.expires
	}
	addr := auth.AddrString(c.Cred.Addr)
	ws := make([]int64, 0, len(t.roles))
	for id := range t.roles {
		ws = append(ws, id)
	}
	sortIDs(ws)
	token, hash := auth.NewToken(auth.KindSession)
	if err := insertCred(c, cred{ID: cid, Kind: "session_token", ActorID: c.Actor.ID, ConnectionID: c.Actor.ConnectionID, SessionID: sid,
		ParentID: c.Actor.CredentialID, Scopes: c.Actor.Scopes, Workspaces: ws, ExpiresAt: expires, SecretHash: hash, BoundAddress: addr}); err != nil {
		return nil, err
	}
	kind, responsible, reportedHost := "human_cli", "", b.HostLabel
	if t.m != nil {
		kind, responsible, reportedHost = "agent_run", t.m.Responsible, ""
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO session (id, kind, actor_id, connection_id, credential_id, acting_roles, responsible_human,
		started_at, expires_at, address, client, client_version, model, harness, harness_version, reported_install_id, reported_host_label,
		created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'cli', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sid, kind, c.Actor.ID, nullable(c.Actor.ConnectionID), cid, rolesText(t.roles), nullable(responsible), c.Now, expires, addr,
		b.ClientVersion, b.Model, b.Harness, b.HarnessVersion, b.InstallID, reportedHost, c.Now, by(c), c.Now, by(c)); err != nil {
		return nil, err
	}
	s.a.Touches.Used(c.Actor.CredentialID, auth.Use{At: c.Now, Address: addr, InstallID: b.InstallID})
	actor := &core.Actor{ID: c.Actor.ID, Handle: c.Actor.Handle, Kind: c.Actor.Kind, Cred: core.CredSessionToken, CredentialID: cid,
		SessionID: sid, ConnectionID: c.Actor.ConnectionID, HostLabel: c.Actor.HostLabel, Roles: t.roles, Responsible: c.Actor.Responsible,
		Client: "cli", Model: b.Model, Harness: b.Harness, HarnessVersion: b.HarnessVersion, Scopes: c.Actor.Scopes, Workspaces: ws}
	if t.m == nil {
		actor.HostLabel, actor.HostReported = b.HostLabel, true
	}
	roleKeys := map[string]any{}
	for id, r := range t.roles {
		roleKeys[t.all[id].Key] = r
	}
	payload := map[string]any{"session": sid, "kind": kind, "actor": c.Actor.ID, "acting_roles": roleKeys,
		"client_version": b.ClientVersion, "install_id": b.InstallID, "started_with": startedWith(c)}
	if c.Actor.ConnectionID != "" {
		payload["connection"] = c.Actor.ConnectionID
	} else {
		payload["host_label_reported"] = b.HostLabel
	}
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "session.started", ObjectType: "session", ObjectID: sid, VersionAfter: 1,
		Actor: actor, Payload: payload})
	if err != nil {
		return nil, err
	}
	sess, err := sessionByID(c.Ctx, c.Q, sid)
	if err != nil {
		return nil, err
	}
	view, err := sessionView(c.Ctx, c.Q, s.a, t.all, sess)
	if err != nil {
		return nil, err
	}
	out := &api.SessionStartOut{Session: view, SessionToken: token, EventSeq: seq}
	fitSessionAnswer(out)
	if c.Actor.Kind == core.KindAgent {
		if out.AgentRules, err = agentRules(c, t.roles, t.all); err != nil {
			return nil, err
		}
		if out.Coordinating, err = coordinating(c, t.roles, t.all); err != nil {
			return nil, err
		}
		out.ArcGuide = workflow.ArcGuide
	}
	return out, nil
}

// dueReason says why the sweep ends a session at now: expired past its
// limit, unseen past its idle limit, or "" when it is not due.
func (s *svc) dueReason(ctx context.Context, q store.Queryer, sess *session, now int64) (string, error) {
	if now >= sess.ExpiresAt {
		return auth.EndExpired, nil
	}
	if guardUnseenSweep.Off() {
		return "", nil
	}
	idle := auth.Unseen
	if sess.Kind == "web" {
		idle = auth.WebIdle
	}
	seen, err := s.a.Touches.LastSeen(ctx, q, sess.ID, sess.StartedAt)
	if err != nil {
		return "", err
	}
	if now-seen < idle.Milliseconds() {
		return "", nil
	}
	if !guardSweepSparesHolders.Off() {
		// Design 1.3: a session ends unseen only with no live claim, so a
		// holder quiet in a long build keeps its session while its lease
		// runs; the 24-hour limit above still ends it. auth.HoldsClaim says
		// what a live claim is, as auth's checkSession asks it too.
		held, err := auth.HoldsClaim(ctx, q, sess.ID, now)
		if err != nil || held {
			return "", err
		}
	}
	return auth.EndUnseen, nil
}

// ListenLapse is how long a live agent session that listened may go without
// listening, holding a long-poll as baton wait does, before its responsible
// person is told, once for the lapse (notification.list's
// agent_not_listening).
const ListenLapse = 20 * time.Minute

// noteLapse records, once per lapse, that live agent session sess stopped
// listening ListenLapse ago: session_seen.lapse_told_at, a bookkeeping write
// beside listened_at, which notification.list reads for its responsible
// person. A session that never listened has no lapse; a lapse is counted
// from this process's start at the earliest; listening again ends it, so
// the next lapse is told again.
func (s *svc) noteLapse(ctx context.Context, sess *session, now int64) error {
	if guardListenLapse.Off() || sess.Kind != "agent_run" || sess.Responsible == "" {
		return nil
	}
	_, listened, err := s.a.Touches.Sighting(ctx, s.d.Store.R, sess.ID, sess.StartedAt)
	if err != nil || listened == 0 || now-max(listened, s.startedAt) < ListenLapse.Milliseconds() {
		return err
	}
	var told int64
	err = s.d.Store.R.QueryRowContext(ctx, "SELECT lapse_told_at FROM session_seen WHERE session_id = ?", sess.ID).Scan(&told)
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	if told > listened && !guardListenLapseOnce.Off() {
		return nil
	}
	return auth.Bookkeep(ctx, s.d.Store, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO session_seen (session_id, last_seen_at, listened_at, lapse_told_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (session_id) DO UPDATE SET lapse_told_at = excluded.lapse_told_at`, sess.ID, sess.StartedAt, listened, now)
		return err
	})
}

// sweep is the session sweep, every minute (plan section 4): each live
// session past its limit or unseen past its idle limit (30 minutes for a
// session token, 12 hours for a web session) is ended through session.end
// as the system, which records session.ended and revokes its token.
func (s *svc) sweep(ctx context.Context) error {
	now := s.d.Clock.NowMs()
	live, err := sessionsWhere(ctx, s.d.Store.R, "ended_at IS NULL")
	if err != nil {
		return err
	}
	var errs []error
	for _, sess := range live {
		reason, err := s.dueReason(ctx, s.d.Store.R, sess, now)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if reason == "" {
			if err := s.noteLapse(ctx, sess, now); err != nil {
				errs = append(errs, fmt.Errorf("listening of session %s: %w", sess.ID, err))
			}
			continue
		}
		if _, err := s.engine().ExecuteAs(ctx, "session.end", core.System(""), &api.SessionEndIn{ID: sess.ID}); err != nil {
			errs = append(errs, fmt.Errorf("ending session %s: %w", sess.ID, err))
		}
	}
	return errors.Join(errs...)
}

// listSessions answers session.list: a session token sees its own
// actor's sessions; a web session its own, an admin's also those of
// actors in the workspaces it administers, an operator's every one.
func (s *svc) listSessions(ctx context.Context, q store.Queryer, a *core.Actor, in *api.SessionListIn, out *api.SessionListOut) error {
	all, err := workspaces(ctx, q)
	if err != nil {
		return err
	}
	cs, err := scopeOf(ctx, q, a)
	if err != nil {
		return err
	}
	where, args := []string{"1 = 1"}, []any{}
	switch {
	case a.Cred != core.CredWebSession:
		where = append(where, "s.actor_id = ?")
		args = append(args, a.ID)
		cs = &callerScope{admin: map[int64]bool{}, ms: cs.ms}
	case a.Operator:
	default:
		ph := []string{"?"}
		args = append(args, a.ID)
		var adm []any
		for id := range cs.admin {
			adm = append(adm, id)
		}
		cond := "s.actor_id = ?"
		if len(adm) > 0 {
			ph = ph[:0]
			for range adm {
				ph = append(ph, "?")
			}
			// An admin's reach is its live workspaces' (R364).
			cond += " OR EXISTS (SELECT 1 FROM membership m JOIN workspace w ON w.id = m.workspace_id WHERE m.actor_id = s.actor_id AND m.workspace_id IN (" +
				strings.Join(ph, ", ") + ") AND " + core.LiveWorkspace("w") + ")"
			args = append(args, adm...)
		}
		where = append(where, "("+cond+")")
	}
	if in.Live {
		where = append(where, "s.ended_at IS NULL")
	}
	if in.Connection != "" {
		m, err := connectionByID(ctx, q, in.Connection)
		if err != nil {
			return err
		}
		if m == nil || !cs.sees(m.Workspaces) && m.AgentID != a.ID && m.Responsible != a.ID {
			return problem.NotFound("Connection " + in.Connection)
		}
		where = append(where, "s.connection_id = ?")
		args = append(args, in.Connection)
	}
	var wsFilter int64
	if in.Workspace != "" {
		ids, _ := byKey(all, []string{in.Workspace})
		if len(ids) == 0 || !memberOf(cs.ms, ids[0]) && !cs.operator {
			return problem.NotFound("Workspace " + in.Workspace)
		}
		wsFilter = ids[0]
	}
	rows, err := q.QueryContext(ctx, "SELECT "+sessionCols+" FROM session s WHERE "+strings.Join(where, " AND ")+
		" ORDER BY s.started_at DESC, s.id DESC", args...)
	if err != nil {
		return err
	}
	var list []*session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			rows.Close()
			return err
		}
		if wsFilter != 0 {
			if _, ok := sess.ActingRoles[wsFilter]; !ok {
				continue
			}
		}
		list = append(list, sess)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// Newest first, by started_at then id, compared as Go compares them,
	// so that the cursor's keyset below agrees with the order.
	sort.SliceStable(list, func(i, j int) bool { return sessionAfter(list[j], list[i].StartedAt, list[i].ID) })
	out.Total = len(list)
	start := 0
	if in.Cursor != "" {
		// A keyset: the page carries on after the cursor's started_at and
		// id, whether or not that session is still listed (one that ended
		// between pages under live=true is not), so the client is never
		// told less than the truth (slice 1 ruling R14; finding
		// budgets-03).
		at, id, ok := parseCursor(in.Cursor)
		if !ok {
			return problem.Validation("cursor", "The cursor is not one session.list gave.")
		}
		start = len(list)
		for i, sess := range list {
			if guardKeysetCursor.Off() {
				if cursorOf(sess) == in.Cursor {
					start = i + 1
					break
				}
				continue
			}
			if sessionAfter(sess, at, id) {
				start = i
				break
			}
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	list = list[min(start, len(list)):]
	more := len(list) > limit
	if more {
		list = list[:limit]
	}
	page := make([]api.SessionRow, 0, len(list))
	for _, sess := range list {
		v, err := sessionView(ctx, q, s.a, all, sess)
		if err != nil {
			return err
		}
		page = append(page, sessionRow(v))
	}
	// The page stops at core.PageBudget bytes as well as at limit
	// (appendix C2; slice 1 ruling R14).
	fitPage(len(page), func(k int) {
		out.Sessions, out.NextCursor = page[:k], ""
		if k < len(page) || more {
			out.NextCursor = cursorOf(list[k-1])
		}
	}, func() int { return core.EncodedLen(out) })
	return nil
}

// sessionVisible reports whether session.list would list a session to the
// caller: a session token its own actor's; a web session its own, an
// admin's also those of actors in the workspaces it administers, an
// operator's every one.
func sessionVisible(ctx context.Context, q store.Queryer, a *core.Actor, sess *session) (bool, error) {
	switch {
	case sess.ActorID == a.ID:
		return true, nil
	case a.Cred != core.CredWebSession:
		return false, nil
	case a.Operator:
		return true, nil
	}
	cs, err := scopeOf(ctx, q, a)
	if err != nil {
		return false, err
	}
	theirs, err := membershipsOf(ctx, q, sess.ActorID)
	if err != nil {
		return false, err
	}
	for _, m := range theirs {
		if cs.admin[m.WS] {
			return true, nil
		}
	}
	return false, nil
}

func cursorOf(s *session) string { return strconv.FormatInt(s.StartedAt, 10) + "." + s.ID }

// parseCursor reads a session.list cursor: the last row's started_at and
// id.
func parseCursor(c string) (at int64, id string, ok bool) {
	ms, id, ok := strings.Cut(c, ".")
	if !ok || id == "" {
		return 0, "", false
	}
	at, err := strconv.ParseInt(ms, 10, 64)
	return at, id, err == nil
}

// sessionAfter reports whether s comes after the row (at, id) in
// session.list's order, newest first: started earlier, or at the same
// time with a lesser id.
func sessionAfter(s *session, at int64, id string) bool {
	return s.StartedAt < at || s.StartedAt == at && s.ID < id
}

// versionLess reports whether client version a is below b: each compared
// as dot-separated numbers, a part that is not a number counting as 0; at
// equal numbers a pre-release ("1.2.0-rc1") is below its release, as in
// semantic versioning. Build metadata after "+" is ignored.
func versionLess(a, b string) bool {
	pa, prea := versionParts(a)
	pb, preb := versionParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int64
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x < y
		}
	}
	return prea && !preb
}

// versionParts splits a version into its numbers and whether it is a
// pre-release.
func versionParts(v string) (parts []int64, pre bool) {
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v, pre = v[:i], true
	}
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.ParseInt(p, 10, 64)
		parts = append(parts, n)
	}
	return parts, pre
}

func shortInstall(id string) string {
	if len(id) <= 4 {
		return id
	}
	return "…" + id[len(id)-4:]
}

// heldWords names the roles a member holds: "the role a", "the roles a,
// b and c", or "no roles".
func heldWords(held []string) string {
	switch len(held) {
	case 0:
		return "no roles"
	case 1:
		return "the role " + held[0]
	}
	return "the roles " + strings.Join(held[:len(held)-1], ", ") + " and " + held[len(held)-1]
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
