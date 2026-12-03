package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestReviewUnheld (BAT-167): a ticket in a review state whose review edges
// name roles says, in ticket.get's flags, which roles no member able to
// submit the review holds, when none does: nobody holds auditor; rev-1
// holds reviewer, and is able only while its connection holds write; pat,
// a person, holds auditor until PA makes it a viewer or disables it; lead
// holds it but moved the ticket in, so can't review it. Of two roles one
// able holder is enough. A state whose edges name no role has no flag; of
// four roles the flags name three and count the fourth.
// Guard review_unheld.
func TestReviewUnheld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		w.AssignOnClaimOff(t, apitest.PA)
		w.Agent("rev-1", "box-r", "reviewer")
		exec := func(query string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), query, args...); err != nil {
				t.Fatal(err)
			}
		}
		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"), "title": "Totals rounded per line",
			"summary": body{"goal": "The total is right."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		tk := made.Ticket.Key
		for _, to := range []string{"ready", "in-progress"} {
			w.move(w.lead, tk, to, nil)
		}
		w.move(w.lead, tk, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
		pat, lead := w.ActorID("pat"), w.ActorID(apitest.LeadHandle)
		check := func(when string, want ...string) {
			t.Helper()
			var out api.TicketGetOut
			w.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			if got := out.Current.Flags.ReviewUnheld; !slices.Equal(got, want) {
				t.Errorf("%s: review_unheld %q, want %q", when, got, want)
			}
		}

		check("while the review edges name no role")
		reviewRoles(t, w, "auditor")
		check("while nobody holds auditor", "auditor")
		reviewRoles(t, w, "reviewer")
		check("while rev-1 holds reviewer with write")
		exec(`UPDATE connection SET scopes = ? WHERE agent_id = ?`, `["read"]`, w.ActorID("rev-1"))
		check("while rev-1 holds reviewer without write", "reviewer")
		reviewRoles(t, w, "auditor", "reviewer")
		check("while neither role has an able holder", "auditor", "reviewer")
		exec(`UPDATE membership SET role_labels = ? WHERE actor_id = ? AND workspace_id = ?`, `["auditor"]`, pat, w.WS(apitest.PA))
		check("while pat holds auditor")
		exec(`UPDATE membership SET access = 'viewer' WHERE actor_id = ? AND workspace_id = ?`, pat, w.WS(apitest.PA))
		check("while pat, holding auditor, is a viewer", "auditor", "reviewer")
		exec(`UPDATE membership SET access = 'member' WHERE actor_id = ? AND workspace_id = ?`, pat, w.WS(apitest.PA))
		exec(`UPDATE actor SET disabled_at = ? WHERE id = ?`, w.Clock.NowMs(), pat)
		check("while pat, holding auditor, is disabled", "auditor", "reviewer")
		exec(`UPDATE membership SET role_labels = ? WHERE actor_id = ? AND workspace_id = ?`, `["owner","auditor"]`, lead, w.WS(apitest.PA))
		check("while only lead, who moved it in, holds auditor", "auditor", "reviewer")
		exec(`UPDATE connection SET scopes = ? WHERE agent_id = ?`, `["read","write","decide"]`, w.ActorID("rev-1"))
		check("once rev-1 holds write again")
		reviewRoles(t, w, "r1", "r2", "r3", "r4")
		check("while four roles have no holder: three, the fourth counted", "r1", "r2", "r3")
		var out api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if n := out.Current.Omitted["flags.review_unheld"]; n != 1 {
			t.Errorf("omitted flags.review_unheld %d, want 1", n)
		}
	})
}

// unheldOf reads ticket key's flags.review_unheld as lead.
func unheldOf(t *testing.T, w *world, key string) []string {
	t.Helper()
	var out api.TicketGetOut
	w.lead.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Current.Flags.ReviewUnheld
}

// TestReviewUnheldSession (BAT-167): impl-1, an agent with write, claimed
// the ticket and moved it into review, and holds implementer, the review
// edge's one role. Under a review edge that takes a review by another
// session it may review what it wrote, so the flag is off; under true it
// may not, and the flag names implementer. Guard review_unheld.
func TestReviewUnheldSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, kind := range []any{true, "session"} {
			t.Run(fmt.Sprint(kind), func(t *testing.T) {
				w := newWorld(t, engine)
				w.ReviewByOtherAs(t, apitest.PA, kind)
				var made api.TicketCreateOut
				w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"), "title": "Export coupons as CSV",
					"summary": body{"goal": "The total is right."}, "assignees": []string{"impl-1", "pat"}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
				tk := made.Ticket.Key
				w.move(w.lead, tk, "ready", nil)
				w.impl.Call("claim.take", apitest.P{"key": tk}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
				w.move(w.impl, tk, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
					"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}},
					"summary": body{"expected_version": 1, "status": "Ready for review."}})
				reviewRoles(t, w, "implementer")
				want := []string{"implementer"}
				if kind == "session" {
					want = nil
				}
				if got := unheldOf(t, w, tk); !slices.Equal(got, want) {
					t.Errorf("under %v, with impl-1 its writer and implementer's one holder: review_unheld %q, want %q", kind, got, want)
				}
			})
		}
	})
}

// TestReviewUnheldArc (BAT-167): an arc reads its review roles from its
// own workflow (ForType). The arc workflow's accept out of checking takes a
// review by another, with auditor its role; the ticket workflow's review
// edge names reviewer. Nobody holds either. An arc in checking names
// auditor until pat holds it; an arc in the arc workflow's in-review, which
// no review edge leaves, has no flag. Guard review_unheld.
func TestReviewUnheldArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		reviewRoles(t, w, "reviewer")
		editConfig(t, w, func(cfg *workflow.Config) {
			arc := workflow.ArcWorkflowSeed()
			arc.States = append(arc.States, workflow.State{Name: "in-review", Category: workflow.CategoryReview, Label: "In review"})
			arc.Transitions = append(arc.Transitions, workflow.Transition{From: []string{"in-review"}, To: "checking"})
			for i, e := range arc.Transitions {
				if slices.Contains(e.From, "checking") && e.To == "done" {
					arc.Transitions[i].Guards.ReviewByOther = true
					arc.Transitions[i].Guards.AllowedRoles = []string{"auditor"}
				}
			}
			cfg.ArcWorkflow = &arc
		})
		ctx := context.Background()
		arc := func(title, state string) string {
			t.Helper()
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": title}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			n, _ := strconv.Atoi(strings.TrimPrefix(out.Ticket.Key, apitest.PA+"-"))
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
				state, w.WS(apitest.PA), n); err != nil {
				t.Fatal(err)
			}
			return out.Ticket.Key
		}
		checking := arc("Checkout redesign", "checking")
		inReview := arc("Search rewrite", "in-review")
		check := func(key, when string, want ...string) {
			t.Helper()
			if got := unheldOf(t, w, key); !slices.Equal(got, want) {
				t.Errorf("%s: review_unheld %q, want %q", when, got, want)
			}
		}
		check(checking, "an arc in checking while nobody holds auditor", "auditor")
		check(inReview, "an arc in its workflow's in-review, which no review edge leaves")
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE membership SET role_labels = ? WHERE actor_id = ? AND workspace_id = ?",
			`["auditor"]`, w.ActorID("pat"), w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		check(checking, "an arc in checking while pat holds auditor")
	})
}
