package ticket

import (
	"encoding/json"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
)

// ClaimAssigned reports whether actor is an assignee of ticket id because
// a claim of its own made it one (R367, R483): the latest event that made
// it an assignee is the ticket.updated a claim's assignment records, by
// actor and naming the claim. An assignment at the ticket's creation, a
// person's, or a redacted event in the way says no.
func ClaimAssigned(c *core.Cmd, id, actor string) (bool, error) {
	var n int
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?",
		c.WS, id, actor).Scan(&n)
	if err != nil || n == 0 {
		return false, err
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT type, actor_id, payload, redacted FROM event WHERE workspace_id = ? AND object_id = ?
		AND type || '' IN (?, ?) AND (redacted = 1 OR payload LIKE ?) ORDER BY seq DESC`, c.WS, id, EventCreated, EventUpdated, "%"+actor+"%")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	has := func(as []assignee) bool {
		return slices.ContainsFunc(as, func(a assignee) bool { return a.ID == actor })
	}
	for rows.Next() {
		var typ, by, payload string
		var redacted int64
		if err := rows.Scan(&typ, &by, &payload, &redacted); err != nil {
			return false, err
		}
		if redacted == 1 {
			return false, nil
		}
		var p struct {
			Assignees []assignee `json:"assignees"`
			Set       struct {
				Assignees []assignee `json:"assignees"`
			} `json:"set"`
			Was struct {
				Assignees []assignee `json:"assignees"`
			} `json:"was"`
			Claim string `json:"claim"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return false, err
		}
		if typ == EventCreated {
			return false, nil
		}
		if has(p.Set.Assignees) && !has(p.Was.Assignees) {
			return p.Claim != "" && by == actor, nil
		}
	}
	return false, rows.Err()
}

// MoveUnassigning is Move as a release's move back to ready makes it when
// the releasing agent's own claim made it an assignee (R483, BAT-251):
// the move drops actor from the ticket's assignees in its own
// ticket.transitioned, as unassigned, its reason saying so.
func MoveUnassigning(c *core.Cmd, key, to string, expected int64, actor string) (*api.TicketTransitionOut, error) {
	h := transitionWith(nil, true)
	load := h.Load
	h.Load = func(c *core.Cmd, in *api.TicketTransitionIn) (*target, error) {
		t, err := load(c, in)
		if t == nil || err != nil {
			return t, err
		}
		for i := range t.tk.Assignees {
			if a := t.tk.Assignees[i]; a.ID == actor {
				t.unassign = &a
			}
		}
		return t, nil
	}
	in := &api.TicketTransitionIn{Key: key, Body: api.TicketTransitionBody{ExpectedVersion: &expected, To: to}}
	p, err := core.LoadPart(c, h, in)
	if err != nil {
		return nil, err
	}
	o, err := p.Run()
	if err != nil {
		return nil, err
	}
	out, _ := o.(*api.TicketTransitionOut)
	return out, nil
}

// unassignReason is the reason a move that drops an assignee records.
func unassignReason(a *assignee) string {
	return "Released by " + a.Handle + ", which is no longer its assignee: its own claim had assigned it."
}

// dropAssignee removes the assignee a move drops (MoveUnassigning).
func dropAssignee(c *core.Cmd, id string, a *assignee) error {
	if a == nil {
		return nil
	}
	_, err := c.Q.ExecContext(c.Ctx, "DELETE FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?", c.WS, id, a.ID)
	return err
}
