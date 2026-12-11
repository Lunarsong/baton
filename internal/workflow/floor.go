package workflow

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"baton/internal/guard"
	"baton/internal/problem"
)

// FloorChange is one way a proposed config would lower the human-only
// floor against the config in force (ruling R82b): Path names the setting
// in config.get's terms, Detail says what would change. Words say it in
// plain words, what agents gain, and At is where the editor shows it: the
// preview's key for a move (moves.<from>-><to>) or a state
// (states.<name>), else Path; config.validate's floor_lowered warning
// carries both (ruling R398).
type FloorChange struct {
	Path   string
	Detail string
	Words  string
	At     string
}

// FloorWarnings is config.validate's floor_lowered warnings (ruling R398):
// one for each of FloorChanges, at its At, in its Words.
func FloorWarnings(cur, next Config) []problem.Violation {
	var out []problem.Violation
	for _, c := range FloorChanges(cur, next) {
		out = append(out, floorWarning(c))
	}
	return out
}

// floorWarning is one change's warning. A change with no words of its own
// reads its Detail as a sentence, at its Path.
func floorWarning(c FloorChange) problem.Violation {
	at, words := c.At, c.Words
	if at == "" {
		at = c.Path
	}
	if words == "" {
		words = upperFirst(c.Detail) + "."
	}
	return problem.Violation{Code: WarnFloorLowered, Field: at, Detail: words}
}

// FloorChanges lists every way next would lower the floor that cur holds,
// in a stable order. A person makes such a change directly, on the web
// (ruling R82b); an agent proposes it only alone, with a reason, for an
// admin to approve on the web (ruling R444; FloorAlone). It lowers the floor
// when it would:
//
//   - let a move be made that only a human could make: a from-to pair
//     whose every edge is human_only gets an edge without it, or loses its
//     edges;
//   - add a move, not human_only, into a state every move into which is
//     human_only, or out of a state every move out of which is (a state
//     with no moves in, or out, has none only a human makes);
//   - make the initial state one every move into which is human_only, or
//     one that awaits a human: a new ticket starts there;
//   - let agents write a field only a human writes (FieldHumanOnly: its
//     writable_by is human, or human_only_fields names it), or remove the
//     field; a rename is a removal and an addition;
//   - drop a ticket attribute from human_only_fields;
//   - drop awaits_human from a state, or remove the state;
//   - widen a decision kind to agents: answerable_by gains "any" or a
//     role, or a kind that did not exist arrives answerable by agents;
//   - loosen a kind's authority otherwise: the roles a human answerer
//     needs widen or are dropped, it becomes delegable or auto_default,
//     its ratification weakens (required, on_request, none) or stops
//     blocking;
//   - give a role finding_decline (grants), which otherwise only an
//     author or a human has;
//   - turn answers_need_web off, or provisioning_grants on;
//   - turn similar.agents_may_merge on: an agent's merge closes the
//     duplicate's questions and moves its waits (find-step plan, section 3).
//   - turn agents_may_save_docs on: an agent that may write saves a
//     document's changes with no approval (BAT-D118).
//   - turn agents_may_shape on: an agent at the arcs permission's edit
//     level moves an arc from Idea to To shape (BAT-D32).
//   - name a coordinator, by handle or role, whether or not one was named
//     before, at coordinators; or turn a coordinator power on, its key set
//     or left to a default that is on, at coordinators.powers.<key>
//     (BAT-D46).
//
// The arc workflow's moves, initial state and waits count as the ticket
// workflow's do, after everything else, each Path and At under
// arc_workflow (R445). Words name states by their labels, as the workflow
// shows them; Detail and At name them by key.
//
// Removing what only people may do lowers the floor (ruling R395): a field,
// a move or a state added back in its place could be open to agents.
//
// Absent settings read as their defaults on both sides (DecisionKindList,
// AnswersNeedWebOn, ProvisioningGrantsOn), so a config that merely writes
// out a default lowers nothing.
func FloorChanges(cur, next Config) []FloorChange {
	l := &floorList{}
	add, say := l.add, l.say
	l.moves(cur.Workflow, next.Workflow, ticketFloor)

	// Human-only ticket attributes, fields and approval waits. A name
	// human_only_fields keeps for an attribute, or for no field, is
	// compared by name; a field's, with the field below.
	for _, a := range cur.HumanOnlyFields {
		if _, field := cur.Fields[a]; (!field || contains(TicketAttributes, a)) && !contains(next.HumanOnlyFields, a) {
			add("human_only_fields", "%s would no longer be human-only", a)
			say("human_only_fields", "Agents may now change a ticket's %s once it is made. Only people could before.", a)
		}
	}
	var only []string
	for name := range cur.Fields {
		if cur.FieldHumanOnly(name) {
			only = append(only, name)
		}
	}
	sort.Strings(only)
	for _, name := range only {
		f, ok := next.Fields[name]
		switch {
		case !ok:
			add("fields."+name, "the field %s, which only a human writes, would be removed", name)
			say("fields."+name, "Only people write %s. Removing it lets a field added back in its place be open to agents.", name)
		case next.FieldHumanOnly(name):
		case cur.Fields[name].WritableBy == WritableByHuman && f.WritableBy != WritableByHuman:
			add("fields."+name+".writable_by", "agents could write the field %s, which only a human writes now", name)
			say("fields."+name+".writable_by", "Agents may now write %s. Only people could before.", name)
		default:
			add("human_only_fields", "%s would no longer be human-only", name)
			say("human_only_fields", "Agents may now write %s. Only people could before.", name)
		}
	}
	l.waits(cur.Workflow, next.Workflow, ticketFloor)
	return l.rest(cur, next)
}

// floorScope is a workflow the floor covers, the tickets' or the arcs'
// (R445), in the words its changes are said in.
type floorScope struct {
	// path is config.get's name for the workflow, and at the prefix of the
	// editor's keys for its moves and states: moves.<from>-><to> and
	// states.<name> for the tickets', under arc_workflow. for the arcs'.
	path, at string
	// item is what moves through it ("ticket"), one says one of them ("a
	// ticket") and many all ("tickets"); its moves and states are named
	// "the <word> move" and "the <word> state".
	item, one, many, word string
}

var (
	ticketFloor = floorScope{path: "workflow", item: "ticket", one: "a ticket", many: "tickets"}
	arcFloor    = floorScope{path: "arc_workflow", at: "arc_workflow.", item: "arc", one: "an arc", many: "arcs", word: "arc "}
)

// floorList gathers FloorChanges' changes.
type floorList struct{ out []FloorChange }

func (l *floorList) add(path, format string, args ...any) {
	l.out = append(l.out, FloorChange{Path: path, Detail: fmt.Sprintf(format, args...)})
}

// say gives the change just added its plain words, at the path the editor
// shows it on (ruling R398).
func (l *floorList) say(at, format string, args ...any) {
	c := &l.out[len(l.out)-1]
	c.At, c.Words = at, fmt.Sprintf(format, args...)
}

// labelOf names a state as the workflow shows it, its label else its key
// (R445): next's state, or cur's for one next removes.
func labelOf(cur, next Workflow) func(string) string {
	return func(name string) string {
		for _, w := range []Workflow{next, cur} {
			if s, ok := w.stateNamed(name); ok {
				if s.Label != "" {
					return s.Label
				}
				return name
			}
		}
		return name
	}
}

// stateNamed is the workflow's state called name.
func (w Workflow) stateNamed(name string) (State, bool) {
	for _, s := range w.States {
		if s.Name == name {
			return s, true
		}
	}
	return State{}, false
}

// moves lists the moves next opens to agents in one workflow: a move only a
// human could make, a new move into or out of a state only people move an
// item into or out of, and an initial state only people reach or one that
// awaits a human. Its words name states by their labels.
func (l *floorList) moves(cur, next Workflow, sc floorScope) {
	add, say, lbl := l.add, l.say, labelOf(cur, next)

	// Moves only a human could make.
	type move struct{ from, to string }
	humanOnly := map[move]bool{}
	agentsMay := map[move]bool{}
	kept := map[move]bool{}
	for _, e := range cur.Transitions {
		for _, f := range e.From {
			m := move{f, e.To}
			if e.Guards.HumanOnly {
				if _, seen := humanOnly[m]; !seen {
					humanOnly[m] = true
				}
			} else {
				humanOnly[m] = false
			}
		}
	}
	for _, e := range next.Transitions {
		for _, f := range e.From {
			kept[move{f, e.To}] = true
			if !e.Guards.HumanOnly {
				agentsMay[move{f, e.To}] = true
			}
		}
	}
	var moves []move
	for m, only := range humanOnly {
		if only && (agentsMay[m] || !kept[m]) {
			moves = append(moves, m)
		}
	}
	sort.Slice(moves, func(i, j int) bool {
		if moves[i].from != moves[j].from {
			return moves[i].from < moves[j].from
		}
		return moves[i].to < moves[j].to
	})
	for _, m := range moves {
		at := sc.at + "moves." + m.from + "->" + m.to
		if kept[m] {
			add(sc.path+".transitions", "the %smove from %s to %s would no longer be human_only", sc.word, m.from, m.to)
			say(at, "Agents may now move %s from %s to %s. Only people could before.", sc.one, lbl(m.from), lbl(m.to))
		} else {
			add(sc.path+".transitions", "the %smove from %s to %s, which only a human makes, would be removed", sc.word, m.from, m.to)
			say(at, "Only people move %s from %s to %s. Removing the move lets one added back in its place be open to agents.", sc.one, lbl(m.from), lbl(m.to))
		}
	}

	// A new move into a state only people move a ticket into, or out of one
	// only people move a ticket out of (ruling R396): the state has moves
	// in (or out) today, and every one is human_only.
	intoOnly, outOnly := map[string]bool{}, map[string]bool{}
	every := func(set map[string]bool, state string, only bool) {
		if was, seen := set[state]; seen {
			only = only && was
		}
		set[state] = only
	}
	for m, only := range humanOnly {
		every(intoOnly, m.to, only)
		every(outOnly, m.from, only)
	}
	var opened []move
	for m := range agentsMay {
		if _, existed := humanOnly[m]; !existed && (intoOnly[m.to] || outOnly[m.from]) {
			opened = append(opened, m)
		}
	}
	sort.Slice(opened, func(i, j int) bool {
		if opened[i].from != opened[j].from {
			return opened[i].from < opened[j].from
		}
		return opened[i].to < opened[j].to
	})
	for _, m := range opened {
		at := sc.at + "moves." + m.from + "->" + m.to
		from, to := lbl(m.from), lbl(m.to)
		switch {
		case intoOnly[m.to] && outOnly[m.from]:
			add(sc.path+".transitions", "the new %smove from %s to %s would let agents move %s out of %s and into %s, which only a human does now", sc.word, m.from, m.to, sc.one, m.from, m.to)
			say(at, "Agents may now move %s from %s to %s. Only people moved %s out of %s or into %s before.", sc.one, from, to, sc.one, from, to)
		case intoOnly[m.to]:
			add(sc.path+".transitions", "the new %smove from %s to %s would let agents move %s into %s, which only a human does now", sc.word, m.from, m.to, sc.one, m.to)
			say(at, "Agents may now move %s from %s to %s. Only people moved %s into %s before.", sc.one, from, to, sc.one, to)
		default:
			add(sc.path+".transitions", "the new %smove from %s to %s would let agents move %s out of %s, which only a human does now", sc.word, m.from, m.to, sc.one, m.from)
			say(at, "Agents may now move %s from %s to %s. Only people moved %s out of %s before.", sc.one, from, to, sc.one, from)
		}
	}

	// The initial state (ruling R399): a new item starts there, so one only
	// people move an item into, or one that awaits a human, would let an
	// agent's create put an item where only a human does.
	if ni := next.Initial; ni != cur.Initial {
		s, ok := next.stateNamed(ni)
		at := sc.path + ".initial"
		switch {
		case intoOnly[ni]:
			add(at, "a new %s would start in %s, which only a human moves %s into now", sc.item, ni, sc.one)
			say(at, "Agents may now make %s that starts in %s. Only people moved %s into %s before.", sc.one, lbl(ni), sc.one, lbl(ni))
		case ok && s.AwaitsHuman:
			add(at, "a new %s would start in %s, which awaits a human", sc.item, ni)
			say(at, "Agents may now make %s that starts in %s, where %s wait for a person's approval.", sc.one, lbl(ni), sc.many)
		}
	}
}

// waits lists the states that await a human in cur and that next removes,
// or makes await no one, in one workflow. Its words name states by their
// labels.
func (l *floorList) waits(cur, next Workflow, sc floorScope) {
	lbl := labelOf(cur, next)
	for _, s := range cur.States {
		if !s.AwaitsHuman {
			continue
		}
		at := sc.at + "states." + s.Name
		switch n, ok := next.stateNamed(s.Name); {
		case !ok:
			l.add(sc.path+".states", "the %sstate %s, which awaits a human, would be removed", sc.word, s.Name)
			l.say(at, "%s in %s wait for a person's approval. Removing the state lets one added back in its place be open to agents.", upperFirst(sc.many), lbl(s.Name))
		case !n.AwaitsHuman:
			l.add(sc.path+".states", "the %sstate %s would no longer await a human", sc.word, s.Name)
			l.say(at, "%s in %s would no longer wait for a person's approval: agents may move them on.", upperFirst(sc.many), lbl(s.Name))
		}
	}
}

// rest lists the floor's changes after the ticket workflow's and the
// fields': decision kinds, grants and the instance-wide switches, then the
// arc workflow's moves and waits, as the ticket workflow's are counted
// (R445). An absent arc workflow reads as ArcWorkflowSeed on either side.
func (l *floorList) rest(cur, next Config) []FloorChange {
	add, say := l.add, l.say

	// Decision kinds, compared by name.
	curKinds := map[string]DecisionKind{}
	for _, k := range cur.DecisionKindList() {
		curKinds[k.Name] = k
	}
	for _, k := range next.DecisionKindList() {
		path := "decision_kinds." + k.Name
		was, existed := curKinds[k.Name]
		if !existed {
			if !k.HumanOnly() {
				add(path, "the new kind %s would be answerable by agents (%s)", k.Name, strings.Join(k.AnswerableBy, ", "))
				say(path, "%s may answer %s decisions, a new kind.", agentsWords(DecisionKind{}, k), k.Name)
			}
			continue
		}
		if wider := agentAnswerers(was, k); wider != "" {
			add(path+".answerable_by", "%s would be answerable by %s", k.Name, wider)
			if was.HumanOnly() {
				say(path+".answerable_by", "%s may now answer %s decisions. Only people could before.", agentsWords(was, k), k.Name)
			} else {
				say(path+".answerable_by", "%s may now answer %s decisions too.", agentsWords(was, k), k.Name)
			}
		}
		switch {
		case len(was.Roles) > 0 && len(k.Roles) == 0:
			add(path+".roles", "any human member could answer %s, not only %s", k.Name, strings.Join(was.Roles, ", "))
			say(path+".roles", "Any person may now answer %s decisions. Only people with %s could before.", k.Name, roleWords(was.Roles))
		case len(was.Roles) > 0:
			var more []string
			for _, r := range k.Roles {
				if !contains(was.Roles, r) {
					more = append(more, r)
				}
			}
			if len(more) > 0 {
				add(path+".roles", "humans holding %s could answer %s too", strings.Join(more, ", "), k.Name)
				say(path+".roles", "People with %s may now answer %s decisions too.", roleWords(more), k.Name)
			}
		}
		if k.Delegable && !was.Delegable {
			add(path+".delegable", "a human could delegate %s to an agent", k.Name)
			say(path+".delegable", "A person may now hand %s decisions to an agent to answer.", k.Name)
		}
		if k.AutoDefault && !was.AutoDefault {
			add(path+".auto_default", "the deadline job could apply %s's default", k.Name)
			say(path+".auto_default", "%s decisions may now take their default at the deadline, with no one answering.", upperFirst(k.Name))
		}
		if ratificationRank[k.Ratification] < ratificationRank[was.Ratification] {
			add(path+".ratification", "%s's ratification would weaken from %s to %s", k.Name, ratificationName(was.Ratification), ratificationName(k.Ratification))
			say(path+".ratification", "Ratification of %s decisions weakens from %s to %s.", k.Name, ratificationLabel[ratificationName(was.Ratification)],
				ratificationLabel[ratificationName(k.Ratification)])
		}
		if was.RatificationBlocks && !k.RatificationBlocks {
			add(path+".ratification_blocks", "a pending ratification of %s would no longer block", k.Name)
			say(path+".ratification_blocks", "A pending ratification of a %s decision would no longer keep its waits open.", k.Name)
		}
	}

	// Grants of what otherwise only an author or a human may do.
	var curDecline, nextDecline []string
	if cur.Grants != nil {
		curDecline = cur.Grants.FindingDecline
	}
	if next.Grants != nil {
		nextDecline = next.Grants.FindingDecline
	}
	for _, r := range nextDecline {
		if !contains(curDecline, r) {
			add("grants.finding_decline", "holders of %s could decline another's finding", r)
			say("grants.finding_decline", "Holders of %s may now decline another's finding. Only its author or a person could before.", roleWords([]string{r}))
		}
	}

	// The instance-wide switches.
	if cur.AnswersNeedWebOn() && !next.AnswersNeedWebOn() {
		add("answers_need_web", "a human's answer would no longer need a web session")
		say("answers_need_web", "A person's answer may now come from outside a signed-in browser, where an agent could send it. Only the web could before.")
	}
	if !cur.ProvisioningGrantsOn() && next.ProvisioningGrantsOn() {
		add("provisioning_grants", "admins could grant agents the right to provision connections and members")
		say("provisioning_grants", "Admins may now let agents add connections and members. Only people could before.")
	}
	if !cur.SimilarSettings().AgentsMayMerge && next.SimilarSettings().AgentsMayMerge && !guardFloorMergeSwitch.Off() {
		add("similar.agents_may_merge", "agents could merge a ticket into another with ticket.mark_duplicate")
		say("similar.agents_may_merge", "Agents may now merge a ticket into another, closing its questions and moving its waits. Only people could before.")
	}
	if !cur.AgentsSaveDocs() && next.AgentsSaveDocs() && !guardFloorDocsSwitch.Off() {
		add("agents_may_save_docs", "agents that may write could save a document's changes with no approval")
		say("agents_may_save_docs", "Agents may now save changes to documents at once. Before, an agent's change waited for someone to approve it.")
	}
	if !cur.AgentsShape() && next.AgentsShape() && !guardFloorShapeSwitch.Off() {
		add("agents_may_shape", "agents at the arcs permission's edit level could move an arc from Idea to To shape")
		say("agents_may_shape", "Agents at the projects permission's edit level may now move a project from Idea to To shape. Only people could before.")
	}

	coordinatorChanges(l, cur, next)
	approveByReviewFloor(l, cur, next)

	// The arc workflow (R445).
	curArc, nextArc := cur.ArcWorkflowOf(), next.ArcWorkflowOf()
	l.moves(curArc, nextArc, arcFloor)
	l.waits(curArc, nextArc, arcFloor)
	return l.out
}

// newAgents gives the agents next admits to answer a kind that was did
// not admit: any agent, or the roles newly named.
func newAgents(was, next DecisionKind) (any bool, roles []string) {
	if contains(was.AnswerableBy, AnswerableAny) {
		return false, nil
	}
	if contains(next.AnswerableBy, AnswerableAny) {
		return true, nil
	}
	for _, a := range next.AnswerableBy {
		if strings.HasPrefix(a, AnswerableRolePrefix) && len(a) > len(AnswerableRolePrefix) && !contains(was.AnswerableBy, a) {
			roles = append(roles, strings.TrimPrefix(a, AnswerableRolePrefix))
		}
	}
	return false, roles
}

// agentAnswerers names newAgents for a refusal; "" when none.
func agentAnswerers(was, next DecisionKind) string {
	any, more := newAgents(was, next)
	switch {
	case any:
		return "any agent addressed"
	case len(more) == 0:
		return ""
	}
	return "agents acting as " + strings.Join(more, ", ")
}

// agentsWords names newAgents in plain words, to begin a sentence: "Any
// agent addressed", or "Agents with the role coordinator".
func agentsWords(was, next DecisionKind) string {
	if any, more := newAgents(was, next); !any {
		return "Agents with " + roleWords(more)
	}
	return "Any agent addressed"
}

// roleWords is "the role a", or "the roles a, b and c".
func roleWords(roles []string) string {
	if len(roles) == 1 {
		return "the role " + roles[0]
	}
	return "the roles " + strings.Join(roles[:len(roles)-1], ", ") + " and " + roles[len(roles)-1]
}

// ratificationLabel is a ratification as the Decisions card names it.
var ratificationLabel = map[string]string{RatificationRequired: "Required", RatificationOnRequest: "On request", RatificationNone: "None"}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func ratificationName(r string) string {
	if r == "" {
		return RatificationNone
	}
	return r
}

var (
	guardCoordFloorName = guard.Declare("coord_floor_name",
		"naming another coordinator is not a floor change, so a proposal may make it")
	guardCoordFloorPower = guard.Declare("coord_floor_power",
		"turning a coordinator power on is not a floor change, so a proposal may make it")
)

// coordinatorChanges lists the coordinators setting's lowerings: each
// agent or role newly named, at coordinators, and each power in force in
// next and not in cur, at coordinators.powers.<key>. A power compares as
// PowerOn reads it, so dropping a key that was set off, where its default
// is on, turns it on. A power that turns on while no coordinator is
// named in next opens nothing yet and lowers nothing; naming one later
// lowers at coordinators and at every power it brings into force.
func coordinatorChanges(l *floorList, cur, next Config) {
	var added []string
	if !guardCoordFloorName.Off() && next.Coordinators.Named() {
		var was Coordinators
		if cur.Coordinators != nil {
			was = *cur.Coordinators
		}
		for _, h := range next.Coordinators.Agents {
			if !contains(was.Agents, h) {
				added = append(added, h)
			}
		}
		for _, r := range next.Coordinators.Roles {
			if !contains(was.Roles, r) {
				added = append(added, "agents acting as "+r)
			}
		}
	}
	if len(added) > 0 {
		l.add("coordinators", "%s could do for people what only people may do", strings.Join(added, ", "))
		l.say("coordinators", "%s", fitWords(fmt.Sprintf("%s may now act for people as coordinators. Only people could before.", listWords(added)),
			fmt.Sprintf("%d new coordinators may now act for people. Only people could before.", len(added))))
	}
	if guardCoordFloorPower.Off() || !next.Coordinators.Named() {
		return
	}
	curOn := cur.Coordinators.Named()
	for _, p := range CoordinatorPowers {
		if next.PowerOn(p.Key) && (!curOn || !cur.PowerOn(p.Key)) {
			l.add("coordinators.powers."+p.Key, "coordinators could %s", p.Words)
			l.say("coordinators.powers."+p.Key, "Coordinators may now %s. Only people could before.", p.Words)
		}
	}
}

// listWords is "a", "a and b", or "a, b and c".
func listWords(s []string) string {
	if len(s) == 1 {
		return s[0]
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// fitWords is long when it fits a floor warning's 200 characters, else
// short, the count.
func fitWords(long, short string) string {
	if utf8.RuneCountInString(long) <= 200 {
		return long
	}
	return short
}
