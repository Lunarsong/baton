package workspace_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestCoordinatorsAreMemberAgents (BAT-D43 B; design section 1):
// config.change names as coordinators only agents that are members of the
// workspace now. A person's handle is coordinator_not_agent; an agent that
// is a member of another workspace only, and a handle no one holds, are
// coordinator_not_member; nothing is saved. A member agent is saved.
func TestCoordinatorsAreMemberAgents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		w.Agent("lead-coord", "box-k", "coordinator")
		w.Agent("away-9", "box-m", "builder", apitest.OnWorkspaces(apitest.PB))

		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		version := configVersion(t, lead, apitest.PA)
		cfg := got.Config
		cfg.Coordinators = &workflow.Coordinators{Agents: []string{apitest.LeadHandle, "away-9", "ghost-1"}}
		p := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg}).
			WantProblem(t, http.StatusUnprocessableEntity, "config_invalid")
		var vs []string
		for _, v := range p.Violations {
			vs = append(vs, v.Code+" "+v.Field)
		}
		want := "coordinator_not_agent coordinators.agents[0]; coordinator_not_member coordinators.agents[1]; coordinator_not_member coordinators.agents[2]"
		if g := strings.Join(vs, "; "); g != want {
			t.Fatalf("config.change: %s, want %s", g, want)
		}
		if v := configVersion(t, lead, apitest.PA); v != version {
			t.Fatalf("a refused config.change saved the config: version %d, want %d", v, version)
		}

		cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg}).WantSuccess(t)
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if k := got.Config.Coordinators; k == nil || len(k.Agents) != 1 || k.Agents[0] != "lead-coord" {
			t.Fatalf("config.get after naming lead-coord: %+v", k)
		}
	})
}
