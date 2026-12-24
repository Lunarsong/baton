package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Review lists needs.get's Review rows for actor a over the workspaces
// named, as at now (R226): the tickets in a review state, one an edge out
// of which requires review_by_other, that wait on a. A ticket waits on a
// when it is assigned to a, or when the review edges out of its state name
// a role a acts in (their allowed_roles; a person's roles are its
// membership's, an agent's its session's). A ticket a wrote or held since
// its work began (workBegan) is not a's to review: a held a claim on it
// then, live or ended at or after then, as review_by_other judges it, or
// made a substantive change then (SubstantiveChanges: the move into its
// state, a summary edit, an evidence or hand-off entry). An agent that
// wrote it still owes it when a review edge out of its state takes a review
// by another session ("session", R305): it reviews through a session that
// held no claim.
//
// A ticket whose review edges name no role, with no assignee but who wrote
// or held it (none at all included), never falls to a person by default
// (R346; fallsTo). Under "session" it waits on the agents that wrote it
// and may still review, which review through a second session; as under
// true once none of them may (R358); and on no one when only a person
// did. Under true it waits on the workspace's reviewers, the agents that
// may submit a review (reviewingAgents), but those that wrote it, and on
// its people only when none is left: each person who acts there, a member
// above viewer, but its writer, owed by any_human (R233).
//
// A row names the ticket, its title as what waits, its state, who moved
// it there, since its entry, and when it goes stale: its last substantive
// change plus the workspace's stale_review_s, the board's stale moment,
// overdue from then. It is owed by role:<label> when it waits on a by a
// role, and its cost is what it blocks: the tickets whose open ticket
// waits are on it.
func Review(ctx context.Context, q store.Queryer, a *core.Actor, workspaces []int64, now int64) ([]api.OwedRow, error) {
	if a == nil || a.ID == "" || a.IsSystem() {
		return nil, nil
	}
	var out []api.OwedRow
	for _, ws := range workspaces {
		rows, _, err := reviewSpace(ctx, q, a, ws, now, true)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

// reviewRoles are the roles the review edges out of each review state of
// cfg name, by state; a state whose edges name none is listed with none.
func reviewRoles(cfg *workflow.Config) map[string][]string {
	out := map[string][]string{}
	for _, s := range cfg.Workflow.States {
		if !reviewGated(cfg, s.Name) {
			continue
		}
		roles := []string{}
		for _, e := range cfg.Workflow.Transitions {
			if e.Guards.ReviewKind() == "" || !slices.Contains(e.From, s.Name) {
				continue
			}
			for _, r := range e.Guards.AllowedRoles {
				if !slices.Contains(roles, r) {
					roles = append(roles, r)
				}
			}
		}
		out[s.Name] = roles
	}
	return out
}

// bySession reports whether a review edge out of state takes a review by
// another session.
func bySession(cfg *workflow.Config, state string) bool {
	for _, e := range cfg.Workflow.Transitions {
		if e.Guards.ReviewKind() == workflow.ReviewBySession && slices.Contains(e.From, state) {
			return true
		}
	}
	return false
}

// inReview is a ticket in a review state, as Review reads it.
type inReview struct {
	id, typ, title, state, by string
	number, entered, change   int64
	assigned                  bool
}

// reviewOf is one of reviewSpace's rows as the readers agents read take
// it (R353): its ticket's id, and whether a wrote or held the ticket, so
// reviews it through a second session.
type reviewOf struct {
	id  string
	own bool
}

// reviewSpace is Review's rows in workspace ws, and beside each its
// reviewOf. A row's cost (blocksLine) is read only with costs: the
// readers agents read show none.
func reviewSpace(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, now int64, costs bool) ([]api.OwedRow, []reviewOf, error) {
	var key, raw string
	if err := q.QueryRowContext(ctx, `SELECT key, config FROM workspace WHERE id = ?`, ws).Scan(&key, &raw); err != nil {
		return nil, nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	// Each ticket reads its review states in its own type's workflow
	// (ForType): the arc type's in the arc workflow (BAT-113).
	states, arcStates := reviewRoles(&cfg), reviewRoles(cfg.ForType(cfg.ArcType()))
	if len(states) == 0 && len(arcStates) == 0 {
		return nil, nil, nil
	}
	held, err := heldRoles(ctx, q, a, ws)
	if err != nil {
		return nil, nil, err
	}
	person, err := actsAsPerson(ctx, q, a, ws)
	if err != nil {
		return nil, nil, err
	}
	// A document is in the design workflow's one state, which is never a
	// review state, whatever state the ticket workflow shares its name
	// (R327): the query leaves the design type out.
	notDoc := cfg.DesignType()
	if guardStatesLeaveDocs.Off() {
		notDoc = ""
	}
	args := []any{a.ID, ws, notDoc}
	for s := range states {
		args = append(args, s)
	}
	for s := range arcStates {
		if _, ok := states[s]; !ok {
			args = append(args, s)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.type, t.number, t.title, t.state, t.state_entered_at, COALESCE(p.handle, ''),
		COALESCE(m.edited_at, 0),
		(SELECT COALESCE(MAX(n.created_at), 0) FROM entry n WHERE n.workspace_id = t.workspace_id AND n.ticket_id = t.id
			AND n.type IN ('evidence', 'handoff')),
		(SELECT COUNT(*) FROM ticket_assignee x WHERE x.workspace_id = t.workspace_id AND x.ticket_id = t.id AND x.actor_id = ?)
		FROM ticket t
		LEFT JOIN event e ON e.workspace_id = t.workspace_id AND e.seq = t.state_entered_seq
		LEFT JOIN actor p ON p.id = e.actor_id
		LEFT JOIN summary m ON m.workspace_id = t.workspace_id AND m.ticket_id = t.id
		WHERE t.workspace_id = ? AND t.type <> ? AND t.state IN (`+placeholders(len(args)-3)+`) ORDER BY t.number`, args...)
	if err != nil {
		return nil, nil, err
	}
	var list []inReview
	for rows.Next() {
		var r inReview
		var edited, entries int64
		var assigned int
		if err := rows.Scan(&r.id, &r.typ, &r.number, &r.title, &r.state, &r.entered, &r.by, &edited, &entries, &assigned); err != nil {
			rows.Close()
			return nil, nil, err
		}
		r.change, r.assigned = max(r.entered, edited, entries), assigned > 0
		list = append(list, r)
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	staleAfter := int64(cfg.TimingSet().StaleReviewS) * 1000
	var out []api.OwedRow
	var of []reviewOf
	able := &ableAgents{}
	who := reviewParty{a: a, held: held, person: person}
	for _, r := range list {
		tcfg, own := &cfg, states
		if r.typ == cfg.ArcType() {
			tcfg, own = cfg.ForType(r.typ), arcStates
		}
		roles, gated := own[r.state]
		if !gated {
			continue
		}
		rv := &reviewed{ws: ws, now: now, cfg: tcfg, id: r.id, state: r.state, roles: roles, able: able}
		who.assigned = r.assigned
		owes, owedBy, err := rv.waitsOn(ctx, q, who)
		if err != nil {
			return nil, nil, err
		}
		if !owes {
			continue
		}
		var cost string
		if costs {
			if cost, err = blocksLine(ctx, q, ws, key, r.id); err != nil {
				return nil, nil, err
			}
		}
		due := r.change + staleAfter
		out = append(out, api.OwedRow{Section: api.SectionReview, Kind: "review", Workspace: key,
			Ticket: fmt.Sprintf("%s-%d", key, r.number), What: r.title, State: r.state, By: r.by, OwedBy: owedBy, Cost: cost,
			Since: r.entered, DueAt: due, Overdue: due <= now, Read: "ticket.get"})
		of = append(of, reviewOf{id: r.id, own: rv.wrote[a.ID]})
	}
	return out, of, nil
}

// ableAgents is reviewingAgents of one workspace, read once, when first
// needed.
type ableAgents struct{ ids map[string]bool }

func (l *ableAgents) read(ctx context.Context, q store.Queryer, ws, now int64) (map[string]bool, error) {
	var err error
	if l.ids == nil {
		l.ids, err = reviewingAgents(ctx, q, ws, now)
	}
	return l.ids, err
}

// reviewParty is one a review may wait on: the roles it holds or acts in,
// whether it acts as a person there (actsAsPerson), and whether it is
// assigned to the ticket.
type reviewParty struct {
	a                *core.Actor
	held             []string
	person, assigned bool
}

// reviewed is a ticket in a review state, as waitsOn judges it: cfg is its
// type's workflow and roles are its state's (reviewRoles). wrote, other
// and agent are read once, when first needed.
type reviewed struct {
	ws, now      int64
	cfg          *workflow.Config
	id, state    string
	roles        []string
	able         *ableAgents
	wrote        map[string]bool
	other, agent *bool
}

// waitsOn says whether the ticket's review waits on p, by the rules Review
// states, and whom its row names as owing it: role:<label>, any_human, or
// "" for an assignee or an agent the fallback picks. needs.get's review
// section and the wake of a move into review (addressReview) both ask it,
// so they name the same parties.
func (r *reviewed) waitsOn(ctx context.Context, q store.Queryer, p reviewParty) (owes bool, owedBy string, err error) {
	agent := p.a.Kind == core.KindAgent
	// An agent assignee that can't submit a review is not asked to
	// (BAT-151, as R358 leaves it out of the fallback): the row goes
	// where it would go without it.
	assigned := p.assigned
	if assigned && agent && !guardReviewAssigneeAble.Off() {
		able, err := r.able.read(ctx, q, r.ws, r.now)
		if err != nil {
			return false, "", err
		}
		assigned = able[p.a.ID]
	}
	fallback := false
	if !assigned {
		switch i := slices.IndexFunc(r.roles, func(role string) bool { return slices.Contains(p.held, role) }); {
		case len(r.roles) == 0:
			fallback = true
		case i < 0:
			return false, "", nil
		default:
			// An agent that holds the role but can't submit a review
			// is not asked to, as an assignee is not (BAT-159).
			if agent && !guardReviewRoleAble.Off() {
				able, err := r.able.read(ctx, q, r.ws, r.now)
				if err != nil || !able[p.a.ID] {
					return false, "", err
				}
			}
			owedBy = core.AudienceRole + r.roles[i]
		}
	}
	if r.wrote == nil {
		if r.wrote, err = writers(ctx, q, r.ws, r.cfg, r.id); err != nil {
			return false, "", err
		}
	}
	session := bySession(r.cfg, r.state)
	if r.wrote[p.a.ID] && (!agent || !session) {
		return false, "", nil
	}
	if !fallback {
		return true, owedBy, nil
	}
	able, err := r.able.read(ctx, q, r.ws, r.now)
	if err != nil {
		return false, "", err
	}
	if r.other == nil {
		other, err := assignedBeyond(ctx, q, r.ws, r.id, r.wrote, able)
		if err != nil {
			return false, "", err
		}
		r.other = &other
	}
	if *r.other {
		return false, "", nil
	}
	if r.agent == nil {
		byAgent := false
		if session {
			if byAgent, err = agentWrote(ctx, q, r.wrote, able); err != nil {
				return false, "", err
			}
		}
		r.agent = &byAgent
	}
	owes, people := fallsTo(p.a, p.person, session, *r.agent, r.wrote, able)
	if owes && people && !guardReviewAnyHuman.Off() {
		owedBy = api.PartyAnyHuman
	}
	return owes, owedBy, nil
}

// writers lists, by actor id, who wrote or held the ticket since its work
// began: held a claim on it then, live or ended at or after then, or moved
// it straight into review, as review_by_other judges it, or made a
// substantive change on it then.
func writers(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID string) (map[string]bool, error) {
	return writersUntil(ctx, q, ws, cfg, ticketID, math.MaxInt64)
}

// writersUntil is writers counting only the claims taken, and the changes
// made, at or before until.
func writersUntil(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID string, until int64) (map[string]bool, error) {
	began, err := workBegan(ctx, q, ws, cfg, ticketID)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT actor_id FROM claim WHERE workspace_id = ? AND ticket_id = ?
		AND (ended_at IS NULL OR ended_at >= ?) AND taken_at <= ?`, ws, ticketID, began.at, until)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	if began.actor != "" {
		out[began.actor] = true
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		out[id] = true
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	changes, err := SubstantiveChanges(ctx, q, ws, ticketID, began.at-1)
	if err != nil {
		return nil, err
	}
	for _, c := range changes {
		if c.At <= until {
			out[c.By] = true
		}
	}
	return out, nil
}

// guardReviewPeople is Review's last fallback, to the workspace's people,
// when no agent is left that may review (R346).
var guardReviewPeople = guard.Declare("review_people",
	"Review never falls back to the workspace's people: under true, a ticket in review whose review edges name no role, with no assignee but its writer and no agent left that may review, waits on nobody")

// guardReviewPeopleDefault is R346's rule that a review never falls to a
// person by default.
var guardReviewPeopleDefault = guard.Declare("review_people_default",
	"Review falls to the workspace's people by default: a ticket in review whose review edges name no role, with no assignee but its writer, waits on every person who acts there and on no agent")

// guardReviewAgents is the fallback to the agents that may review, under
// true (R346).
var guardReviewAgents = guard.Declare("review_agents",
	"Review never falls to the agents that may review: under true, a ticket in review whose review edges name no role, with no assignee but its writer, waits on the workspace's people")

// guardReviewSessionWriter is the fallback to the agents that wrote the
// ticket, under "session" (R346).
var guardReviewSessionWriter = guard.Declare("review_session_writer",
	"Review never falls to the agent that did the work: under \"session\", a ticket in review whose review edges name no role, with no assignee but its writer, waits on nobody")

// guardReviewSessionGone is the fallback under "session" once no agent
// that wrote the ticket may review (R358).
var guardReviewSessionGone = guard.Declare("review_session_gone",
	"Review under \"session\" waits on the agents that wrote the ticket even when none of them may review (disabled, gone from the workspace, or with no live connection that holds write), so it waits on nobody")

// fallsTo reports whether a ticket in review whose review edges name no
// role, with no assignee but who wrote it, waits on a (R346), and whether
// it waits on the workspace's people. Under "session" it waits on the
// agents that wrote it and are reviewers, which review through a second
// session; when an agent wrote it (agentWrote) but none of its writers is
// a reviewer any more, it waits as under true (R358); when only a person
// wrote it, on no one. Under true it waits on reviewers, the agents that
// may submit a review, but those that wrote it, and on the people
// (person: a acts as one there) only when none is left. a is not a person
// that wrote it.
func fallsTo(a *core.Actor, person, session, agentWrote bool, wrote, reviewers map[string]bool) (owes, people bool) {
	if guardReviewPeopleDefault.Off() {
		return person, true
	}
	agent := a.Kind == core.KindAgent
	if session && guardReviewSessionGone.Off() {
		return agent && wrote[a.ID] && !guardReviewSessionWriter.Off(), false
	}
	if session {
		able := false
		for id := range wrote {
			able = able || reviewers[id]
		}
		if able || !agentWrote {
			return agent && wrote[a.ID] && reviewers[a.ID] && !guardReviewSessionWriter.Off(), false
		}
	}
	left := false
	for id := range reviewers {
		if !wrote[id] && !guardReviewAgents.Off() {
			left = true
			break
		}
	}
	if agent {
		return left && reviewers[a.ID] && !wrote[a.ID], false
	}
	return person && !left, true
}

// reviewingAgents names the agents that may submit a review in workspace
// ws (R346): a member above viewer, not disabled, with a live connection
// that lists ws and holds write, review.submit's scope; live is not
// revoked and not expired at now.
func reviewingAgents(ctx context.Context, q store.Queryer, ws int64, now int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.agent_id, c.workspaces, c.scopes FROM connection c
		JOIN membership m ON m.actor_id = c.agent_id AND m.workspace_id = ?
		JOIN actor p ON p.id = c.agent_id
		WHERE m.access <> 'viewer' AND p.disabled_at IS NULL AND c.revoked_at IS NULL AND (c.expires_at IS NULL OR c.expires_at > ?)`, ws, now)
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
		if slices.Contains(ids, ws) && slices.Contains(held, registry.Write.String()) {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// agentWrote reports whether an agent wrote the ticket, of wrote, its
// writers: at once when one of them is a reviewer, which is an agent, and
// otherwise from their kinds.
func agentWrote(ctx context.Context, q store.Queryer, wrote, reviewers map[string]bool) (bool, error) {
	ids := make([]any, 0, len(wrote))
	for id := range wrote {
		if reviewers[id] {
			return true, nil
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return false, nil
	}
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM actor WHERE kind = 'agent' AND id IN (`+placeholders(len(ids))+`)`, ids...).Scan(&n)
	return n > 0, err
}

// guardReviewAnyHuman is the fallback row's owed_by, any_human (R233).
var guardReviewAnyHuman = guard.Declare("review_any_human",
	"Review's fallback row owes nobody by name: its owed_by is empty, as a row assigned to the viewer is, so the web cannot tell them apart")

// actsAsPerson reports whether a is a person who acts in workspace ws, as
// an approval any person owes counts one: a member above viewer, not
// disabled. An agent never is.
func actsAsPerson(ctx context.Context, q store.Queryer, a *core.Actor, ws int64) (bool, error) {
	if a.Kind != core.KindHuman || guardReviewPeople.Off() {
		return false, nil
	}
	var access string
	err := q.QueryRowContext(ctx, `SELECT m.access FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND m.actor_id = ? AND p.disabled_at IS NULL`, ws, a.ID).Scan(&access)
	if store.IsNoRows(err) {
		return false, nil
	}
	return err == nil && access != "viewer", err
}

// assignedBeyond reports whether the ticket has an assignee outside wrote:
// one asked to review it, in place of the fallback (fallsTo). An agent
// assignee that can't submit a review, not among reviewers, is not asked
// (BAT-151).
func assignedBeyond(ctx context.Context, q store.Queryer, ws int64, ticketID string, wrote, reviewers map[string]bool) (bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT x.actor_id, p.kind FROM ticket_assignee x JOIN actor p ON p.id = x.actor_id
		WHERE x.workspace_id = ? AND x.ticket_id = ?`, ws, ticketID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return false, err
		}
		if wrote[id] || kind == core.KindAgent && !reviewers[id] && !guardReviewAssigneeAble.Off() {
			continue
		}
		return true, nil
	}
	return false, rows.Err()
}

// guardReviewRoleAble is BAT-159's guard.
var guardReviewRoleAble = guard.Declare("review_role_able",
	"Review is offered to an agent that holds a role the review state names but can't submit one (no live connection that holds write)")

// guardReviewAssigneeAble is BAT-151's guard.
var guardReviewAssigneeAble = guard.Declare("review_assignee_able",
	"Review is offered to an agent assignee that can't submit one (no live connection that holds write), and its row reaches no one else")

// blocksLine is a review row's cost: the tickets whose open ticket waits
// are on it, "blocks PA-18" or "blocks PA-18 and 2 more"; "" when none.
func blocksLine(ctx context.Context, q store.Queryer, ws int64, key, ticketID string) (string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT t.number FROM wait w JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id
		WHERE w.workspace_id = ? AND w.kind = 'ticket' AND w.state = 'open' AND w.target = ? ORDER BY t.number`, ws, ticketID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var numbers []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return "", err
		}
		numbers = append(numbers, n)
	}
	if err := rows.Err(); err != nil || len(numbers) == 0 {
		return "", err
	}
	if len(numbers) == 1 {
		return fmt.Sprintf("blocks %s-%d", key, numbers[0]), nil
	}
	return fmt.Sprintf("blocks %s-%d and %d more", key, numbers[0], len(numbers)-1), nil
}
