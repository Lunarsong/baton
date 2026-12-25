package wait

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Who owes a wait (slice 2c plan, section 2 and ruling 29), read where its
// target lives, so the refusals, wait.list, the current-state view, the
// owed lists and the board never disagree:
//
//   - a decision wait, from its decision (the decision package registers
//     it), and a question wait from its question's addressee (the entry
//     package registers it);
//   - a ticket wait, from the target's assignees; while the target has
//     none, the one who asked owes it ("Assign PA-8");
//   - an approval wait, from the config: whoever sent the ticket for
//     approval when an approving edge out of its state names no roles, else
//     the holders of their roles; an arc's, whoever asked for its plan, and
//     the agents that approve arcs;
//   - an actor or a role wait, from its target: that actor, or role:<label>;
//   - an external wait, the one who asked.
//
// The one who asked is stored in owed_by when the wait is added: the adder
// if a person, else the responsible human of the connection the agent
// added it through. A person disabled or no longer a member owes nothing,
// so the wait falls to any human.

var (
	guardOwedFromTarget = guard.Declare("owed_from_target",
		"who owes a ticket wait is not read from its target's assignees, so a refusal, a row and the view name the one who asked")
	guardOwedByHolder = guard.Declare("owed_by_holder",
		"a ticket wait on a held ticket is owed by its assignees, not its holder, so the holder's owed lists and Unblock rows miss it")
	guardApprovalAsker = guard.Declare("approval_asker",
		"an approval wait whose approving edges name no roles is owed by every person, not by whoever sent the ticket for approval, so it counts on every person's Dashboard")
	guardArcApprovalAsker = guard.Declare("arc_approval_asker",
		"an arc's plan or outcome is owed by every person who approves arcs, not by the one who asked for the plan, so it counts on each of their Dashboards")
	guardArcAskerApproves = guard.Declare("arc_asker_approves",
		"an arc's plan or outcome is owed by the one who asked for the plan though they no longer approve arcs, so nobody who may approve it is asked")
	guardArcAskerAgents = guard.Declare("arc_asker_agents",
		"an arc's plan or outcome owed by the one who asked for the plan is no longer owed by the agents that approve arcs")
	guardArcAskerAlone = guard.Declare("arc_asker_alone",
		"an arc's plan or outcome names the one who asked for the plan where no other person approves arcs, so a workspace of one person reads whose it is")
	guardArcApprovalOwed = guard.Declare("arc_approval_owed",
		"an arc's approval wait is owed as its state's name reads in the ticket workflow, not by the arcs approvers, so a person below edit owes it and an agent at edit and approve does not")
)

// The parties a wait is owed by, as stored and as read.
const (
	partyActor    = core.AudienceActor
	partyRole     = core.AudienceRole
	partyAnyHuman = core.AudienceAnyHuman
	// partyArcsApprovers is the arcs permission's approvers (arcs plan,
	// section 3): admins and people at edit, and agents at edit and
	// approve. An approval wait of a state they approve stores it as its
	// owed_by, and who owes it is read from there, whatever its state is
	// named in the ticket workflow.
	partyArcsApprovers = core.AudienceArcsApprovers
)

// member is one member of a workspace, as who owes reads it.
type member struct {
	ID, Handle, Kind, Access string
	Disabled                 bool
	Roles                    []string
	// Arcs is a person's level of the arcs permission; ArcsApprove says
	// an agent has a live connection to the workspace holding
	// arcs_approve.
	Arcs        string
	ArcsApprove bool
	// Acting says Roles is the one role an agent acts in, not all it holds.
	Acting bool
}

// acts reports whether a member can act on a wait: not disabled and not a
// viewer.
func (m *member) acts() bool { return !m.Disabled && m.Access != "viewer" }

// approvesArcs reports whether a member is one of the arcs approvers and
// can act (arcs plan, section 3; R188): an admin or a person at edit, or
// an agent at edit and approve.
func (m *member) approvesArcs() bool {
	if !m.acts() {
		return false
	}
	if m.Kind == core.KindHuman {
		return m.Access == "admin" || m.Arcs == core.ArcsEdit
	}
	return m.ArcsApprove
}

func (m *member) holds(label string) bool {
	for _, r := range m.Roles {
		if r == label {
			return true
		}
	}
	return false
}

// loadMembers lists a workspace's members by handle.
func loadMembers(ctx context.Context, q store.Queryer, ws int64) ([]*member, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.handle, p.kind, m.access, p.disabled_at IS NOT NULL, m.role_labels, m.arcs
		FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? ORDER BY p.handle`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*member
	for rows.Next() {
		m := &member{}
		var labels string
		if err := rows.Scan(&m.ID, &m.Handle, &m.Kind, &m.Access, &m.Disabled, &labels, &m.Arcs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(labels), &m.Roles)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	approve, err := arcsApproveAgents(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	for _, m := range out {
		m.ArcsApprove = m.Kind != core.KindHuman && approve[m.ID]
	}
	return out, nil
}

// arcsApproveAgents names the agents with a live connection to workspace
// ws holding arcs_approve: not revoked, and not expired at the engine's
// time when the context carries it.
func arcsApproveAgents(ctx context.Context, q store.Queryer, ws int64) (map[string]bool, error) {
	now, _ := core.NowOf(ctx)
	rows, err := q.QueryContext(ctx, `SELECT c.agent_id, c.workspaces, c.scopes FROM connection c JOIN membership m ON m.actor_id = c.agent_id
		WHERE m.workspace_id = ? AND c.revoked_at IS NULL AND (c.expires_at IS NULL OR c.expires_at > ?)`, ws, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id, spaces, scopes string
		if err := rows.Scan(&id, &spaces, &scopes); err != nil {
			return nil, err
		}
		var ids []int64
		var held []string
		if json.Unmarshal([]byte(spaces), &ids) != nil || json.Unmarshal([]byte(scopes), &held) != nil {
			continue
		}
		if slices.Contains(ids, ws) && slices.Contains(held, registry.ArcsApprove.String()) {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// arcsApprovers is who owes a wait owed by the arcs approvers: the party,
// at most five members who approve, and only a person while no agent
// among them can act.
func arcsApprovers(mems []*member) Named {
	n := Named{By: OwedBy{Party: partyArcsApprovers, Actors: actorsWhere(mems, (*member).approvesArcs)},
		Parties: []string{partyArcsApprovers}, HumanOnly: true, May: partyArcsApprovers}
	for _, m := range mems {
		if m.Kind != core.KindHuman && m.approvesArcs() {
			n.HumanOnly = false
		}
	}
	return n
}

// actorsWhere names at most five members who can act and pass keep, by
// handle.
func actorsWhere(mems []*member, keep func(*member) bool) []string {
	out := []string{}
	for _, m := range mems {
		if len(out) == core.MaxWhoCan {
			break
		}
		if m.acts() && keep(m) {
			out = append(out, m.Handle)
		}
	}
	return out
}

// anyHuman is the party of a wait any human owes: any human member above
// viewer who is not disabled (P-07).
func anyHuman(mems []*member) OwedBy {
	return OwedBy{Party: partyAnyHuman, Actors: actorsWhere(mems, func(m *member) bool { return m.Kind == core.KindHuman })}
}

// storedParty reads a party a wait's row stores (actor:<id>, role:<label>
// or any_human) as who owes it now: an actor disabled or no longer a
// member falls to any human.
func storedParty(stored string, mems []*member) OwedBy {
	switch {
	case strings.HasPrefix(stored, partyActor):
		id := strings.TrimPrefix(stored, partyActor)
		for _, m := range mems {
			if m.ID == id {
				if m.Disabled {
					break
				}
				return OwedBy{Party: m.Handle, Actors: actorsWhere([]*member{m}, func(*member) bool { return true })}
			}
		}
		return anyHuman(mems)
	case strings.HasPrefix(stored, partyRole):
		label := strings.TrimPrefix(stored, partyRole)
		return OwedBy{Party: stored, Actors: actorsWhere(mems, func(m *member) bool { return m.holds(label) })}
	case stored == partyArcsApprovers:
		return arcsApprovers(mems).By
	}
	return anyHuman(mems)
}

// PartyOf reads a party as people name it (a handle, role:<label> or
// any_human) as who owes a wait: the party, and at most five members now
// able to act for it. The entry package reads a question's addressee so.
func PartyOf(ctx context.Context, q store.Queryer, ws int64, party string) (OwedBy, error) {
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return OwedBy{}, err
	}
	switch {
	case party == partyAnyHuman:
		return anyHuman(mems), nil
	case strings.HasPrefix(party, partyRole):
		return storedParty(party, mems), nil
	}
	by := OwedBy{Party: party, Actors: []string{}}
	for _, m := range mems {
		if m.Handle == party && m.acts() {
			by.Actors = append(by.Actors, m.Handle)
		}
	}
	return by, nil
}

// owingTicket names a ticket wait's target by its key, owed by its live
// claim's holder when it has one (R109g #5), else by its assignees who can
// act on it (members, not disabled, above viewer), the first by handle as
// the party; a target with neither owes nothing here, so the one who asked
// does (resolve).
func owingTicket(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]Named, error) {
	out := map[string]Named{}
	if len(targets) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, t := range targets {
		args = append(args, t)
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, w.key, t.number FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND t.id IN (`+placeholders(len(targets))+")", args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, wsKey string
		var number int64
		if err := rows.Scan(&id, &wsKey, &number); err != nil {
			rows.Close()
			return nil, err
		}
		out[id] = Named{Name: fmt.Sprintf("%s-%d", wsKey, number)}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if guardOwedFromTarget.Off() {
		return out, nil
	}
	held, err := holders(ctx, q, ws, out)
	if err != nil {
		return nil, err
	}
	for id, handle := range held {
		n := out[id]
		n.By = OwedBy{Party: handle, Actors: []string{handle}}
		n.Parties = []string{handle}
		out[id] = n
	}
	as, err := q.QueryContext(ctx, `SELECT a.ticket_id, p.handle, p.disabled_at IS NOT NULL, COALESCE(m.access, 'viewer')
		FROM ticket_assignee a JOIN actor p ON p.id = a.actor_id
		LEFT JOIN membership m ON m.workspace_id = a.workspace_id AND m.actor_id = a.actor_id
		WHERE a.workspace_id = ? AND a.ticket_id IN (`+placeholders(len(targets))+") ORDER BY a.ticket_id, p.handle", args...)
	if err != nil {
		return nil, err
	}
	defer as.Close()
	for as.Next() {
		var id, handle, access string
		var disabled bool
		if err := as.Scan(&id, &handle, &disabled, &access); err != nil {
			return nil, err
		}
		if disabled || access == "viewer" || held[id] != "" {
			continue
		}
		n := out[id]
		if n.By.Party == "" {
			n.By = OwedBy{Party: handle, Actors: []string{}}
		}
		n.Parties = append(n.Parties, handle)
		if len(n.By.Actors) < core.MaxWhoCan {
			n.By.Actors = append(n.By.Actors, handle)
		}
		out[id] = n
	}
	return out, as.Err()
}

// owingApproval names an approval wait by its state, owed as the config's
// approving edges out of it say (ruling 29): any human when one names no
// roles, else the human holders of their roles, the first role as the
// party.
func owingApproval(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]Named, error) {
	cfg, err := loadConfig(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	out := map[string]Named{}
	for _, state := range targets {
		all, roles := cfg.ApprovalOwedBy(state)
		n := Named{Name: state, Label: cfg.StateLabel(state), arc: cfg.ForType(cfg.ArcType()),
			By: approvalParty(cfg, state, mems), Parties: approvalAudience(cfg, state), HumanOnly: true}
		if all || len(roles) == 0 {
			n.May = partyAnyHuman
		}
		out[state] = n
	}
	return out, nil
}

// approvalParty is who owes an approval wait in state.
func approvalParty(cfg *workflow.Config, state string, mems []*member) OwedBy {
	all, roles := cfg.ApprovalOwedBy(state)
	if all || len(roles) == 0 {
		return anyHuman(mems)
	}
	return OwedBy{Party: partyRole + roles[0], Actors: actorsWhere(mems, func(m *member) bool {
		if m.Kind != core.KindHuman {
			return false
		}
		for _, r := range roles {
			if m.holds(r) {
				return true
			}
		}
		return false
	})}
}

// askerParty is who owes an approval that party may may give, whoever
// asked for it: the person stored as actor:<id>, who sent the ticket for
// approval (R406) or asked for an arc's plan (BAT-245), while they may
// approve it themselves; else the whole party.
func askerParty(stored, may string, mems []*member) OwedBy {
	if id, ok := strings.CutPrefix(stored, partyActor); ok {
		for _, m := range mems {
			if m.ID == id && m.Kind == core.KindHuman && (mayGive(may, m) || may == partyArcsApprovers && guardArcAskerApproves.Off()) {
				return OwedBy{Party: m.Handle, Actors: []string{m.Handle}}
			}
		}
	}
	return storedParty(may, mems)
}

// mayGive reports whether m is one of the party that may give an approval,
// whoever owes it (Named.May).
func mayGive(may string, m *member) bool {
	return may != "" && owes(Named{By: OwedBy{Party: may}}, m)
}

// arcAsker is who asked for an arc's plan: the person, or the responsible
// person of the connection an agent asked through, as a wait stores the one
// who asked (askerOf), and the handle of whoever pressed Shape this, theirs
// or an agent's.
type arcAsker struct{ person, handle string }

// arcAskers reads, by approval wait, who asked for the plan of the arc it
// is on: whoever last made Shape this, the arc's move out of its
// workflow's first state to one that closes nothing. A plan sent back and
// sent again keeps the one who asked, as does the outcome at the end. An
// arc nobody asked a plan for is left out. It is read from the arc's
// history, so nothing is stored.
func arcAskers(ctx context.Context, q store.Queryer, ws int64, arcs *workflow.Config, ids []string) (map[string]arcAsker, error) {
	out := map[string]arcAsker{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{core.KindHuman, ticket.EventTransitioned, ws}
	for _, id := range ids {
		args = append(args, id)
	}
	// The type is compared as an expression so that SQLite, which has no
	// statistics, finds an arc's moves by event_object, not by walking the
	// workspace's every move by event_type.
	rows, err := q.QueryContext(ctx, `SELECT w.id, e.payload, COALESCE(a.handle, ''), CASE WHEN e.actor_kind = ? THEN e.actor_id ELSE COALESCE(c.responsible_human, '') END
		FROM wait w JOIN event e ON e.workspace_id = w.workspace_id AND e.object_id = w.ticket_id AND e.type || '' = ?
		LEFT JOIN actor a ON a.id = e.actor_id LEFT JOIN connection c ON c.id = e.actor_connection_id
		WHERE w.workspace_id = ? AND w.id IN (`+placeholders(len(ids))+`) ORDER BY e.seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, payload, person string
		var a arcAsker
		if err := rows.Scan(&id, &payload, &a.handle, &person); err != nil {
			return nil, err
		}
		var p struct{ From, To string }
		if json.Unmarshal([]byte(payload), &p) != nil || p.From != arcs.Workflow.Initial {
			continue
		}
		if to, ok := arcs.StateByName(p.To); ok && to.Category == workflow.CategoryClosed {
			continue // an idea dropped, not shaped
		}
		a.person = partyActor + person
		out[id] = a // the last one read
	}
	return out, rows.Err()
}

// askedOf is n, an arc's approval every arcs approver may give, owed by
// the person who asked for the plan (BAT-245) and, as before, by the
// agents that approve arcs. It stays owed by all of them when nobody asked,
// when the one who asked no longer approves arcs, and where no other person
// does, so a workspace of one person reads as it did.
func (n Named) askedOf(a arcAsker, mems []*member) Named {
	by := askerParty(a.person, n.May, mems)
	if guardArcApprovalAsker.Off() || by.Party == n.May {
		return n
	}
	others := false
	parties := []string{by.Party}
	for _, m := range mems {
		switch {
		case m.Handle == by.Party || !mayGive(n.May, m):
		case m.Kind == core.KindHuman:
			others = true
		case !guardArcAskerAgents.Off():
			parties = append(parties, m.Handle)
			if len(by.Actors) < core.MaxWhoCan {
				by.Actors = append(by.Actors, m.Handle)
			}
		}
	}
	if !others && !guardArcAskerAlone.Off() {
		return n
	}
	n.By, n.Parties, n.AskedBy = by, parties, a.handle
	return n
}

// enteredAsker is who sent the ticket of approval wait id into the state
// it waits in, by the event that moved it there (R406): that person, or
// the responsible person of the connection an agent made the move
// through, as actor:<id>; any_human when there is none.
func enteredAsker(ctx context.Context, q store.Queryer, ws int64, id string) (string, error) {
	var actor, kind, conn string
	err := q.QueryRowContext(ctx, `SELECT e.actor_id, e.actor_kind, e.actor_connection_id FROM wait w
		JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id
		JOIN event e ON e.workspace_id = t.workspace_id AND e.seq = t.state_entered_seq
		WHERE w.workspace_id = ? AND w.id = ?`, ws, id).Scan(&actor, &kind, &conn)
	if store.IsNoRows(err) {
		return partyAnyHuman, nil
	}
	if err != nil {
		return "", err
	}
	return askerOf(ctx, q, actor, kind, conn)
}

// askerOf is the one who asked as a wait stores it: a person as
// actor:<id>; an agent, the responsible person of the connection it acted
// through; any_human when there is none.
func askerOf(ctx context.Context, q store.Queryer, actor, kind, conn string) (string, error) {
	if kind == core.KindHuman {
		return partyActor + actor, nil
	}
	if conn != "" {
		var human string
		err := q.QueryRowContext(ctx, "SELECT responsible_human FROM connection WHERE id = ?", conn).Scan(&human)
		if err == nil && human != "" {
			return partyActor + human, nil
		}
		if err != nil && !store.IsNoRows(err) {
			return "", err
		}
	}
	return partyAnyHuman, nil
}

// approvalAudience is a new approval wait's audience: any_human, or each
// of the roles that owe it.
func approvalAudience(cfg *workflow.Config, state string) []string {
	all, roles := cfg.ApprovalOwedBy(state)
	if all || len(roles) == 0 {
		return []string{partyAnyHuman}
	}
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, partyRole+r)
	}
	return out
}

// owingActor names an actor wait by the actor's handle, owed by that
// actor; an actor disabled or no longer a member owes nothing, so any
// human owes it (storedParty).
func owingActor(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]Named, error) {
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	out := map[string]Named{}
	for _, id := range targets {
		// Only a person gives what a person or any human owes.
		n := Named{Name: id, By: storedParty(partyActor+id, mems)}
		n.HumanOnly = n.By.Party == partyAnyHuman
		for _, m := range mems {
			if m.ID == id {
				n.Name = m.Handle
				if !m.Disabled {
					n.HumanOnly = m.Kind == core.KindHuman
				}
			}
		}
		if n.Name == id {
			// No longer a member: named by the handle its actor row keeps.
			var h string
			if err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h); err == nil {
				n.Name = h
			}
		}
		out[id] = n
	}
	return out, nil
}

// owingRole names a role wait role:<label>, owed by the role's holders.
func owingRole(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]Named, error) {
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	out := map[string]Named{}
	for _, label := range targets {
		agentHolds := false
		for _, m := range mems {
			agentHolds = agentHolds || (m.Kind != core.KindHuman && m.acts() && m.holds(label))
		}
		out[label] = Named{Name: partyRole + label, By: storedParty(partyRole+label, mems), HumanOnly: !agentHolds}
	}
	return out, nil
}

// owingExternal names nothing: an external wait's condition says what it
// waits on, and the one who asked owes it (resolve).
func owingExternal(context.Context, store.Queryer, int64, []string) (map[string]Named, error) {
	return map[string]Named{}, nil
}

// resolve names each wait's target and who owes it now, by its id: from
// its kind's registered Owing, or, where that names no one (an external
// wait, a ticket wait on an unassigned ticket), from the party its row
// stores, the one who asked.
func resolve(ctx context.Context, q store.Queryer, ws int64, list []Wait) (map[string]Named, error) {
	byKind := map[string][]string{}
	for _, w := range list {
		byKind[w.Kind] = append(byKind[w.Kind], w.Target)
	}
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	named := map[string]map[string]Named{}
	for _, k := range kinds {
		fn := owingOf(k)
		if fn == nil {
			continue
		}
		m, err := fn(ctx, q, ws, uniq(byKind[k]))
		if err != nil {
			return nil, err
		}
		named[k] = m
	}
	var mems []*member
	members := func() ([]*member, error) {
		var err error
		if mems == nil {
			mems, err = loadMembers(ctx, q, ws)
		}
		return mems, err
	}
	var approvals, arcs []string
	var arcCfg *workflow.Config
	for _, w := range list {
		if w.Kind == KindApproval {
			approvals = append(approvals, w.ID)
			if w.OwedBy == partyArcsApprovers {
				arcs, arcCfg = append(arcs, w.ID), named[w.Kind][w.Target].arc
			}
		}
	}
	askers, err := arcAskers(ctx, q, ws, arcCfg, arcs)
	if err != nil {
		return nil, err
	}
	shares, err := approvalShares(ctx, q, ws, approvals)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Named, len(list))
	for _, w := range list {
		n, ok := named[w.Kind][w.Target]
		if !ok {
			n = Named{Name: w.Target}
		}
		if w.Kind == KindApproval && w.OwedBy == partyArcsApprovers && !guardArcApprovalOwed.Off() {
			// Owed by the arcs approvers, from its row: its state is the
			// arc workflow's, whatever the ticket workflow's of that name
			// says.
			ms, err := members()
			if err != nil {
				return nil, err
			}
			label := n.arc.StateLabel(w.Target)
			n = arcsApprovers(ms).askedOf(askers[w.ID], ms)
			n.Name, n.Label = w.Target, label
		} else if w.Kind == KindApproval && n.May != "" && !guardApprovalAsker.Off() {
			// R406: owed by whoever sent the ticket for approval, as the
			// wait stores them; a wait opened before it stored them reads
			// them from the event that moved the ticket in.
			ms, err := members()
			if err != nil {
				return nil, err
			}
			stored := w.OwedBy
			if stored == "" {
				if stored, err = enteredAsker(ctx, q, ws, w.ID); err != nil {
					return nil, err
				}
			}
			n.By = askerParty(stored, n.May, ms)
			n.Parties = []string{n.By.Party}
		}
		if n.By.Party == "" && w.Kind != KindDecision && w.Kind != KindQuestion {
			ms, err := members()
			if err != nil {
				return nil, err
			}
			n.By = storedParty(w.OwedBy, ms)
		}
		if n.By.Actors == nil {
			n.By.Actors = []string{}
		}
		if w.Kind == KindApproval && len(shares[w.ID]) > 0 {
			n = withShared(n, shares[w.ID])
		}
		out[w.ID] = n
	}
	return out, nil
}

// partyAudience is a party as an event's audience names it: role:<label>
// and any_human as they are, a handle as actor:<id>.
func partyAudience(ctx context.Context, q store.Queryer, ws int64, party string) ([]string, error) {
	switch {
	case party == "":
		return nil, nil
	case party == partyAnyHuman, strings.HasPrefix(party, partyRole):
		return []string{party}, nil
	}
	var id string
	err := q.QueryRowContext(ctx, `SELECT p.id FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`,
		ws, party).Scan(&id)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []string{partyActor + id}, nil
}

// handleOf names an actor by handle, "" when there is none.
func handleOf(ctx context.Context, q store.Queryer, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	var h string
	err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h)
	if store.IsNoRows(err) {
		return "", nil
	}
	return h, err
}

// loadConfig reads a workspace's config.
func loadConfig(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, fmt.Errorf("workspace %d: %w", ws, err)
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}

// conditionOf decodes an external wait's stored condition, nil for none.
func conditionOf(raw string) *api.WaitCondition {
	if raw == "" {
		return nil
	}
	var c api.WaitCondition
	if json.Unmarshal([]byte(raw), &c) != nil {
		return nil
	}
	return &c
}

func uniq(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// owes reports whether member m owes a wait, by who owes it: one of its
// parties is m's handle, a role m holds, or any_human for a human who can
// act, or arcs_approvers for one of them; or m is among the actors named.
// Owing reads the party named, so a
// role's holder owes its waits whoever holds it. What only a person can
// give (HumanOnly: an approval wait, above all) no agent owes, whatever
// role it holds (ruling 29). The actors named with a role are all who hold
// it, so an agent judged by the role it acts in is not owed by them.
func owes(n Named, m *member) bool {
	if m == nil || !m.acts() || n.HumanOnly && m.Kind != core.KindHuman {
		return false
	}
	if n.May == partyArcsApprovers && !m.approvesArcs() {
		return false // shared with them to approve while they could
	}
	parties := n.Parties
	if len(parties) == 0 {
		parties = []string{n.By.Party}
	}
	for _, p := range parties {
		switch {
		case p == m.Handle:
			return true
		case p == partyAnyHuman:
			if m.Kind == core.KindHuman {
				return true
			}
		case p == partyArcsApprovers:
			if m.approvesArcs() {
				return true
			}
		case strings.HasPrefix(p, partyRole):
			if m.holds(strings.TrimPrefix(p, partyRole)) {
				return true
			}
		}
	}
	return contains(n.By.Actors, m.Handle) && !(m.Acting && strings.HasPrefix(n.By.Party, partyRole))
}

// owedByRole reports whether a wait is owed by the holders of role label.
func owedByRole(n Named, label string) bool {
	parties := n.Parties
	if len(parties) == 0 {
		parties = []string{n.By.Party}
	}
	return contains(parties, partyRole+label)
}

// TicketsOwed lists, of the tickets with an open wait, those with one owed
// by party: me (the viewer), actor:<handle> or role:<label> (ticket.list's
// waiting_on; slice 2c plan, ruling 22). For the viewer, owing reads the
// roles it acts with here: an agent's acting role, a person's labels.
func (source) TicketsOwed(ctx context.Context, q store.Queryer, ws int64, party string, viewer *core.Actor) ([]string, error) {
	open, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.state = 'open' ORDER BY w.ticket_id, w.created_seq", ws)
	if err != nil || len(open) == 0 {
		return nil, err
	}
	named, err := resolve(ctx, q, ws, open)
	if err != nil {
		return nil, err
	}
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	var who *member
	label := ""
	switch {
	case party == "me":
		who = acting(mems, viewer, ws)
	case strings.HasPrefix(party, "actor:"):
		h := strings.TrimPrefix(party, "actor:")
		for _, m := range mems {
			if m.Handle == h {
				who = m
			}
		}
	case strings.HasPrefix(party, partyRole):
		label = strings.TrimPrefix(party, partyRole)
	}
	var out []string
	for _, w := range open {
		n := named[w.ID]
		if (who != nil && owes(n, who)) || (label != "" && owedByRole(n, label)) {
			if len(out) == 0 || out[len(out)-1] != w.TicketID {
				out = append(out, w.TicketID)
			}
		}
	}
	return out, nil
}

// acting is the viewer as a member who owes with the roles it acts with in
// workspace ws: an agent's acting role, a person's labels. It is nil for
// one who is no member.
func acting(mems []*member, viewer *core.Actor, ws int64) *member {
	for _, m := range mems {
		if viewer == nil || m.ID != viewer.ID {
			continue
		}
		x := *m
		if viewer.Kind != core.KindHuman {
			x.Roles, x.Acting = nil, true
			if r := viewer.Roles[ws]; r != "" {
				x.Roles = []string{r}
			}
		}
		return &x
	}
	return nil
}

// asWaits is the open waits named as resolve reads them.
func asWaits(waits []ticket.OpenWait) []Wait {
	list := make([]Wait, len(waits))
	for i, w := range waits {
		list[i] = Wait{ID: w.ID, Kind: w.Kind, Target: w.Target, OwedBy: w.OwedBy}
	}
	return list
}

// Parties gives, by id, the party each open wait named is owed by: an
// effort's plan, for its project's rollup, the person who asked for it.
func Parties(ctx context.Context, q store.Queryer, ws int64, waits []ticket.OpenWait) (map[string]string, error) {
	named, err := resolve(ctx, q, ws, asWaits(waits))
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(named))
	for id, n := range named {
		out[id] = n.By.Party
	}
	return out, nil
}

// Owes reports, by id, which of the open waits named viewer a owes: those
// Owed's dir by lists as its Approve and Unblock rows, less an approval it
// is asked only to weigh in on. An agent owes by the role it acts in, as
// in TicketsOwed. A decision or question wait is its own source's.
func Owes(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, waits []ticket.OpenWait) (map[string]bool, error) {
	named, err := resolve(ctx, q, ws, asWaits(waits))
	if err != nil {
		return nil, err
	}
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	me, out := acting(mems, a, ws), map[string]bool{}
	for _, w := range waits {
		if owes(named[w.ID], me) {
			out[w.ID] = true
		}
	}
	return out, nil
}

// TicketsBlockedOnHuman lists the tickets with an open wait only a person
// can close (blocked_on=human; design 10.1; P-23): an approval wait, a
// decision whose effective authority is human-only, a question to a person
// or any_human, an actor wait on a person, or a role wait whose role no
// agent holds.
func (source) TicketsBlockedOnHuman(ctx context.Context, q store.Queryer, ws int64) ([]string, error) {
	open, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.state = 'open' ORDER BY w.ticket_id, w.created_seq", ws)
	if err != nil || len(open) == 0 {
		return nil, err
	}
	named, err := resolve(ctx, q, ws, open)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, w := range open {
		if named[w.ID].HumanOnly && (len(out) == 0 || out[len(out)-1] != w.TicketID) {
			out = append(out, w.TicketID)
		}
	}
	return out, nil
}
