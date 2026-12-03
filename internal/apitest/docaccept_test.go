package apitest_test

import (
	"context"
	"encoding/json"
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

// The design documents' acceptance facts (design-docs plan, section 7),
// each through the API on both engines.

type docBody = map[string]any

// acceptWorld is lead and plan-1, an agent with write that raises PA-D7's
// decision for lead and proposes edits.
type acceptWorld struct {
	*apitest.World
	t          *testing.T
	lead, plan *apitest.Client
	keys       int
}

func newAcceptWorld(t *testing.T, engine store.Engine) *acceptWorld {
	w := apitest.New(t, engine)
	return &acceptWorld{World: w, t: t, lead: w.Lead(), plan: w.Agent("plan-1", "box-l", "coordinator", apitest.WithScopes("read", "write"))}
}

func (w *acceptWorld) key(what string) string {
	w.keys++
	return fmt.Sprintf("accept-%s-%d", what, w.keys)
}

func (w *acceptWorld) at(doc string) apitest.P { return apitest.P{"ws": apitest.PA, "doc": doc} }

// acceptText is the design: h1 (its title), h2 (Flow) and h3 (Receipt),
// section 3, saying what decision d decided.
func acceptText(d, receipt string) string {
	return "# Guest checkout: the design\n\nOrders without an account.\n\n## Flow\n\nPay as a guest.\n\n## Receipt\n\nAs " + d + " says, " + receipt + "\n"
}

// raise is a decision plan-1 raises for addressee, by its key.
func (w *acceptWorld) raise(addressee string) string {
	w.t.Helper()
	var out api.DecisionRaiseOut
	w.plan.Call("decision.raise", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("raise"), "kind": "technical",
		"addressee": addressee, "question": "Which receipt does a guest get?",
		"options": []any{docBody{"key": "A", "label": "Email", "explanation": "Sent by email.", "trade_off": "Needs an address"},
			docBody{"key": "B", "label": "Page", "explanation": "Shown on the page.", "trade_off": "Lost on close"}},
		"recommendation": docBody{"option": "A", "reason": "Guests keep it."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Decision.Key
}

// answer is c's answer to decision key: an option, or an override.
func (w *acceptWorld) answer(c *apitest.Client, key string, b docBody) {
	w.t.Helper()
	var d api.DecisionGetOut
	w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantSuccess(w.t).JSON(w.t, &d)
	b["expected_version"], b["idempotency_key"] = d.Decision.Version, w.key("answer")
	c.Call("decision.answer", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated)
}

// propose is plan-1's edit of section 3 on version read, by its key.
func (w *acceptWorld) propose(doc string, read int64, text string) string {
	w.t.Helper()
	var out api.DocProposeOut
	w.plan.Call("doc.propose", w.at(doc), docBody{"idempotency_key": w.key("propose"), "read": read, "sections": []string{"h3"},
		"text": text, "reason": "The receipt follows the answer given again."}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Proposal
}

// approve sends doc.save with proposal as c, on version read, with text.
func (w *acceptWorld) approve(c *apitest.Client, doc, proposal string, read int64, text string) *apitest.Response {
	w.t.Helper()
	return c.Call("doc.save", w.at(doc), docBody{"idempotency_key": w.key("approve"), "proposal": proposal, "expected_version": read, "text": text})
}

// state is the proposal's state, read by lead.
func (w *acceptWorld) state(key string) string {
	w.t.Helper()
	var out struct {
		Proposal struct {
			State string `json:"state"`
		} `json:"proposal"`
	}
	w.lead.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Proposal.State
}

// history is doc's history as lead reads it, each row's time cleared.
func (w *acceptWorld) history(doc string) []api.DocVersionRow {
	w.t.Helper()
	var h api.DocHistoryOut
	w.lead.Call("doc.history", w.at(doc), nil).WantSuccess(w.t).JSON(w.t, &h)
	for i := range h.Versions {
		h.Versions[i].At = 0
	}
	return h.Versions
}

// read is lead's doc.read of doc, of section at version when section is set.
func (w *acceptWorld) read(doc string, version int64, section string) api.DocReadOut {
	w.t.Helper()
	p := w.at(doc)
	if section != "" {
		p["section"], p["version"] = section, fmt.Sprint(version)
	}
	var r api.DocReadOut
	w.lead.Call("doc.read", p, nil).WantSuccess(w.t).JSON(w.t, &r)
	return r
}

// stale is c's doc.stale, each row as doc/section/asked_by.
func (w *acceptWorld) stale(c *apitest.Client) []string {
	w.t.Helper()
	var s api.DocStaleOut
	c.Call("doc.stale", apitest.P{"ws": apitest.PA}, nil).WantSuccess(w.t).JSON(w.t, &s)
	var rows []string
	for _, r := range s.Sections {
		rows = append(rows, r.Doc+"/"+r.Section+"/"+r.AskedBy)
	}
	slices.Sort(rows)
	return rows
}

// heard is c's FYI rows in needs.get and the mentions part of its digest.
func (w *acceptWorld) heard(c *apitest.Client) ([]api.CheckRow, api.DigestPart) {
	w.t.Helper()
	var n api.NeedsGetOut
	c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(w.t).JSON(w.t, &n)
	var d api.Digest
	c.Call("digest.get", nil, nil).WantSuccess(w.t).JSON(w.t, &d)
	if len(n.Sections) != 1 {
		w.t.Fatalf("needs.get section=fyi returns %d sections, want 1", len(n.Sections))
	}
	return n.Sections[0].Checks, d.Mentions
}

// TestDocCreateToApprovedUpdate (design-docs plan, section 7's first
// acceptance fact): plan-1 creates "Guest checkout: the design" about an
// arc, naming PA-D7, which lead has answered, in section 3; pat comments on
// section 3 naming @plan-1, who gets an FYI; lead answers PA-D7 again, so
// section 3 needs updating, and plan-1, holding no claim, is asked
// (doc.stale) and hears it (the notice on its next call and the digest's
// docs line); plan-1 proposes an edit of section 3, and its approval is
// refused own_proposal from its first session and from a second on its
// connection (one started with --name); review-1, at the arcs permission's
// edit and approve, approves; the history names plan-1 as its author and
// review-1 and its session as the approver. Guards doc_agent_ask,
// doc_notice, own_proposal and doc_approval_session.
func TestDocCreateToApprovedUpdate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newAcceptWorld(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		review := w.Agent("review-1", "box-r", "reviewer", apitest.WithScopes("read", "write", "decide", "arcs_approve"))
		var arc api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("arc"), "type": "arc",
			"title": "Guest checkout"}).WantStatus(t, http.StatusCreated).JSON(t, &arc)
		// review-1 answers PA-D7 first; lead's answer later is the one given
		// again (a person's answer is superseded only by a reversal).
		d7 := w.raise("role:reviewer")
		w.answer(review, d7, docBody{"kind": "option", "option": "A"})

		var made api.DocAck
		w.plan.Call("doc.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("doc"), "title": "Guest checkout: the design",
			"text": acceptText(d7, "the receipt is sent by email."), "about": []string{arc.Ticket.Key}}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		doc := made.Doc
		if head := w.read(doc, 0, ""); head.Version != 1 || head.Agent != "plan-1" {
			t.Fatalf("%s reads version %d, agent %q; want version 1 with plan-1 its agent", doc, head.Version, head.Agent)
		}
		if h := w.history(doc); len(h) != 1 || h[0].By != "plan-1" {
			t.Fatalf("the history %+v, want version 1 by plan-1", h)
		}

		var said api.DocCommentOut
		pat.Call("doc.comment", w.at(doc), docBody{"section": "h3", "body": "@plan-1, does a guest keep the receipt?"}).
			WantStatus(t, http.StatusCreated).JSON(t, &said)
		var mentioned int
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM document_comment_mention WHERE comment_id = ? AND actor_id = ?",
			said.ID, w.ActorID("plan-1")).Scan(&mentioned); err != nil || mentioned != 1 {
			t.Errorf("pat's comment records %d mentions of plan-1 (%v), want 1", mentioned, err)
		}
		// R365: plan-1 hears it, in its FYI with the comment's section, its
		// link and the call that opens it, and in its digest; its reply in
		// the thread clears it, and a later mention there is heard again.
		fyi, digested := w.heard(w.plan)
		if len(fyi) != 1 || fyi[0].Source != api.CheckMention || fyi[0].EntryType != "doc_comment" || fyi[0].Ticket != doc ||
			fyi[0].Object != said.ID || fyi[0].Section != "h3" || fyi[0].Actor != "pat" || fyi[0].Read != "doc.read" ||
			fyi[0].Link != "/w/PA/docs/"+doc+"#comment-"+said.ID {
			t.Fatalf("plan-1's FYI %+v; want pat's comment %s on %s's section 3, with its link and doc.read", fyi, said.ID, doc)
		}
		if m := digested; m.Count != 1 || len(m.Rows) != 1 || m.Rows[0].Ticket != doc || m.Rows[0].Comment != said.ID ||
			m.Rows[0].Section != "h3" || m.Rows[0].Read != "doc.read" || m.Call != "needs.get section=fyi" {
			t.Errorf("plan-1's digest's mentions %+v; want pat's comment %s on %s's section 3, with doc.read", m, said.ID, doc)
		}
		w.plan.Call("doc.comment", w.at(doc), docBody{"section": "h3", "reply_to": said.ID, "body": "Yes, by email."}).
			WantStatus(t, http.StatusCreated)
		if fyi, digested = w.heard(w.plan); len(fyi) != 0 || digested.Count != 0 {
			t.Errorf("after plan-1 replies, its FYI %+v and digest's mentions %+v; want neither", fyi, digested)
		}
		var again api.DocCommentOut
		pat.Call("doc.comment", w.at(doc), docBody{"section": "h3", "reply_to": said.ID, "body": "@plan-1, and a guest with no email?"}).
			WantStatus(t, http.StatusCreated).JSON(t, &again)
		if fyi, _ = w.heard(w.plan); len(fyi) != 1 || fyi[0].Object != again.ID {
			t.Errorf("plan-1's FYI %+v after pat's reply; want that reply alone, %s", fyi, again.ID)
		}
		// R366: plan-1 marks its own FYI read up to the head its needs.get
		// saw, recorded as fyi.read, and the mention clears; an earlier seq
		// moves nothing back, a seq past the head is refused, a person
		// keeps read_marker.set, and no one else's marker moves.
		var seen api.NeedsGetOut
		w.plan.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &seen)
		head := seen.Heads[apitest.PA]
		var marked api.FyiReadOut
		w.plan.Call("fyi.read", apitest.P{"ws": apitest.PA}, docBody{"seq": head}).WantSuccess(t).JSON(t, &marked)
		if !marked.Moved || marked.Seq != head || marked.EventSeq <= head {
			t.Errorf("plan-1's fyi.read to %d answers %+v; want the marker moved there, recorded as an event after it", head, marked)
		}
		if fyi, digested = w.heard(w.plan); len(fyi) != 0 || digested.Count != 0 {
			t.Errorf("after plan-1 reads its FYI, its FYI %+v and digest's mentions %+v; want neither", fyi, digested)
		}
		marked = api.FyiReadOut{}
		w.plan.Call("fyi.read", apitest.P{"ws": apitest.PA}, docBody{"seq": head - 1}).WantSuccess(t).JSON(t, &marked)
		if fyi, _ = w.heard(w.plan); marked.Moved || marked.Seq != head || marked.EventSeq != 0 || len(fyi) != 0 {
			t.Errorf("plan-1's fyi.read to %d after %d answers %+v, its FYI %+v; want the marker left at %d, nothing recorded and no row",
				head-1, head, marked, fyi, head)
		}
		w.plan.Call("fyi.read", apitest.P{"ws": apitest.PA}, docBody{"seq": head + 1000}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		pat.Call("fyi.read", apitest.P{"ws": apitest.PA}, docBody{"seq": head}).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		var others int
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM read_marker WHERE scope = 'fyi' AND actor_id <> ?",
			w.ActorID("plan-1")).Scan(&others); err != nil || others != 0 {
			t.Errorf("%d fyi markers of others (%v), want none: fyi.read marks the caller's own", others, err)
		}
		if rows := w.stale(w.plan); len(rows) != 0 {
			t.Fatalf("before the answer given again plan-1's doc.stale = %v, want nothing", rows)
		}

		w.answer(w.lead, d7, docBody{"kind": "override", "option": "B", "text": "A link in the receipt email."})
		nu := w.read(doc, 1, "h3").NeedsUpdating
		if nu == nil || len(nu.Changed) != 1 || nu.Changed[0].Name != d7 || nu.Changed[0].Change != "answered_again" ||
			nu.Changed[0].By != apitest.LeadHandle || nu.Changed[0].Replaced != "Email" || nu.Asked != "plan-1" {
			t.Fatalf("section 3 needs updating %+v; want %s answered again by lead, replacing Email, and plan-1 asked", nu, d7)
		}
		if rows := w.stale(w.plan); !slices.Equal(rows, []string{doc + "/h3/"}) {
			t.Errorf("plan-1's doc.stale = %v, want %s's section 3, Baton's ask", rows, doc)
		}
		const line = "docs: Baton asks you to update 1 section in PA (doc.stale)"
		var reply struct {
			Notices []string `json:"notices"`
		}
		if err := json.Unmarshal(w.plan.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).Body, &reply); err != nil ||
			!slices.Contains(reply.Notices, line) {
			t.Errorf("plan-1's next reply carries notices %q (%v), want %q", reply.Notices, err, line)
		}
		var digest api.Digest
		w.plan.Call("digest.get", nil, nil).WantSuccess(t).JSON(t, &digest)
		if digest.Docs != line {
			t.Errorf("plan-1's digest's docs line is %q, want %q", digest.Docs, line)
		}

		proposed := acceptText(d7, "a link in the receipt email.")
		key := w.propose(doc, 1, proposed)
		second := w.plan.SecondSession(t, "coordinator")
		for i, c := range []*apitest.Client{w.plan, second} {
			w.approve(c, doc, key, 1, proposed).WantProblem(t, http.StatusForbidden, problem.CodeOwnProposal)
			if st := w.state(key); st != "pending" {
				t.Fatalf("%s is %s after plan-1's approval from session %d, want pending", key, st, i+1)
			}
		}
		if second.SessionID == "" || second.SessionID == w.plan.SessionID {
			t.Errorf("plan-1's second session %q, its first %q: want two sessions", second.SessionID, w.plan.SessionID)
		}

		var saved api.DocAck
		w.approve(review, doc, key, 1, proposed).WantSuccess(t).JSON(t, &saved)
		if saved.Version != 2 || w.state(key) != "approved" {
			t.Fatalf("review-1's approval saved version %d, %s %s; want version 2 and the proposal approved", saved.Version, key, w.state(key))
		}
		want := []api.DocVersionRow{
			{Number: 2, By: "plan-1", ApprovedBy: "review-1", ApproverSessionID: review.SessionID, Proposal: key,
				Note: "The receipt follows the answer given again."},
			{Number: 1, By: "plan-1"},
		}
		if h := w.history(doc); !slices.Equal(h, want) || review.SessionID == "" {
			t.Errorf("the history %+v, want %+v: version 2 by plan-1, approved by review-1 from its session", h, want)
		}
		if nu := w.read(doc, 2, "h3").NeedsUpdating; nu != nil {
			t.Errorf("version 2's section 3 needs updating %+v, want none", nu)
		}
		if rows := w.stale(w.plan); len(rows) != 0 {
			t.Errorf("after the approval plan-1's doc.stale = %v, want nothing", rows)
		}
		w.Check(t)
	})
}

// TestPersonApprovesProposal (design-docs plan, section 7's second
// acceptance fact; R348): lead reviews plan-1's proposed edit side by side
// (doc.approval: the text approving would save, on the current version).
// The countdown's Undo sends nothing, so reading the edit changes nothing:
// one version, the proposal pending. A text other than the proposal's,
// sent without edited, is refused proposal_mismatch and saves nothing; the
// proposal's text saves version 2 through doc.save with the proposal, by
// plan-1 and approved by lead, with no session (R330). Guard
// proposal_mismatch.
func TestPersonApprovesProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newAcceptWorld(t, engine)
		var made api.DocAck
		before := acceptText("PA-D7", "the receipt is sent by email.")
		w.lead.Call("doc.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("doc"), "title": "Guest checkout: the design",
			"text": before}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		doc := made.Doc
		proposed := acceptText("PA-D7", "a link in the receipt email.")
		key := w.propose(doc, 1, proposed)

		var side api.DocApprovalOut
		w.lead.Call("doc.approval", apitest.P{"ws": apitest.PA, "doc": doc, "proposal": key}, nil).WantSuccess(t).JSON(t, &side)
		if side.Proposal != key || side.Read != 1 || side.Version != 1 || side.Text != proposed || side.Refused != nil {
			t.Fatalf("lead's side by side %+v; want %s on version 1, approving the proposed text", side, key)
		}
		if h := w.history(doc); len(h) != 1 || w.state(key) != "pending" {
			t.Fatalf("after lead's review the history holds %d versions and %s is %s; want 1 and pending: nothing is sent before the countdown ends", len(h), key, w.state(key))
		}

		w.approve(w.lead, doc, key, 1, before).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		if h := w.history(doc); len(h) != 1 || w.state(key) != "pending" {
			t.Fatalf("after a text other than the proposal's the history holds %d versions and %s is %s; want 1 and pending", len(h), key, w.state(key))
		}

		var saved api.DocAck
		w.approve(w.lead, doc, key, 1, proposed).WantSuccess(t).JSON(t, &saved)
		want := []api.DocVersionRow{
			{Number: 2, By: "plan-1", ApprovedBy: apitest.LeadHandle, Proposal: key, Note: "The receipt follows the answer given again."},
			{Number: 1, By: apitest.LeadHandle},
		}
		if h := w.history(doc); saved.Version != 2 || !slices.Equal(h, want) || w.state(key) != "approved" {
			t.Errorf("lead's approval saved version %d, history %+v, %s %s; want version 2 %+v and approved", saved.Version, h, key, w.state(key), want)
		}
		if got := w.read(doc, 2, "h3").Text; got != "## Receipt\n\nAs PA-D7 says, a link in the receipt email.\n" {
			t.Errorf("version 2's section 3: %q, want the text as proposed", got)
		}
		w.Check(t)
	})
}
