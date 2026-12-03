package decision_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// keys lists a page's decision keys with what each asks.
func keys(rows []api.DecisionRow) map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		out[r.Key] = r.WaitingFor
	}
	return out
}

// TestWaitingOnMe (slice 2b plan, section 2): waiting_on=me lists what the
// caller may answer, finalise or ratify, overdue first. An agent's queue
// holds only what is addressed or delegated to it or its acting role,
// never what it raised itself, nor a human-only request; a human's
// holds what is addressed to it, to any_human or a role it holds, the
// human-only requests its authority covers (those no agent could answer as
// addressed included), and its ratifications.
// actor:<handle> and role:<label> ask about another party. Guard
// waiting_on.
func TestWaitingOnMe(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dScope := w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key
		dRev := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		dRev1 := w.raise(w.impl, w.request("technical", "rev-1", nil, w.withDefault(4*time.Hour, "apply_default", nil))).Decision.Key
		dOwn := w.raise(w.rev, w.request("technical", "role:reviewer", nil, nil)).Decision.Key // rev-1's own
		dRatify := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"requires_ratification": true})).Decision.Key
		w.answered(w.rev, dRatify, body{"kind": "option", "option": "A"})
		dDelegated := w.raise(w.impl, w.request("product-direction", "role:owner", nil, nil)).Decision.Key
		w.answered(w.lead, dDelegated, body{"kind": "delegate", "delegate_to": "role:reviewer"})
		w.raise(w.lead, w.request("technical", "role:implementer", nil, nil))

		rev := keys(w.list(w.rev, url.Values{"waiting_on": {"me"}}).Decisions)
		want := map[string]string{dRev: "answer", dRev1: "answer", dDelegated: "final"}
		if len(rev) != len(want) {
			t.Fatalf("rev-1's queue %v; want %v", rev, want)
		}
		for k, v := range want {
			if rev[k] != v {
				t.Fatalf("rev-1's queue %v; want %v", rev, want)
			}
		}
		if _, ok := rev[dOwn]; ok {
			t.Fatalf("rev-1's queue holds its own request %s", dOwn)
		}
		// rev-1's own request to role reviewer, which only rev-1 holds, has
		// no agent to answer it, so it is a human's to answer (review r-6).
		lead := keys(w.list(w.lead, url.Values{"waiting_on": {"me"}}).Decisions)
		if lead[dScope] != "answer" || lead[dRatify] != "ratify" || lead[dOwn] != "answer" || len(lead) != 3 {
			t.Fatalf("lead's queue %v", lead)
		}
		impl := keys(w.list(w.impl, url.Values{"waiting_on": {"me"}}).Decisions)
		if len(impl) != 1 {
			t.Fatalf("impl-1's queue %v; want only lead's request to role:implementer", impl)
		}
		// Overdue first.
		w.Clock.Advance(5 * time.Hour)
		rows := w.list(w.lead, url.Values{"waiting_on": {"actor:rev-1"}}).Decisions
		if len(rows) == 0 || rows[0].Key != dRev1 || !rows[0].Overdue {
			t.Fatalf("rev-1's queue as lead reads it: %+v", rows)
		}
		role := keys(w.list(w.lead, url.Values{"waiting_on": {"role:reviewer"}}).Decisions)
		if role[dRev] != "answer" || role[dDelegated] != "final" || role[dOwn] != "answer" {
			t.Fatalf("role:reviewer's queue %v", role)
		}
		// Filters.
		if rows := w.list(w.lead, url.Values{"kind": {"scope"}}).Decisions; len(rows) != 1 || rows[0].Key != dScope {
			t.Fatalf("kind=scope: %+v", rows)
		}
		if rows := w.list(w.lead, url.Values{"workspace": {"PB"}}).Decisions; len(rows) != 0 {
			t.Fatalf("workspace=PB: %+v", rows)
		}
	})
}

// TestTicketQueue (R209 item 5's rulings): ticket= lists the decisions that
// wait on the ticket, of three kinds: an open decision wait on it, a
// decision about it, and a decision with a decision entry on it. It is the
// queue a ticket's composer reads and links to when more than two wait on
// the writer. Another ticket's are left out, and a ticket of a workspace
// the caller cannot read lists none. Guard decision_ticket.
func TestTicketQueue(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk, t2 := w.ticket(), w.ticket()
		dBlocks := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, nil)).Decision.Key
		dAbout := w.raise(w.impl, w.request("scope", "role:owner", nil, body{"about": []string{tk}})).Decision.Key
		dOther := w.raise(w.impl, w.request("scope", "role:owner", []string{t2}, nil)).Decision.Key
		dDone := w.raise(w.impl, w.request("technical", "role:owner", []string{tk}, nil)).Decision.Key
		w.answered(w.lead, dDone, body{"kind": "option", "option": "A"})

		got := keys(w.list(w.lead, url.Values{"waiting_on": {"me"}, "ticket": {tk}}).Decisions)
		if len(got) != 2 || got[dBlocks] != "answer" || got[dAbout] != "answer" {
			t.Fatalf("lead's queue for %s: %v; want %s and %s", tk, got, dBlocks, dAbout)
		}
		if got := keys(w.list(w.lead, url.Values{"waiting_on": {"me"}, "ticket": {t2}}).Decisions); len(got) != 1 || got[dOther] == "" {
			t.Fatalf("lead's queue for %s: %v; want %s", t2, got, dOther)
		}
		// Without waiting_on, every state: the answered one no longer blocks
		// the ticket, and its decision entry on it keeps it the ticket's.
		got = keys(w.list(w.lead, url.Values{"ticket": {tk}}).Decisions)
		_, hasBlocks := got[dBlocks]
		_, hasAbout := got[dAbout]
		_, hasDone := got[dDone]
		if len(got) != 3 || !hasBlocks || !hasAbout || !hasDone {
			t.Fatalf("%s's decisions: %v; want %s (its wait), %s (about it) and %s (its entry)", tk, got, dBlocks, dAbout, dDone)
		}
		if rows := w.list(w.lead, url.Values{"ticket": {"PB-1"}}).Decisions; len(rows) != 0 {
			t.Fatalf("ticket=PB-1: %+v", rows)
		}
	})
}

// TestSearchFindsWhy is appendix F22: "what did we decide about gift
// cards, and why": q matches each term, case-folded, in the question, the
// options, the reasons and the answers' words, superseded decisions
// included, and each row gives the answer verbatim, the reason, the chain
// and the tickets. Guard decision_search.
func TestSearchFindsWhy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		d1 := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, nil)).Decision.Key
		w.answered(w.lead, d1, body{"kind": "option", "option": "B", "comment": "Gift card first for now."})
		d2 := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, body{"supersedes": d1})).Decision.Key
		text := "A, but list the discount above the gift card on the receipt."
		w.answered(w.lead, d2, body{"kind": "change", "option": "A", "text": text, "comment": "Check the email receipt too."})
		w.raise(w.impl, body{"idempotency_key": w.key("raise"), "question": "Which font for the receipt?", "options": []any{
			body{"key": "S", "label": "Serif"}, body{"key": "M", "label": "Monospace"}},
			"recommendation": body{"option": "S"}, "addressee": "role:owner"})

		rows := w.list(w.impl, url.Values{"q": {"GIFT card"}, "workspace": {"PA"}}).Decisions
		got := map[string]api.DecisionRow{}
		for _, r := range rows {
			got[r.Key] = r
		}
		if len(rows) != 2 || got[d1].Key == "" || got[d2].Key == "" {
			t.Fatalf("q=GIFT card: %+v", rows)
		}
		r2 := got[d2]
		if r2.Answer == nil || r2.Answer.Text != text || r2.Answer.Kind != "change" || r2.Answer.By.Handle != apitest.LeadHandle ||
			r2.Reason != "Matches the terms; smallest change." || r2.Supersedes != d1 || len(r2.Tickets) != 1 || r2.Tickets[0] != tk {
			t.Fatalf("%s's row: %+v %+v", d2, r2, r2.Answer)
		}
		if got[d1].SupersededBy != d2 {
			t.Fatalf("%s's row: superseded_by %q", d1, got[d1].SupersededBy)
		}
		// A term only an answer's words hold.
		if rows := w.list(w.impl, url.Values{"q": {"email receipt"}}).Decisions; len(rows) != 1 || rows[0].Key != d2 {
			t.Fatalf("q=email receipt: %+v", rows)
		}
		// Terms are ANDed; LIKE's wildcards are plain text.
		if rows := w.list(w.impl, url.Values{"q": {"gift font"}}).Decisions; len(rows) != 0 {
			t.Fatalf("q=gift font: %+v", rows)
		}
		if rows := w.list(w.impl, url.Values{"q": {"%"}}).Decisions; len(rows) != 0 {
			t.Fatalf("q=%%: %+v", rows)
		}
		for _, r := range rows {
			if size := len(jsonOf(t, r)); size > api.DecisionSearchRowMax {
				t.Errorf("a search row is %d bytes", size)
			}
		}
	})
}

// TestAuthorityConfigValidation (appendix A6; slice 2b plan, section 4):
// config.change refuses, every problem at once, decision kinds whose order
// loosens authority, a human-only kind no human can answer, a kind in use
// removed, raise rules naming no kind, and no human-only reversal kind;
// config.validate lists the same; a sound change is stored. Guard
// authority_config.
func TestAuthorityConfigValidation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.raise(w.impl, w.request("process", "lead", nil, nil))
		cur := w.config()
		bad := cur.Config
		bad.DecisionKinds = []workflow.DecisionKind{
			{Name: "reversal", AnswerableBy: []string{"human"}, Roles: []string{"owner"}},
			{Name: "legal", AnswerableBy: []string{"human"}, Roles: []string{"legal-counsel"}},
			{Name: "technical", AnswerableBy: []string{"any"}, AutoDefault: true},
			{Name: "triage", AnswerableBy: []string{"role:coordinator"}, Ratification: "required"},
		}
		bad.RaiseRules = &workflow.RaiseRules{AgentDefaultKind: "scope", AgentKinds: []string{"technical"}}
		p := w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cur.ConfigVersion, "config": bad}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
		var details []string
		for _, v := range p.Violations {
			details = append(details, v.Detail)
		}
		text := strings.Join(details, "\n")
		for _, want := range []string{`"technical" is listed before "triage"`, `no human member can answer the human-only kind "legal"`,
			`the kind "process" is removed while decisions have it`, `the kind "scope" is not a decision kind`} {
			if !strings.Contains(text, want) {
				t.Errorf("violations %s; want %s", text, want)
			}
		}
		var val api.ConfigValidateOut
		w.lead.Call("config.validate", apitest.P{"ws": "PA"}, body{"config": bad}).WantStatus(t, http.StatusOK).JSON(t, &val)
		if val.Valid || val.Problems != len(p.Violations) {
			t.Errorf("config.validate: %d problems, valid %v; config.change refused %d", val.Problems, val.Valid, len(p.Violations))
		}
		noReversal := cur.Config
		noReversal.DecisionKinds = workflow.SeedDecisionKinds()[1:]
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cur.ConfigVersion, "config": noReversal}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
		// A sound change: a stricter ratification on technical.
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if c.DecisionKinds[i].Name == "technical" {
					c.DecisionKinds[i].MinDeadline = 2 * 3600
				}
			}
		})
	})
}

// TestLastAnswererKept (slice 2b plan, ruling 11): a member change, a
// removal or a disabled account that would leave a human-only kind with no
// human who can answer it is 422 no_eligible_answerer; once another human
// holds the role, it is made. Guard last_answerer.
func TestLastAnswererKept(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		member := func(handle string) api.MemberGetOut {
			var out api.MemberGetOut
			w.lead.Call("member.get", apitest.P{"ws": "PA", "handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		lead := member(apitest.LeadHandle)
		p := w.lead.Call("member.update", apitest.P{"ws": "PA", "handle": apitest.LeadHandle},
			body{"expected_version": lead.Member.Version, "roles": []string{}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		if !strings.Contains(p.Detail, "reversal") || !strings.Contains(p.Detail, "owner") {
			t.Fatalf("detail %q", p.Detail)
		}
		// Another owner, removed: fine; then lead's roles are kept.
		w.HumanWithRoles("ops-2", apitest.Admin, []string{"owner"}, "PA")
		w.lead.Call("member.update", apitest.P{"ws": "PA", "handle": apitest.LeadHandle},
			body{"expected_version": lead.Member.Version, "roles": []string{}}).WantStatus(t, http.StatusOK)
		ops := member("ops-2")
		w.lead.Call("member.remove", apitest.P{"ws": "PA", "handle": "ops-2"}, body{"expected_version": ops.Member.Version, "reason": "Left."}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		var pv api.PersonGetOut
		w.lead.Call("person.get", apitest.P{"handle": "ops-2"}, nil).WantStatus(t, http.StatusOK).JSON(t, &pv)
		w.lead.Call("person.update", apitest.P{"handle": "ops-2"}, body{"expected_version": pv.Person.Version, "disabled": true}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
	})
}
