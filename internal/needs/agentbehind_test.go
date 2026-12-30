package needs_test

import (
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
	"baton/internal/workflow"
)

// TestAgentNotMovedRows (R382, R384): an agent's needs.get Check lists its
// own Not moved tickets at once, each with its reason, its state and the
// move it needs, and its digest's behind part says the same move; once it
// moves the ticket, both are empty. Guards needs_agent_behind and
// behind_move.
func TestAgentNotMovedRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Totals round per line")
		w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		var c api.ClaimOut
		w.impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t).JSON(t, &c)

		read := func() ([]api.CheckRow, []api.DigestRow) {
			t.Helper()
			var n api.NeedsGetOut
			w.impl.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			var d api.Digest
			w.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			var checks []api.CheckRow
			for _, s := range n.Sections {
				if s.Section == api.SectionCheck {
					checks = s.Checks
				}
			}
			return checks, d.Behind.Rows
		}
		const move = "move it to in-progress, or release it"
		checks, digest := read()
		if len(checks) != 1 || checks[0].Source != api.CheckBehind || checks[0].Ticket != key || checks[0].Code != api.BehindClaimed ||
			checks[0].State != "ready" || checks[0].Move != move || len(digest) != 1 || digest[0].Ticket != key || digest[0].Move != move {
			t.Fatalf("an agent's own Not moved ticket: needs.get %+v, digest %+v", checks, digest)
		}

		w.impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": c.Ticket}).WantSuccess(t)
		if checks, digest := read(); len(checks) != 0 || len(digest) != 0 {
			t.Fatalf("moved: needs.get %+v, digest %+v", checks, digest)
		}
	})
}

// TestAgentWorkedRowWords (R381 at the merge of 29h and 29i): an agent's own
// working_unmoved row in needs.get reads as Check reads it, naming the agent
// and the state, never the bare code; the digest's row names them too.
func TestAgentWorkedRowWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Totals round per line")
		w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": "Refunds are rows with a negative total."}).
			WantStatus(t, http.StatusCreated)

		var n api.NeedsGetOut
		w.impl.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
		var checks []api.CheckRow
		for _, s := range n.Sections {
			if s.Section == api.SectionCheck {
				checks = s.Checks
			}
		}
		var d api.Digest
		w.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		const words = "impl-1 worked on this but hasn't moved it out of Ready"
		if len(checks) != 1 || checks[0].Code != api.BehindWorking || checks[0].What != words {
			t.Fatalf("the agent's own row: %+v, want %q", checks, words)
		}
		if r := d.Behind.Rows; len(r) != 1 || r[0].Why != api.BehindWorking || r[0].By != "impl-1" || r[0].State != "Ready" {
			t.Fatalf("the digest's row: %+v", r)
		}
	})
}

// TestArcInCheckingNotApproved (BAT-269; fake clock): an arc in Checking
// still waits for its approval, though its move to done is not a person's
// alone, so a day later it is approved_unmoved to nobody.
func TestArcInCheckingNotApproved(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, _ := arcPlan(t, w, "Receipts by email", 2, true)
		w.move(w.lead, arc, "checking", nil)
		w.Advance(25 * time.Hour)
		var got api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": arc}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if b := got.Current.Flags.Behind; got.Ticket.State != "checking" || b != nil && slices.Contains(b.Reasons, api.BehindApproved) {
			t.Fatalf("an arc in %s, waiting for its approval, is flagged %+v", got.Ticket.State, b)
		}
	})
}

// TestArcApprovedAndNotClosed (BAT-269; fake clock): an arc is judged by the
// arc workflow: accepted into a state of that workflow alone, with an open
// move from it to done, it is approved_unmoved.
func TestArcApprovedAndNotClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		wf := workflow.ArcWorkflowSeed()
		done := slices.IndexFunc(wf.States, func(s workflow.State) bool { return s.Name == "done" })
		wf.States = slices.Insert(wf.States, done, workflow.State{Name: "accepted", Category: workflow.CategoryReview, Label: "Accepted"})
		wf.Transitions = append(wf.Transitions, workflow.Transition{From: []string{"accepted"}, To: "done"})
		for i := range wf.Transitions {
			if e := &wf.Transitions[i]; e.Label == "accept" {
				e.To = "accepted"
			}
		}
		w.SetConfig(apitest.PA, func(cfg map[string]any) { cfg["arc_workflow"] = wf })
		arc, _ := arcPlan(t, w, "Receipts by email", 2, true)
		w.move(w.lead, arc, "checking", nil)
		w.move(w.lead, arc, "accepted", nil)
		w.Advance(2 * time.Hour)
		var got api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": arc}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if b := got.Current.Flags.Behind; b == nil || !slices.Contains(b.Reasons, api.BehindApproved) || b.By != "impl-1" {
			t.Fatalf("an arc accepted two hours ago and not closed is flagged %+v; want approved_unmoved by impl-1", b)
		}
		var needs api.NeedsGetOut
		w.impl.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		if i := slices.IndexFunc(needs.Sections, func(s api.NeedsSection) bool {
			return slices.ContainsFunc(s.Checks, func(r api.CheckRow) bool {
				return r.Ticket == arc && r.Code == api.BehindApproved && strings.HasPrefix(r.Move, "move it to done;")
			})
		}); i < 0 {
			t.Errorf("its agent's Check has no row of it: %+v", needs.Sections)
		}
	})
}
