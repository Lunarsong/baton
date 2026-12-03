package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcApprovalOwedByApprovers (arcs plan, sections 3 and 4; R188; guard
// arc_approval_owed): an arc in Plan review or Checking has an approval
// wait owed by the arcs approvers. needs.get counts it under Approve for a
// person at edit and not for one at propose; the digest lists it among the
// owed rows of an agent at edit and approve and not of one at edit. A send
// back cancels it, the approving move satisfies it, re-entering Plan
// review opens a new one, and Checking's Accept into Done satisfies its
// own.
func TestArcApprovalOwedByApprovers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("shaping", "Checkout redesign")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		ops := w.Human("ops-1", apitest.Member, apitest.PA)
		w.setArcs("ops-1", "propose")
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		editor := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))

		waits := func() string {
			t.Helper()
			rows, err := w.Store().R.QueryContext(context.Background(), `SELECT w.target, w.state, COALESCE(w.owed_by, '') FROM wait w
				JOIN ticket t ON t.id = w.ticket_id WHERE w.workspace_id = ? AND t.type = 'arc' AND w.kind = 'approval' ORDER BY w.created_seq`,
				w.WS(apitest.PA))
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []string
			for rows.Next() {
				var target, state, by string
				if err := rows.Scan(&target, &state, &by); err != nil {
					t.Fatal(err)
				}
				out = append(out, target+" "+state+" "+by)
			}
			return strings.Join(out, "; ")
		}
		approve := func(c *apitest.Client) int {
			t.Helper()
			var out api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"fields": {"counts"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Counts.Approve
		}
		owed := func(c *apitest.Client) bool {
			t.Helper()
			var d api.Digest
			c.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			for _, r := range d.Owed.Rows {
				if r.Ticket == arc {
					return true
				}
			}
			return false
		}

		w.move(w.lead, arc, "plan-review", nil)
		if got := waits(); got != "plan-review open arcs_approvers" {
			t.Fatalf("after the plan's submission: %q, want one open wait owed by arcs_approvers", got)
		}
		for _, c := range []struct {
			who  *apitest.Client
			want int
		}{{w.lead, 1}, {dev, 1}, {ops, 0}} {
			if got := approve(c.who); got != c.want {
				t.Errorf("%s's needs.get: approve %d, want %d", c.who.Handle, got, c.want)
			}
		}
		// The arc's approval row is told by its owing party, not by its
		// state's name (R257's G6; R279, B-B3).
		var needs api.NeedsGetOut
		w.lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		var rowParty []string
		for _, s := range needs.Sections {
			for _, r := range s.Rows {
				if r.Kind == "approval" && r.Ticket == arc {
					rowParty = append(rowParty, s.Section+" "+r.OwedBy)
				}
			}
		}
		if got := strings.Join(rowParty, "; "); got != "approve arcs_approvers" {
			t.Errorf("lead's needs.get rows for %s: %q, want approve owed by arcs_approvers", arc, got)
		}
		if !owed(approver) {
			t.Errorf("the digest of an agent at edit and approve does not list %s as owed", arc)
		}
		if owed(editor) {
			t.Errorf("the digest of an agent at edit lists %s as owed", arc)
		}

		w.move(w.lead, arc, "shaping", body{"reason": "The plan leaves out refunds."})
		w.move(w.lead, arc, "plan-review", nil)
		w.move(approver, arc, "building", nil)
		w.move(w.lead, arc, "checking", nil)
		w.move(approver, arc, "done", nil)
		want := "plan-review cancelled arcs_approvers; plan-review satisfied arcs_approvers; checking satisfied arcs_approvers"
		if got := waits(); got != want {
			t.Errorf("after a send-back, an approval and an acceptance: %q, want %q", got, want)
		}
		if got := approve(dev); got != 0 {
			t.Errorf("dev-1's needs.get after the acceptance: approve %d, want 0", got)
		}
	})
}
