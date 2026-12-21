package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// finishedOf reads c's needs whole and its Finished rows, which give one
// set of counts.
func finishedOf(t *testing.T, c *apitest.Client) (api.NeedsGetOut, []api.FinishedRow) {
	t.Helper()
	var whole, rows api.NeedsGetOut
	c.CallQuery("needs.get", nil, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &whole)
	c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFinished}}, nil).WantStatus(t, http.StatusOK).JSON(t, &rows)
	if rows.Counts != whole.Counts || len(rows.Sections) != 0 {
		t.Errorf("section=finished: counts %+v, %d sections; the whole read %+v", rows.Counts, len(rows.Sections), whole.Counts)
	}
	return whole, rows.Finished
}

// TestFinished (finished_owed, finished_not_fyi, finished_uncounted): a
// ticket approved by review is a Finished row for whoever its approval was
// owed to, the lead, whose agent sent it for approval, and pat, it was
// shared with to approve; never for dee, a member it was not owed to, nor
// for an agent. The row names the review and its reviewer and offers Send
// back. It is never in the one count, and the lead, an assignee, has no
// FYI wait_satisfied row for it.
func TestFinished(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		pat := w.Human("pat", apitest.Member, apitest.PA)
		dee := w.Human("dee", apitest.Member, apitest.PA)
		key := w.ticketAt("awaiting-approval", body{"assignees": []string{"lead"}})
		w.lead.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": "share-1", "to": []string{"pat"}, "level": "approve"}).
			WantSuccess(t)
		out := w.ready(w.rev, key, nil)
		w.approvedByReview(key, out.Entry, "another agent's READY")
		for name, c := range map[string]*apitest.Client{"lead": w.lead, "pat": pat} {
			whole, rows := finishedOf(t, c)
			if n := whole.Counts; n.Finished != 1 || len(rows) != 1 {
				t.Fatalf("%s's Finished: %d counted, rows %+v; want the one", name, n.Finished, rows)
			}
			if n := whole.Counts; n.Total != n.Decide+n.Ratify+n.Approve+n.Answer+n.Unblock+n.Review+n.Check+n.Answers {
				t.Errorf("%s's one count counts Finished: %+v", name, n)
			}
			r := rows[0]
			if r.Ticket != key || r.Workspace != apitest.PA || r.Review != out.Entry || r.Reviewer == nil || r.Reviewer.Handle != "rev-2" ||
				r.State != "approved" || !r.SendBack || r.Reopen || r.ID == "" || r.At == 0 || r.Version != w.version(key) {
				t.Errorf("%s's Finished row: %+v", name, r)
			}
			for _, s := range whole.Sections {
				for _, x := range s.Checks {
					if x.Source == "wait_satisfied" && x.Ticket == key {
						t.Errorf("%s's %s holds the approval by review as wait_satisfied: %+v", name, s.Section, x)
					}
				}
			}
		}
		for name, c := range map[string]*apitest.Client{"dee": dee, "impl-1": w.impl} {
			if whole, rows := finishedOf(t, c); whole.Counts.Finished != 0 || len(rows) != 0 {
				t.Errorf("%s, owed nothing, has Finished %d: %+v", name, whole.Counts.Finished, rows)
			}
		}
		w.Check(t)
	})
}

// TestFinishedDismiss (finished_dismissed): Dismiss marks rows read for
// its person alone; it changes nothing on the ticket, no version, no
// updated_seq and no event; pat, owed the same approval, still has the
// row until dismissing all. A dismissed row sent again counts 0; an id
// that is none of the caller's rows is 404.
func TestFinishedDismiss(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		pat := w.Human("pat", apitest.Member, apitest.PA)
		key := w.ticketAt("awaiting-approval", nil)
		w.lead.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": "share-1", "to": []string{"pat"}, "level": "approve"}).
			WantSuccess(t)
		w.ready(w.rev, key, nil)
		_, rows := finishedOf(t, w.lead)
		if len(rows) != 1 {
			t.Fatalf("the lead's Finished: %+v, want one row", rows)
		}
		ticketNow := func() [3]int {
			return [3]int{int(w.version(key)), w.count("SELECT t.updated_seq FROM ticket t JOIN workspace s ON s.id = t.workspace_id WHERE s.key || '-' || CAST(t.number AS TEXT) = ?",
				key), w.count("SELECT COUNT(*) FROM event")}
		}
		before := ticketNow()
		var d api.FinishedDismissOut
		w.lead.Call("finished.dismiss", nil, body{"ids": []string{rows[0].ID}}).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Dismissed != 1 {
			t.Errorf("dismissed %d, want 1", d.Dismissed)
		}
		if after := ticketNow(); after != before {
			t.Fatalf("dismiss changed the ticket: version, updated_seq and events %v, then %v", before, after)
		}
		if whole, rows := finishedOf(t, w.lead); whole.Counts.Finished != 0 || len(rows) != 0 {
			t.Errorf("after the lead's dismiss, the lead's Finished: %d, %+v", whole.Counts.Finished, rows)
		}
		if whole, _ := finishedOf(t, pat); whole.Counts.Finished != 1 {
			t.Errorf("the lead's dismiss took pat's row: %d", whole.Counts.Finished)
		}
		w.lead.Call("finished.dismiss", nil, body{"ids": []string{rows[0].ID}}).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Dismissed != 0 {
			t.Errorf("dismissing a dismissed row again: dismissed %d, want 0", d.Dismissed)
		}
		w.lead.Call("finished.dismiss", nil, body{"ids": []string{"e1.1"}}).WantStatus(t, http.StatusNotFound)
		pat.Call("finished.dismiss", nil, body{"all": true}).WantStatus(t, http.StatusOK).JSON(t, &d)
		if whole, _ := finishedOf(t, pat); d.Dismissed != 1 || whole.Counts.Finished != 0 {
			t.Errorf("pat's dismiss all: dismissed %d, %d left", d.Dismissed, whole.Counts.Finished)
		}
		w.Check(t)
	})
}

// TestFinishedStands: a row stands while its ticket stands on the
// approval by review: sent back, it leaves Finished; done, it offers
// Reopen in place of Send back.
func TestFinishedStands(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		back, done := w.ticketAt("awaiting-approval", nil), w.ticketAt("awaiting-approval", nil)
		w.ready(w.rev, back, nil)
		w.ready(w.rev, done, nil)
		w.move(w.lead, back, "in-review", body{"reason": "The totals need another look."})
		w.walk(w.impl, done, "done")
		_, rows := finishedOf(t, w.lead)
		if len(rows) != 1 || rows[0].Ticket != done || !rows[0].Reopen || rows[0].SendBack || rows[0].State != "done" {
			t.Fatalf("the lead's Finished: %+v, want %s alone, done, with Reopen", rows, done)
		}
		w.Check(t)
	})
}

// TestFinishedOffersWhatTheMoveAllows: a row by review offers Send back,
// and once done Reopen, only to a reader whose own move would commit: not
// to one holding none of the move's allowed_roles, nor to one who now only
// reads the workspace. ticket.get's approval says the same of Send back.
func TestFinishedOffersWhatTheMoveAllows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		pat := w.HumanWithRoles("pat", apitest.Member, []string{"triage"}, apitest.PA)
		dee := w.Human("dee", apitest.Member, apitest.PA)
		back, done := w.ticketAt("awaiting-approval", nil), w.ticketAt("awaiting-approval", nil)
		for _, key := range []string{back, done} {
			w.lead.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": "share-" + key, "to": []string{"pat", "dee"}, "level": "approve"}).
				WantSuccess(t)
			w.ready(w.rev, key, nil)
		}
		w.walk(w.impl, done, "done")
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i, e := range cfg.Workflow.Transitions {
				if e.Label == "send back" && slices.Contains(e.From, "approved") || slices.Contains(e.From, "done") {
					cfg.Workflow.Transitions[i].Guards.AllowedRoles = []string{"triage"}
				}
			}
		})
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET access = 'viewer' WHERE workspace_id = ? AND actor_id = ?",
			w.WS(apitest.PA), w.ActorID("dee")); err != nil {
			t.Fatal(err)
		}
		reason := body{"reason": "The totals need another look."}
		for _, who := range []struct {
			name string
			c    *apitest.Client
			may  bool
		}{{"lead, who holds no triage", w.lead, false}, {"dee, now a viewer", dee, false}, {"pat, who holds triage", pat, true}} {
			_, rows := finishedOf(t, who.c)
			got := map[string]api.FinishedRow{}
			for _, r := range rows {
				got[r.Ticket] = r
			}
			if who.c != dee && len(got) != 2 || got[back].SendBack != who.may || got[done].Reopen != who.may {
				t.Errorf("%s: send_back %v, reopen %v of %d rows; want %v", who.name, got[back].SendBack, got[done].Reopen, len(got), who.may)
			}
			var g api.TicketGetOut
			who.c.Call("ticket.get", apitest.P{"key": back}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			if g.Approval == nil || g.Approval.SendBack != who.may {
				t.Errorf("%s: ticket.get's approval %+v; want send_back %v", who.name, g.Approval, who.may)
			}
			for key, to := range map[string]string{back: "in-review", done: "ready"} {
				if r := w.try(who.c, key, to, reason); (r.Status == http.StatusOK) != who.may {
					t.Errorf("%s: the move of %s to %s: %d %s; want it to commit: %v", who.name, key, to, r.Status, r.Body, who.may)
				}
			}
		}
	})
}

// TestSendBackGoesBack: in a workflow that lists a people-only move
// forward out of the approved state before the one back, Finished's row
// and ticket.get's approval offer the move back to where the approving
// state's reject leads, and send_back is judged on that move alone.
func TestSendBackGoesBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			wf := &cfg.Workflow
			wf.States = append(wf.States, workflow.State{Name: "releasing", Category: workflow.CategoryActive})
			wf.Transitions = append([]workflow.Transition{
				{From: []string{"approved"}, To: "releasing", Label: "release", Guards: workflow.Guards{HumanOnly: true}},
				{From: []string{"releasing"}, To: "done"},
			}, wf.Transitions...)
		})
		key := w.ticketAt("awaiting-approval", body{"assignees": []string{"lead"}})
		w.ready(w.rev, key, nil)
		check := func(may bool, to string) {
			t.Helper()
			_, rows := finishedOf(t, w.lead)
			if len(rows) != 1 || rows[0].SendBack != may || rows[0].SendBackTo != to {
				t.Errorf("Finished offers %+v; want send_back %v to %q", rows, may, to)
			}
			if a := w.get(w.lead, key, nil).Approval; a == nil || a.SendBack != may || a.SendBackTo != to {
				t.Errorf("ticket.get's approval %+v; want send_back %v to %q", a, may, to)
			}
		}
		check(true, "in-review")
		// The move back is not the lead's to make; the one forward still is.
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i, e := range cfg.Workflow.Transitions {
				if e.Label == "send back" && slices.Contains(e.From, "approved") {
					cfg.Workflow.Transitions[i].Guards.AllowedRoles = []string{"triage"}
				}
			}
		})
		check(false, "")
	})
}
