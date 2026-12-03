package workspace_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// manyProblems is a config with n problems: its first state requires n
// fields of 40 characters that no field defines.
func manyProblems(n int) workflow.Config {
	cfg := workflow.Basic()
	for i := 0; i < n; i++ {
		cfg.Workflow.States[0].RequiredFields = append(cfg.Workflow.States[0].RequiredFields, long(fmt.Sprintf("undefined_%02d_", i)))
	}
	return cfg
}

// TestConfigValidateDryRun: config.validate checks a proposed config as
// config.change would and lists every problem at once, without storing it:
// no event, no new config_version (slice 1 ruling R14). A valid config
// answers valid with none. Sent over a cookie it needs the CSRF token, as
// any request other than GET does; a session token may call it. Guard:
// config_validate.
func TestConfigValidateDryRun(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		// The agent first: a world built through the real operations
		// records its membership on PA's stream.
		agent := w.Agent("impl-1", "box-a", "implementer")
		pa := w.WS(apitest.PA)
		version := configVersion(t, lead, apitest.PA)
		before := head(t, w, pa)

		bad := manyProblems(3)
		bad.Workflow.Initial = "triage"
		var out api.ConfigValidateOut
		lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": bad}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Valid || out.Problems != 4 || len(out.Violations) != 4 || out.Workspace != apitest.PA || out.ConfigVersion != version {
			t.Errorf("config.validate of a config with 4 problems: %+v", out)
		}
		// The same problems, in the same order, as config.change refuses.
		p := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": bad}).
			WantProblem(t, 422, "config_invalid")
		if !reflect.DeepEqual(p.Violations, out.Violations) {
			t.Errorf("config.validate lists\n %+v\nconfig.change refuses with\n %+v", out.Violations, p.Violations)
		}

		good := workflow.Basic()
		good.Labels = []string{"checkout"}
		out = api.ConfigValidateOut{}
		lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": good}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Valid || out.Problems != 0 || out.Violations == nil || len(out.Violations) != 0 {
			t.Errorf("config.validate of a valid config: %+v", out)
		}

		// A dry run: nothing stored, no event.
		if got := configVersion(t, lead, apitest.PA); got != version || head(t, w, pa) != before {
			t.Errorf("after config.validate: config_version %d, want %d; head %d → %d", got, version, before, head(t, w, pa))
		}

		// Over a cookie, the CSRF token is needed; a session token reads.
		lead.WithCSRF("").Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": good}).
			WantProblem(t, http.StatusForbidden, problem.CodeCSRFFailed)
		agent.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": bad}).WantStatus(t, http.StatusOK)
		if head(t, w, pa) != before {
			t.Error("config.validate recorded an event")
		}
	})
}

// TestConfigInvalidPointsToValidate: a config with more problems than the
// 1.5 KB refusal envelope holds is refused with those that fit, the rest
// counted under omitted, and a fix naming config.validate, which, sent the
// same config, lists every one (appendix C2: the envelope wins; slice 1
// ruling R14). Guard: config_fit.
func TestConfigInvalidPointsToValidate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		version := configVersion(t, lead, apitest.PA)
		const all = 40
		bad := manyProblems(all)

		r := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": bad})
		p := r.WantProblem(t, 422, "config_invalid")
		if n := refusalSize(t, r); n > refusalBudget {
			t.Errorf("a %d-byte config_invalid refusal, over %d", n, refusalBudget)
		}
		var omitted struct {
			Omitted map[string]int `json:"omitted"`
		}
		if err := json.Unmarshal(r.Body, &omitted); err != nil {
			t.Fatal(err)
		}
		listed, left := len(p.Violations), omitted.Omitted["violations"]
		if listed == 0 || left == 0 || listed+left != all {
			t.Errorf("the refusal lists %d violations and omits %d, want %d in all, some left out to fit", listed, left, all)
		}
		if p.Detail != fmt.Sprintf("The config has %d problems.", all) {
			t.Errorf("detail %q", p.Detail)
		}
		path := "/v1/workspaces/" + apitest.PA + "/config/validate"
		if !strings.Contains(p.Fix, "config.validate") || !strings.Contains(p.Fix, path) {
			t.Errorf("the fix names no config.validate at %s: %q", path, p.Fix)
		}

		// The pointer works: config.validate, sent the same config, lists
		// every problem, the listed ones first.
		var out api.ConfigValidateOut
		lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": bad}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Valid || out.Problems != all || len(out.Violations) != all {
			t.Fatalf("config.validate lists %d problems (%d said), want %d", len(out.Violations), out.Problems, all)
		}
		for i, v := range p.Violations {
			if v.Field != out.Violations[i].Field || v.Code != out.Violations[i].Code {
				t.Errorf("violation %d: the refusal lists %s, config.validate %s", i, v.Field, out.Violations[i].Field)
			}
		}
	})
}
