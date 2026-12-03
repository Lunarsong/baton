package ticket

import (
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// AssignClaimer makes a claim's claimer the assignee of a ticket that has
// none (R367, BAT-135), in the claim's command: ticket.updated with
// set.assignees and was.assignees, as a person's assignment records it,
// and the claim's id, by the claimer, addressed to it, the ticket's
// version raised. A ticket with any assignee is left as it is; so is one
// whose config makes assignees human-only when an agent claims it, and
// one whose claimer is not a member. assigned says whether it recorded
// the assignment; version and seq are then the ticket's new version and
// the event's sequence number.
func AssignClaimer(c *core.Cmd, ref *Ref, cfg *workflow.Config, claim string) (version, seq int64, assigned bool, err error) {
	if c.Actor.Kind != core.KindHuman && humanOnlyAttr(cfg, "assignees") {
		return 0, 0, false, nil
	}
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ?", c.WS, ref.ID).
		Scan(&n); err != nil || n > 0 {
		return 0, 0, false, err
	}
	found, err := members(c.Ctx, c.Q, c.WS, []string{c.Actor.Handle})
	if err != nil {
		return 0, 0, false, err
	}
	who, ok := found[c.Actor.Handle]
	if !ok {
		return 0, 0, false, nil
	}
	var cur int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT version FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, ref.ID).Scan(&cur); err != nil {
		return 0, 0, false, err
	}
	as := []assignee{who}
	next := cur + 1
	seq, err = c.Emit(core.EventIn{Type: EventUpdated, ObjectType: ObjectType, ObjectID: ref.ID, VersionAfter: next,
		TicketIDs: []string{ref.ID}, Payload: updatedPayload{Key: ref.Key, Set: map[string]any{"assignees": as},
			Was: map[string]any{"assignees": []assignee{}}, Claim: claim}, Audience: assigneeAudience(as)})
	if err != nil {
		return 0, 0, false, err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET version = ?, updated_seq = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, next, seq, c.Now, c.Actor.ID, c.WS, ref.ID, cur)
	if err := oneRow(res, err, ref.Key); err != nil {
		return 0, 0, false, err
	}
	if err := writeAssignees(c, ref.ID, nil, as); err != nil {
		return 0, 0, false, err
	}
	// The claimer is assigned: assign auto's request is answered (BAT-225).
	if err := closeRequest(c, ref, as); err != nil {
		return 0, 0, false, err
	}
	return next, seq, true, nil
}

// Reassign replaces assignee from with person to on ticket id, in the
// command's workspace (R481: an assigned ticket its agent did not claim
// in time is reassigned to the agent's person). It records
// ticket.updated with set.assignees and was.assignees, as a person's
// assignment does, addressed to both, and answers assign auto's request.
// The rule is a person's assignment's: to must be a member of the
// workspace. It changes nothing, and returns why, when the ticket has a
// claim, when from is no longer an assignee or when to is not a member;
// it returns "" when it reassigned the ticket.
func Reassign(c *core.Cmd, id, from, to string) (string, error) {
	var key string
	var cur int64
	err := c.Q.QueryRowContext(c.Ctx, `SELECT w.key || '-' || CAST(t.number AS TEXT), t.version FROM ticket t
		JOIN workspace w ON w.id = t.workspace_id WHERE t.workspace_id = ? AND t.id = ?
		AND NOT EXISTS (SELECT 1 FROM claim l WHERE l.workspace_id = t.workspace_id AND l.ticket_id = t.id AND l.state = 'active')`,
		c.WS, id).Scan(&key, &cur)
	if store.IsNoRows(err) {
		return "the ticket has a claim", nil
	}
	if err != nil {
		return "", err
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT a.id, a.handle FROM ticket_assignee ta JOIN actor a ON a.id = ta.actor_id
		WHERE ta.workspace_id = ? AND ta.ticket_id = ? ORDER BY a.handle`, c.WS, id)
	if err != nil {
		return "", err
	}
	var was []assignee
	for rows.Next() {
		var a assignee
		if err := rows.Scan(&a.ID, &a.Handle); err != nil {
			rows.Close()
			return "", err
		}
		was = append(was, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	var handle string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT handle FROM actor WHERE id = ?", to).Scan(&handle); err != nil {
		return "", err
	}
	found, err := members(c.Ctx, c.Q, c.WS, []string{handle})
	if err != nil {
		return "", err
	}
	who, ok := found[handle]
	held := false
	as := []assignee{}
	for _, a := range was {
		switch a.ID {
		case from:
			held = true
		case to:
		default:
			as = append(as, a)
		}
	}
	if !held {
		return "the agent is no longer an assignee", nil
	}
	if !ok {
		return "the agent's person is not a member of the workspace", nil
	}
	as = append(as, who)
	next := cur + 1
	ref := &Ref{ID: id, Key: key, WS: c.WS}
	seq, err := c.Emit(core.EventIn{Type: EventUpdated, ObjectType: ObjectType, ObjectID: id, VersionAfter: next,
		TicketIDs: []string{id}, Payload: updatedPayload{Key: key, Set: map[string]any{"assignees": as},
			Was: map[string]any{"assignees": nonNilAssignees(was)}}, Audience: assigneeAudience(append(as, assignee{ID: from}))})
	if err != nil {
		return "", err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET version = ?, updated_seq = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, next, seq, c.Now, c.Actor.ID, c.WS, id, cur)
	if err := oneRow(res, err, key); err != nil {
		return "", err
	}
	if err := writeAssignees(c, id, was, as); err != nil {
		return "", err
	}
	return "", closeRequest(c, ref, as)
}
