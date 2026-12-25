package ticket

import (
	"context"

	"baton/internal/api"
	"baton/internal/store"
)

// arcNone is ticket.list's arc=none: the tickets with no arc above them.
const arcNone = "none"

// arcFilter adds ticket.list's arc= to its conditions on ticket t: the
// tickets whose nearest arc is the one named, or, for none, those with no
// arc above them, an arc itself left out. empty reports a key that is no
// arc of the workspace, which matches nothing.
func arcFilter(tree *ArcTree, arc string, where []string, args []any) (_ []string, _ []any, empty bool) {
	if arc == arcNone {
		// The tickets with children and no arc at or above them, which are
		// few beside a workspace's tickets.
		loose := tree.Holders("")
		cond := "t.parent_id IS NULL"
		if len(loose) > 0 {
			cond = "(" + cond + " OR t.parent_id IN (" + placeholders(len(loose)) + "))"
		}
		return append(where, "t.type <> ?", cond), append(append(args, tree.arcType), toAny(loose)...), false
	}
	if _, _, ok := tree.Arc(arc); !ok {
		return nil, nil, true
	}
	ids := tree.Holders(arc)
	return append(where, "t.parent_id IN ("+placeholders(len(ids))+")"), append(args, toAny(ids)...), false
}

// rowArc is where a list row's ticket stands: its nearest arc, and the
// step it was made from by its place in that arc's plan and its id.
type rowArc struct {
	arc, item string
	step      int
}

// rowArcs reads where each ticket of list stands, by its id, in at most
// two reads however many the tickets: the tickets above them, from tree
// when the caller has read it and else those alone, and the plans of the
// arcs whose steps they were made from. A step's place counts the plan's
// open and done steps from 1, as the project page numbers them, in
// item.list's order: of steps at one position the one placed or changed
// last comes first. A step the plan has dropped has none, nor has one of
// another arc's plan, as a ticket moved under another arc keeps it.
func rowArcs(ctx context.Context, q store.Queryer, sp *space, ws int64, tree *ArcTree, list []*row) (map[string]rowArc, error) {
	out := map[string]rowArc{}
	if tree == nil {
		var parents []string
		seen := map[string]bool{"": true}
		for _, r := range list {
			if !seen[r.ParentID] {
				seen[r.ParentID] = true
				parents = append(parents, r.ParentID)
			}
		}
		var err error
		if tree, err = readArcsAbove(ctx, q, ws, sp.Key, sp.Config.ArcType(), parents); err != nil {
			return nil, err
		}
	}
	var arcs []string
	named := map[string]bool{}
	for _, r := range list {
		var at rowArc
		if id, _ := r.Fields[FieldFromItem].(string); itemIDPattern.MatchString(id) {
			at.item = id
		}
		at.arc = tree.Above(r.ParentID)
		if at == (rowArc{}) {
			continue
		}
		out[r.ID] = at
		if at.arc != "" && at.item != "" && !named[at.arc] {
			named[at.arc] = true
			arcs = append(arcs, tree.byKey[at.arc])
		}
	}
	if len(arcs) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id, id FROM item WHERE workspace_id = ? AND ticket_id IN ("+placeholders(len(arcs))+
		") AND state <> ? ORDER BY ticket_id, position, touched_seq DESC, id", append(append([]any{ws}, toAny(arcs)...), api.ItemDropped)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type step struct {
		arc   string
		place int
	}
	steps := map[string]step{}
	last, place := "", 0
	for rows.Next() {
		var arc, id string
		if err := rows.Scan(&arc, &id); err != nil {
			return nil, err
		}
		if arc != last {
			last, place = arc, 0
		}
		place++
		steps[id] = step{arc, place}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id, at := range out {
		if s, ok := steps[at.item]; ok && s.arc == tree.byKey[at.arc] {
			at.step = s.place
			out[id] = at
		}
	}
	return out, nil
}
