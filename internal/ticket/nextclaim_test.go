package ticket_test

import (
	"slices"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestNextTransitionsNeedClaim pins next_transitions' "claim" need
// (BAT-109): for an agent, a move the move itself refuses without its
// session's live claim lists "claim" until that session holds it, so
// needs: [] means the move goes through; a person never needs it.
func TestNextTransitionsNeedClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-progress")
		needs := func(c *apitest.Client, to string) []string {
			t.Helper()
			for _, tg := range w.get(c, key, nil).NextTransitions {
				if tg.To == to {
					return tg.Needs
				}
			}
			t.Fatalf("next_transitions from in-progress list no %s", to)
			return nil
		}
		target := func(c *apitest.Client) workflow.Target {
			for _, tg := range w.get(c, key, nil).NextTransitions {
				return tg
			}
			t.Fatal("no next_transitions")
			return workflow.Target{}
		}
		to := target(agent).To
		if n := needs(w.lead, to); slices.Contains(n, "claim") {
			t.Errorf("a person's needs for %s are %v, with claim", to, n)
		}
		second := agent.SecondSession(t, "implementer")
		if n := needs(agent, to); slices.Contains(n, "claim") {
			t.Errorf("held: the agent's needs for %s are %v, with claim", to, n)
		}
		if n := needs(second, to); !slices.Contains(n, "claim") {
			t.Errorf("the agent's other session's needs for %s are %v, want claim: the claim is its first session's", to, n)
		}
	})
}
