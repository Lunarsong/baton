package ticket_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/secevent"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// floorPassed counts the floor_passed records the world's security-event
// stream holds, flushed or not.
func (w *world) floorPassed() int64 {
	w.t.Helper()
	var n int64
	for _, b := range w.App.Deps.SecEvents.(*secevent.Stream).Pending() {
		if b.Code == core.CodeFloorPassed {
			n += b.Count
		}
	}
	return n
}

// sameRefusal fails the test unless a refusal is want, word for word:
// code, detail, fix, who may and the way left.
func sameRefusal(t *testing.T, what string, got, want *problem.Problem) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: %+v, want today's %+v", what, got, want)
	}
}

// TestCoordinatorMoves (BAT-D39 C, D41, D46, D47; the moves half of
// design.md's TestCoordinatorPowers): a coordinator makes a people-only
// move, passes a guard or a move's role only where that act's own power
// is on, each such move marked as_coordinator; with the power off the
// refusal is today's, word for word, and a key left out follows its
// default. A coordinator's approve satisfies the approval wait.
func TestCoordinatorMoves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		other := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write", "arcs"))
		low := w.Agent("coord-low", "box-n", "coordinator", apitest.WithScopes("read", "write", "propose"))
		name := func(powers map[string]bool) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord", "coord-low"}, Powers: powers}
			})
		}
		marked := func(key string, want bool) {
			t.Helper()
			e := w.lastEvent(key)
			if got, _ := e.Payload["as_coordinator"].(bool); e.Type != "ticket.transitioned" || got != want {
				t.Fatalf("%s's last event %s marks as_coordinator %v, want %v: %v", key, e.Type, got, want, e.Payload)
			}
		}
		drop := body{"fields": body{"wont_fix_reason": "Out of scope."}}

		// Not opened: no coordinators, then a named one with close off;
		// both refusals are today's, byte for byte.
		a := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Stale task"})
		before := w.try(coord, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		otherBefore := w.try(other, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(map[string]bool{workflow.PowerClose: false})
		sameRefusal(t, "close off", w.try(coord, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), before)

		// close left to its default (on). An unnamed agent stays refused,
		// word for word; the drop opens for the coordinator, marked, with
		// its own reason field, while another people-only field does not,
		// and a refused move records no floor_passed.
		name(nil)
		sameRefusal(t, "an unnamed agent", w.try(other, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), otherBefore)
		w.try(coord, a, "wont-fix", body{"fields": body{"wont_fix_reason": "Out of scope.", "approval_comment": "x"}}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if n := w.floorPassed(); n != 0 {
			t.Fatalf("%d floor_passed records before any coordinator's move committed, want 0", n)
		}
		w.move(coord, a, "wont-fix", drop)
		marked(a, true)
		if n := w.floorPassed(); n != 1 {
			t.Fatalf("%d floor_passed records after one coordinator's move, want 1", n)
		}

		// reopen off refuses; on, the reopen opens.
		name(map[string]bool{workflow.PowerReopen: false})
		w.try(coord, a, "ready", body{"reason": "Back in scope."}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		w.move(coord, a, "ready", body{"reason": "Back in scope."})
		marked(a, true)

		// review_moves: an approve satisfies the approval wait.
		b := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Ready to approve"})
		w.setState(b, "in-review")
		w.move(w.lead, b, "awaiting-approval", nil)
		name(map[string]bool{workflow.PowerReviewMoves: false})
		w.try(coord, b, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		w.move(coord, b, "approved", nil)
		marked(b, true)
		if got := w.approvals(b); !strings.Contains(got, " satisfied") || strings.Contains(got, "cancelled") {
			t.Fatalf("after a coordinator's approve, %s's approval waits are %q, want satisfied", b, got)
		}

		// Named by role alone: an agent acting with the named role is a
		// coordinator, an agent acting with another role is not.
		byRole := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Named by role"})
		roleBefore := w.try(other, byRole, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators = &workflow.Coordinators{Roles: []string{"coordinator"}}
		})
		sameRefusal(t, "an agent without the named role", w.try(other, byRole, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), roleBefore)
		w.move(coord, byRole, "wont-fix", drop)
		marked(byRole, true)

		// other_moves: an arc's Shape this, which needs the arcs
		// permission at edit as well.
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		w.try(low, arc, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(map[string]bool{workflow.PowerOtherMoves: false})
		w.try(coord, arc, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		w.move(coord, arc, "to-shape", nil)
		marked(arc, true)

		// pass_roles (the edge's half), off by default: a move whose
		// edge names a role the coordinator does not hold.
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i, tr := range cfg.Workflow.Transitions {
				if tr.To == "wont-fix" {
					cfg.Workflow.Transitions[i].Guards.AllowedRoles = []string{"triage"}
				}
			}
		})
		c := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Roles"})
		name(nil)
		w.try(coord, c, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeRoleNotHeld)
		name(map[string]bool{workflow.PowerPassRoles: true})
		w.move(coord, c, "wont-fix", drop)
		marked(c, true)

		// pass_wip: a confirm past a full column needs its own power, not
		// pass_waits'.
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			if cfg.Columns == nil {
				cfg.Columns = map[string]workflow.Column{}
			}
			col := cfg.Columns["in-review"]
			col.WIP = 1
			cfg.Columns["in-review"] = col
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: map[string]bool{workflow.PowerPassWIP: false}}
		})
		full := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Fills the column"})
		w.setState(full, "in-review")
		d := w.create(w.lead, apitest.PA, body{"type": "task", "title": "One too many"})
		w.setState(d, "awaiting-approval")
		refused := enter("in-review")
		refused["confirm_wip"] = true
		w.try(coord, d, "in-review", refused).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		pass := enter("in-review")
		pass["confirm_wip"] = true
		w.move(coord, d, "in-review", pass)
		marked(d, true)
		if e := w.lastEvent(d); e.Payload["confirmed_wip"] == nil {
			t.Fatalf("the pass is not recorded: %v", e.Payload)
		}
		// One floor_passed record per committed act for people: the
		// drop, the reopen, the approve, the drop by role, Shape this,
		// the move past a role and the move past a full column.
		if n := w.floorPassed(); n != 7 {
			t.Fatalf("%d floor_passed records, want 7", n)
		}
	})
}

// TestCoordinatorIsAnAgent: only an agent is a coordinator. A person's
// CLI session acting with a role the setting names stays refused a
// people-only move, word for word, and nothing is recorded as passed.
func TestCoordinatorIsAnAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var tok api.TokenCreateOut
		w.lead.Call("token.create", nil, body{"label": "laptop CLI", "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
			"expires_in_days": 30}).WantStatus(t, http.StatusCreated).JSON(t, &tok)
		var ss api.SessionStartOut
		w.Token(tok.PersonalToken).From("10.9.0.10").Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "owner"},
			"install_id": clock.Secret(16), "host_label": "laptop", "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &ss)
		cli := w.Token(ss.SessionToken).From("10.9.0.10")
		drop := body{"fields": body{"wont_fix_reason": "Out of scope."}}
		a := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Stale task"})
		before := w.try(cli, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators = &workflow.Coordinators{Roles: []string{"owner"}, Powers: map[string]bool{workflow.PowerCancelWait: true}}
		})
		sameRefusal(t, "a person's CLI session holding a named role", w.try(cli, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), before)
		// Nor does it cancel a wait, though wait.cancel admits a session.
		var wt api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": a}, body{"kind": "external", "reason": "The vendor's answer.",
			"condition": body{"ref": "vendor-88", "event": "reply.sent", "status": "success"}}).WantStatus(t, http.StatusCreated).JSON(t, &wt)
		cli.Call("wait.cancel", apitest.P{"key": a, "id": wt.Wait.ID}, body{"expected_version": wt.Wait.Version, "reason": "Not needed now."}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if n := w.floorPassed(); n != 0 {
			t.Fatalf("%d floor_passed records, want 0", n)
		}
	})
}

// TestCoordinatorNotOpened (design section 7): with every power on, the
// setting opens nothing to an agent it does not make a coordinator. With
// no coordinators named, an agent not named and a named agent below the
// arcs permission at edit, each refusal is the one before the setting,
// word for word, and nothing is recorded as passed.
func TestCoordinatorNotOpened(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		other := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write", "arcs"))
		low := w.Agent("coord-low", "box-n", "coordinator", apitest.WithScopes("read", "write", "propose"))
		all := map[string]bool{}
		for _, p := range workflow.CoordinatorPowers {
			all[p.Key] = true
		}
		set := func(c workflow.Coordinators) {
			c.Powers = all
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) { cfg.Coordinators = &c })
		}
		drop := body{"fields": body{"wont_fix_reason": "Out of scope."}}
		a := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Stale task"})
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		coordBefore := w.try(coord, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		otherBefore := w.try(other, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		lowBefore := w.try(low, arc, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		set(workflow.Coordinators{})
		sameRefusal(t, "no coordinators named", w.try(coord, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), coordBefore)
		set(workflow.Coordinators{Agents: []string{"lead-coord", "coord-low"}})
		sameRefusal(t, "an agent not named", w.try(other, a, "wont-fix", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), otherBefore)
		sameRefusal(t, "a named agent below arcs edit", w.try(low, arc, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), lowBefore)
		if n := w.floorPassed(); n != 0 {
			t.Fatalf("%d floor_passed records, want 0", n)
		}
	})
}

// TestCoordinatorArcApproval (design section 5, the arcs row): an arc's
// drop out of a state the arcs approvers approve is a move the setting
// opens, so a coordinator at the arcs permission's edit makes it past
// arcs_approve, as a person at edit does, marked as_coordinator. The
// approval itself is no people-only move: the same coordinator is
// refused it arcs_permission_required, needed approve, as today. With
// close off the drop's refusal is today's human_only, word for word.
func TestCoordinatorArcApproval(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		edit := w.Agent("coord-e", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		name := func(powers map[string]bool) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				cfg.Coordinators = &workflow.Coordinators{Agents: []string{"coord-e"}, Powers: powers}
			})
		}
		drop := body{"reason": "Superseded by the new checkout."}
		arc := w.arcIn("plan-review", "Checkout redesign")
		before := w.try(edit, arc, "dropped", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(map[string]bool{workflow.PowerClose: false})
		sameRefusal(t, "close off", w.try(edit, arc, "dropped", drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), before)

		name(nil)
		r := w.try(edit, arc, "building", nil)
		r.WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if !strings.Contains(string(r.Body), `"needed":"approve"`) {
			t.Fatalf("a coordinator at edit approving a plan: %s, want needed approve", r.Body)
		}
		if n := w.floorPassed(); n != 0 {
			t.Fatalf("%d floor_passed records before any drop committed, want 0", n)
		}
		w.move(edit, arc, "dropped", drop)
		if e := w.lastEvent(arc); e.Type != "ticket.transitioned" || e.Payload["as_coordinator"] != true {
			t.Fatalf("the drop's event %s is not marked as_coordinator: %v", e.Type, e.Payload)
		}
		if n := w.floorPassed(); n != 1 {
			t.Fatalf("%d floor_passed records after the drop, want 1", n)
		}
	})
}

// TestCoordinatorArcApprovalEdge (design section 5, the arcs row): on an
// arc workflow with a people-only edge forward out of Plan review
// (plan-review -> checking), that edge's power does not open approving
// the plan. A coordinator at the arcs permission's edit is refused it
// arcs_permission_required, needed approve; one at edit and approve makes
// it, marked as_coordinator. The send back out of Plan review stays
// opened at edit.
func TestCoordinatorArcApprovalEdge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		edit := w.Agent("coord-e", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		approve := w.Agent("coord-a", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			arc := workflow.ArcWorkflowSeed()
			arc.Transitions = append(arc.Transitions,
				workflow.Transition{From: []string{"plan-review"}, To: "checking", Label: "approve and check", Guards: workflow.Guards{HumanOnly: true}})
			cfg.ArcWorkflow = &arc
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"coord-e", "coord-a"}}
		})
		marked := func(key, what string) {
			t.Helper()
			if e := w.lastEvent(key); e.Type != "ticket.transitioned" || e.Payload["as_coordinator"] != true {
				t.Fatalf("%s: the event %s is not marked as_coordinator: %v", what, e.Type, e.Payload)
			}
		}
		arc := w.arcIn("plan-review", "Checkout redesign")
		r := w.try(edit, arc, "checking", nil)
		r.WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if !strings.Contains(string(r.Body), `"needed":"approve"`) {
			t.Fatalf("a coordinator at edit approving a plan along a people-only edge: %s, want needed approve", r.Body)
		}
		w.move(approve, arc, "checking", nil)
		marked(arc, "a coordinator at edit and approve approving the plan")
		back := w.arcIn("plan-review", "Search revamp")
		w.move(edit, back, "shaping", body{"reason": "The plan skips the migration."})
		marked(back, "a coordinator at edit sending the plan back")
	})
}

// TestCoordinatorFieldOnOpenedMove (design section 5, the fields row): a
// people-only field passes only on a move the setting opened. On a
// workflow whose ordinary edge enters a state that requires a people-only
// field, an agent not named, and a named coordinator with every power on,
// are each refused setting it, human_only; a person makes the move.
func TestCoordinatorFieldOnOpenedMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		other := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write"))
		all := map[string]bool{}
		for _, p := range workflow.CoordinatorPowers {
			all[p.Key] = true
		}
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Fields["hold_reason"] = workflow.Field{Type: workflow.FieldText, Max: 200, WritableBy: workflow.WritableByHuman}
			cfg.Workflow.States = append(cfg.Workflow.States,
				workflow.State{Name: "on-hold", Label: "On hold", Category: workflow.CategoryBacklog, RequiredFields: []string{"hold_reason"}})
			cfg.Workflow.Transitions = append(cfg.Workflow.Transitions, workflow.Transition{From: []string{"backlog"}, To: "on-hold"})
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: all}
		})
		hold := body{"fields": body{"hold_reason": "Waiting on the vendor."}}
		for _, c := range []struct {
			who string
			as  *apitest.Client
		}{{"an agent not named", other}, {"a named coordinator", coord}} {
			key := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Vendor task"})
			r := w.try(c.as, key, "on-hold", hold)
			r.WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if !strings.Contains(string(r.Body), "hold_reason") {
				t.Fatalf("%s setting hold_reason on an ordinary move: %s, want a refusal naming the field", c.who, r.Body)
			}
		}
		key := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Vendor task"})
		w.move(w.lead, key, "on-hold", hold)
	})
}

// TestCoordinatorUnblocks (BAT-D46, D52 A; design section 5): cancelling a
// wait, closing an external wait by hand and breaking a claim are each a
// power, off by default. Left out or set off, a coordinator gets today's
// refusal, word for word, as does an agent not named with every power on;
// set on, the act opens, its event is marked as_coordinator, and it writes
// one floor_passed record. Breaking a claim needs the write scope: a
// coordinator whose token holds only read and claim is refused it with
// break_claim on (R85c).
func TestCoordinatorUnblocks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator")
		other := w.Agent("impl-9", "box-m", "builder")
		claimOnly := w.Agent("claim-coord", "box-n", "coordinator", apitest.WithScopes("read", "claim"))
		name := func(powers map[string]bool) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord", "claim-coord"}, Powers: powers}
			})
		}
		marked := func(typ string) {
			t.Helper()
			var raw string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE type = ? ORDER BY seq DESC LIMIT 1", typ).Scan(&raw); err != nil {
				t.Fatalf("%s: %v", typ, err)
			}
			var p map[string]any
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatal(err)
			}
			if p["as_coordinator"] != true {
				t.Fatalf("%s is not marked as_coordinator: %s", typ, raw)
			}
		}

		key := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Blocked task"})
		w.setState(key, "ready")
		var claim api.ClaimOut
		other.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t).JSON(t, &claim)
		var ext, asked api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "external", "reason": "CI on the fix.",
			"condition": body{"ref": "9c41e7a", "event": "run.completed", "status": "success"}}).WantStatus(t, http.StatusCreated).JSON(t, &ext)
		w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "external", "reason": "The vendor's answer.",
			"condition": body{"ref": "vendor-88", "event": "reply.sent", "status": "success"}}).WantStatus(t, http.StatusCreated).JSON(t, &asked)
		cancel := func(c *apitest.Client) *apitest.Response {
			return c.Call("wait.cancel", apitest.P{"key": key, "id": asked.Wait.ID}, body{"expected_version": asked.Wait.Version, "reason": "Not needed now."})
		}
		closeExt := func(c *apitest.Client) *apitest.Response {
			return c.Call("wait.close", apitest.P{"key": key, "id": ext.Wait.ID}, body{"expected_version": ext.Wait.Version})
		}
		breakClaim := func(c *apitest.Client) *apitest.Response {
			return c.Call("claim.break", apitest.P{"key": key}, body{"expected_claim_id": claim.Claim, "expected_claim_version": claim.Version, "reason": "Needed elsewhere."})
		}
		type act struct {
			what  string
			call  func(*apitest.Client) *apitest.Response
			code  string
			event string
		}
		acts := []act{
			{"cancel_wait", cancel, problem.CodeHumanOnly, "wait.cancelled"},
			{"close_external", closeExt, problem.CodeNotWaitParty, "wait.closed"},
			{"break_claim", breakClaim, problem.CodeHumanOnly, "claim.broken"},
		}
		before := map[string]*problem.Problem{}
		for _, a := range acts {
			before[a.what] = a.call(coord).WantProblem(t, http.StatusForbidden, a.code)
			before["other "+a.what] = a.call(other).WantProblem(t, http.StatusForbidden, a.code)
		}
		for _, powers := range []map[string]bool{nil, {workflow.PowerCancelWait: false, workflow.PowerCloseExternal: false, workflow.PowerBreakClaim: false}} {
			name(powers)
			for _, a := range acts {
				sameRefusal(t, a.what+" with its power "+map[bool]string{true: "left out", false: "off"}[powers == nil], a.call(coord).WantProblem(t, http.StatusForbidden, a.code), before[a.what])
			}
		}
		name(map[string]bool{workflow.PowerCancelWait: true, workflow.PowerCloseExternal: true, workflow.PowerBreakClaim: true})
		for _, a := range acts {
			sameRefusal(t, "an unnamed agent's "+a.what, a.call(other).WantProblem(t, http.StatusForbidden, a.code), before["other "+a.what])
		}
		if p := breakClaim(claimOnly).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing); !strings.Contains(p.Detail, "write") {
			t.Fatalf("a claim-scoped coordinator's break: %q, want the write scope named", p.Detail)
		}
		if n := w.floorPassed(); n != 0 {
			t.Fatalf("%d floor_passed records before any act opened, want 0", n)
		}
		for i, a := range acts {
			a.call(coord).WantSuccess(t)
			marked(a.event)
			if n := w.floorPassed(); n != int64(i+1) {
				t.Fatalf("%d floor_passed records after %s, want %d", n, a.what, i+1)
			}
		}
	})
}
