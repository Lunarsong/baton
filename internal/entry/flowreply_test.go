package entry_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// flowCodes appends b as c, which must be kept, and returns its warnings'
// codes.
func (w *world) flowCodes(c *apitest.Client, key string, b body) []string {
	w.t.Helper()
	var out api.EntryAppendOut
	w.try(c, key, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	var cs []string
	for _, v := range out.Warnings {
		cs = append(cs, v.Code)
	}
	return cs
}

// TestFlowRepliesStayQuiet (BAT-251 review rulings): working_unheld stays
// quiet for communication. On a backlog ticket the agent holds no claim
// on, past its first hour, a plain note warns, but a note that asks the
// ticket's person (ask_as_question) and a note under another actor's open
// question are replies and carry none; the agent's own open question
// makes no reply of its notes. Its questions and answers never carry it.
// The rule is for notes: a hand-off that asks, or sits under another's
// open question, still warns.
func TestFlowRepliesStayQuiet(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		w.Clock.Advance(time.Hour + time.Minute)
		note := func(text string) []string {
			t.Helper()
			return w.flowCodes(impl, key, body{"type": "note", "body": text})
		}

		if got := note("Drafted the export script."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("a plain note: %v; want working_unheld", got)
		}
		if got := note("Do you want the export to run monthly?"); !slices.Contains(got, problem.CodeAskAsQuestion) || slices.Contains(got, api.BehindUnheld) {
			t.Errorf("a note asking the ticket's person: %v; want ask_as_question and no working_unheld", got)
		}
		if got := w.flowCodes(impl, key, body{"type": "question", "body": "Is the month boundary UTC?", "fields": body{"addressee": "lead"}}); slices.Contains(got, api.BehindUnheld) {
			t.Errorf("a question to the ticket's person: %v; want no working_unheld", got)
		}
		if got := note("Drafted the totals."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("a note under its own open question: %v; want working_unheld", got)
		}
		handoff := func(stopped string) []string {
			t.Helper()
			return w.flowCodes(impl, key, body{"type": "handoff", "fields": body{"stopped_at": stopped, "next": []string{"Run it"}}})
		}
		if got := handoff("Do you want the export to run monthly?"); !slices.Contains(got, api.BehindUnheld) {
			t.Errorf("a hand-off asking the ticket's person: %v; want working_unheld, the reply rule is for notes", got)
		}
		q := w.question(rev, key, "impl-1", "Which month runs first?")
		if got := note("Checking which month runs first."); slices.Contains(got, api.BehindUnheld) {
			t.Errorf("a note under rev-1's open question: %v; want no working_unheld", got)
		}
		if got := handoff("Drafted the export."); !slices.Contains(got, api.BehindUnheld) {
			t.Errorf("a hand-off under rev-1's open question: %v; want working_unheld, the reply rule is for notes", got)
		}
		if got := w.flowCodes(impl, key, body{"type": "answer", "body": "October.", "fields": body{"target": q.ID}}); len(got) != 0 {
			t.Errorf("an answer: %v; want none", got)
		}
		if got := note("Drafted the second export."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("a note once rev-1's question is answered: %v; want working_unheld", got)
		}
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM agent_check k JOIN entry e ON e.id = k.object_id
			WHERE k.code = 'working_unheld' AND e.type IN ('question', 'answer')`).Scan(&n); err != nil || n != 0 {
			t.Errorf("working_unheld on a question or answer: %d rows (%v), want 0", n, err)
		}
		w.Check(t)
	})
}

// TestFlowSkips (BAT-251 review rulings, design.md's two skips): an
// agent's lone first write within an hour of the ticket's creation is
// triage and carries no working_unheld; a second write warns, whether
// within the hour or after it. On a ticket the agent filed itself, its
// writes carry none until anyone has claimed the ticket.
func TestFlowSkips(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		note := func(c *apitest.Client, key, text string) []string {
			t.Helper()
			return w.flowCodes(c, key, body{"type": "note", "body": text})
		}

		triage := w.ticket(w.lead, apitest.PA)
		soon := w.ticket(w.lead, apitest.PA)
		if got := note(impl, triage, "Looked at the totals: the rounding is per invoice."); len(got) != 0 {
			t.Errorf("the lone first write in the ticket's first hour: %v; want none", got)
		}
		if got := note(impl, soon, "Looked at the totals."); len(got) != 0 {
			t.Errorf("the first write on a second new ticket: %v; want none", got)
		}
		if got := note(impl, soon, "Started on the rounding."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("a second write within the hour: %v; want working_unheld", got)
		}
		w.Clock.Advance(time.Hour + time.Minute)
		if got := note(impl, triage, "Started on the rounding."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("a second write after the hour: %v; want working_unheld", got)
		}
		late := w.ticket(w.lead, apitest.PA)
		w.Clock.Advance(time.Hour + time.Minute)
		if got := note(rev, late, "Read the report."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("a first write after the ticket's first hour: %v; want working_unheld", got)
		}

		own := w.ticket(impl, apitest.PA)
		if got := note(impl, own, "Filed from the failing nightly run."); len(got) != 0 {
			t.Errorf("a write on the agent's own new ticket: %v; want none", got)
		}
		w.Clock.Advance(2 * time.Hour)
		if got := note(impl, own, "The nightly run failed again."); len(got) != 0 {
			t.Errorf("a later write on the agent's own unclaimed ticket: %v; want none", got)
		}
		if got := note(rev, own, "Seen it fail too."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("another agent's write on it: %v; want working_unheld", got)
		}
		// The release moves it back to where the claim took it from.
		rev.Call("claim.take", apitest.P{"key": own}, body{}).WantSuccess(t)
		rev.Call("claim.release", apitest.P{"key": own}, body{}).WantSuccess(t)
		if got := note(impl, own, "It failed a third time."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("the filing agent's write once the ticket was claimed: %v; want working_unheld", got)
		}
		w.Check(t)
	})
}

// TestFlowSkipsSummaryEdits (BAT-251 review rulings): the triage skip is
// for the agent's lone first write, so in a ticket's first hour its second
// summary edit warns, and so does its note after a summary edit of its
// that a person has since overwritten.
func TestFlowSkipsSummaryEdits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		summary := func(c *apitest.Client, key, next string) []string {
			t.Helper()
			var s api.SummaryGetOut
			c.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			var out api.SummaryUpdateOut
			c.Call("summary.update", apitest.P{"key": key}, body{"expected_version": s.Summary.Version, "next_step": next,
				"idempotency_key": w.key(key + ":summary")}).WantStatus(t, http.StatusOK).JSON(t, &out)
			var cs []string
			for _, v := range out.Warnings {
				cs = append(cs, v.Code)
			}
			return cs
		}
		twice := w.ticket(w.lead, apitest.PA)
		if got := summary(impl, twice, "Rerun the cart suite."); len(got) != 0 {
			t.Errorf("the agent's first summary edit in the first hour: %v; want none", got)
		}
		if got := summary(impl, twice, "Fix the rounding."); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("its second summary edit in the first hour: %v; want working_unheld", got)
		}
		over := w.ticket(w.lead, apitest.PA)
		summary(impl, over, "Rerun the cart suite.")
		summary(w.lead, over, "Wait for the invoice.")
		if got := w.flowCodes(impl, over, body{"type": "note", "body": "Drafted the rounding."}); !slices.Equal(got, []string{api.BehindUnheld}) {
			t.Errorf("its note after its summary edit, since overwritten: %v; want working_unheld", got)
		}
	})
}
