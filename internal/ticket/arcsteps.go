package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// R408 part 3: Check's line for an arc being built whose open steps have
// no ticket made from them, for the agent that planned or holds it and
// for the person its connection answers to, as Not moved rows reach them,
// and for a person who planned or holds it themselves.

var (
	guardArcSteps = guard.Declare("check_steps_without_tickets",
		"Check has no line for an arc being built whose open steps have no ticket")
	guardArcStepsCount = guard.Declare("check_steps_count",
		"a steps_without_tickets row's id leaves out its count, so its line stays acknowledged however many steps lose their tickets")
)

// The parts an agent or a person has in an arc's steps_without_tickets
// row: they planned the arc, or they hold the arc, which another planned.
const (
	ArcPlanner = "planner"
	ArcHolder  = "holder"
)

// ticketless is an arc being built with open steps: its planner, the
// actor of its newest move into the first state its approvers approve
// (Plan review in the seed), and its holder, its live claim's actor.
//
// closedSeq is the event that closed the last of its tickets, 0 while one is
// open and for an arc with none, and closedAt is its time (BAT-283).
type ticketless struct {
	id, title, state    string
	number, at, version int64
	planner, holder     string
	closedSeq, closedAt int64
}

// buildingStates are the arc workflow's states past its plan's approval,
// in the active category: Building in the seed. Every state up to the
// first one its approvers approve (Plan review) holds a plan not yet
// approved, and Checking is a review state.
func buildingStates(cfg *workflow.Config) []any {
	var out []any
	past := false
	for _, s := range cfg.ArcWorkflowOf().States {
		if past && s.Category == workflow.CategoryActive {
			out = append(out, s.Name)
		}
		past = past || s.Approvers == workflow.ApproversArcs
	}
	return out
}

// ticketlessArcs are the workspace's arcs in a building state with an open
// step, or with every ticket closed (BAT-283), that one of who may have
// planned or holds, each with its planner and holder at now: who holds a live
// claim on it or moved it, and, for person, one it is assigned to; none for a
// person who may only view the workspace, and so can neither make its tickets
// nor move it. An arc's time is when it entered its state, which its row
// keeps while it stays there.
func ticketlessArcs(ctx context.Context, q store.Queryer, sp *space, now int64, who []string, person string) ([]ticketless, error) {
	cfg := sp.forType("")
	states := buildingStates(cfg)
	if len(states) == 0 || len(who) == 0 {
		return nil, nil
	}
	done, closed := closedTickets(&sp.Config)
	args := append(append([]any{now, now}, closed...), sp.ID, cfg.ArcType())
	args = append(append(args, states...), closed...)
	args = append(append(append(append(args, now, now), toAny(who)...), EventTransitioned), toAny(who)...)
	assigned := ""
	if person != "" && !guardTicketsClosedOther.Off() {
		assigned = `
			OR EXISTS (SELECT 1 FROM ticket_assignee ta WHERE ta.workspace_id = t.workspace_id AND ta.ticket_id = t.id AND ta.actor_id = ?)`
		args = append(args, person)
	}
	may := ""
	if person != "" {
		may = `
		AND EXISTS (SELECT 1 FROM membership v WHERE v.workspace_id = t.workspace_id AND v.actor_id = ? AND ` + writer("v") + `)`
		args = append(args, person)
	}
	// The holder is the newest live claim's actor, read with the arc.
	// m.type || '' keeps SQLite, which has no statistics, on event_object: event_type walks every move in the workspace for each arc.
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.number, t.title, t.state, t.version, COALESCE(e.at, 0),
		COALESCE((SELECT c.actor_id FROM claim c JOIN session s ON s.id = c.session_id
			WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND `+LiveClaimCond+`
			ORDER BY c.taken_at DESC, c.id DESC LIMIT 1), ''),
		CASE WHEN `+done+` THEN (SELECT MAX(k.state_entered_seq) FROM ticket k WHERE k.workspace_id = t.workspace_id AND k.parent_id = t.id) ELSE 0 END,
		COALESCE((SELECT MAX(k.state_entered_at) FROM ticket k WHERE k.workspace_id = t.workspace_id AND k.parent_id = t.id), 0)
		FROM ticket t
		LEFT JOIN event e ON e.workspace_id = t.workspace_id AND e.seq = t.state_entered_seq
		WHERE t.workspace_id = ? AND t.type = ? AND t.state IN (`+placeholders(len(states))+`)
		AND (EXISTS (SELECT 1 FROM item i WHERE i.workspace_id = t.workspace_id AND i.ticket_id = t.id AND i.state = 'open') OR `+done+`)
		AND (EXISTS (SELECT 1 FROM claim c JOIN session s ON s.id = c.session_id
				WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND `+LiveClaimCond+` AND c.actor_id IN (`+placeholders(len(who))+`))
			OR EXISTS (SELECT 1 FROM event m WHERE m.workspace_id = t.workspace_id AND m.object_id = t.id AND m.type || '' = ?
				AND m.actor_id IN (`+placeholders(len(who))+`))`+assigned+`)`+may+`
		ORDER BY +t.number`, args...)
	if err != nil {
		return nil, err
	}
	var out []ticketless
	for rows.Next() {
		var a ticketless
		if err := rows.Scan(&a.id, &a.number, &a.title, &a.state, &a.version, &a.at, &a.holder, &a.closedSeq, &a.closedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, planners(ctx, q, sp, out)
}

// planState is the arc workflow's first state its approvers approve, Plan
// review in the seed: who moves an arc into it submits its plan.
func planState(cfg *workflow.Config) string {
	for _, s := range cfg.ArcWorkflowOf().States {
		if s.Approvers == workflow.ApproversArcs {
			return s.Name
		}
	}
	return ""
}

// planners names each arc's planner, the actor of its newest move into
// planState, from the arcs' moves read in one pass, newest first. An arc
// sent back and submitted again has several such moves; one never
// submitted has no planner.
func planners(ctx context.Context, q store.Queryer, sp *space, arcs []ticketless) error {
	plan := planState(sp.forType(""))
	if len(arcs) == 0 || plan == "" {
		return nil
	}
	at := map[string]int{}
	args := []any{sp.ID, EventTransitioned}
	for i, a := range arcs {
		at[a.id] = i
		args = append(args, a.id)
	}
	// type || '' keeps SQLite, which has no statistics, on event_object: event_type walks every move in the workspace;
	// +seq keeps it there for two arcs or more, where ORDER BY seq would walk the workspace's events by seq to skip a sort.
	rows, err := q.QueryContext(ctx, `SELECT object_id, actor_id, payload FROM event
		WHERE workspace_id = ? AND type || '' = ? AND object_id IN (`+placeholders(len(arcs))+`) ORDER BY +seq DESC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, actor, payload string
		if err := rows.Scan(&id, &actor, &payload); err != nil {
			return err
		}
		var p struct {
			To string `json:"to"`
		}
		if i, ok := at[id]; ok && arcs[i].planner == "" && json.Unmarshal([]byte(payload), &p) == nil && p.To == plan {
			arcs[i].planner = actor
		}
	}
	return rows.Err()
}

// stepsWithoutTickets counts each arc's open steps no ticket is made from,
// by arc id, from one read of the arcs' open steps and one scan of the
// workspace's tickets made from a step: a step whose only ticket is closed
// still has one (item.list's made_count), and a step settled on its own,
// done or dropped, is not open (R394).
func stepsWithoutTickets(ctx context.Context, q store.Queryer, sp *space, arcs []ticketless) (map[string]int, error) {
	args := []any{sp.ID}
	for _, a := range arcs {
		args = append(args, a.id)
	}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id, id FROM item WHERE workspace_id = ? AND state = 'open' AND ticket_id IN ("+placeholders(len(arcs))+")", args...)
	if err != nil {
		return nil, err
	}
	arcOf := map[string]string{}
	for rows.Next() {
		var arc, id string
		if err := rows.Scan(&arc, &id); err != nil {
			rows.Close()
			return nil, err
		}
		arcOf[id] = arc
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.QueryContext(ctx, "SELECT fields FROM ticket WHERE workspace_id = ? AND fields LIKE ?", sp.ID, "%"+FieldFromItem+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	made := map[string]bool{}
	for rows.Next() {
		var fields string
		if err := rows.Scan(&fields); err != nil {
			return nil, err
		}
		var f map[string]any
		if json.Unmarshal([]byte(fields), &f) != nil {
			continue
		}
		if id, _ := f[FieldFromItem].(string); arcOf[id] != "" {
			made[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[string]int{}
	for id, arc := range arcOf {
		if !made[id] {
			out[arc]++
		}
	}
	return out, nil
}

// row is the arc's Check row for agent, whose part it names. Its id holds
// the count, six digits wide, behind the arc's workspace and number: at
// the arc's one time, a line acknowledged at a count comes back when the
// count rises past it, and stays acknowledged while it falls. Without
// words the row leaves out the arc's key, as Check's do. A person's row
// leaves out what happened and the read: the web says the words from the
// count, so the row has room for the arc's title whole.
func (a ticketless) row(sp *space, agent, handle, part string, n int, words bool) api.CheckRow {
	id := fmt.Sprintf("a%d.%d.%06d", sp.ID, a.number, n)
	if guardArcStepsCount.Off() {
		id = fmt.Sprintf("a%d.%d", sp.ID, a.number)
	}
	r := api.CheckRow{ID: id, At: a.at, Source: api.CheckStepsWithoutTickets, Workspace: sp.Key, Count: n,
		Of: api.CheckOf{Ticket: a.id, Agent: agent, Situation: api.CheckStepsWithoutTickets}}
	if words {
		r.Ticket = fmt.Sprintf("%s-%d", sp.Key, a.number)
		r.Title, r.Truncated = core.CutText(a.title, 80)
		r.State, r.Actor, r.Code = a.state, handle, part
	}
	return r
}

// StepsWords says how many of an arc's open steps have no ticket, and what
// to do about them.
func StepsWords(n int) string {
	if n == 1 {
		return "1 step has no ticket · make a ticket from it or settle it"
	}
	return fmt.Sprintf("%d steps have no ticket · make tickets from them or settle them", n)
}

// StepsMove is how an agent's own steps_without_tickets row's steps get
// their tickets: baton step ticket, as the plan's steps_without_tickets
// warning words it. The row's 420 bytes keep the words whole beside one
// form, so the ticket.create it sends is left to that warning, the arc
// guide and the command's help.
func StepsMove(arc string) string {
	return "baton step ticket " + arc + " <step> --title \"…\""
}

// ArcCheck lists a person's steps_without_tickets rows (R408), in the
// workspaces named: one per arc being built with open steps no ticket is
// made from, that the person or an agent they are responsible for planned
// or holds, naming the planner when it is theirs or them, else the holder.
// An arc whose every ticket is closed, with no such step, has a
// tickets_closed row instead, for the same people (BAT-283). Once its planner
// can no longer act and nobody holds it, either row is for the person that
// arcOthers gives. The rows are current, so no window narrows them.
func ArcCheck(ctx context.Context, q store.Queryer, me *core.Actor, workspaces []int64, now int64, words bool) ([]api.CheckRow, error) {
	if guardArcSteps.Off() {
		return nil, nil
	}
	hands, err := responsibleAgents(ctx, q, me.ID)
	if err != nil {
		return nil, err
	}
	hands[me.ID] = me.Handle
	who := make([]string, 0, len(hands))
	for id := range hands {
		who = append(who, id)
	}
	slices.Sort(who)
	var out []api.CheckRow
	// mover names who makes a project's move from state into to, where that
	// is not me: a person at the arcs permission's edit level, one with a
	// role that the move takes, or one who is both where it asks for both,
	// whichever I am. What I am is read once a workspace, where a move needs
	// it.
	mine := map[int64]standing{}
	var failed error
	mover := func(sp *space, state, to string) string {
		if to == "" || guardTicketsClosedEdit.Off() {
			return ""
		}
		cfg := sp.forType("")
		edit, roles := cfg.ArcMoveNeedsEdit(cfg.ArcType(), state, to), []string(nil)
		if e := cfg.ForType(cfg.ArcType()).Edge(state, to); e != nil {
			roles = e.Guards.AllowedRoles
		}
		if !edit && len(roles) == 0 {
			return ""
		}
		am, read := mine[sp.ID]
		if !read && failed == nil {
			am, failed = personIn(ctx, q, sp.ID, me.ID)
			mine[sp.ID] = am
		}
		if (am.edit || !edit) && (len(roles) == 0 || slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(am.roles, r) })) {
			return ""
		}
		words := "a person"
		if edit {
			words += " at edit level"
		}
		switch {
		case len(roles) > 2: // 20 may be named, more than a row holds
			words += " with a role the move takes"
		case len(roles) > 0:
			words += " with the role " + strings.Join(roles, " or ")
		}
		return words
	}
	err = eachTicketless(ctx, q, workspaces, now, who, me.ID, func(sp *space, a ticketless) (string, string) {
		if _, ok := hands[a.planner]; ok {
			return a.planner, ArcPlanner
		}
		if _, ok := hands[a.holder]; ok {
			return a.holder, ArcHolder
		}
		return "", ""
	}, func(sp *space, a ticketless, actor, part string, n int) {
		if n == 0 {
			to := closedMove(sp, a.state, true)
			by := ""
			if words {
				by = mover(sp, a.state, to)
			}
			out = append(out, a.closedRow(sp, actor, hands[actor], part, to, by, words))
			return
		}
		out = append(out, a.row(sp, actor, hands[actor], part, n, words))
	})
	if err == nil {
		err = failed
	}
	return out, err
}

// ArcRows are an agent's own steps_without_tickets rows (R408) in the
// workspaces named: the arcs being built that it planned or holds whose
// open steps have no ticket, each with the move it needs. Like its Not
// moved rows, a row goes once every open step has a ticket or is settled.
// Once every ticket is closed too, a tickets_closed row has the move into
// Checking, when the workflow lets an agent make it (BAT-283).
func ArcRows(ctx context.Context, q store.Queryer, me *core.Actor, workspaces []int64, now int64, words bool) ([]api.CheckRow, error) {
	if guardArcSteps.Off() {
		return nil, nil
	}
	var out []api.CheckRow
	err := eachTicketless(ctx, q, workspaces, now, []string{me.ID}, "", func(sp *space, a ticketless) (string, string) {
		switch me.ID {
		case a.planner:
			return me.ID, ArcPlanner
		case a.holder:
			return me.ID, ArcHolder
		}
		return "", ""
	}, func(sp *space, a ticketless, agent, part string, n int) {
		if n == 0 {
			if to := closedMove(sp, a.state, false); to != "" {
				r := a.closedRow(sp, agent, "", part, to, "", words)
				if words {
					r.Title, r.Truncated = "", false
					if r.Move = "move it to " + to; a.holder != me.ID {
						r.Move = api.TakeCommand(r.Ticket, to, a.version)
					}
				}
				out = append(out, r)
			}
			return
		}
		// Its words, the read and the move fill the row: the agent reads
		// the arc by its key, with no title, and its part by its code, not
		// its own handle.
		r := a.row(sp, agent, "", part, n, words)
		if words {
			r.Title, r.Truncated, r.What, r.Read, r.Move = "", false, StepsWords(n), "item.list", StepsMove(r.Ticket)
		}
		out = append(out, r)
	})
	return out, err
}

// eachTicketless calls add for each arc being built in workspaces for
// which whose names an agent, with that agent, its part and the count of
// the arc's open steps with no ticket, when there are any, or 0 when there
// are none and its every ticket is closed. who are the actors whose may
// name: an arc none of them holds or moved costs no read past the
// workspace's arcs. person, when set, also has those that arcOthers gives.
func eachTicketless(ctx context.Context, q store.Queryer, workspaces []int64, now int64, who []string, person string, whose func(*space, ticketless) (string, string),
	add func(sp *space, a ticketless, agent, part string, n int)) error {
	for _, ws := range workspaces {
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return err
		}
		arcs, err := ticketlessArcs(ctx, q, sp, now, who, person)
		if err != nil {
			return err
		}
		var mine, rest []ticketless
		var agents, parts []string
		for _, a := range arcs {
			if agent, part := whose(sp, a); agent != "" {
				mine, agents, parts = append(mine, a), append(agents, agent), append(parts, part)
			} else {
				rest = append(rest, a)
			}
		}
		if person != "" && len(rest) > 0 {
			theirs, how, err := arcOthers(ctx, q, sp, rest, person)
			if err != nil {
				return err
			}
			for i, a := range theirs {
				mine, agents, parts = append(mine, a), append(agents, person), append(parts, how[i])
			}
		}
		if len(mine) == 0 {
			continue
		}
		counts, err := stepsWithoutTickets(ctx, q, sp, mine)
		if err != nil {
			return err
		}
		for i, a := range mine {
			n := counts[a.id]
			if n > 0 || a.closedSeq > 0 {
				add(sp, a, agents[i], parts[i], n)
			}
		}
	}
	return nil
}

// toAny is ids as query arguments.
func toAny(ids []string) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// responsibleAgents are the agents a person is responsible for through a
// live connection, by id, with their handles.
func responsibleAgents(ctx context.Context, q store.Queryer, human string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT a.id, a.handle FROM connection c JOIN actor a ON a.id = c.agent_id
		WHERE c.responsible_human = ? AND c.revoked_at IS NULL`, human)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	agents := map[string]string{}
	for rows.Next() {
		var id, handle string
		if err := rows.Scan(&id, &handle); err != nil {
			return nil, err
		}
		agents[id] = handle
	}
	return agents, rows.Err()
}
