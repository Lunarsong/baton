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

// TestQuestionRows (BAT-53): the agent's own questions and those it may
// answer for people are apart, each oldest first across its workspaces; a
// row says who asked, when, as short as says it, and the first words, its
// own words before a quote, within a row's bytes. The two parts show at
// most PartRows questions together, its own first, and people's keeps its
// count and its call when none is left to show; with none there is no part.
func TestQuestionRows(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	const day = 24 * time.Hour
	mine, people := questionRows([]needs.Question{
		{ID: "e_people", Ticket: "PA-3", By: "pat", Addressee: "any_human", Body: "Who pays?", At: ago(2 * time.Hour), ForPeople: true},
		{ID: "e_people_old", Ticket: "PA-1", By: "pat", Addressee: "any_human", Body: "Who signs off?", At: ago(400 * day), ForPeople: true},
		{ID: "e_today", Ticket: "PA-2", By: "lead", Addressee: "impl-1", Body: "> The export runs at six.\n\nIn which zone?", Read: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z", At: ago(time.Hour)},
		{ID: "e_role", Ticket: "PB-1", By: "lead", Addressee: "role:implementer", Body: strings.Repeat("Who has room? ", 900), At: ago(20 * day)},
		{ID: "e_last_year", Ticket: "PB-2", By: "lead", Addressee: "impl-1", Body: "Still needed?", Read: "e_last_year", At: ago(370 * day)},
	}, now.UnixMilli())
	// The answer names the correction whose words the row has (BAT-326).
	for _, r := range mine {
		if want := map[string]string{"e_today": "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"}[r.Entry]; r.Correction != want {
			t.Errorf("%s's correction is %q, want %q", r.Entry, r.Correction, want)
		}
	}
	check := func(name string, p api.DigestPart, want ...string) {
		t.Helper()
		var got []string
		for _, r := range p.Rows {
			bare := r
			bare.Correction = "" // beside the budget
			if b, err := canon.Marshal(bare); err != nil || len(b) > RowBudget {
				t.Errorf("%s's row is %d bytes, %v; want at most %d", r.Entry, len(b), err, RowBudget)
			}
			got = append(got, r.Entry+" | "+strings.Join(strings.Fields(r.Text), " ")+" | "+r.Why)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n%s\nwant:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	check("its own", part(mine, CallOwed), "e_last_year | lead, 18 Dec 2025: Still needed? | answer",
		"e_role | lead, 3 Dec: Who has room? Who has room? Who has room? Who ha… | answer, role implementer",
		"e_today | lead, 08:00: In which zone? > The export runs at six. | answer")
	check("for people", *peoplePart(people, len(mine)), "e_people_old | pat, 18 Nov 2025: Who signs off? | answer", "e_people | pat, 07:00: Who pays? | answer")
	check("for people, beside four of its own", *peoplePart(people, 4), "e_people_old | pat, 18 Nov 2025: Who signs off? | answer")
	if p := peoplePart(people, 6); p.Rows == nil || len(p.Rows) != 0 || p.Count != 2 || p.Call != CallForPeople {
		t.Errorf("for people, beside six of its own: %+v; want no row, 2 counted and %q", p, CallForPeople)
	}
	if p := peoplePart(nil, 0); p != nil {
		t.Errorf("with no question for people the part is %+v, want none", p)
	}
}

// TestFitAnswerWith (BAT-53; guard digest_fit): over its bytes the digest
// cuts the questions for people before the agent's own, each part to its
// first; then goes the last one for people, its count and call kept, and
// only then how a question is answered. The agent's own first question
// stays.
func TestFitAnswerWith(t *testing.T) {
	q := func(id string, people bool) needs.Question {
		return needs.Question{ID: id, Ticket: "PA-1", By: "lead", Body: "Still needed?", ForPeople: people}
	}
	mine, people := questionRows([]needs.Question{q("e_1", false), q("e_2", false), q("e_3", true), q("e_4", true)}, 0)
	d := &api.Digest{AnswerWith: AnswerWith, Flow: strings.Repeat("f", 5000), Owed: part(mine, CallOwed), ForPeople: peoplePart(people, len(mine)), UsedBytes: 5000}
	b, err := canon.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	size := len(b)
	one, err := canon.Marshal(mine[0])
	if err != nil {
		t.Fatal(err)
	}
	row := len(one) + len(",")
	for _, c := range []struct {
		budget, own, people int
		answer              string
	}{{size, 2, 2, AnswerWith}, {size - 1, 2, 1, AnswerWith}, {size - row - 1, 1, 1, AnswerWith}, {size - 2*row - 1, 1, 0, AnswerWith},
		{size - 3*row - 1, 1, 0, ""}} {
		cut, part := *d, *d.ForPeople
		cut.Owed.Rows, part.Rows = slices.Clone(d.Owed.Rows), slices.Clone(d.ForPeople.Rows)
		cut.ForPeople = &part
		if err := fit(&cut, c.budget); err != nil {
			t.Fatal(err)
		}
		if len(cut.Owed.Rows) != c.own || len(part.Rows) != c.people || part.Count != 2 || part.Call != CallForPeople || cut.AnswerWith != c.answer {
			t.Errorf("in %d bytes: %d questions of its own and %d of %d for people, answered with %q; want %d, %d of 2 and %q", c.budget, len(cut.Owed.Rows),
				len(part.Rows), part.Count, cut.AnswerWith, c.own, c.people, c.answer)
		}
	}
	if identity.DigestBudget != 6144 {
		t.Errorf("the digest's budget is %d bytes, want 6144", identity.DigestBudget)
	}
}
