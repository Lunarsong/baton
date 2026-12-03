package workspace_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestPreviewCountsSets: config.validate's preview applies a state's
// required_one_of as a move does (R208). Sets put on an occupied state
// count its tickets that fill none as fields_missing (guard
// preview_one_of) and warn required_fields_added on the sets (guard
// required_one_of_warning); a further set loosens the rule and warns of
// nothing.
func TestPreviewCountsSets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Release 1.4",
			"fields": body{"result_ref": "v1.4.0"}}).WantStatus(t, http.StatusCreated)
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:2", "title": "Build logs"}).
			WantStatus(t, http.StatusCreated)
		withSets := func(sets [][]string) (workflow.Config, int64) {
			var got api.ConfigGetOut
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			for i := range got.Config.Workflow.States {
				if got.Config.Workflow.States[i].Name == "backlog" {
					got.Config.Workflow.States[i].RequiredOneOf = sets
				}
			}
			return got.Config, got.ConfigVersion
		}
		preview := func(sets [][]string) (missing int, warned *problem.Violation) {
			cfg, _ := withSets(sets)
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if !out.Valid {
				t.Fatalf("config.validate: %+v", out.Violations)
			}
			for _, e := range out.Effects {
				if e.State == "backlog" {
					missing = e.FieldsMissing
				}
			}
			for i, v := range out.Warnings {
				if v.Field == "workflow.states.backlog.required_one_of" {
					warned = &out.Warnings[i]
				}
			}
			return missing, warned
		}
		// The release names its result; the build logs name nothing.
		missing, warned := preview([][]string{{"merged_revision"}, {"result_ref"}})
		if missing != 1 {
			t.Errorf("backlog's fields_missing %d, want 1", missing)
		}
		if warned == nil || warned.Code != workflow.WarnRequiredFieldsAdded ||
			warned.Detail != `"backlog" now needs merged_revision, or result_ref; its 2 tickets show the fields missing until one set is filled` {
			t.Errorf("warning %+v", warned)
		}
		// Stored with one set, a second set loosens the rule: no warning.
		cfg, version := withSets([][]string{{"merged_revision"}})
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": version, "config": cfg}).WantStatus(t, http.StatusOK)
		if missing, warned = preview([][]string{{"merged_revision"}, {"result_ref"}}); warned != nil || missing != 1 {
			t.Errorf("a further set: fields_missing %d, warning %+v", missing, warned)
		}
	})
}

// TestPreviewAdoptsDoneRule: in a workspace whose done requires
// merged_revision, the README's adoption (merged_revision moved from done's
// required fields into a set beside result_ref) loosens the rule, so
// config.validate warns of nothing on done and counts no ticket missing
// fields: each ticket in done holds merged_revision. result_ref's set
// alone in its place warns, naming the 3 tickets.
func TestPreviewAdoptsDoneRule(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		get := func() (workflow.Config, int64) {
			var got api.ConfigGetOut
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Config, got.ConfigVersion
		}
		done := func(cfg workflow.Config, required []string, sets [][]string) workflow.Config {
			for i := range cfg.Workflow.States {
				if cfg.Workflow.States[i].Name == "done" {
					cfg.Workflow.States[i].RequiredFields = required
					cfg.Workflow.States[i].RequiredOneOf = sets
				}
			}
			return cfg
		}
		// The workspace as an earlier build made it, with 3 merged tickets in done.
		cfg, version := get()
		delete(cfg.Fields, "result_ref")
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": version,
			"config": done(cfg, []string{"merged_revision"}, nil)}).WantStatus(t, http.StatusOK)
		for n := int64(1); n <= 3; n++ {
			insertTicket(t, w, apitest.PA, "done", n)
		}
		exec(t, w, `UPDATE ticket SET fields = '{"merged_revision":"d4e5f6a7"}' WHERE workspace_id = ?`, wsID(t, w, apitest.PA))
		preview := func(sets [][]string) (missing int, warned []problem.Violation) {
			cfg, _ := get()
			cfg.Fields["result_ref"] = workflow.Field{Type: workflow.FieldReference}
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": done(cfg, nil, sets)}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if !out.Valid {
				t.Fatalf("config.validate: %+v", out.Violations)
			}
			for _, e := range out.Effects {
				if e.State == "done" {
					missing = e.FieldsMissing
				}
			}
			for _, v := range out.Warnings {
				if v.Field == "workflow.states.done.required_one_of" || v.Field == "workflow.states.done.required_fields" {
					warned = append(warned, v)
				}
			}
			return missing, warned
		}
		if missing, warned := preview([][]string{{"merged_revision"}, {"result_ref"}}); missing != 0 || warned != nil {
			t.Errorf("the adoption: done's fields_missing %d, warnings %+v", missing, warned)
		}
		missing, warned := preview([][]string{{"result_ref"}})
		if missing != 3 || len(warned) != 1 ||
			warned[0].Detail != `"done" now needs result_ref; its 3 tickets show the fields missing until one set is filled` {
			t.Errorf("result_ref's set alone: done's fields_missing %d, warnings %+v", missing, warned)
		}
	})
}
