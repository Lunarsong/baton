package decision_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// goesTo sets kind's goes_to in the config change.
func goesTo(kind string, entries ...string) func(*workflow.Config) {
	return func(c *workflow.Config) {
		for i := range c.DecisionKinds {
			if c.DecisionKinds[i].Name == kind {
				c.DecisionKinds[i].GoesTo = entries
			}
		}
	}
}

// tryConfig sends PA's config with change applied, as lead.
func (w *world) tryConfig(change func(*workflow.Config)) *apitest.Response {
	w.t.Helper()
	cur := w.config()
	change(&cur.Config)
	return w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cur.ConfigVersion, "config": cur.Config})
}

// addedWarning returns the goes_to_added warning's detail, or "".
func addedWarning(ws []problem.Violation) string {
	for _, v := range ws {
		if v.Code == "goes_to_added" {
			if v.Field != "addressees" {
				return "on " + v.Field
			}
			return v.Detail
		}
	}
	return ""
}

// TestGoesToConfig (R407): config.change refuses a goes_to entry that
// names no member, an agent, a role no member who can write holds, or one
// that may not answer the kind, in raise's words, naming the entry and
// the kind's role under decision_kinds[i].goes_to[j]; it keeps a name
// listed twice once. Guard goes_to_checked.
func TestGoesToConfig(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		for _, c := range []struct{ kind, entry, says string }{
			{"product-direction", "pat", "goes_to of 'product-direction' names pat: pat may not answer a 'product-direction' decision: in PA only humans with role owner may answer it."},
			{"product-direction", "role:designer", "No one with role designer may answer a 'product-direction' decision: in PA only humans with role owner"},
			{"scope", "sam", "sam is not a member of the workspace."},
			{"scope", "impl-1", "impl-1 is an agent: goes_to names people and roles."},
			{"scope", "role:nobody", "No member who can write holds the role nobody."},
			{"scope", "any_human", "goes_to of 'scope' names any_human: Goes to names people and roles; any_human is not one."},
		} {
			p := w.tryConfig(goesTo(c.kind, "lead", c.entry)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
			_, i, _ := (&workflow.Config{DecisionKinds: w.config().Config.DecisionKinds}).DecisionKindByName(c.kind)
			found := false
			for _, v := range p.Violations {
				if strings.HasSuffix(v.Field, ".goes_to[1]") && strings.HasPrefix(v.Field, "decision_kinds[") && strings.Contains(v.Detail, c.says) {
					found = v.Field == fmt.Sprintf("decision_kinds[%d].goes_to[1]", i)
				}
			}
			if !found {
				t.Errorf("%s goes to %s: violations %+v", c.kind, c.entry, p.Violations)
			}
		}
		w.changeConfig(goesTo("scope", "pat", "role:designer", "pat"))
		for _, k := range w.config().Config.DecisionKinds {
			if k.Name == "scope" && !slices.Equal(k.GoesTo, []string{"pat", "role:designer"}) {
				t.Errorf("scope's goes_to stored as %v", k.GoesTo)
			}
		}
	})
}

// TestGoesToRaise (R407): a raise of a kind with goes_to asks its entries
// after its own, each once, and the reply's goes_to_added warning names
// them; one already asked is not named, a request to any_human gets none,
// one past the cap of 10 is left out, and an entry that may no longer
// answer is skipped, never refused. Guard goes_to_added.
func TestGoesToRaise(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		for _, h := range []string{"ann", "bob", "cy"} {
			w.Human(h, apitest.Member, "PA")
		}
		w.changeConfig(goesTo("scope", "lead", "role:designer"))
		check := func(what string, out api.DecisionRaiseOut, want []string, says string) {
			t.Helper()
			got := w.get(w.lead, out.Decision.Key).Addressees
			if !slices.Equal(got, want) {
				t.Errorf("%s: asks %v, want %v", what, got, want)
			}
			if d := addedWarning(out.Warnings); says == "" && d != "" || says != "" && !strings.Contains(d, says) {
				t.Errorf("%s: goes_to_added %q, want %q", what, d, says)
			}
		}
		check("scope to pat", w.raise(w.impl, w.request("scope", "pat", nil, nil)), []string{"pat", "lead", "role:designer"},
			"Added lead and role:designer to whom it asks: a 'scope' decision goes to them too (the kind's goes_to in the config).")
		check("scope to lead", w.raise(w.impl, w.request("scope", "lead", nil, nil)), []string{"lead", "role:designer"},
			"Added role:designer to")
		check("scope to any_human", w.raise(w.impl, w.request("scope", "any_human", nil, nil)), []string{"any_human"}, "")
		check("technical to pat", w.raise(w.impl, w.request("technical", "pat", nil, nil)), []string{"pat"}, "")
		nine := []string{"pat", "ann", "bob", "cy", "dee", "rev-1", "role:owner", "role:implementer", "role:reviewer"}
		check("scope to nine", w.raise(w.impl, w.several("scope", nine, nil)), append(slices.Clone(nine), "lead"), "Added lead to")
		// dee leaves the role: role:designer reaches no one, so it is skipped.
		var m api.MemberGetOut
		w.lead.Call("member.get", apitest.P{"ws": "PA", "handle": "dee"}, nil).WantStatus(t, http.StatusOK).JSON(t, &m)
		w.lead.Call("member.update", apitest.P{"ws": "PA", "handle": "dee"}, body{"expected_version": m.Member.Version, "roles": []string{}}).WantStatus(t, http.StatusOK)
		check("scope to pat, designer gone", w.raise(w.impl, w.request("scope", "pat", nil, nil)), []string{"pat", "lead"}, "Added lead to")
	})
}

// TestGoesToKeepsAnswerers (R407): a goes_to entry joins a request only
// when everyone it already asks who could answer still can: an agent's
// request to an agent that may answer it gets no person (a person would
// make it human-only), and the agent answers; a request to a person gets
// the goes_to people; a raise to a role that answers through its agents
// is not refused for a person in goes_to, who is skipped.
func TestGoesToKeepsAnswerers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ops := w.Agent("ops-1", "box-d", "implementer", apitest.WithScopes("read", "write", "decide"))
		w.Human("pat", apitest.Member, "PA")
		w.HumanWithRoles("ola", apitest.Member, []string{"owner"}, "PA")
		w.HumanWithRoles("ivy", apitest.Member, []string{"implementer"}, "PA")
		w.changeConfig(goesTo("technical", "lead"))
		out := w.raise(w.impl, w.request("technical", "ops-1", nil, nil))
		if got := w.get(w.lead, out.Decision.Key).Addressees; !slices.Equal(got, []string{"ops-1"}) || addedWarning(out.Warnings) != "" {
			t.Errorf("technical to ops-1: asks %v, warnings %+v", got, out.Warnings)
		}
		if r := w.answer(ops, out.Decision.Key, body{"kind": "option", "option": "A"}); r.Status != http.StatusCreated {
			t.Errorf("ops-1 answers: %d %s", r.Status, r.Body)
		}
		out = w.raise(w.impl, w.request("technical", "pat", nil, nil))
		if got := w.get(w.lead, out.Decision.Key).Addressees; !slices.Equal(got, []string{"pat", "lead"}) || !strings.Contains(addedWarning(out.Warnings), "Added lead to") {
			t.Errorf("technical to pat: asks %v, warnings %+v", got, out.Warnings)
		}
		// technical's people need owner, so role:implementer answers
		// through its agents (ivy lacks owner); ola would make it
		// human-only.
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if n := c.DecisionKinds[i].Name; n == "technical" || n == "process" {
					c.DecisionKinds[i].Roles = []string{"owner"}
					c.DecisionKinds[i].GoesTo = nil
				}
			}
		})
		w.changeConfig(goesTo("technical", "ola"))
		r := w.tryRaise(w.rev, w.request("technical", "role:implementer", nil, nil))
		if r.Status != http.StatusCreated {
			t.Fatalf("technical to role:implementer: %d %s", r.Status, r.Body)
		}
		var impl api.DecisionRaiseOut
		r.JSON(t, &impl)
		if got := w.get(w.lead, impl.Decision.Key).Addressees; !slices.Equal(got, []string{"role:implementer"}) || addedWarning(impl.Warnings) != "" {
			t.Errorf("technical to role:implementer: asks %v, warnings %+v", got, impl.Warnings)
		}
	})
}

// TestGoesToKeepsRoleAgents (R407; guard goes_to_role_agents): a request
// to a role held by agents and by a person the kind admits gets no goes_to
// person, who would make it human-only: the role would still answer
// through its person, but its agents could no longer answer what they were
// asked. The role's agent answers it.
func TestGoesToKeepsRoleAgents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ops := w.Agent("ops-1", "box-d", "implementer", apitest.WithScopes("read", "write", "decide"))
		w.HumanWithRoles("ola", apitest.Member, []string{"owner"}, "PA")
		// ivy holds implementer and owner, which technical's people need.
		w.HumanWithRoles("ivy", apitest.Member, []string{"implementer", "owner"}, "PA")
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if n := c.DecisionKinds[i].Name; n == "technical" || n == "process" {
					c.DecisionKinds[i].Roles = []string{"owner"}
					c.DecisionKinds[i].GoesTo = nil
				}
			}
		})
		w.changeConfig(goesTo("technical", "ola"))
		out := w.raise(w.rev, w.request("technical", "role:implementer", nil, nil))
		if got := w.get(w.lead, out.Decision.Key).Addressees; !slices.Equal(got, []string{"role:implementer"}) || addedWarning(out.Warnings) != "" {
			t.Errorf("technical to role:implementer: asks %v, warnings %+v", got, out.Warnings)
		}
		if r := w.answer(ops, out.Decision.Key, body{"kind": "option", "option": "A"}); r.Status != http.StatusCreated {
			t.Errorf("ops-1 answers as a holder of implementer: %d %s", r.Status, r.Body)
		}
	})
}

// TestGoesToKindChange (R407): an amendment that makes the kind stricter
// or changes whom it asks, and a reclassification, bring the kind's
// goes_to, with the warning; an amendment that keeps the kind and whom it
// asks adds no one; the successor of an answered decision asks the kind's
// goes_to too.
func TestGoesToKindChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		w.HumanWithRoles("ola", apitest.Member, []string{"owner"}, "PA")
		w.changeConfig(func(c *workflow.Config) {
			goesTo("scope", "lead", "role:designer")(c)
			goesTo("product-direction", "ola")(c)
		})
		key := w.raise(w.impl, w.request("technical", "lead", nil, nil)).Decision.Key
		var am api.DecisionAmendOut
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version, "question": "Which comes first, then?"}).
			WantStatus(t, http.StatusOK).JSON(t, &am)
		if d := addedWarning(am.Warnings); d != "" || len(w.get(w.lead, key).Addressees) != 1 {
			t.Errorf("an amendment keeping the kind: warning %q, asks %v", d, w.get(w.lead, key).Addressees)
		}
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version, "kind": "scope"}).
			WantStatus(t, http.StatusOK).JSON(t, &am)
		if got := w.get(w.lead, key).Addressees; !slices.Equal(got, []string{"lead", "role:designer"}) || !strings.Contains(addedWarning(am.Warnings), "Added role:designer to") {
			t.Errorf("amended to scope: asks %v, warnings %+v", got, am.Warnings)
		}

		// Re-addressed with the kind kept, it still asks the kind's goes_to.
		scoped := w.raise(w.impl, w.request("scope", "pat", nil, nil)).Decision.Key
		var re api.DecisionAmendOut
		w.impl.Call("decision.amend", apitest.P{"key": scoped}, body{"expected_version": w.get(w.lead, scoped).Version, "addressees": []string{"pat"}}).
			WantStatus(t, http.StatusOK).JSON(t, &re)
		if got := w.get(w.lead, scoped).Addressees; !slices.Equal(got, []string{"pat", "lead", "role:designer"}) || !strings.Contains(addedWarning(re.Warnings), "Added lead and role:designer to") {
			t.Errorf("re-addressed to pat: asks %v, warnings %+v", got, re.Warnings)
		}

		open := w.raise(w.impl, w.request("technical", "pat", nil, nil)).Decision.Key
		var rc api.DecisionReclassifyOut
		w.reclassify(w.lead, open, "scope").WantStatus(t, http.StatusOK).JSON(t, &rc)
		if got := w.get(w.lead, open).Addressees; !slices.Equal(got, []string{"pat", "lead", "role:designer"}) || !strings.Contains(addedWarning(rc.Warnings), "Added lead and role:designer to") {
			t.Errorf("reclassified to scope: asks %v, warnings %+v", got, rc.Warnings)
		}

		answered := w.raise(w.impl, w.request("technical", "role:reviewer", []string{w.ticket()}, nil)).Decision.Key
		w.answered(w.rev, answered, body{"kind": "option", "option": "B"})
		w.reclassify(w.lead, answered, "product-direction").WantStatus(t, http.StatusOK).JSON(t, &rc)
		if rc.Successor == nil {
			t.Fatalf("no successor: %+v", rc)
		}
		if got := w.get(w.lead, rc.Successor.Key).Addressees; !slices.Equal(got, []string{"role:owner", "ola"}) || !strings.Contains(addedWarning(rc.Warnings), "Added ola to") {
			t.Errorf("the successor: asks %v, warnings %+v", got, rc.Warnings)
		}
		// The events rebuild whom each asks: decision.reclassified carries them.
		if err := decision.Replay(context.Background(), w.Store().R); err != nil {
			t.Errorf("replay: %v", err)
		}
	})
}
