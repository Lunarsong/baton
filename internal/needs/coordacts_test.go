package needs_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// doneRows returns c's Finished rows of coordinators' acts (BAT-D54 C),
// and its counts.
func doneRows(t *testing.T, c *apitest.Client) ([]api.FinishedRow, api.NeedsCounts) {
	t.Helper()
	var out api.NeedsGetOut
	c.Call("needs.get", apitest.P{"section": api.SectionFinished}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	var rows []api.FinishedRow
	for _, r := range out.Finished {
		if r.By == api.FinishedByCoordinator {
			rows = append(rows, r)
		}
	}
	return rows, out.Counts
}

// TestDoneForYou (design section 3): a coordinator's answer to a decision
// asked of pat shows in "Done for you" under FYI to pat, whom it was owed
// by, and to lead, an admin, with its undo, override, in at most 140
// characters; ann, owed nothing, sees none. Nothing in it counts toward
// the badge: Total is the counted sections' sum. With no coordinator
// named, the agent's answer is refused and nobody sees a row.
func TestDoneForYou(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		ann := w.Human("ann", apitest.Member, apitest.PA)
		dark := w.raise(w.impl, apitest.PA, "pat", nil)
		var d api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": dark}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		lc.Call("decision.answer", apitest.P{"key": dark}, body{"expected_version": d.Decision.Version, "kind": "option", "option": "A",
			"idempotency_key": w.key("answer")}).WantStatus(t, http.StatusForbidden)
		for _, c := range []*apitest.Client{w.lead, w.pat, ann} {
			if rows, _ := doneRows(t, c); len(rows) != 0 {
				t.Fatalf("no coordinator named: Done for you lists %+v", rows)
			}
		}

		var got api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		got.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)
		key := w.raise(w.impl, apitest.PA, "pat", nil)
		w.answer(lc, key)
		for _, c := range []*apitest.Client{w.lead, w.pat} {
			rows, n := doneRows(t, c)
			if len(rows) != 1 || rows[0].Object != key || rows[0].Actor != "lead-coord" || rows[0].Undo != "override" || rows[0].Workspace != apitest.PA ||
				rows[0].Reason != "Option A, Discount first" {
				t.Fatalf("Done for you lists %+v, want lead-coord's answer to %s, Option A by its label, with override", rows, key)
			}
			if want := "lead-coord answered " + key + ": Option A, Discount first"; rows[0].What != want {
				t.Fatalf("the row's words %q, want %q: the option by its label", rows[0].What, want)
			}
			if utf8.RuneCountInString(rows[0].What) > needspkg.DoneForYouText {
				t.Fatalf("a Done for you row of %d characters: %q", utf8.RuneCountInString(rows[0].What), rows[0].What)
			}
			if sum := n.Decide + n.Ratify + n.Approve + n.Answer + n.Unblock + n.Review + n.Check + n.Answers; n.Total != sum || n.Finished < 1 {
				t.Fatalf("Done for you counts toward the badge: total %d, counted sections %d, finished %d", n.Total, sum, n.Finished)
			}
		}
		// Override is offered only to a reader who may give it: pat, made
		// a viewer, may not, and is offered the decision instead.
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET access = 'viewer' WHERE actor_id = ?", w.ActorID("pat")); err != nil {
			t.Fatal(err)
		}
		if rows, _ := doneRows(t, w.pat); len(rows) != 1 || rows[0].Undo != "ticket" {
			t.Fatalf("pat, a viewer, sees %+v, want the answer with undo ticket", rows)
		}
		if rows, _ := doneRows(t, ann); len(rows) != 0 {
			t.Fatalf("ann, owed nothing, sees Done for you %+v", rows)
		}
		// lead-coord is lead's own agent: lead sees its answer once, as
		// Done for you, not again as its agent's answer under Check.
		done, _ := doneRows(t, w.lead)
		var check api.NeedsGetOut
		w.lead.Call("needs.get", apitest.P{"section": api.SectionCheck}, nil).WantStatus(t, http.StatusOK).JSON(t, &check)
		for _, s := range check.Sections {
			for _, r := range s.Checks {
				if r.ID == done[0].ID {
					t.Fatalf("lead sees lead-coord's answer twice: %s under Check besides Done for you", r.Source)
				}
			}
		}
	})
}

// TestDoneForYouOwers (design section 3; the 02 Dec ruling): a
// coordinator's approval shows in Done for you to rev, who owed the
// approval by its role, and to pip, the responsible person of the project
// the ticket sits in, though neither is an admin or the ticket's assignee;
// ann, owed nothing, sees none.
func TestDoneForYouOwers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		rev := w.HumanWithRoles("rev", apitest.Member, []string{"reviewer"}, apitest.PA)
		pip := w.Human("pip", apitest.Member, apitest.PA)
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.approveRoles("reviewer")
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}, "powers": body{"pass_roles": true}}
		})
		create := func(b body) string {
			t.Helper()
			b["idempotency_key"] = w.key("PA:create")
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		project := create(body{"type": "arc", "title": "Checkout", "assignees": []string{"pip"}})
		key := create(body{"title": "Round invoice totals", "parent": project, "summary": body{"goal": "The total is right."}})
		w.move(w.lead, key, "ready", nil)
		w.move(w.lead, key, "in-progress", nil)
		w.move(w.lead, key, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
		w.lead.ReviewFirst(t, w.pat, key, "awaiting-approval")
		w.move(w.lead, key, "awaiting-approval", nil)
		w.move(lc, key, "approved", nil)
		for who, c := range map[string]*apitest.Client{"rev": rev, "pip": pip} {
			rows, _ := doneRows(t, c)
			if len(rows) != 1 || rows[0].Ticket != key || rows[0].Actor != "lead-coord" {
				t.Fatalf("%s's Done for you lists %+v, want lead-coord's approval of %s", who, rows, key)
			}
		}
		if rows, _ := doneRows(t, ann); len(rows) != 0 {
			t.Fatalf("ann, owed nothing, sees Done for you %+v", rows)
		}
	})
}

// TestCoordinatorNotices (design section 3, Notifications): pat, whom a
// decision asked, is told of a coordinator's answer to it once, with the
// coordinator chip, in at most 160 characters; and pat's claim a
// coordinator breaks is one claim_broken row with the chip, not two. lead,
// an admin owed neither, and ann are told of neither.
func TestCoordinatorNotices(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}, "powers": body{"break_claim": true}}
		})
		key := w.raise(w.impl, apitest.PA, "pat", nil)
		w.answer(lc, key)
		tk := w.ticket(apitest.PA, "Held by pat")
		var held api.ClaimOut
		w.pat.Call("claim.take", apitest.P{"key": tk}, body{}).WantSuccess(t).JSON(t, &held)
		lc.Call("claim.break", apitest.P{"key": tk}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"reason": "Stopped for now."}).WantSuccess(t)
		var answered, broken []api.Notification
		for _, n := range notifications(t, w.pat).Notifications {
			switch n.Kind {
			case "coordinator_acted":
				answered = append(answered, n)
			case "claim_broken":
				broken = append(broken, n)
			}
		}
		if len(answered) != 1 || !answered[0].Coordinator || answered[0].Actor != "lead-coord" ||
			!strings.HasPrefix(answered[0].Text, "lead-coord (coordinator) answered "+key) || utf8.RuneCountInString(answered[0].Text) > needspkg.NotifyText {
			t.Fatalf("pat is told of lead-coord's answer to %s as %+v, want one row with the chip", key, answered)
		}
		if len(broken) != 1 || !broken[0].Coordinator || broken[0].Ticket != tk || !strings.Contains(broken[0].Text, "lead-coord (coordinator)") {
			t.Fatalf("pat is told of lead-coord's break of %s as %+v, want one claim_broken row with the chip", tk, broken)
		}
		for who, c := range map[string]*apitest.Client{"lead": w.lead, "ann": ann} {
			for _, n := range notifications(t, c).Notifications {
				if n.Coordinator || n.Kind == "coordinator_acted" {
					t.Fatalf("%s, owed nothing, is told %+v", who, n)
				}
			}
		}
	})
}

// TestFinishedCoordinatorActs (BAT-D54 C): a coordinator's Won't fix is a
// Finished row for lead, an admin, with who, what and why apart and its
// undo, reopen, while the ticket stays in Won't fix; once lead reopens it,
// the row's undo is ticket. It is not also an FYI row, and counts.finished
// counts it but counts.total never does. finished.dismiss takes its id,
// and the row leaves Finished.
func TestFinishedCoordinatorActs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}}
		})
		key := w.ticket(apitest.PA, "Export fails on leap days")
		w.move(w.lead, key, "ready", nil)
		w.move(lc, key, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate of  PA-1."}})
		rows, n := doneRows(t, w.lead)
		if len(rows) != 1 {
			t.Fatalf("lead's Finished lists %+v, want lead-coord's Won't fix", rows)
		}
		r := rows[0]
		if r.Ticket != key || r.Title != "Export fails on leap days" || r.State != "wont-fix" || r.Actor != "lead-coord" || r.Act != "wont_fix" ||
			r.To != "wont-fix" || r.Reason != "A duplicate of PA-1." || r.Undo != "reopen" || r.Read != "ticket.get" || r.Review != "" || r.SendBack || r.Reopen {
			t.Fatalf("lead's Finished row %+v, want the Won't fix of %s by lead-coord, its reason apart, with reopen", r, key)
		}
		if sum := n.Decide + n.Ratify + n.Approve + n.Answer + n.Unblock + n.Review + n.Check + n.Answers; n.Finished != 1 || n.Total != sum {
			t.Fatalf("counts: finished %d, total %d, counted sections %d; want 1 finished, outside the total", n.Finished, n.Total, sum)
		}
		var fyi api.NeedsGetOut
		w.lead.Call("needs.get", apitest.P{"section": api.SectionFYI}, nil).WantStatus(t, http.StatusOK).JSON(t, &fyi)
		for _, s := range fyi.Sections {
			for _, c := range s.Checks {
				if c.ID == r.ID {
					t.Fatalf("lead-coord's Won't fix shows in FYI too, as %s", c.Source)
				}
			}
		}
		// Reopen is offered only to a reader who may make it: kept for a
		// role lead holds none of, lead is offered the ticket instead.
		reopenRoles := func(roles []any) {
			w.editConfig(func(c map[string]any) {
				for _, tr := range c["workflow"].(map[string]any)["transitions"].([]any) {
					e := tr.(map[string]any)
					if !slices.Contains(e["from"].([]any), any("wont-fix")) {
						continue
					}
					g, _ := e["guards"].(map[string]any)
					if g == nil {
						g = map[string]any{}
						e["guards"] = g
					}
					if roles == nil {
						delete(g, "allowed_roles")
					} else {
						g["allowed_roles"] = roles
					}
				}
			})
		}
		reopenRoles([]any{"triage"})
		if rows, _ := doneRows(t, w.lead); len(rows) != 1 || rows[0].Undo != "ticket" {
			t.Fatalf("the reopen kept for triage: lead's Finished lists %+v, want undo ticket", rows)
		}
		reopenRoles(nil)
		if rows, _ := doneRows(t, w.lead); len(rows) != 1 || rows[0].Undo != "reopen" {
			t.Fatalf("the reopen open again: lead's Finished lists %+v, want undo reopen", rows)
		}
		w.move(w.lead, key, "ready", body{"reason": "Not a duplicate."})
		if rows, _ := doneRows(t, w.lead); len(rows) != 1 || rows[0].Undo != "ticket" || rows[0].State != "ready" {
			t.Fatalf("after the reopen lead's Finished lists %+v, want the row with undo ticket", rows)
		}
		var out api.FinishedDismissOut
		w.lead.Call("finished.dismiss", nil, body{"ids": []string{r.ID}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if rows, _ := doneRows(t, w.lead); out.Dismissed != 1 || len(rows) != 0 {
			t.Fatalf("finished.dismiss of %s dismissed %d and left %+v", r.ID, out.Dismissed, rows)
		}
	})
}
