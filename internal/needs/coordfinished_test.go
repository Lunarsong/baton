package needs_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rowOf is the one Finished row of coordinators' acts c has whose object
// or ticket is key; it fails on none or several.
func rowOf(t *testing.T, c *apitest.Client, key string) api.FinishedRow {
	t.Helper()
	rows, _ := doneRows(t, c)
	var got []api.FinishedRow
	for _, r := range rows {
		if r.Object == key || r.Object == "" && r.Ticket == key {
			got = append(got, r)
		}
	}
	if len(got) != 1 {
		t.Fatalf("Finished lists %d rows for %s, want 1: %+v", len(got), key, rows)
	}
	return got[0]
}

// TestFinishedApprovedMove (BAT-30 C2 fold, M2): a coordinator's approval
// of a proposed Won't fix is one row, which names the move it made: the
// ticket, its title, its state now, the state it moved to and why, and the
// move's own undo, Reopen, for a reader who may make it. The move has no
// row of its own.
func TestFinishedApprovedMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		s := &soak{world: w, t: t,
			lc: w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
			nc: w.Agent("night-coord", "box-n", "dispatcher", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
		}
		s.name(nil)
		// No goal: Basic's reopen into ready asks for one.
		key := s.create("Old coupon banner", body{"summary": body{}})
		p := s.propose(w.coord, key)
		s.approveProposal(s.nc, p).WantStatus(t, http.StatusOK)

		r := rowOf(t, w.lead, p)
		if r.Act != "proposal_approved" || r.Ticket != key || r.Title != "Old coupon banner" || r.State != "wont-fix" || r.To != "wont-fix" ||
			r.Reason != "A duplicate." || r.Undo != "reopen" || r.Version == 0 {
			t.Fatalf("the approval's row %+v; want %s, its title, wont-fix now and moved to, the reason, and Reopen", r, key)
		}
		if !strings.Contains(r.What, key) || !strings.Contains(r.What, "wont-fix") {
			t.Fatalf("the approval's words %q name neither %s nor the state it moved to", r.What, key)
		}
		rows, _ := doneRows(t, w.lead)
		for _, x := range rows {
			if x.Ticket == key && x.Object != p {
				t.Fatalf("the approved move has a row of its own: %+v", x)
			}
		}

		// Reopened, the Won't fix no longer stands: Open the ticket.
		w.move(w.lead, key, "ready", body{"reason": "Still wanted.", "summary": body{"goal": "The banner is gone.", "expected_version": 1}})
		if r := rowOf(t, w.lead, p); r.Undo != "ticket" || r.State != "ready" {
			t.Fatalf("after the reopen, the approval's row %+v; want state ready and undo ticket", r)
		}
	})
}

// TestFinishedProposalState (BAT-30 C2 fold, M2): a denied proposal's row
// shows the proposal's state in Now.
func TestFinishedProposalState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		s := &soak{world: w, t: t,
			lc: w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
		}
		s.name(nil)
		p := s.propose(w.coord, s.create("Receipt font", nil))
		s.lc.Call("proposal.deny", apitest.P{"key": p}, body{"idempotency_key": s.key("deny"), "reason": "Not this quarter."}).WantStatus(t, http.StatusOK)
		if r := rowOf(t, w.lead, p); r.Act != "proposal_denied" || r.State != "denied" {
			t.Fatalf("the deny's row %+v; want the proposal's state, denied", r)
		}
	})
}

// TestFinishedGuardPassed (BAT-30 C2 fold, L1): a move a coordinator made
// past a guard a person confirms names the guard it passed: a full
// column, or the review by someone else.
func TestFinishedGuardPassed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		s := &soak{world: w, t: t,
			lc: w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
			nc: w.Agent("night-coord", "box-n", "dispatcher", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
		}
		w.ReviewByOther(t, apitest.PA)
		s.name(nil)
		unreviewed := s.create("Unreviewed", nil, "pat")
		w.move(w.lead, unreviewed, "ready", nil)
		w.move(w.lead, unreviewed, "in-progress", nil)
		w.move(w.lead, unreviewed, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
		w.editConfig(func(c map[string]any) { c["columns"] = body{"in-progress": body{"wip": 1}} })
		busy := s.create("Already in progress", nil)
		w.move(w.lead, busy, "ready", nil)
		w.move(w.lead, busy, "in-progress", nil)
		full := s.create("One too many", nil, "pat")
		w.move(w.lead, full, "ready", nil)
		s.claim(s.nc, full)
		s.try(s.nc, full, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		s.try(s.nc, full, "in-progress", body{"confirm_wip": true}).WantStatus(t, http.StatusOK)
		s.try(s.lc, unreviewed, "awaiting-approval", body{"confirm_review": true}).WantStatus(t, http.StatusOK)

		if r := rowOf(t, w.lead, full); !slices.Equal(r.Passed, []string{"full_column"}) {
			t.Fatalf("the move past the full column: %+v, want passed [full_column]", r)
		}
		if r := rowOf(t, w.lead, unreviewed); !slices.Equal(r.Passed, []string{"review"}) {
			t.Fatalf("the move past the review: %+v, want passed [review]", r)
		}
	})
}

// TestFinishedApprovedNoMove: a coordinator's approval of a proposal that
// moves no ticket says what it approved, a focus change here, with no
// ticket and the proposal's key and state; an approved move names its move
// and has no such line.
func TestFinishedApprovedNoMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		scopes := apitest.WithScopes("read", "write", "decide", "propose", "arcs")
		s := &soak{world: w, t: t, lc: w.Agent("lead-coord", "box-c", "planner", scopes), nc: w.Agent("night-coord", "box-n", "dispatcher", scopes)}
		s.name(nil)
		arc := s.create("Gift cards at the till", body{"type": "arc"})
		focus := body{"expected_version": 0, "next": []body{{"arc": arc}}}
		var out api.ProposalCreateOut
		s.lc.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": s.key("focus"), "operation": "focus.change",
			"params": map[string]string{}, "reason": "Next up.", "body": focus}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		p := out.Proposal.Key
		focus["proposal"], focus["idempotency_key"] = p, s.key("approve")
		s.nc.Call("focus.change", apitest.P{"ws": apitest.PA}, focus).WantStatus(t, http.StatusOK)
		if r := rowOf(t, w.lead, p); r.Act != "proposal_approved" || r.Ticket != "" || r.State != "approved" ||
			r.Approved != "Set PA's focus: Now none; Next "+arc+"; paused none" {
			t.Fatalf("the approval's row %+v; want what it approved, the focus with %s next", r, arc)
		}
		mv := s.propose(w.coord, s.create("Old coupon banner", nil))
		s.approveProposal(s.nc, mv).WantStatus(t, http.StatusOK)
		if r := rowOf(t, w.lead, mv); r.Approved != "" || r.To != "wont-fix" {
			t.Fatalf("an approved move's row %+v; want its move, with approved empty", r)
		}
	})
}
