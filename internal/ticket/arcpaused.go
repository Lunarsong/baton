package ticket

import (
	"context"
	"errors"
	"sync/atomic"

	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardPausedOutOfWIP = guard.Declare("paused_out_of_wip",
		"board.get's column counts and a column's WIP limit count the tickets under a paused arc")
	guardPausedNotFlagged = guard.Declare("paused_not_flagged",
		"the stale, unheld, stranded and idle flags mark tickets under a paused arc")
)

// HeldBy is the focus's word on paused work (arcs plan, sections 0 and 2;
// BAT-D22): of arcs, the nearest arcs of some of the workspace's tickets
// in its arc tree, each whose work a pause holds, with the paused arc that
// holds it. A smaller arc the pause excepts runs, and so do the arcs
// inside it.
type HeldBy func(ctx context.Context, q store.Queryer, ws int64, tree *ArcTree, arcs []string) (map[string]string, error)

var heldByHook atomic.Pointer[HeldBy]

// UseHeldBy registers the focus's paused work; internal/app wires it and
// refuses to start without it (arc_hook), and a workspace with an arc is
// not read for its board, its claim flags or a column's WIP limit without
// it (errNoHeldBy). A nil hook removes it.
func UseHeldBy(h HeldBy) {
	if h == nil {
		heldByHook.Store(nil)
		return
	}
	heldByHook.Store(&h)
}

// HeldByHook returns the registered paused work, or nil when there is none.
func HeldByHook() HeldBy {
	p := heldByHook.Load()
	if p == nil {
		return nil
	}
	return *p
}

// errNoHeldBy answers a read that counts paused work when no paused work
// is registered: it is refused, never answered with paused work counted
// (ruling R33).
var errNoHeldBy = errors.New("ticket: no focus paused work is registered, so paused work cannot be left out of the counts and flags")

// paused is the workspace's work under arcs, read by pausedWork.
type paused struct {
	nearest map[string]string // by ticket id, its nearest arc
	by      map[string]string // by ticket id, the paused arc holding it
	in      map[string]int    // by state, the tickets held there
}

// pausedWork reads each of the workspace's tickets' nearest arc, in the
// arc tree, and through the focus's HeldBy, the ones a pause holds: work
// by its nearest arc, and an arc, whose own work is planner work, by
// itself, as the claim check judges each.
func pausedWork(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config) (*paused, error) {
	arcType := cfg.ArcType()
	// The tree and every ticket under one, in one read.
	tree, err := readArcTree(ctx, q, ws, arcType, " OR parent_id IS NOT NULL")
	if err != nil {
		return nil, err
	}
	p := &paused{nearest: map[string]string{}, by: map[string]string{}, in: map[string]int{}}
	judged, seen := map[string]string{}, map[string]bool{}
	var arcs []string
	for _, id := range tree.ids {
		n := tree.byID[id]
		a := tree.Above(n.parent)
		if a != "" {
			p.nearest[id] = a
		}
		if n.typ == arcType {
			a = n.key
		}
		if a == "" {
			continue
		}
		if !seen[a] {
			seen[a] = true
			arcs = append(arcs, a)
		}
		judged[id] = a
	}
	if len(arcs) == 0 {
		return p, nil
	}
	hook := HeldByHook()
	if hook == nil {
		return nil, errNoHeldBy
	}
	byArc, err := hook(ctx, q, ws, tree, arcs)
	if err != nil {
		return nil, err
	}
	for id, a := range judged {
		if holder, ok := byArc[a]; ok {
			p.by[id] = holder
			p.in[tree.byID[id].state]++
		}
	}
	return p, nil
}

// anyWIP says whether any of cfg's columns has a WIP limit.
func anyWIP(cfg *workflow.Config) bool {
	for _, c := range cfg.Columns {
		if c.WIP > 0 {
			return true
		}
	}
	return false
}
