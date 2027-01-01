package entry_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// unheld checks that an agent's write on the unclaimed backlog ticket
// these tests use carries working_unheld last (BAT-D50 B), and returns
// the warnings before it.
func (w *world) unheld(ws []problem.Violation) []problem.Violation {
	w.t.Helper()
	if n := len(ws); n == 0 || ws[n-1].Code != api.BehindUnheld {
		w.t.Errorf("warnings %+v; want working_unheld last, the ticket being unclaimed", ws)
		return ws
	}
	return ws[:len(ws)-1]
}

// noteOut appends a note as c, which must be kept, and returns the reply.
func (w *world) noteOut(c *apitest.Client, key, text string) api.EntryAppendOut {
	w.t.Helper()
	var out api.EntryAppendOut
	w.try(c, key, body{"type": "note", "body": text}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	if out.Entry.Type != api.EntryNote || out.Entry.ID == "" {
		w.t.Fatalf("the note's reply: %+v; want the note kept", out.Entry)
	}
	return out
}

// TestNoteWarnsOfAQuestionOpen: an agent's note on a ticket where an
// agent's question to it is open is kept, and the reply carries
// question_open naming the newest such question, its asker and words, and
// the call that answers it; by its handle or a role it acts as. A person's
// note, another agent's, and a note once the question is answered carry
// none (R209). A note under another's open question is a reply, so it
// carries no working_unheld (BAT-251 review rulings). Where a person's question to it is open, answer_as_note
// names that question and replaces question_open, so the note carries one
// warning, the one recorded for the Lint page (R306). Guard:
// question_open_warning.
func TestNoteWarnsOfAQuestionOpen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		other := w.Agent("impl-2", "box-b", "reviewer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		w.Clock.Advance(time.Hour + time.Minute)

		if out := w.noteOut(impl, key, "Starting on the export."); len(w.unheld(out.Warnings)) != 0 {
			t.Errorf("a note with no question open: warnings %+v; want none", out.Warnings)
		}
		q := w.question(rev, key, "impl-1", "What is the exact command?\nFrom which folder?")
		out := w.noteOut(impl, key, "Run scripts/export.sh --month 2026-10 from the repository root.")
		if len(out.Warnings) != 1 {
			t.Fatalf("impl-1's note with rev-1's question open: warnings %+v; want one", out.Warnings)
		}
		v := out.Warnings[0]
		for _, want := range []string{"rev-1's question " + q.ID + " of ", " UTC asks you and is still open: \"What is the exact command? From which folder?\"",
			"A note does not answer it. Answer with type answer, fields.target " + q.ID + " and fields.as_read " + q.ID + "."} {
			if !strings.Contains(v.Detail, want) {
				t.Errorf("the warning's detail %q; want it to hold %q", v.Detail, want)
			}
		}
		if v.Code != "question_open" || v.Field != "type" || strings.Contains(v.Detail, "more question") {
			t.Errorf("the warning: %+v; want question_open on type, one question", v)
		}
		if g := w.get(w.lead, key, out.Entry.ID); g.Type != api.EntryNote || g.State != api.EntryCurrent {
			t.Errorf("the note as kept: %s %s", g.Type, g.State)
		}
		if g := w.get(w.lead, key, q.ID); g.State != api.EntryOpen {
			t.Errorf("the question after the note: %s; want open, a note never answers it", g.State)
		}
		if out := w.noteOut(other, key, "Reviewing the export script."); len(out.Warnings) != 0 {
			t.Errorf("impl-2's note, asked nothing, under rev-1's open question: warnings %+v; want none", out.Warnings)
		}
		if out := w.noteOut(w.lead, key, "Thanks."); len(out.Warnings) != 0 {
			t.Errorf("lead's note: warnings %+v; want none", out.Warnings)
		}

		// A question to the role impl-1 acts as, newer: named first, with
		// the count of the other.
		r := w.question(rev, key, "role:implementer", "Which month first?")
		out = w.noteOut(impl, key, "October first.")
		if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0].Detail, "question "+r.ID+" ") ||
			!strings.Contains(out.Warnings[0].Detail, "asks role implementer, which you act as") ||
			!strings.HasSuffix(out.Warnings[0].Detail, " 1 more question to you is open on this ticket.") {
			t.Errorf("impl-1's note with two questions open: %+v; want the role's question named, one more", out.Warnings)
		}

		w.answer(impl, key, q.ID, "scripts/export.sh --month 2026-10, from the repository root.")
		w.answer(impl, key, r.ID, "October.")
		if out := w.noteOut(impl, key, "Export running."); len(w.unheld(out.Warnings)) != 0 {
			t.Errorf("impl-1's note once both are answered: warnings %+v; want none", out.Warnings)
		}

		// A person's question to impl-1: both checks name it, and
		// answer_as_note alone is given and recorded.
		p := w.question(w.lead, key, "impl-1", "Is the export script committed?")
		// It answers a person, so it is a reply: no working_unheld.
		out = w.noteOut(impl, key, "Committed on the branch.")
		if len(out.Warnings) != 1 || out.Warnings[0].Code != problem.CodeAnswerAsNote ||
			!strings.Contains(out.Warnings[0].Detail, "lead's open question "+p.ID+" ") {
			t.Errorf("impl-1's note with lead's question to it open: %+v; want answer_as_note alone, naming %s", out.Warnings, p.ID)
		}
		if c := w.checkCodes(out.Entry.ID); c != "answer_as_note" {
			t.Errorf("agent_check for the note: %q; want answer_as_note", c)
		}
		w.Check(t)
	})
}
