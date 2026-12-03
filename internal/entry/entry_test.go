package entry_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/entry"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDecisionEntryRefusedFromEveryCaller: no caller appends an entry of
// type decision, an agent, a human's CLI token, a human's web session and
// an admin alike, and none corrects or moves one: 422 reserved_entry_type
// (I13; slice 2a plan, section 7). The decision row is inserted directly,
// as slice 2b's answers will write them. Guard: reserved_decision.
func TestDecisionEntryRefusedFromEveryCaller(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		cli := w.humanCLI("dev-1", apitest.PA)
		member := w.Human("dev-2", apitest.Member, apitest.PA)
		key := w.ticket(w.lead, apitest.PA)
		for _, c := range []*apitest.Client{agent, cli, member, w.lead} {
			p := w.try(c, key, body{"type": "decision", "body": "Discount first."}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedEntryType)
			if p.Field != "type" {
				t.Errorf("%s: field %q", c.Handle, p.Field)
			}
		}
		d := w.insertDecision(key)
		for _, c := range []*apitest.Client{agent, w.lead} {
			w.try(c, key, body{"type": "correction", "body": "The answer said gift card first.", "fields": body{"target": d}}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedEntryType)
			for _, b := range []body{{"state": "withdrawn"}, {"state": "superseded", "superseded_by": d}} {
				b["expected_version"] = 1
				w.set(c, key, d, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedEntryType)
			}
		}
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM entry WHERE type = 'decision' AND state = 'current'").Scan(&n); err != nil || n != 1 {
			t.Errorf("%d current decision entries (%v); want the one inserted, unchanged", n, err)
		}
	})
}

// TestSupersededEntryCollapsesNamingItsSuperseder: a superseded entry is
// absent from entry.list by default; under state=all it is one line whose
// why names the entry that superseded it, and entry.get names it too.
// Guard: collapse_why.
func TestSupersededEntryCollapsesNamingItsSuperseder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		old := w.add(agent, key, body{"type": "status", "body": "Reproduced the wrong total."})
		newer := w.add(agent, key, body{"type": "status", "body": "Fixed the rounding; CI running."})
		if newer.Supersedes != old.ID {
			t.Fatalf("the newer status supersedes %q; want %s", newer.Supersedes, old.ID)
		}
		if got := ids(w.list(agent, key, nil).Entries); !reflect.DeepEqual(got, []string{newer.ID}) {
			t.Errorf("by default: %v; want only the newer status", got)
		}
		all := w.list(agent, key, query("state", "all")).Entries
		if len(all) != 2 || all[1].ID != old.ID || all[1].Why == nil || all[1].Why.Reason != "superseded" || all[1].Why.By != newer.ID ||
			all[1].Why.Actor != "impl-1" || all[1].State != "superseded" {
			t.Fatalf("under state=all: %s", jsonOf(t, all))
		}
		if got := ids(w.list(agent, key, query("state", "collapsed")).Entries); !reflect.DeepEqual(got, []string{old.ID}) {
			t.Errorf("collapsed: %v", got)
		}
		if e := w.get(agent, key, old.ID); e.SupersededBy != newer.ID || e.Why == nil || e.Why.By != newer.ID || e.Body != "Reproduced the wrong total." {
			t.Errorf("entry.get: %s", jsonOf(t, e))
		}
		w.Check(t)
	})
}

// TestCorrectionPointsAtItsTarget: a correction names its target, which
// collapses as corrected, naming the correction; a target that is another
// ticket's is 422 invalid_reference, and one of another workspace gets the
// very refusal an unknown id gets. Guard: correction_target.
func TestCorrectionPointsAtItsTarget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		key, other := w.ticket(w.lead, apitest.PA), w.ticket(w.lead, apitest.PA)
		elsewhere := w.ticket(w.lead, apitest.PB)
		e1 := w.add(agent, key, body{"type": "status", "body": "Rounding happens before the discount."})
		e2 := w.add(agent, key, body{"type": "correction", "body": "Rounding happens after the discount.", "fields": body{"target": e1.ID}})
		if e2.Supersedes != e1.ID {
			t.Errorf("the correction supersedes %q; want %s", e2.Supersedes, e1.ID)
		}
		if g := w.get(agent, key, e2.ID); g.Fields.Target != e1.ID {
			t.Errorf("the correction's target %q", g.Fields.Target)
		}
		if g := w.get(agent, key, e1.ID); g.Why == nil || g.Why.Reason != "corrected" || g.Why.By != e2.ID || !reflect.DeepEqual(g.Corrections, []string{e2.ID}) {
			t.Errorf("the corrected entry: %s", jsonOf(t, g))
		}
		x := w.note(agent, other, "On the other ticket.")
		p := w.try(agent, key, body{"type": "correction", "body": "Wrong.", "fields": body{"target": x.ID}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "fields.target" {
			t.Errorf("field %q", p.Field)
		}
		y := w.note(agent, elsewhere, "In another workspace.")
		unknown := "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
		a := w.try(agent, key, body{"type": "correction", "body": "Wrong.", "fields": body{"target": y.ID}, "idempotency_key": "k1"})
		b := w.try(agent, key, body{"type": "correction", "body": "Wrong.", "fields": body{"target": unknown}, "idempotency_key": "k2"})
		pa := a.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		pb := b.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if strings.ReplaceAll(pa.Detail, y.ID, "X") != strings.ReplaceAll(pb.Detail, unknown, "X") || pa.Fix != pb.Fix {
			t.Errorf("another workspace's entry is told apart from an unknown one: %q / %q", pa.Detail, pb.Detail)
		}
		w.Check(t)
	})
}

// TestCorrectionNeverClosesFindingOrQuestion: a correction of an open
// finding or question leaves it open (ruling 5), so no_open cannot be
// dodged by correcting. Guard: correction_keeps_open.
func TestCorrectionNeverClosesFindingOrQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		f := w.finding(w.lead, key, "blocker", "Zero-value lines round to -0.00.")
		q := w.question(w.lead, key, "impl-1", "Which rounding mode does the receipt use?")
		for _, target := range []api.EntryRef{f, q} {
			c := w.add(agent, key, body{"type": "correction", "body": "This is not a problem.", "fields": body{"target": target.ID}})
			if c.Supersedes != "" {
				t.Errorf("the correction of %s supersedes %q", target.Type, c.Supersedes)
			}
			if g := w.get(agent, key, target.ID); g.State != "open" || g.Why != nil {
				t.Errorf("the %s after a correction: %s, why %+v", target.Type, g.State, g.Why)
			}
		}
		w.Check(t)
	})
}

// TestSameKeyEvidenceSupersedes: evidence of a key supersedes the current
// evidence of that key (appendix F5), and two appends racing on one key
// leave exactly one current. Guard: evidence_key.
func TestSameKeyEvidenceSupersedes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		ev := func(run string) body {
			return body{"type": "evidence", "body": "50 of 50 combined-code checkout runs total correctly.", "confidence": "verified",
				"evidence": []any{body{"url": "https://ci.example.org/runs/" + run, "url_kind": "ci_run"}}, "fields": body{"evidence_key": "checkout-runs"}}
		}
		e3 := w.add(agent, key, ev("8811"))
		e4 := w.add(agent, key, ev("8812"))
		if e4.Supersedes != e3.ID {
			t.Fatalf("e4 supersedes %q; want e3", e4.Supersedes)
		}
		other := w.add(agent, key, body{"type": "evidence", "body": "Receipts match.", "fields": body{"evidence_key": "receipts"}})
		if other.Supersedes != "" {
			t.Errorf("evidence of another key supersedes %q", other.Supersedes)
		}
		if g := w.get(agent, key, e3.ID); g.SupersededBy != e4.ID {
			t.Errorf("e3 is superseded by %q", g.SupersededBy)
		}
		// Racing appends on one key: the lock serialises them, each
		// superseding the one before, and one stays current.
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				b := ev("90" + string(rune('0'+i)))
				b["idempotency_key"] = "race:" + string(rune('a'+i))
				r := agent.Call("entry.append", apitest.P{"key": key}, b)
				if r.Status != http.StatusCreated {
					t.Errorf("a racing append: %d %s", r.Status, r.Body)
				}
			}(i)
		}
		wg.Wait()
		cur := w.list(agent, key, query("type", "evidence", "evidence_key", "checkout-runs")).Entries
		if len(cur) != 1 {
			t.Errorf("%d current checkout-runs evidence entries: %s", len(cur), jsonOf(t, cur))
		}
		w.Check(t)
	})
}

// TestNewerStatusSupersedes: a newer status supersedes the previous current
// status. Guard: status_supersede.
func TestNewerStatusSupersedes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		a := w.add(w.lead, key, body{"type": "status", "body": "Started."})
		b := w.add(w.lead, key, body{"type": "status", "body": "Half done."})
		c := w.add(w.lead, key, body{"type": "status", "body": "Done."})
		if b.Supersedes != a.ID || c.Supersedes != b.ID {
			t.Errorf("supersedes: %q, %q", b.Supersedes, c.Supersedes)
		}
		if got := ids(w.list(w.lead, key, query("type", "status")).Entries); !reflect.DeepEqual(got, []string{c.ID}) {
			t.Errorf("current statuses %v", got)
		}
		w.Check(t)
	})
}

// TestNewerHandoffSupersedes: a newer hand-off supersedes the previous
// current one; a list row shows a hand-off's stopped_at. Guard:
// handoff_supersede.
func TestNewerHandoffSupersedes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		h1 := w.add(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "F3 reproduced.", "next": []any{"Fix rounding"}}})
		h2 := w.add(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "F3 fixed at 9c41e7a.",
			"work": body{"branch": "fix/checkout-totals", "head": "9c41e7a"}}})
		if h2.Supersedes != h1.ID {
			t.Errorf("the second hand-off supersedes %q", h2.Supersedes)
		}
		rows := w.list(agent, key, query("type", "handoff")).Entries
		if len(rows) != 1 || rows[0].ID != h2.ID || rows[0].Excerpt != "F3 fixed at 9c41e7a." {
			t.Errorf("current hand-offs %s", jsonOf(t, rows))
		}
		// A hand-off needs stopped_at; another type's field is refused.
		w.try(agent, key, body{"type": "handoff", "body": "Stopping."}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		p := w.try(agent, key, body{"type": "note", "body": "A note.", "fields": body{"severity": "blocker"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if p.Field != "fields.severity" {
			t.Errorf("field %q", p.Field)
		}
		w.Check(t)
	})
}

// TestNotesCollapseAfterHandoffOr14Days: a note or correction older than
// the last hand-off collapses as before_handoff, naming the hand-off, and
// one older than 14 days as aged; a status does not. Guard: aged_collapse.
func TestNotesCollapseAfterHandoffOr14Days(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key, other := w.ticket(w.lead, apitest.PA), w.ticket(w.lead, apitest.PA)
		n1 := w.note(w.lead, key, "Tried the gift card first.")
		s1 := w.add(w.lead, key, body{"type": "status", "body": "Investigating."})
		h := w.add(w.lead, key, body{"type": "handoff", "fields": body{"stopped_at": "Reproduced."}})
		n2 := w.note(w.lead, key, "After the hand-off.")
		rows := w.list(w.lead, key, nil).Entries
		if got := ids(rows); !reflect.DeepEqual(got, []string{n2.ID, h.ID, s1.ID}) {
			t.Fatalf("current after a hand-off: %v", got)
		}
		col := w.list(w.lead, key, query("state", "collapsed")).Entries
		if len(col) != 1 || col[0].ID != n1.ID || col[0].Why.Reason != "before_handoff" || col[0].Why.By != h.ID || col[0].State != "current" {
			t.Errorf("collapsed: %s", jsonOf(t, col))
		}
		old := w.note(w.lead, other, "An old note.")
		w.Clock.Advance(15 * 24 * time.Hour)
		col = w.list(w.lead, other, query("state", "collapsed")).Entries
		if len(col) != 1 || col[0].ID != old.ID || col[0].Why.Reason != "aged" {
			t.Errorf("after 15 days: %s", jsonOf(t, col))
		}
		w.Check(t)
	})
}

// TestOnlyAddresseeAnswerCloses: a question closes on an answer from its
// addressee, a holder of its role, or a human for any_human (ruling 5);
// any other answer is a reply that leaves it open, and the asker may
// accept one. Once answered, earlier replies collapse as replies. Guard:
// question_close.
func TestOnlyAddresseeAnswerCloses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)

		q := w.question(impl, key, "lead", "Which applies first, the discount or the gift card?")
		reply := w.answer(rev, key, q.ID, "The design says discount first.")
		if reply.QuestionState != "open" {
			t.Fatalf("rev-1's reply: question_state %q; want open", reply.QuestionState)
		}
		if g := w.get(impl, key, q.ID); g.State != "open" {
			t.Errorf("after a reply the question is %s", g.State)
		}
		ans := w.answer(w.lead, key, q.ID, "Discount first.")
		if ans.QuestionState != "answered" {
			t.Fatalf("lead's answer: question_state %q", ans.QuestionState)
		}
		g := w.get(impl, key, q.ID)
		if g.State != "answered" || g.Why == nil || g.Why.By != ans.ID || !reflect.DeepEqual(g.Answers, []string{reply.ID, ans.ID}) {
			t.Errorf("the answered question: %s", jsonOf(t, g))
		}
		if g := w.get(impl, key, reply.ID); g.Why == nil || g.Why.Reason != "reply" || g.Why.By != ans.ID {
			t.Errorf("the earlier reply: %s", jsonOf(t, g.Why))
		}
		// An answer to the question once answered is a reply, recorded and
		// collapsed, whoever sends it: the addressee again, or another
		// agent. The same request again under its key gives the same
		// entry. Guard: reply_after_close.
		again := body{"type": "answer", "body": "Discount first, as I said.", "fields": body{"target": q.ID}, "idempotency_key": "lead:again"}
		var first api.EntryAppendOut
		var retry struct {
			api.EntryAppendOut
			Replayed bool `json:"replayed"`
		}
		w.try(w.lead, key, again).WantStatus(t, http.StatusCreated).JSON(t, &first)
		w.try(w.lead, key, again).WantStatus(t, http.StatusOK).JSON(t, &retry)
		if !retry.Replayed || retry.Entry.ID != first.Entry.ID {
			t.Errorf("the retry under the same key: %s; want the first answer, %s, replayed", jsonOf(t, retry), first.Entry.ID)
		}
		late := w.answer(rev, key, q.ID, "Agreed: discount first.")
		for _, a := range []api.EntryRef{first.Entry, late} {
			if a.QuestionState != "answered" {
				t.Errorf("an answer after the question closed: question_state %q; want answered", a.QuestionState)
			}
			if g := w.get(impl, key, a.ID); g.State != "current" || g.Why == nil || g.Why.Reason != "reply" || g.Why.By != ans.ID {
				t.Errorf("an answer after the question closed: %s", jsonOf(t, g))
			}
		}
		g = w.get(impl, key, q.ID)
		if g.State != "answered" || g.Resolution == nil || g.Resolution.Entry != ans.ID ||
			!reflect.DeepEqual(g.Answers, []string{reply.ID, ans.ID, first.Entry.ID, late.ID}) {
			t.Errorf("the question after later answers: %s", jsonOf(t, g))
		}
		// An answer to a withdrawn question is a reply too.
		wq := w.question(impl, key, "lead", "Is the receipt in scope?")
		w.set(impl, key, wq.ID, body{"state": "withdrawn", "reason": "Asked on the wrong ticket."}).WantStatus(t, http.StatusOK)
		if a := w.answer(w.lead, key, wq.ID, "No."); a.QuestionState != "withdrawn" {
			t.Errorf("an answer to a withdrawn question: question_state %q", a.QuestionState)
		}
		if g := w.get(impl, key, wq.ID); g.State != "withdrawn" {
			t.Errorf("the withdrawn question after an answer: %s", g.State)
		}
		// A role: a holder answers.
		rq := w.question(impl, key, "role:reviewer", "Is the fix enough?")
		if a := w.answer(impl, key, rq.ID, "I think so."); a.QuestionState != "open" {
			t.Errorf("the asker's own answer to a role closes it")
		}
		if a := w.answer(rev, key, rq.ID, "Yes."); a.QuestionState != "answered" {
			t.Errorf("a holder of the role: %q", a.QuestionState)
		}
		// any_human: a human answers.
		hq := w.question(impl, key, "any_human", "May I merge?")
		if a := w.answer(rev, key, hq.ID, "Yes."); a.QuestionState != "open" {
			t.Errorf("an agent closes a question to any_human")
		}
		if a := w.answer(w.lead, key, hq.ID, "Yes, merge."); a.QuestionState != "answered" {
			t.Errorf("a human's answer to any_human: %q", a.QuestionState)
		}
		// The asker accepts an answer.
		aq := w.question(impl, key, "lead", "Should receipts list the discount first?")
		a := w.answer(rev, key, aq.ID, "Yes, as the decision says.")
		w.set(rev, key, aq.ID, body{"state": "answered", "answer": a.ID}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		w.set(impl, key, aq.ID, body{"state": "answered", "answer": a.ID}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, aq.ID); g.State != "answered" || g.Resolution == nil || g.Resolution.Entry != a.ID {
			t.Errorf("accepted: %s", jsonOf(t, g))
		}
		w.Check(t)
	})
}

// TestWithdrawSupersedeDeclineAuthority: only the author withdraws; the
// author or a human supersedes; the author, a human or a granted role
// declines a finding; anyone else gets 403 not_author with who_can.
// Guard: entry_authority.
func TestWithdrawSupersedeDeclineAuthority(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		n := w.note(rev, key, "A note by rev-1.")
		later := w.note(rev, key, "A later note.")
		p := w.set(impl, key, n.ID, body{"state": "withdrawn"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if p.WhoCan == nil || !reflect.DeepEqual(p.WhoCan.Actors, []string{"rev-1"}) {
			t.Errorf("withdraw: who_can %+v", p.WhoCan)
		}
		w.set(impl, key, n.ID, body{"state": "superseded", "superseded_by": later.ID}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		f := w.finding(rev, key, "blocker", "Zero-value lines round to -0.00.")
		p = w.set(impl, key, f.ID, body{"state": "declined", "reason": "Not reproducible."}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if p.WhoCan == nil || p.WhoCan.Kind != "human" || !reflect.DeepEqual(p.WhoCan.Actors, []string{"rev-1"}) {
			t.Errorf("decline: who_can %+v", p.WhoCan)
		}
		// A human may supersede and decline; the author may withdraw.
		w.set(w.lead, key, n.ID, body{"state": "superseded", "superseded_by": later.ID}).WantStatus(t, http.StatusOK)
		w.set(rev, key, later.ID, body{"state": "withdrawn", "reason": "Wrong ticket."}).WantStatus(t, http.StatusOK)
		w.set(w.lead, key, f.ID, body{"state": "declined", "reason": "Intended: zero lines show as 0.00 on the receipt."}).WantStatus(t, http.StatusOK)
		// A move from a state already left is not allowed, listing the
		// type's moves.
		tp := w.set(w.lead, key, f.ID, body{"state": "resolved", "resolution": body{"revision": "9c41e7a"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		if !strings.Contains(tp.Detail, "declined already") {
			t.Errorf("detail %q", tp.Detail)
		}
		// A stale version is a conflict.
		f2 := w.finding(rev, key, "minor", "A typo in the receipt.")
		w.set(impl, key, f2.ID, body{"state": "resolved", "resolution": body{"revision": "9c41e7a"}, "expected_version": 7}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		w.Check(t)
	})
}

// TestResolveNeedsLink: resolving a finding names exactly one of a web
// address, a revision or an entry of the ticket; any writer resolves.
// Guard: resolve_link.
func TestResolveNeedsLink(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		f := w.finding(w.lead, key, "blocker", "Zero-value lines round to -0.00.")
		for _, b := range []body{{"state": "resolved"}, {"state": "resolved", "resolution": body{"revision": "9c41e7a", "url": "https://code.example.org/pulls/88"}}} {
			p := w.set(impl, key, f.ID, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			if p.Field != "resolution" {
				t.Errorf("field %q", p.Field)
			}
		}
		w.set(impl, key, f.ID, body{"state": "resolved", "resolution": body{"entry": "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		var out api.EntrySetStateOut
		w.set(impl, key, f.ID, body{"state": "resolved", "resolution": body{"revision": "9c41e7a"}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Entry.State != "resolved" || out.Entry.Version != 2 || out.Entry.Number != "F1" {
			t.Errorf("ack %+v", out.Entry)
		}
		if g := w.get(impl, key, f.ID); g.Why == nil || g.Why.Reason != "resolved" || g.Resolution == nil || g.Resolution.Revision != "9c41e7a" {
			t.Errorf("resolved: %s", jsonOf(t, g))
		}
		w.Check(t)
	})
}

// TestDeclineNeedsReason: declining a finding says why. Guard:
// decline_reason.
func TestDeclineNeedsReason(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		f := w.finding(w.lead, key, "major", "The receipt omits the discount line.")
		for _, reason := range []string{"", "   "} {
			p := w.set(w.lead, key, f.ID, body{"state": "declined", "reason": reason}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			if p.Field != "reason" {
				t.Errorf("field %q", p.Field)
			}
		}
		w.set(w.lead, key, f.ID, body{"state": "declined", "reason": "The receipt lists it under totals."}).WantStatus(t, http.StatusOK)
		if g := w.get(w.lead, key, f.ID); g.Reason != "The receipt lists it under totals." || g.Why.Reason != "declined" {
			t.Errorf("declined: %s", jsonOf(t, g))
		}
		w.Check(t)
	})
}

// TestEntryListFilters: entry.list filters by type, state, author kind,
// confidence and evidence key, newest first, and pages with a cursor.
// Guard: entry_filters.
func TestEntryListFilters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		h := w.add(w.lead, key, body{"type": "status", "body": "By lead.", "confidence": "assumed"})
		a := w.add(agent, key, body{"type": "note", "body": "By impl-1.", "confidence": "inferred"})
		v := w.add(agent, key, body{"type": "evidence", "body": "Runs pass.", "confidence": "verified",
			"evidence": []any{body{"url": "https://ci.example.org/runs/1"}}, "fields": body{"evidence_key": "runs"}})
		f := w.finding(w.lead, key, "nit", "A comma.")
		for _, c := range []struct {
			q    []string
			want []string
		}{
			{nil, []string{f.ID, v.ID, a.ID, h.ID}},
			{[]string{"author_kind", "agent"}, []string{v.ID, a.ID}},
			{[]string{"author_kind", "human"}, []string{f.ID, h.ID}},
			{[]string{"confidence", "verified"}, []string{v.ID}},
			{[]string{"confidence", "assumed"}, []string{h.ID}},
			{[]string{"type", "note", "type", "status"}, []string{a.ID, h.ID}},
			{[]string{"state", "open"}, []string{f.ID}},
			{[]string{"evidence_key", "runs"}, []string{v.ID}},
		} {
			if got := ids(w.list(agent, key, query(c.q...)).Entries); !reflect.DeepEqual(got, c.want) {
				t.Errorf("%v: %v; want %v", c.q, got, c.want)
			}
		}
		// Pages of 2, carried on by the cursor; another filter's cursor is
		// refused.
		page := w.list(agent, key, query("limit", "2"))
		if page.Total != 4 || len(page.Entries) != 2 || page.NextCursor == "" {
			t.Fatalf("page 1: %s", jsonOf(t, page))
		}
		rest := w.list(agent, key, query("limit", "2", "cursor", page.NextCursor))
		if got := ids(rest.Entries); !reflect.DeepEqual(got, []string{a.ID, h.ID}) || rest.NextCursor != "" {
			t.Errorf("page 2: %v, cursor %q", got, rest.NextCursor)
		}
		agent.CallQuery("entry.list", apitest.P{"key": key}, query("cursor", page.NextCursor, "type", "note"), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.Check(t)
	})
}

// TestEntryListSince: entry.list's since lists only what was written after
// that entry of the ticket, newest first, a collapsed status included under
// state=all, and pages within the bound; an entry of another ticket is
// refused, and a bounded query's cursor holds only for the same bound (what
// Mark answered… offers, R209 item 2).
func TestEntryListSince(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		before := w.note(agent, key, "Before the question.")
		q := w.question(w.lead, key, "impl-1", "What is the exact command?")
		s1 := w.add(agent, key, body{"type": "status", "body": "Running it."})
		n := w.note(agent, key, "scripts/export.sh --month 10")
		s2 := w.add(agent, key, body{"type": "status", "body": "Done."})
		if got := ids(w.list(w.lead, key, query("since", q.ID, "state", "all")).Entries); !reflect.DeepEqual(got, []string{s2.ID, n.ID, s1.ID}) {
			t.Errorf("since the question, every state: %v; want %v", got, []string{s2.ID, n.ID, s1.ID})
		}
		// The older status collapsed under the newer: current drops it.
		if got := ids(w.list(w.lead, key, query("since", q.ID)).Entries); !reflect.DeepEqual(got, []string{s2.ID, n.ID}) {
			t.Errorf("since the question, current: %v; want %v", got, []string{s2.ID, n.ID})
		}
		if got := ids(w.list(w.lead, key, query("since", before.ID, "type", "question")).Entries); !reflect.DeepEqual(got, []string{q.ID}) {
			t.Errorf("questions since the first note: %v; want %v", got, []string{q.ID})
		}
		page := w.list(w.lead, key, query("since", q.ID, "state", "all", "limit", "2"))
		if page.Total != 3 || len(page.Entries) != 2 || page.NextCursor == "" {
			t.Fatalf("since, page 1: %s", jsonOf(t, page))
		}
		rest := w.list(w.lead, key, query("since", q.ID, "state", "all", "limit", "2", "cursor", page.NextCursor))
		if got := ids(rest.Entries); !reflect.DeepEqual(got, []string{s1.ID}) || rest.NextCursor != "" {
			t.Errorf("since, page 2: %v, cursor %q", got, rest.NextCursor)
		}
		w.lead.CallQuery("entry.list", apitest.P{"key": key}, query("state", "all", "limit", "2", "cursor", page.NextCursor), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		other := w.ticket(w.lead, apitest.PA)
		elsewhere := w.note(w.lead, other, "On another ticket.")
		w.lead.CallQuery("entry.list", apitest.P{"key": key}, query("since", elsewhere.ID), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.Check(t)
	})
}

// TestAuditVerifyCatchesEditedBody: E7's insert-only check finds an entry
// whose body or fields were edited in the database, where no operation can
// edit them. Guard: entry_body_audit.
func TestAuditVerifyCatchesEditedBody(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		n := w.note(w.lead, key, "Owner said discount first.")
		h := w.add(w.lead, key, body{"type": "handoff", "fields": body{"stopped_at": "Waiting on CI."}})
		ctx := context.Background()
		if err := check.VerifyEntries(ctx, w.Store().R); err != nil {
			t.Fatalf("before the edit: %v", err)
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE entry SET body = ? WHERE id = ?", "Owner said gift card first.", n.ID); err != nil {
			t.Fatal(err)
		}
		if err := check.VerifyEntries(ctx, w.Store().R); err == nil || !strings.Contains(err.Error(), n.ID) {
			t.Errorf("an edited body: %v", err)
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE entry SET body = ? WHERE id = ?", "Owner said discount first.", n.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Store().W.ExecContext(ctx, `UPDATE entry SET fields = ? WHERE id = ?`, `{"stopped_at":"Done."}`, h.ID); err != nil {
			t.Fatal(err)
		}
		if err := check.VerifyEntries(ctx, w.Store().R); err == nil || !strings.Contains(err.Error(), h.ID) {
			t.Errorf("edited fields: %v", err)
		}
	})
}

// TestQuestionAddressee: a question to a handle that is no member is 422
// not_member; to a role no member holds, 422 no_eligible_answerer with
// who_can. Guard: question_addressee.
func TestQuestionAddressee(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		p := w.try(agent, key, body{"type": "question", "body": "Who decides?", "fields": body{"addressee": "nobody-here"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotMember)
		if p.Field != "fields.addressee" {
			t.Errorf("field %q", p.Field)
		}
		p = w.try(agent, key, body{"type": "question", "body": "Who decides?", "fields": body{"addressee": "role:measurement"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		if p.WhoCan == nil {
			t.Errorf("no_eligible_answerer without who_can")
		}
		w.question(agent, key, "role:owner", "Discount or gift card first?")
	})
}

// TestEntryBodyLimit: an entry body is at most 16,384 bytes of UTF-8 (413
// too_large), counted in bytes whatever the script. Guard:
// entry_body_limit.
func TestEntryBodyLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		w.note(w.lead, key, strings.Repeat("x", api.EntryBodyMax))
		w.try(w.lead, key, body{"type": "note", "body": strings.Repeat("x", api.EntryBodyMax+1)}).WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge)
		// 5,462 three-byte characters are 16,386 bytes.
		w.try(w.lead, key, body{"type": "note", "body": strings.Repeat("漢", 5462)}).WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge)
		w.Check(t)
	})
}

// TestEntryChecksHold: after appends of every type and every move, the
// entry rows-against-events checks hold, and a row edited in the database
// is reported.
func TestEntryChecksHold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(agent, key, "lead", "Which first?")
		w.answer(w.lead, key, q.ID, "Discount first.")
		f := w.finding(w.lead, key, "blocker", "A bug.")
		w.set(agent, key, f.ID, body{"state": "resolved", "resolution": body{"url": "https://code.example.org/pulls/88"}}).WantStatus(t, http.StatusOK)
		w.add(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "Done."}})
		w.Check(t)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE entry SET state = 'open' WHERE id = ?", f.ID); err != nil {
			t.Fatal(err)
		}
		if err := entry.Replay(context.Background(), w.Store().R); err == nil || !strings.Contains(err.Error(), f.ID) {
			t.Errorf("an edited state: %v", err)
		}
	})
}
