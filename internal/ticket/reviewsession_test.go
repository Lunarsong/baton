package ticket_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestArcReviewBySession (R305; review round 1's F5): on an arc whose
// workflow's edge to done has review_by_other "session", the claim's
// session's READY review leaves review in the approver's needs and the
// approver's move refused; the planner's second session's review counts,
// and the move records it.
func TestArcReviewBySession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		wf := workflow.ArcWorkflowSeed()
		for i := range wf.Transitions {
			if wf.Transitions[i].To == "done" {
				wf.Transitions[i].Guards.ReviewByOther = "session"
			}
		}
		raw, _ := json.Marshal(wf)
		var m any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["arc_workflow"] = m })
		arc := w.arcIn("checking", "Checkout redesign")
		planner := w.Agent("planner-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		planner.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		review := func(c *apitest.Client) string {
			t.Helper()
			var out api.ReviewSubmitOut
			c.Call("review.submit", apitest.P{"key": arc}, body{"verdict": "READY", "body": "Checked the outcome."}).WantSuccess(t).JSON(t, &out)
			return out.Entry
		}
		needs := func() []string {
			t.Helper()
			for _, tg := range w.get(approver, arc, nil).NextTransitions {
				if tg.To == "done" {
					return tg.Needs
				}
			}
			t.Fatal("no next transition to done")
			return nil
		}
		move := func() *apitest.Response {
			return approver.Call("ticket.transition", apitest.P{"key": arc}, body{"expected_version": w.version(arc), "to": "done"})
		}
		review(planner)
		if n := needs(); !slices.Contains(n, "review") {
			t.Errorf("after the claim's session's review, the approver's needs for done are %v; want review", n)
		}
		move().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)
		id := review(planner.SecondSession(t, "coordinator"))
		if n := needs(); slices.Contains(n, "review") {
			t.Errorf("after the second session's review, the approver's needs for done are %v; want no review", n)
		}
		move().WantStatus(t, http.StatusOK)
		if e := w.lastEvent(arc); e.Payload["review"] != id {
			t.Errorf("the arc's move records review %v, want %s", e.Payload["review"], id)
		}
	})
}

// TestReviewBySession pins review_by_other's two kinds (R305): true counts a
// READY review by an actor that held no claim since the ticket's work
// began, so the working agent's second session never counts; "session"
// counts one by a session that held none, that second session included. The
// session that held the claim never counts under either, and the move's
// event names the review it passed on.
func TestReviewBySession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, kind := range []any{true, "session"} {
			name := map[any]string{true: "true", "session": "session"}[kind]
			t.Run(name, func(t *testing.T) {
				w := newWorld(t, engine)
				w.ReviewByOtherAs(t, apitest.PA, kind)
				agent := w.Agent("impl-1", "box-a", "implementer")
				second := agent.SecondSession(t, "implementer")
				key := w.create(agent, apitest.PA, nil)
				w.walk(agent, key, "in-review")
				move := func() *apitest.Response {
					return agent.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": w.version(key), "to": "awaiting-approval"})
				}
				review := func(c *apitest.Client) string {
					var out api.ReviewSubmitOut
					c.Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "body": "Checked the change."}).WantSuccess(t).JSON(t, &out)
					return out.Entry
				}
				review(agent)
				p := move().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)
				if s := kind == "session"; s != strings.Contains(p.Fix, "second session") || s != strings.Contains(p.Detail, "session that has not held") {
					t.Errorf("review_by_other %v: the refusal does not say which kind counts: %q / %q", kind, p.Detail, p.Fix)
				}
				if next := w.get(agent, key, nil).NextTransitions; !strings.Contains(jsonOf(t, next), `"to":"awaiting-approval","needs":["review"]`) {
					t.Errorf("review_by_other %v: the claim holder's own review counted in next_transitions: %s", kind, jsonOf(t, next))
				}
				id := review(second)
				var got map[string]any
				w.lead.Call("entry.get", apitest.P{"key": key, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
				if j := jsonOf(t, got); !strings.Contains(j, `"host_label":"box-a"`) || !strings.Contains(j, second.SessionID) {
					t.Errorf("the review does not name its session and host: %s", j)
				}
				if kind == true {
					move().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)
					return
				}
				move().WantStatus(t, http.StatusOK)
				if e := w.lastEvent(key); e.Payload["review"] != id {
					t.Errorf("the move records review %v, want the second session's %s", e.Payload["review"], id)
				}
			})
		}
	})
}

// TestReviewByActorPastNewerSessionReview (R305): under true, a newer READY
// review by the working agent's second session does not hide an older one
// by another actor, which the move passes on and names.
func TestReviewByActorPastNewerSessionReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOtherAs(t, apitest.PA, true)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-review")
		var other api.ReviewSubmitOut
		w.lead.Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "body": "Checked the change."}).WantSuccess(t).JSON(t, &other)
		agent.SecondSession(t, "implementer").Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "body": "Checked it again."}).WantSuccess(t)
		agent.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": w.version(key), "to": "awaiting-approval"}).WantStatus(t, http.StatusOK)
		if e := w.lastEvent(key); e.Payload["review"] != other.Entry {
			t.Errorf("the move records review %v, want lead's %s", e.Payload["review"], other.Entry)
		}
	})
}
