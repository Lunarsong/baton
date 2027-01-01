package decision_test

import (
	"encoding/json"
	"net/http"
	"net/url"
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

// reclassify sends decision.reclassify as c at the decision's version.
func (w *world) reclassify(c *apitest.Client, key, kind string) *apitest.Response {
	w.t.Helper()
	return c.Call("decision.reclassify", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version, "kind": kind,
		"idempotency_key": w.key("reclassify")})
}

// TestReclassifyTakesAnswerOutOfForce (appendix A6): reclassifying an
// agent's answered decision to a stricter kind raises, in the human's
// name, a successor of that kind with the old answer as its
// recommendation, marks the old decision so its answer leaves force at
// once (its entries collapse as "reclassified"), and blocks again each open
// ticket the old answer unblocked; answering the successor supersedes the
// old one; withdrawing a successor puts the old answer back in force. An
// open decision changes kind in place; a human-backed one is reversed,
// never reclassified. Guard reclassify_marker.
func TestReclassifyTakesAnswerOutOfForce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).Decision.Key
		first := w.answered(w.rev, d1, body{"kind": "option", "option": "B"})
		// Stricter only.
		w.reclassify(w.lead, d1, "technical").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFieldImmutable)
		w.reclassify(w.impl, d1, "product-direction").WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		var out api.DecisionReclassifyOut
		w.reclassify(w.lead, d1, "product-direction").WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Successor == nil || out.Successor.Kind != "product-direction" || out.WaitsCreatedCount != 1 || out.WaitsCreated[0].Ticket != tk {
			t.Fatalf("reclassify: %+v %+v", out, out.Successor)
		}
		d2 := out.Successor.Key
		old := w.get(w.lead, d1)
		if old.ReclassifiedTo != d2 || old.InForce {
			t.Fatalf("%s: reclassified_to %q, in force %v", d1, old.ReclassifiedTo, old.InForce)
		}
		succ := w.get(w.lead, d2)
		if succ.Raised.By.Handle != apitest.LeadHandle || succ.Supersedes != d1 || succ.Recommendation == nil ||
			succ.Recommendation.Option != "B" || succ.Addressee != "role:owner" || succ.Question != old.Question {
			t.Fatalf("the successor: %+v", succ)
		}
		e := w.entry(tk, first.EntriesCreated[0].Entry)
		if e.State != api.EntryReclassified || e.Why == nil || e.Why.Reason != "reclassified" {
			t.Fatalf("the old entry: %s %+v", e.State, e.Why)
		}
		w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		// While marked, the old answer takes no ratification or override.
		w.answer(w.lead, d1, body{"kind": "override", "option": "A"}).WantProblem(t, http.StatusConflict, problem.CodeSupersessionConflict)
		w.answered(w.lead, d2, body{"kind": "option", "option": "A"})
		if v := w.get(w.lead, d1); v.SupersededBy != d2 {
			t.Fatalf("%s superseded_by %q", d1, v.SupersededBy)
		}
		w.move(w.impl, tk, "in-progress", nil).WantStatus(t, http.StatusOK)

		// A second: the successor withdrawn puts the old answer back.
		t2 := w.ticket()
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t2}, nil)).Decision.Key
		ans := w.answered(w.rev, d3, body{"kind": "option", "option": "A"})
		w.reclassify(w.lead, d3, "scope").WantStatus(t, http.StatusOK).JSON(t, &out)
		d4 := out.Successor.Key
		var wd api.DecisionWithdrawOut
		w.lead.Call("decision.withdraw", apitest.P{"key": d4}, body{"expected_version": w.get(w.lead, d4).Version,
			"reason": "The agent's answer stands."}).WantStatus(t, http.StatusOK).JSON(t, &wd)
		if wd.Restored != d3 {
			t.Fatalf("withdraw restored %q", wd.Restored)
		}
		if v := w.get(w.lead, d3); !v.InForce || v.ReclassifiedTo != "" {
			t.Fatalf("%s after the withdrawal: in force %v, reclassified_to %q", d3, v.InForce, v.ReclassifiedTo)
		}
		if e := w.entry(t2, ans.EntriesCreated[0].Entry); e.State != api.EntryCurrent {
			t.Fatalf("the restored entry is %s", e.State)
		}
		w.move(w.impl, t2, "in-progress", nil).WantStatus(t, http.StatusOK)

		// An open decision changes kind in place; a human-backed one is
		// not reclassified.
		d5 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		var inPlace api.DecisionReclassifyOut
		w.reclassify(w.lead, d5, "scope").WantStatus(t, http.StatusOK).JSON(t, &inPlace)
		if inPlace.Successor != nil || inPlace.Decision.Kind != "scope" {
			t.Fatalf("in place: %+v", inPlace)
		}
		d6 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		w.answered(w.lead, d6, body{"kind": "option", "option": "A"})
		w.reclassify(w.lead, d6, "scope").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.Check(t)
	})
}

// TestWithdrawCancelsWaits (appendix A2): the raiser, or a human it is
// addressed to on the web, withdraws a request with a reason; its waits
// are cancelled, so the tickets it blocked move, and it does not become
// moot. Guard withdraw_waits.
func TestWithdrawCancelsWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2 := w.ticket(), w.ticket()
		key := w.raise(w.impl, w.request("scope", "role:owner", []string{t1, t2}, nil)).Decision.Key
		withdraw := func(c *apitest.Client, k string) *apitest.Response {
			return c.Call("decision.withdraw", apitest.P{"key": k}, body{"expected_version": w.get(w.lead, k).Version, "reason": "Settled in review."})
		}
		withdraw(w.rev, key).WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		var out api.DecisionWithdrawOut
		withdraw(w.impl, key).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Decision.State != api.DecisionWithdrawn || out.WaitsCancelledCount != 2 {
			t.Fatalf("withdraw: %+v", out)
		}
		w.move(w.impl, t1, "in-progress", nil).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, key); v.State != api.DecisionWithdrawn || v.BlocksCount != 0 {
			t.Fatalf("after: %s blocking %v", v.State, v.Blocks)
		}
		withdraw(w.impl, key).WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)
		// A human addressee withdraws on the web.
		k2 := w.raise(w.impl, w.request("scope", "role:owner", []string{t2}, nil)).Decision.Key
		withdraw(w.lead, k2).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAmendOnlyTightens (appendix A2, A6): the raiser amends a request
// before its first answer: a kind only stricter, supersedes never (422
// field_immutable); blocks adds and cancels waits; an answer to the older
// text is refused as a version conflict naming the new question; after an
// answer, nothing is amended. Guard field_immutable.
func TestAmendOnlyTightens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2 := w.ticket(), w.ticket()
		d0 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		w.answered(w.rev, d0, body{"kind": "option", "option": "A"})
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t1}, body{"supersedes": d0})).Decision.Key
		amend := func(c *apitest.Client, b body) *apitest.Response {
			if _, ok := b["expected_version"]; !ok {
				b["expected_version"] = w.get(w.lead, key).Version
			}
			return c.Call("decision.amend", apitest.P{"key": key}, b)
		}
		amend(w.rev, body{"question": "Which first?"}).WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		amend(w.impl, body{"fields": body{"supersedes": "PA-D9"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFieldImmutable)
		read := w.get(w.lead, key).Version
		var out api.DecisionAmendOut
		amend(w.impl, body{"kind": "process", "question": "Apply the discount or the gift card first?", "fields": body{"blocks": []string{t2}}}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Decision.Kind != "process" || out.WaitsCreatedCount != 1 || out.WaitsCancelledCount != 1 ||
			out.WaitsCreated[0].Ticket != t2 || out.WaitsCancelled[0].Ticket != t1 {
			t.Fatalf("amend: %+v", out)
		}
		amend(w.impl, body{"kind": "technical"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFieldImmutable)
		// An answer to the older text.
		p := w.answer(w.lead, key, body{"expected_version": read, "kind": "option", "option": "A"}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		cur, _ := p.Current.(map[string]any)
		if cur["question"] != "Apply the discount or the gift card first?" {
			t.Fatalf("version_conflict's current: %v", p.Current)
		}
		w.move(w.impl, t1, "in-progress", nil).WantStatus(t, http.StatusOK)
		w.move(w.impl, t2, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		// Stricter, to a kind only humans answer.
		amend(w.impl, body{"kind": "scope", "addressee": "role:owner"}).WantStatus(t, http.StatusOK)
		w.answered(w.lead, key, body{"kind": "option", "option": "B"})
		amend(w.impl, body{"question": "Too late?"}).WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)
		w.Check(t)
	})
}

// TestAnswerToAmendedQuestion (BAT-326): a decision's question that is edited
// moves the version its answer names, so an answer to the words of before is
// refused with those that hold, as one to a corrected question is.
func TestAnswerToAmendedQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		read := w.get(w.rev, key).Version
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": read, "question": "On Thursday?"}).WantStatus(t, http.StatusOK)
		p := w.answer(w.rev, key, body{"expected_version": read, "kind": "option", "option": "A"}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if cur, _ := p.Current.(map[string]any); cur["question"] != "On Thursday?" {
			t.Fatalf("version_conflict's current: %v", p.Current)
		}
		w.answered(w.rev, key, body{"kind": "option", "option": "A"})
	})
}

// TestAmendBlocksNamesInForce (appendix A6; R59): an amendment adding
// tickets to blocks names each human-backed decision in force on them, as
// a raise does: in the request's supersedes, or in the unrelated_to it will
// hold (sent with the amendment, or stored from the raise). The refusal
// names those left out and changes nothing; a ticket it already blocks,
// and one carrying only an agent's answer, need nothing. Guards
// supersedes_required and unrelated_each.
func TestAmendBlocksNamesInForce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2, t3, t4 := w.ticket(), w.ticket(), w.ticket(), w.ticket()
		// Human-backed decisions in force on t1 and t2; an agent's on t3.
		d1 := w.raise(w.impl, w.request("scope", "role:owner", []string{t1}, nil)).Decision.Key
		w.answered(w.lead, d1, body{"kind": "option", "option": "A"})
		d2 := w.raise(w.impl, w.request("scope", "role:owner", []string{t2}, nil)).Decision.Key
		w.answered(w.lead, d2, body{"kind": "option", "option": "B"})
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t3}, nil)).Decision.Key
		w.answered(w.rev, d3, body{"kind": "option", "option": "A"})
		other := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t4}, nil)).Decision.Key
		// A human-backed decision comes into force on t4 after the raise.
		d4 := w.raise(w.impl, w.request("scope", "role:owner", []string{t4}, nil)).Decision.Key
		w.answered(w.lead, d4, body{"kind": "option", "option": "A"})
		amend := func(key string, fields body) *apitest.Response {
			t.Helper()
			return w.impl.Call("decision.amend", apitest.P{"key": key}, body{"idempotency_key": w.key("amend"),
				"expected_version": w.get(w.lead, key).Version, "fields": fields})
		}
		refused := func(r *apitest.Response, want ...string) {
			t.Helper()
			p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
			var inForce []string
			extra(t, p, "in_force", &inForce)
			slices.Sort(inForce)
			slices.Sort(want)
			if !slices.Equal(inForce, want) || p.Field != "fields.unrelated_to" {
				t.Fatalf("refusal on %s: in_force %v; want %v on fields.unrelated_to", p.Field, inForce, want)
			}
		}
		v := w.get(w.lead, key).Version
		head := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'")
		waits := w.count("SELECT COUNT(*) FROM wait")
		refused(amend(key, body{"blocks": []string{t4, t1}}), d1)
		refused(amend(key, body{"blocks": []string{t4, t1, t2}, "unrelated_to": []string{d1}}), d2)
		refused(amend(key, body{"blocks": []string{t4, t1, t2}, "unrelated_to": []string{other}}), d1, d2)
		if got := w.get(w.lead, key); got.Version != v || !slices.Equal(got.Blocks, []string{t4}) {
			t.Fatalf("%s after the refusals: version %d (want %d), blocks %v", key, got.Version, v, got.Blocks)
		}
		if n := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'"); n != head {
			t.Fatalf("the refusals recorded %d events", n-head)
		}
		if n := w.count("SELECT COUNT(*) FROM wait"); n != waits {
			t.Fatalf("%d waits after the refusals; want %d", n, waits)
		}
		// t4, already blocked, carries d4; t3 carries an agent's answer.
		amend(key, body{"blocks": []string{t4, t3}}).WantStatus(t, http.StatusOK)
		var out api.DecisionAmendOut
		amend(key, body{"blocks": []string{t4, t3, t1, t2}, "unrelated_to": []string{d1, d2}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.WaitsCreatedCount != 2 {
			t.Fatalf("amend: %+v; want waits on %s and %s", out, t1, t2)
		}
		if got := w.get(w.lead, key); !slices.Equal(got.UnrelatedTo, []string{d1, d2}) {
			t.Fatalf("%s's unrelated_to: %v", key, got.UnrelatedTo)
		}
		// An unrelated_to stored from the raise names them too.
		stored := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"unrelated_to": []string{d1}})).Decision.Key
		refused(amend(stored, body{"blocks": []string{t1, t2}}), d2)
		amend(stored, body{"blocks": []string{t1}}).WantStatus(t, http.StatusOK)
		// So does the request's supersedes.
		sup := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"supersedes": d2})).Decision.Key
		refused(amend(sup, body{"blocks": []string{t2, t1}}), d1)
		amend(sup, body{"blocks": []string{t2}}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestReopenMoot (slice 2b plan, ruling 9): a moot decision is reopened by
// its raiser or a human, blocking an open ticket again, with a new
// deadline when the old one passed; only a moot decision reopens. Guard
// reopen_moot.
func TestReopenMoot(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2 := w.ticket(), w.ticket()
		deadline := w.Clock.NowMs() + (5 * time.Hour).Milliseconds()
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t1},
			body{"default": body{"option": "A", "deadline": deadline, "on_deadline": "apply_default"}})).Decision.Key
		reopen := func(c *apitest.Client, b body) *apitest.Response {
			b["expected_version"] = w.get(w.lead, key).Version
			return c.Call("decision.reopen", apitest.P{"key": key}, b)
		}
		reopen(w.impl, body{"blocks": []string{t2}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.closeTicket(t1)
		if v := w.get(w.lead, key); v.State != api.DecisionMoot {
			t.Fatalf("%s is %s", key, v.State)
		}
		w.Clock.Advance(6 * time.Hour)
		reopen(w.impl, body{"blocks": []string{t1}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed)
		reopen(w.impl, body{"blocks": []string{t2}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDeadlineTooSoon)
		reopen(w.rev, body{"blocks": []string{t2}}).WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		var out api.DecisionReopenOut
		newDeadline := w.Clock.NowMs() + (5 * time.Hour).Milliseconds()
		reopen(w.impl, body{"blocks": []string{t2}, "deadline": newDeadline, "reason": "The work moved to " + t2 + "."}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Decision.State != api.DecisionOpen || out.WaitsCreatedCount != 1 || out.WaitsCreated[0].Ticket != t2 {
			t.Fatalf("reopen: %+v", out)
		}
		if v := w.get(w.lead, key); v.Default == nil || v.Default.Deadline != newDeadline {
			t.Fatalf("the reopened default: %+v", v.Default)
		}
		w.move(w.impl, t2, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		w.Check(t)
	})
}

// TestHumanRecordsDecision (appendix A2; ruling 9): a human on the web
// records a decision taken elsewhere, in their own name and words, with
// its source; it is answered and human-backed, and each ticket named gets
// a decision entry holding the words byte for byte. Guard record_entries.
func TestHumanRecordsDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2 := w.ticket(), w.ticket()
		text := "Every receipt lists the discount above the gift card.\r\n"
		var out api.DecisionRecordOut
		w.lead.Call("decision.record", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("record"), "kind": "scope",
			"question": "Which receipts list the discount first?", "options": options(),
			"answer": body{"option": "A", "text": text, "comment": "As agreed on the call."}, "source": "Planning call, 2026-10-09",
			"fields": body{"tickets": []string{t1, t2}}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Decision.State != api.DecisionAnswered || out.EntriesCreatedCount != 2 {
			t.Fatalf("record: %+v", out)
		}
		v := w.get(w.lead, out.Decision.Key)
		if !v.HumanBacked || !v.InForce || v.Source != "Planning call, 2026-10-09" || v.EffectiveAnswer == nil ||
			v.EffectiveAnswer.Text != text || v.EffectiveAnswer.By.Handle != apitest.LeadHandle {
			t.Fatalf("recorded: %+v", v)
		}
		for _, ec := range out.EntriesCreated {
			if e := w.entry(ec.Ticket, ec.Entry); e.Body != text || e.Decision == nil || !e.Decision.HumanBacked {
				t.Fatalf("%s's entry: %q %+v", ec.Ticket, e.Body, e.Decision)
			}
		}
		rows := w.list(w.lead, url.Values{"q": {"discount above"}}).Decisions
		if len(rows) != 1 || rows[0].Key != out.Decision.Key {
			t.Fatalf("search: %+v", rows)
		}
		w.Check(t)
	})
}

// TestRecordNamesEach (appendix A6; R59): a recorded decision whose
// tickets carry human-backed decisions in force names each, in supersedes
// or unrelated_to, as a raise does: supersedes alone, or a key of another
// decision, says nothing about the others, so the refusal names those left
// out and records nothing. Naming them all is accepted, and the record
// holds its unrelated_to; a ticket carrying only an agent's answer needs
// neither. Guards supersedes_required and unrelated_each.
func TestRecordNamesEach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2, t3 := w.ticket(), w.ticket(), w.ticket()
		d1 := w.raise(w.impl, w.request("scope", "role:owner", []string{t1}, nil)).Decision.Key
		w.answered(w.lead, d1, body{"kind": "option", "option": "A"})
		d2 := w.raise(w.impl, w.request("scope", "role:owner", []string{t2}, nil)).Decision.Key
		w.answered(w.lead, d2, body{"kind": "option", "option": "B"})
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t3}, nil)).Decision.Key
		w.answered(w.rev, d3, body{"kind": "option", "option": "A"})
		other := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		record := func(tickets []string, more body) *apitest.Response {
			t.Helper()
			b := body{"idempotency_key": w.key("record"), "kind": "scope", "question": "Which receipts list the discount first?",
				"answer": body{"text": "Every receipt lists the discount above the gift card."}, "source": "Planning call, 2026-10-12"}
			f := body{"tickets": tickets}
			for k, v := range more {
				f[k] = v
			}
			b["fields"] = f
			return w.lead.Call("decision.record", apitest.P{"ws": "PA"}, b)
		}
		head := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'")
		decisions := w.count("SELECT COUNT(*) FROM decision")
		for _, c := range []struct {
			more body
			want []string
		}{
			{body{"supersedes": d2}, []string{d1}},
			{body{"unrelated_to": []string{other}}, []string{d1, d2}},
			{body{"unrelated_to": []string{d1}}, []string{d2}},
		} {
			p := record([]string{t1, t2, t3}, c.more).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
			var inForce []string
			extra(t, p, "in_force", &inForce)
			slices.Sort(inForce)
			if want := slices.Sorted(slices.Values(c.want)); !slices.Equal(inForce, want) {
				t.Fatalf("with %v: in_force %v; want %v", c.more, inForce, want)
			}
		}
		p := record([]string{t3}, body{"unrelated_to": []string{"PA-D999"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "fields.unrelated_to[0]" {
			t.Fatalf("an unknown key in unrelated_to: field %q", p.Field)
		}
		if n := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'"); n != head {
			t.Fatalf("the refusals recorded %d events", n-head)
		}
		if n := w.count("SELECT COUNT(*) FROM decision"); n != decisions {
			t.Fatalf("%d decisions after the refusals; want %d", n, decisions)
		}
		// t3 carries only an agent's answer; then also the record, which a
		// human made.
		var r3 api.DecisionRecordOut
		record([]string{t3}, nil).WantStatus(t, http.StatusCreated).JSON(t, &r3)
		p = record([]string{t1, t2, t3}, body{"supersedes": d2, "unrelated_to": []string{d1}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
		var inForce []string
		if extra(t, p, "in_force", &inForce); !slices.Equal(inForce, []string{r3.Decision.Key}) {
			t.Fatalf("in_force %v; want [%s]", inForce, r3.Decision.Key)
		}
		var out api.DecisionRecordOut
		record([]string{t1, t2, t3}, body{"supersedes": d2, "unrelated_to": []string{d1, r3.Decision.Key}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		v := w.get(w.lead, out.Decision.Key)
		if v.Supersedes != d2 || !slices.Equal(v.UnrelatedTo, []string{d1, r3.Decision.Key}) || out.EntriesCreatedCount != 3 {
			t.Fatalf("recorded: supersedes %q, unrelated_to %v, %d entries", v.Supersedes, v.UnrelatedTo, out.EntriesCreatedCount)
		}
		if old := w.get(w.lead, d2); old.SupersededBy != out.Decision.Key || old.InForce {
			t.Fatalf("%s after: superseded_by %q, in force %v", d2, old.SupersededBy, old.InForce)
		}
		if kept := w.get(w.lead, d1); !kept.InForce {
			t.Fatalf("%s left the force, though the record names it unrelated", d1)
		}
		w.Check(t)
	})
}

// TestDecisionEntriesOnChain (appendix A6): an answer writes its decision
// entry on every ticket that waited on it and on every ticket carrying an
// entry of an earlier decision in its chain, where the older entry
// collapses as superseded, naming the newer. Guard chain_entries.
func TestDecisionEntriesOnChain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2, t3 := w.ticket(), w.ticket(), w.ticket()
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t1}, nil)).Decision.Key
		a1 := w.answered(w.rev, d1, body{"kind": "option", "option": "B"})
		d2 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t2}, body{"supersedes": d1})).Decision.Key
		a2 := w.answered(w.rev, d2, body{"kind": "option", "option": "A"})
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t3}, body{"supersedes": d2})).Decision.Key
		a3 := w.answered(w.rev, d3, body{"kind": "change", "option": "A", "text": "A, for new carts only."})
		if a3.EntriesCreatedCount != 3 {
			t.Fatalf("%s wrote %d entries; want one on each of %s, %s and %s", d3, a3.EntriesCreatedCount, t1, t2, t3)
		}
		got := map[string]string{}
		for _, tk := range []string{t1, t2, t3} {
			for _, e := range w.entries(tk) {
				if e.Decision == d3 {
					got[tk] = e.ID
				}
			}
		}
		if len(got) != 3 {
			t.Fatalf("%s's entries: %v; want one on each of %s, %s and %s", d3, got, t1, t2, t3)
		}
		e1 := w.entry(t1, a1.EntriesCreated[0].Entry)
		if e1.State != api.EntrySuperseded {
			t.Fatalf("%s's entry on %s is %s", d1, t1, e1.State)
		}
		var e2 api.EntryView
		for _, e := range w.entries(t2) {
			if e.Decision == d2 {
				e2 = w.entry(t2, e.ID)
			}
		}
		_ = a2
		if e2.State != api.EntrySuperseded || e2.Why == nil || e2.Why.By != got[t2] {
			t.Fatalf("%s's entry on %s: %s %+v", d2, t2, e2.State, e2.Why)
		}
		w.Check(t)
	})
}

// blockingRatification makes process's and technical's ratification block,
// so a pending one keeps its decision's waits open.
func (w *world) blockingRatification() {
	w.t.Helper()
	w.changeConfig(func(c *workflow.Config) {
		for i := range c.DecisionKinds {
			if n := c.DecisionKinds[i].Name; n == "process" || n == "technical" {
				c.DecisionKinds[i].RatificationBlocks = true
			}
		}
	})
}

// openWaitsOn counts the open waits on a decision.
func (w *world) openWaitsOn(key string) int {
	w.t.Helper()
	return w.count(`SELECT COUNT(*) FROM wait wt JOIN decision d ON d.id = wt.target JOIN workspace ws ON ws.id = d.workspace_id
		WHERE wt.state = 'open' AND ws.key || '-D' || CAST(d.number AS TEXT) = ?`, key)
}

// TestReclassifyMovesBlockingWaits (appendix A6; review r-3): where the
// kind's ratification blocks, an agent's answer waiting on it keeps its
// tickets blocked. Reclassifying it marks the old decision, which then
// takes no ratification, so its open waits move to the successor:
// answering the successor unblocks the ticket. Withdrawing a successor
// puts the old answer back in force with its ratification still pending,
// so the ticket is blocked again, by the old decision, until a human
// ratifies it. Guard reclassify_moves_waits.
func TestReclassifyMovesBlockingWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.blockingRatification()
		blockedBy := func(tk, want string) {
			t.Helper()
			p := w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
			if b, _ := json.Marshal(p); !strings.Contains(string(b), `"`+want+`"`) {
				t.Fatalf("%s's move: %s; want it blocked by %s", tk, b, want)
			}
		}

		tk := w.ticket()
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, body{"requires_ratification": true})).Decision.Key
		if a := w.answered(w.rev, d1, body{"kind": "option", "option": "A"}); len(a.Unblocked) != 0 || a.Decision.Ratification != api.RatificationPending {
			t.Fatalf("rev-1's answer: unblocked %v, ratification %s; want none, pending", a.Unblocked, a.Decision.Ratification)
		}
		blockedBy(tk, d1)
		var out api.DecisionReclassifyOut
		w.reclassify(w.lead, d1, "scope").WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Successor == nil || len(out.WaitsCreated) != 1 || out.WaitsCreated[0].Ticket != tk {
			t.Fatalf("reclassified: successor %+v, waits created %+v; want one on %s", out.Successor, out.WaitsCreated, tk)
		}
		d2 := out.Successor.Key
		if n := w.openWaitsOn(d1); n != 0 {
			t.Fatalf("%d open waits left on the reclassified %s", n, d1)
		}
		blockedBy(tk, d2)
		w.Check(t)
		if a := w.answered(w.lead, d2, body{"kind": "option", "option": "A"}); len(a.Unblocked) != 1 || a.Unblocked[0] != tk {
			t.Fatalf("lead's answer to %s unblocked %v; want %s", d2, a.Unblocked, tk)
		}
		w.move(w.impl, tk, "in-progress", nil).WantStatus(t, http.StatusOK)

		// A withdrawn successor: the old answer's ratification blocks again.
		tk2 := w.ticket()
		d3 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk2}, body{"requires_ratification": true})).Decision.Key
		w.answered(w.rev, d3, body{"kind": "option", "option": "B"})
		w.reclassify(w.lead, d3, "scope").WantStatus(t, http.StatusOK).JSON(t, &out)
		d4 := out.Successor.Key
		w.lead.Call("decision.withdraw", apitest.P{"key": d4}, body{"expected_version": w.get(w.lead, d4).Version,
			"reason": "The reviewer's answer stands."}).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, d3); !v.InForce || v.Ratification != api.RatificationPending || len(v.Blocks) != 1 || v.Blocks[0] != tk2 {
			t.Fatalf("%s restored: in force %v, ratification %s, blocks %v; want in force, pending, blocking %s", d3, v.InForce, v.Ratification, v.Blocks, tk2)
		}
		blockedBy(tk2, d3)
		w.Check(t)
		if a := w.answered(w.lead, d3, body{"kind": "ratify"}); len(a.Unblocked) != 1 || a.Unblocked[0] != tk2 {
			t.Fatalf("lead's ratification unblocked %v; want %s", a.Unblocked, tk2)
		}
		w.move(w.impl, tk2, "in-progress", nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAmendCannotLoosenAuthority (design 8; review r-2): a request to a
// human is human-only whatever its kind, and an amendment only tightens
// who may answer it. The raiser's amendment naming an addressee that would
// let agents answer is refused, field_immutable on addressee, and changes
// nothing: the agent is still refused and the ticket stays blocked. An
// addressee that keeps it human-only is accepted, as is one that a kind
// made human-only in the same amendment keeps so. Guard amend_authority.
func TestAmendCannotLoosenAuthority(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("technical", "lead", []string{tk}, nil)).Decision.Key
		amend := func(b body) *apitest.Response {
			b["expected_version"] = w.get(w.lead, key).Version
			return w.impl.Call("decision.amend", apitest.P{"key": key}, b)
		}
		if v := w.get(w.lead, key); !v.HumanOnly {
			t.Fatalf("a technical request to lead: human_only %v", v.HumanOnly)
		}
		version := w.get(w.lead, key).Version
		p := amend(body{"addressee": "role:reviewer"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFieldImmutable)
		if b, _ := json.Marshal(p); !strings.Contains(string(b), `"addressee"`) {
			t.Fatalf("the refusal names no addressee: %s", b)
		}
		if v := w.get(w.lead, key); v.Version != version || v.Addressee != "lead" || !v.HumanOnly {
			t.Fatalf("after the refused amendment: version %d, addressee %s, human_only %v", v.Version, v.Addressee, v.HumanOnly)
		}
		w.answer(w.rev, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		// Still human-only: accepted.
		amend(body{"addressee": "any_human"}).WantStatus(t, http.StatusOK)
		amend(body{"kind": "scope", "addressee": "role:reviewer"}).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, key); v.Kind != "scope" || v.Addressee != "role:reviewer" || !v.HumanOnly {
			t.Fatalf("after the stricter amendment: %s to %s, human_only %v", v.Kind, v.Addressee, v.HumanOnly)
		}
		w.answer(w.rev, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.Check(t)
	})
}

// TestWithdrawAnyHuman (design 8; review r-7): a request addressed to
// any_human is addressed to every human member who can write, so one on
// the web may withdraw it, with a reason, cancelling its waits; an agent
// that did not raise it may not. Guard withdraw_any_human.
func TestWithdrawAnyHuman(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("scope", "any_human", []string{tk}, nil)).Decision.Key
		withdraw := func(c *apitest.Client) *apitest.Response {
			return c.Call("decision.withdraw", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version,
				"reason": "Asked in the wrong place."})
		}
		withdraw(w.rev).WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		var out api.DecisionWithdrawOut
		withdraw(w.lead).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Decision.State != api.DecisionWithdrawn || len(out.WaitsCancelled) != 1 || out.WaitsCancelled[0].Ticket != tk {
			t.Fatalf("lead's withdrawal: %+v", out)
		}
		w.move(w.impl, tk, "in-progress", nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}
