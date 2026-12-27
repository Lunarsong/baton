package proposal

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 0 and 10; ruling R62): the pending proposals a person may approve
// (Approve), beside identity's enrolment requests: those of the workspaces
// it administers that its approval would pass (approvable), an item.update proposal in a workspace where it may change
// items (BAT-65), a ticket.transition proposal there that it may make
// (BAT-42, R246), a doc.save proposal where it may write, and a
// focus.change proposal where it holds the arcs permission at edit
// (R218); and those an agent may approve: a proposal of an operation of
// the approval table in a workspace that a live connection of its,
// holding the row's level (the arcs permission at edit and approve),
// lists (R257), as an arc's approval wait is owed to it. No one is owed
// the document's edit it proposed (R316 D). internal/needs reads these with every source's, so owed.list,
// needs.get, the digest and the board's owed_by_me agree. Owed gives every
// row, whatever after and limit say: internal/needs merges the sources'
// rows, sorts, filters, pages and fits them, and leaves out a proposal
// whose time is up.

// Owed lists the pending proposals actor p may approve here (dir by); a
// proposal is owed to no one (dir to).
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if dir == api.OwedDirTo || p.Kind != "actor" || dir == api.OwedDirMay && !p.Human {
		return out, nil
	}
	now, _ := core.NowOf(ctx)
	for _, ws := range p.Workspaces {
		found, askers, err := approverRows(ctx, q, p.Actor, p.Human, ws, now)
		if err != nil {
			return nil, err
		}
		if !p.Human || guardProposalAsker.Off() {
			if dir == api.OwedDirBy {
				out = append(out, found...)
			}
			continue
		}
		// R406: a proposal is owed by the roles its move names, else by
		// whoever sent it (an agent's responsible person) while they may
		// approve it; anyone else who may is shown it on the quiet line.
		mayOf := map[string]map[string]bool{}
		for _, r := range found {
			a := askers[r.Object]
			owed, why := true, "you"
			switch {
			case a.roles || a.actor == "":
				if a.held != "" {
					why, r.OwedBy = "role", rolePrefix+a.held
				}
			case a.actor == p.Actor:
				if a.agent {
					why = "person"
				}
			default:
				may, ok := mayOf[a.actor]
				if !ok {
					theirs, _, err := approverRows(ctx, q, a.actor, true, ws, now)
					if err != nil {
						return nil, err
					}
					may = map[string]bool{}
					for _, x := range theirs {
						may[x.Object] = true
					}
					mayOf[a.actor] = may
				}
				if may[r.Object] {
					owed = false
					var h string
					if err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", a.actor).Scan(&h); err != nil {
						return nil, err
					}
					r.OwedBy = h
				}
			}
			if owed != (dir == api.OwedDirBy) {
				continue
			}
			if owed {
				r.For = why
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// proposalAsker is who sent a pending proposal, as R406 reads it: the
// proposer if a person, else the responsible person of the connection the
// agent proposed through ("" when none); whether an agent proposed it; and
// whether it is a move that names the roles that may make it, and the
// first of them the actor read for holds.
type proposalAsker struct {
	actor string
	agent bool
	roles bool
	held  string
}

// rolePrefix is how a row names the role it is owed by.
const rolePrefix = "role:"

// guardProposalAsker: R406's rule for proposals.
var guardProposalAsker = guard.Declare("proposal_asker",
	"a pending proposal is owed by every person who may approve it, not by whoever sent it, so it counts on each of their Dashboards")

// approverRows lists ws's pending proposals the actor may approve, as Owed
// once listed them for everyone, with who sent each, by its object.
func approverRows(ctx context.Context, q store.Queryer, actor string, human bool, ws, now int64) ([]api.OwedRow, map[string]proposalAsker, error) {
	askers := map[string]proposalAsker{}
	var access, arcs, labels string
	var operator int64
	err := q.QueryRowContext(ctx, `SELECT m.access, m.arcs, COALESCE(m.role_labels, '[]'), a.operator FROM membership m JOIN actor a ON a.id = m.actor_id
		WHERE m.workspace_id = ? AND m.actor_id = ? AND a.disabled_at IS NULL`, ws, actor).Scan(&access, &arcs, &labels, &operator)
	if store.IsNoRows(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var held []string
	if err := json.Unmarshal([]byte(labels), &held); err != nil {
		return nil, nil, fmt.Errorf("membership role_labels: %w", err)
	}
	items := slices.Contains(itemApprovers, access)
	var agentOps []string
	if human {
		if arcs == core.ArcsEdit {
			agentOps = []string{arcsMove, focusChange}
		}
		// The operator a new workspace's proposal names as admin approves
		// it, whatever their access where it was proposed (namedAdmin);
		// approvable keeps it for them alone.
		if operator == 1 {
			agentOps = append(agentOps, workspaceCreate)
		}
	} else {
		// An agent is owed the approval table's operations that a live
		// connection of its holds the level and the operation's scope for.
		items = false
		for op := range approvalTable {
			rule, ok := Rule(op)
			if !ok {
				continue
			}
			held, err := liveConnectionHolds(ctx, q, actor, ws, now, func(scopes []string) bool {
				return scopeHeld(scopes, rule.AgentApproves) && core.Reaches(&core.Actor{Scopes: scopes}, ws, api.ScopeOf(op))
			})
			if err != nil {
				return nil, nil, err
			}
			if held {
				agentOps = append(agentOps, op)
			}
		}
		slices.Sort(agentOps)
	}
	if !items && len(agentOps) == 0 {
		return nil, nil, nil
	}
	only := ""
	if access != "admin" {
		var ops []string
		if items {
			ops = append(ops, memberApproved...)
		}
		ops = append(ops, agentOps...)
		only = " AND x.operation IN ('" + strings.Join(ops, "', '") + "')"
	} else if !human && !guardCoordInstanceOffer.Off() {
		// An agent holding Admin approves none of the instance's
		// (opensApproval).
		only = " AND x.operation NOT IN ('" + strings.Join(slices.Sorted(maps.Keys(unopened())), "', '") + "')"
	}
	// No one is owed the document's edit it proposed (R316 D).
	var own []string
	for op := range approvalTable {
		if rule, ok := Rule(op); ok && rule.RefuseOwn && !guardOwnProposal.Off() {
			own = append(own, op)
		}
	}
	if len(own) > 0 {
		slices.Sort(own)
		only += " AND (x.proposed_by IS NULL OR x.proposed_by <> ? OR x.operation NOT IN ('" + strings.Join(own, "', '") + "'))"
	}
	args := []any{ws}
	if len(own) > 0 {
		args = append(args, actor)
	}
	rows, err := q.QueryContext(ctx, `SELECT w.key, x.number, x.operation, x.reason, COALESCE(a.handle, ''), x.created_at, x.expires_at,
		x.params, x.body, x.move_from, x.move_roles, x.proposed_by_kind,
		CASE WHEN x.proposed_by_kind = 'human' THEN x.proposed_by ELSE COALESCE(c.responsible_human, '') END
		FROM proposal x JOIN workspace w ON w.id = x.workspace_id LEFT JOIN actor a ON a.id = x.proposed_by
		LEFT JOIN connection c ON c.id = x.proposed_connection_id
		WHERE x.workspace_id = ? AND x.state = 'pending'`+only+` ORDER BY x.number`, args...)
	if err != nil {
		return nil, nil, err
	}
	var found []api.OwedRow
	var numbers []int64
	moves := map[int64]owedMove{}
	for rows.Next() {
		var key, op, reason, by, params, body, from, roles, byKind, asker string
		var n, at, expires int64
		if err := rows.Scan(&key, &n, &op, &reason, &by, &at, &expires, &params, &body, &from, &roles, &byKind, &asker); err != nil {
			rows.Close()
			return nil, nil, err
		}
		found = append(found, api.OwedRow{Section: api.SectionApprove, Kind: "proposal", Workspace: key, Object: fmt.Sprintf("%s-P%d", key, n),
			What: op + ": " + reason, By: by, Operation: op, Reason: reason, Since: at, DueAt: expires, Read: "proposal.get"})
		numbers = append(numbers, n)
		a := proposalAsker{actor: asker, agent: byKind != core.KindHuman, roles: roles != "" && roles != "[]" && roles != "null"}
		if a.roles {
			// The move's own roles, as approvals name theirs (R406).
			var named []string
			if err := json.Unmarshal([]byte(roles), &named); err != nil {
				rows.Close()
				return nil, nil, fmt.Errorf("proposal %s-P%d move_roles: %w", key, n, err)
			}
			if i := slices.IndexFunc(named, func(r string) bool { return slices.Contains(held, r) }); i >= 0 {
				a.held = named[i]
			}
		}
		askers[found[len(found)-1].Object] = a
		if op == "ticket.transition" {
			moves[n] = owedMove{number: n, wsKey: key, reason: reason, params: params, body: body, from: from, roles: roles}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	if human {
		if found, numbers, err = approvable(ctx, q, actor, ws, found, numbers); err != nil {
			return nil, nil, err
		}
	}
	// Each says in words what approving it does, a move with its ticket's
	// title (R244) and a document's edit with its document, read once the
	// rows are closed; approvable has kept a move only for a person who may
	// make it (canApprove's mayMakeMove, R246).
	for i, n := range numbers {
		m, move := moves[n]
		r, err := byNumber(ctx, q, ws, n)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case move:
			if r, err = m.row(ws); err == nil {
				err = m.fill(ctx, q, r, &found[i])
			}
		case r != nil:
			found[i].What, err = whatLine(ctx, q, r)
			found[i].Doc = docOf(r)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return found, askers, nil
}

// approvable keeps those of ws's pending proposals, rows by their numbers,
// that the person may approve on the web, by the rule its approval runs
// (mayApprove, R281): an admin of the proposal's workspace is refused one
// that gives, changes or removes an arcs level of a connection listing a
// workspace it does not administer, or an agent.create unless an
// operator; anyone a move the person may not make (R246). So needs.get's
// Approve rows and counts, the digest and owed_by_me agree with
// may_approve. It returns the rows kept and their numbers.
func approvable(ctx context.Context, q store.Queryer, person string, ws int64, rows []api.OwedRow, numbers []int64) ([]api.OwedRow, []int64, error) {
	var operator int
	if err := q.QueryRowContext(ctx, "SELECT operator FROM actor WHERE id = ?", person).Scan(&operator); err != nil {
		return nil, nil, err
	}
	a := &core.Actor{ID: person, Kind: core.KindHuman, Cred: core.CredWebSession, Operator: operator == 1}
	var out []api.OwedRow
	var kept []int64
	for i, n := range numbers {
		r, err := byNumber(ctx, q, ws, n)
		if err != nil {
			return nil, nil, err
		}
		if r == nil {
			continue
		}
		ok, err := mayApprove(ctx, q, a, r)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			out = append(out, rows[i])
			kept = append(kept, n)
		}
	}
	return out, kept, nil
}
