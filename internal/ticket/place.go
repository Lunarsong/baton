package ticket

import (
	"errors"
	"fmt"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// Placement is the focus's verdict on an arc's new place, judged when
// ticket.transition loads and written in its Apply, in the same command
// (arcs plan, section 2; R221 G12). Refusal is 422 focus_invalid with the
// focus's violations when the focus the place makes is invalid; else
// Write writes the focus version, and is nil when the place changes
// nothing. Warning, with Write, keeps the move and says what the place
// did not do: a reopen into a full focus leaves its arc unplaced.
type Placement struct {
	Refusal *problem.Problem
	Write   func(c *core.Cmd) error
	Warning *problem.Violation
}

// WarnFocusFull is the code of the Warning of a reopen into a full focus.
const WarnFocusFull = "focus_full"

// Placer places arc in its workspace's focus: section "now" at rank from
// 1, past Now's end last; "next" at rank from 1, or last for rank 0;
// "later", out of the focus; PlaceReopened, the top of Next unless the
// focus is full; or PlaceFinished, out of the focus.
type Placer func(c *core.Cmd, arc, section string, rank int) (*Placement, error)

var placer atomic.Pointer[Placer]

// UsePlacer registers the focus's placer; internal/app wires it and
// refuses to start without it (arc_hook), and a move that places an arc
// is refused rather than made without it (errNoPlacer). A nil placer
// removes it.
func UsePlacer(p Placer) {
	if p == nil {
		placer.Store(nil)
		return
	}
	placer.Store(&p)
}

// ArcPlacer returns the registered placer, or nil when there is none.
func ArcPlacer() Placer {
	p := placer.Load()
	if p == nil {
		return nil
	}
	return *p
}

// errNoPlacer answers a move that places an arc when no placer is
// registered: the move is refused, never made without its focus version
// (ruling R33).
var errNoPlacer = errors.New("ticket: no focus placer is registered, so an arc's place cannot be written with its move")

// PlaceFinished is the placer's section for an arc that moves into a done
// or closed state: out of the focus, as the system, never refused (R409).
const PlaceFinished = "finished"

// PlaceReopened is the placer's section for a reopened arc: the top of
// Next, or no place, with a warning, when the focus names its most arcs.
const PlaceReopened = "reopened"

// arcPlace is where a move puts an arc in the focus (arcs plan, section
// 2), read from the arc workflow's shape: a plan's approval, the move out
// of the arcs approvers' state into an open one that is not a move back,
// at the place it carries, if any (guard approve_place_atomic refuses the
// move with a place the focus refuses); Reopen, out of a done state into
// an open one, at the top of Next (R188; guard reopen_place), or nowhere
// when the focus is full (PlaceReopened); Restore, out of a closed state
// into an active one past shaping (Building), as a reopen is (BAT-D45;
// guard restore_place), while a restore to Idea, To shape or Shaping
// places nowhere, as entering that state does; a move from
// an open state into a done or closed one, out of the focus
// (PlaceFinished, R409). place on any other move is refused, as the
// schema's refusal names it.
func arcPlace(c *core.Cmd, cfg *workflow.Config, tk *row, b *api.TicketTransitionBody, res *workflow.Result) (*Placement, error) {
	if res.Edge == nil {
		return nil, nil
	}
	from, _ := cfg.StateByName(tk.State)
	to, _ := cfg.StateByName(b.To)
	open := to.Category != workflow.CategoryDone && to.Category != workflow.CategoryClosed
	wasOpen := from.Category != workflow.CategoryDone && from.Category != workflow.CategoryClosed
	arc := tk.Type == cfg.ArcType()
	section, rank, err := parsePlace(b.Place)
	if err != nil {
		return nil, err
	}
	switch {
	case arc && open && from.Approvers == workflow.ApproversArcs && !res.HumanOnly:
		if b.Place == "" {
			return nil, nil
		}
	case b.Place != "":
		return nil, problem.Validation("place", fmt.Sprintf(
			"place goes only with an arc's plan approval; moving %s from %s to %s is not one. Fix: send the move without place.", tk.key(c.WSKey), tk.State, b.To))
	case arc && open && from.Category == workflow.CategoryDone && !guardReopenPlace.Off():
		section, rank = PlaceReopened, 1
	case arc && from.Category == workflow.CategoryClosed && to.Category == workflow.CategoryActive && to.Name != shapingState && !guardRestorePlace.Off():
		section, rank = PlaceReopened, 1
	case arc && !open && wasOpen:
		section, rank = PlaceFinished, 0
	default:
		return nil, nil
	}
	p := ArcPlacer()
	if p == nil {
		return nil, errNoPlacer
	}
	return p(c, tk.key(c.WSKey), section, rank)
}
