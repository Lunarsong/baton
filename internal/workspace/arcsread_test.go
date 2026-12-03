package workspace_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// stateLabels are a workflow's states as name=label.
func stateLabels(wf workflow.Workflow) []string {
	var out []string
	for _, s := range wf.States {
		out = append(out, s.Name+"="+s.Label)
	}
	return out
}

// TestConfigGetArcWorkflowEffective (the coordinator's addition to R257):
// config.get carries the arc workflow in force as arc_workflow_effective,
// the default arc workflow while the config sets none and the config's
// own once it sets one; config.change takes the config alone, so a body
// that sends arc_workflow_effective back stores nothing of it.
func TestConfigGetArcWorkflowEffective(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		read := func() api.ConfigGetOut {
			t.Helper()
			var out api.ConfigGetOut
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		seed := stateLabels(workflow.ArcWorkflowSeed())
		got := read()
		if got.Config.ArcWorkflow != nil || !slices.Equal(stateLabels(got.ArcWorkflowEffective), seed) {
			t.Fatalf("config.get with no arc workflow set: arc_workflow %v, arc_workflow_effective %v; want none and the default %v",
				got.Config.ArcWorkflow, stateLabels(got.ArcWorkflowEffective), seed)
		}

		own := workflow.ArcWorkflowSeed()
		own.States[0].Label = "Brief"
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": got.ConfigVersion,
			"config": got.Config, "arc_workflow_effective": own}).WantStatus(t, http.StatusBadRequest)
		if after := read(); after.ConfigVersion != got.ConfigVersion || after.Config.ArcWorkflow != nil ||
			!slices.Equal(stateLabels(after.ArcWorkflowEffective), seed) {
			t.Errorf("config.change with arc_workflow_effective sent back: config_version %d (was %d), arc_workflow %v, in force %v",
				after.ConfigVersion, got.ConfigVersion, after.Config.ArcWorkflow, stateLabels(after.ArcWorkflowEffective))
		}

		cfg := got.Config
		cfg.ArcWorkflow = &own
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": got.ConfigVersion, "config": cfg}).WantSuccess(t)
		if after := read(); !slices.Equal(stateLabels(after.ArcWorkflowEffective), stateLabels(own)) {
			t.Errorf("config.get once the config sets its arc workflow: in force %v; want %v", stateLabels(after.ArcWorkflowEffective), stateLabels(own))
		}
	})
}

// TestConfigGetAgentRulesDefault (R408): config.get carries the seed agent
// rules as agent_rules_default, whatever the config's own agent rules say,
// for Config's Use the default agent rules; config.change takes the config
// alone, so a body that sends agent_rules_default back is refused.
func TestConfigGetAgentRulesDefault(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		read := func() api.ConfigGetOut {
			t.Helper()
			var out api.ConfigGetOut
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		got := read()
		cfg := got.Config
		cfg.AgentRules = "- Our own rule."
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": got.ConfigVersion,
			"config": cfg, "agent_rules_default": "- Sent back."}).WantStatus(t, http.StatusBadRequest)
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": got.ConfigVersion, "config": cfg}).WantSuccess(t)
		if after := read(); after.Config.AgentRules != "- Our own rule." || after.AgentRulesDefault != workflow.SeedAgentRules {
			t.Errorf("config.get after own rules: agent_rules %q, agent_rules_default %q; want the own rules and the seed rules",
				after.Config.AgentRules, after.AgentRulesDefault)
		}
	})
}

// TestWorkspaceGetArcsLevel (the coordinator's addition to R257, as
// auth.session's memberships carry it): workspace.get's membership carries
// the caller's arcs level there: an admin's edit, a member's stored level,
// absent for none, and an agent's none, its level being its connection's.
func TestWorkspaceGetArcsLevel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ann := w.Human("ann", apitest.Member, apitest.PA)
		agent := w.Agent("coord-1", "box-c", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		level := func(c *apitest.Client) string {
			t.Helper()
			var out api.WorkspaceGetOut
			c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			if out.Workspace.Membership == nil {
				t.Fatalf("%s's workspace.get has no membership", c.Handle)
			}
			return out.Workspace.Membership.Arcs
		}
		if got := level(lead); got != "edit" {
			t.Errorf("lead, an admin: arcs %q; want edit", got)
		}
		if got := level(ann); got != "" {
			t.Errorf("ann, a member at none: arcs %q; want none", got)
		}
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "ann"}, map[string]any{"expected_version": 1, "arcs": "propose"}).
			WantStatus(t, http.StatusOK)
		if got := level(ann); got != "propose" {
			t.Errorf("ann at propose: arcs %q; want propose", got)
		}
		if got := level(agent); got != "" {
			t.Errorf("coord-1, an agent whose connection holds arcs_propose: arcs %q; want none", got)
		}
	})
}
