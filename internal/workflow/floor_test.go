package workflow

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestFloorChanges (ruling R82b): each way a config can lower the
// human-only floor is found against the config in force, by name and not
// by place; what tightens it, reorders it or writes out its defaults is
// not. The proposal package takes such a config.change proposal only
// alone, with a reason (TestConfigProposalCannotLowerFloor, guard
// proposal_config_floor; TestConfigProposalLowersFloor).
func TestFloorChanges(t *testing.T) {
	base := func() Config {
		c := Basic()
		c.DecisionKinds = SeedDecisionKinds()
		return c
	}
	kind := func(c *Config, name string) *DecisionKind {
		for i := range c.DecisionKinds {
			if c.DecisionKinds[i].Name == name {
				return &c.DecisionKinds[i]
			}
		}
		t.Fatalf("no kind %s", name)
		return nil
	}
	edge := func(c *Config, from, to string) *Transition {
		e := c.Edge(from, to)
		if e == nil {
			t.Fatalf("no edge %s to %s", from, to)
		}
		return e
	}
	off, on := false, true
	for _, tc := range []struct {
		name   string
		change func(c *Config)
		path   string // "" when the floor holds
	}{
		{"human_only edge", func(c *Config) { edge(c, "awaiting-approval", "approved").Guards.HumanOnly = false }, "workflow.transitions"},
		{"human_only edge split off", func(c *Config) {
			// One from-state of the wont-fix edge given its own edge
			// without the guard.
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"backlog"}, To: "wont-fix"})
			e := edge(c, "ready", "wont-fix")
			e.From = []string{"ready", "in-progress", "in-review", "awaiting-approval", "approved"}
		}, "workflow.transitions"},
		{"human_only_fields", func(c *Config) { c.HumanOnlyFields = nil }, "human_only_fields"},
		{"writable_by", func(c *Config) {
			f := c.Fields["wont_fix_reason"]
			f.WritableBy = ""
			c.Fields["wont_fix_reason"] = f
		}, "fields.wont_fix_reason.writable_by"},
		{"awaits_human", func(c *Config) {
			for i := range c.Workflow.States {
				c.Workflow.States[i].AwaitsHuman = false
			}
		}, "workflow.states"},
		{"answerable_by any", func(c *Config) { kind(c, "merge").AnswerableBy = []string{AnswerableHuman, AnswerableAny} }, "decision_kinds.merge.answerable_by"},
		{"answerable_by a role", func(c *Config) {
			k := kind(c, "process")
			k.AnswerableBy = append(k.AnswerableBy, AnswerableRolePrefix+"implementer")
		}, "decision_kinds.process.answerable_by"},
		{"a new kind agents answer", func(c *Config) {
			c.DecisionKinds = append(c.DecisionKinds, DecisionKind{Name: "naming", AnswerableBy: []string{AnswerableAny}})
		}, "decision_kinds.naming"},
		{"roles dropped", func(c *Config) { kind(c, "reversal").Roles = nil }, "decision_kinds.reversal.roles"},
		{"roles widened", func(c *Config) { kind(c, "reversal").Roles = []string{"owner", "implementer"} }, "decision_kinds.reversal.roles"},
		{"delegable", func(c *Config) { kind(c, "merge").Delegable = true }, "decision_kinds.merge.delegable"},
		{"auto_default", func(c *Config) { kind(c, "scope").AutoDefault = true }, "decision_kinds.scope.auto_default"},
		{"ratification", func(c *Config) { kind(c, "process").Ratification = RatificationOnRequest }, "decision_kinds.process.ratification"},
		{"finding_decline", func(c *Config) { c.Grants = &Grants{FindingDecline: []string{"reviewer"}} }, "grants.finding_decline"},
		{"answers_need_web", func(c *Config) { c.AnswersNeedWeb = &off }, "answers_need_web"},
		{"provisioning_grants", func(c *Config) { c.ProvisioningGrants = &on }, "provisioning_grants"},
		{"agents_may_save_docs", func(c *Config) { c.AgentsMaySaveDocs = &on }, "agents_may_save_docs"},
		// Shape this opens to agents at edit (BAT-D32, the owner's answer).
		{"agents_may_shape", func(c *Config) { c.AgentsMayShape = &on }, "agents_may_shape"},
		// Removing what only people may do lowers the floor (R395): what is
		// added back in its place could be open to agents.
		{"a human-only field removed", func(c *Config) { delete(c.Fields, "approval_comment") }, "fields.approval_comment"},
		{"a human-only field renamed", func(c *Config) {
			f := c.Fields["approval_comment"]
			delete(c.Fields, "approval_comment")
			f.WritableBy = ""
			c.Fields["approval_note"] = f
		}, "fields.approval_comment"},
		{"a human_only edge removed", func(c *Config) {
			var keep []Transition
			for _, e := range c.Workflow.Transitions {
				if e.To != "approved" {
					keep = append(keep, e)
				}
			}
			c.Workflow.Transitions = keep
		}, "workflow.transitions"},
		{"an awaits_human state removed", func(c *Config) {
			var keep []State
			for _, s := range c.Workflow.States {
				if !s.AwaitsHuman {
					keep = append(keep, s)
				}
			}
			c.Workflow.States = keep
		}, "workflow.states"},

		{"a label", func(c *Config) { c.Labels = append(c.Labels, "design") }, ""},
		{"a new human_only edge", func(c *Config) { edge(c, "backlog", "ready").Guards.HumanOnly = true }, ""},
		{"a field agents write removed", func(c *Config) { delete(c.Fields, "result_ref") }, ""},
		{"a new field writable by agents", func(c *Config) { c.Fields["notes"] = Field{Type: FieldText, Max: 200} }, ""},
		{"an edge agents take removed", func(c *Config) {
			var keep []Transition
			for _, e := range c.Workflow.Transitions {
				if e.To != "in-progress" || e.From[0] != "in-review" {
					keep = append(keep, e)
				}
			}
			c.Workflow.Transitions = keep
		}, ""},
		{"a state that awaits no human removed", func(c *Config) {
			var keep []State
			for _, s := range c.Workflow.States {
				if s.Name != "approved" {
					keep = append(keep, s)
				}
			}
			c.Workflow.States = keep
		}, ""},
		// A new move into a state only people move a ticket into, or out of
		// one only people move a ticket out of, lowers it (R396); one that
		// is human_only itself, or touches no such state, does not.
		{"a new state with an open move into wont-fix", func(c *Config) {
			c.Workflow.States = append(c.Workflow.States, State{Name: "on-hold", Category: CategoryReview})
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "on-hold"},
				Transition{From: []string{"on-hold"}, To: "wont-fix"})
		}, "workflow.transitions"},
		{"an open move out of done", func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"done"}, To: "in-progress"})
		}, "workflow.transitions"},
		{"an open move out of awaiting-approval", func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"awaiting-approval"}, To: "in-progress"})
		}, "workflow.transitions"},
		{"an open move into approved", func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "approved"})
		}, "workflow.transitions"},
		{"a new state with a human_only move into wont-fix", func(c *Config) {
			c.Workflow.States = append(c.Workflow.States, State{Name: "on-hold", Category: CategoryReview})
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "on-hold"},
				Transition{From: []string{"on-hold"}, To: "wont-fix", Guards: Guards{HumanOnly: true}})
		}, ""},
		{"a new state agents reach and leave", func(c *Config) {
			c.Workflow.States = append(c.Workflow.States, State{Name: "on-hold", Category: CategoryReview})
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "on-hold"},
				Transition{From: []string{"on-hold"}, To: "in-progress"})
		}, ""},
		{"an open move into a state agents reach", func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"backlog"}, To: "in-progress"})
		}, ""},
		{"an open move into a state no move reaches", func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"ready"}, To: "backlog"})
		}, ""},
		// A new ticket starts in the initial state (R399).
		{"the initial state one only people move a ticket into", func(c *Config) { c.Workflow.Initial = "approved" }, "workflow.initial"},
		{"the initial state one that awaits a human", func(c *Config) { c.Workflow.Initial = "awaiting-approval" }, "workflow.initial"},
		{"the initial state one agents reach", func(c *Config) { c.Workflow.Initial = "ready" }, ""},
		{"the initial state a new one no move reaches", func(c *Config) {
			c.Workflow.States = append(c.Workflow.States, State{Name: "inbox", Category: CategoryBacklog})
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"inbox"}, To: "backlog"})
			c.Workflow.Initial = "inbox"
		}, ""},
		{"kinds reordered", func(c *Config) {
			k := c.DecisionKinds
			k[0], k[len(k)-1] = k[len(k)-1], k[0]
		}, ""},
		{"stricter kind", func(c *Config) { kind(c, "technical").AnswerableBy = []string{AnswerableHuman} }, ""},
		{"defaults written out", func(c *Config) { c.AnswersNeedWeb, c.ProvisioningGrants = &on, &off }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := base()
			// Change a deep copy, so that the config in force is untouched.
			b, _ := json.Marshal(next)
			next = Config{}
			if err := json.Unmarshal(b, &next); err != nil {
				t.Fatal(err)
			}
			tc.change(&next)
			got := FloorChanges(base(), next)
			if tc.path == "" {
				if len(got) != 0 {
					t.Fatalf("the floor holds, but FloorChanges says %+v", got)
				}
				return
			}
			if len(got) == 0 {
				t.Fatalf("no floor change found; want one at %s", tc.path)
			}
			for _, ch := range got {
				if ch.Path != tc.path || ch.Detail == "" {
					t.Fatalf("got %+v, want only %s", got, tc.path)
				}
			}
		})
	}
	// A config whose kinds are absent reads the seed's, on either side.
	if got := FloorChanges(Basic(), base()); len(got) != 0 {
		t.Fatalf("the seed kinds written out: %+v", got)
	}
	cur := Basic()
	next := Basic()
	next.AnswersNeedWeb = &off
	got := FloorChanges(cur, next)
	if len(got) != 1 || !strings.Contains(got[0].Detail, "web session") {
		t.Fatalf("answers_need_web off: %+v", got)
	}

	// A kind's pending ratification that stops blocking (ruling R88): no
	// seed kind blocks, so the config in force sets it on process (the
	// stricter of the two agent kinds, so the order stays valid).
	blocking := base()
	kind(&blocking, "process").RatificationBlocks = true
	got = FloorChanges(blocking, base())
	if len(got) != 1 || got[0].Path != "decision_kinds.process.ratification_blocks" || !strings.Contains(got[0].Detail, "no longer block") {
		t.Fatalf("ratification_blocks dropped: %+v", got)
	}
	// Turning it on tightens, which lowers nothing.
	if got := FloorChanges(base(), blocking); len(got) != 0 {
		t.Fatalf("ratification_blocks turned on: %+v", got)
	}

	// A field human_only_fields names is people-only, as writable_by human
	// makes it (R395): removing it lowers the floor, and so does dropping
	// its name; what keeps it people-only either way lowers nothing.
	notes := func(writable string, named bool) Config {
		c := base()
		c.Fields["notes"] = Field{Type: FieldText, Max: 200, WritableBy: writable}
		if named {
			c.HumanOnlyFields = append(c.HumanOnlyFields, "notes")
		}
		return c
	}
	for _, tc := range []struct {
		name      string
		cur, next Config
		path      string // "" when the floor holds
	}{
		{"named, removed", notes("", true), base(), "fields.notes"},
		{"named, its name dropped", notes("", true), notes("", false), "human_only_fields"},
		{"named, writable_by human kept", notes(WritableByHuman, true), notes(WritableByHuman, false), ""},
		{"named, writable_by dropped", notes(WritableByHuman, true), notes("", true), ""},
		{"writable_by human, named instead", notes(WritableByHuman, false), notes("", true), ""},
		{"writable_by human, removed", notes(WritableByHuman, false), base(), "fields.notes"},
	} {
		got := FloorChanges(tc.cur, tc.next)
		switch {
		case tc.path == "" && len(got) != 0:
			t.Errorf("%s: the floor holds, but FloorChanges says %+v", tc.name, got)
		case tc.path != "" && (len(got) != 1 || got[0].Path != tc.path || got[0].Detail == ""):
			t.Errorf("%s: got %+v, want one change at %s", tc.name, got, tc.path)
		}
	}

	// A new move names the state only people move a ticket into, or out
	// of, once each (R396).
	moves := base()
	moves.Workflow.Transitions = append(moves.Workflow.Transitions, Transition{From: []string{"done"}, To: "approved"},
		Transition{From: []string{"in-review"}, To: "approved"}, Transition{From: []string{"done", "in-review"}, To: "in-progress"})
	want := []string{
		"the new move from done to approved would let agents move a ticket out of done and into approved, which only a human does now",
		"the new move from done to in-progress would let agents move a ticket out of done, which only a human does now",
		"the new move from in-review to approved would let agents move a ticket into approved, which only a human does now",
	}
	var said []string
	for _, ch := range FloorChanges(base(), moves) {
		said = append(said, ch.Path+": "+ch.Detail)
	}
	if strings.Join(said, "\n") != "workflow.transitions: "+strings.Join(want, "\nworkflow.transitions: ") {
		t.Errorf("new moves: got\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}

	// The initial state names where a new ticket would start, and why
	// (R399).
	for state, want := range map[string]string{
		"approved":          "a new ticket would start in approved, which only a human moves a ticket into now",
		"awaiting-approval": "a new ticket would start in awaiting-approval, which awaits a human",
	} {
		next := base()
		next.Workflow.Initial = state
		if got := FloorChanges(base(), next); len(got) != 1 || got[0].Detail != want {
			t.Errorf("the initial state %s: got %+v, want %q", state, got, want)
		}
	}
}
