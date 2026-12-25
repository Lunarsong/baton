package ticket

import (
	"fmt"
	"slices"
	"strconv"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/workflow"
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

var guardWaitAbove = guard.Declare("wait_above",
	"a ticket may be made to wait on a project it is part of, which cannot be finished while the ticket is open (BAT-278)")

// WaitAbove is the 422 dependency_cycle of a new ticket wait of t on
// target, a project t is part of: nothing finishes a project while a
// ticket in it is open (children_open), so t would wait for ever. It is
// nil where the target can be finished with t open: through a parent that
// is no project, or a closed one; and where t waits on target already, a
// wait the caller answers. Waits that stand are never judged, so a merge
// or a reopen moves them as they are. t on itself is the cycle check's.
func WaitAbove(c *core.Cmd, t *Ref, target string) (*problem.Problem, error) {
	if guardWaitAbove.Off() || target == t.ID {
		return nil, nil
	}
	up, err := climb(c, t.ID)
	if err != nil {
		return nil, err
	}
	if _, above := up[target]; !above {
		return nil, nil
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	path := heldOpen(sp, up, t.ID, target)
	if path == nil {
		return nil, nil
	}
	standing, err := waitsOn(c, []string{target})
	if err != nil || slices.ContainsFunc(standing, func(w ticketWait) bool { return w.ticket == t.ID }) {
		return nil, err
	}
	on, through := up[target].key, ""
	if n := len(path) - 2; n == 1 {
		through = fmt.Sprintf(" (through %s)", up[path[1]].key)
	} else if n > 1 {
		through = fmt.Sprintf(" (through %s and %d more)", up[path[1]].key, n-1)
	}
	slices.Reverse(path)
	return neverEnds(up, append([]string{t.ID}, path...),
		fmt.Sprintf("%s is part of %s%s, so %s cannot be finished while %s is open: %s would wait for ever.", t.Key, on, through, on, t.Key, t.Key),
		"Nothing was changed. Wait on the ticket whose work you need instead."), nil
}

// ParentAwaited is the 422 dependency_cycle of making parent the parent of
// child while child, or a ticket in it, waits on parent or on a project
// above it: WaitAbove's rule, met by the parent rather than the wait. The
// parent child has already is never refused.
func ParentAwaited(c *core.Cmd, child, parent *Ref) (*problem.Problem, error) {
	if guardWaitAbove.Off() {
		return nil, nil
	}
	up, err := climb(c, parent.ID, child.ID)
	if err != nil || up[child.ID].parent == parent.ID {
		return nil, err
	}
	var above []string
	for at := parent.ID; at != "" && len(above) < len(up); at = up[at].parent {
		above = append(above, at)
	}
	waits, err := waitsOn(c, above)
	if err != nil || len(waits) == 0 {
		return nil, err
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil || !openProject(sp, up[parent.ID]) {
		return nil, err
	}
	waiting := make([]string, len(waits))
	for i, w := range waits {
		waiting[i] = w.ticket
	}
	from, err := climb(c, waiting...)
	if err != nil {
		return nil, err
	}
	for _, w := range waits {
		in, over := heldOpen(sp, from, w.ticket, child.ID), heldOpen(sp, up, parent.ID, w.target)
		if in == nil || over == nil {
			continue
		}
		who, on := from[w.ticket].key, up[w.target].key
		part, under := "", ""
		if w.ticket != child.ID {
			part = fmt.Sprintf(" (part of %s)", child.Key)
		}
		if w.target != parent.ID {
			under = fmt.Sprintf(", and %s is part of %s", parent.Key, on)
		}
		slices.Reverse(in)
		slices.Reverse(over)
		for id, t := range from {
			up[id] = t
		}
		return neverEnds(up, slices.Concat([]string{w.ticket}, over, in),
			fmt.Sprintf("%s%s waits on %s%s. With %s part of %s, %s could not be finished while %s is open: %s would wait for ever.",
				who, part, on, under, child.Key, parent.Key, on, who, who),
			fmt.Sprintf("Nothing was changed. Withdraw or cancel %s's wait on %s first (wait.list names it), or choose another parent.", who, on)), nil
	}
	return nil, nil
}

// neverEnds is the refusal of a wait that would never end: detail, fix and
// the path by key, from the ticket that waits, to what it waits on, and
// down to the ticket again.
func neverEnds(by map[string]climbed, ids []string, detail, fix string) *problem.Problem {
	path := make([]string, len(ids))
	for i, id := range ids {
		path[i] = by[id].key
	}
	path, more := cutPath(path)
	p := problem.DependencyCycle(detail, path, more, nil)
	p.Fix, p.Field = fix, "target"
	return p
}

// climbed is a ticket as climb reads it.
type climbed struct{ key, typ, state, parent string }

// climb reads tickets and every ticket above them, by id, in one statement.
func climb(c *core.Cmd, ids ...string) (map[string]climbed, error) {
	args := []any{c.WS}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := c.Q.QueryContext(c.Ctx, `WITH RECURSIVE up (id, number, type, state, parent_id) AS (
			SELECT id, number, type, state, parent_id FROM ticket WHERE workspace_id = ? AND id IN (`+placeholders(len(ids))+`)
			UNION SELECT t.id, t.number, t.type, t.state, t.parent_id FROM up JOIN ticket t ON t.workspace_id = ? AND t.id = up.parent_id)
		SELECT id, number, type, state, COALESCE(parent_id, '') FROM up`, append(args, c.WS)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]climbed{}
	for rows.Next() {
		var id string
		var number int64
		var t climbed
		if err := rows.Scan(&id, &number, &t.typ, &t.state, &t.parent); err != nil {
			return nil, err
		}
		t.key = c.WSKey + "-" + strconv.FormatInt(number, 10)
		out[id] = t
	}
	return out, rows.Err()
}

// openProject says whether t is a project that is neither done nor closed,
// which nothing finishes while a ticket directly in it is open.
func openProject(sp *space, t climbed) bool {
	if t.typ != sp.Config.ArcType() {
		return false
	}
	cat := categoryOf(sp.forType(t.typ), t.state)
	return cat != workflow.CategoryDone && cat != workflow.CategoryClosed
}

// heldOpen is the path by which the ticket from, while open, keeps the
// project to open: from, and each project above it up to to; nil when it
// does not, a parent on the way being no project, or closed.
func heldOpen(sp *space, by map[string]climbed, from, to string) []string {
	path := []string{from}
	for at := from; at != to; path = append(path, at) {
		at = by[at].parent
		if len(path) > len(by) || !openProject(sp, by[at]) {
			return nil
		}
	}
	return path
}

// ticketWait is an open wait of a ticket on another, by their ids.
type ticketWait struct{ ticket, target string }

// waitsOn reads the open ticket waits on targets, oldest first.
func waitsOn(c *core.Cmd, targets []string) ([]ticketWait, error) {
	args := []any{c.WS}
	for _, id := range targets {
		args = append(args, id)
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT ticket_id, target FROM wait WHERE workspace_id = ? AND kind = 'ticket' AND state = 'open' AND target IN ("+
		placeholders(len(targets))+") ORDER BY created_seq, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ticketWait
	for rows.Next() {
		var w ticketWait
		if err := rows.Scan(&w.ticket, &w.target); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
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
