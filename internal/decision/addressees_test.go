package decision_test

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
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

// several is a raise body addressed to each of to, by addressees alone.
func (w *world) several(kind string, to []string, fields body) body {
	b := w.request(kind, "", nil, fields)
	delete(b, "addressee")
	b["addressees"] = to
	return b
}

// waitingOn lists the keys decision.list's waiting_on=me gives c, each
// with what it waits for.
func (w *world) waitingOn(c *apitest.Client) string {
	w.t.Helper()
	var keys []string
	for _, r := range w.list(c, url.Values{"waiting_on": {"me"}}).Decisions {
		keys = append(keys, r.Key+":"+r.WaitingFor)
	}
	return strings.Join(keys, " ")
}

// TestSeveralAddressees (R406 part 2, BAT-184): a decision may be
// addressed to several people and roles. addressee stays the first and
// get returns the list; each of them is asked it, and the first answer
// settles it, recording whom it answered for. A person among them makes it
// human-only, so an agent addressed beside a person may not answer and no
// default applies; two agents each have it in their queue. With
// others_may_answer off only those named answer. Guards
// addressees_human_only and addressed_each.
func TestSeveralAddressees(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		sam := w.HumanWithRoles("sam", apitest.Member, nil, "PA")
		impl2 := w.Agent("impl-2", "box-b", "implementer", apitest.WithScopes("read", "write", "decide"))

		// To lead and the designers: addressee is the first, addressees the
		// list; lead, a person, makes it human-only. An old client's
		// addressee alone is a list of one.
		key := w.raise(w.impl, w.several("technical", []string{"lead", "role:designer"}, nil)).Decision.Key
		v := w.get(w.lead, key)
		if v.Addressee != "lead" || !slices.Equal(v.Addressees, []string{"lead", "role:designer"}) || !v.HumanOnly {
			t.Fatalf("get: addressee %q, addressees %v, human_only %v", v.Addressee, v.Addressees, v.HumanOnly)
		}
		one := w.raise(w.impl, w.request("technical", "rev-1", nil, nil)).Decision.Key
		if v := w.get(w.lead, one); v.Addressee != "rev-1" || !slices.Equal(v.Addressees, []string{"rev-1"}) {
			t.Fatalf("an old client's raise: addressee %q, addressees %v", v.Addressee, v.Addressees)
		}
		// Each is asked it; sam, who may answer, is not.
		if got := w.waitingOn(ines); got != key+":answer" {
			t.Errorf("ines's waiting_on=me: %q", got)
		}
		if got := w.waitingOn(sam); strings.Contains(got, key) {
			t.Errorf("sam's waiting_on=me: %q", got)
		}
		// ines answers first and settles it, for role:designer; lead's
		// answer after is refused.
		ack := w.answered(ines, key, body{"kind": "option", "option": "B"})
		if v := w.get(w.lead, key); v.State != api.DecisionAnswered || v.EffectiveAnswer == nil || v.EffectiveAnswer.ID != ack.Answer ||
			v.EffectiveAnswer.Addressee != "role:designer" {
			t.Fatalf("after ines's answer: %s, %+v", v.State, v.EffectiveAnswer)
		}
		if r := w.answer(w.lead, key, body{"kind": "option", "option": "A"}); r.Status == http.StatusCreated {
			t.Errorf("a second answer to %s was taken", key)
		}

		// The floor: rev-1 addressed beside lead may not answer, has nothing
		// in its queue, and its default is stored as escalate.
		out := w.raise(w.impl, w.several("technical", []string{"rev-1", "lead"}, w.withDefault(5*time.Hour, "apply_default", nil)))
		floor := out.Decision.Key
		if len(out.Changed) != 1 || out.Changed[0].Field != "on_deadline" || out.Changed[0].Why != "human_only" {
			t.Errorf("rev-1 and lead's default: %+v", out.Changed)
		}
		if v := w.get(w.lead, floor); !v.HumanOnly {
			t.Errorf("%s to rev-1 and lead is not human-only", floor)
		}
		w.answer(w.rev, floor, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		if got := w.waitingOn(w.rev); got != one+":answer" {
			t.Errorf("rev-1's waiting_on=me with %s to rev-1 and lead: %q", floor, got)
		}

		// Two agents: each has it in its queue; impl-2, the second,
		// answers it.
		agents := w.raise(w.impl, w.several("technical", []string{"rev-1", "impl-2"}, nil)).Decision.Key
		if got := w.waitingOn(impl2); got != agents+":answer" {
			t.Errorf("impl-2's waiting_on=me: %q", got)
		}
		if got := w.waitingOn(w.rev); got != one+":answer "+agents+":answer" {
			t.Errorf("rev-1's waiting_on=me: %q", got)
		}
		w.answered(impl2, agents, body{"kind": "option", "option": "A", "reasoning": "Matches the terms."})
		if v := w.get(w.lead, agents); v.State != api.DecisionAnswered || v.EffectiveAnswer.Addressee != "impl-2" {
			t.Errorf("impl-2's answer: %s, for %q", v.State, v.EffectiveAnswer.Addressee)
		}

		// With others_may_answer off, only those named answer: sam is
		// refused, naming them all; ines answers.
		off := false
		w.changeConfig(func(c *workflow.Config) { c.OthersMayAnswer = &off })
		only := w.raise(w.impl, w.several("scope", []string{"lead", "role:designer"}, nil)).Decision.Key
		p := w.answer(sam, only, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		if want := only + " is addressed to lead and role:designer; sam is not lead or acting as designer."; p.Detail != want {
			t.Errorf("detail %q, want %q", p.Detail, want)
		}
		if p.WhoCan == nil || !slices.Equal(p.WhoCan.Actors, []string{"lead", "ines"}) || !slices.Equal(p.WhoCan.Roles, []string{"designer"}) {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		w.answered(ines, only, body{"kind": "option", "option": "A"})
		w.Check(t)
	})
}

// TestAddresseesShape (R406 part 2): addressees names at least one party,
// each once; addressee beside it must be its first; any_human asks every
// person, so it stands alone; each must be a member. Guards
// addressee_first and any_human_alone.
func TestAddresseesShape(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		field := func(what string, b body, status int, code, name string) {
			t.Helper()
			p := w.tryRaise(w.impl, b).WantProblem(t, status, code)
			if !strings.Contains(p.Field+" "+jsonOf(t, p.Violations), name) {
				t.Errorf("%s: field %q, violations %s; want %s", what, p.Field, jsonOf(t, p.Violations), name)
			}
		}
		b := w.several("technical", []string{"lead", "rev-1"}, nil)
		b["addressee"] = "rev-1"
		field("addressee not the first", b, http.StatusBadRequest, problem.CodeValidationFailed, "addressee")
		b["addressee"] = "lead"
		w.raise(w.impl, b)
		field("any_human beside lead", w.several("technical", []string{"any_human", "lead"}, nil), http.StatusBadRequest, problem.CodeValidationFailed, "addressees")
		nobody := w.request("technical", "", nil, nil)
		delete(nobody, "addressee")
		field("nobody", nobody, http.StatusBadRequest, problem.CodeValidationFailed, "addressee")
		field("not a member", w.several("technical", []string{"lead", "nobody-here"}, nil), http.StatusUnprocessableEntity, problem.CodeNotMember, "addressees[1]")
		if r := w.tryRaise(w.impl, w.several("technical", []string{"lead", "lead"}, nil)); r.Status == http.StatusCreated {
			t.Errorf("lead twice was taken")
		}
		w.Check(t)
	})
}

// TestAmendAddressees (R406 part 2): the raiser may narrow the list or add
// people to it, never make a human-only request one agents may answer:
// dropping lead from lead and rev-1 is refused. Guard amend_authority.
func TestAmendAddressees(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		key := w.raise(w.impl, w.several("technical", []string{"lead", "rev-1"}, nil)).Decision.Key
		amend := func(to ...string) *apitest.Response {
			return w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version,
				"idempotency_key": w.key("amend"), "addressees": to})
		}
		amend("rev-1").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFieldImmutable)
		amend("lead").WantStatus(t, http.StatusOK)
		amend("lead", "role:designer").WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, key); v.Addressee != "lead" || !slices.Equal(v.Addressees, []string{"lead", "role:designer"}) || !v.HumanOnly {
			t.Errorf("after amending: addressee %q, addressees %v, human_only %v", v.Addressee, v.Addressees, v.HumanOnly)
		}
		w.Check(t)
	})
}

// TestReclassifySeveralAddressees (R406 part 2, appendix A6): an answered
// decision that asked several, reclassified, raises its successor asking
// the stricter kind's role alone: the row, get and the successor's
// decision.raised all say so, and the replay check agrees.
func TestReclassifySeveralAddressees(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl2 := w.Agent("impl-2", "box-b", "implementer", apitest.WithScopes("read", "write", "decide"))
		d1 := w.raise(w.impl, w.several("technical", []string{"role:reviewer", "impl-2"}, nil)).Decision.Key
		w.answered(w.rev, d1, body{"kind": "option", "option": "B"})
		var out api.DecisionReclassifyOut
		w.reclassify(w.lead, d1, "product-direction").WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Successor == nil {
			t.Fatalf("reclassify: no successor: %+v", out)
		}
		d2 := out.Successor.Key
		if v := w.get(w.lead, d2); v.Addressee != "role:owner" || !slices.Equal(v.Addressees, []string{"role:owner"}) {
			t.Errorf("the successor: addressee %q, addressees %v", v.Addressee, v.Addressees)
		}
		ev := w.lastEvent("decision.raised")
		if ev["key"] != d2 || ev["reclassifies"] != d1 || ev["addressee"] != "role:owner" || !reflect.DeepEqual(ev["addressees"], []any{"role:owner"}) {
			t.Errorf("the successor's decision.raised: %v", ev)
		}
		if got := w.waitingOn(impl2); strings.Contains(got, d2) {
			t.Errorf("impl-2, asked the old one, waits on the successor: %q", got)
		}
		w.Check(t)
	})
}

// TestSeveralAddresseesOwed (R406 part 2): a decision asked of lead and
// the designers, blocking a ticket, is owed by each. The move's refusal
// and wait.get name both under owed_by.parties, the party first, and the
// ticket's current-state view names both under the brief's addressees.
// Asked of one, neither list is given.
func TestSeveralAddresseesOwed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		both := []string{"lead", "role:designer"}
		tk := w.ticket()
		raised := w.raise(w.impl, w.several("technical", both, body{"blocks": []string{tk}}))
		one := w.ticket()
		w.raise(w.impl, w.request("technical", "lead", []string{one}, nil))
		type owed struct {
			Party   string   `json:"party"`
			Parties []string `json:"parties"`
		}
		for _, c := range []struct {
			tk   string
			want []string
		}{{tk, both}, {one, nil}} {
			var waits []struct {
				Target string `json:"target"`
				OwedBy owed   `json:"owed_by"`
			}
			extra(t, w.move(w.impl, c.tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked), "waits", &waits)
			if len(waits) != 1 || waits[0].OwedBy.Party != "lead" || !slices.Equal(waits[0].OwedBy.Parties, c.want) {
				t.Errorf("%s's move refused, naming %+v; want lead, parties %v", c.tk, waits, c.want)
			}
			var tg api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": c.tk, "view": "current"}, nil).WantStatus(t, http.StatusOK).JSON(t, &tg)
			if ds := tg.Current.Decisions.Decisions; len(ds) != 1 || ds[0].Addressee != "lead" || !slices.Equal(ds[0].Addressees, c.want) {
				t.Errorf("%s's current-state decisions: %+v; want lead, addressees %v", c.tk, ds, c.want)
			}
		}
		var wv api.WaitGetOut
		w.lead.Call("wait.get", apitest.P{"key": tk, "id": raised.WaitsCreated[0].Wait}, nil).WantStatus(t, http.StatusOK).JSON(t, &wv)
		if o := wv.Wait.OwedBy; o.Party != "lead" || !slices.Equal(o.Parties, both) {
			t.Errorf("wait.get's owed_by: %+v; want lead, parties %v", o, both)
		}
		w.Check(t)
	})
}
