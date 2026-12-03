package ticket

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// item.make_tickets (R408): a ticket from each open step of an arc that
// no ticket is made from yet, titled from its step, the arc its parent and
// fields.from_item the step, each through ticket.create's own load, rules
// and apply. The steps are read under the write lock, so the command makes
// each once, whoever sends it and however often: a second call makes
// none. One broken rule refuses them all. A done or dropped arc makes none.

type makeTarget struct {
	arc   *Ref
	isArc bool
	steps []makeStep
}

// closed is a done or dropped arc, whose steps get no ticket, as a closed
// ticket takes no item. It is refused here, before any step's create is
// loaded, so ticket.create's own refusal of a closed arc's step
// (arcClosed, by the same closedCategory) never adds a second.
func (m *makeTarget) closed() bool {
	return closedCategory(m.arc.Category)
}

// makeStep is an open step with no ticket: its id, its number in the plan
// (the live steps', as the page numbers them) and the create made from it.
type makeStep struct {
	item string
	n    int
	in   *api.TicketCreateIn
	t    *target
}

// refusedOnce is item.make_tickets's one refusal when the tickets made
// from steps are refused: every step's create is judged by the same
// config, so the first step's problem stands for them all. It names the
// steps by number (counted past five) and the fields a ticket made from a
// step lacks, a required_one_of's sets worded as ticket.create words them,
// and its fix says both ways out; the create's fix_call, for one ticket,
// is dropped.
func refusedOnce(p *problem.Problem, refused []makeStep, arc string) *problem.Problem {
	q := *p
	q.FixCall = nil
	which := stepsWhich(refused)
	var missing []problem.Violation
	var names []string
	for _, x := range p.Violations {
		if x.Code == problem.CodeRequiredFieldsMissing && !slices.Contains(names, x.Field) {
			missing = append(missing, x)
			names = append(names, x.Field)
		}
	}
	if len(names) == 0 {
		q.Detail = fmt.Sprintf("No ticket is made from %s of %s: %s", which, arc, p.Detail)
		return &q
	}
	// The plain fields by name, joined by "and"; a required_one_of's sets
	// after them as ticket.create words them (withSets), each set's
	// missing fields as its violations name them.
	plain, oneOf := workflow.SplitOneOf(missing)
	plainNames := make([]string, len(plain))
	for i, x := range plain {
		plainNames[i] = x.Field
	}
	fields, them := core.AndList(plainNames), core.AndList(names)
	if len(plain) > 3 {
		fields = fmt.Sprintf("the %d fields violations lists", len(plain))
	}
	if len(names) > 1 {
		them = "them"
	}
	initial := refused[0].t.sp.Config.Workflow.Initial
	// What a ticket made from a step has: its title, and its goal where
	// the first state needs one, both the step's text.
	has := "its title alone"
	if refused[0].in.Body.Summary != nil {
		has = "its title and goal alone, both its step's text"
	}
	if len(oneOf) == 0 {
		q.Detail = fmt.Sprintf("No ticket is made from %s of %s: a ticket starts in %s, which needs %s, and one made from a step has %s.", which, arc, initial, fields, has)
		q.Fix = fmt.Sprintf("Make each ticket with ticket.create, its parent %s and fields.from_item its step, filling %s; or take %s off what %s requires in the config.", arc, fields, them, initial)
		return &q
	}
	// The sets' words hold commas and may hold a semicolon, so they end
	// each sentence.
	needs := withSets(fields, oneOf, oneOf[0].OneOf)
	q.Detail = fmt.Sprintf("No ticket is made from %s of %s: one made from a step has %s, and a ticket starts in %s, which needs %s.", which, arc, has, initial, needs)
	q.Fix = fmt.Sprintf("Take %s off what %s requires in the config, or make each ticket with ticket.create, its parent %s and fields.from_item its step, filling %s.", them, initial, arc, needs)
	return &q
}

// stepsWhich names steps by their number in the plan: "step 2", "steps 2
// and 3", or past five "6 steps".
func stepsWhich(steps []makeStep) string {
	if len(steps) > 5 {
		return fmt.Sprintf("%d steps", len(steps))
	}
	ns := make([]string, len(steps))
	for i, s := range steps {
		ns[i] = strconv.Itoa(s.n)
	}
	if len(ns) == 1 {
		return "step " + ns[0]
	}
	return "steps " + core.AndList(ns)
}

// titleViolations are the refused title warnings of the steps named, each
// detail led by its step's number, as the step's text is the title.
func titleViolations(named []makeStep) []problem.Violation {
	var vs []problem.Violation
	for _, s := range named {
		for _, x := range s.t.titleRefused.Violations {
			x.Detail = fmt.Sprintf("Step %d: %s", s.n, x.Detail)
			vs = append(vs, x)
		}
	}
	return vs
}

// titlesRefused is item.make_tickets's one refusal of an agent's tickets
// when a step's text, a ticket's title, names an issue in another tracker
// and agent checks say refuse (AgentRefused, read in create's Load): it
// names those steps, holds each one's warning, and makes no ticket.
func titlesRefused(named []makeStep, arc string) *problem.Problem {
	vs := titleViolations(named)
	which := stepsWhich(named)
	title := "the title of the ticket made from it"
	fix := fmt.Sprintf("Say the work in the text of %s and give the issue's address in its detail (item.update), then make the tickets again; or make its ticket with ticket.create, a title of its own, its parent %s and fields.from_item the step.", which, arc)
	if len(named) > 1 {
		title = "the titles of the tickets made from them"
		fix = fmt.Sprintf("Say the work in the text of %s and give each issue's address in its step's detail (item.update), then make the tickets again; or make their tickets with ticket.create, each with a title of its own, its parent %s and fields.from_item its step.", which, arc)
	}
	p := problem.New(vs[0].Code,
		fmt.Sprintf("No ticket is made from %s's steps: the text of %s, %s, names an issue outside Baton, and this workspace refuses an agent's write the agent checks find (agent_checks: refuse); nothing was stored.", arc, which, title), fix)
	p.Violations = vs
	return fitAgentRefusal(p)
}

// alsoTitles adds to a refusal of every step the steps an agent's ticket
// is refused for by its title too, with their warnings, so one refusal
// says both.
func alsoTitles(q *problem.Problem, named []makeStep) *problem.Problem {
	q.Detail += fmt.Sprintf(" The text of %s also names an issue outside Baton, which this workspace refuses from an agent (agent_checks: refuse).", stepsWhich(named))
	q.Violations = append(q.Violations, titleViolations(named)...)
	return q
}

// firstNeedsGoal says the first state of cfg's workflow requires a
// ticket's goal, which ticket.create refuses a create without
// (createSummaryRules).
func firstNeedsGoal(cfg *workflow.Config) bool {
	initial, ok := cfg.StateByName(cfg.Workflow.Initial)
	return ok && workflow.SummaryRequired() && contains(initial.RequiredFields, workflow.SummaryPrefix+"goal")
}

func makeTicketsHandler() core.Write[api.ItemMakeTicketsIn, makeTarget, api.ItemMakeTicketsOut] {
	create := createHandler()
	return core.Write[api.ItemMakeTicketsIn, makeTarget, api.ItemMakeTicketsOut]{
		Load: func(c *core.Cmd, in *api.ItemMakeTicketsIn) (*makeTarget, error) {
			ref, err := LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ObjectType, ref.ID, ref.Key)
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			m := &makeTarget{arc: ref, isArc: ref.Type == sp.forType("").ArcType()}
			if !m.isArc || m.closed() {
				return m, nil
			}
			// The live steps, open and done, numbered as the page numbers
			// them; only the open ones get a ticket. Where the first state
			// needs a goal, the step's text is the goal too, as baton step
			// ticket sends it.
			goal := firstNeedsGoal(&sp.Config)
			rows, err := c.Q.QueryContext(c.Ctx, "SELECT id, text, state FROM item WHERE workspace_id = ? AND ticket_id = ? AND state <> 'dropped' ORDER BY position, id",
				c.WS, ref.ID)
			if err != nil {
				return nil, err
			}
			var open []makeStep
			var ids []string
			for n := 1; rows.Next(); n++ {
				var id, text, state string
				if err := rows.Scan(&id, &text, &state); err != nil {
					rows.Close()
					return nil, err
				}
				if state == "open" {
					s := makeStep{item: id, n: n, in: &api.TicketCreateIn{WS: c.WSKey, Body: api.TicketCreateBody{Title: text, Parent: ref.Key, Fields: map[string]any{FieldFromItem: id}}}}
					if goal {
						s.in.Body.Summary = &api.SummaryFields{Goal: &text}
					}
					open = append(open, s)
					ids = append(ids, id)
				}
			}
			if err := rows.Close(); err != nil {
				return nil, err
			}
			made, err := StepTickets(c.Ctx, c.Q, c.WS, c.WSKey, ref, ids)
			if err != nil {
				return nil, err
			}
			for _, s := range open {
				if len(made[s.item]) > 0 && !guardMakeTicketsOnce.Off() {
					continue
				}
				if s.t, err = create.Load(c, s.in); err != nil {
					return nil, err
				}
				m.steps = append(m.steps, s)
			}
			return m, nil
		},
		Authorize: func(c *core.Cmd, _ *api.ItemMakeTicketsIn, m *makeTarget) error {
			for _, s := range m.steps {
				if err := create.Authorize(c, s.in, s.t); err != nil {
					return err
				}
			}
			return nil
		},
		Rules: func(c *core.Cmd, in *api.ItemMakeTicketsIn, m *makeTarget, v *core.Violations) {
			if !m.isArc {
				p := problem.InvalidReference(fmt.Sprintf("%s is no arc: tickets are made from an arc's steps.", in.Key),
					"Name an arc. To make a ticket under any other ticket, use ticket.create with it as the parent.")
				p.Field = "key"
				v.Add(p)
				return
			}
			if m.closed() {
				v.Add(problem.TicketClosed(fmt.Sprintf("%s is %s, a %s state: no ticket is made from its steps.", m.arc.Key, m.arc.State, m.arc.Category)))
				return
			}
			// Each step's create is judged on its own; the steps refused
			// alike give one refusal, not one each. An agent's ticket
			// refused for its title, the step's text, is named in it too.
			var first *problem.Problem
			var refused, named []makeStep
			for _, s := range m.steps {
				var sv core.Violations
				create.Rules(c, s.in, s.t, &sv)
				if ps := sv.Problems(); len(ps) > 0 {
					if first == nil {
						first = ps[0]
					}
					refused = append(refused, s)
				}
				if s.t.titleRefused != nil {
					named = append(named, s)
				}
			}
			switch {
			case first != nil && len(named) > 0:
				v.Add(alsoTitles(refusedOnce(first, refused, m.arc.Key), named))
			case first != nil:
				v.Add(refusedOnce(first, refused, m.arc.Key))
			case len(named) > 0:
				v.Add(titlesRefused(named, m.arc.Key))
			}
		},
		Apply: func(c *core.Cmd, _ *api.ItemMakeTicketsIn, m *makeTarget) (*api.ItemMakeTicketsOut, error) {
			out := &api.ItemMakeTicketsOut{Tickets: []api.StepTicket{}}
			for i, s := range m.steps {
				got, err := create.Apply(c, s.in, s.t)
				if err != nil {
					return nil, err
				}
				out.Tickets = append(out.Tickets, api.StepTicket{Key: got.Ticket.Key, Version: got.Ticket.Version, Item: s.item})
				out.EventSeq = got.EventSeq
				// Each ticket's warnings, as ticket.create gives them,
				// under its place in tickets.
				for _, x := range got.Warnings {
					x.Field = strings.TrimSuffix(fmt.Sprintf("tickets[%d].%s", i, x.Field), ".")
					out.Warnings = append(out.Warnings, x)
				}
			}
			return out, nil
		},
	}
}
