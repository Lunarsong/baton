package ticket_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// mayApprove is ticket.CoordinatorMayApprove for agent handle acting as
// role in PA: what needs.get's may_take says of key's approval.
func (w *world) mayApprove(handle, role, key string) bool {
	w.t.Helper()
	ws := w.WS(apitest.PA)
	a := &core.Actor{ID: w.ActorID(handle), Handle: handle, Kind: core.KindAgent, Roles: map[int64]string{ws: role}}
	ok, err := ticket.CoordinatorMayApprove(context.Background(), w.Store().R, a, ws, key)
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}

// TestMayTakeApproveAsTheMoveJudges (the L3 fold): may_take names a
// coordinator on an approval only where its approve, the forward move
// ForwardApproval names, would commit now: a send back it may make is not
// an approve, and an approve the move would refuse for want of pass_waits,
// pass_wip or pass_review (open waits, a full column, no review by
// someone else) is not its.
func TestMayTakeApproveAsTheMoveJudges(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var f workflow.Facts
		ticket.SetFacts(t, func(context.Context, store.Queryer, int64, string) (workflow.Facts, error) { return f, nil })
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		name := func(powers map[string]bool) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: powers}
			})
		}
		approve := func(edit func(g *workflow.Guards)) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				for i, tr := range cfg.Workflow.Transitions {
					if tr.To == "approved" {
						edit(&cfg.Workflow.Transitions[i].Guards)
					}
				}
			})
		}
		key := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Awaiting approval"})
		w.setState(key, "awaiting-approval")
		want := func(ok bool, why string) {
			t.Helper()
			if got := w.mayApprove("lead-coord", "coordinator", key); got != ok {
				t.Fatalf("%s: lead-coord may approve %s %v, want %v", why, key, got, ok)
			}
		}
		name(nil)
		want(true, "every power at its default")

		// The approve kept for reviewers, the send back open to all: the
		// send back is not an approve.
		approve(func(g *workflow.Guards) { g.AllowedRoles = []string{"reviewer"} })
		want(false, "the approve kept for reviewers, pass_roles off")
		w.try(coord, key, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeRoleNotHeld)
		approve(func(g *workflow.Guards) { g.AllowedRoles = nil })

		// An open decision wait: past it only under pass_waits.
		f.OpenWaits = []workflow.Wait{{ID: "w_1", Kind: "decision", Target: "PA-D7", Since: 1}}
		name(map[string]bool{workflow.PowerPassWaits: false})
		want(false, "an open wait, pass_waits off")
		w.try(coord, key, "approved", body{"confirm_open_waits": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		want(true, "an open wait, pass_waits on")
		f.OpenWaits = nil

		// Approved full: past its WIP limit only under pass_wip.
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Columns = map[string]workflow.Column{"approved": {WIP: 1}}
		})
		f.InState = map[string]int{"approved": 1}
		name(map[string]bool{workflow.PowerPassWIP: false})
		want(false, "a full column, pass_wip off")
		w.try(coord, key, "approved", body{"confirm_wip": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		want(true, "a full column, pass_wip on")
		f.InState = nil

		// No review by someone else: past it only under pass_review.
		approve(func(g *workflow.Guards) { g.ReviewByOther = true })
		name(map[string]bool{workflow.PowerPassReview: false})
		want(false, "no review by someone else, pass_review off")
		w.try(coord, key, "approved", body{"confirm_review": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		want(true, "no review by someone else, pass_review on")
		w.move(coord, key, "approved", body{"confirm_review": true})
	})
}
