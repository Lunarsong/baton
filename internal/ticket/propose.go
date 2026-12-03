package ticket

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// A move's proposal (BAT-42, R244): an agent refused a move only because
// its edge is human-only proposes it, and a person approves it on the web
// by sending the move as proposed, under their own authority. A move
// along any other edge is the agent's own to make; a move into or out of a
// state that awaits a person is not proposable, since Approve already
// holds that state's approval.

// proposableMove is nil when the move from to to of the ticket key is
// proposable, else why not, with the way.
func proposableMove(cfg *workflow.Config, ws, key, from, to string) *problem.Problem {
	edge := cfg.Edge(from, to)
	// States in words by their labels (BAT-128); the fix names the moves'
	// list by the state's name, as config.get lists it.
	fromL, toL := cfg.StateLabel(from), cfg.StateLabel(to)
	var p *problem.Problem
	switch {
	case edge == nil:
		p = problem.NotProposable(fmt.Sprintf("No move leads from %s to %s, so none is proposable.", fromL, toL))
		p.Fix = fmt.Sprintf("config.get (GET /v1/workspaces/%s/config) lists the moves from %s; propose one whose edge is human-only.", ws, from)
	case !edge.Guards.HumanOnly:
		p = problem.NotProposable(fmt.Sprintf("Moving %s from %s to %s is not human-only, so it is not proposable: make the move yourself.", key, fromL, toL))
		p.Fix = fmt.Sprintf("Send ticket.transition (POST /v1/tickets/%s/transition) with this body.", key)
	case cfg.AwaitsHuman(from) || cfg.AwaitsHuman(to):
		st := toL
		if cfg.AwaitsHuman(from) {
			st = fromL
		}
		p = problem.NotProposable(fmt.Sprintf("%s awaits a person, so a move into or out of it is not proposable: Approve already holds %s's approval.", st, key))
		p.Fix = "Leave it to the person who approves it under Approve."
	default:
		return nil
	}
	p.Field = "to"
	return p
}

// checkProposedMove is ticket.transition's proposed check (core
// ProposedCheck): the move must be proposable, and the target's required
// fields and the edge's reason are checked as the approval will check
// them, so that a person is not shown a move the server would refuse.
func checkProposedMove(c *core.Cmd, in any) ([]*problem.Problem, error) {
	m, ok := in.(*api.TicketTransitionIn)
	if !ok {
		return nil, fmt.Errorf("ticket.transition's proposed input is %T", in)
	}
	// Another workspace's ticket: the proposal's place names it
	// (invalid_reference), and its number is not one of this workspace's.
	if prefix, _, ok := core.SplitTicketKey(m.Key); !ok || prefix != c.WSKey {
		return nil, nil
	}
	// As loadTarget reads it, without naming the ticket as the command's
	// target: the command is the proposal's.
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	tk, err := loadByKey(c.Ctx, c.Q, c.WS, m.Key)
	var nf *problem.Problem
	if errors.As(err, &nf) && nf.Code == problem.CodeNotFound {
		// The proposal's place names the ticket (invalid_reference).
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tpl, err := ticketTemplate(c, tk.ID)
	if err != nil {
		return nil, err
	}
	// The ticket's own type's workflow, as the move itself reads it
	// (loadTarget; R221): an arc's moves are the arc workflow's (BAT-137).
	sp.withArc(tk.Type)
	sp.withTemplate(tpl)
	b, key := &m.Body, tk.key(c.WSKey)
	if p := proposableMove(&sp.Config, c.WSKey, key, tk.State, b.To); p != nil {
		return []*problem.Problem{p}, nil
	}
	sum, err := loadSummary(c.Ctx, c.Q, c.WS, tk.ID)
	if err != nil {
		return nil, err
	}
	// review_by_other is judged on the reviews as the move will judge it;
	// a proposal carries no confirmation past it (proposal notProposable).
	review, err := reviewedByOther(c.Ctx, c.Q, c.WS, &sp.Config, tk)
	if err != nil {
		return nil, err
	}
	res := workflow.Evaluate(sp.Config, evalTicketWith(c.WSKey, tk, sum), workflow.Move{To: b.To, Fields: b.Fields, Reason: b.Reason},
		workflow.Mover{Kind: core.KindHuman, Web: true}, workflow.Facts{ReviewedByOther: review.actor != "", ReviewedBySession: review.session != ""})
	var missing []problem.Violation
	var names []string
	var out []*problem.Problem
	for _, v := range res.Violations {
		switch v.Code {
		case problem.CodeRequiredFieldsMissing:
			missing = append(missing, v)
			names = append(names, v.Field)
		case problem.CodeReviewRequired:
			p := problem.New(problem.CodeReviewRequired, v.Detail, reviewFix(c.Actor, res.Edge, ", then propose the move again"))
			p.Field = v.Field
			who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin", "member"}})
			p.WhoCan = &who
			out = append(out, p)
		}
	}
	// An arc's pictures (R378) and a ticket's step (BAT-183) are set with
	// ticket.update alone.
	if p := picturesOnMove(key, b.Fields); p != nil {
		out = append(out, core.OnApproval(p))
	}
	if p := fromItemOnMove(key, b.Fields); p != nil {
		out = append(out, core.OnApproval(p))
	}
	// The fields the move sets, checked by the move's own rules
	// (transitionRules): defined, within their types and limits, a
	// reference naming this ticket's entries, an immutable field unchanged
	// (BAT-131, R364).
	if !guardProposedFieldValues.Off() {
		refs, err := checkRefs(c, &sp.Config, tk.ID, b.Fields)
		if err != nil {
			return nil, err
		}
		for _, list := range [][]*problem.Problem{checkFields(&sp.Config, tk.Type, false, b.Fields), refs, checkImmutable(tpl, tk.Fields, b.Fields)} {
			for _, p := range list {
				out = append(out, core.OnApproval(p))
			}
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	p := problem.RequiredFieldsMissing(fmt.Sprintf("Moving %s to %s needs %s.", key, sp.Config.StateLabel(b.To), strings.Join(names, ", ")), missing, nil)
	p.Fix = "Propose the move again with them."
	p.Field = missing[0].Field
	return append([]*problem.Problem{p}, out...), nil
}

var guardProposedFieldValues = guard.Declare("proposed_field_values",
	"proposal.create of ticket.transition does not check the move's fields against their definitions, types and limits until it is approved")

// proposeWay is the way an agent's human_only leads with for a move it may
// propose (R244, BAT-155; core.ProposeWay): proposal.create of the move,
// with the ticket, the request's body as proposed, a placeholder for each
// field or reason the move needs that the body lacks (res, the move's
// verdict), and its version as sent (the ticket's, were it ever missing).
// The zero Way for anyone else, for an approval, and for a move that is
// not proposable, whose human_only keeps its fix.
func proposeWay(c *core.Cmd, cfg *workflow.Config, tk *row, b *api.TicketTransitionBody, res *workflow.Result) core.Way {
	key := tk.key(c.WSKey)
	if c.Actor.Kind != core.KindAgent || b.Proposal != "" || proposableMove(cfg, c.WSKey, key, tk.State, b.To) != nil {
		return core.Way{}
	}
	in := &api.TicketTransitionIn{Key: key, Body: *b}
	body, ok := in.ProposalBody().(api.TicketTransitionBody)
	if !ok {
		return core.Way{}
	}
	// A summary edit and a review's confirm are a person's own (R246), so
	// the proposal carries the move alone.
	body.Summary, body.ConfirmReview = nil, false
	if body.ExpectedVersion == nil {
		v := tk.Version
		body.ExpectedVersion = &v
	}
	body.Fields = maps.Clone(body.Fields)
	for _, v := range res.Violations {
		if v.Code != problem.CodeRequiredFieldsMissing || (len(v.OneOf) > 0 && !slices.Contains(v.OneOf[0], v.Field)) {
			continue
		}
		switch name, field := strings.CutPrefix(v.Field, "fields."); {
		case field:
			if body.Fields == nil {
				body.Fields = map[string]any{}
			}
			body.Fields[name] = "<" + v.Type + ">"
		case v.Field == "reason":
			body.Reason = "<" + v.Type + ">"
		}
	}
	reason := b.Reason
	if workflow.Blank(reason) {
		reason = ""
	}
	return core.ProposeWay(c.Actor, c.WSKey, "ticket.transition", map[string]string{"key": key}, body,
		fmt.Sprintf("%s:propose:%s:%d", key, b.To, *body.ExpectedVersion), reason)
}
