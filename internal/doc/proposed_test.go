package doc_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/doc"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// proposedText is the document an edit is proposed on: h1, h2 (Flow) and
// h3 (Receipt).
const proposedText = "# Guest checkout\n\n## Flow\n\nPay with an account.\n\n## Receipt\n\nSent by email.\n"

// proposedWorld is a document lead made, with plan-1 (write) to propose,
// review-1 at the arcs permission's edit and approve, and edit-1 at edit.
type proposedWorld struct {
	*apitest.World
	t                  *testing.T
	lead               *apitest.Client
	doc                string
	plan, review, edit *apitest.Client
	keys               int
}

func newProposedWorld(t *testing.T, engine store.Engine) *proposedWorld {
	w := apitest.New(t, engine)
	return &proposedWorld{World: w, t: t, lead: w.Lead(), doc: create(t, w.Lead(), "proposed-doc", "Guest checkout", proposedText).Doc,
		plan:   w.Agent("plan-1", "box-l", "coordinator", apitest.WithScopes("read", "write")),
		review: w.Agent("review-1", "box-r", "coordinator", apitest.WithScopes("read", "write", "arcs_approve")),
		edit:   w.Agent("edit-1", "box-e", "coordinator", apitest.WithScopes("read", "write", "arcs"))}
}

func (w *proposedWorld) key(what string) string {
	w.keys++
	return fmt.Sprintf("%s-%d", what, w.keys)
}

// propose sends doc.propose as c.
func (w *proposedWorld) propose(c *apitest.Client, read int64, sections []string, text, reason string) *apitest.Response {
	w.t.Helper()
	return c.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("propose"),
		"read": read, "sections": sections, "text": text, "reason": reason})
}

// proposed is a proposal of the Flow section (h2) by plan-1 on version read.
func (w *proposedWorld) proposed(read int64, text string) string {
	w.t.Helper()
	var out api.DocProposeOut
	w.propose(w.plan, read, []string{"h2"}, text, "The Flow section names the new checkout.").
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Proposal
}

// approve sends doc.save with proposal as c, the body read and text.
func (w *proposedWorld) approve(c *apitest.Client, key string, read int64, text string) *apitest.Response {
	w.t.Helper()
	return c.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("approve"),
		"proposal": key, "expected_version": read, "text": text})
}

// state is the proposal's state, read by lead.
func (w *proposedWorld) state(key string) string {
	w.t.Helper()
	var out struct {
		Proposal struct {
			State string `json:"state"`
		} `json:"proposal"`
	}
	w.lead.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Proposal.State
}

// count is a count over the store.
func (w *proposedWorld) count(query string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.Store().W.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", query, err)
	}
	return n
}

const guestFlow = "# Guest checkout\n\n## Flow\n\nPay as a guest.\n\n## Receipt\n\nSent by email.\n"

// TestAgentApprovesDocEdit (design-docs plan, section 4; appendix A6): an
// agent approves a document's proposed edit only at the arcs permission's
// edit and approve. At edit, edit-1 is refused arcs_permission_required
// with needed approve, and the proposal stays pending; review-1's approval
// saves the text as proposed as version 2 and approves the proposal.
// Guards approval_table and proposal_floor (internal/proposal).
func TestAgentApprovesDocEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		key := w.proposed(1, guestFlow)
		p := w.approve(w.edit, key, 1, guestFlow).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if p.Extra["needed"] != "approve" {
			t.Errorf("edit-1's refusal needs %v, want approve", p.Extra["needed"])
		}
		if st := w.state(key); st != "pending" {
			t.Errorf("%s is %s after edit-1's refusal, want pending", key, st)
		}
		var ack api.DocAck
		w.approve(w.review, key, 1, guestFlow).WantSuccess(t).JSON(t, &ack)
		if ack.Version != 2 {
			t.Errorf("review-1's approval saved version %d, want 2", ack.Version)
		}
		if got := section(t, w.lead, w.doc, 2, "2").Text; got != "## Flow\n\nPay as a guest.\n\n" {
			t.Errorf("version 2's Flow: %q, want the text as proposed", got)
		}
		if st := w.state(key); st != "approved" {
			t.Errorf("%s is %s after review-1's approval, want approved", key, st)
		}
		w.Check(t)
	})
}

// TestApprovalRecordsSession (appendix A6; R201; R305): a version an
// approval saves names the proposer as who made it, and the approver, the
// approving session and the proposal, with the proposal's reason as its
// note; the history shows them once, on that version alone. review-1
// approves from a second session, which its version records; lead, a
// person, approves another, whose version records lead and no session
// (R330). Guard doc_approval_session.
func TestApprovalRecordsSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		second := w.review.SecondSession(t, "coordinator")
		first := w.proposed(1, guestFlow)
		w.approve(second, first, 1, guestFlow).WantSuccess(t)
		const card = "# Guest checkout\n\n## Flow\n\nPay as a guest, or by card.\n\n## Receipt\n\nSent by email.\n"
		other := w.proposed(2, card)
		w.approve(w.lead, other, 2, card).WantSuccess(t)

		h := history(t, w.lead, w.doc)
		if len(h.Versions) != 3 {
			t.Fatalf("history holds %d versions, want 3", len(h.Versions))
		}
		want := []api.DocVersionRow{
			{Number: 3, By: "plan-1", ApprovedBy: "lead", Proposal: other, Note: "The Flow section names the new checkout."},
			{Number: 2, By: "plan-1", ApprovedBy: "review-1", ApproverSessionID: second.SessionID, Proposal: first,
				Note: "The Flow section names the new checkout."},
			{Number: 1, By: "lead"},
		}
		for i, v := range h.Versions {
			v.At = 0
			if v != want[i] {
				t.Errorf("version %d: %+v, want %+v", v.Number, v, want[i])
			}
		}
		if second.SessionID == "" || second.SessionID == w.review.SessionID {
			t.Errorf("review-1's second session %q, its first %q: want two sessions", second.SessionID, w.review.SessionID)
		}
		w.Check(t)
	})
}

// TestDocProposalMismatch (appendix A6; R201): an approval sends the body
// as proposed. Another text from review-1, an agent, or from lead, a
// person, is refused 422 proposal_mismatch, and the proposal stays
// pending; the body as proposed is approved, closing the proposal without
// edits. Guard proposal_mismatch (internal/proposal).
func TestDocProposalMismatch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		key := w.proposed(1, guestFlow)
		const other = "# Guest checkout\n\n## Flow\n\nPay as anyone.\n\n## Receipt\n\nSent by email.\n"
		w.approve(w.review, key, 1, other).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		w.approve(w.lead, key, 1, other).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		if st := w.state(key); st != "pending" {
			t.Fatalf("%s is %s after two other bodies, want pending", key, st)
		}
		if h := history(t, w.lead, w.doc); len(h.Versions) != 1 {
			t.Errorf("history holds %d versions after two other bodies, want 1", len(h.Versions))
		}
		w.approve(w.review, key, 1, guestFlow).WantSuccess(t)
		if n := w.count(editedApprovals); n != 0 {
			t.Errorf("%d proposal.approved with edited after an exact approval, want 0", n)
		}
		// edited goes with a proposal (R334): alone it is refused, and no version is saved.
		p := w.lead.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("alone"),
			"edited": true, "expected_version": 2, "text": proposedText}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if h := history(t, w.lead, w.doc); p.Field != "edited" || len(h.Versions) != 2 {
			t.Errorf("edited without proposal: field %q, %d versions; want edited, 2", p.Field, len(h.Versions))
		}
		w.Check(t)
	})
}

// editedApprovals counts the proposal.approved events of approvals with
// edits.
const editedApprovals = `SELECT COUNT(*) FROM event WHERE type = 'proposal.approved' AND payload LIKE '%"edited":true%'`

// TestDocEditedApproval (design-docs plan, ruling 10; R330): Edit before
// approving. review-1, an agent, sending edited is refused 422
// proposal_mismatch, since an agent's approval is always exact, and the
// proposal stays pending. lead, a person, saves their own edit of plan-1's
// proposal with edited: it passes the body check, the version names
// plan-1 as its author and lead as who edited and approved it, and the
// proposal closes approved with edits. Guard proposal_mismatch
// (internal/proposal).
func TestDocEditedApproval(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		first := w.proposed(1, "# Guest checkout\n\n## Flow\n\nPay by card.\n\n## Receipt\n\nSent by email.\n")
		key := w.proposed(1, guestFlow)
		const mine = "# Guest checkout\n\n## Flow\n\nPay as a guest, by card.\n\n## Receipt\n\nSent by email.\n"
		edited := func(c *apitest.Client) *apitest.Response {
			return c.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("edited"),
				"proposal": key, "edited": true, "expected_version": 1, "text": mine})
		}
		edited(w.review).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		if st := w.state(key); st != "pending" {
			t.Fatalf("%s is %s after review-1's edited approval, want pending", key, st)
		}
		var ack api.DocAck
		edited(w.lead).WantSuccess(t).JSON(t, &ack)
		if got := section(t, w.lead, w.doc, 2, "2").Text; ack.Version != 2 || got != "## Flow\n\nPay as a guest, by card.\n\n" {
			t.Errorf("lead's edited approval saved version %d with Flow %q, want 2 with lead's text", ack.Version, got)
		}
		h := history(t, w.lead, w.doc)
		if len(h.Versions) != 2 {
			t.Fatalf("history holds %d versions, want 2", len(h.Versions))
		}
		want := api.DocVersionRow{Number: 2, By: "plan-1", ApprovedBy: "lead", Edited: true, Proposal: key, Note: "The Flow section names the new checkout."}
		v := h.Versions[0]
		v.At = 0
		if v != want {
			t.Errorf("version 2: %+v, want %+v", v, want)
		}
		if st := w.state(key); st != "approved" {
			t.Errorf("%s is %s after lead's edited approval, want approved", key, st)
		}
		if st := w.state(first); st != "pending" {
			t.Errorf("%s is %s after lead's edited approval of %s, want pending", first, st, key)
		}
		if n := w.count(editedApprovals); n != 1 {
			t.Errorf("%d proposal.approved with edited, want 1", n)
		}
		w.Check(t)
	})
}

// TestEditedApprovalStaleWords (R338): a person's edited approval with a
// stale expected_version, where no section the person's text changes
// moved, is refused version_conflict in words about the document's
// version, which the person read and edited, not the proposal's; the
// proposal stays pending.
func TestEditedApprovalStaleWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		key := w.proposed(1, guestFlow)
		save(t, w.lead, w.doc, 1, "# Guest checkout\n\n## Flow\n\nPay with an account.\n\n## Receipt\n\nSent by text.\n")
		p := w.lead.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("edited"),
			"proposal": key, "edited": true, "expected_version": 1,
			"text": "# Guest checkout\n\n## Flow\n\nPay as a guest, by card.\n\n## Receipt\n\nSent by email.\n"}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if !strings.Contains(p.Detail, "is at version 2; you sent 1") || strings.Contains(p.Detail, key) ||
			!strings.Contains(p.Fix, "carry your edits into it, and approve "+key+" again with expected_version 2") {
			t.Errorf("the refusal reads %q, fix %q: want the document's version 2, read again, not %s's", p.Detail, p.Fix, key)
		}
		if st := w.state(key); st != "pending" {
			t.Errorf("%s is %s after the refused approval, want pending", key, st)
		}
		w.Check(t)
	})
}

// TestProposeClosesAsks (R330): doc.propose calls the asks hook, once it
// is set, with the document's ticket and the sections the proposal
// changes; unset, the proposal is made without it.
func TestProposeClosesAsks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		w.proposed(1, guestFlow)
		var got [][]string
		was := doc.CloseAsks
		doc.CloseAsks = func(c *core.Cmd, ticketID string, sectionIDs []string) error {
			got = append(got, append([]string{ticketID}, sectionIDs...))
			return nil
		}
		t.Cleanup(func() { doc.CloseAsks = was })
		w.proposed(1, guestFlow)
		if len(got) != 1 || !slices.Equal(got[0][1:], []string{"h2"}) || w.count("SELECT COUNT(*) FROM document WHERE ticket_id = ?", got[0][0]) != 1 {
			t.Errorf("the asks hook was called with %q, want once with the document's ticket and h2", got)
		}
		w.Check(t)
	})
}

// TestDocChangedRefused (appendix A2; plan, section 4: Races): an edit is
// proposed on the current version, naming the sections its text changes,
// and only by an agent. An approval after a save that changed only other
// sections applies the proposal onto the saved version (R350); after one
// that changed the proposal's sections it is refused 409 doc_changed, and
// the proposal stays pending.
func TestDocChangedRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		w.propose(w.lead, 1, []string{"h2"}, guestFlow, "Mine.").WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		w.propose(w.plan, 1, []string{"h3"}, guestFlow, "Wrong section.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
		w.propose(w.plan, 1, []string{"h2"}, proposedText, "No change.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)

		applied := w.proposed(1, guestFlow)
		save(t, w.lead, w.doc, 1, "# Guest checkout\n\n## Flow\n\nPay with an account.\n\n## Receipt\n\nSent by text.\n")
		w.propose(w.plan, 1, []string{"h2"}, guestFlow, "Read before the save.").WantProblem(t, http.StatusConflict, problem.CodeDocChanged)
		w.approve(w.review, applied, 1, guestFlow).WantSuccess(t)
		const v3 = "# Guest checkout\n\n## Flow\n\nPay as a guest.\n\n## Receipt\n\nSent by text.\n"
		if got := w.lastText(); got != v3 {
			t.Errorf("version 3 reads %q, want the proposal's Flow on version 2's Receipt: %q", got, v3)
		}

		const card = "# Guest checkout\n\n## Flow\n\nPay as a guest, or by card.\n\n## Receipt\n\nSent by text.\n"
		key := w.proposed(3, card)
		save(t, w.lead, w.doc, 3, "# Guest checkout\n\n## Flow\n\nPay by card.\n\n## Receipt\n\nSent by text.\n")
		p := w.approve(w.review, key, 3, card).WantProblem(t, http.StatusConflict, problem.CodeDocChanged)
		if p.Detail == "" || !strings.Contains(p.Detail, "h2") {
			t.Errorf("doc_changed names %q, want h2", p.Detail)
		}
		if strings.Contains(p.Fix, "doc.propose") || !strings.Contains(p.Fix, "plan-1 proposes again against version 4") {
			t.Errorf("doc_changed's fix %q, want the approver's: deny it, and plan-1 proposes again against version 4", p.Fix)
		}
		if st := w.state(applied); st != "approved" {
			t.Errorf("%s is %s after its approval, want approved", applied, st)
		}
		if st := w.state(key); st != "pending" {
			t.Errorf("%s is %s after its refusal, want pending", key, st)
		}
		if h := history(t, w.lead, w.doc); len(h.Versions) != 4 {
			t.Errorf("history holds %d versions, want 4", len(h.Versions))
		}
		w.Check(t)
	})
}

// TestApprovalAppliedOnto (R350; plan, section 4: Races): approving a
// proposed edit after saves of other sections applies the proposal's
// sections onto the current version, by section id: the new version
// holds both, a section the proposal adds stays after the section before
// it, the title is section 1, and doc.history names the version it was
// applied onto. When a section the proposal changes, adds next to or
// removes was saved since, the approval is refused 409 doc_changed naming
// it, and the proposal stays pending. Guard doc_approval_merge.
func TestApprovalAppliedOnto(t *testing.T) {
	const (
		title   = "# Guest checkout\n\n"
		flow    = "## Flow\n\nPay with an account.\n\n"
		receipt = "## Receipt\n\nSent by email.\n\n"
		refunds = "## Refunds\n\nBy hand.\n"
		guest   = "## Flow\n\nPay as a guest.\n\n"
		card    = "## Flow\n\nPay by card.\n\n"
		texted  = "## Receipt\n\nSent by text.\n\n"
		days    = "## Refunds\n\nWithin 30 days.\n"
		returns = "## Returns\n\nBy post.\n\n"
		base    = title + flow + receipt + refunds
	)
	cases := []struct {
		name, proposed, want, changed string
		sections, saves               []string
	}{
		{name: "another section saved", sections: []string{"h2"}, proposed: title + guest + receipt + refunds,
			saves: []string{title + flow + texted + refunds}, want: title + guest + texted + refunds},
		{name: "two saves elsewhere", sections: []string{"h2"}, proposed: title + guest + receipt + refunds,
			saves: []string{title + flow + texted + refunds, title + flow + texted + days}, want: title + guest + texted + days},
		{name: "an added section keeps its place", sections: []string{"h5"}, proposed: title + flow + returns + receipt + refunds,
			saves: []string{title + flow + receipt + days}, want: title + flow + returns + receipt + days},
		{name: "the title is section 1", sections: []string{"h1"}, proposed: "# Guest checkout, no account\n\n" + flow + receipt + refunds,
			saves: []string{title + flow + texted + refunds}, want: "# Guest checkout, no account\n\n" + flow + texted + refunds},
		{name: "its own section saved", sections: []string{"h2"}, proposed: title + guest + receipt + refunds,
			saves: []string{title + card + receipt + refunds}, changed: "h2"},
		{name: "an added section's place removed", sections: []string{"h5"}, proposed: title + flow + receipt + returns + refunds,
			saves: []string{title + flow + refunds}, changed: "h3"},
		{name: "a removed section edited", sections: []string{"h4"}, proposed: title + flow + receipt,
			saves: []string{title + flow + receipt + days}, changed: "h4"},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		for i, tc := range cases {
			w.doc = create(t, w.lead, fmt.Sprintf("applied-%d", i), "Guest checkout", base).Doc
			var out api.DocProposeOut
			w.propose(w.plan, 1, tc.sections, tc.proposed, "Proposed on version 1.").WantStatus(t, http.StatusCreated).JSON(t, &out)
			for n, text := range tc.saves {
				save(t, w.lead, w.doc, int64(n+1), text)
			}
			r := w.approve(w.review, out.Proposal, 1, tc.proposed)
			if tc.changed != "" {
				if p := r.WantProblem(t, http.StatusConflict, problem.CodeDocChanged); !strings.Contains(p.Detail, "Sections "+tc.changed+" of") {
					t.Errorf("%s: doc_changed reads %q, want it to name %s", tc.name, p.Detail, tc.changed)
				}
				if st := w.state(out.Proposal); st != "pending" {
					t.Errorf("%s: %s is %s after its refusal, want pending", tc.name, out.Proposal, st)
				}
				continue
			}
			r.WantSuccess(t)
			onto := int64(1 + len(tc.saves))
			if got := w.lastText(); got != tc.want {
				t.Errorf("%s: version %d reads %q, want %q", tc.name, onto+1, got, tc.want)
			}
			h := history(t, w.lead, w.doc)
			if top := h.Versions[0]; top.Number != onto+1 || top.AppliedOnto != onto || top.Proposal != out.Proposal {
				t.Errorf("%s: history's top row %+v, want version %d of %s applied onto %d", tc.name, top, onto+1, out.Proposal, onto)
			}
			if h.Versions[1].AppliedOnto != 0 {
				t.Errorf("%s: a save names applied_onto %d, want none", tc.name, h.Versions[1].AppliedOnto)
			}
			if st := w.state(out.Proposal); st != "approved" {
				t.Errorf("%s: %s is %s after its approval, want approved", tc.name, out.Proposal, st)
			}
		}
		w.Check(t)
	})
}

// TestTwoApprovalsOneBase (R350, R354): two proposals read from version
// 1, approved one after the other, both stand: the second is applied onto
// the first's version, doc.approval says so first, and its since names
// the first's version as the history does: its author and its approver
// (R357). A third, of the first's section, is blocked by that version,
// named with both; once a person saves the section directly, the version
// blocking it names that person and no approver.
func TestTwoApprovalsOneBase(t *testing.T) {
	const (
		title = "# Guest checkout\n\n"
		flow  = "## Flow\n\nPay with an account.\n\n"
		guest = "## Flow\n\nPay as a guest.\n\n"
		card  = "## Flow\n\nPay by card.\n\n"
		email = "## Receipt\n\nSent by email.\n"
		text  = "## Receipt\n\nSent by text.\n"
	)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		w.doc = create(t, w.lead, "two-approvals", "Guest checkout", title+flow+email).Doc
		var a, b, c api.DocProposeOut
		w.propose(w.plan, 1, []string{"h2"}, title+guest+email, "Flow.").WantStatus(t, http.StatusCreated).JSON(t, &a)
		w.propose(w.plan, 1, []string{"h3"}, title+flow+text, "Receipt.").WantStatus(t, http.StatusCreated).JSON(t, &b)
		w.propose(w.plan, 1, []string{"h2"}, title+card+email, "Card.").WantStatus(t, http.StatusCreated).JSON(t, &c)
		w.approve(w.review, a.Proposal, 1, title+guest+email).WantSuccess(t)
		h := history(t, w.lead, w.doc)
		by, approver := h.Versions[0].By, h.Versions[0].ApprovedBy
		read := w.approvalRead(w.review, b.Proposal)
		if read.Text != title+guest+text || read.Version != 2 || len(read.Since) != 1 || read.Since[0].Version != 2 ||
			read.Since[0].SavedBy != by || approver == "" || read.Since[0].ApprovedBy != approver {
			t.Errorf("doc.approval of the second reads %+v, want both changes onto version 2, saved by %s, approved by %s", read, by, approver)
		}
		if got, want := w.approvalRead(w.review, c.Proposal).Blocked, []api.DocBlock{{ID: "h2", Heading: "Flow", Version: 2, SavedBy: by, ApprovedBy: approver}}; !slices.Equal(got, want) {
			t.Errorf("doc.approval of the third: blocked reads %+v, want %+v", got, want)
		}
		w.approve(w.review, b.Proposal, 1, title+flow+text).WantSuccess(t)
		if got := w.lastText(); got != title+guest+text {
			t.Errorf("version 3 reads %q, want both changes", got)
		}
		if top := history(t, w.lead, w.doc).Versions[0]; top.Number != 3 || top.AppliedOnto != 2 || top.Proposal != b.Proposal {
			t.Errorf("history's top row %+v, want version 3 of %s applied onto 2", top, b.Proposal)
		}
		save(t, w.lead, w.doc, 3, title+card+text)
		third := w.approvalRead(w.review, c.Proposal)
		if want := []api.DocBlock{{ID: "h2", Heading: "Flow", Version: 4, SavedBy: "lead"}}; !slices.Equal(third.Blocked, want) {
			t.Errorf("after a direct save: blocked reads %+v, want %+v", third.Blocked, want)
		}
		if s := third.Since; len(s) != 3 || s[0].Version != 4 || s[0].SavedBy != "lead" || s[0].ApprovedBy != "" || s[1].ApprovedBy != approver {
			t.Errorf("after a direct save: since reads %+v, want version 4 by lead with no approver, then 3 approved by %s", s, approver)
		}
		w.Check(t)
	})
}

// lastText is the text of the version saved last.
func (w *proposedWorld) lastText() string {
	w.t.Helper()
	var text string
	if err := w.Store().W.QueryRowContext(context.Background(), "SELECT text FROM document_version ORDER BY created_seq DESC LIMIT 1").Scan(&text); err != nil {
		w.t.Fatalf("the last version's text: %v", err)
	}
	return text
}

// TestDocAgentChecks (R316 E; R319; appendix A6): an agent's proposal
// reason that asks a person is kept and recorded in agent_check against
// the proposal, with the document's ticket, and doc.propose's answer
// carries it as a warning on reason (R330); a person's save note is never
// checked, nor is a document's text. Under agent_checks: refuse, the
// reason is refused 422 ask_as_question with the same violation. Guard
// doc_agent_check.
func TestDocAgentChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		w.Human("alice", apitest.Member, apitest.PA)
		const ask = "Totals fixed. @alice should the receipt show the old total too?"
		const asking = "# Guest checkout\n\n## Flow\n\nPay as a guest. @alice should the receipt show the old total too?\n\n## Receipt\n\nSent by email.\n"
		var out api.DocProposeOut
		w.propose(w.plan, 1, []string{"h2"}, asking, ask).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if n := w.count(`SELECT COUNT(*) FROM agent_check c JOIN proposal p ON p.id = c.object_id JOIN document d ON d.ticket_id = c.ticket_id
			WHERE c.object = 'doc_proposal' AND c.code = ? AND p.number = ?`, problem.CodeAskAsQuestion, proposalNumber(t, out.Proposal)); n != 1 {
			t.Errorf("agent_check rows for %s's reason: %d, want 1", out.Proposal, n)
		}
		if len(out.Warnings) != 1 || out.Warnings[0].Code != problem.CodeAskAsQuestion || out.Warnings[0].Field != "reason" {
			t.Errorf("doc.propose's warnings: %+v, want ask_as_question on reason", out.Warnings)
		}
		w.lead.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"expected_version": 1, "text": guestFlow, "note": ask}).WantSuccess(t)
		if n := w.count("SELECT COUNT(*) FROM agent_check"); n != 1 {
			t.Errorf("agent_check rows after lead's note and an asking text: %d, want 1", n)
		}

		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		const card = "# Guest checkout\n\n## Flow\n\nPay as a guest, or by card.\n\n## Receipt\n\nSent by email.\n"
		p := w.propose(w.plan, 2, []string{"h2"}, card, ask).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeAskAsQuestion)
		if len(p.Violations) != 1 || len(out.Warnings) != 1 || p.Violations[0].Field != "reason" || p.Violations[0].Detail != out.Warnings[0].Detail {
			t.Errorf("the refusal's violations: %+v, want the warning on reason", p.Violations)
		}
		w.Check(t)
	})
}

// proposalNumber is a proposal key's number.
func proposalNumber(t *testing.T, key string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscanf(key, "PA-P%d", &n); err != nil {
		t.Fatalf("proposal key %q: %v", key, err)
	}
	return n
}
