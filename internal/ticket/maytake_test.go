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

// TestMayTakeFollowsTheGuardsOff (the L3 fold 2): may_take's verdict on a
// coordinator's approve is the move's, whichever guards are switched off:
// with only pass_waits on, past a full column and past no review by
// someone else, the approve may_take admits commits and the one it leaves
// out is refused. With coord_guard_record off a coordinator holding one
// pass power confirms past every guard; with wip_confirm_floor off the
// evaluator still asks pass_wip. guardcases.txt runs it with each off.
func TestMayTakeFollowsTheGuardsOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var f workflow.Facts
		ticket.SetFacts(t, func(context.Context, store.Queryer, int64, string) (workflow.Facts, error) { return f, nil })
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"},
				Powers: map[string]bool{workflow.PowerPassWIP: false, workflow.PowerPassReview: false}}
			cfg.Columns = map[string]workflow.Column{"approved": {WIP: 1}}
		})
		agree := func(why string, confirm body) {
			t.Helper()
			key := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Awaiting approval: " + why})
			w.setState(key, "awaiting-approval")
			may := w.mayApprove("lead-coord", "coordinator", key)
			r := w.try(coord, key, "approved", confirm)
			if commits := r.Status == http.StatusOK; may != commits {
				t.Fatalf("%s: may_take admits lead-coord %v, the move commits %v (%d %s)", why, may, commits, r.Status, r.Body)
			}
		}
		f.InState = map[string]int{"approved": 1}
		agree("a full column, pass_wip off", body{"confirm_wip": true})
		f.InState = nil
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i, tr := range cfg.Workflow.Transitions {
				if tr.To == "approved" {
					cfg.Workflow.Transitions[i].Guards.ReviewByOther = true
				}
			}
		})
		agree("no review by someone else, pass_review off", body{"confirm_review": true})
	})
}

// TestPersonMayUndoAsTheMoveJudges (the L3 fold 2): Finished's Restore of
// a dropped arc is offered to a person only where the restore itself
// would commit: a member on the web below arcs edit, and a person at edit
// in a CLI session, get none, and the move refuses each; a member at edit
// on the web gets it, and the move commits.
func TestPersonMayUndoAsTheMoveJudges(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ws := w.WS(apitest.PA)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		cli := w.humanCLI("cli-1", apitest.PA)
		w.setArcs("cli-1", "edit")
		arc := w.arcIn("to-shape", "Billing revamp")
		w.move(w.lead, arc, "dropped", body{"reason": "No budget this quarter."})
		judge := func(c *apitest.Client, handle, cred string, want bool, why string) {
			t.Helper()
			a := &core.Actor{ID: w.ActorID(handle), Handle: handle, Kind: core.KindHuman, Cred: cred}
			may, err := ticket.PersonMayUndo(context.Background(), w.Store().R, ws, a, arc, "restore", "to-shape")
			if err != nil {
				t.Fatal(err)
			}
			r := w.try(c, arc, "to-shape", body{"reason": "Budget came back."})
			if commits := r.Status == http.StatusOK; may != want || commits != want {
				t.Fatalf("%s: PersonMayUndo %v, the restore commits %v (%d %s); want %v", why, may, commits, r.Status, r.Body, want)
			}
		}
		judge(dev, "dev-1", core.CredWebSession, false, "a member on the web below arcs edit")
		judge(cli, "cli-1", core.CredSessionToken, false, "a person at edit in a CLI session")
		w.setArcs("dev-1", "edit")
		judge(dev, "dev-1", core.CredWebSession, true, "a member on the web at edit")
	})
}

// TestPersonMayUndoOutOfAnApproval: in a stored arc workflow whose Dropped
// the arcs approvers approve, with a move out that is not people-only,
// Restore is offered as the restore itself judges the person: not in a CLI
// session, though the move is not people-only, and to one on the web.
func TestPersonMayUndoOutOfAnApproval(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ws := w.WS(apitest.PA)
		own := workflow.ArcWorkflowSeed()
		for i, s := range own.States {
			if s.Name == "dropped" {
				own.States[i].Approvers = workflow.ApproversArcs
			}
		}
		for i, e := range own.Transitions {
			if e.From[0] == "dropped" && e.To == "to-shape" {
				own.Transitions[i].Guards = workflow.Guards{}
			}
		}
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) { cfg.ArcWorkflow = &own })
		cli := w.humanCLI("cli-1", apitest.PA)
		w.setArcs("cli-1", "edit")
		arc := w.arcIn("to-shape", "Billing revamp")
		w.move(w.lead, arc, "dropped", body{"reason": "No budget this quarter."})
		judge := func(c *apitest.Client, handle, cred string, want bool, why string) {
			t.Helper()
			a := &core.Actor{ID: w.ActorID(handle), Handle: handle, Kind: core.KindHuman, Cred: cred}
			may, err := ticket.PersonMayUndo(context.Background(), w.Store().R, ws, a, arc, "restore", "to-shape")
			if err != nil {
				t.Fatal(err)
			}
			r := w.try(c, arc, "to-shape", nil)
			if commits := r.Status == http.StatusOK; may != want || commits != want {
				t.Errorf("%s: PersonMayUndo %v, the restore commits %v (%d %s); want %v", why, may, commits, r.Status, r.Body, want)
			}
		}
		judge(cli, "cli-1", core.CredSessionToken, false, "a person at edit in a CLI session")
		judge(w.lead, "lead", core.CredWebSession, true, "an admin on the web")
	})
}
