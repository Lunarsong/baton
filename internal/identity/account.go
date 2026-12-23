package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	guardSetupOnce         = guard.Declare("setup_once", "setup.complete creates another operator after the first instead of answering 404")
	guardResetEndsSessions = guard.Declare("reset_ends_sessions", "accepting an invitation or reset link leaves the account's web sessions live")
	guardAttemptedHandle   = guard.Declare("attempted_handle_known", "a failed sign-in records the handle it tried even when that names no person")
	guardStartedWith       = guard.Declare("started_with", "session.started records no trace of the credential that started the session")
	guardSignInRecord      = guard.Declare("signin_record", "a sign-in leaves no security event, and a failed one names no account, so the account's sign-in activity is empty")
	guardResetEndTokens    = guard.Declare("reset_end_tokens", "a reset link accepted with end_tokens leaves the account's personal tokens and their CLI sessions live")
	guardMeUpdatePalette   = guard.Declare("me_update_palette", "me.update accepts a palette and drops it: the account keeps its palette, and person.updated does not name it")
	guardMeUpdateShortcuts = guard.Declare("me_update_shortcuts", "me.update accepts the single-key shortcuts switch and drops it: the account keeps its setting, and person.updated does not name it")
)

// reservedHandles may name no person or agent: "me" is the API's word for the
// caller and "system" the system actor's handle.
var reservedHandles = map[string]bool{"me": true, "system": true}

// signIn starts a web session for p (plan section 4): a session row, the
// web_session credential holding the hash of the cookie's 256-bit secret,
// and session.started, attributed to the new session. It returns the
// Set-Cookie value and what a sign-in answers.
func (s *svc) signIn(c *core.Cmd, p *actorRow) (string, api.SignedIn, error) {
	cookie, hash := auth.NewToken(auth.KindWeb)
	sid, cid := newID(clock.SessionPrefix), newID(clock.CredentialPrefix)
	expires := c.Now + auth.WebAbsolute.Milliseconds()
	addr := auth.AddrString(c.Cred.Addr)
	if err := insertCred(c, cred{ID: cid, Kind: "web_session", ActorID: p.ID, SessionID: sid, ExpiresAt: expires,
		SecretHash: hash, BoundAddress: addr}); err != nil {
		return "", api.SignedIn{}, err
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO session (id, kind, actor_id, credential_id, started_at, expires_at, address, client,
		created_at, created_by, updated_at, updated_by) VALUES (?, 'web', ?, ?, ?, ?, ?, 'web', ?, ?, ?, ?)`,
		sid, p.ID, cid, c.Now, expires, addr, c.Now, p.ID, c.Now, p.ID); err != nil {
		return "", api.SignedIn{}, err
	}
	actor := &core.Actor{ID: p.ID, Handle: p.Handle, Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: cid,
		SessionID: sid, Operator: p.Operator, Client: "web"}
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "session.started", ObjectType: "session", ObjectID: sid, VersionAfter: 1,
		Actor: actor, Payload: map[string]any{"session": sid, "kind": "web", "actor": p.ID, "started_with": startedWith(c)}})
	if err != nil {
		return "", api.SignedIn{}, err
	}
	// The sign-in's own security event, with its account, credential and
	// address: the account's sign-in activity, and what makes an address
	// known to it (me.signins, sign_in_failed). Kept in memory until the
	// stream's flush, as the throttle's own reset is.
	if s.a.Sec != nil && !guardSignInRecord.Off() {
		s.a.Sec.Record(context.WithoutCancel(c.Ctx), core.SecEvent{Code: core.SecSignedIn, Actor: actor, Addr: c.Cred.Addr})
	}
	ms, err := membershipsOf(c.Ctx, c.Q, p.ID)
	if err != nil {
		return "", api.SignedIn{}, err
	}
	out := api.SignedIn{Person: p.personView(), Memberships: apiMemberships(ms),
		Session:   api.SessionInfo{ID: sid, StartedAt: c.Now, ExpiresAt: expires},
		CSRFToken: auth.CSRFToken(cookie), EventSeq: seq}
	fitSignedIn(&out)
	return auth.SessionCookie(s.publicURL(), cookie), out, nil
}

// startedWith names, in a session.started event's payload, the credential
// that started the session: the connection or personal token, the setup,
// invitation or reset link, or the password of a sign-in. The event's actor
// is the new session itself, so without this a session could not be traced
// from the events alone to the credential that started it (I4; security
// review).
func startedWith(c *core.Cmd) map[string]any {
	if guardStartedWith.Off() {
		return nil
	}
	if c.Actor.Cred == core.CredNone || c.Actor.Cred == "" {
		return map[string]any{"credential": "password"}
	}
	return map[string]any{"credential": c.Actor.Cred, "credential_id": c.Actor.CredentialID}
}

// actorAs is the command's actor speaking for actor p, with the
// command's credential: the operator a setup link creates, the human an
// invitation or reset link belongs to.
func actorAs(c *core.Cmd, p *actorRow) *core.Actor {
	a := *c.Actor
	a.ID, a.Handle, a.Kind, a.Operator = p.ID, p.Handle, p.Kind, p.Operator
	return &a
}

// markUsed marks the command's single-use credential (a link or a code)
// used, under the lock; a second use that raced past the recheck is
// refused.
func markUsed(c *core.Cmd, id string) error {
	once := " AND used_at IS NULL"
	if !auth.SingleUse(c.Actor.Cred) {
		once = ""
	}
	res, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET used_at = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE id = ?`+once, c.Now, c.Now, by(c), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return problem.Unauthenticated("This link or code was already used; each works once.")
	}
	return nil
}

type setupTarget struct {
	maker     core.WorkspaceMaker // makes the first workspace (R364)
	keyTaken  bool                // a workspace has the first workspace's key
	unadmined []int64             // the workspaces without an admin, which the operator gets
}

func (s *svc) bindAccount(r *registry.Registry) {
	core.BindWrite(r, "setup.complete", core.Write[api.SetupCompleteIn, setupTarget, api.SetupCompleteOut]{
		// The password is hashed before the lock (security review: no
		// argon2id under the write lock).
		Prepare: func(p *core.Pre, in *api.SetupCompleteIn) (any, error) {
			return hashBeforeLock(p, in.Body.Handle, in.Body.Password)
		},
		Load: func(c *core.Cmd, in *api.SetupCompleteIn) (*setupTarget, error) {
			if c.Actor.Cred != core.CredSetupLink {
				return nil, s.refuse(c, problem.Unauthenticated("setup.complete takes the setup link; this is another kind of link."))
			}
			var n int
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM actor WHERE operator = 1 AND kind = 'human'").Scan(&n); err != nil {
				return nil, err
			}
			if n > 0 && !guardSetupOnce.Off() {
				p := problem.NotFound("Setup")
				p.Fix = "An operator exists, so setup is done: sign in, or ask an operator for an invitation or a reset link."
				return nil, p
			}
			if err := checkNewHandle(c, in.Body.Handle); err != nil {
				return nil, err
			}
			ids, err := idsWhere(c, `SELECT id FROM workspace w WHERE NOT EXISTS
				(SELECT 1 FROM membership m WHERE m.workspace_id = w.id AND m.access = 'admin') ORDER BY id`)
			if err != nil {
				return nil, err
			}
			if len(ids) > 0 {
				if err := c.LockWorkspaces(ids); err != nil {
					return nil, err
				}
			}
			// The first workspace's maker, which internal/app wires: setup
			// never completes without making it.
			mk := core.Workspaces()
			if mk == nil {
				return nil, errors.New("setup.complete: no workspace maker is registered, so the first workspace cannot be made")
			}
			taken, err := mk.KeyTaken(c, in.Body.WorkspaceKey)
			if err != nil {
				return nil, err
			}
			return &setupTarget{maker: mk, keyTaken: taken, unadmined: ids}, nil
		},
		Rules: func(c *core.Cmd, in *api.SetupCompleteIn, t *setupTarget, v *core.Violations) {
			v.Add(problem.As(auth.CheckPassword("password", in.Body.Handle, in.Body.Password)))
			t.maker.KeyRules(v, "workspace_key", "workspace_name", in.Body.WorkspaceKey, in.Body.WorkspaceName, t.keyTaken)
		},
		Apply: func(c *core.Cmd, in *api.SetupCompleteIn, t *setupTarget) (*api.SetupCompleteOut, error) {
			if err := markUsed(c, c.Actor.CredentialID); err != nil {
				return nil, err
			}
			p, err := s.createActor(c, core.KindHuman, in.Body.Handle, in.Body.DisplayName, true, c.Prepared.(string))
			if err != nil {
				return nil, err
			}
			by := actorAs(c, p)
			if _, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "setup.completed", ObjectType: "person", ObjectID: p.ID,
				VersionAfter: p.Version, Actor: by, Payload: map[string]any{"operator": p.ID, "handle": p.Handle}}); err != nil {
				return nil, err
			}
			if _, err := s.emitCreated(c, p, by); err != nil {
				return nil, err
			}
			for _, ws := range t.unadmined {
				if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by,
					updated_at, updated_by) VALUES (?, ?, 'admin', '["owner"]', ?, ?, ?, ?)`, ws, p.ID, c.Now, p.ID, c.Now, p.ID); err != nil {
					return nil, err
				}
				// The shape the workspace package records and replays
				// (workspace.MemberAdded): object "member", the actor's
				// id, version 1.
				if _, err := c.Emit(core.EventIn{Stream: ws, Type: "member.added", ObjectType: "member", ObjectID: p.ID, VersionAfter: 1,
					Actor: by, Payload: map[string]any{"member": p.ID, "handle": p.Handle, "kind": p.Kind, "access": "admin",
						"roles": []any{"owner"}}}); err != nil {
					return nil, err
				}
			}
			// The first workspace, which the operator named (R364): made
			// last, so its lock follows those of the workspaces above.
			if _, err := t.maker.Make(c, by, in.Body.WorkspaceKey, in.Body.WorkspaceName,
				&core.Actor{ID: p.ID, Handle: p.Handle, Kind: p.Kind}); err != nil {
				return nil, err
			}
			cookie, signed, err := s.signIn(c, p)
			if err != nil {
				return nil, err
			}
			s.removeSetupLinkFile()
			return &api.SetupCompleteOut{SetCookie: cookie, Body: signed}, nil
		},
	})

	core.BindWrite(r, "auth.login", core.Write[api.AuthLoginIn, actorRow, api.AuthLoginOut]{
		// The throttle and the password check run before the lock, on the
		// reader pool, so an anonymous caller never holds the write lock
		// for an argon2id check (security review); under the lock the
		// actor is re-read, and must still have the hash that matched.
		Prepare: func(p *core.Pre, in *api.AuthLoginIn) (any, error) {
			return s.checkLogin(p, in.Body.Handle, in.Body.Password)
		},
		Load: func(c *core.Cmd, in *api.AuthLoginIn) (*actorRow, error) {
			chk := c.Prepared.(*loginCheck)
			p, err := actorBy(c.Ctx, c.Q, "id", chk.id)
			if err != nil {
				return nil, err
			}
			if p == nil || p.Kind != core.KindHuman || p.DisabledAt.Valid || p.PasswordHash != chk.hash {
				return nil, wrongLogin()
			}
			return p, nil
		},
		Apply: func(c *core.Cmd, _ *api.AuthLoginIn, p *actorRow) (*api.AuthLoginOut, error) {
			cookie, signed, err := s.signIn(c, p)
			if err != nil {
				return nil, err
			}
			s.a.Login.Reset(loginAccountKey(p.Handle))
			s.a.Known.Add(p.Handle, auth.ThrottleKey(c.Cred.Addr))
			return &api.AuthLoginOut{SetCookie: cookie, Body: signed}, nil
		},
	})

	core.BindWrite(r, "auth.logout", core.Write[api.AuthLogoutIn, session, api.AuthLogoutOut]{
		Load: func(c *core.Cmd, _ *api.AuthLogoutIn) (*session, error) {
			sess, err := sessionByID(c.Ctx, c.Q, c.Actor.SessionID)
			if err != nil {
				return nil, err
			}
			if sess == nil {
				return nil, problem.Unauthenticated("The web session no longer exists.")
			}
			return sess, lockFor(c, []*session{sess})
		},
		Apply: func(c *core.Cmd, _ *api.AuthLogoutIn, sess *session) (*api.AuthLogoutOut, error) {
			_, seq, err := endSessions(c, []*session{sess}, auth.EndEnded)
			if err != nil {
				return nil, err
			}
			return &api.AuthLogoutOut{SetCookie: auth.ClearCookie(s.publicURL()),
				Body: api.AuthLogoutReply{Session: api.SessionEnded{ID: sess.ID, EndReason: sess.EndReason}, EventSeq: seq}}, nil
		},
	})

	core.BindRead(r, "auth.session", func(ctx context.Context, c *core.ReadCmd, _ *api.AuthSessionIn) (*api.AuthSessionOut, error) {
		out := &api.AuthSessionOut{CSRFToken: auth.CSRFToken(c.Cred.Cookie)}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			p, err := actorBy(ctx, q, "id", c.Actor.ID)
			if err != nil {
				return err
			}
			if p == nil {
				return problem.Unauthenticated("The person no longer exists.")
			}
			sess, err := sessionByID(ctx, q, c.Actor.SessionID)
			if err != nil {
				return err
			}
			if sess == nil {
				return problem.Unauthenticated("The web session no longer exists.")
			}
			ms, err := membershipsOf(ctx, q, p.ID)
			if err != nil {
				return err
			}
			out.Person, out.Memberships = p.personView(), apiMemberships(ms)
			out.Session = api.SessionInfo{ID: sess.ID, StartedAt: sess.StartedAt, ExpiresAt: sess.ExpiresAt}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})

	core.BindWrite(r, "me.update", core.Write[api.MeUpdateIn, actorRow, api.MeUpdateOut]{
		Load: func(c *core.Cmd, _ *api.MeUpdateIn) (*actorRow, error) {
			p, err := actorBy(c.Ctx, c.Q, "id", c.Actor.ID)
			if err == nil && p == nil {
				err = problem.Unauthenticated("The person no longer exists.")
			}
			if p != nil {
				c.SetTarget("person", p.ID, "Person "+p.Handle)
			}
			return p, err
		},
		Version: func(c *core.Cmd, in *api.MeUpdateIn, p *actorRow) error {
			return c.CheckVersion(in.Body.ExpectedVersion, p.Version, p.personView())
		},
		Rules: func(c *core.Cmd, in *api.MeUpdateIn, _ *actorRow, v *core.Violations) {
			if in.Body.DisplayName == "" && in.Body.Theme == "" && in.Body.Palette == "" && in.Body.Shortcuts == nil && in.Body.NeedsGroup == "" && in.Body.FoldSteps == "" {
				v.Add(problem.Validation("body", "Name what changes: display_name, theme, palette, shortcuts, needs_group or fold_steps."))
			}
		},
		Apply: func(c *core.Cmd, in *api.MeUpdateIn, p *actorRow) (*api.MeUpdateOut, error) {
			changes := map[string]any{}
			if in.Body.DisplayName != "" {
				p.DisplayName, changes["display_name"] = in.Body.DisplayName, in.Body.DisplayName
			}
			if in.Body.Theme != "" {
				p.Theme, changes["theme"] = in.Body.Theme, in.Body.Theme
			}
			if in.Body.Palette != "" && !guardMeUpdatePalette.Off() {
				p.Palette, changes["palette"] = in.Body.Palette, in.Body.Palette
			}
			if in.Body.Shortcuts != nil && !guardMeUpdateShortcuts.Off() {
				p.Shortcuts, changes["shortcuts"] = *in.Body.Shortcuts, *in.Body.Shortcuts
			}
			if in.Body.NeedsGroup != "" && !guardMeUpdateNeedsGroup.Off() {
				p.NeedsGroup, changes["needs_group"] = in.Body.NeedsGroup, in.Body.NeedsGroup
			}
			if in.Body.FoldSteps != "" && !guardMeUpdateFoldSteps.Off() {
				p.FoldSteps, changes["fold_steps"] = in.Body.FoldSteps, in.Body.FoldSteps
			}
			seq, err := s.updateActor(c, p, changes)
			if err != nil {
				return nil, err
			}
			return &api.MeUpdateOut{Person: api.PersonRef{Handle: p.Handle, Version: p.Version}, EventSeq: seq}, nil
		},
	})

	type pwTarget struct {
		p      *actorRow
		others []*session
	}
	// pwCheck is what me.password_change's Prepare found before the lock:
	// the hash the current password matched, and the new password's hash.
	type pwCheck struct{ matched, hash string }
	core.BindWrite(r, "me.password_change", core.Write[api.MePasswordChangeIn, pwTarget, api.MePasswordChangeOut]{
		Prepare: func(pre *core.Pre, in *api.MePasswordChangeIn) (any, error) {
			p, err := actorBy(pre.Ctx, pre.Q, "id", pre.Actor.ID)
			if err != nil {
				return nil, err
			}
			if p == nil {
				return nil, problem.Unauthenticated("The person no longer exists.")
			}
			key := "password:" + p.ID
			if wait := s.a.Login.Wait(key, pre.Now); wait > 0 {
				return nil, problem.RateLimited("Too many wrong current passwords for this account.", wait)
			}
			ok, err := auth.VerifyPasswordContext(pre.Ctx, p.PasswordHash, in.Body.CurrentPassword)
			if err != nil {
				return nil, err
			}
			if !ok {
				s.a.Login.Fail(key, pre.Now)
				return nil, problem.Validation("current_password", "The current password is wrong.")
			}
			if err := auth.CheckPassword("new_password", p.Handle, in.Body.NewPassword); err != nil {
				return nil, err
			}
			hash, err := auth.HashPasswordContext(pre.Ctx, in.Body.NewPassword)
			if err != nil {
				return nil, err
			}
			return &pwCheck{matched: p.PasswordHash, hash: hash}, nil
		},
		Load: func(c *core.Cmd, in *api.MePasswordChangeIn) (*pwTarget, error) {
			p, err := actorBy(c.Ctx, c.Q, "id", c.Actor.ID)
			if err != nil {
				return nil, err
			}
			if p == nil {
				return nil, problem.Unauthenticated("The person no longer exists.")
			}
			if p.PasswordHash != c.Prepared.(*pwCheck).matched {
				// Changed by another request since the check before the
				// lock: the password sent is no longer the current one.
				return nil, problem.Validation("current_password", "The current password is wrong.")
			}
			others, err := sessionsWhere(c.Ctx, c.Q, "actor_id = ? AND kind = 'web' AND ended_at IS NULL AND id <> ?", p.ID, c.Actor.SessionID)
			if err != nil {
				return nil, err
			}
			return &pwTarget{p: p, others: others}, lockFor(c, others)
		},
		Rules: func(c *core.Cmd, in *api.MePasswordChangeIn, t *pwTarget, v *core.Violations) {
			v.Add(problem.As(auth.CheckPassword("new_password", t.p.Handle, in.Body.NewPassword)))
		},
		Apply: func(c *core.Cmd, in *api.MePasswordChangeIn, t *pwTarget) (*api.MePasswordChangeOut, error) {
			s.a.Login.Reset("password:" + t.p.ID)
			seq, err := s.setPassword(c, t.p, c.Prepared.(*pwCheck).hash, "", c.Actor)
			if err != nil {
				return nil, err
			}
			n, last, err := endSessions(c, t.others, auth.EndRevoked)
			if err != nil {
				return nil, err
			}
			return &api.MePasswordChangeOut{Person: api.PersonRef{Handle: t.p.Handle, Version: t.p.Version}, SessionsEnded: n,
				EventSeq: max(seq, last)}, nil
		},
	})

	type linkTarget struct {
		p *actorRow
		// live are the actor's live web sessions, which accepting the
		// link ends: a reset is how an operator recovers an account, so a
		// stolen cookie must not outlive it (security review).
		live []*session
		// cli are the live CLI sessions of the actor's personal tokens,
		// ended with them when a reset asks for end_tokens.
		cli       []*session
		endTokens bool
	}
	core.BindWrite(r, "password.link_accept", core.Write[api.PasswordLinkAcceptIn, linkTarget, api.PasswordLinkAcceptOut]{
		Prepare: func(pre *core.Pre, in *api.PasswordLinkAcceptIn) (any, error) {
			return hashBeforeLock(pre, pre.Actor.Handle, in.Body.Password)
		},
		Load: func(c *core.Cmd, in *api.PasswordLinkAcceptIn) (*linkTarget, error) {
			if c.Actor.Cred != core.CredInvitation && c.Actor.Cred != core.CredPasswordReset {
				return nil, s.refuse(c, problem.Unauthenticated("password.link_accept takes an invitation or password-reset link; this is another kind."))
			}
			p, err := actorBy(c.Ctx, c.Q, "id", c.Actor.ID)
			if err == nil && (p == nil || p.DisabledAt.Valid) {
				err = problem.Unauthenticated("The link's account no longer exists or is disabled.")
			}
			if err != nil {
				return nil, err
			}
			t := &linkTarget{p: p}
			if !guardResetEndsSessions.Off() {
				if t.live, err = sessionsWhere(c.Ctx, c.Q, "actor_id = ? AND kind = 'web' AND ended_at IS NULL", p.ID); err != nil {
					return nil, err
				}
			}
			if in.Body.EndTokens && c.Actor.Cred == core.CredPasswordReset && !guardResetEndTokens.Off() {
				t.endTokens = true
				if t.cli, err = sessionsWhere(c.Ctx, c.Q, `ended_at IS NULL AND credential_id IN (SELECT id FROM credential WHERE kind = 'session_token'
					AND parent_id IN (SELECT id FROM credential WHERE actor_id = ? AND kind = 'personal_token'))`, p.ID); err != nil {
					return nil, err
				}
			}
			return t, lockFor(c, append(append([]*session(nil), t.live...), t.cli...))
		},
		Rules: func(c *core.Cmd, in *api.PasswordLinkAcceptIn, t *linkTarget, v *core.Violations) {
			v.Add(problem.As(auth.CheckPassword("password", t.p.Handle, in.Body.Password)))
		},
		Apply: func(c *core.Cmd, in *api.PasswordLinkAcceptIn, t *linkTarget) (*api.PasswordLinkAcceptOut, error) {
			p := t.p
			if err := markUsed(c, c.Actor.CredentialID); err != nil {
				return nil, err
			}
			if _, err := s.setPassword(c, p, c.Prepared.(string), in.Body.DisplayName, actorAs(c, p)); err != nil {
				return nil, err
			}
			if _, _, err := endSessions(c, t.live, auth.EndRevoked); err != nil {
				return nil, err
			}
			if t.endTokens {
				if _, _, err := revokeCreds(c, "revoked", "actor_id = ? AND kind = 'personal_token'", p.ID); err != nil {
					return nil, err
				}
				if _, _, err := endSessions(c, t.cli, auth.EndTokenRevoked); err != nil {
					return nil, err
				}
			}
			cookie, signed, err := s.signIn(c, p)
			if err != nil {
				return nil, err
			}
			return &api.PasswordLinkAcceptOut{SetCookie: cookie, Body: signed}, nil
		},
	})
}

// hashBeforeLock checks a new password's length and hashes it, in a write's
// Prepare phase, so argon2id never runs under the write lock. A password the
// rules refuse is not hashed; the Rules phase reports it with the others.
func hashBeforeLock(p *core.Pre, handle, password string) (any, error) {
	if auth.CheckPassword("password", handle, password) != nil {
		return "", nil
	}
	return auth.HashPasswordContext(p.Ctx, password)
}

// loginCheck is what auth.login's Prepare found before the lock: the
// actor whose password matched, and the hash it matched, which Load
// requires unchanged under the lock.
type loginCheck struct{ id, hash string }

func loginAccountKey(handle string) string { return "login:account:" + handle }

func wrongLogin() *problem.Problem {
	p := problem.Unauthenticated("The handle or password is wrong.")
	p.Fix = "Check the handle and password and sign in again; after 5 failures each further attempt waits longer."
	return p
}

// checkLogin checks a handle and password for auth.login before the lock,
// throttled per account and per client address (plan section 4): a wrong
// handle, a wrong password, an agent and a disabled account get the same
// 401, after the same work. The address throttle counts an IPv6 client by
// its /64. The account's back-off, which anyone who knows the handle can
// start, does not refuse an address that signed in to the account before.
// A refusal records the handle tried only when it names an actor, so a
// password typed into the handle field is never stored.
func (s *svc) checkLogin(pre *core.Pre, handle, password string) (*loginCheck, error) {
	addr := auth.ThrottleKey(pre.Cred.Addr)
	acct, from := loginAccountKey(handle), "login:address:"+addr
	p, err := actorBy(pre.Ctx, pre.Q, "handle", handle)
	if err != nil {
		return nil, err
	}
	attempted := core.UnknownHandle
	if p != nil || guardAttemptedHandle.Off() {
		attempted = handle
	}
	wait := s.a.Login.Wait(from, pre.Now)
	if w := s.a.Login.Wait(acct, pre.Now); w > wait && !s.a.Known.Known(handle, addr) {
		wait = w
	}
	if wait > 0 {
		r := problem.RateLimited("Too many failed sign-ins for this account or from this address.", wait)
		r.Fix = "Wait for retry_after_ms, then sign in again; an operator can issue a reset link."
		s.refuseLogin(pre, r, p, attempted)
		return nil, r
	}
	hash := ""
	if p != nil && p.Kind == core.KindHuman && !p.DisabledAt.Valid {
		hash = p.PasswordHash
	}
	ok, err := auth.VerifyPasswordContext(pre.Ctx, hash, password)
	if err != nil {
		return nil, err
	}
	if !ok {
		s.a.Login.Fail(acct, pre.Now)
		s.a.Login.Fail(from, pre.Now)
		r := wrongLogin()
		s.refuseLogin(pre, r, p, attempted)
		return nil, r
	}
	return &loginCheck{id: p.ID, hash: hash}, nil
}

// refuseLogin records a refused sign-in as auth.login's: the handle tried
// and the address, and, when the handle names an actor, its account, so
// the account's sign-in activity and the bell read it by account
// (me.signins, sign_in_failed).
func (s *svc) refuseLogin(pre *core.Pre, r *problem.Problem, p *actorRow, attempted string) {
	if s.a.Sec == nil {
		return
	}
	e := core.SecEvent{Code: r.Code, AttemptedHandle: attempted, Addr: pre.Cred.Addr, Operation: "auth.login"}
	if p != nil && !guardSignInRecord.Off() {
		e.Actor = &core.Actor{ID: p.ID, Handle: p.Handle}
	}
	s.a.Sec.Record(context.WithoutCancel(pre.Ctx), e)
}

// createActor inserts an actor at version 1. hash is its password's
// argon2id hash, made before the lock, or "" for none.
func (s *svc) createActor(c *core.Cmd, kind, handle, display string, operator bool, hash string) (*actorRow, error) {
	if display == "" {
		display = handle
	}
	p := &actorRow{ID: newID(clock.ActorPrefix), Kind: kind, Handle: handle, DisplayName: display, PasswordHash: hash,
		Theme: "dark", Palette: "slate", Shortcuts: true, NeedsGroup: "kind", FoldSteps: "workspace", Operator: operator && kind == core.KindHuman, Version: 1}
	if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO actor (id, kind, handle, display_name, operator, password_hash, theme,
		palette, shortcuts, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, 'dark', 'slate', 1, ?, ?, ?, ?)`,
		p.ID, kind, handle, display, boolInt(p.Operator), hash, c.Now, by(c), c.Now, by(c)); err != nil {
		if store.IsUniqueViolation(err) {
			return nil, handleTaken(handle)
		}
		return nil, err
	}
	return p, nil
}

// createdPayload is person.created's or agent.created's payload: the new
// actor's id under its kind's word, its kind, handle, display name and
// operator flag.
func createdPayload(p *actorRow) map[string]any {
	return map[string]any{kindWord(p.Kind): p.ID, "kind": p.Kind, "handle": p.Handle, "display_name": p.DisplayName, "operator": p.Operator}
}

// emitCreated records person.created or agent.created for a new actor,
// by actor, or by the command's actor when actor is nil.
func (s *svc) emitCreated(c *core.Cmd, p *actorRow, actor *core.Actor) (int64, error) {
	word := kindWord(p.Kind)
	return c.Emit(core.EventIn{Stream: core.Instance, Type: word + ".created", ObjectType: word, ObjectID: p.ID,
		VersionAfter: p.Version, Actor: actor, Payload: createdPayload(p)})
}

// reservedHandle refuses a handle Baton keeps for itself, or is nil.
func reservedHandle(handle string) *problem.Problem {
	if reservedHandles[handle] {
		return problem.Validation("handle", fmt.Sprintf("The handle %q is reserved.", handle))
	}
	return nil
}

// checkNewHandle refuses a handle that is reserved or taken.
func checkNewHandle(c *core.Cmd, handle string) error {
	if p := reservedHandle(handle); p != nil {
		return p
	}
	p, err := actorBy(c.Ctx, c.Q, "handle", handle)
	if err != nil {
		return err
	}
	if p != nil {
		return handleTaken(handle)
	}
	return nil
}

func handleTaken(handle string) *problem.Problem {
	return problem.Validation("handle", fmt.Sprintf("The handle %q is taken; choose another.", handle))
}

// updateActor writes a person's or an agent's display name, theme,
// palette, shortcuts, Dashboard grouping, operator flag and disabled state,
// raises its version and records person.updated or agent.updated.
func (s *svc) updateActor(c *core.Cmd, p *actorRow, changes map[string]any) (int64, error) {
	var disabled any
	if p.DisabledAt.Valid {
		disabled = p.DisabledAt.Int64
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE actor SET display_name = ?, theme = ?, palette = ?, shortcuts = ?, needs_group = ?, fold_steps = ?,
		operator = ?, disabled_at = ?, version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
		p.DisplayName, p.Theme, p.Palette, boolInt(p.Shortcuts), p.NeedsGroup, p.FoldSteps, boolInt(p.Operator), disabled, c.Now, by(c), p.ID); err != nil {
		return 0, err
	}
	p.Version++
	word := kindWord(p.Kind)
	payload := map[string]any{word: p.ID, "handle": p.Handle, "changes": changes}
	return c.Emit(core.EventIn{Stream: core.Instance, Type: word + ".updated", ObjectType: word, ObjectID: p.ID,
		VersionAfter: p.Version, Payload: payload})
}

// setPassword stores a new password's hash, made before the lock (and a
// display name, when accepting an invitation), raises the version and
// records person.password_changed.
func (s *svc) setPassword(c *core.Cmd, p *actorRow, hash, display string, actor *core.Actor) (int64, error) {
	if display != "" {
		p.DisplayName = display
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE actor SET password_hash = ?, display_name = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE id = ?`, hash, p.DisplayName, c.Now, by(c), p.ID); err != nil {
		return 0, err
	}
	p.Version++
	return c.Emit(core.EventIn{Stream: core.Instance, Type: "person.password_changed", ObjectType: "person", ObjectID: p.ID,
		VersionAfter: p.Version, Actor: actor, Payload: map[string]any{"person": p.ID, "handle": p.Handle, "via": c.Actor.Cred}})
}

// idsWhere reads a list of ids.
func idsWhere(c *core.Cmd, query string, args ...any) ([]int64, error) {
	rows, err := c.Q.QueryContext(c.Ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// The setup link (plan section 4). While no operator exists, the server
// makes a setup link at start, prints it to its log and writes it to
// <data>/setup-link, owner-read-only; the renewal job makes a new one before
// the newest expires. Each link is single use and valid 1 hour; making one
// is bookkeeping without an event, like a code's failed attempts, since no
// one has yet been identified to attribute it to. Once an operator exists,
// the file is deleted and setup.complete answers 404.

// operatorExists reports whether setup is done.
func (s *svc) operatorExists(ctx context.Context) (bool, error) {
	var n int
	err := s.d.Store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM actor WHERE operator = 1 AND kind = 'human'").Scan(&n)
	return n > 0, err
}

func (s *svc) startSetupLink(ctx context.Context) error {
	done, err := s.operatorExists(ctx)
	if err != nil {
		return err
	}
	if done {
		s.removeSetupLinkFile()
		return nil
	}
	_, err = s.NewSetupLink(ctx)
	return err
}

// renewSetupLink is the setup-link job: a new link when the newest live one
// expires within two minutes, while no operator exists; the file removed
// once one does.
func (s *svc) renewSetupLink(ctx context.Context) error {
	done, err := s.operatorExists(ctx)
	if err != nil {
		return err
	}
	if done {
		s.removeSetupLinkFile()
		return nil
	}
	var newest *int64
	if err := s.d.Store.R.QueryRowContext(ctx, `SELECT MAX(expires_at) FROM credential
		WHERE kind = 'setup_link' AND used_at IS NULL AND revoked_at IS NULL`).Scan(&newest); err != nil {
		return err
	}
	if newest != nil && *newest-s.d.Clock.NowMs() > (2*time.Minute).Milliseconds() {
		return nil
	}
	_, err = s.NewSetupLink(ctx)
	return err
}

// NewSetupLink makes a setup link valid for an hour, writes it to the data
// directory's setup-link file and logs it, and returns it.
func (s *svc) NewSetupLink(ctx context.Context) (string, error) {
	token, hash := auth.NewToken(auth.KindSetup)
	now := s.d.Clock.NowMs()
	id := newID(clock.CredentialPrefix)
	err := auth.Bookkeep(ctx, s.d.Store, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO credential (id, kind, issued_by, issued_at, expires_at, secret_hash,
			created_at, created_by, updated_at, updated_by) VALUES (?, 'setup_link', 'system', ?, ?, ?, ?, 'system', ?, 'system')`,
			id, now, now+auth.SetupLinkLife.Milliseconds(), hash, now, now)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("setup link: %w", err)
	}
	link := auth.Link(s.publicURL(), auth.SetupPath, token)
	if s.d.Config.Data != "" {
		if err := writeSetupLinkFile(s.d.Config.SetupLinkFile(), link); err != nil {
			return "", err
		}
	}
	logSetupLink(s.d.Logger, link, now+auth.SetupLinkLife.Milliseconds())
	return link, nil
}

func (s *svc) removeSetupLinkFile() {
	if s.d.Config.Data != "" {
		removeFile(s.d.Logger, s.d.Config.SetupLinkFile())
	}
}
