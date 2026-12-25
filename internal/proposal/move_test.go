package proposal_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// moveWorld is a world whose wont-fix state reads "Won't fix", with a
// human-only edge from backlog into awaiting-approval, a state that awaits
// a person, and a ticket in backlog (BAT-42).
type moveWorld struct {
	*world
	tk string
}

func newMoveWorld(t *testing.T, engine store.Engine) *moveWorld {
	t.Helper()
	w := newWorld(t, engine)
	cfg, v := w.config(apitest.PA)
	wf := cfg["workflow"].(map[string]any)
	for _, s := range wf["states"].([]any) {
		if st := s.(map[string]any); st["name"] == "wont-fix" {
			st["label"] = "Won't fix"
		}
	}
	wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{"backlog"}, "to": "awaiting-approval", "guards": body{"human_only": true}})
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
		WantStatus(t, http.StatusOK)
	mw := &moveWorld{world: w}
	mw.tk = mw.ticket("Login fails on Safari")
	return mw
}

// ticket creates a ticket in backlog and returns its key.
func (w *moveWorld) ticket(title string) string {
	w.t.Helper()
	var tk api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": title}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &tk)
	return tk.Ticket.Key
}

// wontFixEdge changes PA's edge to wont-fix: set edits its guards e and
// the wont_fix_reason field f.
func (w *moveWorld) wontFixEdge(set func(e, f map[string]any)) {
	w.t.Helper()
	cfg, v := w.config(apitest.PA)
	f := cfg["fields"].(map[string]any)["wont_fix_reason"].(map[string]any)
	for _, e := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
		if e := e.(map[string]any); e["to"] == "wont-fix" {
			set(e["guards"].(map[string]any), f)
		}
	}
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
		WantStatus(w.t, http.StatusOK)
}

// wontFix is a proposed move of version v to wont-fix, with its reason.
func wontFix(v int64) body {
	return body{"to": "wont-fix", "expected_version": v, "fields": body{"wont_fix_reason": "Duplicate of PA-12"}}
}

// TestTicketMoveProposal (BAT-42, R244): an agent proposes a move along a
// human-only edge, naming the ticket, the target, the move's fields and
// the version; the proposal says the move in words, by the states' labels.
// A move the agent may make itself, a move into or out of a state that
// awaits a person, a move along no edge, one missing what the target
// requires, and one carrying a person's own confirmation are refused as
// proposals; so is a ticket the workspace does not hold.
func TestTicketMoveProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		params := map[string]string{"key": w.tk}

		key := w.proposed(w.coord, apitest.PA, "ticket.transition", params, wontFix(1))
		v := w.get(w.lead, key)
		if want := "Move " + w.tk + " from Backlog to Won't fix"; v.What != want || v.Stale {
			t.Errorf("proposal %s: what %q (want %q), stale %v", key, v.What, want, v.Stale)
		}

		refused := func(name string, p map[string]string, b body, status int, code, says string) {
			t.Helper()
			r := w.propose(w.coord, apitest.PA, "ticket.transition", p, b)
			pr := r.WantProblem(t, status, code)
			if !strings.Contains(string(r.Body), says) {
				t.Errorf("%s: %s %s says nothing of %q: %s", name, pr.Code, pr.Detail, says, r.Body)
			}
		}
		// backlog → ready is the agent's own to make.
		refused("own move", params, body{"to": "ready", "expected_version": 1}, http.StatusUnprocessableEntity, problem.CodeNotProposable,
			"POST /v1/tickets/"+w.tk+"/transition")
		// Into a state that awaits a person, and out of one.
		refused("into approval", params, body{"to": "awaiting-approval", "expected_version": 1}, http.StatusUnprocessableEntity,
			problem.CodeNotProposable, "Approve")
		waiting := w.ticket("Checkout total is off")
		w.lead.Call("ticket.transition", apitest.P{"key": waiting}, body{"idempotency_key": w.key("m"), "expected_version": 1, "to": "awaiting-approval"}).
			WantStatus(t, http.StatusOK)
		refused("out of approval", map[string]string{"key": waiting}, wontFix(2), http.StatusUnprocessableEntity, problem.CodeNotProposable, "Approve")
		// Along no edge.
		refused("no edge", params, body{"to": "done", "expected_version": 1}, http.StatusUnprocessableEntity, problem.CodeNotProposable, "backlog")
		// What the target requires, checked as the approval will.
		refused("no reason", params, body{"to": "wont-fix", "expected_version": 1}, http.StatusUnprocessableEntity,
			problem.CodeRequiredFieldsMissing, "wont_fix_reason")
		// A person's own confirmation is not proposable.
		b := wontFix(1)
		b["confirm_open_waits"] = true
		refused("confirmation", params, b, http.StatusUnprocessableEntity, problem.CodeNotProposable, "confirm_open_waits")
		// The version is named.
		refused("no version", params, body{"to": "wont-fix", "fields": body{"wont_fix_reason": "Duplicate"}}, http.StatusBadRequest,
			problem.CodeValidationFailed, "expected_version")
		// A ticket the workspace does not hold.
		refused("no ticket", map[string]string{"key": "PA-999"}, wontFix(1), http.StatusUnprocessableEntity, problem.CodeInvalidReference, "PA-999")
		// Another workspace's key, whose number PA holds: only the place.
		if p := w.propose(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": "PB-1"}, body{"to": "ready", "expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference); len(p.Violations) > 1 {
			t.Errorf("a proposal of PB-1 in PA is judged as PA-1's move too: %+v", p.Violations)
		}
		w.Check(t)
	})
}

// TestMoveProposalNeedsReview (R294): a proposed move along an edge that
// requires review_by_other is checked as the move will be. Without a READY
// review by someone else it is refused review_required, beside the
// required field it lacks; after one, only the field; and a proposer may
// not confirm past the review, which is a person's own.
func TestMoveProposalNeedsReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		w.wontFixEdge(func(e, _ map[string]any) { e["review_by_other"] = true })
		params := map[string]string{"key": w.tk}
		has := func(r *apitest.Response, code string) bool {
			return strings.Contains(string(r.Body), `"code":"`+code+`"`)
		}

		r := w.propose(w.coord, apitest.PA, "ticket.transition", params, body{"to": "wont-fix", "expected_version": 1})
		r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if !has(r, problem.CodeReviewRequired) {
			t.Errorf("a proposed move with no review says nothing of %s: %s", problem.CodeReviewRequired, r.Body)
		}
		// With its field given, review_required is the only problem, and
		// its who_can names the people who may move past it (BAT-101).
		r = w.propose(w.coord, apitest.PA, "ticket.transition", params, wontFix(1))
		if p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired); p.WhoCan == nil || p.WhoCan.Kind != "human" ||
			p.WhoCan.Credential != "web_session" || strings.Join(p.WhoCan.Access, ",") != "admin,member" || !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("a proposed move with no review: who_can %+v; want a person in a web session at admin or member, lead among them: %s", p.WhoCan, r.Body)
		}
		// BAT-122: coord-1's connection holds write, review.submit's scope,
		// so its fix names no scope. plan-1's lacks it: its fix says the
		// reviewer's connection needs write and where an admin adds it, and
		// review.submit's own refusal says how an admin adds it to plan-1's.
		if p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired); strings.Contains(p.Fix, "write scope") {
			t.Errorf("review_required's fix for a proposer whose connection holds write names the scope: %q", p.Fix)
		}
		plan := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "propose"))
		r = w.propose(plan, apitest.PA, "ticket.transition", params, wontFix(1))
		if p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired); !strings.Contains(p.Fix, "the reviewer's connection needs the write scope") ||
			!strings.Contains(p.Fix, "Team, then the agent, then its connections") {
			t.Errorf("review_required's fix for a proposer whose connection lacks write: %q; want the reviewer's connection's scope and where an admin adds it", p.Fix)
		}
		r = plan.Call("review.submit", apitest.P{"key": w.tk}, body{"idempotency_key": w.key("review"), "verdict": "READY"})
		if p := r.WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing); !strings.Contains(p.Fix, "add write to connection") ||
			!strings.Contains(p.Fix, "on the web: Team, then plan-1, then its connections") {
			t.Errorf("review.submit's scope_missing for plan-1: %q; want how an admin adds write on Team", p.Fix)
		}
		b := wontFix(1)
		b["confirm_review"] = true
		r = w.propose(w.coord, apitest.PA, "ticket.transition", params, b)
		if p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable); p.Field != "body.confirm_review" {
			t.Errorf("a proposal confirming past the review: field %q, want body.confirm_review: %s", p.Field, r.Body)
		}

		w.impl.Call("review.submit", apitest.P{"key": w.tk}, body{"idempotency_key": w.key("review"), "verdict": "READY"}).
			WantStatus(t, http.StatusOK)
		r = w.propose(w.coord, apitest.PA, "ticket.transition", params, body{"to": "wont-fix", "expected_version": 1})
		r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if has(r, problem.CodeReviewRequired) {
			t.Errorf("a proposed move after a READY review by someone else is refused %s: %s", problem.CodeReviewRequired, r.Body)
		}
		w.proposed(w.coord, apitest.PA, "ticket.transition", params, wontFix(1))
		w.Check(t)
	})
}

// TestTicketMoveApproval (BAT-42, R244): a member finds a move's proposal
// under Approve, said in words with its reason and its ticket's title, and
// approves it on the web; the move runs as that person with the proposed
// fields, and its event names the proposal and its proposer. An agent may
// not approve it, a body other than the one proposed is a mismatch, and a
// ticket changed since is refused with the fix to propose again, the
// proposal still pending.
func TestTicketMoveApproval(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		pat := w.Human("pat", apitest.Member, apitest.PA)
		line := "Move " + w.tk + " from Backlog to Won't fix"

		// coord-1's responsible person lead owes it (R406): pat finds it
		// under Approve's quiet line.
		needs := string(pat.CallQuery("needs.get", nil, url.Values{"section": {"approve"}, "others": {"true"}}, nil).WantStatus(t, http.StatusOK).Body)
		if !strings.Contains(needs, `"what":"`+line+`: Reviews need their own label."`) || !strings.Contains(needs, `"title":"Login fails on Safari"`) {
			t.Errorf("pat's needs.get does not say %s in words with its reason and title: %s", key, needs)
		}
		var list api.ProposalListOut
		pat.CallQuery("proposal.list", nil, url.Values{}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Proposals) != 1 || list.Proposals[0].What != line || list.Proposals[0].Reason != "Reviews need their own label." ||
			list.Proposals[0].Title != "Login fails on Safari" || list.Proposals[0].Proposer != "coord-1" {
			t.Errorf("pat's proposal rows: %+v", list.Proposals)
		}
		if v := w.get(pat, key); v.Title != "Login fails on Safari" {
			t.Errorf("%s's card names no ticket title: %+v", key, v)
		}

		// An agent may not approve it, and is not told to propose it.
		ho := w.impl.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if strings.Contains(ho.Fix, "proposal.create") {
			t.Errorf("an agent's approval is told to propose: %s", ho.Fix)
		}
		// Another body is not the one proposed.
		other := w.approval(key)
		other["fields"] = body{"wont_fix_reason": "Not needed"}
		pat.Call("ticket.transition", w.params(key), other).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)

		pat.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		var got api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": w.tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.State != "wont-fix" || got.Ticket.Fields["wont_fix_reason"] != "Duplicate of PA-12" {
			t.Errorf("ticket after approval: state %s, fields %v", got.Ticket.State, got.Ticket.Fields)
		}
		// The move is pat's, naming the proposal and its proposer.
		if n := w.count(`SELECT COUNT(*) FROM event e JOIN actor a ON a.id = e.actor_id JOIN actor c ON c.handle = 'coord-1'
			WHERE e.type = 'ticket.transitioned' AND a.handle = 'pat' AND e.payload LIKE '%"proposal":"' || ? || '"%'
			AND e.payload LIKE '%"proposed_by":"' || c.id || '"%'`, key); n != 1 {
			t.Errorf("%d ticket.transitioned events by pat name %s and coord-1; want 1", n, key)
		}
		if s := w.get(w.lead, key).State; s != "approved" {
			t.Errorf("proposal %s state %s", key, s)
		}
		// Approved, the ticket stands in the target: the line names no
		// state it left, as it no longer knows it.
		if v := w.get(w.lead, key).What; v != "Move "+w.tk+" to Won't fix" {
			t.Errorf("approved proposal %s reads %q", key, v)
		}

		// A ticket changed since: stale, and refused with the fix to
		// propose again; the proposal stays pending.
		late := w.ticket("Search drops accents")
		lk := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": late}, wontFix(1))
		w.lead.Call("ticket.update", apitest.P{"key": late}, body{"idempotency_key": w.key("u"), "expected_version": 1, "title": "Search drops accents in names"}).
			WantStatus(t, http.StatusOK)
		if !w.get(w.lead, lk).Stale {
			t.Errorf("proposal %s of a ticket changed since is not stale", lk)
		}
		vc := pat.Call("ticket.transition", w.params(lk), w.approval(lk)).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if want := lk + " was made against version 1; " + late + " is at version 2."; vc.Detail != want {
			t.Errorf("a stale approval's detail: %q; want %q", vc.Detail, want)
		}
		if want := "Deny it, and coord-1 proposes again against version 2."; vc.Fix != want {
			t.Errorf("a stale approval's fix: %q; want %q", vc.Fix, want)
		}
		if s := w.get(w.lead, lk).State; s != "pending" {
			t.Errorf("proposal %s state %s after a refused approval", lk, s)
		}
		w.Check(t)
	})
}

// TestHumanOnlyMoveNamesProposal (BAT-42, R244, BAT-155): an agent
// refused a move along a human-only edge is told to file a proposal, which
// a person approves under Approve, never to ask in chat, with
// proposal.create ready in fix_call: the move's body as sent, with a
// placeholder for each field or reason the move needs that it lacks
// (Won't fix's reason, at most 200 characters; an arc's drop's reason),
// and a reason. Filled in, the call files the proposal. An agent without
// the propose scope is told so and how an admin adds it, with no call; a
// body too big to fit leaves a placeholder for itself, within the refusal
// budget; a move that is not proposable keeps human_only's own fix. Guard
// propose_way.
func TestHumanOnlyMoveNamesProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		refused := func(c *apitest.Client, key string, b body) *problem.Problem {
			t.Helper()
			b["idempotency_key"] = w.key("m")
			return c.Call("ticket.transition", apitest.P{"key": key}, b).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		ready := func(p *problem.Problem, move string) map[string]any {
			t.Helper()
			for _, want := range []string{"proposal with fix_call (proposal.create)", "under Approve", "don't ask for it in chat"} {
				if !strings.Contains(p.Fix, want) {
					t.Errorf("human_only for an agent's move says nothing of %q: %q", want, p.Fix)
				}
			}
			if p.FixCall == nil || p.FixCall.Method != http.MethodPost || p.FixCall.Path != "/v1/workspaces/PA/proposals" {
				t.Fatalf("human_only's fix_call for an agent's move: %+v", p.FixCall)
			}
			call := p.FixCall.Body.(map[string]any)
			var got bytes.Buffer
			e := json.NewEncoder(&got)
			e.SetEscapeHTML(false)
			if e.Encode(call["body"]); strings.TrimSpace(got.String()) != move {
				t.Errorf("the proposed move: %s, want %s", got.String(), move)
			}
			if call["operation"] != "ticket.transition" || call["reason"] != core.ProposalReason {
				t.Errorf("the proposal's operation %v and reason %v", call["operation"], call["reason"])
			}
			return call
		}
		call := ready(refused(w.coord, w.tk, body{"expected_version": 1, "to": "wont-fix"}),
			`{"expected_version":1,"fields":{"wont_fix_reason":"<text: at most 200 characters>"},"to":"wont-fix"}`)
		if params, _ := json.Marshal(call["params"]); string(params) != `{"key":"`+w.tk+`"}` {
			t.Errorf("the proposal's params: %s", params)
		}
		call["body"].(map[string]any)["fields"] = body{"wont_fix_reason": "Duplicate of PA-12"}
		call["reason"] = "It duplicates PA-12."
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, call).WantStatus(t, http.StatusCreated)

		// An arc's drop needs its reason.
		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "type": "arc", "title": "Seats for four"}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		ready(refused(w.coord, made.Ticket.Key, body{"expected_version": 1, "to": "dropped"}), `{"expected_version":1,"reason":"<text: at most 200 characters>","to":"dropped"}`)

		// Without the propose scope: how an admin adds it, and no call.
		p := refused(w.impl, w.tk, body{"expected_version": 1, "to": "wont-fix"})
		for _, want := range []string{"needs the propose scope", "your connection", "Team, then impl-1, then its connections, propose", "works at once"} {
			if !strings.Contains(p.Fix, want) {
				t.Errorf("human_only for an agent without propose says nothing of %q: %q", want, p.Fix)
			}
		}
		if p.FixCall != nil {
			t.Errorf("human_only for an agent without propose offers %+v", p.FixCall)
		}
		// Once an admin adds propose, the same session is offered the call.
		var cg api.ConnectionGetOut
		w.lead.Call("connection.get", apitest.P{"id": w.impl.ConnectionID}, nil).WantStatus(t, http.StatusOK).JSON(t, &cg)
		w.lead.Call("connection.update", apitest.P{"id": w.impl.ConnectionID}, body{"expected_version": cg.Connection.Version,
			"scopes": append(cg.Connection.Scopes, "propose"), "confirm": []string{"propose"}}).WantStatus(t, http.StatusOK)
		if p := refused(w.impl, w.tk, body{"expected_version": 1, "to": "wont-fix"}); strings.Contains(p.Fix, "propose scope") || p.FixCall == nil {
			t.Errorf("human_only for a session whose connection gained propose: %q, %+v", p.Fix, p.FixCall)
		}

		// A move with a summary edit: the proposal carries the move alone,
		// since a summary edit is not proposable (R246).
		other := w.ticket("Old report export")
		call = ready(refused(w.coord, other, body{"expected_version": 1, "to": "wont-fix", "summary": body{"expected_version": 1, "status": "Not worth it."}}),
			`{"expected_version":1,"fields":{"wont_fix_reason":"<text: at most 200 characters>"},"to":"wont-fix"}`)
		call["body"].(map[string]any)["fields"], call["reason"] = body{"wont_fix_reason": "Superseded"}, "The new export replaces it."
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, call).WantStatus(t, http.StatusCreated)

		// A body too big to fit leaves a placeholder for itself.
		big := body{}
		for i := range 40 {
			big[fmt.Sprintf("note_%02d", i)] = strings.Repeat("x", 300)
		}
		p = refused(w.coord, w.tk, body{"expected_version": 1, "to": "wont-fix", "fields": big})
		if n := core.RefusalSize(p); n > core.RefusalBudget {
			t.Errorf("human_only with a big body: %d bytes, over %d", n, core.RefusalBudget)
		}
		if p.FixCall == nil || p.FixCall.Body.(map[string]any)["body"] != "<this request's body, less idempotency_key>" {
			t.Errorf("human_only with a big body: fix_call %+v", p.FixCall)
		}

		p = refused(w.coord, w.tk, body{"expected_version": 1, "to": "awaiting-approval"})
		if strings.Contains(p.Fix, "proposal.create") || p.FixCall != nil {
			t.Errorf("human_only for a move into a state that awaits a person names a proposal: %q", p.Fix)
		}
		w.Check(t)
	})
}

// TestFloorRefusalNamesProposal (BAT-155): an agent refused a workspace
// operation only a person may send, which a proposal covers, gets
// proposal.create ready in fix_call, with the operation's path parameters
// and body; filled in, it files the proposal. A config too big to fit
// leaves a placeholder for itself. Guard propose_way.
func TestFloorRefusalNamesProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		p := w.coord.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": 1, "roles": []string{"reviewer"}}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if p.FixCall == nil || p.FixCall.Path != "/v1/workspaces/PA/proposals" || !strings.Contains(p.Fix, "don't ask for it in chat") {
			t.Fatalf("member.update's human_only for an agent: %q, %+v", p.Fix, p.FixCall)
		}
		call := p.FixCall.Body.(map[string]any)
		got, _ := json.Marshal(map[string]any{"operation": call["operation"], "params": call["params"], "body": call["body"]})
		if want := `{"body":{"expected_version":1,"roles":["reviewer"]},"operation":"member.update","params":{"handle":"impl-1","ws":"PA"}}`; string(got) != want {
			t.Errorf("member.update's proposal: %s, want %s", got, want)
		}
		// Sent as it came, its reason still a placeholder, it is refused
		// with a fix naming the field (R380).
		if p := w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, call).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "reason" || !strings.Contains(p.Fix, "reason") {
			t.Errorf("the call sent unfilled: field %q, fix %q; want reason named", p.Field, p.Fix)
		}
		call["reason"] = "impl-1 reviews now."
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, call).WantStatus(t, http.StatusCreated)

		// A body no proposal may carry is offered no call, only the person's
		// own fix: a person as a member, admin access (R380).
		for _, c := range []struct {
			op string
			p  apitest.P
			b  body
		}{
			{"member.add", apitest.P{"ws": apitest.PA}, body{"handle": "quinn", "access": "member"}},
			{"member.add", apitest.P{"ws": apitest.PA}, body{"handle": "quinn", "access": "admin"}},
			{"member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": 1, "access": "admin"}},
		} {
			p := w.coord.Call(c.op, c.p, c.b).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if p.FixCall != nil || strings.Contains(p.Fix, "proposal") {
				t.Errorf("%s %v's human_only: %q, %+v; want no proposal offered", c.op, c.b, p.Fix, p.FixCall)
			}
		}

		cfg, v := w.config(apitest.PA)
		p = w.coord.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if n := core.RefusalSize(p); n > core.RefusalBudget {
			t.Errorf("config.change's human_only: %d bytes, over %d", n, core.RefusalBudget)
		}
		if p.FixCall == nil || p.FixCall.Body.(map[string]any)["operation"] != "config.change" ||
			p.FixCall.Body.(map[string]any)["body"] != "<this request's body, less idempotency_key>" {
			t.Errorf("config.change's human_only for an agent: %+v", p.FixCall)
		}
		w.Check(t)
	})
}

// TestMoveApprovalConfirms (R246): a move's proposal carries no confirm;
// the person approving it gives any confirm the move needs, as a normal
// move does, and the approval still matches the proposal.
func TestMoveApprovalConfirms(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		cfg, v := w.config(apitest.PA)
		cfg["columns"] = body{"wont-fix": body{"wip": 1}}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
			WantStatus(t, http.StatusOK)
		full := w.ticket("Old report export")
		w.lead.Call("ticket.transition", apitest.P{"key": full}, body{"idempotency_key": w.key("m"), "expected_version": 1, "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Replaced"}}).WantStatus(t, http.StatusOK)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		pat := w.Human("pat", apitest.Member, apitest.PA)
		pat.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		b := w.approval(key)
		b["confirm_wip"] = true
		pat.Call("ticket.transition", w.params(key), b).WantStatus(t, http.StatusOK)
		if s := w.get(w.lead, key).State; s != "approved" {
			t.Errorf("proposal %s state %s after an approval with its confirm", key, s)
		}
		w.Check(t)
	})
}

// TestMoveProposalSeenByEdgeRoles (R246): a move's proposal shows only to
// people who may make the move: when its edge names roles, a member who
// holds none of them finds it neither in needs.get nor in proposal.list,
// cannot read or deny it, and a member who holds one approves it.
func TestMoveProposalSeenByEdgeRoles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		cfg, v := w.config(apitest.PA)
		for _, e := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			if e := e.(map[string]any); e["to"] == "wont-fix" {
				e["guards"].(map[string]any)["allowed_roles"] = []any{"reviewer"}
			}
		}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
			WantStatus(t, http.StatusOK)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		pat := w.Human("pat", apitest.Member, apitest.PA)
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)

		sees := func(c *apitest.Client) (needs, list bool) {
			t.Helper()
			n := string(c.CallQuery("needs.get", nil, url.Values{}, nil).WantStatus(t, http.StatusOK).Body)
			var l api.ProposalListOut
			c.CallQuery("proposal.list", nil, url.Values{}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
			return strings.Contains(n, `"object":"`+key+`"`), len(l.Proposals) == 1
		}
		if n, l := sees(pat); n || l {
			t.Errorf("pat, holding no reviewer label, sees %s: needs.get %v, proposal.list %v", key, n, l)
		}
		// pat may not read it, so a deny answers the 404 of an unknown key
		// too (R251).
		shut := func(when string) {
			t.Helper()
			pat.Call("proposal.get", apitest.P{"key": key}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			if p := pat.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "No"}).WantProblem(t, http.StatusNotFound, problem.CodeNotFound); p.Detail != "Proposal "+key+" was not found." {
				t.Errorf("pat's deny of %s %s: %q", key, when, p.Detail)
			}
		}
		shut("while pending")
		if n, l := sees(qa); !n || !l {
			t.Errorf("qa-1, a reviewer, does not see %s: needs.get %v, proposal.list %v", key, n, l)
		}
		// qa-1's row says whom it is for: qa-1, as a reviewer (R406).
		var qn api.NeedsGetOut
		qa.CallQuery("needs.get", nil, url.Values{"section": {"approve"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &qn)
		for _, s := range qn.Sections {
			for _, r := range s.Rows {
				if r.Object == key && (r.For != "role" || r.OwedBy != "role:reviewer") {
					t.Errorf("qa-1's row for %s: for %q, owed_by %q; want role, role:reviewer", key, r.For, r.OwedBy)
				}
			}
		}
		qa.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		// Approved, the ticket stands in wont-fix, but the proposal keeps
		// the edge it was made along (R251): pat still reads it nowhere.
		shut("once approved")
		var l api.ProposalListOut
		pat.CallQuery("proposal.list", nil, url.Values{"state": {"approved"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		if len(l.Proposals) != 0 {
			t.Errorf("pat lists the approved %s: %+v", key, l.Proposals)
		}
		w.Check(t)
	})
}

// TestMoveDecisionWakesProposer (R246): a move's proposal denied, or
// approved, is addressed to its proposer, so the agent's baton wait
// (addressed_to=me) returns with it; another member is not addressed.
func TestMoveDecisionWakesProposer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		denied := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		other := w.ticket("Search drops accents")
		approved := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": other}, wontFix(1))
		pat := w.Human("pat", apitest.Member, apitest.PA)
		start := w.head(w.WS(apitest.PA))
		w.lead.Call("proposal.deny", apitest.P{"key": denied}, body{"reason": "Still seen on Safari 18"}).WantStatus(t, http.StatusOK)
		pat.Call("ticket.transition", w.params(approved), w.approval(approved)).WantStatus(t, http.StatusOK)

		addressed := func(c *apitest.Client) string {
			t.Helper()
			var page struct {
				Events []struct {
					Type string `json:"type"`
				} `json:"events"`
			}
			c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {strconv.FormatInt(start, 10)}, "addressed_to": {"me"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &page)
			var types []string
			for _, e := range page.Events {
				types = append(types, e.Type)
			}
			return strings.Join(types, ",")
		}
		if got := addressed(w.coord); !strings.Contains(got, "proposal.denied") || !strings.Contains(got, "proposal.approved") {
			t.Errorf("coord-1's addressed_to=me after proposing: %q; want proposal.denied and proposal.approved", got)
		}
		if got := addressed(pat); strings.Contains(got, "proposal.") {
			t.Errorf("pat is addressed by another's proposal: %q", got)
		}
		w.Check(t)
	})
}

// TestAgentApprovalNamesEdgeRoles (R251): an agent's approval of a move's
// proposal is refused human_only by the proposal's floor, whose who_can
// names the holders of a role the edge it was made along names, though
// the edge has since lost its roles and human_only, so the move's own
// guards no longer refuse the agent first.
func TestAgentApprovalNamesEdgeRoles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		w.wontFixEdge(func(e, _ map[string]any) { e["allowed_roles"] = []any{"reviewer"} })
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		w.wontFixEdge(func(e, f map[string]any) {
			delete(e, "allowed_roles")
			e["human_only"] = false
			delete(f, "writable_by")
		})
		p := w.impl.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if !strings.HasPrefix(p.Detail, "Approving "+key+" is human-only") || p.WhoCan == nil ||
			strings.Join(p.WhoCan.Roles, ",") != "reviewer" || strings.Join(p.WhoCan.Actors, ",") != "qa-1" {
			t.Errorf("an agent's approval of %s: %q, who_can %+v; want the floor's, naming reviewer and qa-1", key, p.Detail, p.WhoCan)
		}
		w.Check(t)
	})
}

// TestApprovalChecksStoredEdge (R253): an approval through the API judges
// the edge the move's proposal was made along. Once that edge's roles are
// dropped, pat, holding none of them, still cannot approve it: the key
// names no proposal pat can approve. qa-1, holding one, approves it.
func TestApprovalChecksStoredEdge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		w.wontFixEdge(func(e, _ map[string]any) { e["allowed_roles"] = []any{"reviewer"} })
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.wontFixEdge(func(e, _ map[string]any) { delete(e, "allowed_roles") })
		pat := w.Human("pat", apitest.Member, apitest.PA)
		p := pat.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Detail != key+" names no proposal of ticket.transition that you can approve." {
			t.Errorf("pat's approval of %s: %q", key, p.Detail)
		}
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		qa.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestMoveProposalChecksFieldValues (BAT-131, R364; guard
// proposed_field_values): a proposed move's fields are checked when it is
// filed as the move checks them. A wont_fix_reason past its 200 characters
// (the owner's was 228) is refused then, saying approving it would fail,
// with the move's own fix, and stores nothing; one of exactly 200 is filed
// and approved. A field the config does not define, and a reference to no
// entry of the ticket, are refused when filed too.
func TestMoveProposalChecksFieldValues(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		params := map[string]string{"key": w.tk}
		move := func(fields body) body {
			b := wontFix(1)
			b["fields"] = fields
			return b
		}
		refused := func(name string, fields body, status int, code, field, says string) {
			t.Helper()
			before := w.count("SELECT COUNT(*) FROM proposal")
			p := w.propose(w.coord, apitest.PA, "ticket.transition", params, move(fields)).WantProblem(t, status, code)
			if p.Field != field || !strings.HasPrefix(p.Detail, "Approving this proposal would fail: ") || !strings.Contains(p.Detail, says) {
				t.Errorf("%s: field %q, detail %q; want %s, saying approving it would fail and %q", name, p.Field, p.Detail, field, says)
			}
			if !strings.Contains(p.Fix, "propose it again") {
				t.Errorf("%s: fix %q does not say to propose it again", name, p.Fix)
			}
			if n := w.count("SELECT COUNT(*) FROM proposal"); n != before {
				t.Errorf("%s: %d proposals after a refused one; want %d", name, n, before)
			}
		}
		for _, n := range []int{228, 201} {
			refused(fmt.Sprintf("reason of %d", n), body{"wont_fix_reason": strings.Repeat("x", n)}, http.StatusBadRequest,
				problem.CodeValidationFailed, "body.fields.wont_fix_reason", fmt.Sprintf("has %d characters; at most 200", n))
		}
		refused("undefined field", body{"wont_fix_reason": "Duplicate", "wont_fix_reasn": "x"}, http.StatusUnprocessableEntity,
			problem.CodeInvalidReference, "body.fields.wont_fix_reasn", `no field "wont_fix_reasn"`)

		key := w.proposed(w.coord, apitest.PA, "ticket.transition", params, move(body{"wont_fix_reason": strings.Repeat("x", 200)}))
		pat := w.Human("pat", apitest.Member, apitest.PA)
		pat.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)

		// A reference field naming no entry of the ticket.
		other := w.ticket("Search drops accents")
		w.wontFixEdge(func(_, f map[string]any) { f["type"] = "reference"; delete(f, "max") })
		params = map[string]string{"key": other}
		refused("reference", body{"wont_fix_reason": "e_01ARZ3NDEKTSV4RRFFQ69G5FAV"}, http.StatusUnprocessableEntity,
			problem.CodeInvalidReference, "body.fields.wont_fix_reason", "no entry of this ticket")
		w.Check(t)
	})
}

// TestProposalEventsCarryNoBody (R253): a proposal's events carry its key,
// operation, state and proposer, and nothing it proposes or why. pat,
// reading them with full=true, learns only that each proposal exists, a
// move's he may not read and a config change's alike.
func TestProposalEventsCarryNoBody(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newMoveWorld(t, engine)
		w.wontFixEdge(func(e, _ map[string]any) { e["allowed_roles"] = []any{"reviewer"} })
		start := w.head(w.WS(apitest.PA))
		approved := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		denied := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.ticket("Search drops accents")}, wontFix(1))
		cfg, v := w.labelsConfig(apitest.PA, "design")
		changed := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		qa.Call("ticket.transition", w.params(approved), w.approval(approved)).WantStatus(t, http.StatusOK)
		qa.Call("proposal.deny", apitest.P{"key": denied}, body{"reason": "Still seen on Safari 18"}).WantStatus(t, http.StatusOK)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		raw := pat.CallQuery("event.read", apitest.P{"ws": apitest.PA},
			url.Values{"after": {strconv.FormatInt(start, 10)}, "types": {"proposal.*"}, "full": {"true"}}, nil).WantStatus(t, http.StatusOK).Body
		var page struct {
			Events []struct {
				Type string         `json:"type"`
				Data map[string]any `json:"data"`
			} `json:"events"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range page.Events {
			got = append(got, fmt.Sprintf("%s %v", e.Type, e.Data))
		}
		data := func(typ, key, op, state string) string {
			return fmt.Sprintf("%s map[key:%s operation:%s proposer:coord-1 state:%s]", typ, key, op, state)
		}
		want := []string{
			data("proposal.created", approved, "ticket.transition", "pending"),
			data("proposal.created", denied, "ticket.transition", "pending"),
			data("proposal.created", changed, "config.change", "pending"),
			data("proposal.approved", approved, "ticket.transition", "approved"),
			data("proposal.denied", denied, "ticket.transition", "denied"),
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("pat's proposal events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for _, words := range []string{"Duplicate of PA-12", "Still seen on Safari 18", "Reviews need their own label.", "design", "wont-fix"} {
			if strings.Contains(string(raw), words) {
				t.Errorf("pat's proposal events carry %q: %s", words, raw)
			}
		}
		w.Check(t)
	})
}

// TestArcMoveProposal (BAT-137, R367): proposal.create judges a proposed
// ticket.transition by the ticket's own type's workflow. An agent proposes
// an arc's Shape this, idea to to-shape along the arc workflow's
// human-only edge, and a person approves it; a task's move is still
// judged by the ticket workflow, which has no to-shape, and an arc's by
// the arc workflow, which has no ready.
func TestArcMoveProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var arc api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": "Seats for four"}).
			WantStatus(t, http.StatusCreated).JSON(t, &arc)
		ak := arc.Ticket.Key
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": ak}, body{"to": "to-shape", "expected_version": 1})
		if v := w.get(w.lead, key); v.What != "Move "+ak+" from Idea to To shape" {
			t.Errorf("arc proposal %s reads %q", key, v.What)
		}
		w.lead.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		var got api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": ak}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.State != "to-shape" {
			t.Errorf("%s after the approval is in %s; want to-shape", ak, got.Ticket.State)
		}

		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Login fails on Safari"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		w.propose(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": tk.Ticket.Key}, body{"to": "to-shape", "expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		var idea api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc2"), "type": "arc", "title": "Old games"}).
			WantStatus(t, http.StatusCreated).JSON(t, &idea)
		w.propose(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": idea.Ticket.Key}, body{"to": "ready", "expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		// The refusal names the arc's states by their labels (BAT-128).
		if p := w.propose(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": idea.Ticket.Key}, body{"to": "shaping", "expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable); p.Detail != "No move leads from Idea to Shaping, so none is proposable." {
			t.Errorf("no edge: %q", p.Detail)
		}
		w.Check(t)
	})
}

// TestArcMoveProposalKeepsArcEdge (BAT-137; R251, R113c): an arc move's
// proposal keeps the arc workflow's edge, its roles included, and only a
// person approves it. Shape this names reviewer when the agent files it;
// once the edge is neither human-only nor role-bound, an agent at edit
// and approve is still refused human_only, pat, holding no role the
// stored edge names, finds no proposal to approve, and qa-1 approves it.
func TestArcMoveProposalKeepsArcEdge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		shapeThis := func(set func(g *workflow.Guards)) {
			cfg, v := w.config(apitest.PA)
			wf := workflow.ArcWorkflowSeed()
			for i := range wf.Transitions {
				if wf.Transitions[i].To == "to-shape" {
					set(&wf.Transitions[i].Guards)
				}
			}
			cfg["arc_workflow"] = wf
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
				WantStatus(t, http.StatusOK)
		}
		shapeThis(func(g *workflow.Guards) { g.AllowedRoles = []string{"reviewer"} })
		var arc api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": "Seats for four"}).
			WantStatus(t, http.StatusCreated).JSON(t, &arc)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": arc.Ticket.Key}, body{"to": "to-shape", "expected_version": 1})
		shapeThis(func(g *workflow.Guards) { g.HumanOnly, g.AllowedRoles = false, nil })
		arcs := w.Agent("arcs-1", "box-z", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		arcs.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		pat.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		if !w.get(qa, key).MayApprove {
			t.Errorf("qa-1, below the arcs permission's edit, may not approve %s, a move that no longer needs edit", key)
		}
		qa.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}
