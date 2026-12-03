package template_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/template"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestTemplateKeepsHumanOnly (R396): a template's field the config makes
// people-only, by writable_by human or by naming it in human_only_fields,
// keeps writable_by human; the template check reads both.
func TestTemplateKeepsHumanOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		// The config names a field of its own in human_only_fields, and
		// priority, an attribute it defines no field for.
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		raw, _ := json.Marshal(cfg.Config)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		m["fields"].(map[string]any)["sign_off"] = body{"type": "text", "max": 200}
		named, _ := m["human_only_fields"].([]any)
		if !slices.Contains(named, any("priority")) {
			named = append(named, "priority")
		}
		m["human_only_fields"] = append(named, "sign_off")
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": m}).WantStatus(t, http.StatusOK)

		for key, name := range map[string]string{"keep-writable-by": "wont_fix_reason", "keep-named": "sign_off", "keep-attribute": "priority"} {
			edit := func(field body) *apitest.Response {
				return lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": key}, body{"target_kind": "ticket", "target": "task",
					"fields": []any{field}, "sections": []any{}})
			}
			p := problemOf(t, edit(body{"name": name, "type": "text"}).WantStatus(t, http.StatusUnprocessableEntity))
			if p.Code != "template_invalid" || fieldsNamed(p) != "fields[0].writable_by" {
				t.Errorf("%s without writable_by: refusal %s on %s; want template_invalid on fields[0].writable_by", name, p.Code, fieldsNamed(p))
			}
			edit(body{"name": name, "type": "text", "writable_by": "human"}).WantStatus(t, http.StatusOK)
		}
	})
}

// TestVersionHumanOnly (R396): a version's field is people-only when it
// says writable_by human, or when the config's human_only_fields names it.
func TestVersionHumanOnly(t *testing.T) {
	v := &template.Version{Fields: []api.TemplateField{{Name: "sign_off", Type: "text"}, {Name: "verdict", Type: "text", WritableBy: "human"},
		{Name: "steps", Type: "text"}}}
	cfg := &workflow.Config{HumanOnlyFields: []string{"priority", "sign_off"}}
	for name, want := range map[string]bool{"sign_off": true, "verdict": true, "steps": false, "priority": false} {
		if got := v.HumanOnly(cfg, name); got != want {
			t.Errorf("HumanOnly(%s) = %v, want %v", name, got, want)
		}
	}
}
