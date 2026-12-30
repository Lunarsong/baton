package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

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

// person.* and agent.* (R115a, ruling 3): each
// operation names one kind of actor. A handle of the other kind is answered
// as an unknown one is.

var (
	guardDisableCascade  = guard.Declare("disable_cascade", "disabling a person or an agent leaves their sessions live and their tokens unrevoked")
	guardLinkVoidEarlier = guard.Declare("link_void_earlier", "a new reset link leaves the person's earlier invitation and reset links valid")
	guardLinkHandle      = guard.Declare("link_names_handle", "an invitation or reset link does not name the handle it signs in as, so its page cannot say it")
	guardAgentSplit      = guard.Declare("agent_split", "person.* and agent.* read an actor of either kind, so person.get returns an agent and person.list lists agents")
	guardInvitation      = guard.Declare("invitation_pending", "person.list and person.get leave out whether a person's invitation is pending or expired")
)

// issueLink issues an invitation or password-reset link for p, valid 24
// hours, and records credential.issued.
func (s *svc) issueLink(c *core.Cmd, p *actorRow, kind string) (link string, expires, seq int64, err error) {
	tokenKind, path := auth.KindInvitation, auth.InvitationPath
	if kind == "password_reset" {
		tokenKind, path = auth.KindReset, auth.ResetPath
	}
	token, hash := auth.NewToken(tokenKind)
	r := cred{ID: newID(clock.CredentialPrefix), Kind: kind, ActorID: p.ID, ExpiresAt: c.Now + auth.PasswordLinkLife.Milliseconds(), SecretHash: hash}
	if err := insertCred(c, r); err != nil {
		return "", 0, 0, err
	}
	seq, err = issued(c, r, nil)
	if guardLinkHandle.Off() {
		return auth.Link(s.publicURL(), path, token), r.ExpiresAt, seq, err
	}
	return auth.LinkFor(s.publicURL(), path, token, p.Handle), r.ExpiresAt, seq, err
}

// kindNotFound is the 404 of a handle that names no actor of the kind an
// operation reads: an unknown handle and one of the other kind get the
// same answer, whose fix names the other kind's operation.
func kindNotFound(kind, handle string) *problem.Problem {
	if kind == core.KindHuman {
		p := notFound("Person", handle)
		p.Fix = "An agent's handle is read with agent.get."
		return p
	}
	p := notFound("Agent", handle)
	p.Fix = "A person's handle is read with person.get."
	return p
}

// actorOfKind reads an actor of one kind by handle; nil when there is none
// of that kind.
func actorOfKind(ctx context.Context, q store.Queryer, kind, handle string) (*actorRow, error) {
	p, err := actorBy(ctx, q, "handle", handle)
	if err != nil || p == nil || p.Kind != kind && !guardAgentSplit.Off() {
		return nil, err
	}
	return p, nil
}

// adminScope is what person.list, person.get, agent.list and agent.get let
// the caller see: every actor for an operator, else those in a workspace
// it administers. A caller who is neither is refused, naming op.
func (s *svc) adminScope(ctx context.Context, c *core.ReadCmd, q store.Queryer, op string) (map[int64]bool, error) {
	ms, err := membershipsOf(ctx, q, c.Actor.ID)
	if err != nil {
		return nil, err
	}
	admin := adminOf(ms)
	if !c.Actor.Operator && len(admin) == 0 {
		p := problem.AccessRequired(op+" needs an operator or a workspace admin.", problem.WhoCan{Kind: core.KindHuman,
			Credential: core.CredWebSession, Access: []string{"admin"}, Actors: []string{}})
		s.a.RecordRefusal(ctx, p, c.Actor, "", c.Cred.Addr)
		return nil, p
	}
	return admin, nil
}

// actorPage reads one page of the actors of a kind the caller sees, by
// handle, after cursor: up to limit+1 rows, so the caller knows whether
// more follow, and the total. A match keeps only the actors whose handle
// contains its text, or whose id it lists.
func actorPage(ctx context.Context, c *core.ReadCmd, q store.Queryer, admin map[int64]bool, kind, ws, cursor string,
	limit int, match *actorMatch) ([]*actorRow, int, error) {
	where, args := []string{"p.kind = ?"}, []any{kind}
	if guardAgentSplit.Off() {
		where, args = []string{"p.kind IN (?, ?)"}, []any{core.KindHuman, core.KindAgent}
	}
	if !c.Actor.Operator {
		ph := make([]string, 0, len(admin))
		for id := range admin {
			ph = append(ph, "?")
			args = append(args, id)
		}
		where = append(where, "EXISTS (SELECT 1 FROM membership m WHERE m.actor_id = p.id AND m.workspace_id IN ("+strings.Join(ph, ", ")+"))")
	}
	if ws != "" {
		id, err := adminWorkspace(ctx, c, q, admin, ws)
		if err != nil {
			return nil, 0, err
		}
		where = append(where, "EXISTS (SELECT 1 FROM membership m WHERE m.actor_id = p.id AND m.workspace_id = ?)")
		args = append(args, id)
	}
	if match != nil {
		or := `LOWER(p.handle) LIKE ? ESCAPE '\'`
		args = append(args, "%"+likeEscape(strings.ToLower(match.text))+"%")
		if len(match.ids) > 0 {
			or += " OR p.id IN (?" + strings.Repeat(", ?", len(match.ids)-1) + ")"
			for _, id := range match.ids {
				args = append(args, id)
			}
		}
		where = append(where, "("+or+")")
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM actor p WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 20
	}
	if cursor != "" {
		cond += " AND p.handle > ?"
		args = append(args, cursor)
	}
	rows, err := q.QueryContext(ctx, "SELECT "+prefixed("p.", actorCols)+" FROM actor p WHERE "+cond+
		" ORDER BY p.handle LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var page []*actorRow
	for rows.Next() {
		p, err := scanActor(rows)
		if err != nil {
			return nil, 0, err
		}
		page = append(page, p)
	}
	return page, total, rows.Err()
}

// visibleActor reads an actor of a kind by handle, as its list would list
// it: any to an operator, to an admin those in a workspace it
// administers; anything else is the kind's 404.
func visibleActor(ctx context.Context, c *core.ReadCmd, q store.Queryer, admin map[int64]bool, kind, handle string) (*actorRow, error) {
	p, err := actorOfKind(ctx, q, kind, handle)
	if err != nil {
		return nil, err
	}
	visible := p != nil && c.Actor.Operator
	if p != nil && !visible {
		theirs, err := membershipsOf(ctx, q, p.ID)
		if err != nil {
			return nil, err
		}
		for _, m := range theirs {
			visible = visible || admin[m.WS]
		}
	}
	if p == nil || !visible && !guardGetScope.Off() {
		return nil, kindNotFound(kind, handle)
	}
	return p, nil
}

// invitation is a person's invitation state as PersonView shows it.
type invitation struct {
	state   string // "pending" or "expired"
	expires int64  // a pending link's expiry
}

// invitations reads the invitation state of each person who has not set a
// password (R102), from their latest
// invitation or password-reset link: pending, with its expiry, while that
// link is unused, unrevoked and unexpired at now; expired once it is not.
// A person with a password, or with no link, has none.
func invitations(ctx context.Context, q store.Queryer, now int64, people []*actorRow) (map[string]invitation, error) {
	out := map[string]invitation{}
	if guardInvitation.Off() {
		return out, nil
	}
	var ids []any
	var marks []string
	for _, p := range people {
		if p.Kind == core.KindHuman && p.PasswordHash == "" {
			ids, marks = append(ids, p.ID), append(marks, "?")
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT actor_id, expires_at, used_at, revoked_at FROM credential
		WHERE kind IN ('invitation', 'password_reset') AND actor_id IN (`+strings.Join(marks, ", ")+`)
		ORDER BY actor_id, issued_at, id`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var expires, used, revoked sql.NullInt64
		if err := rows.Scan(&id, &expires, &used, &revoked); err != nil {
			return nil, err
		}
		inv := invitation{state: "expired"}
		if !used.Valid && !revoked.Valid && expires.Valid && now < expires.Int64 {
			inv = invitation{state: "pending", expires: expires.Int64}
		}
		out[id] = inv // the latest link's, by the order read
	}
	return out, rows.Err()
}

// withInvitation is a person's view with their invitation state.
func (p *actorRow) withInvitation(invs map[string]invitation) api.PersonView {
	v := p.personView()
	if inv, ok := invs[p.ID]; ok {
		v.Invitation, v.InvitationExpiresAt = inv.state, inv.expires
	}
	return v
}

// actorUpdate is what person.update and agent.update change.
type actorUpdate struct {
	p         *actorRow
	sessions  []*session // live, when disabling
	disabling bool
	// otherOperators counts the live human operators other than p, read in
	// Load when the update would take p's operator flag away.
	otherOperators int
}

// loadUpdate is person.update's and agent.update's Load: the actor of the
// kind, and when disabling it, its live sessions, locked.
func loadUpdate(c *core.Cmd, kind, handle string, disabled, operator *bool) (*actorUpdate, error) {
	p, err := actorOfKind(c.Ctx, c.Q, kind, handle)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, kindNotFound(kind, handle)
	}
	word := kindWord(kind)
	c.SetTarget(word, p.ID, kindTitle(kind)+" "+p.Handle)
	t := &actorUpdate{p: p}
	if disabled != nil && *disabled && !p.DisabledAt.Valid {
		t.disabling = true
		if t.sessions, err = sessionsWhere(c.Ctx, c.Q, "actor_id = ? AND ended_at IS NULL", p.ID); err != nil {
			return nil, err
		}
		if err := lockFor(c, t.sessions); err != nil {
			return nil, err
		}
	}
	if p.Operator && (operator != nil && !*operator || t.disabling) {
		// Read here, where a database failure is an error core turns into
		// its counted 500 with a fixed detail.
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM actor WHERE operator = 1 AND kind = 'human'
			AND disabled_at IS NULL AND id <> ?`, p.ID).Scan(&t.otherOperators); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// applyUpdate writes person.update's or agent.update's changes, records
// the kind's updated event, and when disabling ends the actor's sessions
// and revokes its tokens and links in the same command. It returns the
// sessions it ended and the last event's sequence number.
func (s *svc) applyUpdate(c *core.Cmd, t *actorUpdate, display string, operator, disabled *bool) (int, int64, error) {
	p := t.p
	changes := map[string]any{}
	if display != "" {
		p.DisplayName, changes["display_name"] = display, display
	}
	if operator != nil {
		p.Operator, changes["operator"] = *operator, *operator
	}
	if disabled != nil {
		changes["disabled"] = *disabled
		switch {
		case *disabled && !p.DisabledAt.Valid:
			p.DisabledAt.Int64, p.DisabledAt.Valid = c.Now, true
		case !*disabled:
			p.DisabledAt.Valid = false
		}
	}
	seq, err := s.updateActor(c, p, changes)
	if err != nil {
		return 0, 0, err
	}
	reason := ""
	switch {
	case p.Kind == core.KindAgent && p.DisabledAt.Valid && disabled != nil:
		reason = grantAgent
	case p.Kind == core.KindHuman && (disabled != nil && p.DisabledAt.Valid || operator != nil && !p.Operator):
		reason = grantGiver
	}
	if reason != "" {
		column := map[string]string{grantAgent: "agent_id", grantGiver: "giver"}[reason]
		last, err := endWorkspaceGrants(c, column, p.ID, reason)
		if err != nil {
			return 0, 0, err
		}
		seq = max(seq, last)
	}
	ended := 0
	if t.disabling && !guardDisableCascade.Off() {
		n, last, err := endSessions(c, t.sessions, auth.EndActorDisabled)
		if err != nil {
			return 0, 0, err
		}
		ended, seq = n, max(seq, last)
		_, last, err = revokeCreds(c, auth.EndActorDisabled, `actor_id = ?
			AND kind IN ('personal_token', 'connection_token', 'enrolment_code', 'invitation', 'password_reset')`, p.ID)
		if err != nil {
			return 0, 0, err
		}
		seq = max(seq, last)
	}
	return ended, seq, nil
}

func (s *svc) bindPerson(r *registry.Registry) {
	core.BindWrite(r, "person.create", core.Write[api.PersonCreateIn, struct{}, api.PersonCreateOut]{
		Load: func(c *core.Cmd, in *api.PersonCreateIn) (*struct{}, error) {
			return &struct{}{}, checkNewHandle(c, in.Body.Handle)
		},
		Apply: func(c *core.Cmd, in *api.PersonCreateIn, _ *struct{}) (*api.PersonCreateOut, error) {
			p, err := s.createActor(c, core.KindHuman, in.Body.Handle, in.Body.DisplayName, in.Body.Operator, "")
			if err != nil {
				return nil, err
			}
			if _, err := s.emitCreated(c, p, nil); err != nil {
				return nil, err
			}
			out := &api.PersonCreateOut{Person: api.PersonCreated{Handle: p.Handle, Version: p.Version}}
			if out.InvitationLink, out.InvitationExpiresAt, out.EventSeq, err = s.issueLink(c, p, "invitation"); err != nil {
				return nil, err
			}
			return out, nil
		},
	})

	core.BindRead(r, "person.list", func(ctx context.Context, c *core.ReadCmd, in *api.PersonListIn) (*api.PersonListOut, error) {
		out := &api.PersonListOut{People: []api.PersonView{}}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			admin, err := s.adminScope(ctx, c, q, "person.list")
			if err != nil {
				return err
			}
			rows, total, err := actorPage(ctx, c, q, admin, core.KindHuman, in.Workspace, in.Cursor, in.Limit, nil)
			if err != nil {
				return err
			}
			out.Total = total
			limit := in.Limit
			if limit <= 0 {
				limit = 20
			}
			invs, err := invitations(ctx, q, c.Now, rows)
			if err != nil {
				return err
			}
			page := make([]api.PersonView, 0, len(rows))
			for _, p := range rows {
				v := p.withInvitation(invs)
				fitPersonRow(&v)
				page = append(page, v)
			}
			more := len(page) > limit
			if more {
				page = page[:limit]
			}
			// The page stops at core.PageBudget bytes as well as at limit
			// (appendix C2; slice 1 ruling R14).
			fitPage(len(page), func(k int) {
				out.People, out.NextCursor = page[:k], ""
				if k < len(page) || more {
					out.NextCursor = page[k-1].Handle
				}
			}, func() int { return core.EncodedLen(out) })
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})

	core.BindRead(r, "person.get", func(ctx context.Context, c *core.ReadCmd, in *api.PersonGetIn) (*api.PersonGetOut, error) {
		var out *api.PersonGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			admin, err := s.adminScope(ctx, c, q, "person.get")
			if err != nil {
				return err
			}
			p, err := visibleActor(ctx, c, q, admin, core.KindHuman, in.Handle)
			if err != nil {
				return err
			}
			invs, err := invitations(ctx, q, c.Now, []*actorRow{p})
			if err != nil {
				return err
			}
			out = &api.PersonGetOut{Person: p.withInvitation(invs)}
			return nil
		})
		return out, err
	})

	core.BindWrite(r, "person.update", core.Write[api.PersonUpdateIn, actorUpdate, api.PersonUpdateOut]{
		Load: func(c *core.Cmd, in *api.PersonUpdateIn) (*actorUpdate, error) {
			return loadUpdate(c, core.KindHuman, in.Handle, in.Body.Disabled, in.Body.Operator)
		},
		Version: func(c *core.Cmd, in *api.PersonUpdateIn, t *actorUpdate) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.p.Version, t.p.personView())
		},
		Rules: func(c *core.Cmd, in *api.PersonUpdateIn, t *actorUpdate, v *core.Violations) {
			b := in.Body
			if b.DisplayName == "" && b.Operator == nil && b.Disabled == nil {
				v.Add(problem.Validation("body", "Name what changes: display_name, operator or disabled."))
			}
			losesOperator := t.p.Operator && (b.Operator != nil && !*b.Operator || t.disabling)
			if losesOperator && t.otherOperators == 0 {
				v.Add(problem.Validation("operator", t.p.Handle+" is the last operator; make another person an operator first."))
			}
			if t.disabling {
				// One violation for every workspace it would leave with no
				// human admin, naming those that fit and counting the rest
				// (slice 1 ruling R14; finding budgets-01); and one for every
				// workspace where it would leave a human-only decision kind
				// with no human who can answer it (slice 2b plan, ruling 11).
				admins := lastAdminOf(c, t.p.ID)
				answerers, err := lastAnswererOf(c, t.p.ID)
				if err != nil {
					v.Add(problem.Internal(err.Error()))
				}
				groups := 0
				if len(admins) > 0 {
					groups++
				}
				if len(answerers) > 0 {
					groups++
				}
				if keys := admins; len(keys) > 0 {
					v.Add(groupedRefusal(problem.CodeLastAdmin, "disabled", keys, groupKeyBytes(groups), func(list string, n int) string {
						if n == 1 {
							return fmt.Sprintf("Disabling %s would leave %s with no human admin.", t.p.Handle, list)
						}
						return fmt.Sprintf("Disabling %s would leave %d workspaces with no human admin: %s.", t.p.Handle, n, list)
					}, "Make another person an admin of each first."))
				}
				if keys := answerers; len(keys) > 0 {
					p := groupedRefusal(problem.CodeNoEligibleAnswerer, "disabled", keys, groupKeyBytes(groups), func(list string, n int) string {
						if n == 1 {
							return fmt.Sprintf("Disabling %s would leave no human in %s who can answer one of its human-only decision kinds.", t.p.Handle, list)
						}
						return fmt.Sprintf("Disabling %s would leave %d workspaces with a human-only decision kind no human can answer: %s.",
							t.p.Handle, n, list)
					}, "Give another person the role each kind needs first; ask someone named in who_can.")
					who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
					p.WhoCan = &who
					v.Add(p)
				}
			}
		},
		Apply: func(c *core.Cmd, in *api.PersonUpdateIn, t *actorUpdate) (*api.PersonUpdateOut, error) {
			n, seq, err := s.applyUpdate(c, t, in.Body.DisplayName, in.Body.Operator, in.Body.Disabled)
			if err != nil {
				return nil, err
			}
			p := t.p
			return &api.PersonUpdateOut{Person: api.PersonUpdated{Handle: p.Handle, Version: p.Version, Disabled: p.DisabledAt.Valid},
				SessionsEnded: n, EventSeq: seq}, nil
		},
	})

	core.BindWrite(r, "person.reset_link", core.Write[api.PersonResetLinkIn, actorRow, api.PersonResetLinkOut]{
		Load: func(c *core.Cmd, in *api.PersonResetLinkIn) (*actorRow, error) {
			p, err := actorOfKind(c.Ctx, c.Q, core.KindHuman, in.Handle)
			if err != nil {
				return nil, err
			}
			if p == nil {
				return nil, kindNotFound(core.KindHuman, in.Handle)
			}
			return p, nil
		},
		Rules: func(c *core.Cmd, in *api.PersonResetLinkIn, p *actorRow, v *core.Violations) {
			if p.DisabledAt.Valid {
				v.Add(problem.Validation("handle", p.Handle+" is disabled; enable them first with person.update."))
			}
		},
		Apply: func(c *core.Cmd, in *api.PersonResetLinkIn, p *actorRow) (*api.PersonResetLinkOut, error) {
			if !guardLinkVoidEarlier.Off() {
				if _, _, err := revokeCreds(c, "replaced", "actor_id = ? AND kind IN ('invitation', 'password_reset') AND used_at IS NULL", p.ID); err != nil {
					return nil, err
				}
			}
			link, expires, seq, err := s.issueLink(c, p, "password_reset")
			if err != nil {
				return nil, err
			}
			return &api.PersonResetLinkOut{Person: p.Handle, ResetLink: link, ResetLinkExpiresAt: expires, EventSeq: seq}, nil
		},
	})
}

// lastAnswererOf returns the keys of the workspaces where disabling the
// person would leave a human-only decision kind that some human could
// answer before with none who can (appendix A6).
func lastAnswererOf(c *core.Cmd, actorID string) ([]string, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT w.id, w.key, w.config FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id = ? ORDER BY w.key`, actorID)
	if err != nil {
		return nil, err
	}
	type space struct {
		id       int64
		key, cfg string
	}
	var spaces []space
	for rows.Next() {
		var s space
		if err := rows.Scan(&s.id, &s.key, &s.cfg); err != nil {
			rows.Close()
			return nil, err
		}
		spaces = append(spaces, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, sp := range spaces {
		var cfg workflow.Config
		if err := json.Unmarshal([]byte(sp.cfg), &cfg); err != nil {
			return nil, fmt.Errorf("workspace %s: config: %w", sp.key, err)
		}
		hr, err := c.Q.QueryContext(c.Ctx, `SELECT p.id, p.handle, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.kind = 'human' AND p.disabled_at IS NULL AND m.access <> 'viewer'`, sp.id)
		if err != nil {
			return nil, err
		}
		var before, after []workflow.Answerer
		for hr.Next() {
			var id, handle, raw string
			if err := hr.Scan(&id, &handle, &raw); err != nil {
				hr.Close()
				return nil, err
			}
			var labels []string
			_ = json.Unmarshal([]byte(raw), &labels)
			a := workflow.Answerer{Handle: handle, Labels: labels}
			before = append(before, a)
			if id != actorID {
				after = append(after, a)
			}
		}
		hr.Close()
		if err := hr.Err(); err != nil {
			return nil, err
		}
		if len(workflow.UnanswerableKinds(&cfg, after)) > len(workflow.UnanswerableKinds(&cfg, before)) {
			out = append(out, sp.key)
		}
	}
	return out, nil
}

// lastAdminOf returns the keys of the workspaces where the person is the
// only human admin who is not disabled.
func lastAdminOf(c *core.Cmd, actorID string) []string {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT w.key FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id = ? AND m.access = 'admin' AND NOT EXISTS (
			SELECT 1 FROM membership o JOIN actor p ON p.id = o.actor_id
			WHERE o.workspace_id = m.workspace_id AND o.access = 'admin' AND o.actor_id <> m.actor_id
			AND p.kind = 'human' AND p.disabled_at IS NULL)
		ORDER BY w.key`, actorID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil {
			out = append(out, k)
		}
	}
	return out
}

// prefixed qualifies a column list with a table alias.
func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = alias + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}
