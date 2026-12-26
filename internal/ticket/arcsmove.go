package ticket

import (
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// arcs.move (BAT-231, BAT-D32, the owner's answer: "we want to allow
// agents propose in case it's disabled"): many arcs' moves in one
// command, each made as ticket.transition makes it alone, as a part of
// the command, with the caller's authority: its edge, guards, version,
// lease and rules. A move refused alone is named with its reason and the
// rest apply. An agent proposes it where its moves are a person's; the
// person approving sends the moves as proposed and names in skip the ones
// they untick, which only narrows what applies.

var (
	guardArcsMoveSkip = guard.Declare("arcs_move_skip",
		"an approval of arcs.move applies the moves its approver left out in skip")
	guardArcsMoveSkipListed = guard.Declare("arcs_move_skip_listed",
		"arcs.move takes a skip that names no move it carries, that leaves out every move, or that comes without a proposal")
	guardArcsMoveEach = guard.Declare("arcs_move_each",
		"one move of arcs.move refused alone refuses the command whole, so the moves that pass apply nothing")
	guardArcsMoveArcsOnly = guard.Declare("arcs_move_arcs_only",
		"arcs.move moves, or proposes moving, a ticket that is not an arc")
	guardArcsMoveOutcome = guard.Declare("arcs_move_outcome",
		"an approval of arcs.move keeps no outcome, so its proposal does not say which moves were made, skipped or refused")
)

// arcsTarget is arcs.move's: the keys its approver left out.
type arcsTarget struct {
	skip map[string]bool
}

func arcsMoveHandler() core.Write[api.ArcsMoveIn, arcsTarget, api.ArcsMoveOut] {
	return core.Write[api.ArcsMoveIn, arcsTarget, api.ArcsMoveOut]{
		Load: func(c *core.Cmd, in *api.ArcsMoveIn) (*arcsTarget, error) {
			b := &in.Body
			if p := movesTwice(b.Moves, "body."); p != nil {
				return nil, p
			}
			t := &arcsTarget{skip: map[string]bool{}}
			if len(b.Skip) == 0 {
				return t, nil
			}
			if !guardArcsMoveSkipListed.Off() {
				if b.Proposal == "" {
					return nil, problem.Validation("body.skip", "skip leaves out moves of a proposal being approved: send it with proposal, or leave the moves out of moves.")
				}
				carried := map[string]bool{}
				for _, m := range b.Moves {
					carried[m.Key] = true
				}
				for i, k := range b.Skip {
					if !carried[k] {
						return nil, problem.Validation(fmt.Sprintf("body.skip[%d]", i), fmt.Sprintf("skip names %s, which is none of the moves: it leaves out a move the proposal carries.", k))
					}
				}
			}
			for _, k := range b.Skip {
				t.skip[k] = true
			}
			if len(t.skip) >= len(b.Moves) && !guardArcsMoveSkipListed.Off() {
				p := problem.Validation("body.skip", "skip leaves out every move, so approving applies nothing.")
				p.Fix = "Deny the proposal instead (proposal.deny)."
				return nil, p
			}
			if guardArcsMoveSkip.Off() {
				t.skip = map[string]bool{}
			}
			return t, nil
		},
		Apply: func(c *core.Cmd, in *api.ArcsMoveIn, t *arcsTarget) (*api.ArcsMoveOut, error) {
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			out := &api.ArcsMoveOut{Moved: []api.ArcMoved{}}
			var refused []*problem.Problem
			// An approval keeps each move's outcome with its proposal, with
			// the state the arc stood in.
			ref := c.Proposal()
			kept := make([]api.ArcMoveOutcome, 0, len(in.Body.Moves))
			for i, m := range in.Body.Moves {
				o := api.ArcMoveOutcome{Key: m.Key}
				if ref != nil {
					if o.From, err = stateOf(c, m.Key); err != nil {
						return nil, err
					}
				}
				if t.skip[m.Key] {
					out.Skipped = append(out.Skipped, m.Key)
					o.Outcome = api.OutcomeSkipped
					kept = append(kept, o)
					continue
				}
				moved, p, err := arcMoveAlone(c, sp.Config.ArcType(), i, m)
				if err != nil {
					return nil, err
				}
				if p != nil {
					if guardArcsMoveEach.Off() {
						return nil, p
					}
					refused = append(refused, p)
					out.Refused = append(out.Refused, api.ArcMoveRefused{Key: m.Key, Code: p.Code, Detail: cutDetail(p.Detail)})
					o.Outcome, o.Code, o.Detail = api.OutcomeRefused, p.Code, cutDetail(p.Detail)
					kept = append(kept, o)
					continue
				}
				out.Moved = append(out.Moved, api.ArcMoved{Key: moved.Ticket.Key, State: m.To, Version: moved.Ticket.Version})
				out.EventSeq = moved.EventSeq
				// A project restored may have tickets wait on each other for
				// ever (BAT-287), or be placed nowhere, the focus being full
				// (BAT-294).
				for _, w := range moved.Warnings {
					if w.Code == WarnWaitLoop || w.Code == WarnFocusFull {
						w.Field = fmt.Sprintf("moves[%d].%s", i, w.Field)
						out.Warnings = append(out.Warnings, w)
					}
				}
				o.Outcome = api.OutcomeMade
				kept = append(kept, o)
			}
			if len(out.Moved) == 0 {
				return nil, noneApplies(refused, out.Refused)
			}
			if ref != nil && !guardArcsMoveOutcome.Off() {
				ref.Outcome = kept
			}
			return out, nil
		},
	}
}

// stateOf is the state key's ticket stands in, "" when the workspace
// holds it no longer.
func stateOf(c *core.Cmd, key string) (string, error) {
	tk, err := loadByKey(c.Ctx, c.Q, c.WS, key)
	if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return tk.State, nil
}

// arcMoveAlone makes move i as ticket.transition would make it alone, as
// a part of the command. A refusal of the move is p, and nothing of it is
// written: its stages before Apply write nothing. err is anything else,
// an error of its Apply included, which refuses the command whole.
func arcMoveAlone(c *core.Cmd, arcType string, i int, m api.ArcMove) (*api.TicketTransitionOut, *problem.Problem, error) {
	at := fmt.Sprintf("moves[%d].", i)
	refusal := func(err error) (*api.TicketTransitionOut, *problem.Problem, error) {
		if p := problem.As(err); p != nil && p.Status < 500 {
			return nil, p, nil
		}
		return nil, nil, err
	}
	tk, err := loadByKey(c.Ctx, c.Q, c.WS, m.Key)
	if err != nil {
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			q := problem.InvalidReference(fmt.Sprintf("%s names no ticket of %s.", m.Key, c.WSKey), "")
			q.Field = at + "key"
			return nil, q, nil
		}
		return nil, nil, err
	}
	if tk.Type != arcType && !guardArcsMoveArcsOnly.Off() {
		return nil, notArc(m.Key, at), nil
	}
	v := m.ExpectedVersion
	tin := &api.TicketTransitionIn{Key: m.Key, Body: api.TicketTransitionBody{ExpectedVersion: &v, To: m.To, Reason: m.Reason}}
	part, err := core.LoadPart(c, transitionHandler(), tin)
	if err != nil {
		return refusal(err)
	}
	part.Fields(func(f string) string { return at + f })
	if err := part.Authorize(); err != nil {
		return refusal(err)
	}
	if err := part.Version(); err != nil {
		return refusal(err)
	}
	var vs core.Violations
	part.Rules(&vs)
	if err := vs.Err(); err != nil {
		return refusal(err)
	}
	o, err := part.Apply()
	if err != nil {
		return nil, nil, err
	}
	out, ok := o.(*api.TicketTransitionOut)
	if !ok {
		return nil, nil, fmt.Errorf("arcs.move: %s's move answered %T", m.Key, o)
	}
	return out, nil, nil
}

// checkProposedArcsMove is arcs.move's proposed check (core
// ProposedCheck): each move is an arc of the workspace named once, and is
// checked as its own ticket.transition proposal is (checkProposedMove), so
// a batch proposes exactly the moves a proposal of one move may: an arc's
// move along a human-only edge into and out of no state awaiting a
// person. In the default arc workflow those are Shape this, the moves
// back and Drop, which need a reason.
func checkProposedArcsMove(c *core.Cmd, in any) ([]*problem.Problem, error) {
	m, ok := in.(*api.ArcsMoveIn)
	if !ok {
		return nil, fmt.Errorf("arcs.move's proposed input is %T", in)
	}
	if p := movesTwice(m.Body.Moves, ""); p != nil {
		return []*problem.Problem{p}, nil
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	var out []*problem.Problem
	for i, mv := range m.Body.Moves {
		at := fmt.Sprintf("moves[%d].", i)
		tk, err := loadByKey(c.Ctx, c.Q, c.WS, mv.Key)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			q := problem.InvalidReference(fmt.Sprintf("%s names no ticket of %s.", mv.Key, c.WSKey), "")
			q.Field = at + "key"
			out = append(out, q)
			continue
		}
		if err != nil {
			return nil, err
		}
		if tk.Type != sp.Config.ArcType() && !guardArcsMoveArcsOnly.Off() {
			p := problem.NotProposable(fmt.Sprintf("%s is not an arc: arcs.move moves arcs alone.", mv.Key))
			p.Fix = fmt.Sprintf("Propose its move with proposal.create of ticket.transition, with params.key %s.", mv.Key)
			p.Field = at + "key"
			out = append(out, p)
			continue
		}
		v := mv.ExpectedVersion
		ps, err := checkProposedMove(c, &api.TicketTransitionIn{Key: mv.Key, Body: api.TicketTransitionBody{ExpectedVersion: &v, To: mv.To, Reason: mv.Reason}})
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			out = append(out, renamed(p, at))
		}
	}
	return out, nil
}

// renamed is a copy of p whose fields are under prefix.
func renamed(p *problem.Problem, prefix string) *problem.Problem {
	q := *p
	if q.Field != "" {
		q.Field = prefix + q.Field
	}
	if len(q.Violations) > 0 {
		q.Violations = append([]problem.Violation(nil), q.Violations...)
		for i := range q.Violations {
			if q.Violations[i].Field != "" {
				q.Violations[i].Field = prefix + q.Violations[i].Field
			}
		}
	}
	return &q
}

// notArc refuses a move of a ticket that is not an arc.
func notArc(key, at string) *problem.Problem {
	p := problem.InvalidReference(fmt.Sprintf("%s is not an arc: arcs.move moves arcs alone.", key),
		fmt.Sprintf("Move it with ticket.transition (POST /v1/tickets/%s/transition).", key))
	p.Field = at + "key"
	return p
}

// movesTwice refuses moves naming an arc twice; prefix names the body.
func movesTwice(moves []api.ArcMove, prefix string) *problem.Problem {
	seen := map[string]int{}
	for i, m := range moves {
		if j, ok := seen[m.Key]; ok {
			return problem.Validation(fmt.Sprintf("%smoves[%d].key", prefix, i), fmt.Sprintf("%s is moved twice, at moves[%d] and moves[%d]: name each arc once.", m.Key, j, i))
		}
		seen[m.Key] = i
	}
	return nil
}

// cutDetail cuts a refused move's detail to 200 characters, so a reply
// naming 50 refusals keeps its budget.
func cutDetail(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:199]) + "…"
	}
	return s
}

// noneApplies refuses the command whole when every move it makes is
// refused, so an approval leaves its proposal pending as a single move's
// refusal does: one refusal as it is, several as the first's code with a
// violation for each move.
func noneApplies(ps []*problem.Problem, rs []api.ArcMoveRefused) *problem.Problem {
	if len(ps) == 0 {
		return problem.Validation("body.moves", "arcs.move made no move: every move was left out.")
	}
	if len(ps) == 1 {
		return ps[0]
	}
	p := *ps[0]
	lines := make([]string, len(rs))
	p.Violations = make([]problem.Violation, len(rs))
	for i, r := range rs {
		lines[i] = r.Key + " (" + r.Code + ")"
		p.Violations[i] = problem.Violation{Code: r.Code, Field: ps[i].Field, Detail: r.Key + ": " + r.Detail}
	}
	p.Detail = "None of the moves applies: " + strings.Join(lines, ", ") + "."
	p.Fix = "Read each violation: each is the move's refusal as ticket.transition would answer it alone."
	return &p
}
