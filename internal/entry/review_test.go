package entry_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The fixes after slice 2a's independent review.

// u builds a text from code points, so that the invisible characters these
// tests need are named by number in the source.
func u(rs ...rune) string { return string(rs) }

// TestBlankEntryTextRefused: an entry's required texts must show
// something: a note's or a finding's body of U+200B, or of U+00A0, and a
// hand-off whose stopped_at is a space, U+3000 or U+200B, are refused
// required_fields_missing naming the field, and nothing is stored; a
// finding is not declined with a reason of U+2060. Guard: visible_text.
func TestBlankEntryTextRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		for _, c := range []struct {
			b     body
			field string
		}{
			{body{"type": "note", "body": u(0x200b)}, "body"},
			{body{"type": "note", "body": u(0xa0)}, "body"},
			{body{"type": "finding", "body": u(0x200b, 0x2060), "fields": body{"severity": "blocker"}}, "body"},
			{body{"type": "handoff", "fields": body{"stopped_at": " "}}, "fields.stopped_at"},
			{body{"type": "handoff", "fields": body{"stopped_at": u(0x3000)}}, "fields.stopped_at"},
			{body{"type": "handoff", "fields": body{"stopped_at": u(0x200b)}}, "fields.stopped_at"},
		} {
			p := w.try(agent, key, c.b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			if p.Field != c.field {
				t.Errorf("%s: field %q; want %s", jsonOf(t, c.b), p.Field, c.field)
			}
		}
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM entry").Scan(&n); err != nil || n != 0 {
			t.Errorf("%d entries stored (%v); want none", n, err)
		}
		f := w.finding(agent, key, "major", "The receipt omits the discount line.")
		p := w.set(w.lead, key, f.ID, body{"state": "declined", "reason": u(0x2060)}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if p.Field != "reason" {
			t.Errorf("decline: field %q", p.Field)
		}
		if g := w.get(w.lead, key, f.ID); g.State != "open" {
			t.Errorf("the finding after a blank decline: %s", g.State)
		}
		w.Check(t)
	})
}

// versionOf reads the version of the object under key in a read's answer.
func versionOf(t *testing.T, r *apitest.Response, key string) float64 {
	t.Helper()
	var out map[string]map[string]any
	r.WantStatus(t, http.StatusOK).JSON(t, &out)
	v, _ := out[key]["version"].(float64)
	if v == 0 {
		t.Fatalf("no version under %s: %s", key, r.Body)
	}
	return v
}

// makeViewer makes a member of PA a viewer, through member.update.
func (w *world) makeViewer(handle string) {
	w.t.Helper()
	v := versionOf(w.t, w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": handle}, nil), "member")
	w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, body{"expected_version": v, "access": "viewer"}).
		WantStatus(w.t, http.StatusOK)
}

// TestAddresseeMustWrite: a question is addressed only to a member who can
// answer it: a viewer, or a disabled actor, is 422 no_eligible_answerer
// with who_can, and nothing is stored; a member who writes is asked.
// Guard: addressee_writes.
func TestAddresseeMustWrite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		w.Human("view-1", apitest.Viewer, apitest.PA)
		w.Human("dev-2", apitest.Member, apitest.PA)
		v := versionOf(t, w.lead.Call("person.get", apitest.P{"handle": "dev-2"}, nil), "person")
		w.lead.Call("person.update", apitest.P{"handle": "dev-2"}, body{"expected_version": v, "disabled": true}).WantStatus(t, http.StatusOK)
		key := w.ticket(w.lead, apitest.PA)
		for _, addr := range []string{"view-1", "dev-2"} {
			p := w.try(agent, key, body{"type": "question", "body": "Which rounding mode applies?", "fields": body{"addressee": addr}}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
			if p.Field != "fields.addressee" || p.WhoCan == nil {
				t.Errorf("a question to %s: field %q, who_can %+v", addr, p.Field, p.WhoCan)
			}
		}
		if rows := w.list(agent, key, query("type", "question", "state", "all")).Entries; len(rows) != 0 {
			t.Errorf("questions stored: %s", jsonOf(t, rows))
		}
		w.question(agent, key, "lead", "Which rounding mode applies?")
		w.Check(t)
	})
}

// TestResolutionEntryIsNewer: a finding resolved by an entry names one
// appended after it that stands: itself, an older entry, or a withdrawn
// one is 422 invalid_reference and the finding stays open; a newer
// evidence entry resolves it. Guard: resolve_newer.
func TestResolutionEntryIsNewer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		older := w.note(impl, key, "Reproduced on the staging basket.")
		f := w.finding(rev, key, "blocker", "Zero-value lines round to -0.00.")
		gone := w.note(impl, key, "Fixed, I think.")
		w.set(impl, key, gone.ID, body{"state": "withdrawn", "reason": "Not fixed yet."}).WantStatus(t, http.StatusOK)
		for _, id := range []string{f.ID, older.ID, gone.ID} {
			p := w.set(impl, key, f.ID, body{"state": "resolved", "resolution": body{"entry": id}}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if p.Field != "resolution.entry" {
				t.Errorf("resolved by %s: field %q", id, p.Field)
			}
		}
		if g := w.get(rev, key, f.ID); g.State != "open" {
			t.Fatalf("the finding after refused resolutions: %s", g.State)
		}
		ev := w.add(impl, key, body{"type": "evidence", "body": "Zero-value lines show 0.00 in 50 of 50 runs.", "confidence": "verified",
			"evidence": []any{body{"url": "https://ci.example.org/runs/8813"}}, "fields": body{"evidence_key": "zero-lines"}})
		w.set(impl, key, f.ID, body{"state": "resolved", "resolution": body{"entry": ev.ID}}).WantStatus(t, http.StatusOK)
		if g := w.get(rev, key, f.ID); g.State != "resolved" || g.Why == nil || g.Why.By != ev.ID {
			t.Errorf("resolved: %s", jsonOf(t, g))
		}
		w.Check(t)
	})
}

// TestCorrectionKeepsHandoffCurrent: a correction of the current hand-off
// leaves it current, listing the correction against it, so the ticket
// still has its hand-off: the current-state view shows it and an edge's
// requires_handoff still passes. A newer hand-off is what replaces one.
// Guard: correction_keeps_handoff.
func TestCorrectionKeepsHandoffCurrent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.Edge("backlog", "ready").Guards.RequiresHandoff = true
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(agent, apitest.PA)
		h := w.add(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "Reproduced on the staging basket."}})
		c := w.add(agent, key, body{"type": "correction", "body": "Reproduced on the production basket, not staging.", "fields": body{"target": h.ID}})
		if c.Supersedes != "" {
			t.Errorf("the correction supersedes %q; the hand-off should stay current", c.Supersedes)
		}
		if g := w.get(agent, key, h.ID); g.State != "current" || g.Why != nil || !reflect.DeepEqual(g.Corrections, []string{c.ID}) {
			t.Errorf("the corrected hand-off: %s", jsonOf(t, g))
		}
		var view api.TicketGetOut
		agent.CallQuery("ticket.get", apitest.P{"key": key}, query("view", "current"), nil).WantStatus(t, http.StatusOK).JSON(t, &view)
		if view.Current == nil || view.Current.LastHandoff == nil || view.Current.LastHandoff.ID != h.ID {
			t.Errorf("the view's last hand-off: %s", jsonOf(t, view.Current))
		}
		agent.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestSupersedeOpenNeedsSameType: an open finding or question is
// superseded only by a newer entry of its type that stands, a restatement;
// a newer note, or a withdrawn finding, is 422 invalid_reference and it
// stays open, so no_open is not cleared without a record of why. Guard:
// supersede_same_type.
func TestSupersedeOpenNeedsSameType(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		f1 := w.finding(rev, key, "blocker", "Zero-value lines round to -0.00.")
		q := w.question(rev, key, "lead", "Which rounding mode applies?")
		note := w.note(rev, key, "A note after them.")
		dropped := w.finding(rev, key, "blocker", "A restatement written in error.")
		w.set(rev, key, dropped.ID, body{"state": "withdrawn", "reason": "Written in error."}).WantStatus(t, http.StatusOK)
		for _, c := range []struct{ id, by string }{{f1.ID, note.ID}, {f1.ID, dropped.ID}, {q.ID, note.ID}} {
			p := w.set(rev, key, c.id, body{"state": "superseded", "superseded_by": c.by}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if p.Field != "superseded_by" {
				t.Errorf("field %q", p.Field)
			}
			if g := w.get(rev, key, c.id); g.State != "open" {
				t.Errorf("%s after a refused supersede: %s", c.id, g.State)
			}
		}
		f2 := w.finding(rev, key, "blocker", "Zero-value lines round to -0.00 on receipts too.")
		w.set(rev, key, f1.ID, body{"state": "superseded", "superseded_by": f2.ID}).WantStatus(t, http.StatusOK)
		q2 := w.question(rev, key, "lead", "Which rounding mode applies to receipts?")
		w.set(rev, key, q.ID, body{"state": "superseded", "superseded_by": q2.ID}).WantStatus(t, http.StatusOK)
		// A note is superseded by any newer entry, as before.
		w.set(rev, key, note.ID, body{"state": "superseded", "superseded_by": q2.ID}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAskerCannotAcceptOwnReply: a question's asker cannot accept their
// own reply as its answer (422 invalid_reference on answer); the question
// stays open, and the asker withdraws it instead. Guard:
// asker_self_answer.
func TestAskerCannotAcceptOwnReply(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "lead", "Which applies first, the discount or the gift card?")
		mine := w.answer(impl, key, q.ID, "I think the discount.")
		p := w.set(impl, key, q.ID, body{"state": "answered", "answer": mine.ID}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "answer" || !strings.Contains(p.Fix, "withdraw") {
			t.Errorf("field %q, fix %q", p.Field, p.Fix)
		}
		if g := w.get(impl, key, q.ID); g.State != "open" {
			t.Errorf("the question after its asker accepted their own reply: %s", g.State)
		}
		w.set(impl, key, q.ID, body{"state": "withdrawn", "reason": "Found it in the design."}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestMarkAnsweredWithWhatWasSaid (R209 item 2, D60 B): the asker or the
// one asked marks a question answered with an entry already written on the
// ticket since it, of any type, by anyone but its asker. lead, asked, marks
// it with their own note; the asker marks another with a third member's
// note. Anyone else is refused, with both named; an entry older than the
// question is no answer. Guards: answered_by_asked, answered_any_entry.
func TestMarkAnsweredWithWhatWasSaid(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		older := w.note(w.lead, key, "Written before the question.")
		q := w.question(impl, key, "lead", "Run the export for October and tell me when it is done.")
		done := w.note(w.lead, key, "Done.")
		// Neither the asker nor the one asked.
		p := w.set(rev, key, q.ID, body{"state": "answered", "answer": done.ID}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if !strings.Contains(p.Detail, "its asker (impl-1) or the one asked (lead)") || p.WhoCan == nil || !reflect.DeepEqual(p.WhoCan.Actors, []string{"impl-1", "lead"}) {
			t.Errorf("rev-1 marks it: detail %q, who_can %+v", p.Detail, p.WhoCan)
		}
		// An entry older than the question is no answer.
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": older.ID}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		// The one asked marks it answered with their own note.
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, q.ID); g.State != "answered" || g.Resolution == nil || g.Resolution.Entry != done.ID {
			t.Errorf("marked by the one asked: %s", jsonOf(t, g))
		}
		// The asker marks another with a note by someone else.
		q2 := w.question(impl, key, "lead", "What is the exact command?")
		cmd := w.note(rev, key, "From the repository's root: scripts/export.sh --month 2026-10.")
		w.set(impl, key, q2.ID, body{"state": "answered", "answer": cmd.ID}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, q2.ID); g.State != "answered" || g.Resolution == nil || g.Resolution.Entry != cmd.ID {
			t.Errorf("marked by the asker: %s", jsonOf(t, g))
		}
		w.Check(t)
	})
}

// TestMarkAnsweredByRoleOrAnyHuman: a question asked of a role is marked
// answered by any holder of it, and one asked of any_human by any human;
// another is refused, with who_can naming the role or the kind (D60 B).
// Guard: answered_by_asked.
func TestMarkAnsweredByRoleOrAnyHuman(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		impl2 := w.Agent("impl-2", "box-b", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		rev2 := w.Agent("rev-2", "box-d", "reviewer")
		ops := w.Human("ops-1", apitest.Member, apitest.PA)
		key := w.ticket(w.lead, apitest.PA)

		// Asked of a role: impl-2 holds another, rev-2 holds it.
		q := w.question(impl, key, "role:reviewer", "Is the migration safe to run twice?")
		said := w.note(rev, key, "Yes: every step checks before it writes.")
		p := w.set(impl2, key, q.ID, body{"state": "answered", "answer": said.ID}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if p.WhoCan == nil || !reflect.DeepEqual(p.WhoCan.Roles, []string{"reviewer"}) || !reflect.DeepEqual(p.WhoCan.Actors, []string{"impl-1"}) || p.WhoCan.Kind != "" {
			t.Errorf("impl-2 marks the role's question: who_can %+v", p.WhoCan)
		}
		w.set(rev2, key, q.ID, body{"state": "answered", "answer": said.ID}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, q.ID); g.State != "answered" || g.Resolution == nil || g.Resolution.Entry != said.ID {
			t.Errorf("marked by a holder of the role: %s", jsonOf(t, g))
		}

		// Asked of any human: an agent is refused, a human marks it.
		q2 := w.question(impl, key, "any_human", "May the export run tonight?")
		yes := w.note(w.lead, key, "Yes, after 22:00.")
		p = w.set(rev, key, q2.ID, body{"state": "answered", "answer": yes.ID}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if !strings.Contains(p.Detail, "the one asked (any human)") || p.WhoCan == nil || p.WhoCan.Kind != "human" || !reflect.DeepEqual(p.WhoCan.Actors, []string{"impl-1"}) || len(p.WhoCan.Roles) != 0 {
			t.Errorf("rev-1 marks any_human's question: detail %q, who_can %+v", p.Detail, p.WhoCan)
		}
		w.set(ops, key, q2.ID, body{"state": "answered", "answer": yes.ID}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, q2.ID); g.State != "answered" || g.Resolution == nil || g.Resolution.Entry != yes.ID {
			t.Errorf("marked by a human: %s", jsonOf(t, g))
		}
		w.Check(t)
	})
}

// TestReopenAnsweredQuestionOnAProject: on a project an answered question
// goes back to open while the project is in an open state of its own
// workflow, and not once it is finished.
func TestReopenAnsweredQuestionOnAProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "lead", "Which exports does the project cover?")
		done := w.note(w.lead, key, "October's.")
		put := func(state string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET type = 'arc', state = ? WHERE id = ?", state, w.ticketID(key)); err != nil {
				t.Fatal(err)
			}
		}
		put("building")
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		w.set(w.lead, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		put("done")
		w.set(w.lead, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
	})
}

// TestReopenAnsweredQuestion: an answered question goes back to open, by
// its asker at any time or by whoever marked it answered within 10
// minutes (Undo, replies-needs.html B); the answer is let go, and the
// question's waits and its needs.get row come back. A question withdrawn,
// closed with its ticket, or answered on a ticket now closed does not
// reopen this way. Guards: answered_reopen, question_wait.
func TestReopenAnsweredQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "lead", "Run the export for October and tell me when it is done.")
		var ack api.WaitAddOut
		impl.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("qw"), "kind": "question", "target": q.ID}).
			WantStatus(t, http.StatusCreated).JSON(t, &ack)
		waitState := func() string {
			t.Helper()
			var out api.WaitGetOut
			w.lead.Call("wait.get", apitest.P{"key": key, "id": ack.Wait.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Wait.State
		}
		done := w.note(w.lead, key, "Done.")
		// An open question is open already.
		w.set(impl, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		if n, s := answerCount(t, w.lead), waitState(); n != 0 || s == "open" {
			t.Fatalf("after the mark: lead's Answer count %d, the wait %s", n, s)
		}
		// entry.get lists the move back: the asker, and the marker for 10 minutes.
		if g := w.get(rev, key, q.ID); len(g.Moves) != 1 || g.Moves[0].To != "open" || !reflect.DeepEqual(g.Moves[0].WhoCan.Actors, []string{"impl-1", "lead"}) {
			t.Errorf("entry.get's moves of the answered question: %s", jsonOf(t, g.Moves))
		}
		// Neither the asker nor the one who marked it.
		p := w.set(rev, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if p.WhoCan == nil || !reflect.DeepEqual(p.WhoCan.Actors, []string{"impl-1", "lead"}) {
			t.Errorf("rev-1 reopens it: detail %q, who_can %+v", p.Detail, p.WhoCan)
		}
		// The marker's Undo.
		w.set(w.lead, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, q.ID); g.State != "open" || g.Resolution != nil || g.Closed != nil || len(g.Moves) != 3 {
			t.Errorf("after the Undo: %s", jsonOf(t, g))
		}
		if n, s := answerCount(t, w.lead), waitState(); n != 1 || s != "open" {
			t.Errorf("after the Undo: lead's Answer count %d, the wait %s; want 1, open", n, s)
		}
		// Past 10 minutes the marker may not; the asker may.
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(11 * time.Minute)
		p = w.set(w.lead, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if !strings.Contains(p.Detail, "within 10 minutes") || p.WhoCan == nil || !reflect.DeepEqual(p.WhoCan.Actors, []string{"impl-1"}) {
			t.Errorf("lead reopens after 11 minutes: detail %q, who_can %+v", p.Detail, p.WhoCan)
		}
		w.set(impl, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		if n, s := answerCount(t, w.lead), waitState(); n != 1 || s != "open" {
			t.Errorf("after the asker reopens: lead's Answer count %d, the wait %s; want 1, open", n, s)
		}
		// Withdrawn, it stays withdrawn.
		w.set(impl, key, q.ID, body{"state": "withdrawn"}).WantStatus(t, http.StatusOK)
		w.set(impl, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		// Closed with its ticket, it reopens with the ticket; answered on a
		// ticket closed since, it reopens once the ticket does.
		q2 := w.question(impl, key, "lead", "Which month first?")
		q3 := w.question(impl, key, "lead", "Is the old file kept?")
		yes := w.note(w.lead, key, "Yes, as export-old.csv.")
		w.set(w.lead, key, q3.ID, body{"state": "answered", "answer": yes.ID}).WantStatus(t, http.StatusOK)
		w.move(w.lead, key, "wont-fix")
		for _, id := range []string{q2.ID, q3.ID} {
			w.set(impl, key, id, body{"state": "open"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		}
		w.move(w.lead, key, "ready")
		w.set(impl, key, q3.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		// A project's, whose states are its own workflow's.
		arc := w.project("Gift cards at checkout")
		q4 := w.question(impl, arc, "lead", "Which cards first?")
		w.set(w.lead, arc, q4.ID, body{"state": "answered", "answer": w.note(w.lead, arc, "The paper ones.").ID}).WantStatus(t, http.StatusOK)
		w.set(w.lead, arc, q4.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAnswerEntryUndo: an answer entry that closes its question by itself
// gives its author the same 10-minute Undo as Mark answered: the author
// takes the question back to open within 10 minutes, its wait reopening;
// past them only the asker may. Guards: answered_reopen, question_wait.
func TestAnswerEntryUndo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "lead", "Which month does the export cover?")
		var ack api.WaitAddOut
		impl.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("qw"), "kind": "question", "target": q.ID}).
			WantStatus(t, http.StatusCreated).JSON(t, &ack)
		waitState := func() string {
			t.Helper()
			var out api.WaitGetOut
			w.lead.Call("wait.get", apitest.P{"key": key, "id": ack.Wait.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Wait.State
		}
		w.answer(w.lead, key, q.ID, "October.")
		if g := w.get(rev, key, q.ID); g.State != "answered" || len(g.Moves) != 1 || g.Moves[0].To != "open" || !reflect.DeepEqual(g.Moves[0].WhoCan.Actors, []string{"impl-1", "lead"}) {
			t.Fatalf("after lead's answer: state %s, moves %s", g.State, jsonOf(t, g.Moves))
		}
		if s := waitState(); s == "open" {
			t.Fatalf("after lead's answer the wait is %s", s)
		}
		w.set(rev, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		// The answer's author undoes it within 10 minutes.
		w.Clock.Advance(9 * time.Minute)
		w.set(w.lead, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		if g := w.get(impl, key, q.ID); g.State != "open" || g.Resolution != nil || g.Closed != nil {
			t.Errorf("after the answer's Undo: %s", jsonOf(t, g))
		}
		if s := waitState(); s != "open" {
			t.Errorf("after the answer's Undo the wait is %s; want open", s)
		}
		// A second answer closes it again; past 10 minutes its author may not
		// undo it, the asker may.
		w.answer(w.lead, key, q.ID, "October, from the first.")
		w.Clock.Advance(11 * time.Minute)
		p := w.set(w.lead, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		if p.WhoCan == nil || !reflect.DeepEqual(p.WhoCan.Actors, []string{"impl-1"}) {
			t.Errorf("lead undoes the answer after 11 minutes: detail %q, who_can %+v", p.Detail, p.WhoCan)
		}
		w.set(impl, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestReopenWindowEdge: whoever marked a question answered takes it back to
// open at exactly 10 minutes after marking it, and not 1 ms later; the
// asker still may.
func TestReopenWindowEdge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "lead", "Which month does the export cover?")
		done := w.note(w.lead, key, "October.")
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(10 * time.Minute)
		w.set(w.lead, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": done.ID}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(10*time.Minute + time.Millisecond)
		w.set(w.lead, key, q.ID, body{"state": "open"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)
		w.set(impl, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAnswerOnAnotherTicket: an answer whose target is a question on
// another ticket, and a Mark answered whose answer names another ticket's
// entry, are each refused just as an unknown id is (422 invalid_reference):
// an entry is looked up on its own ticket only.
func TestAnswerOnAnotherTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key, other := w.ticket(w.lead, apitest.PA), w.ticket(w.lead, apitest.PA)
		unknown := "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
		same := func(what, id string, a, b *apitest.Response) {
			t.Helper()
			pa := a.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			pb := b.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if pa.Field != pb.Field || strings.ReplaceAll(pa.Detail, id, "X") != strings.ReplaceAll(pb.Detail, unknown, "X") || pa.Fix != pb.Fix {
				t.Errorf("%s: another ticket's entry is told apart from an unknown one: %s %q %q / %s %q %q", what, pa.Field, pa.Detail, pa.Fix, pb.Field, pb.Detail, pb.Fix)
			}
		}
		elsewhere := w.question(impl, other, "lead", "Which month, on the other ticket?")
		same("answer's target", elsewhere.ID,
			w.try(w.lead, key, body{"type": "answer", "body": "October.", "fields": body{"target": elsewhere.ID}, "idempotency_key": "k1"}),
			w.try(w.lead, key, body{"type": "answer", "body": "October.", "fields": body{"target": unknown}, "idempotency_key": "k2"}))
		q := w.question(impl, key, "lead", "Which month does the export cover?")
		said := w.note(w.lead, other, "October, said on the other ticket.")
		same("Mark answered's answer", said.ID,
			w.set(w.lead, key, q.ID, body{"state": "answered", "answer": said.ID}),
			w.set(w.lead, key, q.ID, body{"state": "answered", "answer": unknown}))
		w.Check(t)
	})
}

// TestQuestionRowNamesTheNewestSince: the one asked's needs.get row for a
// question carries the newest entry they wrote on its ticket since it, not
// one before it or withdrawn, nor another's (replies-needs.html B: "Your
// status, 14:20: Done."), nor their note that replies to another entry
// (guard latest_aimed); the asker's You asked row carries none. The entry it
// names marks the question answered.
func TestQuestionRowNamesTheNewestSince(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		w.note(w.lead, key, "Written before the question.")
		q := w.question(impl, key, "lead", "Run the export for October and tell me when it is done.")
		row := func(c *apitest.Client, dir string) api.OwedRow {
			t.Helper()
			var out api.OwedListOut
			c.CallQuery("owed.list", nil, url.Values{"section": {api.SectionAnswer}, "dir": {dir}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Rows {
				if r.Object == q.ID {
					return r
				}
			}
			t.Fatalf("%s's owed.list dir=%s: no row for %s", c.Handle, dir, q.ID)
			return api.OwedRow{}
		}
		if r := row(w.lead, "by"); r.Latest != nil {
			t.Errorf("before lead writes since: latest %+v", r.Latest)
		}
		w.note(rev, key, "rev-1's note since.")
		status := w.add(w.lead, key, body{"type": "status", "body": "Done."})
		gone := w.note(w.lead, key, "Wrong ticket.")
		w.set(w.lead, key, gone.ID, body{"state": "withdrawn"}).WantStatus(t, http.StatusOK)
		// A reply to another entry is newer, and passed over (BAT-78).
		w.add(w.lead, key, body{"type": "note", "body": "Agreed.", "fields": body{"target": status.ID}})
		r := row(w.lead, "by")
		if r.Latest == nil || r.Latest.Entry != status.ID || r.Latest.Type != "status" || r.Latest.Text != "Done." || r.Latest.At == 0 {
			t.Fatalf("lead's row after the status: latest %+v; want %s, status, Done.", r.Latest, status.ID)
		}
		if r := row(impl, "to"); r.Latest != nil {
			t.Errorf("impl-1's You asked row: latest %+v", r.Latest)
		}
		aimed := w.add(w.lead, key, body{"type": "note", "body": "It is done.", "fields": body{"target": q.ID}})
		if r := row(w.lead, "by"); r.Latest == nil || r.Latest.Entry != aimed.ID {
			t.Errorf("after a note that replies to the question: latest %+v; want %s", r.Latest, aimed.ID)
		}
		w.set(w.lead, key, q.ID, body{"state": "answered", "answer": r.Latest.Entry}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestClosedEntryMovesForNoOne: a move of an entry already closed is 422
// transition_not_allowed for everyone, its author or not, rather than a
// 403 not_author that names an author who would be refused too. Guard:
// closed_before_author.
func TestClosedEntryMovesForNoOne(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		n := w.note(rev, key, "Written on the wrong ticket.")
		later := w.note(rev, key, "A later note.")
		w.set(rev, key, n.ID, body{"state": "withdrawn", "reason": "Wrong ticket."}).WantStatus(t, http.StatusOK)
		for _, c := range []*apitest.Client{impl, rev} {
			for _, b := range []body{{"state": "withdrawn"}, {"state": "superseded", "superseded_by": later.ID}} {
				p := w.set(c, key, n.ID, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
				if !strings.Contains(p.Detail, "withdrawn already") {
					t.Errorf("%s: detail %q", c.Handle, p.Detail)
				}
			}
		}
		w.Check(t)
	})
}
