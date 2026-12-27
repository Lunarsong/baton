package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// abrWorld is a world with Approve by review set as on says (nil leaves
// it absent), the label security declared, an implementer and a second
// agent that never works the ticket.
type abrWorld struct {
	*world
	impl, rev *apitest.Client
}

func newABR(t *testing.T, engine store.Engine, on map[string]any) abrWorld {
	w := newWorld(t, engine)
	w.setConfig(apitest.PA, func(cfg map[string]any) {
		cfg["labels"] = []any{"security", "infra"}
		if on != nil {
			cfg["approve_by_review"] = on
		}
	})
	return abrWorld{world: w, impl: w.Agent("impl-1", "box-a", "implementer"), rev: w.Agent("rev-2", "box-r", "implementer")}
}

// ready submits a READY review of key as c and returns its answer.
func (w abrWorld) ready(c *apitest.Client, key string, extra body) api.ReviewSubmitOut {
	w.t.Helper()
	b := body{"verdict": "READY", "body": "Checked the change against its goal."}
	for k, v := range extra {
		b[k] = v
	}
	var out api.ReviewSubmitOut
	c.Call("review.submit", apitest.P{"key": key}, b).WantSuccess(w.t).JSON(w.t, &out)
	return out
}

// ticketAt is a normal ticket the implementer walked to state.
func (w abrWorld) ticketAt(state string, b body) string {
	w.t.Helper()
	if b == nil {
		b = body{}
	}
	if _, ok := b["priority"]; !ok {
		b["priority"] = "normal"
	}
	key := w.create(w.impl, apitest.PA, b)
	w.walk(w.impl, key, state)
	return key
}

func (w abrWorld) count(query string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.Store().R.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// TestApproveByReviewOff (approve_by_review_off): with the setting absent,
// another agent's READY review leaves the ticket waiting for approval,
// its approval wait open, and review.submit's answer says nothing of it.
func TestApproveByReviewOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		// Absent, and present with on false and a scope covering every ticket.
		for _, on := range []map[string]any{nil, {"on": false, "priorities": []any{}, "exclude_labels": []any{}}} {
			w := newABR(t, engine, on)
			key := w.ticketAt("awaiting-approval", nil)
			if out := w.ready(w.rev, key, nil); out.Approves != "" {
				t.Errorf("off (%v), review.submit answers approves %q", on, out.Approves)
			}
			if s := w.get(w.lead, key, nil).Ticket.State; s != "awaiting-approval" {
				t.Fatalf("off (%v), a READY review moved the ticket to %s", on, s)
			}
			if n := w.count("SELECT COUNT(*) FROM event WHERE type IN ('wait.satisfied', 'wait.cancelled')"); n != 0 {
				t.Errorf("off (%v), %d waits closed", on, n)
			}
		}
	})
}

// TestApproveByReview (approve_by_review_independent,
// approve_by_review_wait_satisfied): the implementer's own READY approves
// nothing; another agent's approves the ticket as the system, the move
// naming the review and its reviewer, and the approval wait is satisfied
// naming the review, never cancelled.
func TestApproveByReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		if out := w.ready(w.impl, key, nil); out.Approves != "no: not_independent" {
			t.Fatalf("the implementer's own READY: approves %q", out.Approves)
		}
		if out := w.ready(w.impl.SecondSession(t, "implementer"), key, nil); out.Approves != "no: not_independent" {
			t.Fatalf("the implementer's second session's READY: approves %q", out.Approves)
		}
		out := w.ready(w.rev, key, nil)
		if out.Approves != "now" {
			t.Fatalf("another agent's READY: approves %q", out.Approves)
		}
		if s := w.get(w.lead, key, nil).Ticket.State; s != "approved" {
			t.Fatalf("the ticket is %s, want approved", s)
		}
		e := w.lastEvent(key)
		if e.Type != "ticket.transitioned" || e.Actor["kind"] != "system" || e.Payload["via"] != "approve_by_review" || e.Payload["review"] != out.Entry {
			t.Fatalf("the move: %s by %v, %v", e.Type, e.Actor, e.Payload)
		}
		if r, _ := e.Payload["reviewer"].(map[string]any); r["handle"] != "rev-2" || r["kind"] != "agent" {
			t.Errorf("the move names reviewer %v", e.Payload["reviewer"])
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'wait.satisfied' AND payload LIKE ?", "%\"satisfied_by_review\":\""+out.Entry+"\"%"); n != 1 {
			t.Errorf("%d approval waits satisfied naming the review, want 1", n)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'wait.cancelled'"); n != 0 {
			t.Errorf("%d waits cancelled, want none", n)
		}
		w.Check(t)
	})
}

// TestApproveByReviewReleasedClaim (approve_by_review_independent): an
// agent that held a claim after the work began, and released it before
// its READY, is not independent.
func TestApproveByReviewReleasedClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("in-progress", nil)
		hand := func(c *apitest.Client, take bool) {
			if take {
				c.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
				w.Clock.Advance(time.Minute)
			}
			c.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "ho-" + c.Handle, "stopped_at": "Stopped at the tests."}).WantSuccess(t)
			c.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		}
		hand(w.impl, false)
		hand(w.rev, true)
		w.impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		w.walk(w.impl, key, "awaiting-approval")
		if out := w.ready(w.rev, key, nil); out.Approves != "no: not_independent" {
			t.Fatalf("the READY of an agent that held a claim since the work began: approves %q", out.Approves)
		}
	})
}

// TestApproveByReviewEarlierWorker (approve_by_review_independent): an
// agent that worked the ticket in an earlier round never approves it by
// review: one that moved it back to ready and released it before another
// agent finished it, and the first worker after a reject and another
// agent's rework. Another agent's READY then still does.
func TestApproveByReviewEarlierWorker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		other := w.Agent("imp-3", "box-c", "implementer")
		back := w.ticketAt("in-progress", nil)
		w.move(w.impl, back, "ready", nil)
		w.impl.Call("claim.release", apitest.P{"key": back}, body{})
		w.Clock.Advance(time.Minute)
		w.walk(other, back, "awaiting-approval")
		if out := w.ready(w.impl, back, nil); out.Approves != "no: not_independent" {
			t.Errorf("the READY of an agent that worked an earlier round and moved it back to ready: approves %q", out.Approves)
		}
		rejected := w.ticketAt("awaiting-approval", nil)
		w.move(w.lead, rejected, "in-review", nil)
		w.impl.Call("claim.release", apitest.P{"key": rejected}, body{})
		w.Clock.Advance(time.Minute)
		w.move(other, rejected, "in-progress", nil)
		w.walk(other, rejected, "awaiting-approval")
		if out := w.ready(w.impl, rejected, nil); out.Approves != "no: not_independent" {
			t.Errorf("the first worker's READY after a reject and another agent's rework: approves %q", out.Approves)
		}
		if out := w.ready(w.rev, rejected, nil); out.Approves != "now" {
			t.Errorf("a READY by an agent that never worked it, after the rework: approves %q", out.Approves)
		}
	})
}

// TestApproveByReviewScope (approve_by_review_scope,
// approve_by_review_scope_history): by default an urgent ticket and one
// labelled security stay with a person; so does one whose security label
// was removed before the review, and one that went back to ready, lost
// the label there and was worked again.
func TestApproveByReviewScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true, "priorities": []any{"normal", "low"}, "exclude_labels": []any{"security"}})
		urgent := w.ticketAt("awaiting-approval", body{"priority": "urgent"})
		labelled := w.ticketAt("awaiting-approval", body{"labels": []any{"security"}})
		unlabelled := w.ticketAt("in-review", body{"labels": []any{"security"}})
		w.update(w.impl, unlabelled, body{"expected_version": w.version(unlabelled), "labels": []any{}}).WantSuccess(t)
		w.walk(w.impl, unlabelled, "awaiting-approval")
		bounced := w.ticketAt("in-progress", body{"labels": []any{"security"}})
		w.move(w.impl, bounced, "ready", nil)
		w.update(w.impl, bounced, body{"labels": []any{}}).WantSuccess(t)
		w.walk(w.impl, bounced, "awaiting-approval")
		for _, key := range []string{urgent, labelled, unlabelled, bounced} {
			if out := w.ready(w.rev, key, nil); out.Approves != "no: out_of_scope" {
				t.Errorf("%s: approves %q, want out of scope", key, out.Approves)
			}
		}
	})
}

// TestApproveByReviewWindow (approve_by_review_later_verdict,
// approve_by_review_stale, approve_by_review_blocker): a READY written in
// review approves the ticket as it enters awaiting-approval, unlike
// review_by_other's window; a newer non-READY review, a changed
// head_revision and a READY review's own blocker each stop it.
func TestApproveByReviewWindow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		early := w.ticketAt("in-review", nil)
		rv := w.ready(w.rev, early, nil)
		moved := w.move(w.impl, early, "awaiting-approval", nil)
		if s := w.get(w.lead, early, nil).Ticket.State; s != "approved" {
			t.Errorf("a READY written in review: the ticket is %s on entering awaiting-approval, want approved", s)
		}
		if a := moved.ApprovedByReview; a == nil || a.Review != rv.Entry || a.Reviewer.Handle != "rev-2" || a.Reviewer.Kind != "agent" || moved.Ticket.Version != w.version(early) {
			t.Errorf("the move's answer: approved_by_review %+v at version %d, want review %s by rev-2 at %d", a, moved.Ticket.Version, rv.Entry, w.version(early))
		}
		later := w.ticketAt("in-review", nil)
		w.ready(w.rev, later, nil)
		w.lead.Call("review.submit", apitest.P{"key": later}, body{"verdict": "NOT-READY", "body": "The totals still round down."}).WantSuccess(t)
		if a := w.move(w.impl, later, "awaiting-approval", nil).ApprovedByReview; a != nil {
			t.Errorf("a move no review approved: approved_by_review %+v", a)
		}
		if s := w.get(w.lead, later, nil).Ticket.State; s != "awaiting-approval" {
			t.Errorf("a newer non-READY review: the ticket is %s, want awaiting-approval", s)
		}
		stale := w.ticketAt("in-review", nil)
		w.ready(w.rev, stale, nil)
		w.update(w.impl, stale, body{"expected_version": w.version(stale), "fields": body{"head_revision": "e7f8a9b"}}).WantSuccess(t)
		w.move(w.impl, stale, "awaiting-approval", nil)
		if s := w.get(w.lead, stale, nil).Ticket.State; s != "awaiting-approval" {
			t.Errorf("a review of an older revision: the ticket is %s, want awaiting-approval", s)
		}
		blocked := w.ticketAt("awaiting-approval", nil)
		out := w.ready(w.rev, blocked, body{"findings": []any{body{"severity": "blocker", "text": "The refund path double-counts the gift card."}}})
		if out.Approves != "no: blocker_open" {
			t.Errorf("a READY review with its own blocker: approves %q", out.Approves)
		}
	})
}

// TestApproveByReviewSendBack (approve_by_review_send_back): a person
// sends an approved ticket back to review with a reason; the review that
// approved it never approves it again, and a new READY does.
func TestApproveByReviewSendBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		w.ready(w.rev, key, nil)
		w.try(w.impl, key, "in-review", body{"reason": "The totals need another look."}).WantStatus(t, http.StatusForbidden)
		w.move(w.lead, key, "in-review", body{"reason": "The totals need another look."})
		w.move(w.impl, key, "awaiting-approval", nil)
		if s := w.get(w.lead, key, nil).Ticket.State; s != "awaiting-approval" {
			t.Fatalf("after a send back, the old READY approved it again: %s", s)
		}
		if out := w.ready(w.rev, key, nil); out.Approves != "now" {
			t.Errorf("a new READY after the send back: approves %q", out.Approves)
		}
	})
}

// TestApproveByReviewSentBackFromPast (approve_by_review_send_back): a READY
// review written in a state past approved, before the ticket is sent back
// from there, never approves it again; one written since the send back does,
// as the ticket enters its approval.
func TestApproveByReviewSentBackFromPast(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		w.setConfig(apitest.PA, withInstalling)
		key := w.ticketAt("awaiting-approval", nil)
		w.move(w.lead, key, "approved", nil)
		w.move(w.impl, key, "installing", nil)
		w.ready(w.rev, key, nil)
		w.move(w.lead, key, "in-review", body{"reason": "The totals need another look."})
		if a := w.move(w.impl, key, "awaiting-approval", nil).ApprovedByReview; a != nil {
			t.Fatalf("a READY written before the send back approved it again: %+v", a)
		}
		w.move(w.lead, key, "in-review", nil)
		rv := w.ready(w.rev, key, nil)
		w.move(w.impl, key, "awaiting-approval", nil)
		w.approvedByReview(key, rv.Entry, "a READY written since the send back")
	})
}

// approvedByReview fails unless key stands approved by review, its last
// move naming review.
func (w abrWorld) approvedByReview(key, review, why string) {
	w.t.Helper()
	if s := w.get(w.lead, key, nil).Ticket.State; s != "approved" {
		w.t.Fatalf("%s: the ticket is %s, want approved", why, s)
	}
	if e := w.lastEvent(key); e.Payload["via"] != "approve_by_review" || e.Payload["review"] != review {
		w.t.Fatalf("%s: the last move %v", why, e.Payload)
	}
}

// ticketWait adds, as the lead, a wait on key for another ticket, which
// the approve move's no_open_waits names, and returns it.
func (w abrWorld) ticketWait(key string) api.WaitAck {
	w.t.Helper()
	other := w.create(w.lead, apitest.PA, nil)
	var out api.WaitAddOut
	w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "ticket", "target": other}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Wait
}

// cancelWait cancels wt on key as the lead.
func (w abrWorld) cancelWait(key string, wt api.WaitAck) {
	w.t.Helper()
	w.lead.Call("wait.cancel", apitest.P{"key": key, "id": wt.ID}, body{"expected_version": wt.Version, "reason": "Not needed now."}).WantSuccess(w.t)
}

// TestApproveByReviewBlocker (approve_by_review_blocker): an open blocker
// finding holds a READY review back; resolving it approves the ticket in
// that command.
func TestApproveByReviewBlocker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		f := w.appendEntry(w.lead, key, body{"type": "finding", "body": "Zero-value lines round to -0.00.", "fields": body{"severity": "blocker"}})
		out := w.ready(w.rev, key, nil)
		if out.Approves != "no: blocker_open" {
			t.Fatalf("a READY under an open blocker: approves %q", out.Approves)
		}
		w.impl.Call("entry.set_state", apitest.P{"key": key, "id": f.Entry.ID}, body{"expected_version": 1, "state": "resolved",
			"resolution": body{"revision": "9c41e7a"}}).WantSuccess(t)
		w.approvedByReview(key, out.Entry, "the blocker resolved")
		w.Check(t)
	})
}

// TestApproveByReviewWaits (approve_by_review_waits): an open wait other
// than the approval's holds a READY review back; closing it approves the
// ticket in that command.
func TestApproveByReviewWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		wt := w.ticketWait(key)
		out := w.ready(w.rev, key, nil)
		if out.Approves != "no: waits_open" {
			t.Fatalf("a READY under an open wait: approves %q", out.Approves)
		}
		w.cancelWait(key, wt)
		w.approvedByReview(key, out.Entry, "the wait cancelled")
		w.Check(t)
	})
}

// TestApproveByReviewReject (approve_by_review_send_back): a review
// written before a person's reject never approves the ticket, though it
// comes back to awaiting-approval and the wait that held the review back
// closes.
func TestApproveByReviewReject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			edge(t, cfg, "in-review", "awaiting-approval")["guards"] = map[string]any{}
		})
		key := w.ticketAt("awaiting-approval", nil)
		wt := w.ticketWait(key)
		if out := w.ready(w.rev, key, nil); out.Approves != "no: waits_open" {
			t.Fatalf("a READY under an open wait: approves %q", out.Approves)
		}
		w.move(w.lead, key, "in-review", nil)
		w.move(w.impl, key, "awaiting-approval", nil)
		w.cancelWait(key, wt)
		if s := w.get(w.lead, key, nil).Ticket.State; s != "awaiting-approval" {
			t.Fatalf("a review written before the reject approved the ticket: %s", s)
		}
	})
}

// TestApproveByReviewEdgeGuards (approve_by_review_edge_guards): an
// approve move naming allowed_roles approves by review only a reviewer
// acting in one of them.
func TestApproveByReviewEdgeGuards(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			guards, _ := edge(t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any)
			guards["allowed_roles"] = []any{"reviewer"}
		})
		key := w.ticketAt("awaiting-approval", nil)
		if out := w.ready(w.rev, key, nil); out.Approves != "no: reviewer_role" {
			t.Fatalf("a reviewer outside allowed_roles: approves %q", out.Approves)
		}
		qa := w.Agent("qa-3", "box-q", "reviewer")
		out := w.ready(qa, key, nil)
		w.approvedByReview(key, out.Entry, "a reviewer in allowed_roles")
		w.Check(t)
	})
}

// TestApprovalNamesItsMaker (BAT-292): ticket.get says whether a person or
// an agent made the approve move: where the workflow opens Approve to
// agents, an agent's approval never reads as a person's.
func TestApprovalNamesItsMaker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, nil)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			for _, x := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
				if e := x.(map[string]any); e["to"] == "approved" {
					delete(e["guards"].(map[string]any), "human_only")
				}
			}
		})
		for _, c := range []struct {
			who  *apitest.Client
			want string
		}{{w.lead, "person"}, {w.impl, "agent"}} {
			key := w.ticketAt("awaiting-approval", nil)
			w.move(c.who, key, "approved", nil)
			for _, reader := range []*apitest.Client{w.lead, w.impl} {
				if a := w.get(reader, key, nil).Approval; a == nil || a.By != c.want || a.Review != "" || a.Reviewer != nil {
					t.Errorf("approved by %s, read by %s: %+v; want by %s", c.who.Handle, reader.Handle, a, c.want)
				}
			}
		}
		w.Check(t)
	})
}

// TestApproveByReviewApproval: ticket.get names the approval by review and
// offers a person Send back, never an agent; the send back names the
// review it undoes, and the ticket stands on no approval after it.
// ticket.transition_many sends several back with one reason.
func TestApproveByReviewApproval(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		if a := w.get(w.lead, key, nil).Approval; a != nil {
			t.Fatalf("before an approval: %+v", a)
		}
		out := w.ready(w.rev, key, nil)
		a := w.get(w.lead, key, nil).Approval
		if a == nil || a.By != "review" || a.Review != out.Entry || a.Reviewer == nil || a.Reviewer.Handle != "rev-2" || a.At == 0 || !a.SendBack {
			t.Fatalf("approval for the lead: %+v", a)
		}
		if a := w.get(w.impl, key, nil).Approval; a == nil || a.SendBack {
			t.Fatalf("approval for an agent: %+v, want send_back false", a)
		}
		w.move(w.lead, key, "in-review", body{"reason": "The totals need another look."})
		if e := w.lastEvent(key); e.Payload["sends_back"] != out.Entry {
			t.Fatalf("the send back names %v, want %s", e.Payload["sends_back"], out.Entry)
		}
		if a := w.get(w.lead, key, nil).Approval; a != nil {
			t.Fatalf("after the send back: %+v", a)
		}
		k1, k2 := w.ticketAt("awaiting-approval", nil), w.ticketAt("awaiting-approval", nil)
		w.ready(w.rev, k1, nil)
		w.ready(w.rev, k2, nil)
		req := body{"idempotency_key": "send-back-1", "to": "in-review", "reason": "The totals need another look.",
			"tickets": []any{body{"key": k1, "expected_version": w.version(k1)}, body{"key": k2, "expected_version": w.version(k2)}}}
		var many struct {
			Results []struct {
				Status int `json:"status"`
			} `json:"results"`
		}
		w.lead.Call("ticket.transition_many", nil, req).WantStatus(t, http.StatusOK).JSON(t, &many)
		for i, k := range []string{k1, k2} {
			if len(many.Results) != 2 || many.Results[i].Status != 200 {
				t.Fatalf("bulk send back: %+v", many.Results)
			}
			if e := w.lastEvent(k); e.Payload["reason"] != "The totals need another look." || e.Payload["sends_back"] == nil {
				t.Errorf("%s: the bulk send back %v", k, e.Payload)
			}
		}
		w.Check(t)
	})
}

// TestApprovalStands: which approval a ticket stands on, by the states it
// went through. The project rows are what its page says of its plan and its
// outcome.
func TestApprovalStands(t *testing.T) {
	basic := workflow.Basic()
	flow := basic.Workflow
	at := slices.IndexFunc(flow.States, func(s workflow.State) bool { return s.Name == "done" })
	flow.States = slices.Insert(slices.Clone(flow.States), at, workflow.State{Name: "sign-off", Category: workflow.CategoryReview, AwaitsHuman: true},
		workflow.State{Name: "installing", Category: workflow.CategoryActive})
	flow.States = slices.Insert(flow.States, 2, workflow.State{Name: "needs-answer", Category: workflow.CategoryReview, AwaitsHuman: true})
	flow.Transitions = append(slices.Clone(flow.Transitions),
		workflow.Transition{From: []string{"needs-answer"}, To: "in-progress", Label: "answer", Guards: workflow.Guards{HumanOnly: true}},
		workflow.Transition{From: []string{"needs-answer"}, To: "ready", Guards: workflow.Guards{HumanOnly: true}},
		workflow.Transition{From: []string{"sign-off"}, To: "installing", Label: "approve", Guards: workflow.Guards{HumanOnly: true}})
	tickets := workflow.Config{Workflow: flow}
	arcs := basic.ForType(basic.ArcType())
	for _, c := range []struct {
		name string
		wc   *workflow.Config
		path string
		want string
	}{
		{"approved", &tickets, "in-review awaiting-approval approved", "awaiting-approval"},
		{"gone on to done", &tickets, "awaiting-approval approved installing done", "awaiting-approval"},
		{"rejected", &tickets, "awaiting-approval in-review done", ""},
		{"sent back from where the approval led", &tickets, "awaiting-approval approved in-review done", ""},
		{"sent back from past it", &tickets, "awaiting-approval approved installing in-review done", ""},
		{"sent back through a state the workflow no longer has", &tickets, "awaiting-approval approved rollout in-review done", ""},
		{"back to its approval", &tickets, "awaiting-approval approved installing awaiting-approval", ""},
		{"back to where the approval led", &tickets, "awaiting-approval approved installing approved done", "awaiting-approval"},
		{"reopened", &tickets, "awaiting-approval approved done installing done", ""},
		{"dropped, then restored", &tickets, "awaiting-approval approved wont-fix ready done", ""},
		{"answered, then closed", &tickets, "needs-answer in-progress done", ""},
		{"waiting for a second approval", &tickets, "awaiting-approval approved sign-off", "awaiting-approval"},
		{"refused the second", &tickets, "awaiting-approval approved sign-off in-review done", ""},
		{"approved again", &tickets, "awaiting-approval approved in-review awaiting-approval approved done", "awaiting-approval"},

		{"a plan approved", arcs, "shaping plan-review building", "plan-review"},
		{"a plan sent back", arcs, "plan-review building plan-review shaping", ""},
		{"sent back to shaping", arcs, "plan-review building shaping", ""},
		{"its outcome asked for", arcs, "plan-review building checking", ""},
		{"accepted", arcs, "plan-review building checking done", "checking"},
		{"its outcome sent back", arcs, "plan-review building checking building", ""},
		{"a project reopened", arcs, "checking done building", ""},
		{"a project restored", arcs, "plan-review building dropped building", ""},
		{"a project dropped", arcs, "plan-review building dropped", "plan-review"},
	} {
		if got := ticket.StandsOn(c.wc, strings.Fields(c.path)...); got != c.want {
			t.Errorf("%s (%s): stands on the approval out of %q, want %q", c.name, c.path, got, c.want)
		}
	}
}

// TestApproveByReviewGoesOn: a ticket approved by review that goes on to a
// state of the workspace's own before done stands on its approval there, and
// the move forward names no review; one sent back from there does.
func TestApproveByReviewGoesOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		w.setConfig(apitest.PA, withInstalling)
		key := w.ticketAt("awaiting-approval", nil)
		out := w.ready(w.rev, key, nil)
		w.move(w.impl, key, "installing", nil)
		if e := w.lastEvent(key); e.Payload["sends_back"] != nil {
			t.Errorf("the move forward names %v as sent back", e.Payload["sends_back"])
		}
		if a := w.get(w.lead, key, nil).Approval; a == nil || a.Review != out.Entry || a.SendBack {
			t.Errorf("installing: approval %+v, want the review's, with no send back offered", a)
		}
		w.move(w.lead, key, "in-review", body{"reason": "The totals need another look."})
		if e := w.lastEvent(key); e.Payload["sends_back"] != out.Entry {
			t.Errorf("the send back names %v, want %s", e.Payload["sends_back"], out.Entry)
		}
		if a := w.get(w.lead, key, nil).Approval; a != nil {
			t.Errorf("sent back: approval %+v, want none", a)
		}
		done := w.ticketAt("awaiting-approval", nil)
		w.ready(w.rev, done, nil)
		w.move(w.impl, done, "done", enter("done"))
		w.move(w.lead, done, "ready", body{"reason": "It rounds down."})
		if e := w.lastEvent(done); e.Payload["sends_back"] != nil {
			t.Errorf("a reopen names %v as sent back", e.Payload["sends_back"])
		}
		w.Check(t)
	})
}

// withInstalling gives the config an open state between approved and done,
// which any member leaves for done or back to in-review.
func withInstalling(cfg map[string]any) {
	flow := cfg["workflow"].(map[string]any)
	states := flow["states"].([]any)
	at := slices.IndexFunc(states, func(s any) bool { return s.(map[string]any)["name"] == "done" })
	flow["states"] = slices.Insert(states, at, any(map[string]any{"name": "installing", "label": "Installing", "category": "active"}))
	flow["transitions"] = append(flow["transitions"].([]any),
		map[string]any{"from": []any{"approved"}, "to": "installing"},
		map[string]any{"from": []any{"installing"}, "to": "done"},
		map[string]any{"from": []any{"installing"}, "to": "in-review"})
}

// TestApproveByReviewCurrentView: ticket.get view=current carries the
// approval by review as the full read does, and neither carries it once a
// person sends the ticket back.
func TestApproveByReviewCurrentView(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		out := w.ready(w.rev, key, nil)
		current := url.Values{"view": {"current"}}
		if a := w.get(w.lead, key, current).Approval; a == nil || a.By != "review" || a.Review != out.Entry || !a.SendBack {
			t.Fatalf("view=current's approval: %+v", a)
		}
		w.move(w.lead, key, "in-review", body{"reason": "The totals need another look."})
		for _, q := range []url.Values{nil, current} {
			if a := w.get(w.lead, key, q).Approval; a != nil {
				t.Fatalf("ticket.get?%s after the send back: %+v", q.Encode(), a)
			}
		}
		w.Check(t)
	})
}

// TestApproveByReviewCoordinator (the design's coordinator case): a
// coordinator is judged as any agent is. Its READY on a ticket it worked
// approves nothing; on one it never worked it approves, with its
// review_moves power off.
func TestApproveByReviewCoordinator(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		coord := w.Agent("coord-1", "box-k", "implementer")
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["coordinators"] = map[string]any{"agents": []any{"coord-1"}, "powers": map[string]any{"review_moves": false}}
		})
		worked := w.create(coord, apitest.PA, body{"priority": "normal"})
		w.walk(coord, worked, "awaiting-approval")
		if out := w.ready(coord, worked, nil); out.Approves != "no: not_independent" {
			t.Fatalf("the coordinator's READY on a ticket it worked: approves %q", out.Approves)
		}
		key := w.ticketAt("awaiting-approval", nil)
		out := w.ready(coord, key, nil)
		w.approvedByReview(key, out.Entry, "the coordinator's READY on a ticket it never worked")
		w.Check(t)
	})
}

// TestApproveByReviewDecisionAnswer (approve_by_review_waits): a decision
// that blocks the ticket holds a READY review back; answering it approves
// the ticket in that command.
func TestApproveByReviewDecisionAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newABR(t, engine, map[string]any{"on": true})
		key := w.ticketAt("awaiting-approval", nil)
		var dec api.DecisionRaiseOut
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "technical", "addressee": "lead",
			"question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         body{"blocks": []string{key}}}).WantStatus(t, http.StatusCreated).JSON(t, &dec)
		out := w.ready(w.rev, key, nil)
		if out.Approves != "no: waits_open" {
			t.Fatalf("a READY under an open decision: approves %q", out.Approves)
		}
		var d api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": dec.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		w.lead.Call("decision.answer", apitest.P{"key": dec.Decision.Key}, body{"expected_version": d.Decision.Version, "kind": "option",
			"option": "A", "idempotency_key": "answer-1"}).WantStatus(t, http.StatusCreated)
		w.approvedByReview(key, out.Entry, "the decision answered")
		w.Check(t)
	})
}
