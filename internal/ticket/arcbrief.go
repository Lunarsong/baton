package ticket

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// ArcsOf is what ArcBriefs reads for a workspace's tickets (R465, R472):
// each ticket's arc by its key, and a brief of each of those arcs and of
// each effort's parent, once, in the order the tickets first name them.
type ArcsOf struct {
	// Of maps a ticket's key to its nearest arc's, or to its own when the
	// ticket is an arc; a ticket in no arc is absent.
	Of map[string]string
	// Types and States are each named ticket's type and state, by key; a
	// key of no ticket of the workspace is absent.
	Types, States map[string]string
	// Briefs are the arcs Of names, then the parents of the efforts among
	// them, each once.
	Briefs []api.ArcBrief
}

// ArcBriefs reads the arcs of a workspace's tickets, by key, for the rows
// of needs.get, decision.list and board.get: a fixed few statements per
// workspace, never one per ticket. The walk up from a ticket goes through
// the tree of the workspace's arcs and tickets with children, read once
// with the named tickets (R232). An arc's steps are its plan's items,
// dropped ones left out, and a step is done when its item is done, as the
// project page counts them. A key of another workspace or of no ticket is
// left out.
func ArcBriefs(ctx context.Context, q store.Queryer, ws int64, keys []string) (ArcsOf, error) {
	out := ArcsOf{Of: map[string]string{}, Types: map[string]string{}, States: map[string]string{}}
	if len(keys) == 0 {
		return out, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return out, err
	}
	var numbers []any
	seen := map[int64]bool{}
	for _, k := range keys {
		rest, ok := strings.CutPrefix(k, sp.Key+"-")
		n, err := strconv.ParseInt(rest, 10, 64)
		if !ok || err != nil || n <= 0 || seen[n] {
			continue
		}
		seen[n] = true
		numbers = append(numbers, n)
	}
	if len(numbers) == 0 {
		return out, nil
	}
	arcType := sp.Config.ArcType()
	tree := &ArcTree{wsKey: sp.Key, arcType: arcType, byID: map[string]arcNode{}, byKey: map[string]string{}}
	titles := map[string]string{}
	rows, err := q.QueryContext(ctx, `SELECT id, number, type, state, title, parent_id FROM ticket WHERE workspace_id = ? AND (type = ?
		OR id IN (SELECT parent_id FROM ticket WHERE workspace_id = ? AND parent_id IS NOT NULL)
		OR number IN (`+placeholders(len(numbers))+`))`, append([]any{ws, arcType, ws}, numbers...)...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id, title string
		var n arcNode
		var parent sql.NullString
		if err := rows.Scan(&id, &n.number, &n.typ, &n.state, &title, &parent); err != nil {
			rows.Close()
			return out, err
		}
		n.key, n.parent = sp.Key+"-"+strconv.FormatInt(n.number, 10), parent.String
		tree.byID[id], tree.byKey[n.key] = n, id
		if n.typ == arcType {
			titles[n.key] = title
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	var list []string
	listed := map[string]bool{}
	for _, k := range keys {
		id, ok := tree.byKey[k]
		if !ok {
			continue
		}
		n := tree.byID[id]
		out.Types[k], out.States[k] = n.typ, n.state
		arc := k
		if n.typ != arcType {
			arc = tree.Above(n.parent)
		}
		if arc == "" {
			continue
		}
		out.Of[k] = arc
		if !listed[arc] {
			listed[arc] = true
			list = append(list, arc)
		}
	}
	// Each effort's parent follows, and a parent that is an effort its own.
	parentOf := func(arc string) string { return tree.Above(tree.byID[tree.byKey[arc]].parent) }
	if !guardArcBriefsParent.Off() {
		for i := 0; i < len(list); i++ {
			if p := parentOf(list[i]); p != "" && !listed[p] {
				listed[p] = true
				list = append(list, p)
			}
		}
	}
	ids := make([]string, len(list))
	for i, arc := range list {
		ids[i] = tree.byKey[arc]
	}
	steps, err := arcSteps(ctx, q, ws, ids)
	if err != nil {
		return out, err
	}
	for i, arc := range list {
		b := api.ArcBrief{Key: arc, Parent: parentOf(arc), Steps: steps[ids[i]].all, StepsDone: steps[ids[i]].done}
		b.Title, b.Truncated = core.CutRunes(titles[arc], api.ArcBriefTitleMax)
		out.Briefs = append(out.Briefs, b)
	}
	return out, nil
}

// briefSteps is an arc's plan's steps and those done.
type briefSteps struct{ all, done int }

// arcSteps counts the plan's steps of each arc by id, in one read: its
// items, dropped ones left out.
func arcSteps(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]briefSteps, error) {
	out := map[string]briefSteps{}
	if len(ids) == 0 {
		return out, nil
	}
	live := " AND state <> '" + api.ItemDropped + "'"
	if guardArcBriefsSteps.Off() {
		live = ""
	}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id, state, COUNT(*) FROM item WHERE workspace_id = ? AND ticket_id IN ("+placeholders(len(ids))+")"+
		live+" GROUP BY ticket_id, state", append([]any{ws}, toAny(ids)...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, state string
		var n int
		if err := rows.Scan(&id, &state, &n); err != nil {
			return nil, err
		}
		c := out[id]
		c.all += n
		if state == api.ItemDone {
			c.done += n
		}
		out[id] = c
	}
	return out, rows.Err()
}

// ArcIndex is arc briefs by key, from one or more workspaces' ArcBriefs,
// for a read that lists only the arcs its shown rows name.
type ArcIndex map[string]api.ArcBrief

// Add indexes a's briefs.
func (x ArcIndex) Add(a ArcsOf) {
	for _, b := range a.Briefs {
		x[b.Key] = b
	}
}

// List is the briefs of arcs, each once in the order first named, then
// the parents of the efforts among them; an arc the index lacks is left
// out, and nil for none.
func (x ArcIndex) List(arcs []string) []api.ArcBrief {
	var out []api.ArcBrief
	listed := map[string]bool{}
	add := func(arc string) {
		if b, ok := x[arc]; ok && !listed[arc] {
			listed[arc] = true
			out = append(out, b)
		}
	}
	for _, a := range arcs {
		add(a)
	}
	if !guardArcBriefsParent.Off() {
		for i := 0; i < len(out); i++ {
			if p := out[i].Parent; p != "" {
				add(p)
			}
		}
	}
	return out
}
