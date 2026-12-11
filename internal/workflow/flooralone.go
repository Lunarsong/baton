package workflow

import (
	"encoding/json"
	"slices"
	"strings"
)

// FloorAlone reports whether next changes cur only by lowering the
// human-only floor (ruling R444): FloorChanges lists at least one change,
// next raises none (FloorChanges the other way round lists nothing), and
// with the floor's own settings set aside the two configs are the same.
//
// The floor's settings are a move's human_only, a state's awaits_human, a
// field's writable_by, human_only_fields, a decision kind's authority
// (answerable_by, roles, delegable, auto_default, ratification and
// ratification_blocks), grants.finding_decline, answers_need_web,
// provisioning_grants and agents_may_save_docs, and the initial state where a change names it, in
// the ticket workflow and the arc workflow alike (R445).
// Moves are compared by from and to, states and kinds by name, so a
// reordered or split transition is no change of its own. What a change
// removes or adds (a move, a state, a field, a kind) is set aside on both
// sides: a removed state takes its own moves and its board column with it,
// and a removed field the required fields and field sets naming it (R445).
func FloorAlone(cur, next Config) bool {
	changes := FloorChanges(cur, next)
	if len(changes) == 0 || len(FloorChanges(next, cur)) > 0 {
		return false
	}
	curArc, nextArc := cur.ArcWorkflowOf(), next.ArcWorkflowOf()
	d := floorDrop{tickets: newWorkflowDrop(), arcs: newWorkflowDrop(), fields: map[string]bool{}, kinds: map[string]bool{}}
	for _, c := range changes {
		// A change to the arc workflow is keyed under arc_workflow (R445).
		sc, wd, curW, nextW := ticketFloor, &d.tickets, cur.Workflow, next.Workflow
		if strings.HasPrefix(c.At, arcFloor.at) {
			sc, wd, curW, nextW = arcFloor, &d.arcs, curArc, nextArc
		}
		switch at := strings.TrimPrefix(c.At, sc.at); {
		case c.At == sc.path+".initial":
			wd.initial = true
		case strings.HasPrefix(at, "moves."):
			if k := strings.TrimPrefix(at, "moves."); moveKeys(curW)[k] != moveKeys(nextW)[k] {
				wd.moves[k] = true
			}
		case strings.HasPrefix(at, "states."):
			if name := strings.TrimPrefix(at, "states."); !nextW.hasState(name) {
				wd.states[name] = true
			}
		case strings.HasPrefix(at, "fields.") && !strings.Contains(strings.TrimPrefix(at, "fields."), "."):
			d.fields[strings.TrimPrefix(at, "fields.")] = true
		case strings.HasPrefix(at, "decision_kinds.") && !strings.Contains(strings.TrimPrefix(at, "decision_kinds."), "."):
			d.kinds[strings.TrimPrefix(at, "decision_kinds.")] = true
		}
	}
	return string(floorless(cur, d)) == string(floorless(next, d))
}

// floorDrop is what FloorAlone sets aside on both sides: in each workflow,
// the tickets' and the arcs', the moves a change adds or removes, keyed
// from->to, the states it removes and the initial state when it names it;
// the fields it removes and the kinds it adds.
type floorDrop struct {
	tickets, arcs workflowDrop
	fields, kinds map[string]bool
}

type workflowDrop struct {
	moves, states map[string]bool
	initial       bool
}

func newWorkflowDrop() workflowDrop {
	return workflowDrop{moves: map[string]bool{}, states: map[string]bool{}}
}

func (w Workflow) hasState(name string) bool {
	_, ok := w.stateNamed(name)
	return ok
}

// moveKeys are w's moves, keyed from->to.
func moveKeys(w Workflow) map[string]bool {
	out := map[string]bool{}
	for _, t := range w.Transitions {
		for _, f := range t.From {
			out[f+"->"+t.To] = true
		}
	}
	return out
}

// keyedMoves are w's moves keyed from->to, each with its distinct edges
// without from and human_only, sorted; d's moves, and the moves of d's
// states, set aside.
func keyedMoves(w Workflow, d workflowDrop) map[string][]string {
	moves := map[string][]string{}
	for _, t := range w.Transitions {
		e := t
		e.From, e.Guards.HumanOnly = nil, false
		raw, _ := json.Marshal(e)
		for _, f := range t.From {
			k := f + "->" + t.To
			if d.moves[k] || d.states[f] || d.states[t.To] || slices.Contains(moves[k], string(raw)) {
				continue
			}
			moves[k] = append(moves[k], string(raw))
		}
	}
	for k := range moves {
		slices.Sort(moves[k])
	}
	return moves
}

// floorless is c without the floor's settings and without what d sets
// aside, as JSON in a stable order: in each workflow, moves keyed
// from->to, each with its distinct edges, and states in order; kinds and
// fields by name. The arc workflow is ArcWorkflowOf's, so one written out
// as the seed is the seed.
func floorless(c Config, d floorDrop) []byte {
	c = Normalise(c)
	kinds := map[string]DecisionKind{}
	for _, k := range c.DecisionKindList() {
		if d.kinds[k.Name] {
			continue
		}
		k.AnswerableBy, k.Roles, k.Delegable, k.AutoDefault, k.Ratification, k.RatificationBlocks = nil, nil, false, false, "", false
		kinds[k.Name] = k
	}
	moves := keyedMoves(c.Workflow, d.tickets)
	states := keptStates(c.Workflow.States, d.tickets.states, d.fields)
	arc := c.ArcWorkflowOf()
	arcMoves, arcStates := keyedMoves(arc, d.arcs), keptStates(arc.States, d.arcs.states, d.fields)
	if d.arcs.initial {
		arc.Initial = ""
	}
	cols := map[string]Column{}
	for name, col := range c.Columns {
		if !d.tickets.states[name] {
			cols[name] = col
		}
	}
	c.Columns = cols
	fields := map[string]Field{}
	for name, f := range c.Fields {
		if d.fields[name] {
			continue
		}
		f.WritableBy = ""
		fields[name] = f
	}
	c.Fields, c.HumanOnlyFields = fields, nil
	if c.Grants != nil {
		g := *c.Grants
		g.FindingDecline = nil
		c.Grants = &g
	}
	c.AnswersNeedWeb, c.ProvisioningGrants, c.AgentsMaySaveDocs = nil, nil, nil
	if d.tickets.initial {
		c.Workflow.Initial = ""
	}
	c.Workflow.States, c.Workflow.Transitions, c.DecisionKinds, c.ArcWorkflow = nil, nil, nil, nil
	raw, _ := json.Marshal(struct {
		Config     Config                  `json:"config"`
		Moves      map[string][]string     `json:"moves"`
		States     []State                 `json:"states"`
		Kinds      map[string]DecisionKind `json:"kinds"`
		ArcInitial string                  `json:"arc_initial"`
		ArcMoves   map[string][]string     `json:"arc_moves"`
		ArcStates  []State                 `json:"arc_states"`
	}{c, moves, states, kinds, arc.Initial, arcMoves, arcStates})
	return raw
}

// keptStates are states without awaits_human and without those gone, and
// with no required field or field set naming a field in fields: a removed
// state takes its board column, and a removed field the requirements
// naming it, as validation asks (R445).
func keptStates(states []State, gone, fields map[string]bool) []State {
	var out []State
	for _, s := range states {
		if gone[s.Name] {
			continue
		}
		s.AwaitsHuman = false
		s.RequiredFields = slices.DeleteFunc(slices.Clone(s.RequiredFields), func(f string) bool { return fields[f] })
		var sets [][]string
		for _, set := range s.RequiredOneOf {
			if set = slices.DeleteFunc(slices.Clone(set), func(f string) bool { return fields[f] }); len(set) > 0 {
				sets = append(sets, set)
			}
		}
		s.RequiredOneOf = sets
		out = append(out, s)
	}
	return out
}
