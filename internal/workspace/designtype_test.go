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
	"baton/internal/workspace"
)

// TestDesignTypeConfig (design-docs plan, section 3; R321; guard
// design_type_config): config.change and config.validate refuse a design
// type one of types names, or the arc type's name, with one
// design_type_taken on design_type naming the first free name; types that
// newly name design while design_type is absent are refused the same way,
// while a stored config whose types already named it is still changed.
// With no document, design_type changes freely; once a document has the
// design type, a new name is design_type_in_use.
func TestDesignTypeConfig(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		change := func(cfg workflow.Config) *apitest.Response {
			return lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, lead, apitest.PA), "config": cfg})
		}
		refused := func(cfg workflow.Config, code, names string) {
			t.Helper()
			p := change(cfg).WantProblem(t, 422, "config_invalid")
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			for name, vs := range map[string][]problem.Violation{"config.change": p.Violations, "config.validate": out.Violations} {
				if len(vs) != 1 || vs[0].Code != code || vs[0].Field != "design_type" || !strings.Contains(vs[0].Detail, names) {
					t.Errorf("%s: %+v, want one %s on design_type naming %s", name, vs, code, names)
				}
			}
		}

		cfg := got.Config
		cfg.Types = append(slices.Clone(cfg.Types), "design", "design-2")
		refused(cfg, "design_type_taken", `"design-3"`)
		cfg = got.Config
		cfg.DesignTypeName = cfg.Types[0]
		refused(cfg, "design_type_taken", `"`+cfg.Types[0]+`-2"`)
		cfg.DesignTypeName = cfg.ArcType()
		refused(cfg, "design_type_taken", "the arc type's")

		// A stored config whose types already name design keeps them.
		legacy := got.Config
		legacy.Types = append(slices.Clone(legacy.Types), "design")
		raw, err := json.Marshal(legacy)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, w, "UPDATE workspace SET config = ? WHERE id = ?", string(raw), w.WS(apitest.PA))
		legacy.Labels = append(slices.Clone(legacy.Labels), "launch")
		change(legacy).WantSuccess(t)

		cfg = got.Config
		cfg.DesignTypeName = "spec"
		change(cfg).WantSuccess(t)
		cfg.DesignTypeName = ""
		change(cfg).WantSuccess(t)

		// A name types no longer list but a stored ticket still has is
		// design_type_taken, and arc_type_taken for the arc type (R341).
		insertTicket(t, w, apitest.PA, got.Config.Workflow.Initial, 901)
		exec(t, w, "UPDATE ticket SET type = 'spec' WHERE workspace_id = ? AND number = 901", w.WS(apitest.PA))
		cfg.DesignTypeName = "spec"
		refused(cfg, "design_type_taken", `1 ticket has the type "spec" and would be read as a document`)
		cfg.DesignTypeName = ""
		arc := got.Config
		arc.ArcTypeName = "spec"
		if vs := change(arc).WantProblem(t, 422, "config_invalid").Violations; len(vs) != 1 || vs[0].Code != workflow.ProblemArcTypeTaken ||
			vs[0].Field != "arc_type" || !strings.Contains(vs[0].Detail, `1 ticket has the type "spec" and would be filed as an arc`) {
			t.Errorf("arc_type spec, which a stored ticket has: %+v, want one arc_type_taken on arc_type", vs)
		}
		// The free name a design_type_taken offers is one no stored ticket
		// has either: with a ticket of the type design-2, it is design-3.
		exec(t, w, "UPDATE ticket SET type = 'design-2' WHERE workspace_id = ? AND number = 901", w.WS(apitest.PA))
		named := got.Config
		named.Types = append(slices.Clone(named.Types), "design")
		refused(named, "design_type_taken", `such as "design-3"`)
		// So is arc_type_taken's: with a ticket of the type arc-2, it is arc-3.
		exec(t, w, "UPDATE ticket SET type = 'arc-2' WHERE workspace_id = ? AND number = 901", w.WS(apitest.PA))
		arcNamed := got.Config
		arcNamed.Types = append(slices.Clone(arcNamed.Types), "arc")
		if vs := change(arcNamed).WantProblem(t, 422, "config_invalid").Violations; len(vs) != 1 ||
			vs[0].Code != workflow.ProblemArcTypeTaken || !strings.Contains(vs[0].Detail, `such as "arc-3"`) {
			t.Errorf("types naming arc, with a ticket of the type arc-2: %+v, want one arc_type_taken offering arc-3", vs)
		}
		exec(t, w, "UPDATE ticket SET type = 'task' WHERE workspace_id = ? AND number = 901", w.WS(apitest.PA))
		// design_type's name is checked as a type's is (R341).
		for _, name := range []string{"   ", strings.Repeat("d", workflow.MaxName+1)} {
			cfg.DesignTypeName = name
			if vs := change(cfg).WantProblem(t, 422, "config_invalid").Violations; len(vs) != 1 || vs[0].Field != "design_type" {
				t.Errorf("design_type %q: %+v, want one violation on design_type", name, vs)
			}
		}
		cfg.DesignTypeName = ""

		w.DesignTicket(t, apitest.PA, "Checkout design")
		cfg.DesignTypeName = "spec"
		refused(cfg, "design_type_in_use", `"design"`)
	})
}

// TestDocsLeftOutOfStateRemaps (R323; guards occupied_leaves_docs,
// remap_leaves_docs and ticket_state_known): the ticket workflow gains a
// state named document, the design workflow's one state, and the document
// PA-n sits in it. Removing the state with no state map is no state_in_use,
// since the document is not counted; with a ticket in it too, a state map
// moves that ticket and leaves the document where it is. ticket_state_known
// then reads the document in its own workflow, so the world checks clean.
func TestDocsLeftOutOfStateRemaps(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ctx := context.Background()
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		with := got.Config
		with.Workflow.States = append(slices.Clone(with.Workflow.States), workflow.State{Name: workflow.DesignState, Category: workflow.CategoryBacklog})
		with.Workflow.Transitions = append(slices.Clone(with.Workflow.Transitions),
			workflow.Transition{From: []string{with.Workflow.Initial}, To: workflow.DesignState},
			workflow.Transition{From: []string{workflow.DesignState}, To: with.Workflow.Initial})
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, lead, apitest.PA), "config": with}).WantSuccess(t)
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")

		var out api.ConfigValidateOut
		lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": got.Config}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Violations) != 0 {
			t.Errorf("removing %q with only the document %s in it: %+v, want no violation", workflow.DesignState, doc, out.Violations)
		}
		insertTicket(t, w, apitest.PA, workflow.DesignState, 900)
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, lead, apitest.PA),
			"config": got.Config, "state_map": map[string]string{workflow.DesignState: got.Config.Workflow.Initial}}).WantSuccess(t)
		states := map[string]string{}
		rows, err := w.Store().R.QueryContext(ctx, "SELECT type, state FROM ticket WHERE workspace_id = ? AND number IN (900, ?)", w.WS(apitest.PA), docNumber(t, doc))
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var typ, state string
			if err := rows.Scan(&typ, &state); err != nil {
				t.Fatal(err)
			}
			states[typ] = state
		}
		rows.Close()
		if states["task"] != got.Config.Workflow.Initial || states[workflow.DesignTypeDefault] != workflow.DesignState {
			t.Errorf("after the state map: %v, want the ticket in %q and the document still in %q", states, got.Config.Workflow.Initial, workflow.DesignState)
		}
		w.Check(t)
		// World.Check skips the config group in a world built by New, so
		// ticket_state_known runs here by itself: the ticket workflow no
		// longer has the state the document is in.
		ran := 0
		for _, c := range workspace.Checks() {
			if strings.Contains(c.Name, "(ticket_state_known)") {
				ran++
				if err := c.Run(ctx, w.Store().R); err != nil {
					t.Errorf("ticket_state_known with the document %s in %q: %v", doc, workflow.DesignState, err)
				}
			}
		}
		if ran != 1 {
			t.Fatalf("ran %d checks named ticket_state_known, want 1", ran)
		}
	})
}

func docNumber(t *testing.T, key string) int64 {
	t.Helper()
	var n int64
	if i := strings.LastIndexByte(key, '-'); i < 0 || json.Unmarshal([]byte(key[i+1:]), &n) != nil {
		t.Fatalf("key %q", key)
	}
	return n
}
