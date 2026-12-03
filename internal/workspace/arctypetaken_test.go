package workspace_test

import (
	"context"
	"encoding/json"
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
)

// TestArcTypeNamedByTypes (R279's A-F1(a); guard config_validate): while
// arc_type is absent the arc type is arc, so config.change refuses types
// that newly name arc, as reviewer A's probe 4 found it took them: one
// arc_type_taken on arc_type, naming arc-3, the first free name when
// types hold arc-2, and config.validate lists the same. A config whose
// types already named arc with arc_type absent, as the upgrade leaves a
// workspace whose tickets used that type (R264's D1), is still changed.
// With arc_type arc-3 the types are saved, and a ticket of type arc is
// filed in the ticket workflow, not as an arc.
func TestArcTypeNamedByTypes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pa := w.WS(apitest.PA)
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		change := func(cfg workflow.Config) *apitest.Response {
			return lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, lead, apitest.PA), "config": cfg})
		}

		cfg := got.Config
		cfg.Types = append(slices.Clone(cfg.Types), "arc", "arc-2")
		p := change(cfg).WantProblem(t, 422, "config_invalid")
		var out api.ConfigValidateOut
		lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
		for name, vs := range map[string][]problem.Violation{"config.change": p.Violations, "config.validate": out.Violations} {
			if len(vs) != 1 || vs[0].Code != workflow.ProblemArcTypeTaken || vs[0].Field != "arc_type" || !strings.Contains(vs[0].Detail, `"arc-3"`) {
				t.Errorf("%s: %+v, want one arc_type_taken on arc_type naming arc-3", name, vs)
			}
		}

		// The upgrade's case: types already name arc, arc_type absent.
		legacy := got.Config
		legacy.Types = append(slices.Clone(legacy.Types), "arc")
		raw, err := json.Marshal(legacy)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, w, "UPDATE workspace SET config = ? WHERE id = ?", string(raw), pa)
		legacy.Labels = append(slices.Clone(legacy.Labels), "launch")
		change(legacy).WantSuccess(t)

		cfg.ArcTypeName = "arc-3"
		change(cfg).WantSuccess(t)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"type": "arc", "title": "Story arc for the launch",
			"idempotency_key": "PA:arc:1"}).WantStatus(t, http.StatusCreated)
		var state string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT state FROM ticket WHERE workspace_id = ? AND type = 'arc'", pa).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != cfg.Workflow.Initial {
			t.Errorf("a ticket of type arc, with arc_type arc-3, is in %q, want the ticket workflow's %q", state, cfg.Workflow.Initial)
		}
	})
}
