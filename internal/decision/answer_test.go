package decision_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSelfAnswerRefused (appendix A6): no session of the agent that raised
// a request answers it, another connection's included; another agent in
// the role may; a human may answer a request they raised. The agent that
// raised a request, acting in the role it is delegated to, is
// refused self_answer too, never told to send a final. Guards self_answer
// and self_answer_delegated.
func TestSelfAnswerRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		decide := apitest.WithScopes("read", "write", "decide")
		other := w.Agent("impl-1", "box-b", "implementer", decide) // impl-1's second connection
		impl2 := w.Agent("impl-2", "box-f", "implementer", decide)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("technical", "role:implementer", []string{tk}, nil)).Decision.Key
		for _, c := range []*apitest.Client{w.impl, other} {
			p := w.answer(c, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeSelfAnswer)
			if !strings.Contains(p.Detail, "impl-1 raised "+key) {
				t.Errorf("detail %q", p.Detail)
			}
		}
		if v := w.get(w.lead, key); v.State != api.DecisionOpen || len(v.Answers) != 0 {
			t.Fatalf("after the refusals: %s, %d answers", v.State, len(v.Answers))
		}
		w.answered(impl2, key, body{"kind": "option", "option": "A"})
		// A human answers a request they raised.
		own := w.raise(w.lead, w.request("scope", "role:owner", nil, nil)).Decision.Key
		w.answered(w.lead, own, body{"kind": "option", "option": "B"})

		// Delegated to a role the raiser acts in, it is still the raiser's:
		// self_answer, plain or final, never a hint to send a final. Another
		// agent in the role is told to send one, and does.
		del := w.raise(w.impl, w.request("technical", "rev-1", nil, nil)).Decision.Key
		w.answered(w.lead, del, body{"kind": "delegate", "delegate_to": "role:implementer"})
		final := body{"kind": "final", "option": "B", "reasoning": "Both orders measured; B passes every case.",
			"evidence": []any{body{"url": "https://ci.example.org/runs/9", "url_kind": "ci_run"}}}
		for _, b := range []body{{"kind": "option", "option": "A"}, final} {
			p := w.answer(w.impl, del, b).WantProblem(t, http.StatusForbidden, problem.CodeSelfAnswer)
			if !strings.Contains(p.Detail, "impl-1 raised "+del) {
				t.Errorf("the raiser's %s to delegated %s: detail %q", b["kind"], del, p.Detail)
			}
		}
		w.answer(impl2, del, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.answered(impl2, del, body{"kind": "final", "option": "B", "reasoning": final["reasoning"], "evidence": final["evidence"]})
		w.Check(t)
	})
}

// TestNotAddressee (appendix A6; ruling R49): an agent answers only what
// is addressed to it or to a role it acts in, refused with who_can naming
// the addressee; a human with the kind's authority may answer a request
// addressed to another human, and the answer records both. Guard
// not_addressee.
func TestNotAddressee(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		d1 := w.raise(w.lead, w.request("technical", "rev-1", nil, nil)).Decision.Key
		p := w.answer(w.impl, d1, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		if p.WhoCan == nil || len(p.WhoCan.Actors) != 1 || p.WhoCan.Actors[0] != "rev-1" {
			t.Fatalf("who_can %+v", p.WhoCan)
		}
		d2 := w.raise(w.lead, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		p = w.answer(w.impl, d2, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		if p.WhoCan == nil || strings.Join(p.WhoCan.Roles, ",") != "reviewer" || !contains(p.WhoCan.Actors, "rev-1") {
			t.Fatalf("who_can %+v", p.WhoCan)
		}
		for _, k := range []string{d1, d2} {
			if v := w.get(w.lead, k); v.State != api.DecisionOpen {
				t.Fatalf("%s is %s", k, v.State)
			}
		}
		w.answered(w.rev, d2, body{"kind": "option", "option": "B"})
		// A human answers a request addressed to another human (R49).
		w.Human("dev-1", apitest.Member, "PA")
		d3 := w.raise(w.impl, w.request("scope", "dev-1", nil, nil)).Decision.Key
		ack := w.answered(w.lead, d3, body{"kind": "option", "option": "A"})
		v := w.get(w.lead, d3)
		if v.EffectiveAnswer == nil || v.EffectiveAnswer.ID != ack.Answer || v.EffectiveAnswer.Addressee != "dev-1" ||
			v.EffectiveAnswer.By.Handle != apitest.LeadHandle {
			t.Fatalf("the answer for dev-1: %+v", v.EffectiveAnswer)
		}
		w.Check(t)
	})
}

// TestDelegateFinalNeedsReasoning (appendix F19): a human delegates a
// delegable decision to a role; the delegate's final needs reasoning and
// evidence (422 reasoning_required, naming what is missing), then
// resolves the delegation; only the delegate gives a final. Guard
// reasoning_required.
func TestDelegateFinalNeedsReasoning(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, nil)).Decision.Key
		del := w.answered(w.lead, key, body{"kind": "delegate", "delegate_to": "role:reviewer", "comment": "Decide on evidence from the checkout suite."})
		if del.Decision.State != api.DecisionDelegated || del.UnblockedCount != 0 {
			t.Fatalf("delegate: %+v", del)
		}
		w.answer(w.rev, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.answer(w.impl, key, body{"kind": "final", "option": "A", "reasoning": "x", "evidence": []any{body{"url": "https://ci.example.org/runs/1"}}}).
			WantProblem(t, http.StatusForbidden, problem.CodeSelfAnswer)
		p := w.answer(w.rev, key, body{"kind": "final", "option": "A"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReasoningRequired)
		var missing []string
		extra(t, p, "missing", &missing)
		if strings.Join(missing, ",") != "reasoning,evidence" {
			t.Fatalf("missing %v", missing)
		}
		reason := "Option A covers every failing combination in the suite; B adds two untested paths."
		ack := w.answered(w.rev, key, body{"kind": "final", "option": "A", "reasoning": reason,
			"evidence": []any{body{"url": "https://ci.example.org/runs/8812", "url_kind": "ci_run"}}})
		if !ack.ResolvedDelegation || ack.Decision.State != api.DecisionAnswered || ack.UnblockedCount != 1 {
			t.Fatalf("final: %+v", ack)
		}
		e := w.entry(tk, ack.EntriesCreated[0].Entry)
		if e.Decision == nil || e.Decision.Reasoning != reason || e.Decision.AnswerKind != "final" {
			t.Fatalf("the final's entry: %+v", e.Decision)
		}
		w.Check(t)
	})
}

// TestNotDelegable (appendix F19): delegate on a kind that cannot be
// delegated is 422 not_delegable, and changes nothing. Guard delegable.
func TestNotDelegable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, kind := range []string{"reversal", "merge"} {
			key := w.raise(w.impl, w.request(kind, "role:owner", nil, nil)).Decision.Key
			w.answer(w.lead, key, body{"kind": "delegate", "delegate_to": "role:reviewer"}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotDelegable)
			if v := w.get(w.lead, key); v.State != api.DecisionOpen || v.DelegatedTo != "" {
				t.Fatalf("%s %s: %s, delegated to %q", kind, key, v.State, v.DelegatedTo)
			}
		}
		// A delegable kind is delegated; an agent delegates nothing.
		key := w.raise(w.impl, w.request("product-direction", "role:owner", nil, nil)).Decision.Key
		w.answer(w.rev, key, body{"kind": "delegate", "delegate_to": "role:reviewer"}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.answered(w.lead, key, body{"kind": "delegate", "delegate_to": "rev-1"})
		w.Check(t)
	})
}

// TestOverrideCollapsesOld (appendix F19): a human with the effective
// authority overrides an agent's answer; the override writes new decision
// entries and the old ones collapse as "overridden", naming the new; a
// human-backed answer is not overridden, only reversed; an agent
// overrides nothing. Guard override_entries.
func TestOverrideCollapsesOld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).Decision.Key
		first := w.answered(w.rev, key, body{"kind": "option", "option": "A"})
		w.answer(w.rev, key, body{"kind": "override", "option": "B"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		ov := w.answered(w.lead, key, body{"kind": "override", "option": "B", "text": "B: we need the gift-card path this release."})
		if len(ov.Overridden) != 1 || ov.Overridden[0] != first.Answer || ov.EntriesCreatedCount != 1 {
			t.Fatalf("override: %+v", ov)
		}
		old := w.entry(tk, first.EntriesCreated[0].Entry)
		if old.State != api.EntryOverridden || old.Why == nil || old.Why.Reason != "overridden" || old.Why.By != ov.EntriesCreated[0].Entry {
			t.Fatalf("the overridden entry: %s %+v", old.State, old.Why)
		}
		if n := len(w.entries(tk)); n != 2 {
			t.Fatalf("%s has %d decision entries", tk, n)
		}
		current := 0
		for _, e := range w.entries(tk) {
			if e.State == api.EntryCurrent {
				current++
			}
		}
		if current != 1 {
			t.Fatalf("%d current decision entries", current)
		}
		v := w.get(w.lead, key)
		if v.EffectiveAnswer == nil || v.EffectiveAnswer.ID != ov.Answer || v.EffectiveAnswer.Overrides != first.Answer || !v.HumanBacked {
			t.Fatalf("after the override: %+v", v.EffectiveAnswer)
		}
		// Now human-backed: no further override, only a reversal.
		w.answer(w.lead, key, body{"kind": "override", "option": "A"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		if got := w.lastEvent("decision.overridden"); got["key"] != key {
			t.Fatalf("decision.overridden: %v", got)
		}
		w.Check(t)
	})
}

// TestAuthorityBeforeClosed (design 1.1; appendix A6): authority precedes
// the version stage, so an answer to a closed decision from a caller
// without authority is refused by the authority (human_only_decision,
// self_answer, not_addressee), quoting no answer and reaching the
// security-event stream, while an answerer with authority who lost the
// race learns it from decision_closed, which quotes the answer in force.
// An agent's final to a decision never delegated is refused by the
// decision's state, never as addressed to no one. Guards
// authority_before_closed and final_not_delegated.
func TestAuthorityBeforeClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		decide := apitest.WithScopes("read", "write", "decide")
		impl2 := w.Agent("impl-2", "box-f", "implementer", decide)
		tk := w.ticket()
		final := body{"kind": "final", "option": "A", "reasoning": "Both orders measured; A passes every case.",
			"evidence": []any{body{"url": "https://ci.example.org/runs/7", "url_kind": "ci_run"}}}

		// An agent's final to an open request never delegated: its state.
		d0 := w.raise(w.impl, w.request("technical", "rev-1", nil, nil)).Decision.Key
		w.answer(w.rev, d0, body{"kind": "final", "option": "A", "reasoning": final["reasoning"], "evidence": final["evidence"]}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)

		// A human-only request, answered by lead.
		d1 := w.raise(w.impl, w.request("scope", "lead", []string{tk}, nil)).Decision.Key
		w.answered(w.lead, d1, body{"kind": "option", "option": "A", "comment": "Keep the terms page as it is."})
		// A request agents answer, answered by its addressee.
		d2 := w.raise(w.impl, w.request("technical", "rev-1", nil, nil)).Decision.Key
		w.answered(w.rev, d2, body{"kind": "option", "option": "B"})

		answers := w.count("SELECT COUNT(*) FROM decision_answer")
		head := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'")
		v1, v2 := w.get(w.lead, d1).Version, w.get(w.lead, d2).Version
		refused := []struct {
			who  *apitest.Client
			key  string
			b    body
			code string
		}{
			{w.rev, d1, body{"kind": "option", "option": "B"}, problem.CodeHumanOnlyDecision},
			{w.rev, d1, body{"kind": "other", "text": "Neither."}, problem.CodeHumanOnlyDecision},
			{w.impl, d2, body{"kind": "option", "option": "A"}, problem.CodeSelfAnswer},
			{impl2, d2, body{"kind": "option", "option": "A"}, problem.CodeNotAddressee},
		}
		for _, c := range refused {
			p := w.answer(c.who, c.key, c.b).WantProblem(t, http.StatusForbidden, c.code)
			if _, ok := p.Extra["answer"]; ok {
				t.Errorf("%s's %s to closed %s quotes the answer in force: %+v", c.who.Handle, c.code, c.key, p.Extra["answer"])
			}
			if p.WhoCan == nil || len(p.WhoCan.Actors) == 0 {
				t.Errorf("%s's %s to %s names no one who can: %+v", c.who.Handle, c.code, c.key, p.WhoCan)
			}
		}
		// The answerer with authority, racing late: decision_closed,
		// quoting the answer in force, a final included.
		for _, b := range []body{{"kind": "option", "option": "A"}, final} {
			p := w.answer(w.rev, d2, b).WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)
			var quote api.DecisionAnswerBrief
			extra(t, p, "answer", &quote)
			if quote.Option != "B" || quote.By.Handle != "rev-1" {
				t.Errorf("decision_closed to a %s quotes %+v", b["kind"], quote)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM decision_answer"); n != answers {
			t.Errorf("%d answers after the refusals; want %d", n, answers)
		}
		if n := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'"); n != head {
			t.Errorf("the refusals recorded %d events", n-head)
		}
		if a, b := w.get(w.lead, d1).Version, w.get(w.lead, d2).Version; a != v1 || b != v2 {
			t.Errorf("versions %d and %d after the refusals; want %d and %d", a, b, v1, v2)
		}
		// Each refusal by the authority reaches the security-event stream.
		w.RunJob(t, "secevent.flush")
		for _, c := range []struct {
			who  *apitest.Client
			code string
			n    int
		}{{w.rev, problem.CodeHumanOnlyDecision, 2}, {w.impl, problem.CodeSelfAnswer, 1}, {impl2, problem.CodeNotAddressee, 1}} {
			n := w.count("SELECT COALESCE(SUM(count), 0) FROM security_event WHERE code = ? AND credential_id = ?", c.code, c.who.CredentialID)
			if n != c.n {
				t.Errorf("the security-event stream holds %d %s refusals of %s; want %d", n, c.code, c.who.Handle, c.n)
			}
		}
		w.Check(t)
	})
}

// TestRatifyAndDelegateChooseNothing (review r-10): a ratify or a delegate
// chooses nothing, so an option, words or reasoning sent with it are
// refused, each named, and nothing is stored; a comment is kept. Guard
// stray_fields.
func TestRatifyAndDelegateChooseNothing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ratify := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"requires_ratification": true})).Decision.Key
		if p := w.answer(w.rev, ratify, body{"kind": "option"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Detail != "An option answer names the option it picks." {
			t.Errorf("an answer without its option: %q", p.Detail)
		}
		w.answered(w.rev, ratify, body{"kind": "option", "option": "A"})
		delegate := w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key
		answers := w.count("SELECT COUNT(*) FROM decision_answer")
		for _, c := range []struct {
			key string
			b   body
		}{
			{ratify, body{"kind": "ratify", "option": "B", "text": "Actually B.", "reasoning": "Second thoughts."}},
			{delegate, body{"kind": "delegate", "delegate_to": "role:reviewer", "option": "B", "text": "Pick B.", "reasoning": "Because."}},
		} {
			p := w.answer(w.lead, c.key, c.b).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if want := fmt.Sprintf("A %s answer chooses nothing, so it takes no option; say why in comment.", c.b["kind"]); p.Detail != want {
				t.Errorf("a %s with an option: %q, want %q", c.b["kind"], p.Detail, want)
			}
			b, _ := json.Marshal(p)
			for _, f := range []string{`"option"`, `"text"`, `"reasoning"`} {
				if !strings.Contains(string(b), f) {
					t.Errorf("%s's refusal names no %s: %s", c.b["kind"], f, b)
				}
			}
		}
		if n := w.count("SELECT COUNT(*) FROM decision_answer"); n != answers {
			t.Fatalf("%d answers stored by refused ratify and delegate", n-answers)
		}
		w.answered(w.lead, ratify, body{"kind": "ratify", "comment": "Agreed."})
		w.answered(w.lead, delegate, body{"kind": "delegate", "delegate_to": "role:reviewer", "comment": "Decide on the export tests."})
		w.Check(t)
	})
}
