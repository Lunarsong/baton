package ticket

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// A ticket's parent (design 2; appendix E3; slice 2c plan, sections 2 and
// 3; ruling R149): a ticket of the same workspace, under the child's
// version. ticket.create names one; link.add's child-of and parent-of set
// it, and link.remove's parent clears it, each recording ticket.updated on
// the child. The parents form a relation of the cycle check (I21).

var guardCycleParent = guard.Declare("cycle_parent",
	"a parent may close a cycle of parents, a ticket its own parent included (I21)")

// ParentCycle is the 422 dependency_cycle of making parent the parent of
// child, nil when it closes no cycle: the parent's own chain of parents
// would lead back to the child, or the two are one.
func ParentCycle(c *core.Cmd, child, parent *Ref) (*problem.Problem, error) {
	if guardCycleParent.Off() {
		return nil, nil
	}
	path, err := Path(c.Ctx, c.Q, c.WS, parent.ID, child.ID, ParentEdges)
	if err != nil || path == nil {
		return nil, err
	}
	return CycleProblem(c.Ctx, c.Q, c.WS, fmt.Sprintf("%s as the parent of %s", parent.Key, child.Key), append([]string{child.ID}, path...),
		"Nothing was changed. A ticket's parents never lead back to it: clear a parent on the path first (link.remove with the id parent), or choose another.", nil)
}

var guardDocNoParent = guard.Declare("doc_no_parent",
	"link.add or ticket.create makes a document, a ticket of the design type, a parent or a child (R327, R331)")

// DocParent is the 422 invalid_reference of a parent link with a document,
// a ticket of the design type, at one of ends, and that end; nil when
// neither is one. No path makes a document a parent or a child (R327,
// R331): link.add's child-of and parent-of pass both ends, and
// ticket.create its parent, since checkType refuses the design type for
// the ticket it makes. A document relates to its arcs and tickets through
// relates-to links, as doc.create's about records them, so children_open
// never holds an arc open for its design. The caller names the field.
func DocParent(c *core.Cmd, ends ...*Ref) (*Ref, *problem.Problem, error) {
	if guardDocNoParent.Off() {
		return nil, nil, nil
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, nil, err
	}
	d := sp.Config.DesignType()
	if d == sp.Config.ArcType() {
		return nil, nil, nil
	}
	for _, end := range ends {
		var typ string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT type FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, end.ID).Scan(&typ); err != nil {
			return nil, nil, err
		}
		if typ == d {
			return end, problem.InvalidReference(
				fmt.Sprintf("%s is a document, a ticket of the design type %q: a document is never a parent or a child.", end.Key, d),
				"Nothing was changed. Link the document to the ticket with kind relates-to: a document stands beside the arcs and tickets it is about, never above or under them."), nil
		}
	}
	return nil, nil, nil
}

// ParentOf returns a ticket's parent, nil for none.
func ParentOf(c *core.Cmd, child *Ref) (*Ref, error) {
	var parentID string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(parent_id, '') FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, child.ID).
		Scan(&parentID); err != nil {
		return nil, err
	}
	if parentID == "" {
		return nil, nil
	}
	keys, err := Keys(c.Ctx, c.Q, c.WS, []string{parentID})
	if err != nil {
		return nil, err
	}
	return LoadRef(c, keys[parentID])
}

// SetParent sets child's parent, or clears it when parent is nil, in
// command c: ticket.updated with set.parent and was.parent by key, the
// child's version raised. Setting the parent it has records nothing, and
// returns existing true. The caller checks ParentCycle first, at stage 10.
func SetParent(c *core.Cmd, child, parent *Ref) (ref api.TicketRef, seq int64, existing bool, err error) {
	old, err := ParentOf(c, child)
	if err != nil {
		return api.TicketRef{}, 0, false, err
	}
	var version, updatedSeq int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT version, updated_seq FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, child.ID).
		Scan(&version, &updatedSeq); err != nil {
		return api.TicketRef{}, 0, false, err
	}
	if (old == nil && parent == nil) || (old != nil && parent != nil && old.ID == parent.ID) {
		return api.TicketRef{Key: child.Key, Version: version}, updatedSeq, true, nil
	}
	set, was := map[string]any{"parent": nil}, map[string]any{"parent": nil}
	var parentID any
	if parent != nil {
		set["parent"], parentID = parent.Key, parent.ID
	}
	if old != nil {
		was["parent"] = old.Key
	}
	assignees, err := assigneeParties(c, child.ID)
	if err != nil {
		return api.TicketRef{}, 0, false, err
	}
	next := version + 1
	seq, err = c.Emit(core.EventIn{Type: EventUpdated, ObjectType: ObjectType, ObjectID: child.ID, VersionAfter: next,
		TicketIDs: []string{child.ID}, Payload: updatedPayload{Key: child.Key, Set: set, Was: was}, Audience: assignees})
	if err != nil {
		return api.TicketRef{}, 0, false, err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET parent_id = ?, version = ?, updated_seq = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, parentID, next, seq, c.Now, c.Actor.ID, c.WS, child.ID, version)
	if err := oneRow(res, err, child.Key); err != nil {
		return api.TicketRef{}, 0, false, err
	}
	return api.TicketRef{Key: child.Key, Version: next}, seq, false, nil
}

// TicketVersion reads a ticket's version, for a command that changes it
// through another ticket's operation (link.remove's parent).
func TicketVersion(c *core.Cmd, ref *Ref) (int64, error) {
	var v int64
	err := c.Q.QueryRowContext(c.Ctx, "SELECT version FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, ref.ID).Scan(&v)
	return v, err
}

// assigneeParties addresses an event to a ticket's assignees (A9).
func assigneeParties(c *core.Cmd, ticketID string) ([]string, error) {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT actor_id FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? ORDER BY actor_id", c.WS, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, core.AudienceActor+id)
	}
	return out, rows.Err()
}
