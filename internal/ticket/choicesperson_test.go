package ticket_test

import (
	"context"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestChoicesSkipsPeopleWhoCannotWrite (BAT-227; guard choices_as_question_warning): an agent's question that
// offers choices, to a person's handle, is warned choices_as_question
// only when that person may write: not to a viewer or a disabled person,
// as a question to a role counts only a person who may write. entry.append
// refuses a question to either first (no_eligible_answerer), so the check
// is read here on its own.
func TestChoicesSkipsPeopleWhoCannotWrite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.Human("alice", apitest.Member, apitest.PA)
		w.Human("val", apitest.Viewer, apitest.PA)
		w.Human("dan", apitest.Member, apitest.PA)
		w.Agent("impl-1", "box-a", "implementer")
		ctx := context.Background()
		if _, err := w.Store().W.ExecContext(ctx, `UPDATE actor SET disabled_at = 1 WHERE id = ?`, w.ActorID("dan")); err != nil {
			t.Fatal(err)
		}
		c := &core.Cmd{Ctx: ctx, Q: w.Store().W, WS: w.WS(apitest.PA), WSKey: apitest.PA,
			Actor: &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent}}
		for _, c2 := range []struct {
			to   string
			warn bool
		}{{"alice", true}, {"val", false}, {"dan", false}} {
			vs, err := ticket.ChoicesAsQuestion(c, "t1", "PA-1", "e1", "Should the cart round per line or per cart?", c2.to)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(vs) == 1 && vs[0].Code == problem.CodeChoicesAsQuestion; got != c2.warn {
				t.Errorf("to %s: warned %+v; want a warning %v", c2.to, vs, c2.warn)
			}
		}
	})
}
