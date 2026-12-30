package decision_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// own is an agent's record of its own decision on tickets, with extra's
// fields put over it.
func (w *world) own(kind string, tickets []string, extra body) body {
	b := body{"idempotency_key": w.key("own"), "kind": kind, "decided": "Receipts older than two years open as PDF only",
		"why": "The old template is gone; the PDFs were kept.", "source": "pull request 47", "tickets": tickets}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func (w *world) recordOwn(c *apitest.Client, b body) *apitest.Response {
	w.t.Helper()
	return c.Call("decision.record_own", apitest.P{"ws": "PA"}, b)
}

func (w *world) recordedOwn(c *apitest.Client, b body) api.DecisionRecordOut {
	w.t.Helper()
	var out api.DecisionRecordOut
	w.recordOwn(c, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out
}

// setKinds changes who may answer the workspace's kinds.
func (w *world) setKinds(change func(k *workflow.DecisionKind)) {
	w.t.Helper()
	w.changeConfig(func(c *workflow.Config) {
		kinds := c.DecisionKindList()
		for i := range kinds {
			change(&kinds[i])
		}
		c.DecisionKinds = kinds
	})
}

// ratifies lists what waits under c's Ratify.
func (w *world) ratifies(c *apitest.Client) []string {
	w.t.Helper()
	var keys []string
	for _, r := range w.list(c, url.Values{"waiting_on": {"me"}, "own_records": {"true"}}).Decisions {
		if r.WaitingFor == "ratify" {
			keys = append(keys, r.Key)
		}
	}
	return keys
}

// TestRecordOwn (BAT-185): an agent records a decision it made without
// asking. It is the agent's, never a person's; it waits for its person
// under Ratify, holds no ticket up and is no row of what waits on them; it
// is written on its tickets; and it stands after 7 days, with no word to
// anyone. Confirmed or changed, it is as any answer. Guards
// record_own_pending and record_own_quiet.
func TestRecordOwn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		var before, needs api.NeedsGetOut
		w.lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &before)
		out := w.recordedOwn(w.impl, w.own("technical", []string{tk}, nil))
		key, stands := out.Decision.Key, w.Clock.NowMs()+(7*24*time.Hour).Milliseconds()
		if out.RatifiedBy != "lead" || out.StandsAt != stands {
			t.Errorf("confirmed by %q, stands at %d; want lead, %d", out.RatifiedBy, out.StandsAt, stands)
		}
		v := w.get(w.lead, key)
		if v.State != api.DecisionAnswered || v.Ratification != api.RatificationPending || v.Source != "pull request 47" || len(v.Answers) != 1 || v.OwnRecord == nil || v.OwnRecord.StandsAt != stands {
			t.Fatalf("the record: %+v", v)
		}
		if a := v.Answers[0]; a.HumanBacked || a.By.Handle != "impl-1" || a.Text != "Receipts older than two years open as PDF only" || a.Reasoning != "The old template is gone; the PDFs were kept." {
			t.Errorf("its answer: %+v", a)
		}
		if n := w.count("SELECT COUNT(*) FROM wait"); n != 0 {
			t.Errorf("it holds %d waits", n)
		}
		if n := w.count("SELECT COUNT(*) FROM entry WHERE type = 'decision'"); n != 1 {
			t.Errorf("%d decision entries on its ticket, want 1", n)
		}
		rows := w.list(w.lead, url.Values{"waiting_on": {"me"}, "own_records": {"true"}}).Decisions
		if len(rows) != 1 || rows[0].WaitingFor != "ratify" || rows[0].OwnRecord == nil || rows[0].OwnRecord.Source != "pull request 47" || rows[0].OwnRecord.StandsAt != stands {
			t.Fatalf("lead's Ratify: %+v", rows)
		}
		w.lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		if needs.Counts != before.Counts || strings.Contains(fmt.Sprintf("%+v", needs), key) {
			t.Errorf("it is a row of what waits on lead: %+v", needs)
		}
		// An agent confirms nothing, its own least of all.
		w.answer(w.impl, key, body{"kind": "ratify"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.answer(w.rev, key, body{"kind": "ratify"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)

		// Its row keeps to a list's budget, words that encode long included.
		long := w.recordedOwn(w.impl, w.own("technical", []string{tk}, body{"decided": strings.Repeat("\"", 300), "source": strings.Repeat("\"", 300)})).Decision.Key
		for _, r := range w.list(w.lead, url.Values{"waiting_on": {"me"}}).Decisions {
			if n := len(canon.MustMarshal(r)); n > decision.RowBudget || r.OwnRecord == nil || r.OwnRecord.Source == "" || r.Question == "" {
				t.Errorf("%s's row is %d bytes, over %d, or lost its words: %+v", r.Key, n, decision.RowBudget, r)
			}
		}
		w.answered(w.lead, long, body{"kind": "ratify"})

		confirmed := w.recordedOwn(w.impl, w.own("technical", []string{tk}, body{"unrelated_to": []string{long}})).Decision.Key
		w.answered(w.lead, confirmed, body{"kind": "ratify"})
		changed := w.recordedOwn(w.impl, w.own("technical", []string{tk}, body{"unrelated_to": []string{long, confirmed}})).Decision.Key
		w.answered(w.lead, changed, body{"kind": "override", "text": "Keep the page, and offer the PDF."})
		if v := w.get(w.lead, changed); v.Ratification != api.RatificationOverridden || !v.Answers[len(v.Answers)-1].HumanBacked {
			t.Errorf("changed: %s, %+v", v.Ratification, v.Answers)
		}
		// The agent can't take a person's change back.
		w.impl.Call("decision.withdraw", apitest.P{"key": changed}, body{"idempotency_key": w.key("withdraw"), "expected_version": 2, "reason": "Mine."}).
			WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)

		w.Clock.Advance(7*24*time.Hour - time.Second)
		w.tick()
		if got := w.ratifies(w.lead); !slices.Equal(got, []string{key}) {
			t.Errorf("under Ratify before 7 days: %v, want %s", got, key)
		}
		w.Clock.Advance(time.Second)
		w.tick()
		if v := w.get(w.lead, key); v.Ratification != api.RatificationStood {
			t.Errorf("after 7 days: %q", v.Ratification)
		}
		w.lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		if strings.Contains(fmt.Sprintf("%+v", needs), key) {
			t.Errorf("it standing is a row for lead: %+v", needs)
		}
		w.Check(t)
	})
}

// TestRecordOwnKinds (BAT-185): an agent records only a kind that the role
// it acts in may answer. A coordinator's power to answer for people opens
// none, the refusal names the kinds that are open, and where none is, what
// an admin can do; and a person records with decision.record. Guard
// record_own_kind.
func TestRecordOwnKinds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		refused := func(what, kind, says string) {
			t.Helper()
			p := w.recordOwn(w.impl, w.own(kind, []string{tk}, nil)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
			if !strings.Contains(p.Fix, says) {
				t.Errorf("%s: the refusal says %q, want %q", what, p.Fix, says)
			}
		}
		for _, kind := range []string{"scope", "process", "product-direction", "reversal"} {
			refused(kind, kind, "may record: technical.")
		}
		p := w.recordOwn(w.impl, w.own("tecnical", []string{tk}, nil)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Fix, "may record: technical.") {
			t.Errorf("a kind it lacks: the refusal says %q", p.Fix)
		}
		w.recordOwn(w.lead, w.own("technical", []string{tk}, nil)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.recordOwn(w.humanCLI("lead"), w.own("technical", []string{tk}, nil)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.setKinds(func(k *workflow.DecisionKind) {
			k.AnswerableBy, k.AutoDefault = []string{workflow.AnswerableHuman}, false
		})
		refused("no kind open", "technical", "No kind of decision is open to agents in PA: an admin opens one")
		if n := w.count("SELECT COUNT(*) FROM decision"); n != 0 {
			t.Errorf("%d decisions were recorded", n)
		}
		w.Check(t)
	})
}

// TestRecordOwnLeavesPersonsAlone (BAT-185): an agent's record replaces no
// decision, and on a ticket that carries one a person answered or is asked
// it says that it is not about it, or is refused; the person's own stays
// open and in force. Guard record_own_unrelated.
func TestRecordOwnLeavesPersonsAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		answered := w.raise(w.impl, w.request("scope", "lead", []string{tk}, nil)).Decision.Key
		w.answered(w.lead, answered, body{"kind": "option", "option": "A"})
		open := w.raise(w.impl, w.request("technical", "lead", []string{tk}, body{"unrelated_to": []string{answered}})).Decision.Key
		about := w.raise(w.impl, w.request("scope", "lead", nil, body{"about": []string{tk}})).Decision.Key
		theirs := []string{answered, open, about}
		if p := w.recordOwn(w.impl, w.own("technical", []string{tk}, body{"unrelated_to": []string{answered}})).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired); !strings.Contains(p.Detail+p.Fix, open) || !strings.Contains(p.Detail, about) {
			t.Errorf("the refusal names %q; want %s and %s", p.Detail, open, about)
		}
		w.recordOwn(w.impl, w.own("technical", []string{tk}, body{"supersedes": answered})).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		// Another agent's question, which agents may answer, is no person's.
		w.raise(w.rev, w.request("technical", "role:implementer", []string{tk}, body{"unrelated_to": []string{answered}}))
		key := w.recordedOwn(w.impl, w.own("technical", []string{tk}, body{"unrelated_to_all": true})).Decision.Key
		if got := w.get(w.lead, key).UnrelatedTo; !slices.Equal(got, theirs) {
			t.Errorf("unrelated to %v, want %v", got, theirs)
		}
		if a, o, b := w.get(w.lead, answered), w.get(w.lead, open), w.get(w.lead, about); a.State != api.DecisionAnswered || a.SupersededBy != "" || o.State != api.DecisionOpen || b.State != api.DecisionOpen {
			t.Errorf("the person's: %s %q, %s, %s", a.State, a.SupersededBy, o.State, b.State)
		}
		if n := w.count("SELECT COUNT(*) FROM wait WHERE state = 'open' AND kind = 'decision'"); n != 2 {
			t.Errorf("%d waits are open, want the 2 of the questions", n)
		}
		w.Check(t)
	})
}

// TestRecordOwnKindShut (BAT-185): a record whose kind is closed to agents
// before anyone confirmed it does not stand: it stays under Ratify, and no
// tick takes the lock for it; opened again, it stands. Guard
// record_own_kind_shut.
func TestRecordOwnKindShut(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.recordedOwn(w.impl, w.own("technical", []string{w.ticket()}, nil)).Decision.Key
		w.setKinds(func(k *workflow.DecisionKind) {
			k.AnswerableBy, k.AutoDefault = []string{workflow.AnswerableHuman}, false
		})
		w.Clock.Advance(8 * 24 * time.Hour)
		w.tick()
		if got := w.ratifies(w.lead); !slices.Equal(got, []string{key}) {
			t.Fatalf("under Ratify, its kind closed to agents: %v, want %s", got, key)
		}
		if r := w.list(w.lead, url.Values{"waiting_on": {"me"}, "own_records": {"true"}}).Decisions[0].OwnRecord; r == nil || r.StandsAt != 0 {
			t.Errorf("its kind closed, its row still says when it stands: %+v", r)
		}
		if v := w.get(w.lead, key); v.OwnRecord == nil || v.OwnRecord.StandsAt != 0 {
			t.Errorf("its kind closed, the decision still says when it stands: %+v", v.OwnRecord)
		}
		w.setKinds(func(k *workflow.DecisionKind) {
			if k.Name == "technical" {
				k.AnswerableBy = []string{workflow.AnswerableAny}
			}
		})
		w.tick()
		if v := w.get(w.lead, key); v.Ratification != api.RatificationStood || v.OwnRecord != nil {
			t.Errorf("its kind open again: %q", v.Ratification)
		}
		w.Check(t)
	})
}

// TestRecordOwnRatifierGone (BAT-185): a record that waits for a person who
// has left is the owners' to confirm. Guard record_own_ratifier_gone.
func TestRecordOwnRatifierGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		w.setKinds(func(k *workflow.DecisionKind) {
			if k.Name == "technical" {
				k.RatifiedBy = "pat"
			}
		})
		out := w.recordedOwn(w.impl, w.own("technical", []string{w.ticket()}, nil))
		if out.RatifiedBy != "pat" || len(w.ratifies(w.lead)) != 0 {
			t.Fatalf("confirmed by %q, and lead is asked %v", out.RatifiedBy, w.ratifies(w.lead))
		}
		w.lead.Call("member.remove", apitest.P{"ws": "PA", "handle": "pat"}, body{"idempotency_key": w.key("remove"),
			"expected_version": w.count("SELECT m.version FROM membership m JOIN actor a ON a.id = m.actor_id WHERE a.handle = 'pat'")}).WantStatus(t, http.StatusOK)
		if got := w.ratifies(w.lead); !slices.Equal(got, []string{out.Decision.Key}) {
			t.Fatalf("under lead's Ratify once pat left: %v", got)
		}
		if v := w.get(w.lead, out.Decision.Key); v.RatifiedBy != "role:owner" {
			t.Errorf("the decision says that %q confirms it, once pat left", v.RatifiedBy)
		}
		w.answered(w.lead, out.Decision.Key, body{"kind": "ratify"})
		w.Check(t)
	})
}

// TestRecordOwnListedApart (BAT-185): what agents recorded as their own is
// listed when it is asked for by name, and never among what waits on a
// person, whose page it would fill. Guard record_own_listed.
func TestRecordOwnListedApart(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		var want []string
		for range 25 {
			want = append(want, w.recordedOwn(w.impl, w.own("technical", []string{tk}, body{"unrelated_to_all": true})).Decision.Key)
		}
		asked := w.raise(w.rev, w.request("scope", "lead", nil, nil)).Decision.Key
		got := w.list(w.lead, url.Values{"waiting_on": {"me"}, "limit": {"50"}})
		if len(got.Decisions) != 1 || got.Total != 1 || got.Decisions[0].Key != asked {
			t.Errorf("what waits on lead: %d of %d, first %s; want %s alone", len(got.Decisions), got.Total, got.Decisions[0].Key, asked)
		}
		// Every page of them, each with how many there are.
		var keys []string
		q := url.Values{"waiting_on": {"me"}, "own_records": {"true"}, "limit": {"50"}}
		for {
			page := w.list(w.lead, q)
			if page.Total != len(want) {
				t.Fatalf("%d records in all, want %d", page.Total, len(want))
			}
			for _, r := range page.Decisions {
				keys = append(keys, r.Key)
			}
			if page.NextCursor == "" {
				break
			}
			q.Set("cursor", page.NextCursor)
		}
		if !slices.Equal(keys, want) {
			t.Errorf("the records: %v, want %v", keys, want)
		}
		w.Check(t)
	})
}
