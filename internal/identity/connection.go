package identity

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"sort"
	"strings"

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
	guardAdminScope       = guard.Declare("admin_scope", "an admin of only some of a connection's or session's workspaces may act on all of them")
	guardAdminRevokeScope = guard.Declare("admin_revoke_scope", "an admin's connection.revoke revokes the whole connection, even workspaces it does not administer")
	guardRevokeCascade    = guard.Declare("revoke_cascade", "revoking a connection leaves its sessions live and its tokens unrevoked")
	guardHostLabelMatch   = guard.Declare("host_label_match", "enrolment accepts any host label")
	guardConfirm          = guard.Declare("confirm_responsible", "anyone may confirm a connection, not only its responsible human")
	guardResponsibleKnown = guard.Declare("responsible_unknown_404", "connection.list?responsible= answers 404 for a handle that names no actor, which tells every handle apart")
	// The slice 2b follow-up (follow-up plan, section 2 and ruling 8).
	guardConnectionUpdate = guard.Declare("connection_update",
		"connection.update changes the connection row's scopes only, so its token keeps the old ones and a session started after has them")
	guardConnectionAtOnce = guard.Declare("connection_update_at_once",
		"a permission added to a connection waits for the agent's next session: its live sessions keep the ones they started with")
	guardConnectionRaise = guard.Declare("connection_update_raise",
		"raising a connection's arcs level, which takes nothing away, ends its live sessions as a removal does")
	guardConnectionNarrow = guard.Declare("connection_update_narrow",
		"connection.update removing a scope leaves the connection's live sessions holding it until they end, up to a day")
	guardWithholdCode = guard.Declare("withhold_code",
		"connection.add approving a proposal shows the approver the enrolment code, which only the proposer should collect")
	guardConnectionHandle = guard.Declare("connection_handle",
		"a connection's path, /v1/agents/{handle}/connections/{id}, answers for any handle, not only its own agent's")
	guardConnectionConfirm = guard.Declare("connection_confirm",
		"connection.add and connection.update give decide, propose or provision that confirm does not list")
	guardEnrollClientVersion = guard.Declare("enroll_client_version",
		"connection.enroll accepts a client below the server's minimum version, and spends its code")
	guardArcsGrantAdmin = guard.Declare("arcs_grant_admin",
		"an operator who is not an admin of every workspace a connection lists gives, changes or removes its arcs permission")
)

// connection is a connection row.
type connection struct {
	ID, AgentID, InstallID, HostLabel, Binding    string
	Workspaces                                    []int64
	Scopes                                        []string
	Responsible                                   string // the responsible human's id
	ExpiresAt, ConfirmedAt, EnrolledAt, RevokedAt sql.NullInt64
	RevokeReason                                  string
	Version                                       int64
}

const connectionCols = `id, agent_id, COALESCE(install_id, ''), host_label, address_binding, workspaces, scopes, responsible_human,
	expires_at, responsible_confirmed_at, enrolled_at, revoked_at, COALESCE(revoke_reason, ''), version`

func scanConnection(row interface{ Scan(...any) error }) (*connection, error) {
	var m connection
	var ws, scopes string
	if err := row.Scan(&m.ID, &m.AgentID, &m.InstallID, &m.HostLabel, &m.Binding, &ws, &scopes, &m.Responsible,
		&m.ExpiresAt, &m.ConfirmedAt, &m.EnrolledAt, &m.RevokedAt, &m.RevokeReason, &m.Version); err != nil {
		return nil, err
	}
	if err := unmarshal(ws, &m.Workspaces); err != nil {
		return nil, fmt.Errorf("connection %s workspaces: %w", m.ID, err)
	}
	if err := unmarshal(scopes, &m.Scopes); err != nil {
		return nil, fmt.Errorf("connection %s scopes: %w", m.ID, err)
	}
	return &m, nil
}

// connectionByID reads a connection; nil when there is none.
func connectionByID(ctx context.Context, q store.Queryer, id string) (*connection, error) {
	m, err := scanConnection(q.QueryRowContext(ctx, "SELECT "+connectionCols+" FROM connection WHERE id = ?", id))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return m, err
}

// connectionAt reads the connection a path names,
// /v1/agents/{handle}/connections/{id}: nil when there is none, or when
// handle is not its agent's, which so reads as an unknown id.
func connectionAt(ctx context.Context, q store.Queryer, handle, id string) (*connection, error) {
	m, err := connectionByID(ctx, q, id)
	if err != nil || m == nil {
		return nil, err
	}
	var h string
	if err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", m.AgentID).Scan(&h); err != nil {
		return nil, err
	}
	if h != handle && !guardConnectionHandle.Off() {
		return nil, nil
	}
	return m, nil
}

// ref is the connection in an acknowledgement.
func (m *connection) ref() api.ConnectionRef { return api.ConnectionRef{ID: m.ID, Version: m.Version} }

// callerScope is what the caller administers.
type callerScope struct {
	operator bool
	admin    map[int64]bool
	ms       []membership
}

func scopeOf(ctx context.Context, q store.Queryer, a *core.Actor) (*callerScope, error) {
	ms, err := membershipsOf(ctx, q, a.ID)
	if err != nil {
		return nil, err
	}
	admin := adminOf(ms)
	// An agent administers a workspace only where it holds Admin and its
	// credential reaches (core.Actor.Admin), whatever its rows say.
	if a.Kind == core.KindAgent {
		maps.DeleteFunc(admin, func(ws int64, _ bool) bool { return !a.HoldsAdmin(ws) })
	}
	return &callerScope{operator: a.Operator, admin: admin, ms: ms}, nil
}

// sees reports whether the caller administers any of the workspaces, or is
// an operator: who may see a connection or session at all.
func (cs *callerScope) sees(ids []int64) bool {
	if cs.operator {
		return true
	}
	for _, id := range ids {
		if cs.admin[id] {
			return true
		}
	}
	return false
}

// covers reports whether the caller administers every one of the
// workspaces, or is an operator: who may act on all of them (A2).
func (cs *callerScope) covers(ids []int64) bool {
	if cs.operator || guardAdminScope.Off() {
		return true
	}
	for _, id := range ids {
		if !cs.admin[id] {
			return false
		}
	}
	return true
}

// mine returns the workspaces among ids the caller administers.
func (cs *callerScope) mine(ids []int64) []int64 {
	var out []int64
	for _, id := range ids {
		if cs.admin[id] {
			out = append(out, id)
		}
	}
	return out
}

// needAll refuses an admin who does not administer every workspace an
// object spans: 403 access_required, naming the operators, recorded in the
// security-event stream.
func (s *svc) needAll(c *core.Cmd, what string, keys []string, fix string) *problem.Problem {
	who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
	p := problem.AccessRequired(fmt.Sprintf("%s spans %s; this needs an admin of every one of them, or an operator.", what, strings.Join(keys, ", ")), who)
	if fix != "" {
		p.Fix = fix
	}
	return s.refuse(c, p)
}

// enrollCommand is the command shown beside a code.
func (s *svc) enrollCommand(code, host string) string {
	return fmt.Sprintf("baton enroll --server %s --code %s --host-label %s", s.publicURL(), code, host)
}

// issueCode issues an enrolment code for a connection, valid 15 minutes.
func (s *svc) issueCode(c *core.Cmd, m *connection) (code string, expires, seq int64, err error) {
	return issueCodeFor(c, m)
}

func issueCodeFor(c *core.Cmd, m *connection) (code string, expires, seq int64, err error) {
	id := newID(clock.CredentialPrefix)
	code, hash := auth.NewCode(id)
	r := cred{ID: id, Kind: "enrolment_code", ActorID: m.AgentID, ConnectionID: m.ID, ExpiresAt: c.Now + auth.CodeLife.Milliseconds(), SecretHash: hash}
	if err := insertCred(c, r); err != nil {
		return "", 0, 0, err
	}
	seq, err = issued(c, r, nil)
	return code, r.ExpiresAt, seq, err
}

// powers are the scopes a person confirms before a connection gains them
// (R95(a)): each one connection.add or connection.update adds must be
// listed in its confirm.
var powers = []string{registry.Decide.String(), registry.Propose.String(), registry.Provision.String(),
	registry.ArcsPropose.String(), registry.Arcs.String(), registry.ArcsApprove.String()}

// arcsLevels are the arcs permission's three levels on a connection, each
// including those before it (arcs plan, ruling 6).
var arcsLevels = []string{registry.ArcsPropose.String(), registry.Arcs.String(), registry.ArcsApprove.String()}

// arcsHeld returns the arcs levels among scopes, in arcsLevels' order.
func arcsHeld(scopes []string) []string {
	var out []string
	for _, l := range arcsLevels {
		if contains(scopes, l) {
			out = append(out, l)
		}
	}
	return out
}

// arcsWithin reports whether sc is an arcs level at or below one that
// scopes holds: the levels are ordered, so a lower one than asked narrows
// (R220).
func arcsWithin(sc string, scopes []string) bool {
	from := false
	for _, l := range arcsLevels {
		from = from || l == sc
		if from && contains(scopes, l) {
			return true
		}
	}
	return false
}

// oneArcsLevel refuses scopes holding more than one arcs level: a
// connection holds at most one (arcs plan, ruling 6).
func oneArcsLevel(scopes []string) *problem.Problem {
	if held := arcsHeld(scopes); len(held) > 1 {
		return problem.Validation("scopes", "The scopes hold "+strings.Join(held, ", ")+
			": a connection holds at most one arcs level, and each includes those before it (arcs_propose, arcs, arcs_approve).")
	}
	return nil
}

// arcsAdmin refuses a change to a connection's arcs level unless the
// caller is an admin of every workspace ws lists: only an admin, who holds
// edit, gives or removes the arcs permission, and an operator's reach is
// not that (arcs plan, section 4; BAT-D40; guard arcs_grant_admin).
func (s *svc) arcsAdmin(c *core.Cmd, cs *callerScope, what string, ws []int64, keys []string, was, now []string) error {
	if strings.Join(arcsHeld(was), ",") == strings.Join(arcsHeld(now), ",") || guardArcsGrantAdmin.Off() {
		return nil
	}
	for _, id := range ws {
		if !cs.admin[id] {
			who := c.WhoCan(core.WhoCanQuery{Workspace: id, Kind: core.KindHuman, Access: []string{"admin"}, Credential: core.CredWebSession})
			return s.refuse(c, problem.AccessRequired(fmt.Sprintf("%s changes the arcs permission in %s; only an admin of every one of them gives or removes it.",
				what, strings.Join(keys, ", ")), who))
		}
	}
	return nil
}

// unconfirmed returns the powers that scopes holds, held does not, and
// confirm does not list, in powers' order.
func unconfirmed(scopes, held, confirm []string) []string {
	if guardConnectionConfirm.Off() {
		return nil
	}
	var out []string
	for _, p := range powers {
		if contains(scopes, p) && !contains(held, p) && !contains(confirm, p) {
			out = append(out, p)
		}
	}
	return out
}

// confirmRefusal is 422 confirmation_required for powers a change adds
// that its confirm does not list, naming them in needed.
func confirmRefusal(what string, needed []string) *problem.Problem {
	word := "it"
	if len(needed) > 1 {
		word = "each"
	}
	p := problem.ConfirmationRequired(fmt.Sprintf("%s %s; list %s in confirm.", what, strings.Join(needed, ", "), word), needed)
	p.Fix = "Show the person what each power in needed allows, then resend with each listed in confirm."
	return p
}

// refuse records a refusal the identity operations make in the
// security-event stream, and returns it.
func (s *svc) refuse(c *core.Cmd, p *problem.Problem) *problem.Problem {
	s.a.RecordRefusal(c.Ctx, p, c.Actor, "", c.Cred.Addr)
	return p
}

type addTarget struct {
	all          map[int64]workspace
	ws           []int64
	unknown      []string
	agent, owner *actorRow
}

// updateTarget is what connection.update's phases share: the connection, the
// scopes it would lose, and its live sessions: under sessions when it loses
// any, which ends them, else under widen, which gain what is added.
type updateTarget struct {
	connection      *connection
	narrowed        []string
	sessions, widen []*session
}

type revokeTarget struct {
	m        *connection
	full     bool
	remove   []int64
	sessions []*session
}

// proposedProblems is a proposed check's result (BAT-131, R364): each of
// the operation's own refusals ps that is not nil, worded as the approval
// that would fail.
func proposedProblems(ps ...*problem.Problem) []*problem.Problem {
	var out []*problem.Problem
	for _, p := range ps {
		if p != nil {
			out = append(out, core.OnApproval(p))
		}
	}
	return out
}

func (s *svc) bindConnection(r *registry.Registry) {
	// A proposal of connection.add or connection.update is refused scopes
	// holding two arcs levels when it is filed (BAT-131, R364). The
	// confirmation of a power stays a person's, at approval.
	core.UseProposedCheck("connection.add", func(_ *core.Cmd, in any) ([]*problem.Problem, error) {
		return proposedProblems(oneArcsLevel(in.(*api.ConnectionAddIn).Body.Scopes)), nil
	})
	core.UseProposedCheck("connection.update", func(_ *core.Cmd, in any) ([]*problem.Problem, error) {
		return proposedProblems(oneArcsLevel(in.(*api.ConnectionUpdateIn).Body.Scopes)), nil
	})
	core.BindWrite(r, "connection.add", core.Write[api.ConnectionAddIn, addTarget, api.ConnectionAddOut]{
		Load: func(c *core.Cmd, in *api.ConnectionAddIn) (*addTarget, error) {
			all, err := workspaces(c.Ctx, c.Q)
			if err != nil {
				return nil, err
			}
			t := &addTarget{all: all}
			t.ws, t.unknown = byKey(all, in.Body.Workspaces)
			if t.agent, err = actorBy(c.Ctx, c.Q, "handle", in.Handle); err != nil {
				return nil, err
			}
			if t.owner, err = actorBy(c.Ctx, c.Q, "handle", in.Body.Responsible); err != nil {
				return nil, err
			}
			return t, nil
		},
		Authorize: func(c *core.Cmd, in *api.ConnectionAddIn, t *addTarget) error {
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return err
			}
			if !cs.covers(t.ws) || (!cs.operator && len(t.unknown) > 0) {
				return s.needAll(c, "The connection", in.Body.Workspaces, "")
			}
			if err := s.arcsAdmin(c, cs, "The connection", t.ws, in.Body.Workspaces, nil, in.Body.Scopes); err != nil {
				return err
			}
			// An archived workspace is refused before the body's rules.
			return refuseArchivedIn(c, t.all, t.ws...)
		},
		Rules: func(c *core.Cmd, in *api.ConnectionAddIn, t *addTarget, v *core.Violations) {
			if p := oneArcsLevel(in.Body.Scopes); p != nil {
				v.Add(p)
				return
			}
			// A rule broken in each of several workspaces is one
			// violation naming those that fit and counting the rest, so
			// that the refusal stays within its envelope at the schema's
			// 50 workspaces (slice 1 ruling R14; finding budgets-01).
			// Only an operator reaches the unknown keys (stage 7 refuses
			// anyone else first), and an operator's workspace.list lists
			// every workspace; the caller is an admin of every named
			// workspace that exists, so member.list lists its members.
			const rest = "workspace.list (GET /v1/workspaces) lists every workspace you can see, and member.list (GET /v1/workspaces/{ws}/members) each one's members and their access."
			var groups []*problem.Problem
			unknown := func(n int) *problem.Problem {
				return groupedRefusal(problem.CodeInvalidReference, "workspaces", t.unknown, n, func(list string, count int) string {
					if count == 1 {
						return "Workspace " + list + " does not exist."
					}
					return fmt.Sprintf("%d of the workspaces named do not exist: %s.", count, list)
				}, "Name existing workspace keys; "+rest)
			}
			var agentBad, ownerBad *problem.Problem
			var agentNot, ownerNot []string
			switch {
			case t.agent == nil:
				agentBad = problem.InvalidReference("No agent is called "+in.Handle+".", "Name an agent; an operator, or an admin of the workspace it is for, creates one with agent.create.")
			case t.agent.Kind != core.KindAgent:
				agentBad = problem.InvalidReference(in.Handle+" is a person; a connection belongs to an agent.", "Name an agent.")
			case t.agent.DisabledAt.Valid:
				agentBad = problem.InvalidReference(in.Handle+" is disabled.", "Enable it first with agent.update.")
			default:
				for _, id := range t.ws {
					if acc := accessIn(c, id, t.agent.ID); acc != "agent" {
						agentNot = append(agentNot, t.all[id].Key)
					}
				}
			}
			switch {
			case t.owner == nil || t.owner.Kind != core.KindHuman || t.owner.DisabledAt.Valid:
				ownerBad = problem.InvalidReference(in.Body.Responsible+" is not a human who can confirm the connection.", "Name a human member as responsible.")
			default:
				for _, id := range t.ws {
					if accessIn(c, id, t.owner.ID) == "" {
						ownerNot = append(ownerNot, t.all[id].Key)
					}
				}
			}
			n := 0
			for _, l := range [][]string{t.unknown, agentNot, ownerNot} {
				if len(l) > 0 {
					n++
				}
			}
			kb := groupKeyBytes(n)
			groups = append(groups, unknown(kb), agentBad)
			groups = append(groups, groupedRefusal(problem.CodeInvalidReference, "handle", agentNot, kb, func(list string, count int) string {
				if count == 1 {
					return fmt.Sprintf("%s is not an agent member of %s.", in.Handle, list)
				}
				return fmt.Sprintf("%s is not an agent member of %d of the workspaces named: %s.", in.Handle, count, list)
			}, "Add it with member.add, access agent, in each first; "+rest), ownerBad)
			groups = append(groups, groupedRefusal(problem.CodeInvalidReference, "responsible", ownerNot, kb, func(list string, count int) string {
				if count == 1 {
					return fmt.Sprintf("%s is not a member of %s.", in.Body.Responsible, list)
				}
				return fmt.Sprintf("%s is not a member of %d of the workspaces named: %s.", in.Body.Responsible, count, list)
			}, "Name a human member of every listed workspace as responsible; "+rest))
			for _, p := range groups {
				v.Add(p)
			}
			if needed := unconfirmed(in.Body.Scopes, nil, in.Body.Confirm); len(needed) > 0 {
				v.Add(s.refuse(c, confirmRefusal("The connection's scopes give", needed)))
			}
			v.Rest(rest)
		},
		Apply: func(c *core.Cmd, in *api.ConnectionAddIn, t *addTarget) (*api.ConnectionAddOut, error) {
			binding := in.Body.AddressBinding
			if binding == "" {
				binding = auth.BindSubnet
			}
			scopes := append([]string(nil), in.Body.Scopes...)
			sort.Strings(scopes)
			m := &connection{ID: newID(clock.ConnectionPrefix), AgentID: t.agent.ID, HostLabel: in.Body.HostLabel, Binding: binding,
				Workspaces: t.ws, Scopes: scopes, Responsible: t.owner.ID, Version: 1}
			if in.Body.ExpiresInDays > 0 {
				m.ExpiresAt = sql.NullInt64{Int64: c.Now + int64(in.Body.ExpiresInDays)*24*3600*1000, Valid: true}
			}
			var expires any
			if m.ExpiresAt.Valid {
				expires = m.ExpiresAt.Int64
			}
			if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO connection (id, agent_id, host_label, address_binding, workspaces, scopes,
				expires_at, responsible_human, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				m.ID, m.AgentID, m.HostLabel, binding, jsonText(m.Workspaces), jsonText(m.Scopes), expires, m.Responsible,
				c.Now, by(c), c.Now, by(c)); err != nil {
				return nil, err
			}
			added, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.added", ObjectType: "connection", ObjectID: m.ID, VersionAfter: 1,
				Payload: map[string]any{"connection": m.ID, "agent": t.agent.ID, "host_label": m.HostLabel, "workspaces": keysOf(t.all, m.Workspaces),
					"scopes": m.Scopes, "address_binding": binding, "responsible": t.owner.ID}})
			if err != nil {
				return nil, err
			}
			// Approving a proposal, the code is withheld from the approver:
			// the proposer collects it once (proposal.collect, IssueCode;
			// follow-up plan, ruling 7).
			if c.Proposal() != nil && !guardWithholdCode.Off() {
				return &api.ConnectionAddOut{Connection: m.ref(), EventSeq: added}, nil
			}
			code, expiresAt, seq, err := s.issueCode(c, m)
			if err != nil {
				return nil, err
			}
			return &api.ConnectionAddOut{Connection: m.ref(), EnrolmentCode: code, EnrollCommand: s.enrollCommand(code, m.HostLabel),
				CodeExpiresAt: expiresAt, EventSeq: seq}, nil
		},
	})

	core.BindRead(r, "connection.list", func(ctx context.Context, c *core.ReadCmd, in *api.ConnectionListIn) (*api.ConnectionListOut, error) {
		out := &api.ConnectionListOut{Connections: []api.ConnectionRow{}}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			*out = api.ConnectionListOut{Connections: []api.ConnectionRow{}}
			return s.listConnections(ctx, q, c.Actor, in, out)
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})

	core.BindRead(r, "connection.get", func(ctx context.Context, c *core.ReadCmd, in *api.ConnectionGetIn) (*api.ConnectionGetOut, error) {
		var out *api.ConnectionGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			m, err := connectionAt(ctx, q, in.Handle, in.ID)
			if err != nil {
				return err
			}
			cs, err := scopeOf(ctx, q, c.Actor)
			if err != nil {
				return err
			}
			// Visible as connection.list shows it: to an operator, to an admin
			// of a workspace it lists, and to its responsible human.
			if m == nil || !cs.sees(m.Workspaces) && m.Responsible != c.Actor.ID && !guardGetScope.Off() {
				return notFound("Connection", in.ID)
			}
			all, err := workspaces(ctx, q)
			if err != nil {
				return err
			}
			v, err := s.connectionView(ctx, q, all, m, cs.sees(m.Workspaces))
			if err != nil {
				return err
			}
			out = &api.ConnectionGetOut{Connection: v}
			return nil
		})
		return out, err
	})

	core.BindWrite(r, "connection.reissue_code", core.Write[api.ConnectionReissueCodeIn, connection, api.ConnectionReissueCodeOut]{
		Load: func(c *core.Cmd, in *api.ConnectionReissueCodeIn) (*connection, error) {
			return s.visibleConnection(c, in.Handle, in.ID)
		},
		Authorize: func(c *core.Cmd, in *api.ConnectionReissueCodeIn, m *connection) error {
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return err
			}
			if !cs.covers(m.Workspaces) {
				all, _ := workspaces(c.Ctx, c.Q)
				return s.needAll(c, "Connection "+clock.ShortID(m.ID), keysOf(all, m.Workspaces), "Ask an operator, or an admin of every workspace it lists.")
			}
			return nil
		},
		Rules: func(c *core.Cmd, in *api.ConnectionReissueCodeIn, m *connection, v *core.Violations) {
			switch {
			case m.RevokedAt.Valid:
				v.Add(problem.Validation("id", "Connection "+m.ID+" is revoked; add a new connection instead."))
			case m.EnrolledAt.Valid:
				v.Add(problem.Validation("id", "Connection "+m.ID+" is already enrolled; a code is issued only before enrolment. Revoke it and add a new connection to enrol again."))
			}
		},
		Apply: func(c *core.Cmd, in *api.ConnectionReissueCodeIn, m *connection) (*api.ConnectionReissueCodeOut, error) {
			if _, _, err := revokeCreds(c, "reissued", "connection_id = ? AND kind = 'enrolment_code'", m.ID); err != nil {
				return nil, err
			}
			code, expires, seq, err := s.issueCode(c, m)
			if err != nil {
				return nil, err
			}
			return &api.ConnectionReissueCodeOut{Connection: m.ref(), EnrolmentCode: code, EnrollCommand: s.enrollCommand(code, m.HostLabel),
				CodeExpiresAt: expires, EventSeq: seq}, nil
		},
	})

	core.BindWrite(r, "connection.confirm", core.Write[api.ConnectionConfirmIn, connection, api.ConnectionConfirmOut]{
		Load: func(c *core.Cmd, in *api.ConnectionConfirmIn) (*connection, error) {
			m, err := connectionAt(c.Ctx, c.Q, in.Handle, in.ID)
			if err != nil {
				return nil, err
			}
			if m == nil {
				return nil, notFound("Connection", in.ID)
			}
			c.SetTarget("connection", m.ID)
			return m, nil
		},
		Authorize: func(c *core.Cmd, in *api.ConnectionConfirmIn, m *connection) error {
			if m.Responsible == c.Actor.ID || guardConfirm.Off() {
				return nil
			}
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return err
			}
			if !cs.sees(m.Workspaces) {
				return notFound("Connection", in.ID)
			}
			hs, err := handles(c.Ctx, c.Q, m.Responsible)
			if err != nil {
				return err
			}
			who := problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Actors: nonEmpty(hs[m.Responsible])}
			return s.refuse(c, problem.AccessRequired(fmt.Sprintf("Only the responsible human, %s, confirms connection %s.", hs[m.Responsible], clock.ShortID(m.ID)), who))
		},
		Version: func(c *core.Cmd, in *api.ConnectionConfirmIn, m *connection) error {
			return c.CheckVersion(in.Body.ExpectedVersion, m.Version, m.ref())
		},
		Apply: func(c *core.Cmd, in *api.ConnectionConfirmIn, m *connection) (*api.ConnectionConfirmOut, error) {
			if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET responsible_confirmed_at = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE id = ?`, c.Now, c.Now, by(c), m.ID); err != nil {
				return nil, err
			}
			m.Version++
			seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.confirmed", ObjectType: "connection", ObjectID: m.ID,
				VersionAfter: m.Version, Payload: map[string]any{"connection": m.ID, "responsible": m.Responsible}})
			if err != nil {
				return nil, err
			}
			return &api.ConnectionConfirmOut{Connection: m.ref(), EventSeq: seq}, nil
		},
	})

	core.BindWrite(r, "connection.revoke", core.Write[api.ConnectionRevokeIn, revokeTarget, api.ConnectionRevokeOut]{
		Load: func(c *core.Cmd, in *api.ConnectionRevokeIn) (*revokeTarget, error) {
			m, err := s.visibleConnection(c, in.Handle, in.ID)
			if err != nil {
				return nil, err
			}
			t := &revokeTarget{m: m}
			if m.RevokedAt.Valid {
				return t, nil // terminal: a repeat returns the revoked state
			}
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return nil, err
			}
			t.full = cs.operator || len(cs.mine(m.Workspaces)) == len(m.Workspaces) || guardAdminRevokeScope.Off()
			if t.full {
				t.remove = m.Workspaces
			} else {
				t.remove = cs.mine(m.Workspaces)
			}
			if t.sessions, err = sessionsWhere(c.Ctx, c.Q, "connection_id = ? AND ended_at IS NULL", m.ID); err != nil {
				return nil, err
			}
			if t.full {
				return t, lockFor(c, t.sessions)
			}
			return t, lockFor(c, nil, t.remove...)
		},
		Apply: func(c *core.Cmd, in *api.ConnectionRevokeIn, t *revokeTarget) (*api.ConnectionRevokeOut, error) {
			if t.m.RevokedAt.Valid {
				return &api.ConnectionRevokeOut{Connection: api.ConnectionRevoked{ID: t.m.ID, Version: t.m.Version, Revoked: true}}, nil
			}
			if t.full {
				return s.revokeConnection(c, t, in.Body.Reason)
			}
			return s.removeWorkspaces(c, t, in.Body.Reason)
		},
	})

	// connection.update (follow-up plan, section 2 and ruling 8): an admin of
	// every workspace the connection lists, on the web, replaces its scopes.
	// The connection row, its live token and, when nothing is taken away, its
	// live sessions' tokens change together, so a scope added holds at once,
	// in the sessions the agent is in (BAT-D123; guard
	// connection_update_at_once). connection.updated's gained lists what each
	// of them gained, for its notice. A session's scopes are a copy of its
	// connection's, never fewer by its own wish: session.start takes none.
	// Removing any scope ends the connection's live sessions in the same
	// command (guard connection_update_narrow; ruling R82d), so a misbehaving
	// agent keeps no scope taken away. An arcs level raised takes nothing
	// away, since each level includes those before it.
	core.BindWrite(r, "connection.update", core.Write[api.ConnectionUpdateIn, updateTarget, api.ConnectionUpdateOut]{
		Load: func(c *core.Cmd, in *api.ConnectionUpdateIn) (*updateTarget, error) {
			m, err := s.visibleConnection(c, in.Handle, in.ID)
			if err != nil {
				return nil, err
			}
			t := &updateTarget{connection: m}
			for _, sc := range m.Scopes {
				if !contains(in.Body.Scopes, sc) && (!arcsWithin(sc, in.Body.Scopes) || guardConnectionRaise.Off()) {
					t.narrowed = append(t.narrowed, sc)
				}
			}
			if m.RevokedAt.Valid || len(t.narrowed) > 0 && guardConnectionNarrow.Off() {
				return t, nil
			}
			live, err := sessionsWhere(c.Ctx, c.Q, "connection_id = ? AND ended_at IS NULL", m.ID)
			if err != nil {
				return nil, err
			}
			if len(t.narrowed) == 0 {
				t.widen = live
				return t, nil
			}
			t.sessions = live
			return t, lockFor(c, t.sessions)
		},
		Authorize: func(c *core.Cmd, in *api.ConnectionUpdateIn, t *updateTarget) error {
			m := t.connection
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return err
			}
			all, _ := workspaces(c.Ctx, c.Q)
			if !cs.covers(m.Workspaces) {
				return s.needAll(c, "Connection "+clock.ShortID(m.ID), keysOf(all, m.Workspaces), "Ask an operator, or an admin of every workspace it lists.")
			}
			return s.arcsAdmin(c, cs, "The change to connection "+clock.ShortID(m.ID), m.Workspaces, keysOf(all, m.Workspaces), m.Scopes, in.Body.Scopes)
		},
		Version: func(c *core.Cmd, in *api.ConnectionUpdateIn, t *updateTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.connection.Version, t.connection.ref())
		},
		Rules: func(c *core.Cmd, in *api.ConnectionUpdateIn, t *updateTarget, v *core.Violations) {
			if t.connection.RevokedAt.Valid {
				v.Add(problem.Validation("id", "Connection "+t.connection.ID+" is revoked; its scopes no longer matter."))
				return
			}
			if p := oneArcsLevel(in.Body.Scopes); p != nil {
				v.Add(p)
				return
			}
			if needed := unconfirmed(in.Body.Scopes, t.connection.Scopes, in.Body.Confirm); len(needed) > 0 {
				v.Add(s.refuse(c, confirmRefusal("The change adds", needed)))
			}
		},
		Apply: func(c *core.Cmd, in *api.ConnectionUpdateIn, t *updateTarget) (*api.ConnectionUpdateOut, error) {
			m := t.connection
			scopes := append([]string(nil), in.Body.Scopes...)
			sort.Strings(scopes)
			was := nonNilList(m.Scopes)
			if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET scopes = ?, version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
				jsonText(scopes), c.Now, by(c), m.ID); err != nil {
				return nil, err
			}
			if !guardConnectionUpdate.Off() {
				if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET scopes = ?, version = version + 1, updated_at = ?, updated_by = ?
					WHERE connection_id = ? AND kind = 'connection_token' AND revoked_at IS NULL`, jsonText(scopes), c.Now, by(c), m.ID); err != nil {
					return nil, err
				}
			}
			m.Version++
			payload := map[string]any{"connection": m.ID, "scopes": scopes, "was": map[string]any{"scopes": was}}
			if len(t.sessions) > 0 {
				payload["sessions_ended"] = len(t.sessions)
			}
			gained, err := widenSessions(c, t.widen, scopes)
			if err != nil {
				return nil, err
			}
			if len(gained) > 0 {
				payload["gained"] = gained
			}
			seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.updated", ObjectType: "connection", ObjectID: m.ID,
				VersionAfter: m.Version, Payload: payload})
			if err != nil {
				return nil, err
			}
			out := &api.ConnectionUpdateOut{Connection: m.ref(), EventSeq: seq}
			if out.SessionsEnded, _, err = endSessions(c, t.sessions, auth.EndScopesNarrowed); err != nil {
				return nil, err
			}
			return out, nil
		},
	})

	core.BindWrite(r, "connection.enroll", core.Write[api.ConnectionEnrollIn, enrollTarget, api.ConnectionEnrollOut]{
		// A pickup is held to where its request came from before the
		// lock, so a mismatch can void the code as bookkeeping (ruling
		// R17), which waits at SQLite's writer gate like any write.
		Prepare: func(p *core.Pre, in *api.ConnectionEnrollIn) (any, error) {
			if p.Actor.Cred != core.CredEnrolmentRequest {
				return nil, nil
			}
			return nil, s.pickupBound(p, in)
		},
		Load: func(c *core.Cmd, _ *api.ConnectionEnrollIn) (*enrollTarget, error) {
			if c.Actor.Cred == core.CredEnrolmentRequest {
				return s.loadPickup(c)
			}
			if c.Actor.Cred != core.CredEnrolmentCode {
				return nil, s.refuse(c, problem.Unauthenticated("connection.enroll takes an enrolment code or an approved enrolment request's code."))
			}
			// A connection enrols once: its code is single use (guard
			// code_single_use covers this check too).
			m, err := connectionByID(c.Ctx, c.Q, c.Actor.ConnectionID)
			if err == nil && (m == nil || m.RevokedAt.Valid || m.EnrolledAt.Valid && auth.SingleUse(c.Actor.Cred)) {
				err = problem.Unauthenticated("The enrolment code's connection is enrolled or revoked; ask an admin for a new connection.")
			}
			if err != nil {
				return nil, err
			}
			return &enrollTarget{m: m}, nil
		},
		Authorize: func(c *core.Cmd, in *api.ConnectionEnrollIn, t *enrollTarget) error {
			// A client below the server's minimum version is refused before
			// its code is spent, as session.start refuses one, so the
			// connection is never enrolled with a token that client cannot
			// keep.
			var min string
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT min_client_version FROM instance WHERE id = 1").Scan(&min); err != nil {
				return err
			}
			if min != "" && versionLess(in.Body.ClientVersion, min) && !guardEnrollClientVersion.Off() {
				return problem.ClientTooOld(min, in.Body.ClientVersion)
			}
			m := t.m
			if in.Body.HostLabel != m.HostLabel && !guardHostLabelMatch.Off() {
				s.a.Enrol.Fail("enrol:"+auth.AddrString(c.Cred.Addr), c.Now)
				hs, _ := handles(c.Ctx, c.Q, m.Responsible)
				return s.refuse(c, problem.ConnectionMismatch(
					fmt.Sprintf("This code is for the connection labelled %s; this one says %s.", m.HostLabel, in.Body.HostLabel),
					fmt.Sprintf("Run baton enroll on the host labelled %s, with --host-label %s; or ask an admin to add this host as a connection.", m.HostLabel, m.HostLabel),
					problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}, Actors: nonEmpty(hs[m.Responsible])}))
			}
			// A live connection of the agent from this install id: this one
			// is no other only when a request extended it (BAT-25). Any
			// other pickup finds this one enrolled already, and is refused
			// here rather than by the index that keeps one live token.
			var extended, other string
			if t.extends() {
				extended = m.ID
			}
			err := c.Q.QueryRowContext(c.Ctx, `SELECT id FROM connection WHERE agent_id = ? AND install_id = ? AND revoked_at IS NULL AND id <> ?`,
				m.AgentID, in.Body.InstallID, extended).Scan(&other)
			switch {
			case err == nil:
				return s.refuse(c, problem.ConnectionMismatch(
					fmt.Sprintf("This configuration directory is already enrolled as connection %s of %s.", clock.ShortID(other), c.Actor.Handle),
					"Enrol each connection from its own configuration directory (baton enroll --config-dir DIR).",
					problem.WhoCan{Kind: core.KindAgent, Credential: c.Actor.Cred, Actors: []string{}}))
			case !store.IsNoRows(err):
				return err
			}
			// A new token for a connection a request extended needs its
			// current token as proof, as the request did (R202), from an
			// address the connection's binding accepts it from (R205).
			if t.extends() && in.Body.Replace && !guardExtensionProof.Off() {
				ok, err := proves(c.Ctx, c.Q, m, in.Body.Proof, c.Cred.Addr, c.Now)
				if err != nil {
					return err
				}
				if !ok {
					return s.refuse(c, unprovedHolder(c.Actor.Handle, m, "a new token for it",
						"Pick it up on the host's own network, from the configuration directory that holds the connection's token, with the same --server (baton enroll --request --replace sends it as proof), or without --replace to keep that token."))
				}
			}
			return nil
		},
		Apply: func(c *core.Cmd, in *api.ConnectionEnrollIn, t *enrollTarget) (*api.ConnectionEnrollOut, error) {
			m := t.m
			if err := markUsed(c, c.Actor.CredentialID); err != nil {
				return nil, err
			}
			if t.extends() {
				return s.pickExtension(c, in, t)
			}
			if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET install_id = ?, enrolled_at = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE id = ?`, in.Body.InstallID, c.Now, c.Now, by(c), m.ID); err != nil {
				return nil, err
			}
			m.Version++
			payload := map[string]any{"connection": m.ID, "install_id": in.Body.InstallID, "host_label": m.HostLabel}
			if t.req != nil {
				payload["request"] = t.req.ID
			}
			if _, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.enrolled", ObjectType: "connection", ObjectID: m.ID,
				VersionAfter: m.Version, Payload: payload}); err != nil {
				return nil, err
			}
			token, hash := auth.NewToken(auth.KindConnection)
			r := cred{ID: newID(clock.CredentialPrefix), Kind: "connection_token", ActorID: m.AgentID, ConnectionID: m.ID,
				Scopes: m.Scopes, Workspaces: m.Workspaces, SecretHash: hash, BoundAddress: auth.AddrString(c.Cred.Addr)}
			if m.ExpiresAt.Valid {
				r.ExpiresAt = m.ExpiresAt.Int64
			}
			if err := insertCred(c, r); err != nil {
				return nil, err
			}
			seq, err := issued(c, r, nil)
			if err != nil {
				return nil, err
			}
			s.a.Touches.Used(c.Actor.CredentialID, auth.Use{At: c.Now, Address: auth.AddrString(c.Cred.Addr), InstallID: in.Body.InstallID})
			if t.req != nil {
				s.a.Polls.Forget(c.Actor.CredentialID)
			}
			all, err := workspaces(c.Ctx, c.Q)
			if err != nil {
				return nil, err
			}
			hs, err := handles(c.Ctx, c.Q, m.AgentID, m.Responsible)
			if err != nil {
				return nil, err
			}
			out := &api.ConnectionEnrollOut{Connection: api.ConnectionEnrolled{ID: m.ID, Agent: hs[m.AgentID], HostLabel: m.HostLabel,
				Workspaces: keysOf(all, m.Workspaces), Responsible: hs[m.Responsible], Version: m.Version}, ConnectionToken: token, EventSeq: seq}
			fitEnrollAnswer(out)
			return out, nil
		},
	})
}

// enrollTarget is what connection.enroll's phases share: the connection, and
// the enrolment request whose code is exchanged, when it is a pickup.
type enrollTarget struct {
	m   *connection
	req *enrolRequest
}

// extends says the pickup is of a request whose approval added to the
// connection its install id already holds (BAT-25).
func (t *enrollTarget) extends() bool {
	return t.req != nil && t.req.Granted != nil && t.req.Granted.Extended && t.m.EnrolledAt.Valid && t.m.InstallID == t.req.InstallID
}

// pickExtension is connection.enroll's Apply for such a request: the
// host keeps the token it holds, and is told the connection was extended;
// with replace, it gets a new token for the same connection, and the old
// one is revoked. connection.enrolled records the pickup.
func (s *svc) pickExtension(c *core.Cmd, in *api.ConnectionEnrollIn, t *enrollTarget) (*api.ConnectionEnrollOut, error) {
	m := t.m
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
		c.Now, by(c), m.ID); err != nil {
		return nil, err
	}
	m.Version++
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.enrolled", ObjectType: "connection", ObjectID: m.ID,
		VersionAfter: m.Version, Payload: map[string]any{"connection": m.ID, "install_id": in.Body.InstallID, "host_label": m.HostLabel,
			"request": t.req.ID, "extended": true, "replaced": in.Body.Replace}})
	if err != nil {
		return nil, err
	}
	out := &api.ConnectionEnrollOut{Extended: true}
	if in.Body.Replace {
		if _, err := endWorkspaceGrants(c, "connection_id", m.ID, grantConnectionReplaced); err != nil {
			return nil, err
		}
		// The old token first: a connection has one live token.
		if _, _, err := revokeCreds(c, "replaced", "connection_id = ? AND kind = 'connection_token'", m.ID); err != nil {
			return nil, err
		}
		token, hash := auth.NewToken(auth.KindConnection)
		r := cred{ID: newID(clock.CredentialPrefix), Kind: "connection_token", ActorID: m.AgentID, ConnectionID: m.ID,
			Scopes: m.Scopes, Workspaces: m.Workspaces, SecretHash: hash, BoundAddress: auth.AddrString(c.Cred.Addr)}
		if m.ExpiresAt.Valid {
			r.ExpiresAt = m.ExpiresAt.Int64
		}
		if err := insertCred(c, r); err != nil {
			return nil, err
		}
		if seq, err = issued(c, r, nil); err != nil {
			return nil, err
		}
		out.ConnectionToken = token
	}
	s.a.Touches.Used(c.Actor.CredentialID, auth.Use{At: c.Now, Address: auth.AddrString(c.Cred.Addr), InstallID: in.Body.InstallID})
	s.a.Polls.Forget(c.Actor.CredentialID)
	all, err := workspaces(c.Ctx, c.Q)
	if err != nil {
		return nil, err
	}
	hs, err := handles(c.Ctx, c.Q, m.AgentID, m.Responsible)
	if err != nil {
		return nil, err
	}
	out.Connection = api.ConnectionEnrolled{ID: m.ID, Agent: hs[m.AgentID], HostLabel: m.HostLabel, Workspaces: keysOf(all, m.Workspaces),
		Responsible: hs[m.Responsible], Version: m.Version}
	out.EventSeq = seq
	fitEnrollAnswer(out)
	return out, nil
}

// loadPickup is connection.enroll's Load for an enrolment request's code:
// the request must be approved (guard request_inert) and within its
// pickup's deadline (guard request_expiry), and its connection not yet
// enrolled nor revoked.
func (s *svc) loadPickup(c *core.Cmd) (*enrollTarget, error) {
	rq, err := requestBy(c.Ctx, c.Q, "credential_id", c.Actor.CredentialID)
	if err != nil {
		return nil, err
	}
	if rq == nil {
		return nil, s.refuse(c, problem.Unauthenticated("The enrolment request's code names no request."))
	}
	switch state := rq.stateAt(c.Now); {
	case state == reqPending && !guardRequestInert.Off():
		p := problem.RequestClosed(fmt.Sprintf("Enrolment request %s is pending: no human has approved it, so there is no connection to enrol yet.",
			clock.ShortID(rq.ID)), reqPending)
		p.Fix = "Poll enrolment.status until it says approved, then exchange the code; baton enroll --request does both."
		return nil, p
	case state == reqDenied, state == reqExpired:
		return nil, problem.RequestClosed(fmt.Sprintf("Enrolment request %s is %s.", clock.ShortID(rq.ID), state), state)
	case state == reqApproved && c.Now >= rq.pickupBy() && !guardRequestExpiry.Off():
		return nil, problem.RequestClosed(fmt.Sprintf("Enrolment request %s was approved, but its connection token was not picked up in time.",
			clock.ShortID(rq.ID)), reqExpired)
	}
	m, err := connectionByID(c.Ctx, c.Q, rq.ConnectionID)
	t := &enrollTarget{m: m, req: rq}
	if err == nil && (m == nil || m.RevokedAt.Valid || m.EnrolledAt.Valid && auth.SingleUse(c.Actor.Cred) && !t.extends()) {
		err = problem.Unauthenticated("The enrolment request's connection is enrolled or revoked; ask again with baton enroll --request.")
	}
	if err != nil {
		return nil, err
	}
	c.SetTarget("connection", m.ID)
	return &enrollTarget{m: m, req: rq}, nil
}

// pickupBound holds a pickup to where its request came from (guard
// pickup_bound): the install id that asked, its host label, and its
// address under the approved binding. It runs before the lock, so that a
// mismatch voids the code at once, as bookkeeping outside the refused
// command (ruling R17), recorded in the security-event stream. What it
// compares never changes once the request is approved; a request not yet
// approved is connection.enroll's Load's to refuse.
func (s *svc) pickupBound(p *core.Pre, in *api.ConnectionEnrollIn) error {
	if guardPickupBound.Off() {
		return nil
	}
	rq, err := requestBy(p.Ctx, p.Q, "credential_id", p.Actor.CredentialID)
	if err != nil || rq == nil || rq.Granted == nil {
		return err
	}
	binding := bindingOr(rq.Granted.AddressBinding)
	// The pickup itself comes from the subnet that asked, whatever binding
	// the connection is given: off frees the connection's token, not the request
	// code (finding r-28).
	if bindingRank[binding] > bindingRank[auth.BindSubnet] && !guardPickupSubnet.Off() {
		binding = auth.BindSubnet
	}
	var detail string
	switch {
	case in.Body.InstallID != rq.InstallID:
		detail = "This configuration directory's install id is not the one that asked to enrol."
	case !auth.SameAddress(binding, rq.ClientAddress, p.Cred.Addr):
		detail = fmt.Sprintf("The request came from another address than this one (binding %s).", binding)
	case in.Body.HostLabel != rq.HostLabel:
		detail = fmt.Sprintf("The request was for the connection labelled %s; this one says %s.", rq.HostLabel, in.Body.HostLabel)
	default:
		return nil
	}
	if err := auth.Bookkeep(p.Ctx, s.d.Store, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE credential SET failed_attempts = ? WHERE id = ?", auth.CodeAttempts, p.Actor.CredentialID)
		return err
	}); err != nil {
		return err
	}
	r := problem.ConnectionMismatch(detail+" The request's code is now void.",
		"Ask again with baton enroll --request from the host itself, and pick the token up from there.",
		problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}, Actors: []string{}})
	s.a.RecordRefusal(p.Ctx, r, p.Actor, "", p.Cred.Addr)
	return r
}

// visibleConnection loads the connection a path names that the caller may
// act on: an operator any, an admin those listing a workspace it
// administers. Any other, and a handle that is not its agent's, is the
// 404 of an unknown id.
func (s *svc) visibleConnection(c *core.Cmd, handle, id string) (*connection, error) {
	m, err := connectionAt(c.Ctx, c.Q, handle, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, notFound("Connection", id)
	}
	cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
	if err != nil {
		return nil, err
	}
	if !cs.sees(m.Workspaces) {
		return nil, notFound("Connection", id)
	}
	c.SetTarget("connection", m.ID)
	return m, nil
}

// revokeConnection revokes a whole connection: its token and any code, its
// sessions ended, and connection.revoked.
func (s *svc) revokeConnection(c *core.Cmd, t *revokeTarget, reason string) (*api.ConnectionRevokeOut, error) {
	m := t.m
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET revoked_at = ?, revoked_by = ?, revoke_reason = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE id = ?`, c.Now, by(c), reason, c.Now, by(c), m.ID); err != nil {
		return nil, err
	}
	m.Version++
	if _, err := endWorkspaceGrants(c, "connection_id", m.ID, grantConnectionRevoked); err != nil {
		return nil, err
	}
	out := &api.ConnectionRevokeOut{Connection: api.ConnectionRevoked{ID: m.ID, Version: m.Version, Revoked: true, WorkspacesRemoved: len(m.Workspaces)}}
	if !guardRevokeCascade.Off() {
		n, _, err := endSessions(c, t.sessions, auth.EndConnectionRevoked)
		if err != nil {
			return nil, err
		}
		out.SessionsEnded = n
		if _, _, err := revokeCreds(c, auth.EndConnectionRevoked, "connection_id = ? AND kind IN ('connection_token', 'enrolment_code')", m.ID); err != nil {
			return nil, err
		}
	}
	all, err := workspaces(c.Ctx, c.Q)
	if err != nil {
		return nil, err
	}
	out.EventSeq, err = c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.revoked", ObjectType: "connection", ObjectID: m.ID,
		VersionAfter: m.Version, Payload: map[string]any{"connection": m.ID, "revoked": true, "reason": reason,
			"workspaces_removed": keysOf(all, m.Workspaces), "sessions_ended": out.SessionsEnded}})
	return out, err
}

// removeWorkspaces is an admin's connection.revoke on a connection that also
// lists workspaces it does not administer (A3): only the admin's
// workspaces leave the connection, its tokens and its sessions' acting roles;
// the connection token and the sessions live on for the rest. A workspace
// grant over it ends: the workspaces its agent made under one would
// otherwise keep the agent making more after the admin sent it away.
func (s *svc) removeWorkspaces(c *core.Cmd, t *revokeTarget, reason string) (*api.ConnectionRevokeOut, error) {
	m := t.m
	drop := map[int64]bool{}
	for _, id := range t.remove {
		drop[id] = true
	}
	keep := func(ids []int64) []int64 {
		out := []int64{}
		for _, id := range ids {
			if !drop[id] {
				out = append(out, id)
			}
		}
		return out
	}
	m.Workspaces = keep(m.Workspaces)
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET workspaces = ?, version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
		jsonText(m.Workspaces), c.Now, by(c), m.ID); err != nil {
		return nil, err
	}
	m.Version++
	if _, err := endWorkspaceGrants(c, "connection_id", m.ID, grantConnectionRevoked); err != nil {
		return nil, err
	}
	rows, err := c.Tx.QueryContext(c.Ctx, "SELECT id, workspaces FROM credential WHERE connection_id = ? AND revoked_at IS NULL", m.ID)
	if err != nil {
		return nil, err
	}
	type credWS struct {
		id string
		ws []int64
	}
	var creds []credWS
	for rows.Next() {
		var cw credWS
		var ws string
		if err := rows.Scan(&cw.id, &ws); err != nil {
			rows.Close()
			return nil, err
		}
		if err := unmarshal(ws, &cw.ws); err != nil {
			rows.Close()
			return nil, err
		}
		creds = append(creds, cw)
	}
	rows.Close()
	for _, cw := range creds {
		if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET workspaces = ?, version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
			jsonText(keep(cw.ws)), c.Now, by(c), cw.id); err != nil {
			return nil, err
		}
	}
	for _, sess := range t.sessions {
		roles := map[int64]string{}
		for id, r := range sess.ActingRoles {
			if !drop[id] {
				roles[id] = r
			}
		}
		if len(roles) == len(sess.ActingRoles) {
			continue
		}
		if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE session SET acting_roles = ?, version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
			rolesText(roles), c.Now, by(c), sess.ID); err != nil {
			return nil, err
		}
	}
	all, err := workspaces(c.Ctx, c.Q)
	if err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.revoked", ObjectType: "connection", ObjectID: m.ID,
		VersionAfter: m.Version, Payload: map[string]any{"connection": m.ID, "revoked": false, "reason": reason,
			"workspaces_removed": keysOf(all, t.remove)}})
	if err != nil {
		return nil, err
	}
	return &api.ConnectionRevokeOut{Connection: api.ConnectionRevoked{ID: m.ID, Version: m.Version, Revoked: false, WorkspacesRemoved: len(t.remove)},
		EventSeq: seq}, nil
}

// listConnections answers connection.list: an operator sees every connection, an
// admin those listing a workspace it administers, and any human those it is
// responsible for. Last use shows only to operators and to admins of a
// workspace the agent shares (A3).
func (s *svc) listConnections(ctx context.Context, q store.Queryer, a *core.Actor, in *api.ConnectionListIn, out *api.ConnectionListOut) error {
	cs, err := scopeOf(ctx, q, a)
	if err != nil {
		return err
	}
	all, err := workspaces(ctx, q)
	if err != nil {
		return err
	}
	var wsFilter int64
	if in.Workspace != "" {
		ids, _ := byKey(all, []string{in.Workspace})
		if len(ids) == 0 || !cs.sees(ids) && !memberOf(cs.ms, ids[0]) {
			return problem.NotFound("Workspace " + in.Workspace)
		}
		wsFilter = ids[0]
	}
	respFilter := ""
	switch in.Responsible {
	case "":
	case "me":
		respFilter = a.ID
	default:
		// A handle that names no actor matches no connection, like one
		// the caller shares nothing with: both answer 200 with no
		// connections, so the filter tells no handle apart (security review).
		p, err := actorBy(ctx, q, "handle", in.Responsible)
		if err != nil {
			return err
		}
		switch {
		case p != nil:
			respFilter = p.ID
		case guardResponsibleKnown.Off():
			return problem.NotFound("Person " + in.Responsible)
		default:
			respFilter = "-" // no actor has this id
		}
	}
	// agent= narrows to one agent's connections (R115a, ruling 4); as with
	// responsible=, a handle that names no agent matches none.
	agentFilter := ""
	if in.Agent != "" {
		p, err := actorBy(ctx, q, "handle", in.Agent)
		if err != nil {
			return err
		}
		agentFilter = "-"
		if p != nil {
			agentFilter = p.ID
		}
	}
	rows, err := q.QueryContext(ctx, "SELECT "+connectionCols+" FROM connection ORDER BY id")
	if err != nil {
		return err
	}
	var ms []*connection
	for rows.Next() {
		m, err := scanConnection(rows)
		if err != nil {
			rows.Close()
			return err
		}
		ms = append(ms, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var list []listed
	for _, m := range ms {
		admin := cs.sees(m.Workspaces)
		if !admin && m.Responsible != a.ID {
			continue
		}
		if respFilter != "" && m.Responsible != respFilter {
			continue
		}
		if agentFilter != "" && m.AgentID != agentFilter {
			continue
		}
		if wsFilter != 0 && !containsID(m.Workspaces, wsFilter) {
			continue
		}
		hs, err := handles(ctx, q, m.AgentID)
		if err != nil {
			return err
		}
		list = append(list, listed{m: m, agent: hs[m.AgentID], admin: admin})
	}
	sort.SliceStable(list, func(i, j int) bool { return connectionBefore(list[i], list[j]) })
	// The page: the connections after the cursor's, up to limit, then at most
	// core.PageBudget bytes (appendix C2; slice 1 ruling R14).
	out.Total = len(list)
	start := 0
	if in.Cursor != "" {
		// A keyset: the cursor names the last row's connection, and the page
		// carries on after its agent, host label and id, whether or not
		// that connection is still listed, so the client is never told less
		// than the truth (slice 1 ruling R14; finding budgets-03).
		// Connections are never deleted, and neither handles nor host labels
		// change.
		var at *connection
		for _, m := range ms {
			if m.ID == in.Cursor {
				at = m
			}
		}
		if at == nil {
			return problem.Validation("cursor", "The cursor is not one connection.list gave.")
		}
		hs, err := handles(ctx, q, at.AgentID)
		if err != nil {
			return err
		}
		key := listed{m: at, agent: hs[at.AgentID]}
		start = len(list)
		for i, l := range list {
			if guardKeysetCursor.Off() {
				if l.m.ID == in.Cursor {
					start = i + 1
					break
				}
				continue
			}
			if connectionBefore(key, l) {
				start = i
				break
			}
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	list = list[start:]
	more := len(list) > limit
	if more {
		list = list[:limit]
	}
	page := make([]api.ConnectionRow, 0, len(list))
	for _, l := range list {
		v, err := s.connectionView(ctx, q, all, l.m, l.admin)
		if err != nil {
			return err
		}
		page = append(page, connectionRow(v))
	}
	fitPage(len(page), func(k int) {
		out.Connections, out.NextCursor = page[:k], ""
		if k < len(page) || more {
			out.NextCursor = page[k-1].ID
		}
	}, func() int { return core.EncodedLen(out) })
	return nil
}

// listed is a connection as connection.list lists it, with its agent's handle,
// by which the list is sorted.
type listed struct {
	m     *connection
	agent string
	admin bool
}

// connectionBefore reports whether x comes before y in connection.list's order:
// by agent, then host label, then id.
func connectionBefore(x, y listed) bool {
	if x.agent != y.agent {
		return x.agent < y.agent
	}
	if x.m.HostLabel != y.m.HostLabel {
		return x.m.HostLabel < y.m.HostLabel
	}
	return x.m.ID < y.m.ID
}

func (s *svc) connectionView(ctx context.Context, q store.Queryer, all map[int64]workspace, m *connection, lastUse bool) (api.ConnectionView, error) {
	hs, err := handles(ctx, q, m.AgentID, m.Responsible)
	if err != nil {
		return api.ConnectionView{}, err
	}
	v := api.ConnectionView{ID: m.ID, Agent: hs[m.AgentID], HostLabel: m.HostLabel, Workspaces: keysOf(all, m.Workspaces), Scopes: m.Scopes,
		AddressBinding: m.Binding, Responsible: hs[m.Responsible], RevokeReason: m.RevokeReason, Version: m.Version}
	if v.Scopes == nil {
		v.Scopes = []string{}
	}
	v.ResponsibleConfirmedAt, v.EnrolledAt, v.ExpiresAt, v.RevokedAt = m.ConfirmedAt.Int64, m.EnrolledAt.Int64, m.ExpiresAt.Int64, m.RevokedAt.Int64
	if !m.EnrolledAt.Valid && !m.RevokedAt.Valid {
		var exp sql.NullInt64
		err := q.QueryRowContext(ctx, `SELECT expires_at FROM credential WHERE connection_id = ? AND kind = 'enrolment_code'
			AND revoked_at IS NULL AND used_at IS NULL`, m.ID).Scan(&exp)
		if err != nil && !store.IsNoRows(err) {
			return v, err
		}
		v.CodeExpiresAt = exp.Int64
	}
	if lastUse {
		var tokenID string
		err := q.QueryRowContext(ctx, `SELECT id FROM credential WHERE connection_id = ? AND kind = 'connection_token' ORDER BY issued_at DESC, id DESC LIMIT 1`,
			m.ID).Scan(&tokenID)
		if err != nil && !store.IsNoRows(err) {
			return v, err
		}
		if tokenID != "" {
			u, ok, err := s.a.Touches.LastUse(ctx, q, tokenID)
			if err != nil {
				return v, err
			}
			if ok {
				v.LastUse = &api.LastUse{At: u.At, Address: u.Address, InstallID: u.InstallID}
			}
		}
	}
	// How many live sessions, and the latest of them, never every one
	// (slice 1 ruling R14): session.list with connection= lists them.
	sessions, err := sessionsWhere(ctx, q, "connection_id = ? AND ended_at IS NULL", m.ID)
	if err != nil {
		return v, err
	}
	v.LiveSessions = len(sessions)
	// The agent's pick-up items in the connection's workspaces (R481):
	// waiting (or taken), and overdue (sent on, or its person told).
	if len(m.Workspaces) > 0 {
		args := []any{m.AgentID}
		for _, id := range m.Workspaces {
			args = append(args, id)
		}
		if err := q.QueryRowContext(ctx, `SELECT COUNT(CASE WHEN state IN ('waiting', 'taken') THEN 1 END),
			COUNT(CASE WHEN state IN ('passed', 'told') THEN 1 END) FROM pickup
			WHERE agent_id = ? AND state <> 'closed' AND workspace_id IN (?`+strings.Repeat(", ?", len(m.Workspaces)-1)+`)`,
			args...).Scan(&v.WaitingPickup, &v.OverduePickup); err != nil {
			return v, err
		}
	}
	var latest *session
	for _, sess := range sessions {
		if latest == nil || sess.StartedAt > latest.StartedAt || sess.StartedAt == latest.StartedAt && sess.ID > latest.ID {
			latest = sess
		}
	}
	if latest != nil {
		sv, err := sessionView(ctx, q, s.a, all, latest)
		if err != nil {
			return v, err
		}
		v.LatestSession = &sv
	}
	return v, nil
}

// accessIn returns an actor's access in a workspace, or "".
func accessIn(c *core.Cmd, ws int64, actorID string) string {
	var acc string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actorID).Scan(&acc); err != nil {
		return ""
	}
	return acc
}

func memberOf(ms []membership, ws int64) bool {
	for _, m := range ms {
		if m.WS == ws {
			return true
		}
	}
	return false
}

func containsID(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func nonEmpty(s ...string) []string {
	out := []string{}
	for _, x := range s {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}
