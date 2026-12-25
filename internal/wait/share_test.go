package wait_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/wait"
)

// approveRow is c's Approve row for ticket key under needs.get (owed.list,
// by me), or nil.
func (w *world) approveRow(c *apitest.Client, key string) *api.OwedRow {
	w.t.Helper()
	var page api.OwedListOut
	c.CallQuery("owed.list", nil, url.Values{"dir": {"by"}, "party": {"me"}, "limit": {"200"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &page)
	for i, r := range page.Rows {
		if r.Ticket == key && r.Section == api.SectionApprove {
			return &page.Rows[i]
		}
	}
	return nil
}

// TestApprovalShare (R406 part 4): whom an approval is owed by shares it,
// to approve (one who may already make the move comes to owe it: "for
// you, shared by lead") or to weigh in (each leans to approve or send
// back with a line, "lead asks your view" until they do, and may not
// make the move: 403 weigh_in_only); the leanings are read by name on
// the wait and close with the move; a share to approve never takes
// someone the move does not admit. Guards approval_share_who,
// approval_share_owes, approval_share_may, approval_weigh_in_only and
// approval_lean_row.
func TestApprovalShare(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, apitest.PA)
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "awaiting-approval")
		if ws := w.waits(tk, "open"); len(ws) != 1 || w.getWait(tk, ws[0].ID).ClosesWhen != "closes with the move out of Awaiting approval" {
			t.Fatalf("the approval's wait does not say when it closes, by the state's label: %+v", ws)
		}
		share := func(c *apitest.Client, key, level string, to ...string) *apitest.Response {
			t.Helper()
			return c.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": w.key("share"), "to": to, "level": level})
		}
		lean := func(c *apitest.Client, how, line string) *apitest.Response {
			t.Helper()
			return c.Call("approval.lean", apitest.P{"key": tk}, body{"idempotency_key": w.key("lean"), "lean": how, "line": line})
		}
		// Owed by lead, impl-1's responsible person, who sent it; pat,
		// who may approve it, neither owes it nor sent it.
		share(w.pat, tk, "weigh_in", "dee").WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		share(w.lead, tk, "approve", "rev-1").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		// To approve: pat comes to owe it, shared by lead.
		var out api.ApprovalShareOut
		share(w.lead, tk, "approve", "pat").WantStatus(t, http.StatusOK).JSON(t, &out)
		if strings.Join(out.Added, ",") != "pat" || strings.Join(out.OwedBy, ",") != "lead,pat" {
			t.Fatalf("the share to approve: %+v", out)
		}
		if r := w.approveRow(w.pat, tk); r == nil || r.SharedBy != "lead" || r.For != "you" || r.Lean {
			t.Fatalf("pat's Approve row after the share: %+v", r)
		}
		// To weigh in: pat owes it already, so is left out.
		share(w.lead, tk, "weigh_in", "dee", "ines", "pat").WantStatus(t, http.StatusOK).JSON(t, &out)
		if strings.Join(out.Added, ",") != "dee,ines" || strings.Join(out.WeighsIn, ",") != "dee,ines" || strings.Join(out.OwedBy, ",") != "lead,pat" {
			t.Fatalf("the share to weigh in: %+v", out)
		}
		// dee may not make the move, though any person may approve it.
		w.try(dee, tk, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
		if r := w.approveRow(dee, tk); r == nil || !r.Lean || r.SharedBy != "lead" {
			t.Fatalf("dee's Approve row after the share: %+v", r)
		}
		// Her board marks it lean, the weigh-in, not approve, the move she
		// is refused, and names no decision (lean_on): the lean is on its
		// approval; pat's, who owes it, approve (review 38d, F1). Guard
		// owed_lean.
		if cards, _ := w.boardOwed(dee); cards[tk] != api.OwedLean {
			t.Errorf("dee's board marks %s %q; want lean", tk, cards[tk])
		}
		if cards, _ := w.boardOwed(w.pat); cards[tk] != api.SectionApprove {
			t.Errorf("pat's board marks %s %q; want approve", tk, cards[tk])
		}
		// dee leans, then changes her mind; ines leans; pat, who owes it,
		// does not.
		lean(dee, "approve", "The totals match.").WantStatus(t, http.StatusOK)
		var l api.ApprovalLeanOut
		lean(dee, "send_back", "The rounding rule is not in the tests.").WantStatus(t, http.StatusOK).JSON(t, &l)
		if l.Replaced != "approve" || l.Lean != "send_back" {
			t.Errorf("dee's second leaning: %+v", l)
		}
		lean(ines, "approve", "").WantStatus(t, http.StatusOK)
		lean(w.pat, "approve", "").WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		if r := w.approveRow(dee, tk); r != nil {
			t.Errorf("dee has leaned, yet her row stays: %+v", r)
		}
		// Whoever approves reads the leanings by name.
		id := w.waits(tk, "open")[0].ID
		v := w.getWait(tk, id)
		var got []string
		for _, x := range v.Leanings {
			got = append(got, x.By+":"+x.Lean+":"+x.Line)
		}
		if strings.Join(got, "|") != "dee:send_back:The rounding rule is not in the tests.|ines:approve:" || len(v.Shared) != 3 {
			t.Fatalf("wait.get: shared %+v, leanings %v", v.Shared, got)
		}
		// Every check holds while the approval is open: the shares' and
		// leanings' events name the ticket, which they raised.
		w.Check(t)
		// pat approves; the leanings close with the move.
		w.move(w.pat, tk, "approved", nil)
		lean(ines, "send_back", "").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if r := w.approveRow(dee, tk); r != nil {
			t.Errorf("after the move dee's row stays: %+v", r)
		}

		// An approving edge naming roles: only their holders may approve,
		// so a share to approve takes no one else.
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			edgeOf(t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any)["allowed_roles"] = []any{"owner"}
		})
		t2 := w.ticket(w.impl, nil)
		w.walk(t2, "awaiting-approval")
		p := share(w.lead, t2, "approve", "pat").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		if !strings.Contains(p.Detail, "A move out of Awaiting approval is ") {
			t.Errorf("a share with one who may not approve: %q; want the state named by its label", p.Detail)
		}
		if p.WhoCan == nil || strings.Join(p.WhoCan.Roles, ",") != "owner" {
			t.Errorf("who may approve: %+v", p.WhoCan)
		}
		share(w.lead, t2, "approve", "role:designer").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		w.Check(t)

		// The check rebuilds the shares and leanings from their events: a
		// row they do not rebuild is reported, a share's level or a
		// leaning's line changed behind them.
		ctx := context.Background()
		tamper := func(what, do, undo string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, do); err != nil {
				t.Fatal(err)
			}
			if err := wait.ReplayApprovalShares(ctx, w.Store().R); err == nil || !strings.Contains(err.Error(), id) {
				t.Errorf("%s: the check says %v", what, err)
			}
			if _, err := w.Store().W.ExecContext(ctx, undo); err != nil {
				t.Fatal(err)
			}
		}
		tamper("dee's share made approve", "UPDATE shared_with SET level = 'approve' WHERE subject = 'approval' AND party = 'dee'",
			"UPDATE shared_with SET level = 'weigh_in' WHERE subject = 'approval' AND party = 'dee'")
		tamper("dee's line changed", "UPDATE leaning SET line = 'The totals match.' WHERE subject = 'approval' AND line <> ''",
			"UPDATE leaning SET line = 'The rounding rule is not in the tests.' WHERE subject = 'approval' AND line <> ''")
		if err := wait.ReplayApprovalShares(ctx, w.Store().R); err != nil {
			t.Errorf("the check after the rows are put back: %v", err)
		}

		// A person asked to weigh in on an approval counts it in needs.get's
		// Approve as "lead asks your view", never only on the quiet line of
		// approvals they may give (BAT-201): an admin whose role label is
		// none of the workspace's, and a member labelled owner.
		for _, c := range []struct {
			who, handle string
			access      apitest.Access
			label       string
		}{
			{"an admin labelled admin", "dee", apitest.Admin, "admin"},
			{"a member labelled owner", "ines", apitest.Member, "owner"},
		} {
			w := newWorld(t, engine)
			p := w.HumanWithRoles(c.handle, c.access, []string{c.label}, apitest.PA)
			tk := w.ticket(w.impl, nil)
			w.walk(tk, "awaiting-approval")
			w.lead.Call("approval.share", apitest.P{"key": tk}, body{"idempotency_key": w.key("share"), "to": []string{c.handle}, "level": "weigh_in"}).
				WantStatus(t, http.StatusOK)
			var out api.NeedsGetOut
			p.CallQuery("needs.get", nil, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, s := range out.Sections {
				if s.Section != api.SectionApprove {
					continue
				}
				for _, r := range s.Rows {
					got = append(got, fmt.Sprintf("%s lean=%v shared_by=%s owed_by=%s", r.Ticket, r.Lean, r.SharedBy, r.OwedBy))
				}
				got = append(got, fmt.Sprintf("count=%d others=%d", s.Count, s.Others))
			}
			lean := tk + " lean=true shared_by=lead owed_by=" + c.handle
			if fmt.Sprint(got) != fmt.Sprint([]string{lean, "count=1 others=0"}) || out.Counts.Approve != 1 {
				t.Errorf("%s: needs.get's Approve: %q, counted %d; want %s, counted", c.who, got, out.Counts.Approve, lean)
			}
			w.Check(t)
		}
	})
}

// TestApprovalInView (R406 part 4; guard approval_in_view): ticket.get's
// current-state view carries the open approval's part, who owes it whole,
// its shares and its leanings, as wait.get gives them, so the ticket page
// draws its approval call from the one read; the part goes with the move.
// It is the ticket's own: another ticket's older open approval is not it.
func TestApprovalInView(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		w.walk(w.ticket(w.impl, nil), "awaiting-approval")
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "awaiting-approval")
		w.lead.Call("approval.share", apitest.P{"key": tk}, body{"idempotency_key": w.key("share"), "to": []string{"dee"}, "level": "weigh_in"}).WantStatus(t, http.StatusOK)
		dee.Call("approval.lean", apitest.P{"key": tk}, body{"idempotency_key": w.key("lean"), "lean": "approve", "line": "The totals match."}).WantStatus(t, http.StatusOK)
		view := func() *api.CurrentApproval {
			t.Helper()
			var out api.TicketGetOut
			w.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Current.Approval
		}
		id := w.waits(tk, "open")[0].ID
		whole := w.getWait(tk, id)
		a := view()
		if a == nil {
			t.Fatal("ticket.get?view=current has no approval part")
		}
		if a.Wait != id || a.OwedBy.Party != whole.OwedBy.Party || strings.Join(a.OwedBy.Actors, ",") != strings.Join(whole.OwedBy.Actors, ",") ||
			len(a.Shared) != 1 || a.Shared[0] != whole.Shared[0] || len(a.Leanings) != 1 || a.Leanings[0] != whole.Leanings[0] {
			t.Fatalf("the view's approval part %+v; wait.get has %+v", a, whole)
		}
		w.move(w.lead, tk, "approved", nil)
		if a := view(); a != nil {
			t.Errorf("after the move the view keeps the approval part %+v", a)
		}
	})
}
