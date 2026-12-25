package decision_test

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/wait"
	"baton/internal/workflow"
)

// config reads PA's config.
func (w *world) config() api.ConfigGetOut {
	w.t.Helper()
	var out api.ConfigGetOut
	w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// changeConfig applies change to PA's config as lead, which must succeed.
func (w *world) changeConfig(change func(*workflow.Config)) {
	w.t.Helper()
	cur := w.config()
	change(&cur.Config)
	w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cur.ConfigVersion, "config": cur.Config}).
		WantStatus(w.t, http.StatusOK)
}

// TestRaiserCannotWeakenKind (appendix A6): an agent may raise any
// human-only kind, and of the kinds agents answer only those raise_rules
// lists; any other, or none, becomes agent_default_kind, as the reply
// says. A human raises any kind. Guard raise_rules.
func TestRaiserCannotWeakenKind(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// A kind agents answer that raise_rules leaves out.
		w.changeConfig(func(c *workflow.Config) {
			c.DecisionKinds = append(c.DecisionKinds, workflow.DecisionKind{Name: "triage", AnswerableBy: []string{workflow.AnswerableAny},
				AutoDefault: true})
		})
		out := w.raise(w.impl, w.request("triage", "role:reviewer", nil, nil))
		if out.Decision.Kind != "scope" || len(out.Changed) != 1 ||
			out.Changed[0] != (api.RaiseChange{Field: "kind", Sent: "triage", Stored: "scope", Why: "raise_rules"}) {
			t.Fatalf("an agent's triage request: %+v", out)
		}
		if v := w.get(w.lead, out.Decision.Key); v.Kind != "scope" || !v.HumanOnly {
			t.Fatalf("stored as %s, human_only %v", v.Kind, v.HumanOnly)
		}
		// No kind: agent_default_kind, with nothing sent to report.
		b := w.request("", "role:owner", nil, nil)
		if out := w.raise(w.impl, b); out.Decision.Kind != "scope" || len(out.Changed) != 0 {
			t.Fatalf("an agent's request with no kind: %+v", out)
		}
		// Listed kinds, and human-only ones, keep their kind.
		for _, k := range []string{"technical", "process", "merge", "product-direction"} {
			if out := w.raise(w.impl, w.request(k, "role:owner", nil, nil)); out.Decision.Kind != k || len(out.Changed) != 0 {
				t.Errorf("an agent's %s request: %+v", k, out)
			}
		}
		// A human raises any kind.
		if out := w.raise(w.lead, w.request("triage", "role:reviewer", nil, nil)); out.Decision.Kind != "triage" {
			t.Errorf("lead's triage request: %+v", out)
		}
		// An unknown kind is refused.
		w.tryRaise(w.impl, w.request("nonesuch", "role:owner", nil, nil)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		w.Check(t)
	})
}

// TestDeadlineTooSoon (appendix A6): a default's deadline is at least the
// kind's min_deadline after the raise (422 deadline_too_soon, giving the
// earliest allowed time). Guard min_deadline.
func TestDeadlineTooSoon(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		now := w.Clock.NowMs()
		def := func(after time.Duration) body {
			return body{"default": body{"option": "A", "deadline": now + after.Milliseconds(), "on_deadline": "apply_default"}}
		}
		p := w.tryRaise(w.impl, w.request("technical", "role:reviewer", nil, def(time.Hour))).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDeadlineTooSoon)
		var earliest int64
		extra(t, p, "earliest", &earliest)
		if earliest != now+(4*time.Hour).Milliseconds() || !strings.Contains(p.Detail, "4h0m0s") {
			t.Fatalf("earliest %d (want %d); detail %q", earliest, now+(4*time.Hour).Milliseconds(), p.Detail)
		}
		w.raise(w.impl, w.request("technical", "role:reviewer", nil, def(4*time.Hour)))
		w.tryRaise(w.impl, w.request("process", "lead", nil, def(23*time.Hour))).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDeadlineTooSoon)
		if n := w.count("SELECT COUNT(*) FROM decision"); n != 1 {
			t.Fatalf("%d decisions stored", n)
		}
	})
}

// TestSupersedesOrUnrelated (appendix A6): a request blocking a ticket
// that carries an answered human-backed decision says whether it replaces
// it: supersedes or unrelated_to, else 422 supersedes_or_unrelated_required
// naming it. Guard supersedes_required.
func TestSupersedesOrUnrelated(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		d1 := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, nil)).Decision.Key
		w.answered(w.lead, d1, body{"kind": "option", "option": "A"})
		p := w.tryRaise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
		var inForce []string
		extra(t, p, "in_force", &inForce)
		if len(inForce) != 1 || inForce[0] != d1 {
			t.Fatalf("in_force %v; want [%s]", inForce, d1)
		}
		unrelated := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, body{"unrelated_to": []string{d1}}))
		if unrelated.Decision.Kind != "technical" {
			t.Fatalf("unrelated: %+v", unrelated)
		}
		if v := w.get(w.lead, unrelated.Decision.Key); len(v.UnrelatedTo) != 1 || v.UnrelatedTo[0] != d1 {
			t.Fatalf("unrelated_to %v", v.UnrelatedTo)
		}
		// A ticket carrying an agent's answer needs neither.
		t2 := w.ticket()
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t2}, nil)).Decision.Key
		w.answered(w.rev, d3, body{"kind": "option", "option": "B"})
		w.raise(w.impl, w.request("technical", "role:reviewer", []string{t2}, nil))
		w.Check(t)
	})
}

// TestSupersedeHumanBackedIsReversal (appendix A6, F9): a request
// superseding a human-backed decision is stored as a reversal, whatever
// kind it was sent with, so only humans with reversal authority answer it;
// its answer supersedes the old one, whose entries collapse. Guard
// reversal_kind.
func TestSupersedeHumanBackedIsReversal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		d1 := w.raise(w.impl, w.request("technical", "lead", []string{tk}, nil)).Decision.Key
		first := w.answered(w.lead, d1, body{"kind": "option", "option": "B", "comment": "Gift card first for now."})
		out := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, body{"supersedes": d1, "urgency": "high"}))
		if out.Decision.Kind != workflow.ReversalKind || out.Decision.SupersedesVersion != 2 || len(out.Changed) != 1 ||
			out.Changed[0] != (api.RaiseChange{Field: "kind", Sent: "technical", Stored: "reversal", Why: "reversal"}) {
			t.Fatalf("raise: %+v", out)
		}
		d2 := out.Decision.Key
		w.answer(w.rev, d2, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		ack := w.answered(w.lead, d2, body{"kind": "change", "option": "A", "text": "A, but list the discount above the gift card."})
		if len(ack.Superseded) != 1 || ack.Superseded[0] != d1 {
			t.Fatalf("superseded %v", ack.Superseded)
		}
		old := w.get(w.lead, d1)
		if old.SupersededBy != d2 || old.InForce {
			t.Fatalf("%s after: superseded_by %q, in force %v", d1, old.SupersededBy, old.InForce)
		}
		e := w.entry(tk, first.EntriesCreated[0].Entry)
		if e.State != api.EntrySuperseded || e.Why == nil || e.Why.Reason != "superseded" || e.Why.By != ack.EntriesCreated[0].Entry {
			t.Fatalf("%s's entry: %s %+v", d1, e.State, e.Why)
		}
		w.Check(t)
	})
}

// TestTwoAnswersOneSupersedes (appendix A6, E6): of two requests
// superseding one decision, only the first answered supersedes it; the
// second's answer is 409 supersession_conflict naming the first, and
// changes nothing. Guard supersede_once.
func TestTwoAnswersOneSupersedes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).Decision.Key
		w.answered(w.rev, d1, body{"kind": "option", "option": "B"})
		d2 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"supersedes": d1})).Decision.Key
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"supersedes": d1})).Decision.Key
		w.answered(w.rev, d2, body{"kind": "option", "option": "A"})
		before := w.get(w.lead, d3)
		p := w.answer(w.rev, d3, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusConflict, problem.CodeSupersessionConflict)
		var newer string
		extra(t, p, "newer", &newer)
		if newer != d2 {
			t.Fatalf("supersession_conflict names %s; want %s", newer, d2)
		}
		after := w.get(w.lead, d3)
		if after.Version != before.Version || after.State != api.DecisionOpen {
			t.Fatalf("%s changed: %+v", d3, after)
		}
		if v := w.get(w.lead, d1); v.SupersededBy != d2 {
			t.Fatalf("%s superseded_by %q", d1, v.SupersededBy)
		}
		// A request naming the superseded one is refused at the raise too.
		p = w.tryRaise(w.impl, w.request("technical", "role:reviewer", nil, body{"supersedes": d1})).
			WantProblem(t, http.StatusConflict, problem.CodeSupersessionConflict)
		if !strings.Contains(p.Detail, d2) {
			t.Fatalf("detail %q", p.Detail)
		}
		w.Check(t)
	})
}

var _ = fmt.Sprint

// TestBlocksOpenTicketsWithRoom (slice 2b plan, section 2): a request
// blocks only open tickets with room for one more wait. A raise naming a
// closed ticket and a ticket holding 20 open waits is refused with both
// broken rules at once, 422 ticket_closed and too_many_waits on
// fields.blocks, and stores nothing; an amendment adding them is refused
// the same way and leaves the request as it was. Guards wait_ticket_closed
// and wait_limit.
func TestBlocksOpenTicketsWithRoom(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		full := w.ticket()
		for i := 0; i < wait.MaxOpen; i++ {
			w.raise(w.lead, w.request("technical", "rev-1", []string{full}, nil))
		}
		shut := w.ticket()
		w.closeTicket(shut)
		amended := w.raise(w.impl, w.request("technical", "rev-1", nil, nil)).Decision.Key
		decisions, waits := w.count("SELECT COUNT(*) FROM decision"), w.count("SELECT COUNT(*) FROM wait")
		head := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'")
		both := func(what string, p *problem.Problem) {
			t.Helper()
			got := map[string]string{}
			for _, v := range p.Violations {
				got[v.Code] = v.Field + " " + v.Detail
			}
			closed, ok1 := got[problem.CodeTicketClosed]
			room, ok2 := got[problem.CodeTooManyWaits]
			if !ok1 || !ok2 || len(p.Violations) != 2 || !strings.HasPrefix(closed, "fields.blocks "+shut+" is Won't fix, a closed state") ||
				!strings.HasPrefix(room, fmt.Sprintf("fields.blocks %s already has %d open waits", full, wait.MaxOpen)) {
				t.Fatalf("%s: violations %+v; want ticket_closed on %s and too_many_waits on %s, at once", what, p.Violations, shut, full)
			}
		}
		b := w.request("technical", "rev-1", []string{shut, full}, nil)
		both("the raise", w.tryRaise(w.lead, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed))
		v := w.get(w.impl, amended).Version
		r := w.impl.Call("decision.amend", apitest.P{"key": amended}, body{"idempotency_key": w.key("amend"), "expected_version": v,
			"fields": body{"blocks": []string{shut, full}}})
		both("the amendment", r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed))
		if n := w.count("SELECT COUNT(*) FROM decision"); n != decisions {
			t.Errorf("%d decisions after the refusals; want %d", n, decisions)
		}
		if n := w.count("SELECT COUNT(*) FROM wait"); n != waits {
			t.Errorf("%d waits after the refusals; want %d", n, waits)
		}
		if n := w.count("SELECT COUNT(*) FROM wait WHERE state = 'open'"); n != wait.MaxOpen {
			t.Errorf("%d open waits; want %s's %d", n, full, wait.MaxOpen)
		}
		if n := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'"); n != head {
			t.Errorf("the refusals recorded %d events", n-head)
		}
		if d := w.get(w.impl, amended); d.Version != v || len(d.Blocks) != 0 {
			t.Errorf("%s after the refused amendment: version %d, blocks %v", amended, d.Version, d.Blocks)
		}
		w.Check(t)
	})
}

// TestUnrelatedToNamesEach (appendix A6; review r-13): a request blocking
// tickets that carry human-backed decisions in force names each of them,
// in supersedes or unrelated_to; a key of another decision says nothing
// about them, so the refusal names those left out, and naming them all is
// accepted. Guard unrelated_each.
func TestUnrelatedToNamesEach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2 := w.ticket(), w.ticket()
		d1 := w.raise(w.impl, w.request("scope", "role:owner", []string{t1}, nil)).Decision.Key
		w.answered(w.lead, d1, body{"kind": "option", "option": "A"})
		d2 := w.raise(w.impl, w.request("scope", "role:owner", []string{t2}, nil)).Decision.Key
		w.answered(w.lead, d2, body{"kind": "option", "option": "B"})
		other := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		for _, c := range []struct {
			fields body
			want   []string
		}{
			{body{"unrelated_to": []string{other}}, []string{d1, d2}},
			{body{"unrelated_to": []string{d1}}, []string{d2}},
			{body{"supersedes": d2}, []string{d1}},
		} {
			p := w.tryRaise(w.impl, w.request("technical", "role:reviewer", []string{t1, t2}, c.fields)).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
			var inForce []string
			extra(t, p, "in_force", &inForce)
			if !reflect.DeepEqual(inForce, c.want) {
				t.Fatalf("with %v: in_force %v; want %v", c.fields, inForce, c.want)
			}
		}
		w.raise(w.impl, w.request("technical", "role:reviewer", []string{t1, t2}, body{"unrelated_to": []string{d1, d2}}))
		w.raise(w.lead, w.request("scope", "role:owner", []string{t1, t2}, body{"supersedes": d2, "unrelated_to": []string{d1}}))
		w.Check(t)
	})
}

// TestRaiseAddresseeMayAnswer (R406): a decision asked of a person who may
// not answer its kind, or of a role none of whose holders may, would wait
// in nobody's Waiting on you until it escalated, so the raise is refused, 422
// no_eligible_answerer on addressee: the detail names the kind and the
// role that answers it, who_can names its holders, and the fix says to
// address one of them or choose another kind. An owner, role owner, any
// human, a kind naming no roles and a role only agents hold are raised as
// before. decision.amend's re-address, or a stricter kind, is checked
// alike, and so is decision.reclassify of an open decision, on kind, for
// each it asks; an amendment that keeps both, of a decision raised before
// its kind named the role, is not. Asking several, each is checked as one
// alone would be, on addressees[i]; an amendment keeps one it already
// asked and checks one new to it, and one that narrows the list checks
// each it keeps. When no member at all could answer it, the refusal names
// the field sent. Guard addressee_may_answer.
func TestRaiseAddresseeMayAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		refused := func(what, field string, p *problem.Problem) {
			t.Helper()
			if p.Field != field || !strings.Contains(p.Detail, "a 'product-direction' decision") || !strings.Contains(p.Detail, "only humans with role owner") ||
				!strings.Contains(p.Fix, "or choose another kind") || p.WhoCan == nil || fmt.Sprint(p.WhoCan.Actors) != "[lead]" {
				t.Errorf("%s: field %q, detail %q, fix %q, who_can %+v", what, p.Field, p.Detail, p.Fix, p.WhoCan)
			}
		}
		for _, to := range []string{"pat", "role:designer"} {
			refused("product-direction to "+to, "addressee", w.tryRaise(w.impl, w.request("product-direction", to, nil, nil)).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		}
		refused("product-direction to lead and pat", "addressees[1]", w.tryRaise(w.impl, w.several("product-direction", []string{"lead", "pat"}, nil)).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		w.raise(w.impl, w.several("product-direction", []string{"lead", "role:owner"}, nil))
		for _, c := range []struct{ kind, to string }{
			{"product-direction", "lead"}, {"product-direction", "role:owner"}, {"product-direction", "any_human"}, {"scope", "pat"},
			{"technical", "role:reviewer"},
		} {
			w.raise(w.impl, w.request(c.kind, c.to, nil, nil))
		}

		amend := func(key string, b body) *apitest.Response {
			b["expected_version"] = w.get(w.lead, key).Version
			return w.impl.Call("decision.amend", apitest.P{"key": key}, b)
		}
		toLead := w.raise(w.impl, w.request("product-direction", "lead", nil, nil)).Decision.Key
		refused("re-addressed to pat", "addressee", amend(toLead, body{"addressee": "pat"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		refused("re-addressed to lead and pat", "addressees[1]", amend(toLead, body{"addressees": []string{"lead", "pat"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		amend(toLead, body{"addressee": "role:owner"}).WantStatus(t, http.StatusOK)
		toPat := w.raise(w.impl, w.request("scope", "pat", nil, nil)).Decision.Key
		refused("scope to pat made product-direction", "addressee", amend(toPat, body{"kind": "product-direction"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		refused("scope to pat reclassified as product-direction", "kind", w.reclassify(w.lead, toPat, "product-direction").
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		toBoth := w.raise(w.impl, w.several("scope", []string{"lead", "pat"}, nil)).Decision.Key
		refused("scope to lead and pat reclassified as product-direction", "kind", w.reclassify(w.lead, toBoth, "product-direction").
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer))
		toOwners := w.raise(w.impl, w.several("scope", []string{"lead", "role:owner"}, nil)).Decision.Key
		w.reclassify(w.lead, toOwners, "product-direction").WantStatus(t, http.StatusOK)
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if c.DecisionKinds[i].Name == "scope" {
					c.DecisionKinds[i].Roles = []string{"owner"}
				}
			}
		})
		amend(toPat, body{"question": "Which applies first, now that scope is the owners'?"}).WantStatus(t, http.StatusOK)
		if p := amend(toPat, body{"addressees": []string{"pat", "dee"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer); p.Field != "addressees[1]" ||
			!strings.HasPrefix(p.Detail, "dee may not answer a 'scope' decision") {
			t.Errorf("dee added beside pat: field %q, detail %q", p.Field, p.Detail)
		}
		amend(toPat, body{"addressees": []string{"pat", "lead"}}).WantStatus(t, http.StatusOK)
		// Narrowed again to pat alone, who may no longer answer scope, pat is
		// checked: lead would leave and nobody would count it.
		if p := amend(toPat, body{"addressees": []string{"pat"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer); p.Field != "addressees[0]" ||
			!strings.HasPrefix(p.Detail, "pat may not answer a 'scope' decision") {
			t.Errorf("narrowed to pat: field %q, detail %q", p.Field, p.Detail)
		}
		// No member at all could answer it: the refusal names the field sent.
		// Every kind agents may answer needs a role no one holds, so the
		// kinds stay strictest first.
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if !c.DecisionKinds[i].HumanOnly() {
					c.DecisionKinds[i].Roles = []string{"auditor"}
				}
			}
		})
		for _, c := range []struct {
			field string
			b     body
		}{{"addressee", w.request("technical", "pat", nil, nil)}, {"addressees", w.several("technical", []string{"pat", "lead"}, nil)}} {
			if p := w.tryRaise(w.impl, c.b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer); p.Field != c.field ||
				!strings.HasPrefix(p.Detail, "No member of PA could answer") {
				t.Errorf("technical, which no one may answer, sent as %s: field %q, detail %q", c.field, p.Field, p.Detail)
			}
		}
		w.Check(t)
	})
}
