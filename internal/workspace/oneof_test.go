package workspace_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestExistingConfigKeepsItsDoneRule: a workspace holding the earlier
// default config (done requires merged_revision, no result_ref) keeps it
// as stored, byte for byte, through the upgrade's migrations and a read;
// a new workspace gets the default template's done rule (R208). An admin
// adopts the rule in the workflow editor.
func TestExistingConfigKeepsItsDoneRule(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create(t, w, "PC", "Project C", "lead")

		old := workflow.Basic()
		delete(old.Fields, "result_ref")
		for i := range old.Workflow.States {
			if old.Workflow.States[i].Name == "done" {
				old.Workflow.States[i].RequiredOneOf = nil
				old.Workflow.States[i].RequiredFields = []string{"merged_revision"}
			}
		}
		lead.Call("config.change", apitest.P{"ws": "PC"}, map[string]any{"expected_version": 1, "config": old}).WantStatus(t, http.StatusOK)
		stored := func() string {
			var raw string
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT config FROM workspace WHERE id = ?", wsID(t, w, "PC")).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			return raw
		}
		before := stored()
		if err := w.Store().Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
		if after := stored(); after != before {
			t.Errorf("the stored config changed:\n before %s\n after  %s", before, after)
		}
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		done, _ := got.Config.StateByName("done")
		if _, ok := got.Config.Fields["result_ref"]; ok || done.RequiredOneOf != nil || !reflect.DeepEqual(done.RequiredFields, []string{"merged_revision"}) {
			t.Errorf("config.get's done %+v, result_ref defined %v", done, ok)
		}

		create(t, w, "PD", "Project D", "lead")
		lead.Call("config.get", apitest.P{"ws": "PD"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		done, _ = got.Config.StateByName("done")
		if !reflect.DeepEqual(done.RequiredOneOf, [][]string{{"merged_revision"}, {"result_ref"}}) || got.Config.Fields["result_ref"].Type != workflow.FieldReference {
			t.Errorf("a new workspace's done %+v", done)
		}
	})
}
