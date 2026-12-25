package workflow

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// columned is Basic with a column WIP limit of 6 on in-progress, which the
// diff tests change.
func columned() Config {
	c := Basic()
	c.Columns = map[string]Column{"in-progress": {WIP: 6}}
	return c
}

// edit returns columned with fn applied to a deep copy.
func edit(fn func(c *Config)) Config {
	c := Basic()
	states := append([]State(nil), c.Workflow.States...)
	c.Workflow.States = states
	edges := make([]Transition, len(c.Workflow.Transitions))
	for i, e := range c.Workflow.Transitions {
		e.From = append([]string(nil), e.From...)
		edges[i] = e
	}
	c.Workflow.Transitions = edges
	c.Columns = map[string]Column{"in-progress": {WIP: 6}}
	fn(&c)
	return c
}

func drop(c *Config, state string) {
	var keep []State
	for _, s := range c.Workflow.States {
		if s.Name != state {
			keep = append(keep, s)
		}
	}
	c.Workflow.States = keep
	var edges []Transition
	for _, e := range c.Workflow.Transitions {
		if e.To == state {
			continue
		}
		var from []string
		for _, f := range e.From {
			if f != state {
				from = append(from, f)
			}
		}
		if len(from) > 0 {
			e.From = from
			edges = append(edges, e)
		}
	}
	c.Workflow.Transitions = edges
}

func paths(cs []Change) map[string]Change {
	out := map[string]Change{}
	for _, c := range cs {
		out[c.Path] = c
	}
	return out
}

// TestConfigDiffKeyed (slice 2d plan, section 7): config.validate's
// changes are keyed by state key and move, never by array index, so a
// reorder reads as one order change and a relabel as one label change.
// Guard diff_keyed.
func TestConfigDiffKeyed(t *testing.T) {
	if d := Diff(Basic(), Basic()); len(d) != 0 {
		t.Fatalf("no edit: %+v", d)
	}
	next := edit(func(c *Config) {
		s := c.Workflow.States
		s[3], s[4] = s[4], s[3] // awaiting-approval before in-review
		s[4].Label = "Review"
		c.Workflow.States = append(s, State{Name: "blocked", Category: CategoryActive})
		c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "blocked"})
		c.Workflow.Transitions[2].Guards.AllowedRoles = []string{"implementer"}
		c.Columns["in-progress"] = Column{WIP: 4}
		c.Labels = []string{"checkout"}
	})
	got := paths(Diff(columned(), next))
	want := map[string][2]string{
		"states.in-review.label":                            {"In review", "Review"},
		"states.blocked":                                    {"", "blocked"},
		"states.in-progress.wip":                            {"6", "4"},
		"moves.in-progress->blocked":                        {"", "in-progress->blocked"},
		"moves.in-progress->in-review.guards.allowed_roles": {"", `["implementer"]`},
		"labels": {"[]", `["checkout"]`},
	}
	for p, w := range want {
		if c, ok := got[p]; !ok || c.Before != w[0] || c.After != w[1] {
			t.Errorf("%s: %+v, want %q → %q", p, c, w[0], w[1])
		}
	}
	if c := got["states.order"]; !strings.Contains(c.After, "awaiting-approval, in-review") {
		t.Errorf("states.order: %+v", c)
	}
	if len(got) != len(want)+1 {
		t.Errorf("%d changes, want %d: %+v", len(got), len(want)+1, got)
	}
	removed := paths(Diff(columned(), edit(func(c *Config) { drop(c, "approved") })))
	if c, ok := removed["states.approved"]; !ok || c.After != "" || len(removed) != 1 {
		t.Errorf("removing approved: %+v", removed)
	}
}

// TestRemovedStateCountsOnce (R195; 2d.md, "How changes are counted"): a
// removed state is one change, the moves removed with it listed under it
// and not counted again. A move between two removed states is listed once,
// under whichever comes first in the config diffed from, and a move removed
// between kept states stays a change of its own.
func TestRemovedStateCountsOnce(t *testing.T) {
	d := Diff(columned(), edit(func(c *Config) { drop(c, "in-review") }))
	six := []string{"approved->in-review", "awaiting-approval->in-review", "in-progress->in-review", "in-review->awaiting-approval", "in-review->in-progress", "in-review->wont-fix", "ready->in-review"}
	if len(d) != 1 || d[0].Path != "states.in-review" || d[0].Before != "in-review" || d[0].After != "" || !slices.Equal(d[0].Moves, six) {
		t.Fatalf("removing in-review, with its seven moves: %+v, want one change listing %v", d, six)
	}
	d = Diff(columned(), edit(func(c *Config) {
		drop(c, "awaiting-approval")
		drop(c, "approved")
		c.Workflow.Transitions = c.Workflow.Transitions[1:] // backlog->ready
	}))
	want := []Change{
		{Path: "states.awaiting-approval", Before: "awaiting-approval",
			Moves: []string{"awaiting-approval->approved", "awaiting-approval->in-review", "awaiting-approval->wont-fix", "in-review->awaiting-approval"}},
		{Path: "states.approved", Before: "approved", Moves: []string{"approved->done", "approved->in-review", "approved->wont-fix"}},
		{Path: "moves.backlog->ready", Before: "backlog->ready"},
	}
	if fmt.Sprint(d) != fmt.Sprint(want) {
		t.Fatalf("two states and a move removed:\n got %+v\nwant %+v", d, want)
	}
}

// TestStateProblems (slice 2d plan, sections 2 and 4; rulings 8 and 9):
// each problem a state map and the occupied states raise, keyed by state.
// Guards state_map_required, remap_terminal and dead_end_in_use.
func TestStateProblems(t *testing.T) {
	noApproved := edit(func(c *Config) { drop(c, "approved") })
	noAwaiting := edit(func(c *Config) { drop(c, "awaiting-approval") })
	for _, tc := range []struct {
		name     string
		next     Config
		m        StateMap
		occupied map[string]int
		want     []string // code field
	}{
		{"removed, unmapped", noApproved, nil, map[string]int{"approved": 2},
			[]string{"state_in_use workflow.states.approved"}},
		{"removed, mapped", noApproved, StateMap{"approved": "in-review"}, map[string]int{"approved": 2}, nil},
		{"empty, mapped", noApproved, StateMap{"approved": "in-review"}, nil, nil},
		{"empty, unmapped", noApproved, nil, map[string]int{"done": 3}, nil},
		{"kept source", noApproved, StateMap{"ready": "backlog"}, nil, []string{"remap_invalid state_map.ready"}},
		{"unknown source", noApproved, StateMap{"nope": "backlog"}, nil, []string{"remap_invalid state_map.nope"}},
		{"removed target", noApproved, StateMap{"approved": "approved"}, map[string]int{"approved": 1},
			[]string{"remap_invalid state_map.approved"}},
		{"Approve's target", noAwaiting, StateMap{"awaiting-approval": "approved"}, map[string]int{"awaiting-approval": 1},
			[]string{"remap_invalid state_map.awaiting-approval"}},
		// R176: only Approve's target is barred; Reject moves a ticket
		// away from approval, so its target may be a map's.
		{"Reject's target", noAwaiting, StateMap{"awaiting-approval": "in-review"}, map[string]int{"awaiting-approval": 1}, nil},
		{"open to done", noApproved, StateMap{"approved": "done"}, map[string]int{"approved": 1},
			[]string{"remap_terminal state_map.approved"}},
		{"too large", noApproved, StateMap{"approved": "in-review"}, map[string]int{"approved": 1001},
			[]string{"remap_too_large state_map"}},
		{"category across", edit(func(c *Config) { c.Workflow.States[5].Category = CategoryDone }), nil, map[string]int{"approved": 1},
			[]string{"category_in_use workflow.states.approved.category"}},
		{"occupied dead end", edit(func(c *Config) { c.Workflow.Transitions = c.Workflow.Transitions[:7] }), nil, map[string]int{"approved": 1},
			[]string{"dead_end_in_use workflow.states.approved"}},
		{"remapped into a dead end", edit(func(c *Config) {
			drop(c, "approved")
			c.Workflow.States = append(c.Workflow.States, State{Name: "parked", Category: CategoryActive})
		}), StateMap{"approved": "parked"}, map[string]int{"approved": 1}, []string{"dead_end_in_use workflow.states.parked"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, v := range StateProblems(Basic(), tc.next, tc.m, tc.occupied) {
				got = append(got, v.Code+" "+v.Field)
				if v.Code != ProblemRemapInvalid && v.Code != ProblemRemapTooLarge && !strings.Contains(v.Detail, "ticket") {
					t.Errorf("%s: the detail names no count: %q", v.Code, v.Detail)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestWarnings: what is allowed but worth a look, never a refusal.
func TestWarnings(t *testing.T) {
	cfg := edit(func(c *Config) {
		c.Workflow.States = append(c.Workflow.States, State{Name: "parked", Category: CategoryActive})
		c.Workflow.States[3].RequiredFields = append(c.Workflow.States[3].RequiredFields, "approval_comment")
	})
	var got []string
	for _, v := range Warnings(cfg, map[string]int{"in-progress": 7}) {
		got = append(got, v.Code+" "+v.Field)
	}
	want := "[wip_below_count workflow.states.in-progress.wip state_unreachable workflow.states.parked dead_end workflow.states.parked]"
	if fmt.Sprint(got) != want {
		t.Errorf("warnings %v, want %s", got, want)
	}
	added := RequiredFieldsAdded(Basic(), cfg, map[string]int{"in-review": 2, "done": 1})
	if len(added) != 1 || added[0].Field != "workflow.states.in-review.required_fields" || !strings.Contains(added[0].Detail, "approval_comment") {
		t.Errorf("required fields added: %+v", added)
	}
}

// TestApproveIntoDone (R189's B3-G10): with approve going straight to a
// done state, F10 reads the edge labelled approve, so reject's target may
// take a removed state's tickets, and the warnings say the review does not
// offer that approve as Approve.
func TestApproveIntoDone(t *testing.T) {
	straight := func(c *Config) {
		for i := range c.Workflow.Transitions {
			if c.Workflow.Transitions[i].Label == "approve" {
				c.Workflow.Transitions[i].To = "done"
			}
		}
	}
	old := edit(straight)
	next := edit(func(c *Config) { straight(c); drop(c, "awaiting-approval") })
	occupied := map[string]int{"awaiting-approval": 1}
	if got := StateProblems(old, next, StateMap{"awaiting-approval": "in-review"}, occupied); len(got) != 0 {
		t.Errorf("reject's target: %+v, want no problem", got)
	}
	if got := StateProblems(old, next, StateMap{"awaiting-approval": "done"}, occupied); len(got) != 1 || got[0].Code != ProblemRemapInvalid {
		t.Errorf("approve's target: %+v, want remap_invalid", got)
	}
	var got []string
	for _, v := range Warnings(old, nil) {
		if v.Code == WarnApproveIntoDone {
			got = append(got, v.Field+": "+v.Detail)
		}
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], `workflow.states.awaiting-approval: "awaiting-approval"'s approve goes to "done", a done state`) {
		t.Errorf("approve into done: %q", got)
	}
	for _, v := range Warnings(Basic(), nil) {
		if v.Code == WarnApproveIntoDone {
			t.Errorf("Basic: %+v", v)
		}
	}
}

// TestValidateEditorLimits (slice 2d plan, section 3): 50 states, 500
// moves, 40-character labels and 500-character descriptions.
func TestValidateEditorLimits(t *testing.T) {
	cfg := edit(func(c *Config) {
		c.Workflow.States[1].Label = strings.Repeat("é", MaxStateLabel+1)
		c.Workflow.States[2].Description = strings.Repeat("x", MaxStateDescription+1)
		for i := len(c.Workflow.States); i <= MaxStates; i++ {
			c.Workflow.States = append(c.Workflow.States, State{Name: fmt.Sprintf("s%d", i), Category: CategoryActive})
		}
		var all []string
		for _, s := range c.Workflow.States {
			all = append(all, s.Name)
		}
		for _, s := range c.Workflow.States[:11] {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: all, To: s.Name})
		}
	})
	var got []string
	for _, v := range Validate(cfg) {
		if strings.Contains(v.Detail, "at most") || strings.Contains(v.Detail, "is over") {
			got = append(got, v.Field)
		}
	}
	want := "[workflow.states workflow.transitions workflow.states.ready.label workflow.states.in-progress.description]"
	if fmt.Sprint(got) != want {
		t.Errorf("limits %v, want %s", got, want)
	}
	if vs := Validate(Basic()); len(vs) != 0 {
		t.Errorf("Basic: %+v", vs)
	}
}
