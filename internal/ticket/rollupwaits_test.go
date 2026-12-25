package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRollupNamesWhatItWaitsOn: a blocked child of an arc that waits on
// another ticket reads that ticket's key in the arc's rollup, never the
// person who added the wait, and counts as waiting on no person, so the
// hill stays downhill; one awaiting approval reads who approves it, the
// role its approving edges allow, as wait.list names it, never its
// state's name.
func TestRollupNamesWhatItWaitsOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			for _, to := range []string{"approved", "in-review"} {
				guards, _ := edge(t, cfg, "awaiting-approval", to)["guards"].(map[string]any)
				guards["allowed_roles"] = []any{"owner"}
			}
		})
		arc := w.arcIn("building", "Checkout redesign")
		first, blocked := w.child(arc, "Gift card terms page"), w.child(arc, "Gift card emails")
		w.lead.Call("wait.add", apitest.P{"key": blocked}, body{"idempotency_key": "rollup-ticket", "kind": "ticket",
			"target": first, "reason": "The terms page says what the email links to."}).WantStatus(t, http.StatusCreated)
		got := w.rollup(arc)
		if want := (api.ArcBlockedChild{Key: blocked, OwedBy: first}); len(got.Blocked) != 1 || got.Blocked[0] != want || got.Hill != "downhill" {
			t.Errorf("with %s waiting on %s: blocked %+v, hill %q; want %+v, downhill", blocked, first, got.Blocked, got.Hill, want)
		}

		approval := w.child(arc, "Gift card refunds")
		w.walk(w.lead, approval, "awaiting-approval")
		got = w.rollup(arc)
		want := []api.ArcBlockedChild{{Key: blocked, OwedBy: first}, {Key: approval, OwedBy: "role:owner"}}
		if len(got.Blocked) != len(want) || got.Blocked[0] != want[0] || got.Blocked[1] != want[1] {
			t.Errorf("with %s awaiting approval: blocked %+v; want %+v", approval, got.Blocked, want)
		}
		var list api.WaitListOut
		w.lead.CallQuery("wait.list", apitest.P{"key": approval}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Waits) != 1 || list.Waits[0].Kind != api.WaitKindApproval || list.Waits[0].OwedBy != "role:owner" {
			t.Errorf("wait.list of %s: %+v; want its approval wait, owed by role:owner as the rollup reads it", approval, list.Waits)
		}
	})
}

// TestRollupNamesWhoAskedForAPlan (BAT-245; guard rollup_plan_asker): an
// effort whose plan waits for approval names, in its project's blocked
// list, the person who asked for the plan, whoever reads it, and the arcs
// approvers where no other person approves arcs.
func TestRollupNamesWhoAskedForAPlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		planner := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "arcs", "propose"))
		arc := w.arcIn("building", "Checkout redesign")
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": arc})
		w.move(w.lead, effort, "to-shape", nil)
		w.setState(effort, "shaping")
		w.move(planner, effort, "plan-review", nil)
		blocked := func(when, want string) {
			t.Helper()
			if got := w.rollup(arc).Blocked; len(got) != 1 || got[0] != (api.ArcBlockedChild{Key: effort, OwedBy: want}) {
				t.Errorf("%s: blocked %+v; want %s owed by %s", when, got, effort, want)
			}
		}
		blocked("with one person who approves arcs", core.AudienceArcsApprovers)
		w.Human("sam", apitest.Member, apitest.PA)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET arcs = ? WHERE workspace_id = ? AND actor_id = ?",
			core.ArcsEdit, w.WS(apitest.PA), w.ActorID("sam")); err != nil {
			t.Fatal(err)
		}
		blocked("with two", "lead")
	})
}

// TestRollupApprovalWaitsOnAPerson (BAT-158): a child awaiting approval
// waits on whoever owes the approval, so the arc is uphill when a person
// does: lead, who sent it for approval, when its approving edges name no
// role (R406), or a role a person
// holds. A role only agents hold holds no person, so the hill stays
// downhill. Each arc is read just after the approving edges change, since
// the rollup reads them as they are now.
func TestRollupApprovalWaitsOnAPerson(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		for _, c := range []struct {
			roles      []any
			owed, hill string
		}{
			{nil, "lead", "uphill"}, {[]any{"implementer"}, "role:implementer", "downhill"}, {[]any{"owner"}, "role:owner", "uphill"},
		} {
			w.setConfig(apitest.PA, func(cfg map[string]any) {
				for _, to := range []string{"approved", "in-review"} {
					guards, _ := edge(t, cfg, "awaiting-approval", to)["guards"].(map[string]any)
					if c.roles == nil {
						delete(guards, "allowed_roles")
					} else {
						guards["allowed_roles"] = c.roles
					}
				}
			})
			arc := w.arcIn("building", "Checkout redesign "+c.owed)
			kid := w.child(arc, "Gift card refunds")
			w.walk(w.lead, kid, "awaiting-approval")
			got := w.rollup(arc)
			if want := (api.ArcBlockedChild{Key: kid, OwedBy: c.owed}); len(got.Blocked) != 1 || got.Blocked[0] != want || got.Hill != c.hill {
				t.Errorf("with %s awaiting approval by %s: blocked %+v, hill %q; want %+v, %s", kid, c.owed, got.Blocked, got.Hill, want, c.hill)
			}
			if c.roles != nil {
				continue
			}
			// A wait opened before the asker was stored reads them from the
			// event that moved the ticket in, as needs.get does.
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE wait SET owed_by = NULL WHERE kind = 'approval' AND state = 'open'"); err != nil {
				t.Fatal(err)
			}
			if got := w.rollup(arc); len(got.Blocked) != 1 || got.Blocked[0].OwedBy != "lead" || got.Hill != "uphill" {
				t.Errorf("with %s's approval wait storing no asker: blocked %+v, hill %q; want lead, uphill", kid, got.Blocked, got.Hill)
			}
		}
	})
}

// TestRollupNamesWhomAQuestionAsks (B1-G39): a blocked child of an arc
// that waits on a question reads whom the question asks in the arc's
// rollup, a handle, a role or any_human, never the question's entry id,
// and waits on a person when it asks one: a human, any human, or a role
// a person holds. A question to an agent, or to a role only agents hold,
// holds no person, so the hill stays downhill. Each question sits on a
// ticket outside its arc, since a child's own open question makes the
// arc uphill whomever it asks.
func TestRollupNamesWhomAQuestionAsks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		outside := w.create(w.lead, apitest.PA, body{"title": "Payments page copy"})
		for i, c := range []struct{ to, hill string }{
			{"impl-1", "downhill"}, {"role:implementer", "downhill"},
			{"dev-1", "uphill"}, {"role:owner", "uphill"}, {"any_human", "uphill"},
		} {
			arc := w.arcIn("building", "Checkout redesign "+c.to)
			kid := w.child(arc, "Gift card emails")
			q := w.appendEntry(w.lead, outside, body{"type": "question", "body": "Which page does the email link?",
				"fields": body{"addressee": c.to}})
			w.lead.Call("wait.add", apitest.P{"key": kid}, body{"idempotency_key": fmt.Sprintf("rollup-question-%d", i), "kind": "question",
				"target": q.Entry.ID, "reason": "The email links the page the answer names."}).WantStatus(t, http.StatusCreated)
			got := w.rollup(arc)
			if want := (api.ArcBlockedChild{Key: kid, OwedBy: c.to}); len(got.Blocked) != 1 || got.Blocked[0] != want || got.Hill != c.hill {
				t.Errorf("with %s waiting on a question to %s: blocked %+v, hill %q; want %+v, %s", kid, c.to, got.Blocked, got.Hill, want, c.hill)
			}
		}
	})
}
