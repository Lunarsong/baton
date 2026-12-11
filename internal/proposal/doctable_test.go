package proposal_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// docWorld is a proposal world with an arc to propose a focus against and
// the agents a document's edit meets (design documents, section 4): plan-1
// proposes (write and arcs_propose, never propose), review-1 approves at
// the arcs permission's edit and approve, edit-1 holds edit only, and
// write-2 is a person with write.
type docWorld struct {
	*world
	arc                string
	doc                string
	plan, review, edit *apitest.Client
	writer, viewer     *apitest.Client
}

func newDocWorld(t *testing.T, engine store.Engine) *docWorld {
	t.Helper()
	w := newWorld(t, engine)
	var ack api.DocAck
	w.lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "doc-table-doc", "title": "Guest checkout",
		"text": "# Guest checkout\n\n## Flow\n\nPay with an account.\n"}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
	return &docWorld{world: w, arc: w.arcs(1)[0], doc: ack.Doc,
		plan:   w.Agent("plan-1", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_propose")),
		review: w.Agent("review-1", "box-r", "coordinator", apitest.WithScopes("read", "write", "arcs_approve")),
		edit:   w.Agent("edit-1", "box-e", "coordinator", apitest.WithScopes("read", "write", "arcs")),
		writer: w.Human("write-2", apitest.Member, apitest.PA),
		viewer: w.Human("view-3", apitest.Viewer, apitest.PA)}
}

// docProposal makes a pending proposal of doc.save on the world's document
// by c with doc.propose (R325): its Flow section, h2, as a guest's
// checkout. Its proposal.created is doc.propose's, so the world's replay
// check runs on it.
func (w *docWorld) docProposal(c *apitest.Client) string {
	w.t.Helper()
	w.keys++
	var out api.DocProposeOut
	c.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": fmt.Sprintf("doc-proposal-%d", w.keys),
		"read": 1, "sections": []string{"h2"}, "text": "# Guest checkout\n\n## Flow\n\nPay as a guest.\n",
		"reason": "The Flow section names the new checkout."}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Proposal
}

// approve sends doc.save naming the proposal, with a body other than the
// one proposed: an approver the table admits gets 422 proposal_mismatch
// from the body check, after the floor and own_proposal.
func (w *docWorld) approve(c *apitest.Client, key string) *apitest.Response {
	w.t.Helper()
	return c.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc},
		body{"proposal": key, "expected_version": 1, "text": "# Guest checkout\n\nAnother text.\n"})
}

// mayApprove reads the proposal as c: whether c reads it, and its
// may_approve.
func (w *docWorld) mayApprove(c *apitest.Client, key string) (read, may bool) {
	w.t.Helper()
	r := c.Call("proposal.get", apitest.P{"key": key}, nil)
	if r.Status == http.StatusNotFound {
		return false, false
	}
	var out struct {
		Proposal struct {
			Operation  string `json:"operation"`
			MayApprove bool   `json:"may_approve"`
		} `json:"proposal"`
	}
	r.WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	if out.Proposal.Operation != "doc.save" {
		w.t.Errorf("%s reads %s as %q, want doc.save", c.Handle, key, out.Proposal.Operation)
	}
	return true, out.Proposal.MayApprove
}

// owed lists the proposals in c's Approve rows of needs.get.
func (w *docWorld) owed(c *apitest.Client) []string {
	w.t.Helper()
	var n api.NeedsGetOut
	c.Call("needs.get", nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &n)
	var keys []string
	for _, s := range n.Sections {
		for _, r := range s.Rows {
			if r.Kind == "proposal" && s.Section == api.SectionApprove {
				keys = append(keys, r.Object)
			}
		}
	}
	return keys
}

// quiet lists the proposals under c's Approve quiet line (R406): those c
// may approve that another person owes.
func (w *docWorld) quiet(c *apitest.Client) []string {
	w.t.Helper()
	var n api.NeedsGetOut
	c.CallQuery("needs.get", nil, url.Values{"section": {"approve"}, "others": {"true"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &n)
	var keys []string
	for _, s := range n.Sections {
		for _, r := range s.Rows {
			if r.Kind == "proposal" {
				keys = append(keys, r.Object)
			}
		}
	}
	return keys
}

// TestProposalLines: a document's edit says which document it changes, by
// its title, then its key and the version it is at now, on proposal.get,
// on proposal.list and on needs.get's Approve row, and both rows name the
// document for a link to its review; needs.get's row of any other proposal
// says what approving it does, and why apart, never its operation's name.
// A title past 80 characters is cut; a config change names what it changes.
func TestProposalLines(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newDocWorld(t, engine)
		key := w.docProposal(w.plan)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		config := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		agent := w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "coord-2"})
		lines := func(n int) map[string]string {
			return map[string]string{key: fmt.Sprintf(`Change to the document "Guest checkout" (%s, now version %d)`, w.doc, n),
				config: "Change PA's config: labels", agent: "Create the agent coord-2"}
		}
		check := func(want map[string]string) {
			t.Helper()
			var list api.ProposalListOut
			w.lead.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			listed := map[string]api.ProposalRow{}
			for _, r := range list.Proposals {
				listed[r.Key] = r
			}
			owed := map[string]api.OwedRow{}
			for _, others := range []string{"false", "true"} {
				var n api.NeedsGetOut
				w.lead.CallQuery("needs.get", nil, url.Values{"section": {"approve"}, "others": {others}}, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
				for _, s := range n.Sections {
					for _, r := range s.Rows {
						owed[r.Object] = r
					}
				}
			}
			for k, line := range want {
				doc := ""
				if k == key {
					doc = w.doc
				}
				if v := w.get(w.lead, k); v.What != line {
					t.Errorf("proposal.get %s: %q, want %q", k, v.What, line)
				}
				if r := listed[k]; r.What != line || r.Doc != doc {
					t.Errorf("proposal.list %s: %q of %q, want %q of %q", k, r.What, r.Doc, line, doc)
				}
				if r := owed[k]; r.What != line || r.Doc != doc || r.Reason == "" {
					t.Errorf("needs.get %s: %q of %q because %q, want %q of %q with its reason", k, r.What, r.Doc, r.Reason, line, doc)
				}
			}
		}
		check(lines(1))
		w.lead.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"expected_version": 1, "text": "# Guest checkout\n\nPay here.\n"}).WantStatus(t, http.StatusOK)
		check(lines(2))
	})
}

// TestDocProposalApprovers (design documents, section 4; R316 C; guard
// approval_table): the approval table admits doc.save's proposal at the
// arcs permission's edit and approve for an agent, and at write for a
// person on the web; an agent at edit is refused arcs_permission_required
// with needed approve. Who reads it, its may_approve and needs.get's
// Approve rows follow the same row; a viewer, edit-1 and coord-1 see none.
// proposal.create of doc.save is refused 400 by its operation enum (R325).
func TestDocProposalApprovers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newDocWorld(t, engine)
		key := w.docProposal(w.plan)

		w.approve(w.review, key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		w.approve(w.writer, key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		w.approve(w.lead, key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		p := w.approve(w.edit, key).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if p.Extra["needed"] != "approve" || p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "write-2") {
			t.Errorf("edit-1's refusal: needed %v, who_can %+v; want approve, naming write-2", p.Extra["needed"], p.WhoCan)
		}
		w.approve(w.coord, key).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)

		for _, c := range []struct {
			who       *apitest.Client
			read, may bool
		}{{w.review, true, true}, {w.writer, true, true}, {w.lead, true, true}, {w.edit, false, false}, {w.coord, false, false}, {w.viewer, false, false}} {
			if read, may := w.mayApprove(c.who, key); read != c.read || may != c.may {
				t.Errorf("%s reads %s: %v, may_approve %v; want %v, %v", c.who.Handle, key, read, may, c.read, c.may)
			}
		}
		var list api.ProposalListOut
		w.review.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Proposals) != 1 || list.Proposals[0].Key != key {
			t.Errorf("review-1's proposal.list: %+v; want %s", list.Proposals, key)
		}
		// plan-1's responsible person lead owes it (R406); write-2, a person
		// who may approve it, has it on Approve's quiet line; review-1, an
		// agent, keeps every proposal it may approve.
		for _, c := range []struct {
			who         *apitest.Client
			owed, quiet bool
		}{{w.review, true, false}, {w.writer, false, true}, {w.lead, true, false}, {w.edit, false, false}, {w.coord, false, false}, {w.viewer, false, false}} {
			if got := slices.Contains(w.owed(c.who), key); got != c.owed {
				t.Errorf("%s's Approve rows hold %s: %v, want %v", c.who.Handle, key, got, c.owed)
			}
			if got := slices.Contains(w.quiet(c.who), key); got != c.quiet {
				t.Errorf("%s's Approve quiet line holds %s: %v, want %v", c.who.Handle, key, got, c.quiet)
			}
		}

		w.propose(w.coord, apitest.PA, "doc.save", map[string]string{"doc": w.doc},
			body{"expected_version": 1, "text": "# Guest checkout\n"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
	})
}

// TestOwnProposalRefused (R316 D, BAT-D52; guard own_proposal): no session
// of the agent that proposed a document's edit approves it, a second
// session on its connection (one started with --name) included, while
// another agent at edit and approve is admitted. The proposer reads its
// proposal with may_approve false, and its Approve rows leave it out.
func TestOwnProposalRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newDocWorld(t, engine)
		lead := w.Agent("lead-a", "box-n", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		key := w.docProposal(lead)

		w.approve(lead, key).WantProblem(t, http.StatusForbidden, problem.CodeOwnProposal)
		w.approve(lead.SecondSession(t, "coordinator"), key).WantProblem(t, http.StatusForbidden, problem.CodeOwnProposal)
		w.approve(w.review, key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)

		// plan-1, at write without edit and approve, hears own_proposal too,
		// not a level it could never use on its own edit.
		mine := w.docProposal(w.plan)
		w.approve(w.plan, mine).WantProblem(t, http.StatusForbidden, problem.CodeOwnProposal)

		if read, may := w.mayApprove(lead, key); !read || may {
			t.Errorf("lead-a reads its own %s: %v, may_approve %v; want read, false", key, read, may)
		}
		if owed := w.owed(lead); slices.Contains(owed, key) || !slices.Contains(owed, mine) {
			t.Errorf("lead-a's Approve rows: %v; want %s and not its own %s", owed, mine, key)
		}
		if owed := w.owed(w.review); !slices.Contains(owed, key) || !slices.Contains(owed, mine) {
			t.Errorf("review-1's Approve rows: %v; want %s and %s", owed, key, mine)
		}
		if st := w.get(w.lead, key).State; st != "pending" {
			t.Errorf("%s is %s after the refusals, want pending", key, st)
		}

		// focus.change keeps no own-proposal refusal (R316): lead-a's own
		// focus proposal passes to the body check.
		fk := w.proposed(lead, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": w.arc}}})
		lead.Call("focus.change", apitest.P{"ws": apitest.PA}, body{"proposal": fk, "expected_version": 0, "next": []body{}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
	})
}

// TestDocProposalWithdraw (design documents, section 2; R316; guard
// doc_proposal_write): a doc.save proposal is a write's. Its proposer, at
// write without propose, withdraws it, and while that connection lives
// the proposal is not "proposer gone"; once the connection is revoked, it
// is.
func TestDocProposalWithdraw(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newDocWorld(t, engine)
		key, kept := w.docProposal(w.plan), w.docProposal(w.plan)
		if g := w.get(w.lead, key); g.ProposerGone {
			t.Errorf("%s reads proposer gone while plan-1 holds write", key)
		}
		var out api.ProposalWithdrawOut
		w.plan.Call("proposal.withdraw", apitest.P{"key": key}, body{"expected_version": 1, "reason": "Superseded"}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if st := w.get(w.lead, key).State; st != "withdrawn" {
			t.Errorf("%s is %s after plan-1's withdrawal", key, st)
		}

		w.lead.Call("connection.revoke", apitest.P{"id": w.plan.ConnectionID}, body{"reason": "Retired"}).WantStatus(t, http.StatusOK)
		if g := w.get(w.lead, kept); !g.ProposerGone {
			t.Errorf("%s does not read proposer gone once plan-1's connection is revoked", kept)
		}
		w.approve(w.review, kept).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		w.Check(t)
	})
}
