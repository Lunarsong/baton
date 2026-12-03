package focus

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"

	"baton/internal/core"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// ReadyFilter is the ready list's arc rule, which app wires into the
// ticket package (ticket.UseReadyFilter; R227's B1-G18). It judges an
// agent's ready list; a person's keeps every ticket as read, since a
// person's claim is never refused (slice 3's ruling 3). The tickets the
// agent's session holds stay: they are its work in hand. Of the rest it
// leaves out:
//   - an arc in To shape, a ready state at or before its plan's approval,
//     unless the agent's session holds the arcs permission at propose or
//     higher (R222, R231);
//   - once a focus is set, a ticket the focus holds from every agent, as
//     the claim check refuses it paused, not_approved, sent_back or
//     not_in_now: Now's work is offered, and planner work in Next or
//     Later (arcs plan, section 2's ticket.list row). A full or reserved
//     arc's work stays: its claim's refusal names the next ready ticket.
//
// Once a focus is set, every caller's list, a person's too, is in focus
// order inside each of ReadyMine's groups (placeOrder), and each ticket's
// why names its place (placeText). Before one is set the list is as read.
func ReadyFilter(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, list []ticket.Ready) ([]ticket.Ready, error) {
	if a == nil {
		return list, nil
	}
	agent := a.Kind != core.KindHuman
	s, err := load(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	if !agent && s.f.Version == 0 {
		return list, nil
	}
	ids := make([]string, 0, len(list))
	for _, r := range list {
		ids = append(ids, r.ID)
	}
	rows, err := readyRows(ctx, q, ws, ids)
	if err != nil {
		return nil, err
	}
	st := &arcState{ctx: ctx, q: q, ws: ws, f: s.f, cfg: cfg}
	shaper := agent && mayShape(a)
	out := make([]ticket.Ready, 0, len(list))
	for _, r := range list {
		t, ok := rows[r.ID]
		if !ok {
			out = append(out, r)
			continue
		}
		planner := t.typ == cfg.ArcType()
		judged := agent && !r.Held
		if judged && planner && !shaper && toShape(cfg, t.state) {
			continue
		}
		if s.f.Version > 0 {
			reason, arc, section, err := st.standing(t.key, t.parent, planner)
			if err != nil {
				return nil, err
			}
			if judged && reason != "" {
				continue
			}
			if planner && arc == "" {
				// An arc no listed arc is above is Later, as judge places
				// work under one.
				section, arc = SectionLater, t.key
			}
			_, rank := Where(s.f, arc)
			r.Order = placeOrder(section, rank)
			r.Why += "; " + placeText(section, rank, arc)
		}
		out = append(out, r)
	}
	if s.f.Version > 0 {
		slices.SortStableFunc(out, func(x, y ticket.Ready) int {
			return cmp.Or(cmp.Compare(readyGroup(x), readyGroup(y)), cmp.Compare(x.Order, y.Order))
		})
	}
	return out, nil
}

// readyGroup is r's group of ReadyMine's three, in their order: held by
// the caller's session, active, ready.
func readyGroup(r ticket.Ready) int {
	switch {
	case r.Held:
		return 0
	case r.Active:
		return 1
	}
	return 2
}

// placeOrder is a place's order in a ready list, lower first, below
// ticket.ReadyOrders: Now's rows by rank, loose work before the arc at
// its rank (Where), then Next's arcs by rank, the paused, then Later. A
// focus holds at most 50 arcs (CMA-G5), so a rank is below 128.
func placeOrder(section string, rank int) int {
	switch section {
	case SectionLoose:
		return 2 * rank
	case SectionNow:
		return 2*rank + 1
	case SectionNext:
		return 256 + rank
	case SectionPaused:
		return 512 + rank
	}
	return 768
}

// placeText is the place a ready row's why names after its text (arcs
// plan, section 2's ticket.list row), at most ticket.WhyPlaceBytes with
// its "; ": "Now #1, PA-20", "Now #2, loose work", "Next #1, PA-30",
// "Paused, PA-5" (in a person's list) or "Later, PA-40".
func placeText(section string, rank int, arc string) string {
	switch section {
	case SectionLoose:
		return "Now #" + strconv.Itoa(rank) + ", loose work"
	case SectionNow:
		return "Now #" + strconv.Itoa(rank) + ", " + arc
	case SectionNext:
		return "Next #" + strconv.Itoa(rank) + ", " + arc
	case SectionPaused:
		return "Paused, " + arc
	}
	return "Later, " + arc
}

// ArcPlace is the ticket package's arc place (ticket.UseArcPlace; arcs
// plan, section 5's arc block), wired by internal/app: of arcs, the
// nearest arc above a ticket and then each above it, the first the focus
// lists, at its place as placeText words it; "Later, <nearest>" when the
// focus lists none of them, as judge places such work. Before any focus
// is set there is no place, as ReadyFilter adds none then (R245, B1-G29).
func ArcPlace(ctx context.Context, q store.Queryer, ws int64, arcs []string) (string, error) {
	if len(arcs) == 0 {
		return "", nil
	}
	s, err := load(ctx, q, ws)
	if err != nil || s.f.Version == 0 {
		return "", err
	}
	for _, a := range arcs {
		if Listed(s.f, a) {
			section, rank := Where(s.f, a)
			return placeText(section, rank, a), nil
		}
	}
	return placeText(SectionLater, 0, arcs[0]), nil
}

// HeldBy is the ticket package's paused work (ticket.UseHeldBy; arcs
// plan, sections 0 and 2; BAT-D22), wired by internal/app: of arcs, each
// whose work the focus holds paused, walked up in tree to the first arc
// the focus lists as the claim check walks, with that paused arc. A
// pause's excepted smaller arc runs, and so do the arcs inside it. With
// no tree it fails closed, with an error (R245).
func HeldBy(ctx context.Context, q store.Queryer, ws int64, tree *ticket.ArcTree, arcs []string) (map[string]string, error) {
	if tree == nil {
		return nil, errors.New("focus: paused work was asked for without the workspace's arc tree")
	}
	s, err := load(ctx, q, ws)
	if err != nil || len(s.f.Paused) == 0 {
		return nil, err
	}
	st := &arcState{ctx: ctx, q: q, ws: ws, f: s.f, tree: tree}
	out := map[string]string{}
	for _, a := range arcs {
		arc, err := st.listed(a)
		if err != nil {
			return nil, err
		}
		if section, _ := Where(s.f, arc); arc != "" && section == SectionPaused {
			out[a] = arc
		}
	}
	return out, nil
}

// readyRow is what the filter reads of a ticket.
type readyRow struct{ key, typ, state, parent string }

// readyRows reads the key, type, state and parent id of the tickets with
// ids.
func readyRows(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]readyRow, error) {
	out := map[string]readyRow{}
	if len(ids) == 0 {
		return out, nil
	}
	var wsKey string
	if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&wsKey); err != nil {
		return nil, err
	}
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT id, number, type, state, parent_id FROM ticket WHERE workspace_id = ? AND id IN (?"+
		strings.Repeat(", ?", len(ids)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int64
		var r readyRow
		var parent sql.NullString
		if err := rows.Scan(&id, &n, &r.typ, &r.state, &parent); err != nil {
			return nil, err
		}
		r.key, r.parent = wsKey+"-"+strconv.FormatInt(n, 10), parent.String
		out[id] = r
	}
	return out, rows.Err()
}

// toShape says an arc in state waits to be shaped: a ready state of the
// arc workflow at or before its plan's approval (To shape).
func toShape(cfg *workflow.Config, state string) bool {
	for _, s := range cfg.ArcWorkflowOf().States {
		if s.Name == state {
			return s.Category == workflow.CategoryReady && planHeld(cfg, state)
		}
	}
	return false
}

// mayShape says agent a's session holds the arcs permission at propose
// or higher, each level including those below it (ruling 6). It reads the
// session's token scopes, as stage 2a does (R231), so a level changed on
// the connection applies from the agent's next session. An agent with no
// scope list may not shape: the check fails closed (R232).
func mayShape(a *core.Actor) bool {
	for _, l := range []registry.Scope{registry.ArcsPropose, registry.Arcs, registry.ArcsApprove} {
		if slices.Contains(a.Scopes, l.String()) {
			return true
		}
	}
	return false
}
