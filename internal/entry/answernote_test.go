package entry_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// coded is a reply's warnings of one code.
func coded(vs []problem.Violation, code string) []problem.Violation {
	var out []problem.Violation
	for _, v := range vs {
		if v.Code == code {
			out = append(out, v)
		}
	}
	return out
}

// answerFix is the JSON body of the entry.append command a warning's fix
// sends.
func answerFix(t *testing.T, detail string) body {
	t.Helper()
	_, cmd, ok := strings.Cut(detail, " --body '")
	end := strings.LastIndex(cmd, "'")
	var b body
	if !ok || end < 0 || json.Unmarshal([]byte(cmd[:end]), &b) != nil {
		t.Fatalf("the warning %q; want an entry.append command with a JSON body", detail)
	}
	return b
}

// checkCodes is the agent-check codes recorded against an object, sorted.
func (w *world) checkCodes(id string) string {
	w.t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), "SELECT code FROM agent_check WHERE object_id = ? ORDER BY code", id)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			w.t.Fatal(err)
		}
		codes = append(codes, c)
	}
	return strings.Join(codes, ",")
}

// TestAgentNoteAfterAPersonsQuestion (R306): an agent's note on a ticket
// where a person's question is open is kept with one answer_as_note
// warning on its type, whichever agent writes it, whose fix is the
// entry.append line that sends the note as the answer to the newest such
// question; the fix is a write the server keeps. A note that also asks a
// person is recorded in agent_check once for each code. A person's note,
// an agent's note where only an agent's question is open, and one once the
// person's questions are answered carry none. Guard: answer_as_note_warning.
func TestAgentNoteAfterAPersonsQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		other := w.Agent("impl-2", "box-b", "reviewer")
		key := w.ticket(alice, apitest.PA)

		if out := w.noteOut(other, key, "Starting on the receipt."); len(coded(out.Warnings, problem.CodeAnswerAsNote)) != 0 {
			t.Errorf("a note with no question open: %+v; want no answer_as_note", out.Warnings)
		}
		q := w.question(alice, key, "impl-1", "Does the receipt show the old total?")
		const reply = "Yes: the old total, struck through, above the new one."
		out := w.noteOut(other, key, reply)
		got := coded(out.Warnings, problem.CodeAnswerAsNote)
		if len(got) != 1 || out.Warnings[0].Code != problem.CodeAnswerAsNote || got[0].Field != "type" ||
			!strings.Contains(got[0].Detail, "alice's open question "+q.ID+" ") || !strings.Contains(got[0].Detail, `"Does the receipt show the old total?"`) ||
			!strings.Contains(got[0].Detail, "baton call entry.append key="+key+" --body '") || strings.Contains(got[0].Detail, "more question") {
			t.Fatalf("impl-2's note after alice's question to impl-1: %+v; want answer_as_note first, on type, naming %s, with its fix", out.Warnings, q.ID)
		}
		fix := answerFix(t, got[0].Detail)
		if f, _ := fix["fields"].(map[string]any); fix["type"] != "answer" || f["target"] != q.ID || fix["body"] != reply {
			t.Errorf("the fix's body %v; want type answer, target %s, the note as its body", fix, q.ID)
		}
		if g := w.get(w.lead, key, out.Entry.ID); g.Type != api.EntryNote || g.State != api.EntryCurrent {
			t.Errorf("the note as kept: %s %s", g.Type, g.State)
		}
		if c := w.checkCodes(out.Entry.ID); c != "answer_as_note" {
			t.Errorf("agent_check for the note: %q; want answer_as_note", c)
		}
		w.try(other, key, fix).WantStatus(t, http.StatusCreated)
		if g := w.get(w.lead, key, q.ID); g.State != api.EntryOpen {
			t.Errorf("alice's question to impl-1 after impl-2's answer: %s; want open, only its addressee closes it (R209)", g.State)
		}

		// The addressee's note warns too; a newer question of lead's is
		// the target, the other counted. R209's question_open names alice's
		// question to impl-1, another question, so it stands beside it.
		r := w.question(w.lead, key, "", "Which month does the export start at?")
		out = w.noteOut(impl, key, "October first. @lead should November follow at once?")
		if got := coded(out.Warnings, problem.CodeAnswerAsNote); len(got) != 1 || !strings.Contains(got[0].Detail, "lead's open question "+r.ID+" ") ||
			!strings.HasSuffix(got[0].Detail, " 1 more question from a person is open on this ticket.") ||
			len(coded(out.Warnings, "question_open")) != 1 || len(coded(out.Warnings, problem.CodeAskAsQuestion)) != 1 {
			t.Errorf("impl-1's asking note with two questions open: %+v; want answer_as_note naming %s with one more, question_open and ask_as_question", out.Warnings, r.ID)
		}
		if c := w.checkCodes(out.Entry.ID); c != "answer_as_note,ask_as_question" {
			t.Errorf("agent_check for the asking note: %q; want one row for each code", c)
		}
		if out := w.noteOut(alice, key, "Thanks, both."); len(out.Warnings) != 0 {
			t.Errorf("alice's note: %+v; want none, people are never checked", out.Warnings)
		}

		w.answer(impl, key, q.ID, "Yes, struck through.")
		w.answer(impl, key, r.ID, "October.")
		w.question(other, key, "impl-1", "Is the export script committed?")
		if out := w.noteOut(impl, key, "Export running."); len(coded(out.Warnings, problem.CodeAnswerAsNote)) != 0 {
			t.Errorf("impl-1's note with only an agent's question open: %+v; want no answer_as_note", out.Warnings)
		}
		w.Check(t)
	})
}

// TestAnswerAsNoteRefused (R306): with agent_checks refuse, an agent's
// note after a person's open question is refused, 422 answer_as_note, its
// violation the warning's fix and its fix naming the entry types a note
// that answers nothing is sent as, and nothing is stored; the same text as
// a status is kept, and as the answer the fix gives, and a person's note
// is kept. Guard: agent_checks_refuse.
func TestAnswerAsNoteRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(alice, apitest.PA)
		q := w.question(alice, key, "impl-1", "Does the receipt show the old total?")
		const reply = "Yes, struck through."
		warned := w.noteOut(impl, key, reply)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		var p problem.Problem
		w.try(impl, key, body{"type": "note", "body": reply}).WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		want := coded(warned.Warnings, problem.CodeAnswerAsNote)
		if p.Code != problem.CodeAnswerAsNote || len(p.Violations) != 1 || len(want) != 1 ||
			p.Violations[0].Detail != want[0].Detail || p.Violations[0].Field != "type" {
			t.Fatalf("the refusal: %+v; want answer_as_note with the warning %+v", p, warned.Warnings)
		}
		if !strings.Contains(p.Fix, "the command the refusal gives") || !strings.Contains(p.Fix, "as a status, evidence or a finding") {
			t.Errorf("the refusal's fix %q; want the answer command and, for a note that answers nothing, a status, evidence or a finding", p.Fix)
		}
		w.try(impl, key, body{"type": "status", "body": reply}).WantStatus(t, http.StatusCreated)
		notes := 0
		for _, e := range w.list(w.lead, key, nil).Entries {
			if e.Type == api.EntryNote {
				notes++
			}
		}
		if notes != 1 {
			t.Errorf("notes kept: %d; want only the warned one", notes)
		}
		w.try(impl, key, answerFix(t, p.Violations[0].Detail)).WantStatus(t, http.StatusCreated)
		if g := w.get(w.lead, key, q.ID); g.State != api.EntryAnswered {
			t.Errorf("alice's question after the fix: %s; want answered", g.State)
		}
		w.question(alice, key, "", "And the gift card line?")
		w.noteOut(alice, key, "@impl-1 the gift card line too, please.")
	})
}
