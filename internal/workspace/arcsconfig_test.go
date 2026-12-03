package workspace_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
	"baton/internal/workspace"
)

// TestArcsConfigValidated (arcs plan, section 2's config.change row;
// B1-G15's ruling; guards arc_workflow_valid, approvers_arc_only and
// arc_state_in_use): config.change saves an arc workflow and an arc type's
// name, validated as the workflow and a type's name are. It refuses, and
// config.validate lists the same refusal, approvers on a ticket workflow's
// state; an arc workflow with a problem, named under arc_workflow; and,
// while arcs are filed, a new arc type's name, an arc workflow that
// removes a state arcs are in, or one that changes such a state's
// approvers, since the arc workflow has no state map. A refusal changes
// nothing. The config config.get returns fills neither arcs section until
// one is saved.
func TestArcsConfigValidated(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pa := w.WS(apitest.PA)

		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Config.ArcWorkflow != nil || got.Config.ArcTypeName != "" {
			t.Fatalf("config.get fills an arcs section: %+v %q", got.Config.ArcWorkflow, got.Config.ArcTypeName)
		}
		seed := func(edit func(wf *workflow.Workflow)) func(*workflow.Config) {
			return func(c *workflow.Config) {
				wf := workflow.ArcWorkflowSeed()
				edit(&wf)
				c.ArcWorkflow = &wf
			}
		}
		refused := func(set func(*workflow.Config), want string) {
			t.Helper()
			violations := func(vs []problem.Violation) string {
				var out []string
				for _, v := range vs {
					out = append(out, v.Code+" "+v.Field)
				}
				return strings.Join(out, "; ")
			}
			version, before := configVersion(t, lead, apitest.PA), head(t, w, pa)
			cfg := got.Config
			cfg.Workflow.States = slices.Clone(cfg.Workflow.States)
			set(&cfg)
			p := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg}).
				WantProblem(t, 422, "config_invalid")
			if g := violations(p.Violations); g != want {
				t.Errorf("config.change: %s, want %s", g, want)
			}
			if v, h := configVersion(t, lead, apitest.PA), head(t, w, pa); v != version || h != before {
				t.Errorf("a refused config.change (%s) changed the config: config_version %d, want %d; head %d → %d", want, v, version, before, h)
			}
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if g := violations(out.Violations); out.Valid || g != want {
				t.Errorf("config.validate: valid %v, %s; want %s", out.Valid, g, want)
			}
		}
		saved := func(set func(*workflow.Config)) {
			t.Helper()
			version := configVersion(t, lead, apitest.PA)
			cfg := got.Config
			set(&cfg)
			lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg}).WantSuccess(t)
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		}

		refused(func(c *workflow.Config) { c.ArcTypeName = strings.Repeat("ä", workflow.MaxName+1) }, "config_invalid arc_type")
		refused(func(c *workflow.Config) { c.ArcTypeName = " " }, "config_invalid arc_type")
		refused(func(c *workflow.Config) { c.Workflow.States[0].Approvers = workflow.ApproversArcs },
			workflow.ProblemApproversArcOnly+" workflow.states[0].approvers")
		refused(seed(func(wf *workflow.Workflow) { wf.Initial = "ideas" }), "config_invalid arc_workflow.initial")

		// Before any arc is filed, the arc type takes a name of its own.
		saved(func(c *workflow.Config) { c.ArcTypeName = "arc-2" })
		if got.Config.ArcTypeName != "arc-2" {
			t.Fatalf("config.get after saving arc_type arc-2: %q", got.Config.ArcTypeName)
		}

		// An arc is filed in Idea. Now the arc type keeps its name, and the
		// arc workflow keeps Idea and its approvers.
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"type": "arc-2", "title": "Checkout",
			"summary": map[string]any{"goal": "Checkout takes gift cards."}, "idempotency_key": "PA:arc:1"}).WantStatus(t, http.StatusCreated)
		refused(func(c *workflow.Config) { c.ArcTypeName = "arc-3" }, workspace.ProblemArcTypeInUse+" arc_type")
		refused(seed(func(wf *workflow.Workflow) {
			wf.Initial, wf.States = "to-shape", wf.States[1:]
			var kept []workflow.Transition
			for _, e := range wf.Transitions[1:] {
				if e.To == "dropped" {
					e.From = e.From[1:]
				}
				if e.To != "idea" {
					kept = append(kept, e)
				}
			}
			wf.Transitions = kept
		}), workflow.ProblemStateInUse+" arc_workflow.states.idea")
		refused(seed(func(wf *workflow.Workflow) {
			wf.States[0].Approvers = workflow.ApproversArcs
			wf.Transitions[0].Guards.HumanOnly = false
		}), workspace.ProblemApproversInUse+" arc_workflow.states.idea.approvers")

		// The seed with Idea's label changed saves with the arc filed.
		saved(seed(func(wf *workflow.Workflow) { wf.States[0].Label = "Ideas" }))
		if got.Config.ArcWorkflow == nil || got.Config.ArcWorkflow.States[0].Label != "Ideas" {
			t.Fatalf("config.get after saving the arc workflow: %+v", got.Config.ArcWorkflow)
		}
	})
}
