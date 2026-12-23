package digest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/identity"
	"baton/internal/needs"
)

// TestQuestionRows (BAT-53): the owed part's questions are the agent's own
// first, then those it answers for people, each oldest first across its
// workspaces, so people's old questions never crowd out its own; a row says
// who asked, when, as short as says it, and the first words, its own words
// before a quote, within a row's bytes.
func TestQuestionRows(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	const day = 24 * time.Hour
	rows := questionRows([]needs.Question{
		{ID: "e_people_old", Ticket: "PA-1", By: "pat", Addressee: "any_human", Body: "Who signs off?", At: ago(400 * day), ForPeople: true},
		{ID: "e_today", Ticket: "PA-2", By: "lead", Addressee: "impl-1", Body: "> The export runs at six.\n\nIn which zone?", At: ago(time.Hour)},
		{ID: "e_role", Ticket: "PB-1", By: "lead", Addressee: "role:implementer", Body: strings.Repeat("Who has room? ", 900), At: ago(20 * day)},
		{ID: "e_last_year", Ticket: "PB-2", By: "lead", Addressee: "impl-1", Body: "Still needed?", At: ago(370 * day)},
	}, now.UnixMilli())
	var got []string
	for _, r := range part(rows, CallOwed).Rows {
		if b, err := canon.Marshal(r); err != nil || len(b) > RowBudget {
			t.Errorf("%s's row is %d bytes, %v; want at most %d", r.Entry, len(b), err, RowBudget)
		}
		got = append(got, r.Entry+" | "+strings.Join(strings.Fields(r.Text), " ")+" | "+r.Why)
	}
	want := []string{"e_last_year | lead, 18 Dec 2025: Still needed? | answer",
		"e_role | lead, 3 Dec: Who has room? Who has room? Who has room? Who ha… | answer, role implementer",
		"e_today | lead, 08:00: In which zone? > The export runs at six. | answer",
		"e_people_old | pat, 18 Nov 2025: Who signs off? | answer, for people"}
	if !slices.Equal(got, want) {
		t.Errorf("the rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestFitAnswerWith (BAT-53; guard digest_fit): how a question is answered
// goes only when the digest's floor is over its bytes with it.
func TestFitAnswerWith(t *testing.T) {
	d := &api.Digest{AnswerWith: AnswerWith, Flow: strings.Repeat("f", 5000), Owed: part(questionRows([]needs.Question{
		{ID: "e_1", Ticket: "PA-1", By: "lead", Body: "Still needed?"}, {ID: "e_2", Ticket: "PA-1", By: "lead", Body: "In which zone?"}}, 0), CallOwed)}
	b, err := canon.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	size := len(b)
	for _, c := range []struct {
		budget, rows int
		answer       string
	}{{size + 10, 2, AnswerWith}, {size - 10, 1, AnswerWith}, {size - 150, 1, ""}} {
		cut := *d
		cut.Owed.Rows = slices.Clone(d.Owed.Rows)
		if err := fit(&cut, c.budget); err != nil {
			t.Fatal(err)
		}
		if len(cut.Owed.Rows) != c.rows || cut.AnswerWith != c.answer {
			t.Errorf("in %d bytes: %d questions, answered with %q; want %d and %q", c.budget, len(cut.Owed.Rows), cut.AnswerWith, c.rows, c.answer)
		}
	}
	if identity.DigestBudget != 6144 {
		t.Errorf("the digest's budget is %d bytes, want 6144", identity.DigestBudget)
	}
}
