package ticket

import (
	"encoding/json"
	"fmt"

	"baton/internal/core"
	"baton/internal/guard"
)

var guardReviewAddressed = guard.Declare("review_addressed",
	"a move into review is addressed to its ticket's holder and assignees alone, so a reviewer's baton wait sleeps on while needs.get lists the review")

// addressReview addresses the event at seq, which put ticket id in state,
// to the members its review now waits on: those whose needs.get lists it
// (reviewed.waitsOn), but the one that made the move. An agent counts in
// every role it holds, not only the one a session of it acts in, as the
// feed reads its audience. The parties are named one by one, not as
// role:<label>, which would name too whoever wrote the ticket and an agent
// that can't submit a review. It runs once the move's own writes are done:
// who wrote a ticket is read from them. A state no review edge leaves, and
// a move that did not stay there (approved by a review already written),
// address no one.
func addressReview(c *core.Cmd, sp *space, typ, id, state string, seq int64) error {
	if typ == sp.Config.DesignType() || guardReviewAddressed.Off() {
		return nil
	}
	cfg := sp.forType(typ)
	roles, gated := reviewRoles(cfg)[state]
	if !gated {
		return nil
	}
	var now string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT state FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&now); err != nil {
		return err
	}
	if now != state {
		return nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.id, p.handle, p.kind, m.access, m.role_labels,
		(SELECT COUNT(*) FROM ticket_assignee x WHERE x.workspace_id = m.workspace_id AND x.ticket_id = ? AND x.actor_id = p.id)
		FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.disabled_at IS NULL AND p.id <> ? ORDER BY p.id`, id, c.WS, c.Actor.ID)
	if err != nil {
		return err
	}
	var members []reviewParty
	for rows.Next() {
		a := &core.Actor{}
		p := reviewParty{a: a}
		var access, labels string
		var assigned int
		if err := rows.Scan(&a.ID, &a.Handle, &a.Kind, &access, &labels, &assigned); err != nil {
			rows.Close()
			return err
		}
		if labels != "" {
			if err := json.Unmarshal([]byte(labels), &p.held); err != nil {
				rows.Close()
				return fmt.Errorf("membership role_labels: %w", err)
			}
		}
		p.person = a.Kind == core.KindHuman && access != "viewer" && !guardReviewPeople.Off()
		p.assigned = assigned > 0
		members = append(members, p)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rv := &reviewed{ws: c.WS, now: c.Now, cfg: cfg, id: id, state: state, roles: roles, able: &ableAgents{}, facts: &reviewFacts{ws: c.WS}}
	rv.facts.add(id, cfg)
	var parties []string
	for _, p := range members {
		owes, _, err := rv.waitsOn(c.Ctx, c.Q, p)
		if err != nil {
			return err
		}
		if owes {
			parties = append(parties, core.AudienceActor+p.a.ID)
		}
	}
	return c.Address(seq, parties)
}
