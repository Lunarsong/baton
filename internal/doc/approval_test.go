package doc_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/doc"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// approvalRead is doc.approval of proposal key on w.doc, as c reads it.
func (w *proposedWorld) approvalRead(c *apitest.Client, key string) api.DocApprovalOut {
	w.t.Helper()
	var out api.DocApprovalOut
	c.Call("doc.approval", apitest.P{"ws": apitest.PA, "doc": w.doc, "proposal": key}, nil).WantSuccess(w.t).JSON(w.t, &out)
	return out
}

// changeSet is changes as "id heading change" lines, without words.
func changeSet(changes []api.DocSectionChange) []string {
	out := []string{}
	for _, ch := range changes {
		out = append(out, ch.ID+" "+ch.Heading+" "+ch.Change)
	}
	return out
}

// TestApprovalReadAgrees (R354): doc.approval reads what approving a
// proposed edit then saves, with the approval's own code: after an
// unrelated save, a section the edit renames or moves, and nothing saved
// since, its text is the version approving saves, its version the one
// that version is applied onto, and its sections the history's diff
// between the two; it lists the versions saved since with who saved them
// and the sections they changed. When the edit's own section was saved
// since, it answers the approval's doc_changed word for word, naming the
// section, the version that changed it and who saved that. A person
// approver, the proposer and an agent approver read the same, and an
// approved proposal reads request_closed, as approving it again answers.
func TestApprovalReadAgrees(t *testing.T) {
	const (
		title    = "# Guest checkout\n\n"
		retitled = "# Guest checkout, no account\n\n"
		flow     = "## Flow\n\nPay with an account.\n\n"
		guest    = "## Flow\n\nPay as a guest.\n\n"
		card     = "## Flow\n\nPay by card.\n\n"
		receipt  = "## Receipt\n\nSent by email.\n\n"
		texted   = "## Receipt\n\nSent by text.\n\n"
		emails   = "## Emails\n\nSent by email.\n\n"
		refunds  = "## Refunds\n\nBy hand.\n\n"
		days     = "## Refunds\n\nWithin 30 days.\n\n"
		base     = title + flow + receipt + refunds
	)
	cases := []struct {
		name, proposed, want, kind, blocked string
		saves                               []string
	}{
		{name: "an unrelated save", proposed: title + guest + receipt + refunds, saves: []string{title + flow + texted + refunds},
			want: title + guest + texted + refunds, kind: "changed"},
		{name: "its own section saved", proposed: title + guest + receipt + refunds, saves: []string{title + card + receipt + refunds},
			blocked: "h2", kind: "changed"},
		{name: "a renamed section", proposed: title + flow + emails + refunds, saves: []string{title + flow + receipt + days},
			want: title + flow + emails + days, kind: "renamed"},
		{name: "a moved section", proposed: title + flow + refunds + receipt, saves: []string{retitled + flow + receipt + refunds},
			want: retitled + flow + refunds + receipt, kind: "moved"},
		{name: "nothing saved since", proposed: title + guest + receipt + refunds, want: title + guest + receipt + refunds, kind: "changed"},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		for i, tc := range cases {
			w.doc = create(t, w.lead, fmt.Sprintf("approval-%d", i), "Guest checkout", base).Doc
			bs, _ := doc.Split(base, nil, "")
			ps, _ := doc.Split(tc.proposed, bs, base)
			mine, _ := doc.Diff(base, tc.proposed, bs, ps)
			var sections []string
			for _, ch := range mine {
				sections = append(sections, ch.SectionID)
			}
			var out api.DocProposeOut
			w.propose(w.plan, 1, sections, tc.proposed, "Proposed on version 1.").WantStatus(t, http.StatusCreated).JSON(t, &out)
			for n, text := range tc.saves {
				save(t, w.lead, w.doc, int64(n+1), text)
			}
			onto := int64(1 + len(tc.saves))
			got := w.approvalRead(w.review, out.Proposal)
			if got.Proposal != out.Proposal || got.Read != 1 || got.Version != onto || got.Text != tc.want {
				t.Errorf("%s: doc.approval reads %s on version %d onto %d: %q, want %s on 1 onto %d: %q",
					tc.name, got.Proposal, got.Read, got.Version, got.Text, out.Proposal, onto, tc.want)
			}
			if !slices.ContainsFunc(got.Sections, func(ch api.DocSectionChange) bool { return ch.Change == tc.kind && ch.Words == "" }) {
				t.Errorf("%s: doc.approval's sections %v, want one %s, without words", tc.name, got.Sections, tc.kind)
			}
			for _, c := range []*apitest.Client{w.lead, w.plan} {
				if other := w.approvalRead(c, out.Proposal); other.Text != got.Text || other.Version != got.Version {
					t.Errorf("%s: another reader reads %q onto %d, want %q onto %d", tc.name, other.Text, other.Version, got.Text, got.Version)
				}
			}
			h := history(t, w.lead, w.doc)
			if len(tc.saves) == 0 {
				if len(got.Since) != 0 || got.SinceMore != 0 {
					t.Errorf("%s: since reads %+v, more %d, want none", tc.name, got.Since, got.SinceMore)
				}
			} else if len(got.Since) != len(tc.saves) || got.Since[0].Version != onto || got.Since[0].SavedBy != h.Versions[0].By || len(got.Since[0].Sections) == 0 {
				t.Errorf("%s: since reads %+v, want version %d saved by %s first, naming its sections", tc.name, got.Since, onto, h.Versions[0].By)
			}
			r := w.approve(w.review, out.Proposal, 1, tc.proposed)
			if tc.blocked != "" {
				p := r.WantProblem(t, http.StatusConflict, problem.CodeDocChanged)
				if got.Text != "" || got.Refused == nil || got.Refused.Code != p.Code || got.Refused.Detail != p.Detail || got.Refused.Fix != p.Fix {
					t.Errorf("%s: doc.approval reads %q refused %+v, want no text and the approval's %s: %q, %q", tc.name, got.Text, got.Refused, p.Code, p.Detail, p.Fix)
				}
				want := []api.DocBlock{{ID: tc.blocked, Heading: "Flow", Version: onto, SavedBy: h.Versions[0].By}}
				if !slices.Equal(got.Blocked, want) {
					t.Errorf("%s: blocked reads %+v, want %+v", tc.name, got.Blocked, want)
				}
				continue
			}
			r.WantSuccess(t)
			if last := w.lastText(); got.Refused != nil || last != got.Text {
				t.Errorf("%s: approving saved %q, doc.approval read %q (refused %+v)", tc.name, last, got.Text, got.Refused)
			}
			var diff api.DocHistoryOut
			w.lead.Call("doc.history", apitest.P{"ws": apitest.PA, "doc": w.doc, "from": fmt.Sprint(onto), "to": fmt.Sprint(onto + 1)}, nil).
				WantSuccess(t).JSON(t, &diff)
			if a, b := changeSet(got.Sections), changeSet(diff.Diff); !slices.Equal(a, b) {
				t.Errorf("%s: doc.approval's sections %v, the history's diff from %d to %d %v", tc.name, a, onto, onto+1, b)
			}
			if i == 0 {
				p := w.review.Call("doc.approval", apitest.P{"ws": apitest.PA, "doc": w.doc, "proposal": out.Proposal}, nil).
					WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
				q := w.approve(w.review, out.Proposal, 1, tc.proposed).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
				if p.Detail != q.Detail {
					t.Errorf("an approved proposal reads %q, approving it again %q", p.Detail, q.Detail)
				}
			}
		}
		w.Check(t)
	})
}

// TestApprovalReadRefused (R354): doc.approval is for whoever reads the
// proposal with proposal.get. edit-1, at the arcs permission's edit only,
// is refused as proposal.get refuses it, with the 404 of an unknown key;
// so is a read of the proposal under another document.
func TestApprovalReadRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		key := w.proposed(1, guestFlow)
		read := func(c *apitest.Client, d string) *problem.Problem {
			return c.Call("doc.approval", apitest.P{"ws": apitest.PA, "doc": d, "proposal": key}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		}
		get := w.edit.Call("proposal.get", apitest.P{"key": key}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		if p := read(w.edit, w.doc); p.Detail != get.Detail {
			t.Errorf("edit-1 is refused %q, proposal.get refuses it %q", p.Detail, get.Detail)
		}
		other := create(t, w.lead, "approval-other", "Other", proposedText).Doc
		if p := read(w.review, other); p.Detail != get.Detail {
			t.Errorf("the proposal under %s is refused %q, want %q", other, p.Detail, get.Detail)
		}
		w.approvalRead(w.review, key)
		w.Check(t)
	})
}

// TestApprovalReadUnsplit (R354): a proposal whose text no longer splits
// against its version, as a redaction of its body leaves it, reads as
// approving it on a document saved since answers: version_conflict in the
// approval's words, with no text. The body is written past the API, so the
// world is not checked.
func TestApprovalReadUnsplit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		key := w.proposed(1, guestFlow)
		save(t, w.lead, w.doc, 1, proposedText+"\n## Notes\n\nAdded.\n")
		_, number, _ := core.SplitProposalKey(key)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE proposal SET body = ? WHERE workspace_id = ? AND number = ?",
			`{"expected_version":1,"text":"redacted by lead"}`, w.WS(apitest.PA), number); err != nil {
			t.Fatal(err)
		}
		got := w.approvalRead(w.review, key)
		want := api.DocRefusal{Code: problem.CodeVersionConflict, Detail: fmt.Sprintf("%s was made against version 1; %s is at version 2.", key, w.doc),
			Fix: "Deny it, and plan-1 proposes again against version 2."}
		if got.Text != "" || got.Refused == nil || *got.Refused != want || len(got.Since) != 1 {
			t.Errorf("doc.approval reads %+v, refused %+v; want no text, refused %+v, version 2 since", got, got.Refused, want)
		}
	})
}
