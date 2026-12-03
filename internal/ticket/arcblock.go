package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// ArcBlockBudget is a child's arc block's budget in bytes, and
// ArcBlockText each of its texts' (arcs plan, section 5; CMA-G1; R238).
const ArcBlockBudget, ArcBlockText = 460, 120

// ArcPlace is the focus's word for where the work under an arc stands
// (arcs plan, section 5's arc block): arcs is the nearest arc's key, then
// each arc's above it, nearest first; the place is the first of them the
// focus lists, as a ready row's why names it ("Now #1, PA-20", "Next #2,
// PA-30", "Paused, PA-5"), or "Later, <nearest>" when it lists none.
type ArcPlace func(ctx context.Context, q store.Queryer, ws int64, arcs []string) (string, error)

var arcPlaceHook atomic.Pointer[ArcPlace]

// UseArcPlace registers the focus's arc place; internal/app wires it and
// refuses to start without it (arc_hook), and a ticket with an arc above
// it is not read without it (errNoArcPlace). A nil place removes it.
func UseArcPlace(p ArcPlace) {
	if p == nil {
		arcPlaceHook.Store(nil)
		return
	}
	arcPlaceHook.Store(&p)
}

// ArcPlaceHook returns the registered arc place, or nil when there is none.
func ArcPlaceHook() ArcPlace {
	p := arcPlaceHook.Load()
	if p == nil {
		return nil
	}
	return *p
}

// errNoArcPlace answers a read of a ticket with an arc above it when no
// arc place is registered: it is refused, never answered with an arc block
// whose place went unread (ruling R33). A block names no place only when
// the registered arc place answers none, before any focus is set.
var errNoArcPlace = errors.New("ticket: no focus arc place is registered, so a ticket's arc block cannot name its place")

// arcBlock is r's arc block (arcs plan, sections 2 and 5; CMA-G1; R238),
// or nil when no arc is above it: the nearest arc's key, its goal's first
// line, its no-gos one to a line, the done-when of the plan item r was
// made from (left out when none), and the focus place of the work under
// it, each text cut to ArcBlockText bytes and the block held within
// ArcBlockBudget. An arc's own block is the arc's above it.
func arcBlock(ctx context.Context, q store.Queryer, ws int64, sp *space, r *row) (*api.SnapshotArc, error) {
	arcType := sp.forType("").ArcType()
	var arcs []string
	nearest := ""
	next := r.ParentID
	for steps := 0; next != "" && steps < maxArcWalk; steps++ {
		var typ string
		var number int64
		var up sql.NullString
		if err := q.QueryRowContext(ctx, "SELECT type, number, parent_id FROM ticket WHERE workspace_id = ? AND id = ?", ws, next).
			Scan(&typ, &number, &up); err != nil {
			return nil, err
		}
		if typ == arcType {
			if nearest == "" {
				nearest = next
			}
			arcs = append(arcs, sp.Key+"-"+strconv.FormatInt(number, 10))
		}
		next = up.String
	}
	if nearest == "" {
		return nil, nil
	}
	place := ArcPlaceHook()
	if place == nil {
		return nil, errNoArcPlace
	}
	b := &api.SnapshotArc{Key: arcs[0]}
	var goal sql.NullString
	var fields string
	if err := q.QueryRowContext(ctx, `SELECT s.goal, t.fields FROM ticket t
		LEFT JOIN summary s ON s.workspace_id = t.workspace_id AND s.ticket_id = t.id
		WHERE t.workspace_id = ? AND t.id = ?`, ws, nearest).Scan(&goal, &fields); err != nil {
		return nil, err
	}
	b.Goal, _, _ = strings.Cut(goal.String, "\n")
	var f map[string]any
	_ = json.Unmarshal([]byte(fields), &f)
	if lines, ok := f[FieldNoGos].([]any); ok {
		s := make([]string, 0, len(lines))
		for _, l := range lines {
			if t, ok := l.(string); ok {
				s = append(s, t)
			}
		}
		b.NoGos = strings.Join(s, "\n")
	}
	if item, ok := r.Fields[FieldFromItem].(string); ok {
		var done sql.NullString
		err := q.QueryRowContext(ctx, "SELECT done_when FROM item WHERE workspace_id = ? AND id = ?", ws, item).Scan(&done)
		if err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		b.DoneWhen = done.String
	}
	var err error
	if b.Place, err = place(ctx, q, ws, arcs); err != nil {
		return nil, err
	}
	fitArcBlock(b)
	return b, nil
}

// fitArcBlock cuts each of b's texts to ArcBlockText bytes, then, while
// the block is over ArcBlockBudget, the goal's line and then the no-gos
// from the last line back, each to what the budget leaves it (R245, B1-G28):
// the goal reads whole on the arc itself. A cut text ends in "…". The
// key, the done-when and the place are never cut to hold the block.
func fitArcBlock(b *api.SnapshotArc) {
	for _, t := range []*string{&b.Goal, &b.NoGos, &b.DoneWhen} {
		*t, _ = core.CutText(*t, ArcBlockText)
	}
	for _, t := range []*string{&b.Goal, &b.NoGos} {
		over := core.EncodedLen(b) - ArcBlockBudget
		if over <= 0 {
			return
		}
		*t, _ = core.CutText(*t, max(strLen(*t)-2-over, len(core.Ellipsis)))
	}
}
