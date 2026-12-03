package decision_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// An agent's decision with no context (BAT-120): decision.raise, and
// decision.amend when it leaves the context empty, answer with
// context_missing on fields.context, its detail ending with the fix, and
// never refuse, under agent_checks: refuse too. A person's raise is not
// warned, nor a raise or an amendment whose context holds something.
// Guard decision_context_missing.
func TestDecisionContextMissing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)

		// missing is the reply's context_missing warning, or nil.
		missing := func(r *apitest.Response, status int) *problem.Violation {
			t.Helper()
			r.WantStatus(t, status)
			var got struct {
				Warnings []problem.Violation `json:"warnings"`
			}
			r.JSON(t, &got)
			for _, v := range got.Warnings {
				if v.Code == decision.WarnContextMissing {
					return &v
				}
			}
			return nil
		}
		want := func(what string, v *problem.Violation, warned bool) {
			t.Helper()
			switch {
			case !warned && v != nil:
				t.Errorf("%s: warns %+v; want no context_missing", what, *v)
			case warned && v == nil:
				t.Errorf("%s: no context_missing; want one", what)
			case warned && (v.Field != "fields.context" || v.Detail != "The context is empty. "+decision.ContextFix):
				t.Errorf("%s: warns %+v; want on fields.context, with the fix", what, *v)
			}
		}
		raise := func(c *apitest.Client, fields body) (*problem.Violation, string) {
			t.Helper()
			r := w.tryRaise(c, w.request("", "role:owner", nil, fields))
			v := missing(r, http.StatusCreated)
			var out api.DecisionRaiseOut
			r.JSON(t, &out)
			return v, out.Decision.Key
		}
		const context = "The receipt lists the discount last today; with no answer the release ships as it is."

		v, empty := raise(w.impl, nil)
		want("an agent's raise with no context", v, true)
		v, _ = raise(w.impl, body{"context": " \n "})
		want("an agent's raise with a blank context", v, true)
		v, full := raise(w.impl, body{"context": context})
		want("an agent's raise with a context", v, false)
		v, _ = raise(w.lead, nil)
		want("a person's raise with no context", v, false)

		amend := func(key string, b body) *problem.Violation {
			t.Helper()
			b["expected_version"] = w.get(w.lead, key).Version
			return missing(w.impl.Call("decision.amend", apitest.P{"key": key}, b), http.StatusOK)
		}
		want("an amendment leaving the context empty", amend(empty, body{"options": options()}), true)
		want("an amendment of a decision with a context", amend(full, body{"options": options()}), false)
		want("an amendment filling the context", amend(empty, body{"fields": body{"context": context}}), false)
	})
}
