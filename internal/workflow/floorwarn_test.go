package workflow

import (
	"encoding/json"
	"testing"
)

// TestFloorWarnings (ruling R398): config.validate's floor_lowered
// warnings say, in plain words, what each change lets agents do, at the
// path the editor shows it on: a move or a state by the preview's key,
// everything else by FloorChanges' path.
func TestFloorWarnings(t *testing.T) {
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
	copyOf := func(c Config) Config {
		b, _ := json.Marshal(c)
		var out Config
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	off, on := false, true
	labels := func(c *Config, names map[string]string) {
		for i := range c.Workflow.States {
			if l, ok := names[c.Workflow.States[i].Name]; ok {
				c.Workflow.States[i].Label = l
			}
		}
	}
	// arc writes the arc workflow's seed out in c, and returns it.
	arc := func(c *Config) *Workflow {
		w := ArcWorkflowSeed()
		c.ArcWorkflow = &w
		return c.ArcWorkflow
	}
	for _, tc := range []struct {
		name, field, words string
		change             func(c *Config)
	}{
		// The words name states by their labels, and the arc workflow
		// counts as the ticket workflow does (R445).
		{"a labelled move", "moves.awaiting-approval->approved",
			"Agents may now move a ticket from Awaiting approval to Approved. Only people could before.",
			func(c *Config) {
				labels(c, map[string]string{"awaiting-approval": "Awaiting approval", "approved": "Approved"})
				c.Edge("awaiting-approval", "approved").Guards.HumanOnly = false
			}},
		{"a labelled state's wait", "states.awaiting-approval",
			"Tickets in Awaiting approval would no longer wait for a person's approval: agents may move them on.",
			func(c *Config) {
				labels(c, map[string]string{"awaiting-approval": "Awaiting approval"})
				for i := range c.Workflow.States {
					c.Workflow.States[i].AwaitsHuman = false
				}
			}},
		{"an arc move", "arc_workflow.moves.idea->to-shape",
			"Agents may now move an arc from Idea to To shape. Only people could before.",
			func(c *Config) {
				for i, e := range arc(c).Transitions {
					if e.To == "to-shape" {
						c.ArcWorkflow.Transitions[i].Guards.HumanOnly = false
					}
				}
			}},
		{"an arc move removed", "arc_workflow.moves.idea->to-shape",
			"Only people move an arc from Idea to To shape. Removing the move lets one added back in its place be open to agents.",
			func(c *Config) {
				w := arc(c)
				var keep []Transition
				for _, e := range w.Transitions {
					if e.To != "to-shape" {
						keep = append(keep, e)
					}
				}
				w.Transitions = keep
			}},
		{"a new arc move into a people-only state", "arc_workflow.moves.shaping->to-shape",
			"Agents may now move an arc from Shaping to To shape. Only people moved an arc into To shape before.",
			func(c *Config) {
				w := arc(c)
				w.Transitions = append(w.Transitions, Transition{From: []string{"shaping"}, To: "to-shape"})
			}},
		{"the arc's initial state", "arc_workflow.initial",
			"Agents may now make an arc that starts in To shape. Only people moved an arc into To shape before.",
			func(c *Config) { arc(c).Initial = "to-shape" }},
		{"merge to a role", "decision_kinds.merge.answerable_by",
			"Agents with the role coordinator may now answer merge decisions. Only people could before.",
			func(c *Config) {
				kind(c, "merge").AnswerableBy = []string{AnswerableHuman, AnswerableRolePrefix + "coordinator"}
			}},
		{"merge to any agent", "decision_kinds.merge.answerable_by",
			"Any agent addressed may now answer merge decisions. Only people could before.",
			func(c *Config) { kind(c, "merge").AnswerableBy = []string{AnswerableHuman, AnswerableAny} }},
		{"process to another role", "decision_kinds.process.answerable_by",
			"Agents with the role implementer may now answer process decisions too.",
			func(c *Config) {
				k := kind(c, "process")
				k.AnswerableBy = append(k.AnswerableBy, AnswerableRolePrefix+"implementer")
			}},
		{"a new kind", "decision_kinds.naming", "Any agent addressed may answer naming decisions, a new kind.",
			func(c *Config) {
				c.DecisionKinds = append(c.DecisionKinds, DecisionKind{Name: "naming", AnswerableBy: []string{AnswerableAny}})
			}},
		{"roles dropped", "decision_kinds.reversal.roles",
			"Any person may now answer reversal decisions. Only people with the role owner could before.",
			func(c *Config) { kind(c, "reversal").Roles = nil }},
		{"roles widened", "decision_kinds.reversal.roles", "People with the role implementer may now answer reversal decisions too.",
			func(c *Config) { kind(c, "reversal").Roles = []string{"owner", "implementer"} }},
		{"delegable", "decision_kinds.merge.delegable", "A person may now hand merge decisions to an agent to answer.",
			func(c *Config) { kind(c, "merge").Delegable = true }},
		{"auto_default", "decision_kinds.scope.auto_default", "Scope decisions may now take their default at the deadline, with no one answering.",
			func(c *Config) { kind(c, "scope").AutoDefault = true }},
		{"ratification", "decision_kinds.process.ratification", "Ratification of process decisions weakens from Required to On request.",
			func(c *Config) { kind(c, "process").Ratification = RatificationOnRequest }},
		{"writable_by", "fields.wont_fix_reason.writable_by", "Agents may now write wont_fix_reason. Only people could before.",
			func(c *Config) {
				f := c.Fields["wont_fix_reason"]
				f.WritableBy = ""
				c.Fields["wont_fix_reason"] = f
			}},
		{"a field removed", "fields.approval_comment",
			"Only people write approval_comment. Removing it lets a field added back in its place be open to agents.",
			func(c *Config) { delete(c.Fields, "approval_comment") }},
		{"an attribute", "human_only_fields", "Agents may now change a ticket's priority once it is made. Only people could before.",
			func(c *Config) { c.HumanOnlyFields = nil }},
		{"a human_only move", "moves.awaiting-approval->approved",
			"Agents may now move a ticket from awaiting-approval to approved. Only people could before.",
			func(c *Config) { c.Edge("awaiting-approval", "approved").Guards.HumanOnly = false }},
		{"a state's wait", "states.awaiting-approval",
			"Tickets in awaiting-approval would no longer wait for a person's approval: agents may move them on.",
			func(c *Config) {
				for i := range c.Workflow.States {
					c.Workflow.States[i].AwaitsHuman = false
				}
			}},
		// A new open move, and the initial state (R396, R399).
		{"a new move into a people-only state", "moves.in-review->approved",
			"Agents may now move a ticket from in-review to approved. Only people moved a ticket into approved before.",
			func(c *Config) {
				c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "approved"})
			}},
		{"a new move out of a people-only state", "moves.done->in-progress",
			"Agents may now move a ticket from done to in-progress. Only people moved a ticket out of done before.",
			func(c *Config) {
				c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"done"}, To: "in-progress"})
			}},
		{"a new move out of and into people-only states", "moves.done->approved",
			"Agents may now move a ticket from done to approved. Only people moved a ticket out of done or into approved before.",
			func(c *Config) {
				c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"done"}, To: "approved"})
			}},
		{"the initial state one only people move into", "workflow.initial",
			"Agents may now make a ticket that starts in approved. Only people moved a ticket into approved before.",
			func(c *Config) { c.Workflow.Initial = "approved" }},
		{"the initial state one that awaits a person", "workflow.initial",
			"Agents may now make a ticket that starts in awaiting-approval, where tickets wait for a person's approval.",
			func(c *Config) { c.Workflow.Initial = "awaiting-approval" }},
		{"finding_decline", "grants.finding_decline",
			"Holders of the role reviewer may now decline another's finding. Only its author or a person could before.",
			func(c *Config) { c.Grants = &Grants{FindingDecline: []string{"reviewer"}} }},
		{"answers_need_web", "answers_need_web",
			"A person's answer may now come from outside a signed-in browser, where an agent could send it. Only the web could before.",
			func(c *Config) { c.AnswersNeedWeb = &off }},
		{"provisioning_grants", "provisioning_grants", "Admins may now let agents add connections and members. Only people could before.",
			func(c *Config) { c.ProvisioningGrants = &on }},
		{"agents_may_save_docs", "agents_may_save_docs", "Agents may now save changes to documents at once. Before, an agent's change waited for someone to approve it.",
			func(c *Config) { c.AgentsMaySaveDocs = &on }},
		{"agents_may_shape", "agents_may_shape", "Agents at the projects permission's edit level may now move a project from Idea to To shape. Only people could before.",
			func(c *Config) { c.AgentsMayShape = &on }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := copyOf(base())
			tc.change(&next)
			got := FloorWarnings(base(), next)
			found := false
			for _, w := range got {
				if w.Code != WarnFloorLowered || w.Field == "" || w.Detail == "" {
					t.Fatalf("a warning without its code, path or words: %+v", w)
				}
				found = found || w.Field == tc.field && w.Detail == tc.words
			}
			if !found {
				t.Fatalf("got %+v; want %s: %q", got, tc.field, tc.words)
			}
		})
	}

	// Every clause says what agents gain in words of its own, at a path:
	// none reads the refusal's words.
	t.Run("every_change_worded", func(t *testing.T) {
		next := copyOf(base())
		next.Edge("awaiting-approval", "approved").Guards.HumanOnly = false
		next.HumanOnlyFields = nil
		delete(next.Fields, "approval_comment")
		f := next.Fields["wont_fix_reason"]
		f.WritableBy = ""
		next.Fields["wont_fix_reason"] = f
		for i := range next.Workflow.States {
			next.Workflow.States[i].AwaitsHuman = false
		}
		kind(&next, "merge").AnswerableBy = []string{AnswerableAny}
		kind(&next, "merge").Delegable = true
		kind(&next, "scope").AutoDefault = true
		kind(&next, "process").Ratification = RatificationNone
		kind(&next, "process").RatificationBlocks = false
		kind(&next, "reversal").Roles = nil
		next.Grants = &Grants{FindingDecline: []string{"reviewer"}}
		next.AnswersNeedWeb, next.ProvisioningGrants = &off, &on
		// A new open move into approved, where only people move a ticket,
		// and new tickets starting there (R396, R399).
		next.Workflow.Transitions = append(next.Workflow.Transitions, Transition{From: []string{"in-review"}, To: "approved"})
		next.Workflow.Initial = "approved"
		changes := FloorChanges(base(), next)
		if len(changes) < 14 {
			t.Fatalf("only %d floor changes: %+v", len(changes), changes)
		}
		at := map[string]bool{}
		for _, c := range changes {
			at[c.At] = true
			if c.Words == "" || c.At == "" {
				t.Errorf("%s (%s) has no words or path of its own: %+v", c.Path, c.Detail, c)
			}
		}
		for _, want := range []string{"moves.in-review->approved", "workflow.initial"} {
			if !at[want] {
				t.Errorf("no change at %s: %+v", want, changes)
			}
		}
	})

	// A change no clause words yet still warns, its refusal's words as a
	// sentence, at its path.
	t.Run("fallback", func(t *testing.T) {
		w := floorWarning(FloorChange{Path: "workflow.transitions", Detail: "the move from a to b would open"})
		if w.Code != WarnFloorLowered || w.Field != "workflow.transitions" || w.Detail != "The move from a to b would open." {
			t.Fatalf("got %+v", w)
		}
	})

	// The floor held: no warning.
	if got := FloorWarnings(base(), copyOf(base())); len(got) != 0 {
		t.Fatalf("the floor holds, but FloorWarnings says %+v", got)
	}
}
