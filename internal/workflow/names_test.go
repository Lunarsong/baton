package workflow

import (
	"slices"
	"strings"
	"testing"

	"baton/internal/problem"
)

// TestHiddenNames (BAT-300): every name a config carries, added or edited
// with a character a reader does not see, is reported once at its field;
// the same name in the same place before is not, wherever its list has it
// now, and in another place it is. Baton's own names hide none.
func TestHiddenNames(t *testing.T) {
	const bad = "Re\u202eady"
	clean := func() Config {
		c, arc := Basic(), ArcWorkflowSeed()
		c.ArcWorkflow, c.DecisionKinds, c.Severities = &arc, SeedDecisionKinds(), slices.Clone(DefaultSeverities)
		c.Fields = map[string]Field{"size": {Type: FieldEnum, Values: []string{"s", "m"}}, "steps": {Type: FieldTable, Columns: []string{"what"}}}
		c.Labels, c.Limits, c.Grants = []string{"docs", "web"}, &Limits{}, &Grants{ClaimTakeover: &[]string{"coordinator"}}
		return c
	}
	fields := func(vs []problem.Violation) string {
		var out []string
		for _, v := range vs {
			if v.Code != problem.CodeConfigInvalid || !strings.Contains(v.Detail, `"Re\u202eady" holds the character U+202E, which a reader does not see`) {
				t.Errorf("%s: %s %q", v.Field, v.Code, v.Detail)
			}
			out = append(out, v.Field)
		}
		return strings.Join(out, " ")
	}
	if got := HiddenNames(Config{}, clean()); len(got) != 0 {
		t.Errorf("Baton's own names: %+v", got)
	}
	for field, edit := range map[string]func(c *Config){
		"workflow.states[1].name":             func(c *Config) { c.Workflow.States[1].Name = bad },
		"workflow.states[1].label":            func(c *Config) { c.Workflow.States[1].Label = bad },
		"workflow.transitions[0].label":       func(c *Config) { c.Workflow.Transitions[0].Label = bad },
		"arc_workflow.states[2].name":         func(c *Config) { c.ArcWorkflow.States[2].Name = bad },
		"arc_workflow.states[2].label":        func(c *Config) { c.ArcWorkflow.States[2].Label = bad },
		"arc_workflow.transitions[1].label":   func(c *Config) { c.ArcWorkflow.Transitions[1].Label = bad },
		"fields." + bad:                       func(c *Config) { c.Fields[bad] = Field{Type: FieldText} },
		"fields.size.values[1]":               func(c *Config) { c.Fields["size"].Values[1] = bad },
		"fields.steps.columns[0]":             func(c *Config) { c.Fields["steps"].Columns[0] = bad },
		"types[0]":                            func(c *Config) { c.Types[0] = bad },
		"arc_type":                            func(c *Config) { c.ArcTypeName = bad },
		"design_type":                         func(c *Config) { c.DesignTypeName = bad },
		"priorities[1]":                       func(c *Config) { c.Priorities[1] = bad },
		"labels[1]":                           func(c *Config) { c.Labels[1] = bad },
		"severities[0]":                       func(c *Config) { c.Severities[0] = bad },
		"decision_kinds[2].name":              func(c *Config) { c.DecisionKinds[2].Name = bad },
		"grants.claim_takeover[0]":            func(c *Config) { (*c.Grants.ClaimTakeover)[0] = bad },
		"approve_by_review.exclude_labels[0]": func(c *Config) { c.ApproveByReview = &ApproveByReview{ExcludeLabels: []string{bad}} },
		"approve_by_review.reviewer_roles[1]": func(c *Config) { c.ApproveByReview = &ApproveByReview{ReviewerRoles: []string{"qa", bad}} },
		"limits.roles." + bad:                 func(c *Config) { c.Limits.Roles = map[string]int{bad: 1} },
		"limits.agents." + bad:                func(c *Config) { c.Limits.Agents = map[string]int{bad: 1} },
	} {
		next := clean()
		edit(&next)
		if got := fields(HiddenNames(clean(), next)); got != field {
			t.Errorf("a name at %s is reported at %q", field, got)
		}
		if got := HiddenNames(next, next); len(got) != 0 {
			t.Errorf("the name at %s, there before: %+v", field, got)
		}
	}

	// One label on an edge of several moves is one problem; a name keeps its
	// place when its list changes, and has none on another state or move.
	shared := func(label string, from ...string) Config {
		c := clean()
		c.Workflow.Transitions = []Transition{{From: from, To: "done", Label: label}}
		return c
	}
	if got := fields(HiddenNames(shared("", "ready", "in-progress"), shared(bad, "ready", "in-progress"))); got != "workflow.transitions[0].label" {
		t.Errorf("a label two moves share: %q", got)
	}
	if got := fields(HiddenNames(shared(bad, "ready"), shared(bad, "ready", "in-progress"))); got != "workflow.transitions[0].label" {
		t.Errorf("the label on one more move: %q", got)
	}
	was, now := clean(), clean()
	was.Workflow.States[1].Label, now.Workflow.States[1].Label, was.Labels[1], now.Labels[1] = bad, bad, bad, bad
	slices.Reverse(now.Workflow.States)
	slices.Reverse(now.Labels)
	if got := HiddenNames(was, now); len(got) != 0 {
		t.Errorf("a new order of the states and the labels: %+v", got)
	}
	now.Workflow.States[0].Label = bad
	if got := fields(HiddenNames(was, now)); got != "workflow.states[0].label" {
		t.Errorf("the label on another state: %q", got)
	}
}
