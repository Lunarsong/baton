package main

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// duplicateState is the state only ticket.mark_duplicate enters.
const duplicateState = "duplicate"

// workflowModel is what the soak knows of a workspace's workflow, read
// from config.get: the states, the edges with their guards, each state's
// required ticket and summary fields, the fields only a human may write,
// the columns' WIP limits and the active states. From it, and from the
// ticket's facts as read (facts.go), the soak predicts the answer a move or
// an update must get (plan section 5; slice 2a plan, section 4), in the
// order the stages run: authority (stage 7: a human-only edge or field)
// before the version (stage 9) before the rules (stage 10: a missing edge
// alone, else, all at once, missing fields and reasons, a summary edit or
// hand-off an agent owes, open findings and questions, and a full column,
// the first of them giving the code).
type workflowModel struct {
	states    []string
	edges     map[string]map[string]edgeRule // from -> to
	required  map[string][]string            // state -> required ticket fields
	oneOf     map[string][][]string          // state -> required_one_of: every field of one set is enough
	summary   map[string][]string            // state -> required summary fields, without "summary."
	humanOnly map[string]bool                // fields only a human may write
	open      []string                       // states an open ticket may be in
	active    map[string]bool                // states of the active category
	wip       map[string]int                 // state -> its column's WIP limit
	// arcType and designType are the arc type's and the design type's
	// names, arc and design when the config names none: a column's count
	// leaves out documents and the work a pause holds (columnCounts).
	arcType, designType string
}

type edgeRule struct {
	humanOnly, needsReason bool
	// summaryEdit and handoff are requires_summary_edit and
	// requires_handoff, which bind agents only.
	summaryEdit, handoff bool
	// settleItems is settle_items: an agent's own open items not touched
	// since the ticket's last substantive change refuse the move (slice
	// 2d, F3).
	settleItems bool
	// requiresClaim is requires_claim: an agent moves holding its
	// session's live claim (slice 3).
	requiresClaim bool
	// findings are the severities whose open findings block the move;
	// questions, whether open questions do; waits, the kinds of open wait
	// that do (no_open_waits; slice 2b, 2c), an approval wait never on a
	// move out of its state, which closes it; items, whether open items do
	// ("true"), or done ones without evidence too ("unverified"; F2).
	findings  []string
	questions bool
	waits     []string
	items     string
}

func newWorkflowModel(cfg map[string]any) *workflowModel {
	m := &workflowModel{edges: map[string]map[string]edgeRule{}, required: map[string][]string{}, oneOf: map[string][][]string{}, summary: map[string][]string{},
		humanOnly: map[string]bool{}, active: map[string]bool{}, wip: map[string]int{}}
	wf, _ := cfg["workflow"].(map[string]any)
	states, _ := wf["states"].([]any)
	for _, x := range states {
		st, _ := x.(map[string]any)
		name, _ := st["name"].(string)
		m.states = append(m.states, name)
		req, _ := st["required_fields"].([]any)
		for _, f := range req {
			f, _ := f.(string)
			if s, ok := strings.CutPrefix(f, "summary."); ok {
				m.summary[name] = append(m.summary[name], s)
			} else if f != "" {
				m.required[name] = append(m.required[name], f)
			}
		}
		sets, _ := st["required_one_of"].([]any)
		for _, x := range sets {
			x, _ := x.([]any)
			var set []string
			for _, f := range x {
				if f, ok := f.(string); ok && f != "" {
					set = append(set, f)
				}
			}
			if len(set) > 0 {
				m.oneOf[name] = append(m.oneOf[name], set)
			}
		}
		cat, _ := st["category"].(string)
		if cat != "done" && cat != "closed" {
			m.open = append(m.open, name)
		}
		m.active[name] = cat == "active"
	}
	trans, _ := wf["transitions"].([]any)
	for _, x := range trans {
		tr, _ := x.(map[string]any)
		to, _ := tr["to"].(string)
		guards, _ := tr["guards"].(map[string]any)
		rule := edgeRule{humanOnly: guards["human_only"] == true, needsReason: guards["requires_reason"] == true,
			summaryEdit: guards["requires_summary_edit"] == true, handoff: guards["requires_handoff"] == true,
			settleItems: guards["settle_items"] == true, requiresClaim: guards["requires_claim"] == true}
		if no, _ := guards["no_open"].(map[string]any); no != nil {
			sevs, _ := no["findings"].([]any)
			for _, s := range sevs {
				if s, ok := s.(string); ok {
					rule.findings = append(rule.findings, s)
				}
			}
			rule.questions = no["questions"] == true
			switch v := no["items"].(type) {
			case bool:
				if v {
					rule.items = "true"
				}
			case string:
				rule.items = v
			}
		}
		kinds, _ := guards["no_open_waits"].([]any)
		for _, k := range kinds {
			if k, ok := k.(string); ok && k != "approval" {
				rule.waits = append(rule.waits, k)
			}
		}
		from, _ := tr["from"].([]any)
		for _, f := range from {
			f, _ := f.(string)
			if m.edges[f] == nil {
				m.edges[f] = map[string]edgeRule{}
			}
			m.edges[f][to] = rule
		}
	}
	fields, _ := cfg["fields"].(map[string]any)
	for name, x := range fields {
		if f, _ := x.(map[string]any); f["writable_by"] == "human" {
			m.humanOnly[name] = true
		}
	}
	columns, _ := cfg["columns"].(map[string]any)
	for name, x := range columns {
		if c, _ := x.(map[string]any); c != nil {
			if n, ok := c["wip"].(float64); ok && n > 0 {
				m.wip[name] = int(n)
			}
		}
	}
	m.arcType, m.designType = "arc", "design"
	if n, _ := cfg["arc_type"].(string); n != "" {
		m.arcType = n
	}
	if n, _ := cfg["design_type"].(string); n != "" {
		m.designType = n
	}
	if len(m.states) == 0 || len(m.edges) == 0 {
		fatal(fmt.Errorf("set-up: config.get returned no workflow: %v", cfg))
	}
	return m
}

// isOpen reports whether a ticket in state is open: not done or closed.
func (m *workflowModel) isOpen(state string) bool {
	for _, st := range m.open {
		if st == state {
			return true
		}
	}
	return false
}

// requiresGoal reports whether entering state needs a summary goal.
func (m *workflowModel) requiresGoal(state string) bool {
	for _, f := range m.summary[state] {
		if f == "goal" {
			return true
		}
	}
	return false
}

// targets lists the states a mover may reach from state along an edge: an
// agent only along edges that are not human-only.
func (m *workflowModel) targets(from string, human bool) []string {
	var out []string
	for to, e := range m.edges[from] {
		if human || !e.humanOnly {
			out = append(out, to)
		}
	}
	sort.Strings(out)
	return out
}

// humanOnlyTargets lists the states only a human may move to from state.
func (m *workflowModel) humanOnlyTargets(from string) []string {
	var out []string
	for to, e := range m.edges[from] {
		if e.humanOnly {
			out = append(out, to)
		}
	}
	sort.Strings(out)
	return out
}

// unreachable lists the states no edge leads to from state, itself
// included.
func (m *workflowModel) unreachable(from string) []string {
	var out []string
	for _, to := range m.states {
		if _, ok := m.edges[from][to]; !ok {
			out = append(out, to)
		}
	}
	return out
}

// missing lists the fields state requires that neither the ticket nor the
// move fills: its required fields, then, when no set of its required_one_of
// is whole, the first set's fields left empty.
func (m *workflowModel) missing(state string, have, set map[string]any) []string {
	var out []string
	for _, f := range m.required[state] {
		if !filled(f, have, set) {
			out = append(out, f)
		}
	}
	return append(out, m.oneOfOwed(state, have, set)...)
}

// oneOfOwed lists the first required_one_of set's fields left empty when no
// set of state's is whole, and nothing when one is or state has none.
func (m *workflowModel) oneOfOwed(state string, have, set map[string]any) []string {
	var first []string
	for i, s := range m.oneOf[state] {
		var need []string
		for _, f := range s {
			if !filled(f, have, set) {
				need = append(need, f)
			}
		}
		if len(need) == 0 {
			return nil
		}
		if i == 0 {
			first = need
		}
	}
	return first
}

// filled reports whether the move or the ticket sets field f.
func filled(f string, have, set map[string]any) bool {
	if v, ok := set[f]; ok && v != nil {
		return true
	}
	v, ok := have[f]
	return ok && v != nil
}

// oneOfMet says whether the ticket and the move together fill every field
// of one of the state's required_one_of sets, a field counting as filled as
// it does in missing. With no sets, it is met.
func (m *workflowModel) oneOfMet(state string, have, set map[string]any) bool {
	sets := m.oneOf[state]
	if len(sets) == 0 {
		return true
	}
	for _, fields := range sets {
		all := true
		for _, f := range fields {
			if set[f] == nil && have[f] == nil {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// refusalLabel names, for the report's case checks, the stage-10 refusal a
// move calls for: its code, "" for none or for a refusal before stage 10.
// A state's required_one_of left unfilled is labelled "one of a field
// set", so a run shows it met that path (R289 N3).
func (m *workflowModel) refusalLabel(f facts, mv move) string {
	expect := m.expectMove(f, mv)
	switch expect {
	case "", "version_conflict", "human_only", "transition_not_allowed":
		return ""
	case "required_fields_missing":
		if !m.oneOfMet(mv.to, f.fields, mv.set) {
			return expect + ", one of a field set"
		}
	}
	return expect
}

// move is one ticket.transition as the soak sends it.
type move struct {
	human  bool
	actor  string // the mover's handle, and an agent's acting role
	role   string
	sid    string // an agent's session, whose claim the lease reads (slice 3)
	to     string
	set    map[string]any // ticket fields the move sets
	reason string
	stale  bool // the ticket's expected_version is behind
	// edit is the move's own summary edit, when it carries one: the
	// fields it changes (by name, without "summary.") and whether its
	// expected_version is behind.
	edit      map[string]string
	editStale bool
}

// expectMove is the answer a move must get when the ticket is as f holds
// it: "" for success, else the refusal's code.
func (m *workflowModel) expectMove(f facts, mv move) string {
	codes := m.moveCodes(f, mv)
	if len(codes) == 0 {
		return ""
	}
	return codes[0]
}

// stage10Order is the order stage 10's codes take the top-level code in:
// the first broken gives it (slice 2a plan, section 4).
var stage10Order = []string{"transition_not_allowed", "required_fields_missing", "summary_edit_required", "handoff_required",
	"claim_required", "items_unsettled", "blocked", "wip_limit_reached"}

// moveCodes lists every refusal a move breaks, in the order that gives the
// top-level code: authority, then the lease (stage 8, slice 3), then the
// versions, then stage 10's rules.
func (m *workflowModel) moveCodes(f facts, mv move) []string {
	from, to := f.state, mv.to
	e, edge := m.edges[from][to]
	if edge && e.humanOnly && !mv.human {
		return []string{"human_only"}
	}
	if !mv.human {
		for name, v := range mv.set {
			if m.humanOnly[name] && !reflect.DeepEqual(f.fields[name], v) {
				return []string{"human_only"}
			}
		}
		if c := f.lease(mv.sid, true); c != "" {
			return []string{c}
		}
	}
	if mv.stale || (mv.edit != nil && mv.editStale) {
		return []string{"version_conflict"}
	}
	if !edge {
		// Only a merge enters the duplicate state (find-step plan, section
		// 2): a plain move there is told to use ticket.mark_duplicate.
		if to == duplicateState && from != to {
			return []string{"use_mark_duplicate"}
		}
		return []string{"transition_not_allowed"}
	}
	broken := map[string]bool{}
	if len(m.missing(to, f.fields, mv.set)) > 0 || !m.oneOfMet(to, f.fields, mv.set) || (e.needsReason && mv.reason == "") {
		broken["required_fields_missing"] = true
	}
	for _, name := range m.summary[to] {
		v, sent := mv.edit[name]
		if !sent {
			v = f.summaryField(name)
		}
		if strings.TrimSpace(v) == "" {
			broken["required_fields_missing"] = true
		}
	}
	if !mv.human && e.summaryEdit && len(mv.edit) == 0 && !f.summaryEdited() {
		broken["summary_edit_required"] = true
	}
	if !mv.human && e.handoff && !f.handoffSince {
		broken["handoff_required"] = true
	}
	if !mv.human && !f.holds(mv.sid) && (e.requiresClaim || m.active[from] || m.active[to]) {
		broken["claim_required"] = true
	}
	if !mv.human && e.settleItems && f.unsettled[mv.actor]+f.unsettled["role:"+mv.role] > 0 {
		broken["items_unsettled"] = true
	}
	for _, sev := range e.findings {
		if f.openFindings[sev] > 0 {
			broken["blocked"] = true
		}
	}
	if e.questions && f.openQuestions > 0 {
		broken["blocked"] = true
	}
	for _, k := range e.waits {
		if f.openWaits[k] > 0 {
			broken["blocked"] = true
		}
	}
	if e.items != "" && f.openItems > 0 || e.items == "unverified" && f.unverifiedItems > 0 {
		broken["blocked"] = true
	}
	if lim := m.wip[to]; lim > 0 && to != from && f.inState[to] >= lim {
		broken["wip_limit_reached"] = true
	}
	var out []string
	for _, c := range stage10Order {
		if broken[c] {
			out = append(out, c)
		}
	}
	return out
}
