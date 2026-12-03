package ticket

import (
	"slices"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/workflow"
)

// EventSentBack is ticket.sent_back: an arc's plan sent back, with the
// holders it tells to finish their step and hand off (arcs plan, section
// 2's Send back to shaping; R245).
const EventSentBack = "ticket.sent_back"

var guardSentBackNotice = guard.Declare("sent_back_notice",
	"a holder of work under an arc sent back to shaping is not told to finish its step and hand off: an agent's session in its notices, a person in the bell (R245)")

// sentBackPayload is ticket.sent_back's payload: the arc's key, and, in
// focus.changed's shape, by the arc, the sessions of the agents' claims
// under it (Told) and the persons (actor ids) holding claims under it
// (ToldPeople), each once and sorted. An agent's notice derives from
// Told on read (notice.For), a person's bell row from ToldPeople
// (notification.list). Told is bounded by the agents' claims, so by
// Capacity; ToldPeople by the workspace's persons.
type sentBackPayload struct {
	Key        string              `json:"key"`
	Told       map[string][]string `json:"told,omitempty"`
	ToldPeople map[string][]string `json:"told_people,omitempty"`
}

// sendsBack says a move of an arc from one state of the arc workflow to
// another sends its plan back: from a state past its plan's approval into
// one at or before it (Building → Shaping), where the claim check holds
// the work under it until a plan is approved again. A move between two
// states before the approval (Plan review → Shaping) sends nothing back.
func sendsBack(cfg *workflow.Config, from, to string) bool {
	states := cfg.ArcWorkflowOf().States
	// held is the claim check's planHeld: state comes, in the arc
	// workflow's order, at or before the first state its approvers approve.
	held := func(state string) bool {
		for _, s := range states {
			if s.Name == state {
				return true
			}
			if s.Approvers == workflow.ApproversArcs {
				return false
			}
		}
		return false
	}
	i := slices.IndexFunc(states, func(s workflow.State) bool { return s.Name == from })
	return i >= 0 && states[i].Category != workflow.CategoryClosed && !held(from) && held(to)
}

// sentBack writes ticket.sent_back for arc r, moved from `from` to `to`
// with VersionAfter next, when the move sends its plan back and someone
// holds work under it: each live claim on a ticket whose nearest arc r
// is, an agent's by its session and a person's by its actor, each once. A
// planner's claim on the arc itself is not under it.
func sentBack(c *core.Cmd, cfg *workflow.Config, r *row, from, to string, next int64) error {
	if r.Type != cfg.ArcType() || guardSentBackNotice.Off() || !sendsBack(cfg, from, to) {
		return nil
	}
	key := r.key(c.WSKey)
	tree, err := ReadArcTree(c.Ctx, c.Q, c.WS, cfg.ArcType())
	if err != nil {
		return err
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT t.parent_id, c.human, c.session_id, c.actor_id FROM claim c
		JOIN session s ON s.id = c.session_id JOIN ticket t ON t.id = c.ticket_id
		WHERE c.workspace_id = ? AND `+LiveClaimCond+`
		AND t.parent_id IS NOT NULL`, c.WS, c.Now, c.Now)
	if err != nil {
		return err
	}
	var sessions, people []string
	for rows.Next() {
		var parent, session, actor string
		var human bool
		if err := rows.Scan(&parent, &human, &session, &actor); err != nil {
			rows.Close()
			return err
		}
		if tree.Above(parent) != key {
			continue
		}
		if human {
			people = append(people, actor)
		} else {
			sessions = append(sessions, session)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(sessions) == 0 && len(people) == 0 {
		return nil
	}
	p := sentBackPayload{Key: key}
	if len(sessions) > 0 {
		slices.Sort(sessions)
		p.Told = map[string][]string{key: slices.Compact(sessions)}
	}
	if len(people) > 0 {
		slices.Sort(people)
		p.ToldPeople = map[string][]string{key: slices.Compact(people)}
	}
	_, err = c.Emit(core.EventIn{Type: EventSentBack, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: next,
		TicketIDs: []string{r.ID}, Payload: p})
	return err
}
