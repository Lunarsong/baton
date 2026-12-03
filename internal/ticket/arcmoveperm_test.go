package ticket_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestAgentApprovesAtEditAndApprove (arcs plan, section 4; BAT-D41,
// BAT-D44; guard arcs_agent_approve): a plan's approval takes a person at
// edit or an agent at edit and approve; an agent at edit is refused
// arcs_permission_required with needed approve, and a person below edit
// with needed edit, for the approval and for a human-only move back. An
// agent at edit and approve is still refused a human-only move.
func TestAgentApprovesAtEditAndApprove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'plan-review' WHERE workspace_id = ? AND type = 'arc'",
			w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		move := func(c *apitest.Client, to string, b body) *apitest.Response {
			b["to"], b["expected_version"] = to, w.get(w.lead, arc, nil).Ticket.Version
			return c.Call("ticket.transition", apitest.P{"key": arc}, b)
		}
		refused := func(r *apitest.Response, need string) {
			t.Helper()
			r.WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
			if !strings.Contains(string(r.Body), `"needed":"`+need+`"`) {
				t.Errorf("%s; want needed %s", r.Body, need)
			}
		}
		edit := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		refused(move(edit, "building", body{}), "approve")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		refused(move(dev, "building", body{}), "edit")
		refused(move(dev, "shaping", body{"reason": "The plan leaves out refunds."}), "edit")
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		move(approver, "building", body{}).WantStatus(t, http.StatusOK)
		move(approver, "shaping", body{"reason": "Refunds are missing."}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		move(w.lead, "shaping", body{"reason": "Refunds are missing."}).WantStatus(t, http.StatusOK)

		// A person at edit who is not an admin approves one.
		w.setArcs("dev-1", "edit")
		w.setState(arc, "plan-review")
		move(dev, "building", body{}).WantStatus(t, http.StatusOK)
	})
}

// setArcs sets a member's arcs level in the row.
func (w *world) setArcs(handle, level string) {
	w.t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET arcs = ? WHERE workspace_id = ? AND actor_id = ?",
		level, w.WS(apitest.PA), w.ActorID(handle)); err != nil {
		w.t.Fatal(err)
	}
}

// TestArcMovesBackHumanOnly (arcs plan, section 4; BAT-D41, BAT-D44;
// guard requires_reason): sending a plan back, sending a built arc back
// to shaping and reopening an accepted one are a person's, at edit: an
// agent at edit and approve is refused human_only, and a person's blank
// reason required_fields_missing on reason. A person at edit who is not
// an admin makes each.
func TestArcMovesBackHumanOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Checkout redesign")
		agent := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		reason := body{"reason": "The plan leaves out refunds."}
		for _, m := range []struct{ from, to string }{{"plan-review", "shaping"}, {"building", "shaping"}, {"done", "building"}} {
			w.setState(arc, m.from)
			agent.ClaimFirst(t, arc, m.to) // a first claim assigns the agent (R367)
			v := w.version(arc)
			w.try(agent, arc, m.to, reason).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			p := w.try(w.lead, arc, m.to, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			wantViolations(t, p, problem.CodeRequiredFieldsMissing+" reason")
			w.wantUnchanged(arc, v)
			w.move(dev, arc, m.to, reason)
		}
	})
}

// TestAgentApprovalRecordsSession (arcs plan, sections 2 and 4; BAT-D44):
// an agent's approval of a plan and its acceptance of an outcome are
// recorded with the agent and its session, on the event's actor and its
// actor_session_id, and ticket.get's changed names both; a person still
// sends each back.
func TestAgentApprovalRecordsSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Checkout redesign")
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		recorded := func(what string) {
			t.Helper()
			es := w.events(arc)
			last := es[len(es)-1]
			var session string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT actor_session_id FROM event WHERE workspace_id = ? AND seq = ?",
				w.WS(apitest.PA), last.Seq).Scan(&session); err != nil {
				t.Fatal(err)
			}
			if last.Actor["handle"] != approver.Handle || last.Actor["session"] != approver.SessionID || session != approver.SessionID {
				t.Errorf("%s: actor %v, actor_session_id %q; want %s in session %s", what, last.Actor, session, approver.Handle, approver.SessionID)
			}
			if by := w.get(w.lead, arc, nil).Ticket.Changed.By; by.Handle != approver.Handle || by.Session != approver.SessionID {
				t.Errorf("%s: ticket.get's changed.by %+v; want %s in session %s", what, by, approver.Handle, approver.SessionID)
			}
		}

		w.move(approver, arc, "building", nil)
		recorded("the plan's approval")
		w.move(w.lead, arc, "shaping", body{"reason": "The plan leaves out refunds."})

		w.setState(arc, "checking")
		w.move(approver, arc, "done", nil)
		recorded("the outcome's acceptance")
		w.move(w.lead, arc, "building", body{"reason": "Refunds came back."})
		if s := w.get(w.lead, arc, nil).Ticket.State; s != "building" {
			t.Errorf("after the reopen: %s, want building", s)
		}
	})
}

// TestArcApprovalNeedsNoClaim (R221; guard arc_approval_unclaimed): an
// arc's approval needs no claim, since the arc's planner may be holding
// it. While a planner's session holds one arc in Plan review, an agent at
// edit and approve approves its plan; while another holds one in
// Checking, the lead, a person at edit, accepts its outcome.
func TestArcApprovalNeedsNoClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		held := func(state, planner string) string {
			t.Helper()
			arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
			n, _ := strconv.Atoi(strings.TrimPrefix(arc, apitest.PA+"-"))
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
				state, w.WS(apitest.PA), n); err != nil {
				t.Fatal(err)
			}
			w.Agent(planner, "box-"+planner, "coordinator", apitest.WithScopes("read", "write", "arcs")).
				Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
			return arc
		}
		plan, outcome := held("plan-review", "planner-1"), held("checking", "planner-2")
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		w.move(approver, plan, "building", nil)
		w.move(w.lead, outcome, "done", nil)
	})
}

// TestArcApprovalNextNeedsNoClaim (BAT-109; R221): ticket.get's
// next_transitions judge an arc's approval as the move does, so an agent
// at approve holding no claim sees no claim need for Plan review's approve.
func TestArcApprovalNextNeedsNoClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Checkout redesign")
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		needs := "none"
		for _, tg := range w.get(approver, arc, nil).NextTransitions {
			if tg.To == "building" {
				needs = strings.Join(tg.Needs, ",")
			}
		}
		if needs != "" {
			t.Errorf("an agent approver's needs for building are %q, want none: its approval needs no claim", needs)
		}
		approver.Call("ticket.transition", apitest.P{"key": arc}, body{"expected_version": w.version(arc), "to": "building"}).WantStatus(t, http.StatusOK)
	})
}

// TestArcApprovalFailsClosed (R222; R33): with no claim source registered,
// an arc's approval is refused as the lease would refuse any other move,
// and the arc stays as it was.
func TestArcApprovalFailsClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.AllowInternal()
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'plan-review' WHERE workspace_id = ? AND type = 'arc'",
			w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		v := w.version(arc)
		src := ticket.Claims()
		ticket.UseClaims(nil)
		t.Cleanup(func() { ticket.UseClaims(src) })
		if r := w.try(w.lead, arc, "building", nil); r.Status != http.StatusInternalServerError {
			t.Errorf("without a claim source: %d %s; want refused", r.Status, r.Body)
		}
		w.wantUnchanged(arc, v)
		ticket.UseClaims(src)
	})
}

// TestPersonShapeThisAtEdit (BAT-141): a person on the web makes an
// arc's Shape this only at the arcs permission's edit level, by
// workflow's ArcMoveNeedsEdit, the rule a proposal of the move is
// approved by: below edit, dev-1 is refused arcs_permission_required
// with needed edit; at edit, it makes the move.
func TestPersonShapeThisAtEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("idea", "Seats for four")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		v := w.version(arc)
		r := w.try(dev, arc, "to-shape", nil)
		r.WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if !strings.Contains(string(r.Body), `"needed":"edit"`) {
			t.Errorf("dev-1's Shape this below edit: %s; want needed edit", r.Body)
		}
		w.wantUnchanged(arc, v)
		w.setArcs("dev-1", "edit")
		w.move(dev, arc, "to-shape", nil)
		w.Check(t)
	})
}
