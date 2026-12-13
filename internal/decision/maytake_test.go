package decision_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// mayTakeOf is the may_take of c's Decide row for decision key.
func mayTakeOf(t *testing.T, c *apitest.Client, key string) []string {
	t.Helper()
	var out api.NeedsGetOut
	c.Call("needs.get", apitest.P{"section": api.SectionDecide}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	for _, s := range out.Sections {
		for _, r := range s.Rows {
			if s.Section == api.SectionDecide && r.Object == key {
				return r.MayTake
			}
		}
	}
	t.Fatalf("no Decide row for %s", key)
	return nil
}

// TestMayTakeDecide (BAT-D55 A, ruling 3): a person's Decide row names
// the coordinators that may answer it too, judged as their answer is:
// each named is admitted to answer, and each left out refused. None while
// the setting names only a role no agent holds, or decisions is off; a
// kind naming a role a coordinator holds none of only under pass_roles;
// never a coordinator the decision asks only to weigh in.
func TestMayTakeDecide(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		scope := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		owner := w.raise(w.impl, w.request("reversal", "lead", nil, nil)).Decision.Key
		weigh := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		pick := body{"kind": "option", "option": "A"}
		want := func(key string, handles ...string) {
			t.Helper()
			if got := mayTakeOf(t, w.lead, key); !slices.Equal(got, handles) {
				t.Fatalf("lead's Decide row %s: may_take %q, want %q", key, got, handles)
			}
		}
		var got api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		got.Config.Coordinators = &workflow.Coordinators{Roles: []string{"designer"}}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)
		want(scope)
		// An agent holding Admin that the setting does not name: may_take
		// reads membership, not the credential that limits where its
		// Admin reaches, so it leaves the agent out.
		w.Agent("ops-bot", "box-o", "builder", apitest.WithScopes("read", "write", "decide"))
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET access = 'admin' WHERE actor_id = ?", w.ActorID("ops-bot")); err != nil {
			t.Fatal(err)
		}
		want(scope)

		w.name(nil)
		w.share(w.lead, weigh, "weigh_in", false, "role:planner").WantStatus(t, http.StatusOK)
		want(scope, "lead-coord", "proc-coord")
		// The kind names owner, which neither holds.
		want(owner)
		refused(t, w.answer(w.lc, owner, pick))
		// lead-coord, a planner, is asked only to weigh in.
		want(weigh, "proc-coord")
		refused(t, w.answer(w.lc, weigh, pick))

		w.name(map[string]bool{"decisions": false})
		want(scope)
		refused(t, w.answer(w.lc, scope, pick))

		w.name(map[string]bool{"pass_roles": true})
		want(owner, "lead-coord", "proc-coord")
		w.answered(w.lc, owner, pick)
		w.answered(w.pc, scope, pick)
	})
}
