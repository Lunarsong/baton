package workflow

import (
	"fmt"
	"sort"
	"unicode"

	"baton/internal/guard"
	"baton/internal/problem"
)

var guardConfigNameHidden = guard.Declare("config_name_hidden",
	"a config may add a name that holds characters a reader does not see, so it may read as another")

// HiddenIn returns the first character of a name, a workspace's or one its
// config carries, that a reader does not see and that could make the name
// read otherwise: an invisible one (Invisible) or a line break, Unicode's
// own U+2028 and U+2029 among them. The joiners U+200C and U+200D and the
// variation selectors stay allowed: emoji and some scripts need them.
func HiddenIn(name string) (rune, bool) {
	for _, r := range name {
		if Invisible(r) && r != 0x200c && r != 0x200d && !unicode.Is(unicode.Variation_Selector, r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			return r, true
		}
	}
	return 0, false
}

// HiddenNames reports each name next adds or edits that hides a character
// (HiddenIn). A name cur holds already, in the same place, stays, so a
// config that has one can still be changed elsewhere: Validate, which a
// stored config must pass, knows nothing of this rule.
func HiddenNames(cur, next Config) []problem.Violation {
	if guardConfigNameHidden.Off() {
		return nil
	}
	held := map[configName]bool{}
	for _, n := range configNames(cur) {
		n.field = ""
		held[n] = true
	}
	var out []problem.Violation
	for _, n := range configNames(next) {
		field := n.field
		n.field = ""
		r, hidden := HiddenIn(n.name)
		if !hidden || held[n] || len(out) > 0 && out[len(out)-1].Field == field {
			continue
		}
		out = append(out, problem.Violation{Code: problem.CodeConfigInvalid, Field: field,
			Detail: fmt.Sprintf("the %s %q holds the character U+%04X, which a reader does not see and which could make it read as another name; write it without that character", n.what, n.name, r)})
	}
	return out
}

// configName is one name a config carries: place is where it stands by
// key, whatever is listed before it, and field where a violation says so.
type configName struct{ place, field, what, name string }

// configNames lists the names a config carries that no pattern limits: a
// role label and an agent's handle have one where Validate checks them, and
// a name that must be one of these (a move's states, a required field) is
// checked there.
func configNames(cfg Config) []configName {
	var out []configName
	add := func(place, field, what, name string) { out = append(out, configName{place, field, what, name}) }
	list := func(at, what string, names []string) {
		for i, n := range names {
			add(at, fmt.Sprintf("%s[%d]", at, i), what, n)
		}
	}
	keys := func(at, what string, limits map[string]int) {
		names := make([]string, 0, len(limits))
		for n := range limits {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			add(at, at+"."+n, what, n)
		}
	}
	flow := func(at string, w Workflow) {
		for i, s := range w.States {
			field := fmt.Sprintf("%s.states[%d]", at, i)
			add(at+".states", field+".name", "state name", s.Name)
			add(at+".states."+s.Name, field+".label", "state label", s.Label)
		}
		for i, t := range w.Transitions {
			for _, from := range t.From {
				add(at+".moves."+from+"->"+t.To, fmt.Sprintf("%s.transitions[%d].label", at, i), "move label", t.Label)
			}
		}
	}
	flow("workflow", cfg.Workflow)
	if cfg.ArcWorkflow != nil {
		flow("arc_workflow", *cfg.ArcWorkflow)
	}
	for _, name := range fieldNames(cfg) {
		at := "fields." + name
		add("fields", at, "field name", name)
		list(at+".columns", "column name", cfg.Fields[name].Columns)
		list(at+".values", "value", cfg.Fields[name].Values)
	}
	list("types", "type name", cfg.Types)
	add("arc_type", "arc_type", "type name", cfg.ArcTypeName)
	add("design_type", "design_type", "type name", cfg.DesignTypeName)
	list("priorities", "priority name", cfg.Priorities)
	list("labels", "label name", cfg.Labels)
	list("severities", "severity name", cfg.Severities)
	for i, k := range cfg.DecisionKinds {
		add("decision_kinds", fmt.Sprintf("decision_kinds[%d].name", i), "decision kind name", k.Name)
	}
	if cfg.Grants != nil && cfg.Grants.ClaimTakeover != nil {
		list("grants.claim_takeover", "role", *cfg.Grants.ClaimTakeover)
	}
	if a := cfg.ApproveByReview; a != nil {
		list("approve_by_review.exclude_labels", "label name", a.ExcludeLabels)
		list("approve_by_review.reviewer_roles", "role", a.ReviewerRoles)
	}
	if cfg.Limits != nil {
		keys("limits.roles", "role", cfg.Limits.Roles)
		keys("limits.agents", "agent", cfg.Limits.Agents)
	}
	return out
}
