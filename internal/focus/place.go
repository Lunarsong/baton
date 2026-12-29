package focus

import (
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
)

var (
	guardFinishedLeaves = guard.Declare("finished_leaves_focus",
		"an arc moved into a done or closed state keeps its place in the focus")
	guardFinishedMovesUp = guard.Declare("finished_moves_up",
		"with arc_finished move_up, a finished arc's place in Now stays free")
)

// PlaceArc is the placer ticket.transition reaches through the hook app
// wires (ticket.UsePlacer; R221 G12): an approval's place, or a reopen's
// at the top of Next, judged as focus.change judges a focus, and written
// in the move's own command. An arc entering Now takes at least 1, as
// focus.change gives it; one already there keeps its at least and at
// most. A focus that place makes invalid refuses the move, 422
// focus_invalid with its violations; a place the arc has already writes
// nothing. A finished arc leaves the focus (leave).
func PlaceArc(c *core.Cmd, arc, section string, rank int) (*ticket.Placement, error) {
	s, err := load(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	if section == ticket.PlaceFinished {
		return leave(c, s.f, arc)
	}
	reopen := section == ticket.PlaceReopened
	if reopen {
		section = SectionNext
	}
	b := placed(s.f, arc, section, rank)
	k, err := check(c.Ctx, c.Q, c.WS, c.WSKey, c.Now, &b, s.f)
	if err != nil {
		return nil, err
	}
	_, was := places(s.f)
	_, is := places(k.after)
	if was[arc] == is[arc] {
		return &ticket.Placement{}, nil
	}
	if reopen && slices.ContainsFunc(k.problems, func(v problem.Violation) bool { return v.Code == ProblemTooManyArcs }) {
		return notPlaced(s.f, arc), nil
	}
	if len(k.problems) > 0 {
		p := invalid(c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit}), c.WSKey, k.problems)
		// The web says both sentences in its own words (web/src/lib/problem.ts,
		// operationWords): change them there too.
		p.Detail = fmt.Sprintf("Placing %s at %s leaves the focus with %d %s.", arc, is[arc], len(k.problems), plural(len(k.problems), "problem", "problems"))
		p.Fix = "Make room with focus.change, or send the move with another place."
		return &ticket.Placement{Refusal: p}, nil
	}
	before, after, at := s.f, k.after, is[arc].String()
	return &ticket.Placement{Write: func(c *core.Cmd) error {
		_, _, err := write(c, nil, before, after, told(before, k), nil, arc, at, "")
		return err
	}}, nil
}

// notPlaced is a reopen's place when the focus names MaxArcs arcs already:
// the reopen is kept and its arc is not placed. The reply warns
// focus_full, for a person to place it by hand, and the focus's history
// records it in a version with no change, naming the arc in not_placed.
func notPlaced(before Focus, arc string) *ticket.Placement {
	return &ticket.Placement{
		Warning: &problem.Violation{Code: WarningFocusFull, Field: "focus", Detail: fmt.Sprintf(NotPlacedWords, arc)},
		Write: func(c *core.Cmd) error {
			_, _, err := write(c, nil, before, before, tellings{}, nil, "", "", arc)
			return err
		}}
}

// leave takes a finished arc out of the focus in its move's own command
// (R409): out of Now, Next or Paused, and out of a paused arc's
// exceptions, with Now's other rows, loose_at and the caps as they were.
// The system writes the version, with arc at "later", and the history
// reads the reason from the move before it. A removal never refuses the
// move, whatever the focus's other problems; an arc in no lane writes
// nothing. The place it frees in Now stays free unless the workspace's
// arc_finished is move_up (movedUp); a paused arc's open exceptions go to
// the top of Next (exceptsToNext).
func leave(c *core.Cmd, before Focus, arc string) (*ticket.Placement, error) {
	if _, was := places(before); was[arc].section == "" || guardFinishedLeaves.Off() {
		return &ticket.Placement{}, nil
	}
	b := placed(before, arc, SectionLater, 0)
	if err := exceptsToNext(c, before, arc, &b); err != nil {
		return nil, err
	}
	k, err := check(c.Ctx, c.Q, c.WS, c.WSKey, c.Now, &b, before)
	if err != nil {
		return nil, err
	}
	if up, err := movedUp(c, before, arc, b, k); err != nil {
		return nil, err
	} else if up != nil {
		k = up
	}
	return &ticket.Placement{Write: func(c *core.Cmd) error {
		_, _, err := write(c, core.System(""), before, k.after, told(before, k), nil, arc, SectionLater, "")
		return err
	}}, nil
}

// exceptsToNext puts a finished paused arc's exceptions that are still
// open at the top of Next in b, in their order (R409), for a person to
// move into Now, as R188 places a reopened arc; a closed one leaves with
// it. Next has no limit of its own, and MaxArcs counts a pause's
// exceptions already, so the move never takes the focus past it.
func exceptsToNext(c *core.Cmd, before Focus, arc string, b *api.FocusChangeBody) error {
	i := slices.IndexFunc(before.Paused, func(p Pause) bool { return p.Arc == arc })
	if i < 0 || len(before.Paused[i].Except) == 0 {
		return nil
	}
	cfg, err := config(c.Ctx, c.Q, c.WS)
	if err != nil {
		return err
	}
	except := before.Paused[i].Except
	arcs, err := refs(c.Ctx, c.Q, c.WS, c.WSKey, cfg, except)
	if err != nil {
		return err
	}
	var top []api.FocusPlace
	for _, e := range except {
		if r, ok := arcs[e]; ok && !r.Closed {
			top = append(top, api.FocusPlace{Arc: e})
		}
	}
	b.Next = append(top, b.Next...)
	return nil
}

// movedUp is a finished arc's leave b, checked as k, with the first open
// arc in Next moved up into Now, when the workspace's arc_finished is
// move_up (R409): at the end of Now, after the arcs already there and
// above a loose row that is last (as the Change focus page moves an arc
// into Now), so two arcs finishing one after the other move Next's first
// two up in Next's order; at least 1, as focus.change gives an arc
// entering Now. nil keeps the place free: the arc was not in Now, Next
// holds no open arc, or the move up would leave the focus with more
// problems than the leave alone.
func movedUp(c *core.Cmd, before Focus, arc string, b api.FocusChangeBody, k *checked) (*checked, error) {
	inNow := slices.ContainsFunc(before.Now, func(p Place) bool { return p.Arc == arc })
	if !inNow || len(b.Next) == 0 || !k.cfg.FinishedMovesUp() || guardFinishedMovesUp.Off() {
		return nil, nil
	}
	keys := make([]string, 0, len(b.Next))
	for _, p := range b.Next {
		keys = append(keys, p.Arc)
	}
	arcs, err := refs(c.Ctx, c.Q, c.WS, c.WSKey, k.cfg, keys)
	if err != nil {
		return nil, err
	}
	j := slices.IndexFunc(keys, func(key string) bool { return !arcs[key].Closed })
	if j < 0 {
		return nil, nil
	}
	up := b
	up.Next = slices.Delete(slices.Clone(b.Next), j, j+1)
	up.Now = append(slices.Clone(b.Now), api.FocusPlace{Arc: keys[j]})
	if b.LooseAt >= len(b.Now) {
		up.LooseAt = b.LooseAt + 1
	}
	ku, err := check(c.Ctx, c.Q, c.WS, c.WSKey, c.Now, &up, before)
	if err != nil || len(ku.problems) > len(k.problems) {
		return nil, err
	}
	return ku, nil
}

// placed is before as focus.change's body, with arc taken out of wherever
// it was listed and put at section: Now at rank from 1, past Now's end
// last, keeping its at least and at most when it was in Now; Next at rank
// from 1, last for rank 0 or past Next's end; or later, out of the focus.
// The loose-work row keeps the arcs that were ahead of it, and an arc put
// in its slot goes after it. A pause keeps its At (pausedAt).
func placed(before Focus, arc, section string, rank int) api.FocusChangeBody {
	b := api.FocusChangeBody{NowMax: before.NowMax, LooseAt: before.LooseAt}
	if before.Release != nil {
		b.Release = &api.FocusRelease{Name: before.Release.Name, Date: before.Release.Date}
	}
	own := api.FocusPlace{Arc: arc}
	for i, p := range before.Now {
		if p.Arc == arc {
			own.AtLeast, own.AtMost = p.AtLeast, p.AtMost
			if i < b.LooseAt {
				b.LooseAt--
			}
			continue
		}
		b.Now = append(b.Now, api.FocusPlace{Arc: p.Arc, AtLeast: p.AtLeast, AtMost: p.AtMost})
	}
	for _, p := range before.Next {
		if p.Arc != arc {
			b.Next = append(b.Next, api.FocusPlace{Arc: p.Arc})
		}
	}
	for _, p := range before.Paused {
		if p.Arc == arc {
			continue
		}
		except := slices.DeleteFunc(slices.Clone(p.Except), func(e string) bool { return e == arc })
		if len(except) == 0 {
			except = nil
		}
		b.Paused = append(b.Paused, api.FocusPause{Arc: p.Arc, Except: except})
	}
	switch section {
	case SectionNow:
		i := min(rank-1, len(b.Now))
		if i < b.LooseAt {
			b.LooseAt++
		}
		b.Now = slices.Insert(b.Now, i, own)
	case SectionNext:
		i := len(b.Next)
		if rank >= 1 && rank-1 < i {
			i = rank - 1
		}
		b.Next = slices.Insert(b.Next, i, api.FocusPlace{Arc: arc})
	}
	return b
}
