package decision_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestOthersMayAnswerSetting (ruling R50, the owner's answer to O6): a
// workspace's others_may_answer is on when absent, so a human with the
// kind's authority answers a request addressed to another human (R49).
// Once an admin turns it off with config.change, only the human addressed
// answers or delegates such a request; anyone else gets 403 not_addressee
// naming the addressee, recorded. Requests addressed to a role or to any
// human are unaffected, and so are admins after escalation, a delegate's
// final, ratify and override (ruling R88: the human not addressed sends
// each). Guard others_may_answer.
func TestOthersMayAnswerSetting(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pat := w.HumanWithRoles("pat", apitest.Member, []string{"owner"}, "PA")
		before := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		if cfg := w.config(); cfg.Config.OthersMayAnswer != nil {
			t.Fatalf("a config that never named others_may_answer stores %v", *cfg.Config.OthersMayAnswer)
		}
		ack := w.answered(pat, before, body{"kind": "option", "option": "A"})
		if v := w.get(w.lead, before); v.EffectiveAnswer == nil || v.EffectiveAnswer.ID != ack.Answer || v.EffectiveAnswer.Addressee != "lead" {
			t.Fatalf("pat's answer for lead: %+v", v.EffectiveAnswer)
		}

		off := false
		w.changeConfig(func(c *workflow.Config) { c.OthersMayAnswer = &off })
		toLead := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		p := w.answer(pat, toLead, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		if p.WhoCan == nil || len(p.WhoCan.Actors) != 1 || p.WhoCan.Actors[0] != "lead" {
			t.Fatalf("who_can %+v", p.WhoCan)
		}
		// The detail is true of pat, who is in a web session (finding r-23).
		if want := toLead + " is addressed to lead; pat is not lead."; p.Detail != want {
			t.Errorf("detail %q, want %q", p.Detail, want)
		}
		w.answer(pat, toLead, body{"kind": "delegate", "delegate_to": "role:reviewer", "comment": "Decide on the checkout suite's evidence."}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		if v := w.get(w.lead, toLead); v.State != api.DecisionOpen || len(v.Answers) != 0 {
			t.Fatalf("a refused answer changed %s: %s, %d answers", toLead, v.State, len(v.Answers))
		}
		w.answered(w.lead, toLead, body{"kind": "option", "option": "B"})

		// A role, or any human, is answered as before.
		w.answered(pat, w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key, body{"kind": "option", "option": "A"})
		w.answered(pat, w.raise(w.impl, w.request("scope", "any_human", nil, nil)).Decision.Key, body{"kind": "option", "option": "A"})

		// Addressed to pat, lead (admin and owner) may not answer until the
		// request is escalated.
		toPat := w.raise(w.impl, w.request("product-direction", "pat", nil, w.withDefault(time.Hour, "escalate", nil))).Decision.Key
		w.answer(w.lead, toPat, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		w.Clock.Advance(time.Hour + time.Second)
		w.tick()
		if v := w.get(w.lead, toPat); v.EscalatedAt == 0 {
			t.Fatalf("%s was not escalated", toPat)
		}
		w.answered(w.lead, toPat, body{"kind": "option", "option": "A"})

		// R50's other exceptions (ruling R88): with the setting still off,
		// lead, who is not pat, sends a delegate's final, a ratify and an
		// override on requests addressed to pat.
		final := func() body {
			return body{"kind": "final", "option": "B", "reasoning": "Both orders measured; B passes every case.",
				"evidence": []any{body{"url": "https://ci.example.org/runs/9", "url_kind": "ci_run"}}}
		}
		// A delegate's final: pat delegates to lead by handle; lead's plain
		// answer is still not lead's to give, its final is.
		toLeadFinal := w.raise(w.impl, w.request("scope", "pat", nil, nil)).Decision.Key
		w.answered(pat, toLeadFinal, body{"kind": "delegate", "delegate_to": "lead"})
		w.answer(w.lead, toLeadFinal, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		if a := w.answered(w.lead, toLeadFinal, final()); !a.ResolvedDelegation || a.Decision.State != api.DecisionAnswered {
			t.Fatalf("lead's final as pat's delegate: %+v", a)
		}
		// Ratify: rev-1's final, as pat's delegate, waits on lead (impl-1's
		// responsible human), who ratifies it.
		toRatify := w.raise(w.impl, w.request("technical", "pat", nil, body{"requires_ratification": true})).Decision.Key
		w.answered(pat, toRatify, body{"kind": "delegate", "delegate_to": "rev-1"})
		w.answered(w.rev, toRatify, final())
		if v := w.get(w.lead, toRatify); v.Ratification != api.RatificationPending || v.RatifiedBy != "lead" {
			t.Fatalf("%s before the ratify: ratification %q by %q", toRatify, v.Ratification, v.RatifiedBy)
		}
		if a := w.answered(w.lead, toRatify, body{"kind": "ratify", "comment": "Agreed."}); a.Decision.Ratification != api.RatificationRatified {
			t.Fatalf("lead's ratify: %+v", a.Decision)
		}
		// Override: lead overrides rev-1's final on a request addressed to pat.
		toOverride := w.raise(w.impl, w.request("technical", "pat", nil, nil)).Decision.Key
		w.answered(pat, toOverride, body{"kind": "delegate", "delegate_to": "rev-1"})
		first := w.answered(w.rev, toOverride, final())
		if ov := w.answered(w.lead, toOverride, body{"kind": "override", "option": "A", "text": "A: the terms page says discount first."}); len(ov.Overridden) != 1 || ov.Overridden[0] != first.Answer {
			t.Fatalf("lead's override: %+v", ov)
		}

		w.RunJob(t, "secevent.flush")
		if n := w.count("SELECT COUNT(*) FROM security_event WHERE code = 'not_addressee'"); n == 0 {
			t.Errorf("the refused answers were not recorded")
		}
		w.Check(t)
	})
}
