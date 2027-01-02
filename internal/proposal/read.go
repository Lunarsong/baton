package proposal

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardProposalReadScope = guard.Declare("proposal_read_scope",
	"on the web any member of a proposal's workspace, a viewer included, reads it whole, not only who could approve it")

var guardProposalFit = guard.Declare("proposal_fit",
	"a proposal's row and card are not cut to their budgets (360 bytes; 8 KB), so a long body, diff or reason passes them")

// The budgets of follow-up plan section 5.
const (
	// CardBudget bounds proposal.get without full=true.
	CardBudget = 8 * 1024
	// CardBodyBytes is the most of a body the card shows.
	CardBodyBytes = 6 * 1024
	// CardDiffChanges and DiffValueChars bound a config diff in the card.
	CardDiffChanges = 40
	DiffValueChars  = 200
	// CardChanges bounds a config proposal's changes in the card, and
	// cardLongChanges its bytes for the long ones; WholeChanges is their
	// bytes with full=true, config.validate's page.
	CardChanges     = 40
	cardLongChanges = 2 * 1024
	WholeChanges    = 64 * 1024
	// CardKeptChanges is how many rows of the changes and the diff together
	// the card keeps before its body: a card with none would read as
	// changing nothing.
	CardKeptChanges = 10
	// DefaultLimit and MaxLimit bound a list page's rows.
	DefaultLimit = 20
	MaxLimit     = 200
)

// canApprove reports whether the actor, a human on the web, could approve
// the proposal: an admin of its workspace for a workspace operation; an
// operator for agent.create; the operator it names as admin for
// workspace.create (namedAdmin); for a connection, an admin of every
// workspace it lists (connection.revoke: of the proposal's), or an
// operator, unless it gives, changes or removes an arcs level, which only
// an admin of every workspace it lists approves (arcsChanged; R279's
// A-F4); for item.update, a person who may change the item, an admin or
// member of its workspace (BAT-65); for ticket.transition, an admin or
// member who may make the move, holding a role its edge names (R246), and
// for an arc's move that needs it the arcs permission at edit (BAT-141); for
// focus.change, a person at the arcs permission's edit level, an admin or
// a member at edit (R218).
func canApprove(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if a.Kind != core.KindHuman || a.Cred != core.CredWebSession {
		return false, nil
	}
	admin := func(ws int64) (bool, error) {
		acc, err := accessIn(ctx, q, ws, a.ID)
		return acc == "admin", err
	}
	switch r.Operation {
	case "agent.create":
		return a.Operator, nil
	case workspaceCreate:
		return namedAdmin(ctx, q, a, r)
	case "connection.add":
		d, err := decodeStored(r.Operation, r.Body)
		if err != nil {
			return false, err
		}
		if a.Operator && !arcsChanged(nil, d.connAdd.Scopes) {
			return true, nil
		}
		ids, err := workspaceIDs(ctx, q, d.connAdd.Workspaces)
		if err != nil {
			return false, err
		}
		for _, id := range ids {
			if ok, err := admin(id); err != nil || !ok {
				return false, err
			}
		}
		return len(ids) > 0, nil
	case "connection.update":
		m, err := connectionByID(ctx, q, r.Params["id"])
		if err != nil {
			return false, err
		}
		if m == nil {
			return a.Operator, nil
		}
		if a.Operator {
			d, err := decodeStored(r.Operation, r.Body)
			if err != nil {
				return false, err
			}
			if !arcsChanged(m.Scopes, d.connUpd.Scopes) {
				return true, nil
			}
		}
		for _, id := range m.Workspaces {
			if ok, err := admin(id); err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	case "connection.revoke":
		if a.Operator {
			return true, nil
		}
		return admin(r.WS)
	case "item.update", docSave:
		if refusesOwn(r, a.ID) {
			return false, nil
		}
		acc, err := accessIn(ctx, q, r.WS, a.ID)
		return slices.Contains(itemApprovers, acc), err
	case focusChange, arcsMove:
		return arcsEditor(ctx, q, r.WS, a.ID)
	case "ticket.transition":
		acc, err := accessIn(ctx, q, r.WS, a.ID)
		if err != nil || !slices.Contains(itemApprovers, acc) {
			return false, err
		}
		if ok, err := mayMakeMove(ctx, q, r, a.ID); err != nil || !ok {
			return false, err
		}
		return mayMakeArcMove(ctx, q, r, a.ID)
	}
	return admin(r.WS)
}

// mayApprove reports whether the actor may approve a pending proposal, by
// the rule its approval runs (R281): a person on the web whom canApprove
// passes, identity's arcsAdmin among its rules (arcsChanged), and who is a
// member of the proposal's workspace unless an operator, whose reach an
// operation of the instance takes (Consume); or, for an operation of the
// approval table, an agent at its level that is a member of its workspace
// (agentApproves), never the agent that proposed a document's edit
// (refusesOwn). An operator's reach to read and deny any proposal
// (ActsOnAnyProposal) is not this.
func mayApprove(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if a.Kind == core.KindAgent && !agentReads(a, r) {
		return coordinatorMayApprove(ctx, q, a, r)
	}
	if agentReads(a, r) {
		if !connectionApproves(a, r) {
			return false, nil
		}
		acc, err := accessIn(ctx, q, r.WS, a.ID)
		return acc != "", err
	}
	ok, err := canApprove(ctx, q, a, r)
	if err != nil || !ok || a.Operator {
		return ok, err
	}
	acc, err := accessIn(ctx, q, r.WS, a.ID)
	return acc != "", err
}

// arcsChanged reports whether a connection's scopes going from was to now
// give, change or remove an arcs level: an operator's reach does not
// approve that, only an admin of every workspace the connection lists, as
// identity's arcsAdmin decides when the approval is sent (arcs plan,
// section 4; R279's A-F4).
func arcsChanged(was, now []string) bool {
	held := func(scopes []string) string {
		var out []string
		for _, l := range []string{registry.ArcsPropose.String(), registry.Arcs.String(), registry.ArcsApprove.String()} {
			if slices.Contains(scopes, l) {
				out = append(out, l)
			}
		}
		return strings.Join(out, ",")
	}
	return held(was) != held(now)
}

// arcsEditor reports whether the actor holds the arcs permission at edit
// in the workspace: an admin, or a member whose arcs level is edit.
func arcsEditor(ctx context.Context, q store.Queryer, ws int64, actor string) (bool, error) {
	var access, arcs string
	err := q.QueryRowContext(ctx, "SELECT access, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actor).Scan(&access, &arcs)
	if store.IsNoRows(err) {
		return false, nil
	}
	return access == "admin" || arcs == core.ArcsEdit, err
}

// mayReadAndDeny reports whether the actor, a human on the web, may read
// and deny the proposal: an operator, any proposal in any workspace
// (ruling R88: operators act at instance level); anyone else, only one
// they could approve.
func mayReadAndDeny(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if a.ActsOnAnyProposal() {
		return true, nil
	}
	return canApprove(ctx, q, a, r)
}

// webReads reports whether the actor, a human on the web, reads the
// proposal: one they may read and deny, or their own focus change, in any
// state (R262, R264).
func webReads(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if ownWebFocus(a, r) {
		return true, nil
	}
	return mayReadAndDeny(ctx, q, a, r)
}

// ownWebFocus reports whether the proposal is the focus change that the
// actor, a person on the web, proposed (R262).
func ownWebFocus(a *core.Actor, r *row) bool {
	return a.Kind == core.KindHuman && a.Cred == core.CredWebSession && r.ProposedBy == a.ID && r.Operation == focusChange
}

// sessionReads reports whether the actor of a session, not the web, reads
// the proposal: its own; and for an agent at the level the approval
// table's row asks (arcs_approve), a proposal of that operation in a
// workspace it is a member of, one it may approve (R256, arcs B1-G36).
func sessionReads(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if r.ProposedBy == a.ID {
		return true, nil
	}
	if !agentReads(a, r) {
		return coordinatorReads(ctx, q, a, r)
	}
	access, err := accessIn(ctx, q, r.WS, a.ID)
	return access != "", err
}

// whoCanApprove names who could approve a proposal, for a deny or an
// approval refused. For a connection.add or connection.update it names
// only those of its workspace's admins whom canApprove passes, the
// approval's rule: an admin of every workspace the connection lists, or an
// operator unless it changes an arcs level (R281). It keeps them before
// who_can's cap of five, so admins the approval refuses never crowd out
// one it takes. For a move's, it names holders of a role the edge it was
// made along names (R246, R251), and only those canApprove passes, so an
// arc's move that needs the arcs permission at edit names only people at
// edit (BAT-141).
func whoCanApprove(c *core.Cmd, r *row) problem.WhoCan {
	if r.Operation == "agent.create" {
		return c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
	}
	if r.Operation == workspaceCreate {
		return whoIsNamed(c, r)
	}
	if r.Operation == focusChange {
		return c.WhoCan(core.WhoCanQuery{Workspace: r.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Arcs: core.ArcsEdit})
	}
	wq := core.WhoCanQuery{Workspace: r.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: approverAccess(r.Operation),
		Roles: r.MoveRoles}
	if r.Operation == "connection.add" || r.Operation == "connection.update" || r.Operation == "ticket.transition" {
		wq.Keep = func(h string) bool {
			id, kind, operator, err := actorByHandle(c.Ctx, c.Q, h)
			if err != nil || id == "" {
				return false
			}
			ok, err := canApprove(c.Ctx, c.Q, &core.Actor{ID: id, Kind: kind, Cred: core.CredWebSession, Operator: operator}, r)
			return err == nil && ok
		}
	}
	return c.WhoCan(wq)
}

// itemApprovers are the accesses whose holders may change any item, or
// make a human-only move, and so approve an item.update or a
// ticket.transition proposal: those operations' own Writer access.
var itemApprovers = []string{"admin", "member"}

// memberApproved are the operations a member approves as an admin does:
// a person who may make the change approves its proposal (BAT-65,
// BAT-42), a document's edit by a person with write among them (design
// documents, section 4).
var memberApproved = []string{"item.update", "ticket.transition", docSave}

// agentReads reports whether a is an agent whose session the approval
// table admits to approve the proposal's operation (agentApproves), so it
// reads the proposal.
func agentReads(a *core.Actor, r *row) bool {
	return slices.Contains(agentApprovedOps(a.Scopes), r.Operation) && a.Kind == core.KindAgent
}

// approverAccess is the access a person needs in the proposal's workspace
// to approve a proposal of op.
func approverAccess(op string) []string {
	if slices.Contains(memberApproved, op) {
		return itemApprovers
	}
	return []string{"admin"}
}

// rowOf is a proposal as proposal.list lists it to a, cut to 360 bytes.
func rowOf(ctx context.Context, q store.Queryer, a *core.Actor, r *row, now int64) (api.ProposalRow, error) {
	what, err := whatLine(ctx, q, r)
	if err != nil {
		return api.ProposalRow{}, err
	}
	who, err := handleOf(ctx, q, r.ProposedBy)
	if err != nil {
		return api.ProposalRow{}, err
	}
	out := api.ProposalRow{Key: r.Key(), Operation: r.Operation, What: what, Reason: r.Reason, Proposer: who, State: r.state(now),
		Doc: docOf(r), ProposedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, Version: r.Version}
	if out.Title, err = moveTitle(ctx, q, r); err != nil {
		return api.ProposalRow{}, err
	}
	if out.State == StatePending {
		if out.Stale, err = stale(ctx, q, r); err != nil {
			return api.ProposalRow{}, err
		}
		if out.ProposerGone, err = proposerGone(ctx, q, r, now); err != nil {
			return api.ProposalRow{}, err
		}
		if out.Redacted, err = saysRedacted(r); err != nil {
			return api.ProposalRow{}, err
		}
		if out.ApproverGone, err = approverGone(ctx, q, r); err != nil {
			return api.ProposalRow{}, err
		}
		if out.MayApprove, err = mayApprove(ctx, q, a, r); err != nil {
			return api.ProposalRow{}, err
		}
		lowers, err := lowered(ctx, q, r)
		if err != nil {
			return api.ProposalRow{}, err
		}
		out.LowersFloor = len(lowers) > 0
	}
	fitRow(&out)
	return out, nil
}

// fitRow cuts a row to core.RowBudget: the reason and a move's ticket
// title first, then what approving it does, then the proposer's handle.
func fitRow(r *api.ProposalRow) {
	if guardProposalFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(r) }
	core.Fit(size, core.RowBudget, &r.Truncated,
		func() { core.Cut(&r.Reason, 120) },
		func() { core.Cut(&r.Title, 60) },
		func() { core.Cut(&r.Reason, 40) },
		func() { core.Cut(&r.What, max(0, len(r.What)-(size()-core.RowBudget))) },
		func() { core.Cut(&r.What, 60) },
		func() { core.Cut(&r.Proposer, core.NameBytes) },
	)
}

// listCursor is a page's position, opaque to the caller: how many rows
// earlier pages held, and the query's fingerprint.
type listCursor struct {
	Offset int    `json:"o"`
	Query  string `json:"q"`
}

func (cu listCursor) encode() string {
	b, _ := json.Marshal(cu)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s, print string) (int, error) {
	bad := problem.Validation("cursor", "The cursor is not one this server issued; start again without it.")
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, bad
	}
	var cu listCursor
	if json.Unmarshal(b, &cu) != nil || cu.Offset <= 0 {
		return 0, bad
	}
	if cu.Query != print {
		return 0, problem.Validation("cursor", "The cursor belongs to a query with other filters; send the same filters, or start again without it.")
	}
	return cu.Offset, nil
}

// listProposals is proposal.list: on the web, the proposals the caller
// could approve, and an operator's every one (ruling R88); for a session,
// its actor's own. Soonest expiry first.
func listProposals(ctx context.Context, c *core.ReadCmd, in *api.ProposalListIn) (*api.ProposalListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	state := in.State
	if state == "" {
		state = StatePending
	}
	listed := map[string]any{"who": c.Actor.ID, "workspace": in.Workspace, "state": state}
	if in.Archived {
		listed["archived"] = true
	}
	h := sha256.Sum256(canon.MustMarshal(listed))
	print := hex.EncodeToString(h[:6])
	offset := 0
	if in.Cursor != "" {
		o, err := decodeCursor(in.Cursor, print)
		if err != nil {
			return nil, err
		}
		offset = o
	}
	web := c.Actor.Kind == core.KindHuman && c.Actor.Cred == core.CredWebSession
	out := &api.ProposalListOut{Proposals: []api.ProposalRow{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		query := "SELECT " + rowCols + rowFrom
		var args []any
		var where []string
		switch {
		case !web && c.Actor.Kind == core.KindAgent:
			// An agent reads its own, the table's operations its scopes
			// approve, and as a coordinator the five operations' proposals
			// of a workspace whose proposals power is on (sessionReads
			// keeps each row only where it holds).
			ops := agentApprovedOps(c.Actor.Scopes)
			for _, op := range coordOps {
				if !slices.Contains(ops, op) {
					ops = append(ops, op)
				}
			}
			where = append(where, "(p.proposed_by = ? OR p.operation IN (?"+strings.Repeat(", ?", len(ops)-1)+"))")
			args = append(args, c.Actor.ID)
			for _, op := range ops {
				args = append(args, op)
			}
		case !web:
			where = append(where, "p.proposed_by = ?")
			args = append(args, c.Actor.ID)
		}
		if in.Workspace != "" {
			where = append(where, "w.key = ?")
			args = append(args, in.Workspace)
		}
		// The live workspaces' proposals, or with archived=true an
		// operator's archived ones (R367), as workspace.list lists them.
		live := core.LiveWorkspace("w")
		if in.Archived {
			live = "w.archived_at IS NOT NULL"
			if !c.Actor.ReadsArchived() {
				live = "1 = 0"
			}
		}
		where = append(where, live)
		switch state {
		case StatePending:
			where = append(where, "p.state = ? AND p.expires_at > ?")
			args = append(args, StatePending, c.Now)
		case StateExpired:
			where = append(where, "p.state = ? AND p.expires_at <= ?")
			args = append(args, StatePending, c.Now)
		default:
			where = append(where, "p.state = ?")
			args = append(args, state)
		}
		for i, w := range where {
			if i == 0 {
				query += " WHERE " + w
			} else {
				query += " AND " + w
			}
		}
		query += " ORDER BY p.expires_at, p.workspace_id, p.number"
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		var all []*row
		for rows.Next() {
			r, err := scanRow(rows)
			if err != nil {
				rows.Close()
				return err
			}
			all = append(all, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		var hits []*row
		for _, r := range all {
			if c.Actor.Workspaces != nil && !containsInt(c.Actor.Workspaces, r.WS) {
				continue
			}
			read := sessionReads
			if web {
				read = webReads
			}
			ok, err := read(ctx, q, c.Actor, r)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			hits = append(hits, r)
		}
		out.Total = len(hits)
		if offset > len(hits) {
			offset = len(hits)
		}
		page := hits[offset:]
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		list := make([]api.ProposalRow, 0, len(page))
		for _, r := range page {
			x, err := rowOf(ctx, q, c.Actor, r, c.Now)
			if err != nil {
				return err
			}
			list = append(list, x)
		}
		fill := func(p *api.ProposalListOut, k int) {
			p.Proposals, p.NextCursor = list[:k], ""
			if k < len(list) || more {
				p.NextCursor = listCursor{Offset: offset + k, Query: print}.encode()
			}
		}
		n := core.FitPage(len(list), core.PageBudget, func(k int) int {
			p := *out
			fill(&p, k)
			return core.EncodedLen(&p)
		})
		fill(out, n)
		return nil
	})
	return out, err
}

// getProposal is proposal.get: its card, or whole with full=true. On the
// web, who could approve it reads it, as proposal.list lists it (guard
// proposal_read_scope; finding r-14), and so does an operator, in any
// workspace (ruling R88); a session reads its own actor's, and an agent at
// the arcs permission's edit and approve level the proposals of the
// approval table's operations it may approve (sessionReads). Anyone else gets the 404 of an unknown key.
func getProposal(ctx context.Context, c *core.ReadCmd, in *api.ProposalGetIn) (*api.ProposalGetOut, error) {
	var out *api.ProposalGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		r, err := byKey(ctx, q, c.WS, c.WSKey, in.Key)
		if err != nil {
			return err
		}
		if r == nil {
			return notFound(in.Key)
		}
		if ok, err := reads(ctx, q, c.Actor, r); err != nil {
			return err
		} else if !ok {
			return notFound(in.Key)
		}
		v, err := viewOf(ctx, q, c.Actor, r, c.Now)
		if err != nil {
			return err
		}
		out = &api.ProposalGetOut{Proposal: v}
		if in.Full {
			fitChanges(&out.Proposal, 0, workflow.LongChanges, WholeChanges)
		} else {
			fitCard(out)
		}
		return nil
	})
	return out, err
}

// reads reports whether a reads the proposal, as proposal.get decides: a
// person on the web by webReads, a session by sessionReads.
func reads(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if a.Kind != core.KindHuman || a.Cred != core.CredWebSession {
		return sessionReads(ctx, q, a, r)
	}
	if guardProposalReadScope.Off() {
		return true, nil
	}
	return webReads(ctx, q, a, r)
}

// Readable is proposal.get's rule for a read of a proposal elsewhere
// (doc.approval, R354): nil when a reads the proposal keyed key in the
// workspace and it is open; request_closed, as approving it answers, when
// it is not; and proposal.get's 404 when the key is unknown or a may not
// read it.
func Readable(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, wsKey, key string, now int64) error {
	r, err := byKey(ctx, q, ws, wsKey, key)
	if err != nil {
		return err
	}
	if r == nil {
		return notFound(key)
	}
	if ok, err := reads(ctx, q, a, r); err != nil {
		return err
	} else if !ok {
		return notFound(key)
	}
	if !r.open(now) {
		return closed(r, now)
	}
	return nil
}

// viewOf is a proposal whole, as a reads it.
func viewOf(ctx context.Context, q store.Queryer, a *core.Actor, r *row, now int64) (api.ProposalView, error) {
	what, err := whatLine(ctx, q, r)
	if err != nil {
		return api.ProposalView{}, err
	}
	title, err := moveTitle(ctx, q, r)
	if err != nil {
		return api.ProposalView{}, err
	}
	v := api.ProposalView{Key: r.Key(), Operation: r.Operation, What: what, Title: title, Params: r.Params, Body: rawBody(r.Body),
		BodyHash: r.BodyHash, Reason: r.Reason, State: r.state(now), ExpiresAt: r.ExpiresAt, DenyReason: r.DecideReason,
		ResultSeq: r.ResultSeq, CollectedAt: r.CollectedAt, Version: r.Version}
	if v.Arcs, err = arcsOf(ctx, q, r); err != nil {
		return api.ProposalView{}, err
	}
	if r.State == StateApproved {
		v.DenyReason = ""
	}
	if v.Proposed, err = changedAt(ctx, q, r.WS, r.CreatedSeq); err != nil {
		return api.ProposalView{}, err
	}
	if r.DecidedBy != "" {
		var seq int64
		err := q.QueryRowContext(ctx, `SELECT seq FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' IN (?, ?, ?)
			ORDER BY seq DESC LIMIT 1`, r.WS, r.ID, EventApproved, EventDenied, EventWithdrawn).Scan(&seq)
		if err != nil && !store.IsNoRows(err) {
			return api.ProposalView{}, err
		}
		if seq > 0 {
			ch, err := changedAt(ctx, q, r.WS, seq)
			if err != nil {
				return api.ProposalView{}, err
			}
			v.Decided = &ch
		}
	}
	if v.State == StatePending {
		if v.Stale, err = stale(ctx, q, r); err != nil {
			return api.ProposalView{}, err
		}
		if v.ProposerGone, err = proposerGone(ctx, q, r, now); err != nil {
			return api.ProposalView{}, err
		}
		if v.Redacted, err = saysRedacted(r); err != nil {
			return api.ProposalView{}, err
		}
		if v.ApproverGone, err = approverGone(ctx, q, r); err != nil {
			return api.ProposalView{}, err
		}
		if v.MayApprove, err = mayApprove(ctx, q, a, r); err != nil {
			return api.ProposalView{}, err
		}
	}
	if v.WorkspaceFacts, err = workspaceFacts(ctx, q, a, r, now); err != nil {
		return api.ProposalView{}, err
	}
	if r.Operation == "config.change" {
		if v.Diff, err = configDiff(ctx, q, r); err != nil {
			return api.ProposalView{}, err
		}
		if v.Changes, err = configChanges(ctx, q, r); err != nil {
			return api.ProposalView{}, err
		}
		if v.Lowers, err = lowered(ctx, q, r); err != nil {
			return api.ProposalView{}, err
		}
	}
	return v, nil
}

// changedAt is an event's time, sequence number and actor.
func changedAt(ctx context.Context, q store.Queryer, ws, seq int64) (api.Changed, error) {
	var at int64
	var actor string
	err := q.QueryRowContext(ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", ws, seq).Scan(&at, &actor)
	if err != nil {
		return api.Changed{}, err
	}
	var a api.Actor
	if err := json.Unmarshal([]byte(actor), &a); err != nil {
		return api.Changed{}, fmt.Errorf("event %d actor: %w", seq, err)
	}
	return api.Changed{At: at, Seq: seq, By: a}, nil
}

// fitChanges lists a config proposal's changes as config.validate does
// (workflow.List): at most most of them, 0 for all, in room bytes, long of
// them for the long ones, the rest counted under omitted.
func fitChanges(v *api.ProposalView, most, long, room int) {
	listed, more := workflow.List(v.Changes, most, long, func(c workflow.Change) bool {
		room -= core.EncodedLen(c) + 1
		return room >= 0
	})
	v.Changes = listed
	if more > 0 {
		if v.Omitted == nil {
			v.Omitted = &api.ProposalOmitted{}
		}
		v.Omitted.Changes += more
	}
}

// fitCard cuts a card to CardBudget: never the operation, the proposer,
// what it does or its state. The changes to CardChanges, a long one to what
// differs; the diff to CardDiffChanges changes with values cut to
// DiffValueChars characters; and the body to CardBodyBytes, each counted
// under omitted; then, while over budget, the last of the changes or of the
// diff, whichever takes more, but for CardKeptChanges of them; the body, and
// then those; the reason and the actors' reported names.
func fitCard(out *api.ProposalGetOut) {
	if guardProposalFit.Off() {
		return
	}
	v := &out.Proposal
	omit := func(k string, n int) {
		if n <= 0 {
			return
		}
		if v.Omitted == nil {
			v.Omitted = &api.ProposalOmitted{}
		}
		switch k {
		case "diff_changes":
			v.Omitted.DiffChanges += n
		case "diff_values_cut":
			v.Omitted.DiffValuesCut += n
		case "changes":
			v.Omitted.Changes += n
		case "body_bytes":
			v.Omitted.BodyBytes += n
		}
	}
	all := len(v.Changes)
	if fitChanges(v, CardChanges, cardLongChanges, CardBudget); len(v.Changes) < all {
		v.Truncated = true
	}
	if len(v.Diff) > CardDiffChanges {
		omit("diff_changes", len(v.Diff)-CardDiffChanges)
		v.Diff = v.Diff[:CardDiffChanges]
		v.Truncated = true
	}
	for i := range v.Diff {
		for _, val := range []*any{&v.Diff[i].Before, &v.Diff[i].After} {
			if *val == nil {
				continue
			}
			s := string(canon.MustMarshal(*val))
			if cut, ok := core.CutRunes(s, DiffValueChars); ok {
				*val = cut + core.Ellipsis
				omit("diff_values_cut", 1)
				v.Truncated = true
			}
		}
	}
	if b, ok := v.Body.(json.RawMessage); ok && len(b) > CardBodyBytes {
		omit("body_bytes", len(b))
		v.Body = nil
		v.Truncated = true
	}
	size := func() int { return core.EncodedLen(out) }
	if size() <= CardBudget {
		return
	}
	v.Truncated = true
	drop := func(keep int) {
		for len(v.Diff)+len(v.Changes) > keep && size() > CardBudget {
			if len(v.Changes) > 0 && core.EncodedLen(v.Changes) > core.EncodedLen(v.Diff) {
				v.Changes = v.Changes[:len(v.Changes)-1]
				omit("changes", 1)
				continue
			}
			v.Diff = v.Diff[:len(v.Diff)-1]
			omit("diff_changes", 1)
		}
	}
	drop(CardKeptChanges)
	if size() > CardBudget && v.Body != nil {
		if b, ok := v.Body.(json.RawMessage); ok {
			omit("body_bytes", len(b))
		}
		v.Body = nil
	}
	drop(0)
	if size() > CardBudget {
		core.Cut(&v.Reason, max(0, len(v.Reason)-(size()-CardBudget)))
	}
	if size() > CardBudget {
		core.Cut(&v.Reason, 200)
	}
}
