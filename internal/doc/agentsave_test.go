package doc_test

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

// agentsSave turns ws's agents_may_save_docs on or off, as admin.
func agentsSave(t *testing.T, admin *apitest.Client, ws string, on bool) {
	t.Helper()
	var cfg api.ConfigGetOut
	admin.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	cfg.Config.AgentsMaySaveDocs = &on
	admin.Call("config.change", apitest.P{"ws": ws}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
}

// saveAs sends doc.save on version expected of PA's document as c, with no
// proposal.
func (w *proposedWorld) saveAs(c *apitest.Client, expected int64, text, note string) *apitest.Response {
	w.t.Helper()
	return c.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc},
		body{"idempotency_key": w.key("save"), "expected_version": expected, "text": text, "note": note})
}

// TestAgentSavesWhereOn (BAT-D118): with agents_may_save_docs on, an
// agent's doc.save with no proposal saves the next version: one doc.saved
// by the agent in its session, and a version naming it as its author with
// no approver, session or proposal, wherever a version's author is read. A
// proposal that waits stays waiting, proposing still works, and a person
// restores the version before. Guard doc_agent_save.
func TestAgentSavesWhereOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		waiting := w.proposed(1, guestFlow)
		agentsSave(t, w.lead, apitest.PA, true)
		if st := w.state(waiting); st != "pending" {
			t.Fatalf("turning the setting on left %s %s, want pending", waiting, st)
		}

		receipt := strings.Replace(proposedText, "Sent by email.", "Shown on the page.", 1)
		var ack api.DocAck
		w.saveAs(w.edit, 1, receipt, "The receipt is on the page.").WantSuccess(t).JSON(t, &ack)
		if ack.Version != 2 || ack.EventSeq == 0 {
			t.Fatalf("edit-1's save answered %+v, want version 2 and its event", ack)
		}
		if n := w.count(`SELECT COUNT(*) FROM event e JOIN actor a ON a.id = e.actor_id WHERE e.type = 'doc.saved' AND e.seq = ?
			AND a.handle = 'edit-1' AND e.actor_session_id = ?`, ack.EventSeq, w.edit.SessionID); n != 1 {
			t.Errorf("%d doc.saved by edit-1 in its session, want 1", n)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'doc.saved'"); n != 2 {
			t.Errorf("%d doc.saved in all, want lead's and edit-1's", n)
		}

		if h := history(t, w.lead, w.doc); len(h.Versions) != 2 || h.Versions[0].At == 0 ||
			h.Versions[0] != (api.DocVersionRow{Number: 2, By: "edit-1", At: h.Versions[0].At, Note: "The receipt is on the page."}) {
			t.Errorf("history %+v, want version 2 by edit-1 with its note alone", h.Versions)
		}
		var head api.DocReadOut
		w.lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": w.doc}, nil).WantSuccess(t).JSON(t, &head)
		if head.Version != 2 || head.SavedBy != "edit-1" {
			t.Errorf("the head: version %d saved by %q, want 2 by edit-1", head.Version, head.SavedBy)
		}
		var page api.DocListOut
		w.lead.Call("doc.list", apitest.P{"ws": apitest.PA, "author": "edit-1"}, nil).WantSuccess(t).JSON(t, &page)
		if len(page.Docs) != 1 || page.Docs[0].Key != w.doc {
			t.Errorf("doc.list author=edit-1: %+v, want %s", page.Docs, w.doc)
		}
		var since api.DocApprovalOut
		w.lead.Call("doc.approval", apitest.P{"ws": apitest.PA, "doc": w.doc, "proposal": waiting}, nil).WantSuccess(t).JSON(t, &since)
		if len(since.Since) != 1 || since.Since[0].SavedBy != "edit-1" || since.Refused != nil {
			t.Errorf("doc.approval of %s: since %+v, refused %+v; want edit-1's version 2", waiting, since.Since, since.Refused)
		}

		// A comment on the section it saved, and a person's restore.
		w.lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("comment"), "section": "h3",
			"body": "Which page?"}).WantSuccess(t)
		w.lead.Call("doc.restore", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("restore"),
			"expected_version": 2, "of": 1}).WantSuccess(t)
		if h := history(t, w.lead, w.doc); h.Versions[0].By != apitest.LeadHandle || h.Versions[0].RestoreOf != 1 {
			t.Errorf("after the restore, %+v, want lead's of version 1", h.Versions[0])
		}

		// Proposing still works, and the first still waits for a person.
		if st := w.state(waiting); st != "pending" {
			t.Errorf("after the save %s is %s, want pending", waiting, st)
		}
		w.propose(w.edit, 3, []string{"h3"}, receipt, "The receipt moves to the page.").WantStatus(t, http.StatusCreated)
		w.approve(w.lead, waiting, 1, guestFlow).WantSuccess(t)
		if h := history(t, w.lead, w.doc); h.Versions[0].By != "plan-1" || h.Versions[0].ApprovedBy != apitest.LeadHandle || h.Versions[0].Proposal != waiting {
			t.Errorf("after the approval, %+v, want plan-1's approved by lead", h.Versions[0])
		}
		w.Check(t)
	})
}

// TestAgentSaveRefusedOff (BAT-D118): off, as it is when absent, an
// agent's doc.save is refused human_only, naming doc.propose, and saves
// nothing; so is a save sent after the setting is turned off since the
// agent's read, and one where only another workspace's is on. Guard
// doc_agent_save.
func TestAgentSaveRefusedOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		refused := func(when string) {
			t.Helper()
			for _, c := range []*apitest.Client{w.plan, w.review} {
				p := w.saveAs(c, 1, guestFlow, "Guests pay.").WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
				if !strings.Contains(p.Fix, "doc.propose") || p.WhoCan == nil {
					t.Errorf("%s: %s's refusal %q, who_can %+v; want doc.propose named", when, c.Handle, p.Fix, p.WhoCan)
				}
			}
			if h := history(t, w.lead, w.doc); len(h.Versions) != 1 {
				t.Errorf("%s: %d versions, want lead's alone", when, len(h.Versions))
			}
		}
		refused("absent")
		agentsSave(t, w.lead, apitest.PB, true)
		refused("on in PB alone")
		agentsSave(t, w.lead, apitest.PA, true)
		var head api.DocReadOut
		w.plan.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": w.doc}, nil).WantSuccess(t).JSON(t, &head)
		agentsSave(t, w.lead, apitest.PA, false)
		refused("turned off since the read")
		w.Check(t)
	})
}

// TestAgentSaveRefusedOn (BAT-D118): with the setting on in both
// workspaces, every other rule of a save holds: a token without write, a
// connection's own token, an agent or a document of another workspace, a
// version since saved or left out, a text that does not split, edited with
// no proposal, and a restore. A proposal's own agent still cannot approve
// it, whatever its level.
func TestAgentSaveRefusedOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		agentsSave(t, w.lead, apitest.PA, true)
		agentsSave(t, w.lead, apitest.PB, true)
		elsewhere := w.Agent("else-1", "box-o", "implementer", apitest.OnWorkspaces(apitest.PB), apitest.WithScopes("read", "write"))
		read := w.Agent("read-1", "box-a", "implementer", apitest.WithScopes("read"))
		proposes := w.Agent("ideas-1", "box-i", "implementer", apitest.WithScopes("read", "propose", "arcs_approve"))

		w.saveAs(read, 1, guestFlow, "").WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		w.saveAs(proposes, 1, guestFlow, "").WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		if r := w.saveAs(w.plan.Connection(), 1, guestFlow, ""); r.Status != http.StatusForbidden && r.Status != http.StatusUnauthorized {
			t.Errorf("a connection token's save: %d %s, want a refusal", r.Status, r.Body)
		}
		w.saveAs(elsewhere, 1, guestFlow, "").WantStatus(t, http.StatusNotFound)
		// plan-1, a member of PA, through a connection and session of PB alone.
		inPB := w.Agent("plan-1", "box-x", "coordinator", apitest.OnWorkspaces(apitest.PB), apitest.WithScopes("read", "write"))
		if r := w.saveAs(inPB, 1, guestFlow, ""); r.Status < 400 {
			t.Errorf("plan-1's save through a PB connection: %d %s, want a refusal", r.Status, r.Body)
		}
		elsewhere.Call("doc.save", apitest.P{"ws": apitest.PB, "doc": w.doc}, body{"idempotency_key": w.key("save"), "expected_version": 1,
			"text": guestFlow}).WantStatus(t, http.StatusNotFound)
		w.plan.Call("doc.restore", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("restore"), "expected_version": 1,
			"of": 1}).WantStatus(t, http.StatusForbidden)
		w.saveAs(w.plan, 1, guestFlow+strings.Repeat("\n## More\n\nText.\n", 64), "").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
		w.plan.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("save"), "expected_version": 1,
			"text": guestFlow, "edited": true}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.plan.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": w.doc}, body{"idempotency_key": w.key("save"), "text": guestFlow}).
			WantStatus(t, http.StatusPreconditionRequired)

		// An agent's own proposal stays another's to approve.
		var own api.DocProposeOut
		w.propose(w.review, 1, []string{"h2"}, guestFlow, "Guests pay.").WantStatus(t, http.StatusCreated).JSON(t, &own)
		for _, c := range []*apitest.Client{w.review, w.review.SecondSession(t, "coordinator")} {
			w.approve(c, own.Proposal, 1, guestFlow).WantProblem(t, http.StatusForbidden, problem.CodeOwnProposal)
		}
		w.approve(w.plan, own.Proposal, 1, guestFlow).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if st := w.state(own.Proposal); st != "pending" {
			t.Errorf("%s is %s, want pending", own.Proposal, st)
		}
		if h := history(t, w.lead, w.doc); len(h.Versions) != 1 {
			t.Fatalf("after the refusals, %d versions, want lead's alone", len(h.Versions))
		}

		// One version saves once: a second save on it is a conflict.
		w.saveAs(w.plan, 1, guestFlow, "").WantSuccess(t)
		w.saveAs(w.edit, 1, proposedText, "").WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		w.Check(t)
	})
}

// TestAgentSaveClosesAsks (BAT-D118): an agent's own save of a section it
// is asked to update closes the ask, as its proposal does, and clears the
// section's mark; its save of another section leaves the ask open, and so
// does another agent's. Guard doc_agent_save_asks.
func TestAgentSaveClosesAsks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		agentsSave(t, w.lead, apitest.PA, true)
		other := w.Agent("write-2", "box-w", "implementer", apitest.WithScopes("read", "write"))
		d1 := w.raise()
		text := staleText(d1, "nothing")
		doc := w.create(w.plan, text)
		w.answer(d1)
		w.lead.Call("doc.ask", apitest.P{"ws": apitest.PA, "doc": doc}, body{"idempotency_key": w.key("ask"), "agent": "plan-1",
			"sections": []string{"h3"}, "note": "The receipt changed."}).WantStatus(t, http.StatusCreated)
		wants := func(when string, want ...string) {
			t.Helper()
			if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, sorted(want...)) {
				t.Errorf("%s plan-1's doc.stale = %v, want %v", when, rows, want)
			}
		}
		saves := func(c *apitest.Client, read int64, old, next string) {
			t.Helper()
			if text = strings.Replace(text, old, next, 1); !strings.Contains(text, next) {
				t.Fatalf("no %q to change", old)
			}
			c.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": doc}, body{"idempotency_key": w.key("save"), "expected_version": read,
				"text": text}).WantSuccess(t)
		}
		mark, asked := doc+"/h2/", doc+"/h3/"+apitest.LeadHandle
		wants("asked,", mark, asked)
		saves(w.plan, 1, "As "+d1+" says.", "Email, as "+d1+" says.")
		wants("after its save of h2", asked)
		saves(other, 2, "As nothing says.", "Sent by post.")
		wants("after write-2's save of h3", asked)
		saves(w.plan, 3, "Sent by post.", "Sent by email.")
		wants("after its own save of h3")
		w.Check(t)
	})
}

// TestAgentSaveNoteChecked (BAT-D118; R316 E): an agent's note on its own
// save that asks a person comes back as a warning, recorded against the
// version, and is refused where agent_checks is refuse; a person's note is
// never checked. Guard doc_agent_check.
func TestAgentSaveNoteChecked(t *testing.T) {
	const ask = "@lead, could you please check whether guests pay by card?"
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		agentsSave(t, w.lead, apitest.PA, true)
		var ack api.DocAck
		w.saveAs(w.plan, 1, guestFlow, ask).WantSuccess(t).JSON(t, &ack)
		if len(ack.Warnings) != 1 || ack.Warnings[0].Code != problem.CodeAskAsQuestion || ack.Warnings[0].Field != "note" {
			t.Errorf("plan-1's save's warnings: %+v, want ask_as_question on note", ack.Warnings)
		}
		if n := w.count(`SELECT COUNT(*) FROM agent_check a JOIN document_version v ON v.id = a.object_id WHERE a.object = 'doc_version' AND v.number = 2`); n != 1 {
			t.Errorf("%d agent_check rows of version 2, want 1", n)
		}
		w.saveAs(w.lead, 2, proposedText, ask).WantSuccess(t)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		w.saveAs(w.plan, 3, guestFlow, ask).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeAskAsQuestion)
		if h := history(t, w.lead, w.doc); len(h.Versions) != 3 {
			t.Errorf("%d versions after the refused note, want 3", len(h.Versions))
		}
		w.Check(t)
	})
}

// TestAgentsSaveDocsFloor (BAT-D118, R444): turning agents_may_save_docs
// on lowers the human-only floor, so an agent proposes it alone, with a
// reason; the admin's card says it in plain words; no agent or coordinator
// approves it, and it lets no agent save until a person has. Turning it
// off lowers nothing. Guard floor_docs_switch.
func TestAgentsSaveDocsFloor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		idea := w.Agent("ideas-1", "box-i", "coordinator", apitest.WithScopes("read", "write", "propose"))
		// lead names review-1 a coordinator with its powers on: it still
		// approves no lowering.
		var cfg api.ConfigGetOut
		read := func() map[string]any {
			t.Helper()
			cfg = api.ConfigGetOut{}
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
			var raw struct {
				Config map[string]any `json:"config"`
			}
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &raw)
			return raw.Config
		}
		next := read()
		next["coordinators"] = body{"agents": []string{"review-1"}}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": next}).WantStatus(t, http.StatusOK)

		propose := func(config map[string]any, reason string) *apitest.Response {
			t.Helper()
			return idea.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "config.change",
				"body": body{"expected_version": cfg.ConfigVersion, "config": config}, "reason": reason})
		}
		next = read()
		next["agents_may_save_docs"] = true
		propose(next, "").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		next["agent_rules"] = "Keep documents short."
		propose(next, "Agents keep the plans current.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		next = read()
		next["agents_may_save_docs"] = true
		var out api.ProposalCreateOut
		propose(next, "Agents keep the plans current.").WantStatus(t, http.StatusCreated).JSON(t, &out)
		key := out.Proposal.Key
		var card api.ProposalGetOut
		w.lead.Call("proposal.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &card)
		const words = "Agents may now save changes to documents at once. Before, an agent's change waited for someone to approve it."
		if !slices.Equal(card.Proposal.Lowers, []string{words}) {
			t.Errorf("the card lowers %q, want %q", card.Proposal.Lowers, words)
		}
		approval := body{"idempotency_key": w.key("approve"), "expected_version": cfg.ConfigVersion, "config": next, "proposal": key}
		for _, c := range []*apitest.Client{idea, w.review} {
			if r := c.Call("config.change", apitest.P{"ws": apitest.PA}, approval); r.Status != http.StatusForbidden {
				t.Errorf("%s's approval: %d %s, want 403", c.Handle, r.Status, r.Body)
			}
			direct := body{"idempotency_key": w.key("change"), "expected_version": cfg.ConfigVersion, "config": next}
			if r := c.Call("config.change", apitest.P{"ws": apitest.PA}, direct); r.Status != http.StatusForbidden {
				t.Errorf("%s's own config.change: %d %s, want 403", c.Handle, r.Status, r.Body)
			}
		}
		w.saveAs(w.plan, 1, guestFlow, "").WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, approval).WantStatus(t, http.StatusOK)
		w.saveAs(w.plan, 1, guestFlow, "").WantSuccess(t)

		// Off is no lowering: it is proposed with anything else.
		next = read()
		delete(next, "agents_may_save_docs")
		next["agent_rules"] = "Keep documents short."
		propose(next, "People save documents.").WantStatus(t, http.StatusCreated).JSON(t, &out)
		card = api.ProposalGetOut{}
		w.lead.Call("proposal.get", apitest.P{"key": out.Proposal.Key}, nil).WantSuccess(t).JSON(t, &card)
		if len(card.Proposal.Lowers) != 0 {
			t.Errorf("turning it off lowers %q, want nothing", card.Proposal.Lowers)
		}
		w.Check(t)
	})
}
