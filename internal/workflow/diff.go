package workflow

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"baton/internal/guard"
	"baton/internal/problem"
)

// The workflow editor's pure parts (slice 2d plan, sections 2 and 10): a
// config's changes keyed by state key and move, the problems a state map
// and the occupied states raise, and the warnings that never refuse.

// StateMap maps each removed state to the kept state its tickets move to
// (config.change's and config.validate's state_map).
type StateMap map[string]string

// Change is one keyed difference between two configs: Path names a state
// or a move by key, never by array index ("states.in-review.label"). A
// removed state's change lists the moves removed with it, by from and to,
// and one edit to a rule that several moves share lists every one of them,
// Path's own first; they are not changes of their own (2d.md, "How changes
// are counted"). A path of the arc workflow has arc_workflow. before the
// ticket workflow's own (arc_workflow.moves.idea->to-shape.label).
type Change struct {
	Path   string `json:"path" example:"states.in-review.label" doc:"What changed: a state or a move by key, or a section of the config by name; an arc workflow's under arc_workflow. (arc_workflow.states.<name>, arc_workflow.moves.<from>-><to>); a state's approve_to, the state its Approve leads to, empty for no Approve, when a new order, a move or a rule changed that; a move's coordinator_power, the coordinator power that lets a coordinator make that people-only move, empty while none does, when a new order, a category or an approval changed that, or the move is new; arc_workflow itself, default or own, when the config starts or stops writing that workflow out"`
	Before string `json:"before" doc:"The stored value, empty for none: a text or a number as it is, a rule's list or object and a section as JSON. In a change over 200 characters only what differs: a text or a list leaves out what both sides share at its start and end, each marked with an ellipsis, and an object the members that are the same"`
	After  string `json:"after" doc:"The proposed value, as before is written"`
	// With is what an added or removed state or move is made with, each
	// setting by the name a change to it has after the state's or the
	// move's path.
	With []Setting `json:"with,omitempty" doc:"On a state or a move added or removed: its settings, each by the name a change to it has after the path; absent for a move with no label and no rule"`
	// Cut marks a change that the page had no room for whole.
	Cut   bool     `json:"cut,omitempty" doc:"The change is too long for the page: before, after and with are cut, and what differs goes on past them"`
	Moves []string `json:"moves,omitempty" example:"in-review->in-progress" doc:"The moves the change covers, by from and to, listed here and not counted as changes. On a removed state's change: the moves removed with it. On a change to a rule that several moves share: every move it is made on, path's own first, with the same before and after on each, and so for a coordinator_power that several moves gain or lose; absent when it is made on path's move alone"`
}

// Setting is one setting of a state or a move that a change adds or
// removes: guards.human_only, true.
type Setting struct {
	Name  string `json:"name" example:"guards.human_only" doc:"The setting, as a change's path names it; a state's after is the state before it in the order, empty for the first"`
	Value string `json:"value" example:"true"`
}

// The config_invalid violation codes a state map and the occupied states
// raise (slice 2d plan, section 2). approval_no_exit keeps 2c's code.
const (
	ProblemStateInUse    = "state_in_use"
	ProblemRemapInvalid  = "remap_invalid"
	ProblemRemapTerminal = "remap_terminal"
	ProblemRemapTooLarge = "remap_too_large"
	ProblemCategoryInUse = "category_in_use"
	ProblemDeadEndInUse  = "dead_end_in_use"
	MaxRemapPerCommand   = 1000
	MaxStates, MaxMoves  = 50, 500
	MaxStateLabel        = 40
	MaxStateDescription  = 500
)

// The warning codes: allowed, but worth a look (slice 2d plan, section 2).
const (
	WarnUnreachable         = "state_unreachable"
	WarnDeadEnd             = "dead_end"
	WarnOverWIP             = "wip_below_count"
	WarnRequiredFieldsAdded = "required_fields_added"
	WarnApproveIntoDone     = "approve_into_done"
	// WarnFloorLowered names a change that lowers the human-only floor:
	// what agents gain, in plain words (ruling R398; FloorWarnings).
	WarnFloorLowered = "floor_lowered"
	// WarnShapeMoveMissing names the move agents_may_shape opens, idea to
	// to-shape by state name, when the arc workflow in force has none.
	WarnShapeMoveMissing = "shape_move_missing"
	// WarnCoordinatorMoveAdded names a people-only move the change adds
	// while coordinators are named, and the coordinator power it falls
	// under (CoordinatorMovesAdded).
	WarnCoordinatorMoveAdded = "coordinator_move_added"
	// WarnClosedWithoutExit names a closed state of the ticket workflow
	// with no move out while coordinators are named: a coordinator's close
	// into it has no undo (ExitWarnings).
	WarnClosedWithoutExit = "closed_without_exit"
	// WarnRestoreMoveMissing is closed_without_exit's arc case: a closed
	// state of the arc workflow in force with no move out, so a dropped
	// project has no Restore (ExitWarnings).
	WarnRestoreMoveMissing = "restore_move_missing"
)

var (
	guardDiffKeyed = guard.Declare("diff_keyed",
		"the editor's preview keys a state's changes by array index, so a reordered config reads as every state changed")
	guardStateMapRequired = guard.Declare("state_map_required",
		"a state that holds tickets may be removed with no state map entry, leaving them in a state the workflow no longer has")
	guardRemapTerminal = guard.Declare("remap_terminal",
		"a state map may move tickets across the line between open and done or closed, closing or reopening them with no move")
	guardDeadEndInUse = guard.Declare("dead_end_in_use",
		"an open state that holds tickets may be left with no move out, so its tickets can never move again")
)

// terminal reports whether a category is past the line between open and
// done or closed.
func terminal(category string) bool {
	return category == CategoryDone || category == CategoryClosed
}

// Diff lists the keyed changes from old to new: the ticket workflow's, then
// every other section as its JSON, then the arc workflow's in force, keyed
// as the ticket workflow's are under arc_workflow. A workflow's changes are
// the states added and removed, with their settings, each kept state's
// members, the order of the kept states, the initial state, where Approve
// leads from a state that awaits one, when that changed, the people-only
// moves a coordinator can now or no longer make (coordinatorMoves), and each
// move added or removed, with its rule, or changed, by from and to (a move
// removed with a state listed in that state's change, not as its own, and
// the same edit to a rule that several moves share listed once, with its
// moves).
func Diff(old, new Config) []Change {
	out := workflowChanges(old, new, "")
	ob, nb := members(old), members(new)
	for _, m := range []map[string]string{ob, nb} {
		delete(m, "workflow")
		delete(m, "columns")
		delete(m, "arc_workflow")
	}
	for _, name := range union(ob, nb) {
		if ob[name] != nb[name] {
			out = append(out, Change{Path: name, Before: ob[name], After: nb[name]})
		}
	}
	arcs := workflowChanges(arcOf(old), arcOf(new), arcAt)
	// A config that writes its arc workflow out keeps it when Baton's
	// default changes: said when no other change of it is.
	if was, is := ownArc(old), ownArc(new); was != is && (is == arcDefault || len(arcs) == 0) {
		out = append(out, Change{Path: "arc_workflow", Before: was, After: is})
	}
	return append(out, arcs...)
}

// arcAt is what the paths of the arc workflow's changes and warnings start
// with.
const arcAt = "arc_workflow."

// Whose the arc workflow in force is: Baton's default, or the config's own.
const (
	arcDefault = "default"
	arcOwn     = "own"
)

func ownArc(c Config) string {
	if c.ArcWorkflow == nil {
		return arcDefault
	}
	return arcOwn
}

// arcOf is c with the arc workflow in force as its workflow; the board's
// columns are not its own.
func arcOf(c Config) Config {
	arc := *c.ForType(c.ArcType())
	arc.Columns = nil
	return arc
}

// workflowChanges lists the changes to one workflow, each path under at.
func workflowChanges(old, new Config, at string) []Change {
	var out []Change
	add := func(path, before, after string, with ...Setting) {
		if before != after {
			out = append(out, Change{Path: at + path, Before: before, After: after, With: with})
		}
	}
	key := func(i int, name string) string {
		if guardDiffKeyed.Off() {
			return fmt.Sprintf("workflow.states[%d]", i)
		}
		return "states." + name
	}
	for i, s := range new.Workflow.States {
		o, ok := old.StateByName(s.Name)
		p := key(i, s.Name)
		if !ok {
			add(p, "", s.Name, madeWith(new, i)...)
			continue
		}
		was := stateMembers(old, o)
		for j, m := range stateMembers(new, s) {
			add(p+"."+m.Name, was[j].Value, m.Value)
		}
	}
	// A removed state's change, by name: each move removed with it is
	// listed there, under the first of its ends removed in old's order.
	gone := map[string]int{}
	for i, s := range old.Workflow.States {
		if _, ok := new.StateByName(s.Name); !ok {
			gone[s.Name] = len(out)
			add(key(i, s.Name), s.Name, "", madeWith(old, i)...)
		}
	}
	under := func(move string) (int, bool) {
		from, to, _ := strings.Cut(move, "->")
		i, okFrom := gone[from]
		j, okTo := gone[to]
		if okTo && (!okFrom || j < i) {
			i = j
		}
		return i, okFrom || okTo
	}
	add("states.order", strings.Join(kept(old, new), ", "), strings.Join(kept(new, old), ", "))
	initial := "workflow.initial"
	if at != "" {
		initial = "initial"
	}
	add(initial, old.Workflow.Initial, new.Workflow.Initial)
	for _, s := range new.Workflow.States {
		if was, is, ok := approveMoved(old, new, s.Name); ok {
			add("states."+s.Name+".approve_to", was, is)
		}
	}
	out = append(out, coordinatorMoves(old, new, at)...)

	// Moves share a rule when one edge of old defines them, as the editor
	// says it: an edit is one change on all of those that get its value.
	type edit struct {
		edge          int
		member, after string
	}
	type listed struct {
		at    int
		first string
	}
	edge, made := edges(old), map[edit]listed{}
	rule := func(move, member, before, after string) {
		if before == after {
			return
		}
		e := edit{edge[move], member, after}
		l, ok := made[e]
		if !ok {
			made[e] = listed{len(out), move}
			add("moves."+move+"."+member, before, after)
			return
		}
		if out[l.at].Moves == nil {
			out[l.at].Moves = []string{l.first}
		}
		out[l.at].Moves = append(out[l.at].Moves, move)
	}
	before, after := moves(old), moves(new)
	for _, k := range union(before, after) {
		b, inB := before[k]
		a, inA := after[k]
		p := "moves." + k
		switch {
		case !inB:
			add(p, "", k, ruleOf(a)...)
		case !inA:
			if i, ok := under(k); ok {
				out[i].Moves = append(out[i].Moves, k)
				continue
			}
			add(p, k, "", ruleOf(b)...)
		default:
			rule(k, "label", b.Label, a.Label)
			gb, ga := members(b.Guards), members(a.Guards)
			for _, name := range union(gb, ga) {
				rule(k, "guards."+name, gb[name], ga[name])
			}
		}
	}
	return out
}

// approveMoved says where Approve led from a state that waits for an
// approval on both sides and leads now, "" for no Approve, when that
// changed. A person approves by it, and no other change says it: a new
// order of the states or the moves, a move added or taken away, its label
// or its people each can change it.
func approveMoved(old, new Config, state string) (was, is string, ok bool) {
	s, _ := old.StateByName(state)
	t, _ := new.StateByName(state)
	if !s.OpensApproval() || !t.OpensApproval() {
		return "", "", false
	}
	was, is = old.approveTo(s), new.approveTo(t)
	return was, is, was != is
}

// approveTo is where Approve leads from a state, "" for nowhere: by
// ForwardApproval, and out of a step the arcs approvers approve, as the
// project's page has it (web/src/lib/arcActions.ts), by the first move on in
// the config's order that asks no reason and does not close.
func (c *Config) approveTo(s State) string {
	if s.Approvers != ApproversArcs {
		e, _ := c.ForwardApproval(s.Name)
		return e.To
	}
	for _, e := range c.Workflow.Transitions {
		if to, _ := c.StateByName(e.To); contains(e.From, s.Name) && c.stateIndex(e.To) > c.stateIndex(s.Name) && to.Category != CategoryClosed && !e.Guards.RequiresReason {
			return e.To
		}
	}
	return ""
}

var guardDiffCoordMoves = guard.Declare("diff_coord_moves",
	"a new order, a category, an approval or a new move lets a coordinator make a people-only move, or stops one, and the review says nothing of it")

// coordinatorMoves lists the people-only moves that a coordinator can make
// on one side alone: a kept one that the states' order, a category or an
// approval now puts under another power (EdgePower), and one added under a
// power that is on. One change for each power and way, on every move it is
// made on, before and after naming the power while it lets a coordinator
// make them. Naming coordinators and turning a power on or off say so
// themselves, in the coordinators section and the floor's warnings, and a
// move taken away in its own change.
func coordinatorMoves(old, new Config, at string) []Change {
	if !old.Coordinators.Named() || !new.Coordinators.Named() || guardDiffCoordMoves.Off() {
		return nil
	}
	var out []Change
	made := map[[2]string]int{}
	before, after := moves(old), moves(new)
	for _, k := range union(before, after) {
		b, kept := before[k]
		if kept && !b.Guards.HumanOnly || !after[k].Guards.HumanOnly {
			continue
		}
		from, to, _ := strings.Cut(k, "->")
		was, is := "", EdgePower(new.Workflow, from, to)
		if kept {
			was = EdgePower(old.Workflow, from, to)
		}
		if was == is || old.PowerOn(was) == new.PowerOn(is) {
			continue
		}
		way := [2]string{"", is}
		if old.PowerOn(was) {
			way = [2]string{was, ""}
		}
		i, ok := made[way]
		if !ok {
			made[way] = len(out)
			out = append(out, Change{Path: at + "moves." + k + ".coordinator_power", Before: way[0], After: way[1]})
			continue
		}
		if out[i].Moves == nil {
			first := strings.TrimSuffix(strings.TrimPrefix(out[i].Path, at+"moves."), ".coordinator_power")
			out[i].Moves = []string{first}
		}
		out[i].Moves = append(out[i].Moves, k)
	}
	return out
}

// stateMembers is each setting of a state as a change to it says it, "" or
// false for one it has not.
func stateMembers(cfg Config, s State) []Setting {
	out := []Setting{{"label", s.Label}, {"description", s.Description}, {"category", s.Category},
		{"awaits_human", strconv.FormatBool(s.AwaitsHuman)}, {"approvers", s.Approvers},
		{"required_fields", strings.Join(s.RequiredFields, ", ")}}
	if !guardDiffOneOf.Off() {
		out = append(out, Setting{"required_one_of", OneOfText(s.RequiredOneOf)})
	}
	return append(out, Setting{"wip", wip(cfg, s.Name)})
}

// madeWith is what the state at place i of cfg is made with: the state it
// stands after, and each setting it has.
func madeWith(cfg Config, i int) []Setting {
	after := ""
	if i > 0 {
		after = cfg.Workflow.States[i-1].Name
	}
	out := []Setting{{"after", after}}
	for _, m := range stateMembers(cfg, cfg.Workflow.States[i]) {
		if m.Value != "" && m.Value != "false" {
			out = append(out, m)
		}
	}
	return out
}

// ruleOf is what a move is made with: its label and each guard it has.
func ruleOf(e Transition) []Setting {
	var out []Setting
	if e.Label != "" {
		out = append(out, Setting{"label", e.Label})
	}
	guards := members(e.Guards)
	for _, name := range union(guards, nil) {
		out = append(out, Setting{"guards." + name, guards[name]})
	}
	return out
}

// wip is a state's column WIP limit as text, "" when it has none.
func wip(cfg Config, state string) string {
	if n := cfg.Columns[state].WIP; n > 0 {
		return strconv.Itoa(n)
	}
	return ""
}

// kept lists a's states that b also has, in a's order: the column order
// of the states both configs keep.
func kept(a, b Config) []string {
	var out []string
	for _, s := range a.Workflow.States {
		if _, ok := b.StateByName(s.Name); ok {
			out = append(out, s.Name)
		}
	}
	return out
}

// moves gives each move of a config by "from->to", with the first edge
// that defines it.
func moves(cfg Config) map[string]Transition {
	out := map[string]Transition{}
	for move, i := range edges(cfg) {
		out[move] = cfg.Workflow.Transitions[i]
	}
	return out
}

// edges gives each move of a config by "from->to", with the place in the
// list of the first edge that defines it: the moves of one edge share its
// rule.
func edges(cfg Config) map[string]int {
	out := map[string]int{}
	for i, e := range cfg.Workflow.Transitions {
		for _, from := range e.From {
			if _, dup := out[from+"->"+e.To]; !dup {
				out[from+"->"+e.To] = i
			}
		}
	}
	return out
}

// members gives each JSON member of v as compact JSON text.
func members(v any) map[string]string {
	out := map[string]string{}
	b, err := json.Marshal(v)
	if err != nil {
		return out
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return out
	}
	for k, raw := range m {
		out[k] = string(raw)
	}
	return out
}

// union lists the keys of a and b, sorted.
func union[V any](a, b map[string]V) []string {
	var out []string
	for k := range a {
		out = append(out, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// tickets says "1 ticket" or "n tickets".
func tickets(n int) string {
	return count(n, "ticket", "tickets")
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// After is each state's tickets once m applies: each kept state's own,
// with each removed state's added to the state it maps to.
func After(new Config, m StateMap, occupied map[string]int) map[string]int {
	out := map[string]int{}
	for state, n := range occupied {
		if _, ok := new.StateByName(state); ok {
			out[state] += n
		} else if to, ok := m[state]; ok {
			if _, kept := new.StateByName(to); kept {
				out[to] += n
			}
		}
	}
	return out
}

// StateProblems reports what removing or changing occupied states, with
// map m, breaks (slice 2d plan, section 2; rulings 8 and 9): a state
// removed with tickets and no map entry (state_in_use); a map entry naming
// a kept or unknown state, a removed or unknown target, the state itself,
// or the target of its Approve, its edge labelled approve, since a state
// map moves tickets but never approves them (remap_invalid; R169's F10,
// R176, R189); a map across the
// line between open and done or closed (remap_terminal); over 1,000
// tickets (remap_too_large); an occupied state's category moved across
// that line (category_in_use); and an occupied open state with no move out
// (dead_end_in_use). An entry for a removed state that holds no ticket is
// valid and moves nothing. Each names its state in field and its count in
// detail (R174's CM2D-G6).
func StateProblems(old, new Config, m StateMap, occupied map[string]int) []problem.Violation {
	var out []problem.Violation
	bad := func(code, field, detail string) {
		out = append(out, problem.Violation{Code: code, Field: field, Detail: detail})
	}
	moving := 0
	for _, from := range union(m, nil) {
		to, field := m[from], "state_map."+from
		src, wasState := old.StateByName(from)
		_, kept := new.StateByName(from)
		dst, isTarget := new.StateByName(to)
		n := occupied[from]
		switch {
		case !wasState:
			bad(ProblemRemapInvalid, field, fmt.Sprintf("%q is not a state of the stored workflow; map only a removed state", from))
		case kept:
			bad(ProblemRemapInvalid, field, fmt.Sprintf("%q is kept, so its tickets stay; map only a removed state", from))
		case to == from || !isTarget:
			bad(ProblemRemapInvalid, field, fmt.Sprintf("%q maps to %q, which the new workflow does not keep; map it to a kept state", from, to))
		case src.AwaitsHuman && approves(old, from, to):
			bad(ProblemRemapInvalid, field, fmt.Sprintf("%q maps to %q, which its Approve reaches; a state map moves tickets but never approves them", from, to))
		case terminal(src.Category) != terminal(dst.Category) && !guardRemapTerminal.Off():
			bad(ProblemRemapTerminal, field, fmt.Sprintf("%q (%s) maps to %q (%s), across the line between open and done or closed, which would close or reopen %s with no move",
				from, src.Category, to, dst.Category, tickets(n)))
		default:
			moving += n
		}
	}
	if moving > MaxRemapPerCommand {
		bad(ProblemRemapTooLarge, "state_map", fmt.Sprintf("the map moves %s; one change moves at most %d, so remove the states over more than one change",
			tickets(moving), MaxRemapPerCommand))
	}
	for _, s := range old.Workflow.States {
		n := occupied[s.Name]
		if n == 0 {
			continue
		}
		next, kept := new.StateByName(s.Name)
		switch {
		case !kept:
			if _, mapped := m[s.Name]; !mapped && !guardStateMapRequired.Off() {
				bad(ProblemStateInUse, "workflow.states."+s.Name, fmt.Sprintf("%q is removed while %s %s in it; map it to a kept state in state_map, or keep it",
					s.Name, tickets(n), isAre(n)))
			}
		case terminal(s.Category) != terminal(next.Category):
			bad(ProblemCategoryInUse, "workflow.states."+s.Name+".category", fmt.Sprintf("%q moves from %s to %s while %s %s in it, which would close or reopen them with no move",
				s.Name, s.Category, next.Category, tickets(n), isAre(n)))
		}
	}
	if !guardDeadEndInUse.Off() {
		after := After(new, m, occupied)
		for _, s := range new.Workflow.States {
			if n := after[s.Name]; n > 0 && !terminal(s.Category) && !hasExit(new, s.Name) {
				bad(ProblemDeadEndInUse, "workflow.states."+s.Name, fmt.Sprintf("%q has no move out while %s %s in it; add a move out, or move them first",
					s.Name, tickets(n), isAre(n)))
			}
		}
	}
	return out
}

// approves reports whether from's Approve in cfg reaches to: the edge out
// of from labelled approve, which may lead to a done state (R189's
// B3-G10), or else its first approving edge in the config's order (2c's
// ruling 27). Reject and the other approving edges move a ticket away from
// approval, not through it, so their targets may be a map's (R176).
func approves(cfg Config, from, to string) bool {
	if e, ok := approveEdge(cfg, from); ok {
		return e.To == to
	}
	edges := cfg.ApprovingEdges(from)
	return len(edges) > 0 && edges[0].To == to
}

// approveEdge returns the first edge out of state labelled approve, in any
// case.
func approveEdge(cfg Config, state string) (Transition, bool) {
	for _, e := range cfg.Workflow.Transitions {
		if e.To != state && contains(e.From, state) && strings.EqualFold(e.Label, "approve") {
			return e, true
		}
	}
	return Transition{}, false
}

// hasExit reports whether cfg has a move out of state to another state.
func hasExit(cfg Config, state string) bool {
	for _, e := range cfg.Workflow.Transitions {
		if e.To != state && contains(e.From, state) {
			return true
		}
	}
	return false
}

// Warnings lists what is allowed but worth a look, given each state's
// tickets once the change applies: a state that no move reaches and that
// is not the initial one, an open state with no move out that holds no
// ticket, a column holding more tickets than its WIP limit, and a state
// awaiting a human whose approve leads to a done or closed state, which
// the review does not offer as Approve (R189's B3-G10); and agents_may_shape
// on while the arc workflow in force has no move from idea to to-shape, the
// one move it opens, so it opens none. They never refuse.
func Warnings(cfg Config, occupied map[string]int) []problem.Violation {
	out := approveByReviewWarnings(cfg)
	// ticket.mark_duplicate alone moves a ticket into the duplicate state,
	// along no edge (find-step plan, section 5).
	reached := map[string]bool{cfg.Workflow.Initial: true, DuplicateState: true}
	for _, e := range cfg.Workflow.Transitions {
		for _, from := range e.From {
			if from != e.To {
				reached[e.To] = true
			}
		}
	}
	for _, s := range cfg.Workflow.States {
		field, n := "workflow.states."+s.Name, occupied[s.Name]
		if !reached[s.Name] {
			out = append(out, problem.Violation{Code: WarnUnreachable, Field: field,
				Detail: fmt.Sprintf("no move reaches %q, and it is not the initial state", s.Name)})
		}
		if n == 0 && !terminal(s.Category) && !hasExit(cfg, s.Name) {
			out = append(out, problem.Violation{Code: WarnDeadEnd, Field: field,
				Detail: fmt.Sprintf("%q has no move out, so a ticket that enters it stays", s.Name)})
		}
		if limit := cfg.Columns[s.Name].WIP; limit > 0 && n > limit {
			out = append(out, problem.Violation{Code: WarnOverWIP, Field: field + ".wip",
				Detail: fmt.Sprintf("%q holds %s, over its WIP limit of %d", s.Name, tickets(n), limit)})
		}
		if e, ok := approveEdge(cfg, s.Name); ok && s.AwaitsHuman {
			if to, ok := cfg.StateByName(e.To); ok && terminal(to.Category) {
				out = append(out, problem.Violation{Code: WarnApproveIntoDone, Field: field,
					Detail: fmt.Sprintf("%q's approve goes to %q, a %s state, so the review of its tickets does not offer it as Approve: an approving move leads to a state neither done nor closed",
						s.Name, e.To, to.Category)})
			}
		}
	}
	if cfg.AgentsShape() && cfg.ForType(cfg.ArcType()).Edge(ShapeFrom, ShapeTo) == nil {
		out = append(out, problem.Violation{Code: WarnShapeMoveMissing, Field: "agents_may_shape",
			Detail: fmt.Sprintf("agents_may_shape is on, but the arc workflow has no move from %q to %q, the one move it opens to agents, so it opens none", ShapeFrom, ShapeTo)})
	}
	return out
}

// ExitWarnings warns, while cfg names coordinators, of each closed state
// with no move out (design section 1: undo needs a way out of every
// closed state): closed_without_exit for the ticket workflow's,
// restore_move_missing for the arc workflow's in force, under
// arc_workflow. They never refuse.
func ExitWarnings(cfg Config) []problem.Violation {
	if !cfg.Coordinators.Named() {
		return nil
	}
	var out []problem.Violation
	for _, sc := range []struct {
		code, at, what string
		cfg            *Config
	}{{WarnClosedWithoutExit, "workflow.states.", "a ticket closed into it stays there", &cfg},
		{WarnRestoreMoveMissing, "arc_workflow.states.", "a project dropped into it has no Restore", cfg.ForType(cfg.ArcType())}} {
		for _, s := range sc.cfg.Workflow.States {
			if s.Category == CategoryClosed && !hasExit(*sc.cfg, s.Name) {
				out = append(out, problem.Violation{Code: sc.code, Field: sc.at + s.Name,
					Detail: fmt.Sprintf("%q is a closed state with no move out: %s, so a coordinator's move into it has no undo", s.Name, sc.what)})
			}
		}
	}
	return out
}

// CoordinatorMovesAdded warns of each people-only move the change adds
// while new names coordinators, the ticket workflow's and then the arc
// workflow's: the coordinator power EdgePower names for it opens it to
// them while that power is on. Field names the move as the changes key
// it, under arc_workflow. for an arc's.
func CoordinatorMovesAdded(old, new Config) []problem.Violation {
	if !new.Coordinators.Named() {
		return nil
	}
	var out []problem.Violation
	for _, sc := range []struct {
		at     string
		before *Config
		after  *Config
	}{{"", &old, &new}, {arcAt, old.ForType(old.ArcType()), new.ForType(new.ArcType())}} {
		before, after := moves(*sc.before), moves(*sc.after)
		for _, k := range union(before, after) {
			e, inA := after[k]
			if _, inB := before[k]; inB || !inA || !e.Guards.HumanOnly {
				continue
			}
			from, to, _ := strings.Cut(k, "->")
			power, state := EdgePower(sc.after.Workflow, from, to), "off"
			if new.PowerOn(power) {
				state = "on"
			}
			out = append(out, problem.Violation{Code: WarnCoordinatorMoveAdded, Field: sc.at + "moves." + k,
				Detail: fmt.Sprintf("the new people-only move from %q to %q falls under the coordinator power %s, %s in this config: coordinators make it while that power is on",
					sc.after.StateLabel(from), sc.after.StateLabel(to), power, state)})
		}
	}
	return out
}

// RequiredFieldsAdded warns of each occupied state whose required fields
// the change adds to: a change never refuses its tickets for them, and
// they show the fields missing (R31).
func RequiredFieldsAdded(old, new Config, occupied map[string]int) []problem.Violation {
	var out []problem.Violation
	for _, s := range new.Workflow.States {
		n := occupied[s.Name]
		if n == 0 {
			continue
		}
		o, _ := old.StateByName(s.Name)
		var added []string
		for _, f := range s.RequiredFields {
			if !contains(o.RequiredFields, f) {
				added = append(added, f)
			}
		}
		if len(added) > 0 {
			out = append(out, problem.Violation{Code: WarnRequiredFieldsAdded, Field: "workflow.states." + s.Name + ".required_fields",
				Detail: fmt.Sprintf("%q now requires %s; its %s show them missing until they are filled", s.Name, strings.Join(added, ", "), tickets(n))})
		}
		if !guardOneOfWarning.Off() && oneOfTighter(o, s.RequiredOneOf) {
			out = append(out, problem.Violation{Code: WarnRequiredFieldsAdded, Field: "workflow.states." + s.Name + ".required_one_of",
				Detail: fmt.Sprintf("%q now needs %s; its %s show the fields missing until one set is filled", s.Name, OneOfText(s.RequiredOneOf), tickets(n))})
		}
	}
	return out
}

// oneOfTighter reports whether a ticket that qualified for the old state
// may fill none of the new sets: there are new sets, and some old way to
// qualify holds no new set whole. An old way to qualify is the old
// state's required fields with one of its sets, or the required fields
// alone when it has no sets. Adding a set, or moving a required field
// into one, loosens the rule.
func oneOfTighter(old State, new [][]string) bool {
	if len(new) == 0 {
		return false
	}
	ways := old.RequiredOneOf
	if len(ways) == 0 {
		ways = [][]string{nil}
	}
	for _, way := range ways {
		covered := false
		for _, n := range new {
			all := true
			for _, f := range n {
				all = all && (contains(old.RequiredFields, f) || contains(way, f))
			}
			covered = covered || all
		}
		if !covered {
			return true
		}
	}
	return false
}
