package workspace_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestValidateWarnsClosedWithoutExit (design sections 1 and 4): while a
// config names coordinators, config.validate warns closed_without_exit at
// each closed state of the ticket workflow with no move out, and
// restore_move_missing at each of the arc workflow's in force. The arc
// seed has Restore, so a config that stores no arc_workflow warns of
// neither; a stored arc_workflow without a move out of Dropped does, and
// with no coordinators named nothing warns.
func TestValidateWarnsClosedWithoutExit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		exits := func(cfg workflow.Config) map[string]string {
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if !out.Valid {
				t.Fatalf("config.validate: %+v", out.Violations)
			}
			m := map[string]string{}
			for _, v := range out.Warnings {
				if v.Code == "closed_without_exit" || v.Code == "restore_move_missing" {
					m[v.Field] = v.Code
				}
			}
			return m
		}
		cfg := got.Config
		if m := exits(cfg); len(m) != 0 {
			t.Fatalf("no coordinators named: %v, want none", m)
		}
		cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		if m := exits(cfg); len(m) != 0 {
			t.Fatalf("Basic and the arc seed: %v, want none", m)
		}

		arc := workflow.ArcWorkflowSeed()
		kept := arc.Transitions[:0]
		for _, e := range arc.Transitions {
			if !reflect.DeepEqual(e.From, []string{"dropped"}) {
				kept = append(kept, e)
			}
		}
		arc.Transitions = kept
		cfg.ArcWorkflow = &arc
		wf := cfg.Workflow
		wf.Transitions = nil
		for _, e := range got.Config.Workflow.Transitions {
			e.From = slices.DeleteFunc(slices.Clone(e.From), func(s string) bool { return s == "wont-fix" })
			if len(e.From) > 0 {
				wf.Transitions = append(wf.Transitions, e)
			}
		}
		cfg.Workflow = wf
		want := map[string]string{"workflow.states.wont-fix": "closed_without_exit", "arc_workflow.states.dropped": "restore_move_missing"}
		if m := exits(cfg); !reflect.DeepEqual(m, want) {
			t.Fatalf("no move out of Won't fix or Dropped: %v, want %v", m, want)
		}
		cfg.Coordinators = nil
		if m := exits(cfg); len(m) != 0 {
			t.Fatalf("no coordinators named, no moves out: %v, want none", m)
		}
	})
}
