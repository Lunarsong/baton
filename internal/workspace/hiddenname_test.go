package workspace_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWorkspaceNameHidden (BAT-4): a workspace is not made with a name that
// holds a control character, a formatting character (Unicode's category Cf)
// or a blank letter, or a line break, and the refusal names the character by its code; the
// joiners of an emoji and of a script, and an emoji's variation selector,
// stay allowed.
func TestWorkspaceNameHidden(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create := func(key, name string) *apitest.Response {
			return lead.Call("workspace.create", nil, map[string]any{"key": key, "name": name, "admin": apitest.LeadHandle})
		}
		for _, r := range []rune{'\n', 0x7f, 0x85, 0xad, 0x61c, 0x180e, 0x200b, 0x200e, 0x200f, 0x202a, 0x202e, 0x2060, 0x2061,
			0x2066, 0x2069, 0xfeff, 0xfff9, 0xe0001, 0xe0020, 0xe0061, 0xe007f,
			0x115f, 0x1160, 0x2800, 0x3164, 0xffa0, 0x34f, 0x2028, 0x2029} {
			code := fmt.Sprintf("U+%04X,", r)
			p := create("NEW", "Pro"+string(r)+"ject").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "name" || !strings.Contains(p.Detail, code) {
				t.Errorf("%s field %q, detail %q", code, p.Field, p.Detail)
			}
		}
		create("NEW", "Family \U0001F469\u200d\U0001F467").WantStatus(t, http.StatusCreated)
		create("NEWC", "\u26a0\ufe0f Care").WantStatus(t, http.StatusCreated)
		create("NEWB", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645").WantStatus(t, http.StatusCreated)
	})
}

// TestConfigNameHidden (BAT-300): a config is not saved, proposed or passed
// by its check with a new name that hides a character, by the same rule,
// and the field at fault is named. A name the config in force has stays,
// so the rest can still be changed, by a save and by a proposal.
func TestConfigNameHidden(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, coord, filed := w.Lead(), w.Agent("coord", "coord-mac", "coordinator", apitest.WithScopes("read", "write", "propose")), 0
		state := func(cfg map[string]any, i int) map[string]any {
			return cfg["workflow"].(map[string]any)["states"].([]any)[i].(map[string]any)
		}
		// changed is the config in force with edit made, and its version.
		changed := func(edit func(cfg map[string]any)) map[string]any {
			var got struct {
				Config        map[string]any `json:"config"`
				ConfigVersion int64          `json:"config_version"`
			}
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			edit(got.Config)
			return map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}
		}
		propose := func(b map[string]any) *apitest.Response {
			filed++
			return coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("PA:hidden:%d", filed),
				"operation": "config.change", "params": map[string]string{"ws": apitest.PA}, "body": b, "reason": "a state renamed"})
		}
		checked := func(b map[string]any) []problem.Violation {
			var out api.ConfigValidateOut
			lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": b["config"]}).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Violations
		}
		refused := func(what string, b map[string]any, field string) {
			t.Helper()
			save := lead.Call("config.change", apitest.P{"ws": apitest.PA}, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
			asked := propose(b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
			for by, vs := range map[string][]problem.Violation{field: checked(b), field + " ": save.Violations, "body.config." + field: asked.Violations} {
				if len(vs) != 1 || vs[0].Field != strings.TrimSpace(by) || !strings.Contains(vs[0].Detail, "U+202E,") {
					t.Errorf("%s: %+v, want one violation at %s naming U+202E", what, vs, by)
				}
			}
		}
		const turned = "Rea\u202edy"
		refused("a label", changed(func(cfg map[string]any) { state(cfg, 1)["label"] = turned }), "workflow.states[1].label")

		w.StoreConfig(apitest.PA, func(cfg map[string]any) { state(cfg, 1)["label"] = turned })
		other := changed(func(cfg map[string]any) { state(cfg, 0)["label"] = "Ideas" })
		if vs := checked(other); len(vs) != 0 {
			t.Errorf("a change beside a name that hides a character: %+v", vs)
		}
		propose(other).WantStatus(t, http.StatusCreated)
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, other).WantStatus(t, http.StatusOK)
		refused("the label on another state", changed(func(cfg map[string]any) { state(cfg, 0)["label"] = turned }), "workflow.states[0].label")
	})
}
