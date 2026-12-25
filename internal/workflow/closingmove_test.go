package workflow

import "testing"

// TestClosingMove (BAT-269): the move that closes an approved ticket is
// found by the workflow's moves, never by a state's name: out of a state an
// approval leads into, into a done state, open to an agent with no review.
// A state still in review, one that waits for its approval (an arc's
// Checking among them) and one nobody approves into have none.
func TestClosingMove(t *testing.T) {
	config := func(edit func(*Config)) Config {
		c := Basic()
		if edit != nil {
			edit(&c)
		}
		return c
	}
	edge := func(c *Config, from, to string) *Transition {
		t.Helper()
		e := c.Edge(from, to)
		if e == nil {
			t.Fatalf("no move from %s to %s", from, to)
		}
		return e
	}
	arcs := config(nil)
	for _, tc := range []struct {
		name string
		cfg  Config
		want map[string]string // state to the closing move's target; every other state has none
	}{
		{"Basic", config(nil), map[string]string{"approved": "done"}},
		{"agents approve, and in-review has a reviewed move to done", config(func(c *Config) {
			edge(c, "awaiting-approval", "approved").Guards.HumanOnly = false
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "done", Guards: Guards{ReviewByOther: ReviewBySession}})
		}), map[string]string{"approved": "done"}},
		{"approved under another name", config(func(c *Config) {
			for i := range c.Workflow.States {
				if c.Workflow.States[i].Name == "approved" {
					c.Workflow.States[i].Name = "signed-off"
				}
			}
			for i := range c.Workflow.Transitions {
				e := &c.Workflow.Transitions[i]
				if e.To == "approved" {
					e.To = "signed-off"
				}
				for j := range e.From {
					if e.From[j] == "approved" {
						e.From[j] = "signed-off"
					}
				}
			}
		}), map[string]string{"signed-off": "done"}},
		{"only a person closes", config(func(c *Config) { edge(c, "approved", "done").Guards.HumanOnly = true }), nil},
		{"closing needs a review", config(func(c *Config) { edge(c, "approved", "done").Guards.ReviewByOther = true }), nil},
		{"nobody approves: in-review goes straight to done", config(func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "done"})
		}), map[string]string{"approved": "done"}},
		{"a reviewed state that awaits a person goes to done", config(func(c *Config) {
			edge(c, "in-review", "awaiting-approval").Guards.ReviewByOther = true
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"awaiting-approval"}, To: "done"})
		}), map[string]string{"approved": "done"}},
		{"a person moves work into in-review, which goes straight to done", config(func(c *Config) {
			edge(c, "in-progress", "in-review").Guards.HumanOnly = true
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "done"})
		}), map[string]string{"approved": "done"}},
		{"a review approves, with no state that awaits a person", config(func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "approved", Guards: Guards{ReviewByOther: true}})
			edge(c, "awaiting-approval", "approved").To = "in-review"
		}), map[string]string{"approved": "done"}},
		{"another session's review approves", config(func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "approved", Guards: Guards{ReviewByOther: ReviewBySession}})
			edge(c, "awaiting-approval", "approved").To = "in-review"
		}), map[string]string{"approved": "done"}},
		{"in-review goes to approved with no review, and only a person moves it to wont-fix", config(func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "approved"})
			edge(c, "awaiting-approval", "approved").To = "in-review"
		}), nil},
		{"two done states, the first a person's", config(func(c *Config) {
			edge(c, "approved", "done").Guards.HumanOnly = true
			c.Workflow.States = append(c.Workflow.States, State{Name: "shipped", Category: CategoryDone})
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"approved"}, To: "shipped"})
		}), map[string]string{"approved": "shipped"}},
		{"two done states, both open", config(func(c *Config) {
			c.Workflow.States = append(c.Workflow.States, State{Name: "shipped", Category: CategoryDone})
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"approved"}, To: "shipped"})
		}), map[string]string{"approved": "done"}},
		{"approved into a state that is work", config(func(c *Config) {
			for i := range c.Workflow.States {
				if c.Workflow.States[i].Name == "approved" {
					c.Workflow.States[i].Category = CategoryActive
				}
			}
		}), nil},
		{"an arc in Checking still awaits its approval", *arcs.ForType(arcs.ArcType()), nil},
	} {
		for _, s := range tc.cfg.Workflow.States {
			e, ok := tc.cfg.ClosingMove(s.Name)
			if want := tc.want[s.Name]; ok != (want != "") || e.To != want {
				t.Errorf("%s: %s closes by a move to %q (%v); want %q", tc.name, s.Name, e.To, ok, want)
			}
		}
	}
}
