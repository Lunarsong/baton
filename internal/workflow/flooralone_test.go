package workflow

import (
	"slices"
	"testing"
)

// TestFloorAlone (ruling R444): a config that only lowers the floor, by a
// flag, a removal or a new move, is alone, however its transitions are
// ordered or split; one that also changes anything else, raises the floor
// anywhere, or lowers nothing is not. The proposal package refuses a
// config.change proposal that is not alone (TestConfigProposalLowersFloor).
func TestFloorAlone(t *testing.T) {
	base := func() Config {
		c := Basic()
		c.DecisionKinds = SeedDecisionKinds()
		return c
	}
	edge := func(c *Config, from, to string) *Transition {
		e := c.Edge(from, to)
		if e == nil {
			t.Fatalf("no edge %s to %s", from, to)
		}
		return e
	}
	lower := func(c *Config) { edge(c, "awaiting-approval", "approved").Guards.HumanOnly = false }
	off, on := false, true
	// dropWait removes the awaits_human state and its moves.
	dropWait := func(c *Config) {
		var states []State
		for _, s := range c.Workflow.States {
			if !s.AwaitsHuman {
				states = append(states, s)
			}
		}
		c.Workflow.States = states
		var keep []Transition
		for _, tr := range c.Workflow.Transitions {
			if tr.To == "awaiting-approval" {
				continue
			}
			tr.From = slices.DeleteFunc(slices.Clone(tr.From), func(f string) bool { return f == "awaiting-approval" })
			if len(tr.From) > 0 {
				keep = append(keep, tr)
			}
		}
		c.Workflow.Transitions = keep
	}
	state := func(c *Config, name string) *State {
		for i := range c.Workflow.States {
			if c.Workflow.States[i].Name == name {
				return &c.Workflow.States[i]
			}
		}
		t.Fatalf("no state %s", name)
		return nil
	}
	// arcOpen writes the arc workflow's seed out in c with its move from
	// idea to to-shape open to agents, and returns it.
	arcOpen := func(c *Config) *Workflow {
		w := ArcWorkflowSeed()
		for i := range w.Transitions {
			if w.Transitions[i].To == "to-shape" {
				w.Transitions[i].Guards.HumanOnly = false
			}
		}
		c.ArcWorkflow = &w
		return c.ArcWorkflow
	}
	columns := func(c *Config) { c.Columns = map[string]Column{"in-progress": {WIP: 6}, "awaiting-approval": {WIP: 3}} }
	// before is what a case's config in force holds beyond base.
	before := map[string]func(c *Config){
		"awaits_human state removed with its column": columns,
		"and another column's limit":                 columns,
		"people-only field removed with its field set": func(c *Config) {
			state(c, "done").RequiredOneOf = [][]string{{"merged_revision"}, {"result_ref", "approval_comment"}}
		},
	}
	for _, tc := range []struct {
		name   string
		change func(c *Config)
		alone  bool
	}{
		// A removed state takes its board column with it, and a removed
		// people-only field the required fields and field sets naming it,
		// as validation asks (R445).
		// The arc workflow's floor counts as the tickets' (R445); an absent
		// arc workflow is the seed.
		{"arc human_only edge", func(c *Config) { arcOpen(c) }, true},
		{"arc edge and an arc state's label", func(c *Config) { arcOpen(c).States[0].Label = "Brief" }, false},
		{"arc edge and an arc raise", func(c *Config) {
			w := arcOpen(c)
			for i := range w.Transitions {
				if w.Transitions[i].To == "plan-review" {
					w.Transitions[i].Guards.HumanOnly = true
				}
			}
		}, false},
		{"arc seed written out", func(c *Config) {
			w := ArcWorkflowSeed()
			c.ArcWorkflow = &w
		}, false},
		{"awaits_human state removed with its column", func(c *Config) {
			dropWait(c)
			c.Columns = map[string]Column{"in-progress": {WIP: 6}}
		}, true},
		{"and another column's limit", func(c *Config) {
			dropWait(c)
			c.Columns = map[string]Column{"in-progress": {WIP: 5}}
		}, false},
		{"people-only field removed with the required field naming it", func(c *Config) {
			delete(c.Fields, "wont_fix_reason")
			state(c, "wont-fix").RequiredFields = nil
		}, true},
		{"people-only field removed with its field set", func(c *Config) {
			delete(c.Fields, "approval_comment")
			state(c, "done").RequiredOneOf = [][]string{{"merged_revision"}, {"result_ref"}}
		}, true},
		{"and a required field elsewhere", func(c *Config) {
			delete(c.Fields, "wont_fix_reason")
			state(c, "wont-fix").RequiredFields = nil
			state(c, "approved").RequiredFields = []string{"result_ref"}
		}, false},
		{"human_only edge", lower, true},
		{"human_only edge split off", func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"backlog"}, To: "wont-fix"})
			e := edge(c, "ready", "wont-fix")
			e.From = []string{"ready", "in-progress", "in-review", "awaiting-approval", "approved"}
		}, true},
		{"reordered", func(c *Config) {
			lower(c)
			slices.Reverse(c.Workflow.Transitions)
		}, true},
		{"human_only_fields", func(c *Config) { c.HumanOnlyFields = nil }, true},
		{"writable_by", func(c *Config) {
			f := c.Fields["wont_fix_reason"]
			f.WritableBy = ""
			c.Fields["wont_fix_reason"] = f
		}, true},
		{"answers_need_web", func(c *Config) { c.AnswersNeedWeb = &off }, true},
		{"provisioning_grants", func(c *Config) { c.ProvisioningGrants = &on }, true},
		{"agents_may_save_docs", func(c *Config) { c.AgentsMaySaveDocs = &on }, true},
		{"agents_may_save_docs and agent rules", func(c *Config) { c.AgentsMaySaveDocs, c.AgentRules = &on, "Be brief." }, false},
		{"agents_may_save_docs written out off", func(c *Config) { c.AgentsMaySaveDocs = &off }, false},
		{"edge removed", func(c *Config) {
			var keep []Transition
			for _, tr := range c.Workflow.Transitions {
				if tr.To != "approved" {
					keep = append(keep, tr)
				}
			}
			c.Workflow.Transitions = keep
		}, true},
		{"awaits_human state removed with its moves", dropWait, true},
		{"and a label", func(c *Config) {
			lower(c)
			c.Labels = append(c.Labels, "design")
		}, false},
		{"and a state's label", func(c *Config) {
			lower(c)
			c.Workflow.States[0].Label = "Inbox"
		}, false},
		{"and a new field", func(c *Config) {
			lower(c)
			c.Fields["notes"] = Field{Type: "text"}
		}, false},
		{"and a move's label", func(c *Config) {
			lower(c)
			edge(c, "backlog", "ready").Label = "groom"
		}, false},
		{"and a raise", func(c *Config) {
			lower(c)
			edge(c, "backlog", "ready").Guards.HumanOnly = true
		}, false},
		{"and the initial state", func(c *Config) {
			lower(c)
			c.Workflow.Initial = "ready"
		}, false},
		{"nothing lowered", func(c *Config) { c.Labels = append(c.Labels, "design") }, false},
		{"no change", func(c *Config) {}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cur, next := base(), base()
			if f := before[tc.name]; f != nil {
				f(&cur)
				f(&next)
			}
			tc.change(&next)
			// A lowering alone is a config validation passes, as a
			// proposal of it must.
			if p := Validate(next); tc.alone && len(p) > 0 {
				t.Fatalf("next is invalid: %+v", p)
			}
			if got := FloorAlone(cur, next); got != tc.alone {
				t.Fatalf("FloorAlone = %v; want %v (changes %+v)", got, tc.alone, FloorChanges(cur, next))
			}
		})
	}
}
