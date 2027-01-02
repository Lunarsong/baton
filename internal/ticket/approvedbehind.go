package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardBehindApproved = guard.Declare("behind_approved",
	"a ticket approved over an hour ago that its agent may close is never flagged approved_unmoved (BAT-269)")

var guardApprovedToDo = guard.Declare("approved_to_do",
	"an approved ticket with an open item says nothing of it: not on its card, and its agent is told to close it (BAT-187)")

// ticketsAgent is, in SQL, the agent an approved ticket t is left with, by
// id: of its agent assignees, the one that held it last, else the first
// assigned; with no assignee at all, the agent that held it last; else "".
const ticketsAgent = `COALESCE((SELECT s.actor_id FROM ticket_assignee s JOIN actor h ON h.id = s.actor_id
	JOIN membership m ON m.workspace_id = s.workspace_id AND m.actor_id = s.actor_id
	WHERE s.workspace_id = t.workspace_id AND s.ticket_id = t.id AND h.kind = 'agent'
	ORDER BY COALESCE((SELECT MAX(c.taken_at) FROM claim c WHERE c.workspace_id = s.workspace_id AND c.ticket_id = s.ticket_id
		AND c.actor_id = s.actor_id), 0) DESC, s.assigned_at, s.actor_id LIMIT 1),
	(SELECT c.actor_id FROM claim c JOIN actor h ON h.id = c.actor_id JOIN membership m ON m.workspace_id = c.workspace_id AND m.actor_id = c.actor_id
	WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND h.kind = 'agent'
	AND NOT EXISTS (SELECT 1 FROM ticket_assignee s WHERE s.workspace_id = c.workspace_id AND s.ticket_id = c.ticket_id)
	ORDER BY c.taken_at DESC, c.id DESC LIMIT 1), '')`

// closingStates are the states of cfg, one type's workflow, whose approved
// tickets an agent may close (workflow.Config.ClosingMove).
func closingStates(cfg *workflow.Config) []string {
	var out []string
	for _, s := range cfg.Workflow.States {
		if _, ok := cfg.ClosingMove(s.Name); ok {
			out = append(out, s.Name)
		}
	}
	return out
}

// closes is approvedUnmoved's In: state is one of closingStates in the
// workflow of a ticket of type typ.
func closes(cfg *workflow.Config, typ, state string) bool {
	_, ok := cfg.ForType(typ).ClosingMove(state)
	return ok
}

// approvedUnmoved (BAT-269): a ticket was approved more than
// ApprovedUnmovedAfter ago, by the move that took it into its state
// (Approves), an agent may close it (ClosingMove, in the
// ticket's own workflow), and nothing stops the move: it waits on no person
// (waitsOnPerson) and has no open wait or finding of the kinds and
// severities the move names. Its change is the ticket's entry into the
// state; its actor is the agent it is left with (ticketsAgent). With open
// items it is marked all the same, and counts them (BAT-187): they are what
// is left to do. A project's are the steps of its plan, not counted. So an agent it was taken from, or one that held it only to review
// it, is not told. A ticket with neither, or whose agent has left the
// workspace, is no agent's, and is not marked.
func approvedUnmoved(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, now int64) (map[string]BehindMark, error) {
	if guardBehindApproved.Off() {
		return nil, nil
	}
	arcs := cfg.ForType(cfg.ArcType())
	own, arc := closingStates(cfg), closingStates(arcs)
	cond, args := inStates(cfg, own, arc)
	if cond == "" {
		return nil, nil
	}
	args = append([]any{ws}, args...)
	if len(only) > 0 {
		cond += " AND t.id IN (" + placeholders(len(only)) + ")"
		for _, id := range only {
			args = append(args, id)
		}
	} else {
		// Few tickets are in these states: they are read by ticket_state,
		// which the OR over the types is not (ByState).
		by, states := stateIn(slices.Concat(own, arc))
		cond, args = by+" AND "+cond, slices.Concat(args[:1], states, args[1:])
	}
	args = append(args, now-ApprovedUnmovedAfter.Milliseconds())
	waits, more := waitsOnPersonIn(ws, "t.workspace_id", "t.id", true)
	// The tickets first, each once, with its agent; then, beside each, its
	// move into the state, which must be an approval (a state may have other
	// ways in), and its open waits' kinds and its open findings' fields,
	// which the move that closes it is judged by below. CROSS JOIN keeps that
	// order on SQLite.
	rows, err := q.QueryContext(ctx, `WITH a AS MATERIALIZED (SELECT t.workspace_id AS ws, t.id AS id, t.type AS typ, t.state AS state,
			t.state_entered_seq AS seq, t.state_entered_at AS entered,
			`+ticketsAgent+` AS agent
			FROM ticket t WHERE t.workspace_id = ? AND `+cond+` AND t.state_entered_at < ? AND NOT `+waits+`)
		SELECT a.id, a.typ, a.state, a.seq, a.entered, a.agent, '', '', v.payload, '' FROM a CROSS JOIN event v
			WHERE v.workspace_id = a.ws AND v.seq = a.seq AND a.agent <> ''
		UNION ALL SELECT a.id, a.typ, a.state, a.seq, a.entered, a.agent, w.kind, '', '', '' FROM a CROSS JOIN wait w
			WHERE w.workspace_id = a.ws AND w.ticket_id = a.id AND w.state = 'open' AND a.agent <> ''
		UNION ALL SELECT a.id, a.typ, a.state, a.seq, a.entered, a.agent, '', f.fields, '', '' FROM a CROSS JOIN entry f
			WHERE f.workspace_id = a.ws AND f.ticket_id = a.id AND f.type = 'finding' AND f.state = 'open' AND a.agent <> ''
		UNION ALL SELECT a.id, a.typ, a.state, a.seq, a.entered, a.agent, '', '', '', i.text FROM a CROSS JOIN item i
			WHERE i.workspace_id = a.ws AND i.ticket_id = a.id AND i.state = 'open' AND a.agent <> ''`,
		append(args, more...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	marks, stopped, toDo := map[string]BehindMark{}, map[string]bool{}, map[string]int{}
	for rows.Next() {
		var id, typ, state, wait, finding, entry, item string
		var m BehindMark
		if err := rows.Scan(&id, &typ, &state, &m.Seq, &m.At, &m.Actor, &wait, &finding, &entry, &item); err != nil {
			return nil, err
		}
		of := cfg
		if typ == cfg.ArcType() {
			of = arcs
		}
		var move transitionedPayload
		if entry != "" && json.Unmarshal([]byte(entry), &move) == nil && move.To == state && of.Approves(move.From, state) {
			marks[id] = m
		}
		if item != "" && typ != cfg.ArcType() && !guardApprovedToDo.Off() {
			toDo[id]++
		}
		if e, ok := of.ClosingMove(state); !ok || stops(e.Guards, wait, finding) {
			stopped[id] = true
		}
	}
	for id := range stopped {
		delete(marks, id)
	}
	for id, m := range marks {
		m.ToDo = toDo[id]
		marks[id] = m
	}
	return marks, rows.Err()
}

// toDoOf counts the open items of each approved ticket among rows, by id:
// the card's "1 to do" (BAT-187). With none approved it reads nothing.
func toDoOf(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, rows []*row) (map[string]int, error) {
	out := map[string]int{}
	if guardApprovedToDo.Off() {
		return out, nil
	}
	args := []any{ws}
	for _, r := range rows {
		if r.Type != cfg.ArcType() && cfg.StaysApproved(r.State) {
			args = append(args, r.ID)
		}
	}
	if len(args) == 1 {
		return out, nil
	}
	got, err := q.QueryContext(ctx, `SELECT ticket_id, COUNT(*) FROM item WHERE workspace_id = ? AND state = 'open' AND ticket_id IN (`+
		placeholders(len(args)-1)+`) GROUP BY ticket_id`, args...)
	if err != nil {
		return nil, err
	}
	defer got.Close()
	for got.Next() {
		var id string
		var n int
		if err := got.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, got.Err()
}

// stops reports whether a move with guards g is stopped by an open wait of
// kind wait, or by an open finding with fields finding; "" is none.
func stops(g workflow.Guards, wait, finding string) bool {
	if wait != "" && slices.Contains(g.NoOpenWaits, wait) {
		return true
	}
	var f struct {
		Severity string `json:"severity"`
	}
	return finding != "" && g.NoOpen != nil && json.Unmarshal([]byte(finding), &f) == nil && slices.Contains(g.NoOpen.Findings, f.Severity)
}

// ApprovedWords is approved_unmoved in words, as the agent's own row says
// it: "PA-7 was approved and is not closed".
// With toDo open items it says how many are left (BAT-187): "PA-8 was
// approved, with 1 to do".
func ApprovedWords(key string, toDo int) string {
	if toDo > 0 {
		return fmt.Sprintf("%s was approved, with %d to do", key, toDo)
	}
	return key + " was approved and is not closed"
}

// UnclosedWords is the same in a person's Check, naming the agent: "impl-1
// has not closed it since it was approved", or "impl-1 still has 1 to do on
// it since it was approved".
func UnclosedWords(agent string, toDo int) string {
	if toDo > 0 {
		return fmt.Sprintf("%s still has %d to do on it since it was approved", agent, toDo)
	}
	return agent + " has not closed it since it was approved"
}
