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
		rows = w.list(w.lead, url.Values{"waiting_on": {"me"}, "own_records": {"true"}}).Decisions
		if len(rows) != 2 {
			t.Fatalf("%d rows under lead's Ratify, want both records", len(rows))
		}
		for _, r := range rows {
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
		// Open to agents of other roles alone: the refusal says to whom.
		w.setKinds(func(k *workflow.DecisionKind) {
			if k.Name == "technical" {
				k.AnswerableBy = []string{"role:reviewer", "role:coordinator"}
			}
		})
		refused("another role's kind", "technical", "No kind of decision is open to agents acting as implementer in PA")
		if p := w.recordOwn(w.impl, w.own("technical", []string{tk}, nil)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision); !strings.Contains(p.Detail, "agents acting as reviewer or coordinator, decide 'technical'") {
			t.Errorf("another role's kind: the refusal says %q", p.Detail)
		}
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
		// Withdrawing what it asked a person, on its ticket or about it, makes
		// it no more the agent's to decide; what it asked an agent is.
		tk2 := w.ticket()
		asked := w.raise(w.impl, w.request("technical", "lead", []string{tk2}, nil)).Decision.Key
		aboutIt := w.raise(w.impl, w.request("technical", "lead", nil, body{"about": []string{tk2}})).Decision.Key
		agents := w.raise(w.impl, w.request("technical", "rev-1", []string{tk2}, nil)).Decision.Key
		for _, k := range []string{asked, aboutIt, agents} {
			w.impl.Call("decision.withdraw", apitest.P{"key": k}, body{"idempotency_key": w.key("withdraw"), "expected_version": 1, "reason": "Mine to decide."}).WantStatus(t, http.StatusOK)
		}
		if p := w.recordOwn(w.impl, w.own("technical", []string{tk2}, nil)).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired); !strings.Contains(p.Detail, asked) || !strings.Contains(p.Detail, aboutIt) || strings.Contains(p.Detail, agents) {
			t.Errorf("the refusal names %q; want %s and %s, withdrawn, and not %s", p.Detail, asked, aboutIt, agents)
		}
		w.recordedOwn(w.impl, w.own("technical", []string{tk2}, body{"unrelated_to": []string{asked, aboutIt}}))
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

// TestRecordOwnKindBlocks (BAT-185): where answers of a kind count only
// once a person has ratified them, an agent's record waits for that person
// too, however long; one made before the kind was set so waits from then on.
// Guard record_own_kind_blocks.
func TestRecordOwnKindBlocks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		before := w.recordedOwn(w.impl, w.own("technical", []string{w.ticket()}, nil))
		if before.StandsAt == 0 {
			t.Fatal("a record of a kind that does not block says no day")
		}
		w.blockingRatification()
		after := w.recordedOwn(w.impl, w.own("technical", []string{w.ticket()}, nil))
		if after.StandsAt != 0 {
			t.Errorf("its kind's ratification blocks, and the reply says that it stands at %d", after.StandsAt)
		}
		w.Clock.Advance(8 * 24 * time.Hour)
		w.tick()
		keys := []string{before.Decision.Key, after.Decision.Key}
		got := w.ratifies(w.lead)
		slices.Sort(got)
		if !slices.Equal(got, keys) {
			t.Fatalf("under Ratify after 8 days: %v, want %v", got, keys)
		}
		for _, key := range keys {
			if v := w.get(w.lead, key); v.Ratification != api.RatificationPending || v.OwnRecord == nil || v.OwnRecord.StandsAt != 0 {
				t.Errorf("%s after 8 days: %q, %+v", key, v.Ratification, v.OwnRecord)
			}
			w.answered(w.lead, key, body{"kind": "ratify"})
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

// TestRecordOwnSaysWhatItIs (BAT-185): an agent's record asked nobody. Its
// kind alone says who may answer one, though the agent it names is the one
// that made it; its ticket's decisions say where it can be seen, and that
// nobody has confirmed it until a person has; and it is no answer to a
// request in the agent's own digest, until a person changes it. Guards
// record_own_human_only, record_own_brief, record_own_digest and
// record_own_entry.
func TestRecordOwnSaysWhatItIs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.recordedOwn(w.impl, w.own("technical", []string{tk}, nil)).Decision.Key
		says := func(when, ratification, answer string, answers int) {
			t.Helper()
			if v := w.get(w.lead, key); v.HumanOnly {
				t.Errorf("%s: %s, of a kind open to agents, is said to be for humans only", when, key)
			}
			var tg api.TicketGetOut
			w.impl.Call("ticket.get", apitest.P{"key": tk, "view": "current"}, nil).WantStatus(t, http.StatusOK).JSON(t, &tg)
			if ds := tg.Current.Decisions.Decisions; len(ds) != 1 || ds[0].Source != "pull request 47" || ds[0].Ratification != ratification || ds[0].Answer.Text != answer {
				t.Errorf("%s: the ticket's decisions say %+v, want pull request 47, ratification %q and %q", when, ds, ratification, answer)
			}
			var d api.Digest
			w.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			if len(d.Answers.Answered.Rows) != answers {
				t.Errorf("%s: %d answers to impl-1's requests in its digest, want %d: %+v", when, len(d.Answers.Answered.Rows), answers, d.Answers.Answered.Rows)
			}
		}
		says("recorded", "pending", "Receipts older than two years open as PDF only", 0)
		w.answered(w.lead, key, body{"kind": "override", "text": "Keep the old template."})
		says("changed", "", "Keep the old template.", 1)
		// Its ticket's entries say whose decision it was: the record's, and a
		// person's change of it; confirming it writes none. One a person
		// recorded, with a source too, is not one.
		confirmed := w.recordedOwn(w.impl, w.own("technical", []string{tk}, body{"unrelated_to": []string{key}})).Decision.Key
		w.answered(w.lead, confirmed, body{"kind": "ratify"})
		var rec api.DecisionRecordOut
		w.lead.Call("decision.record", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("record"), "kind": "technical", "question": "Which template?",
			"answer": body{"text": "The old one."}, "source": "the stand-up", "fields": body{"tickets": []string{tk}, "unrelated_to": []string{key, confirmed}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &rec)
		persons := rec.Decision.Key
		var got []string
		for _, e := range w.entries(tk) {
			if f := w.entry(tk, e.ID).Decision; f != nil {
				got = append(got, fmt.Sprintf("%s %s %v", f.Decision, f.AnswerKind, f.Own))
			}
		}
		slices.Sort(got)
		if want := []string{key + " other true", key + " override true", confirmed + " other true", persons + " other false"}; !slices.Equal(got, want) {
			t.Errorf("the ticket's entries: %v, want %v", got, want)
		}
		w.Check(t)
	})
}

// TestRecordOwnMayChange (BAT-185): who may confirm a record and who may
// change it are two questions. What the list and the decision say of each
// caller is what the server then does: a change is offered to nobody it
// refuses, and to everyone it lets through; nor is a viewer shown a record
// to confirm. Guards record_own_may_change and record_own_viewer.
func TestRecordOwnMayChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		people := map[string]*apitest.Client{
			"lead": w.lead, // an owner
			"pat":  w.Human("pat", apitest.Member, "PA"),
			"dee":  w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA"),
			"vic":  w.HumanWithRoles("vic", apitest.Viewer, []string{"designer"}, "PA"),
		}
		for _, c := range []struct {
			what             string
			roles            []string
			ratifier         string
			leaves           bool
			confirms, change []string
		}{
			{"a kind that names no role, confirmed by pat", nil, "pat", false, []string{"pat"}, []string{"dee", "lead", "pat"}},
			{"a designer's kind, confirmed by pat", []string{"designer"}, "pat", false, []string{"pat"}, []string{"dee"}},
			{"a designer's kind, confirmed by the designers", []string{"designer"}, "role:designer", false, []string{"dee"}, []string{"dee"}},
			{"a designer's kind, once pat has left", []string{"designer"}, "pat", true, []string{"lead"}, []string{"dee"}},
		} {
			w.setKinds(func(k *workflow.DecisionKind) {
				// Every kind's roles alike: a kind listed before another is no looser.
				if k.Roles = c.roles; k.Name == "technical" {
					k.RatifiedBy = c.ratifier
				}
			})
			record := func() string {
				return w.recordedOwn(w.impl, w.own("technical", []string{w.ticket()}, nil)).Decision.Key
			}
			first := record()
			keys := map[string][2]string{}
			for name := range people {
				keys[name] = [2]string{record(), record()}
			}
			if c.leaves {
				w.lead.Call("member.remove", apitest.P{"ws": "PA", "handle": "pat"}, body{"idempotency_key": w.key("remove"),
					"expected_version": w.count("SELECT m.version FROM membership m JOIN actor a ON a.id = m.actor_id WHERE a.handle = 'pat'")}).WantStatus(t, http.StatusOK)
				delete(people, "pat")
			}
			for name, p := range people {
				confirms, change := slices.Contains(c.confirms, name), slices.Contains(c.change, name)
				if got := slices.Contains(w.ratifies(p), first); got != confirms {
					t.Errorf("%s: under %s's Ratify %v, want %v", c.what, name, got, confirms)
				}
				if v := w.get(p, first); v.OwnRecord == nil || v.OwnRecord.MayChange != change {
					t.Errorf("%s: the decision tells %s %+v, want may_change %v", c.what, name, v.OwnRecord, change)
				}
				for _, q := range []url.Values{{"waiting_on": {"me"}, "own_records": {"true"}, "limit": {"50"}}, {"workspace": {"PA"}, "limit": {"50"}}} {
					for _, r := range w.list(p, q).Decisions {
						if r.OwnRecord != nil && r.Ratification == "pending" && r.OwnRecord.MayChange != change {
							t.Errorf("%s: %s's row in the list %v says may_change %v, want %v", c.what, r.Key, q, r.OwnRecord.MayChange, change)
						}
					}
				}
				// What the server does with it, each on a record of its own.
				if r := w.answer(p, keys[name][0], body{"kind": "ratify"}); (r.Status == http.StatusCreated) != confirms {
					t.Errorf("%s: %s confirming is %d, want let through %v", c.what, name, r.Status, confirms)
				}
				if r := w.answer(p, keys[name][1], body{"kind": "override", "text": "Not this."}); (r.Status == http.StatusCreated) != change {
					t.Errorf("%s: %s changing it is %d, want let through %v", c.what, name, r.Status, change)
				}
			}
			w.answered(people["dee"], first, body{"kind": "override", "text": "Not this either."})
			if v := w.get(people["dee"], first); v.OwnRecord != nil {
				t.Errorf("%s: once changed, the decision still says %+v", c.what, v.OwnRecord)
			}
		}
		w.Check(t)
	})
}

// TestRatifyListsNoViewer (BAT-185): an answer that waits for its
// ratification is under the Ratify of those the server lets ratify it, and
// in their count: a viewer who holds the role is not one. Guard
// record_own_viewer.
func TestRatifyListsNoViewer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		vic := w.HumanWithRoles("vic", apitest.Viewer, []string{"designer"}, "PA")
		w.setKinds(func(k *workflow.DecisionKind) {
			if k.Name == "technical" {
				k.RatifiedBy = "role:designer"
			}
		})
		key := w.raise(w.impl, w.request("technical", "rev-1", nil, body{"requires_ratification": true})).Decision.Key
		w.answered(w.rev, key, body{"kind": "option", "option": "A"})
		counts := func(c *apitest.Client) int {
			var n api.NeedsGetOut
			c.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			return n.Counts.Ratify
		}
		listed := func(c *apitest.Client) (keys []string) {
			for _, r := range w.list(c, url.Values{"waiting_on": {"me"}}).Decisions {
				if r.WaitingFor == "ratify" {
					keys = append(keys, r.Key)
				}
			}
			return keys
		}
		if got := listed(vic); len(got) != 0 || counts(vic) != 0 {
			t.Errorf("a viewer's Ratify: %v, counted %d", got, counts(vic))
		}
		w.answer(vic, key, body{"kind": "ratify"}).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		if got := listed(dee); !slices.Equal(got, []string{key}) || counts(dee) != 1 {
			t.Errorf("a designer's Ratify: %v, counted %d, want %s", got, counts(dee), key)
		}
		w.answered(dee, key, body{"kind": "ratify"})
		w.Check(t)
	})
}
