package workspace_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestValidateWarnsFloorLowered (ruling R398; guard floor_warning):
// config.validate warns floor_lowered for each way a config lowers the
// human-only floor, at its path and in plain words, ahead of the other
// warnings; the config as stored warns of none. A person may still save it
// (R82b).
func TestValidateWarnsFloorLowered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		validate := func(cfg workflow.Config) api.ConfigValidateOut {
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if !out.Valid {
				t.Fatalf("config.validate: %+v", out.Violations)
			}
			return out
		}
		floor := func(out api.ConfigValidateOut) map[string]string {
			m := map[string]string{}
			for _, v := range out.Warnings {
				if v.Code == workflow.WarnFloorLowered {
					m[v.Field] = v.Detail
				}
			}
			return m
		}
		if f := floor(validate(got.Config)); len(f) != 0 {
			t.Fatalf("the config as stored lowers nothing, but config.validate warns %+v", f)
		}

		next := got.Config
		next.DecisionKinds = append([]workflow.DecisionKind(nil), next.DecisionKindList()...)
		for i := range next.DecisionKinds {
			if next.DecisionKinds[i].Name == "merge" {
				// As drawn: Required ratification and a 24 h deadline, so
				// merge is no looser than the kinds after it.
				next.DecisionKinds[i].AnswerableBy = []string{workflow.AnswerableHuman, workflow.AnswerableRolePrefix + "coordinator"}
				next.DecisionKinds[i].Ratification, next.DecisionKinds[i].MinDeadline = workflow.RatificationRequired, 24*60*60
			}
		}
		fields := map[string]workflow.Field{}
		for n, f := range next.Fields {
			fields[n] = f
		}
		f := fields["wont_fix_reason"]
		f.WritableBy = ""
		fields["wont_fix_reason"] = f
		next.Fields = fields
		// A state no move reaches warns too, so the floor's have one to come first of.
		next.Workflow.States = append(append([]workflow.State(nil), next.Workflow.States...), workflow.State{Name: "parked", Category: workflow.CategoryBacklog})
		// A move between labelled states, named by their labels, and an
		// arc move: the arc workflow's floor counts too (R445).
		for i, s := range next.Workflow.States {
			switch s.Name {
			case "awaiting-approval":
				next.Workflow.States[i].Label = "Awaiting approval"
			case "approved":
				next.Workflow.States[i].Label = "Approved"
			}
		}
		next.Workflow.Transitions = append([]workflow.Transition(nil), next.Workflow.Transitions...)
		next.Edge("awaiting-approval", "approved").Guards.HumanOnly = false
		arc := workflow.ArcWorkflowSeed()
		for i := range arc.Transitions {
			if arc.Transitions[i].To == "to-shape" && arc.Transitions[i].From[0] == "idea" {
				arc.Transitions[i].Guards.HumanOnly = false
			}
		}
		next.ArcWorkflow = &arc
		out := validate(next)
		want := map[string]string{
			"moves.awaiting-approval->approved":  "Agents may now move a ticket from Awaiting approval to Approved. Only people could before.",
			"decision_kinds.merge.answerable_by": "Agents with the role coordinator may now answer merge decisions. Only people could before.",
			"fields.wont_fix_reason.writable_by": "Agents may now write wont_fix_reason. Only people could before.",
			"arc_workflow.moves.idea->to-shape":  "Agents may now move an arc from Idea to To shape. Only people could before.",
		}
		warned := floor(out)
		for k, words := range want {
			if warned[k] != words {
				t.Errorf("config.validate warns %q at %s; want %q", warned[k], k, words)
			}
		}
		if len(warned) != len(want) {
			t.Fatalf("config.validate warns %+v; want %+v", out.Warnings, want)
		}
		if len(out.Warnings) <= len(want) {
			t.Fatalf("no other warning to follow the floor's: %+v", out.Warnings)
		}
		for i, v := range out.Warnings {
			if (i < len(want)) != (v.Code == workflow.WarnFloorLowered) {
				t.Fatalf("the floor's warnings are not first: %+v", out.Warnings)
			}
		}

		// A person may still save it (R82b).
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"config": next, "expected_version": got.ConfigVersion}).
			WantStatus(t, http.StatusOK)
	})
}
