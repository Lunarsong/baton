package cli

import (
	"testing"

	"baton/internal/api"
)

// TestCorrectedWords (BAT-316): baton needs says that a correction corrects,
// and what it was to the reader; a correction that only mentions them says
// so. So does a correction taken back.
func TestCorrectedWords(t *testing.T) {
	for _, c := range []struct{ source, corrects, want string }{
		{api.CheckReplied, "", "lead replied to you: Not Tuesday."},
		{api.CheckReplied, api.EntryNote, "lead corrected a reply to you: Not Tuesday."},
		{api.CheckReplied, api.EntryAnswer, "lead corrected an answer to you: Not Tuesday."},
		{api.CheckMention, api.EntryNote, "lead corrected a note that mentions you: Not Tuesday."},
		{api.CheckMention, api.EntryAnswer, "lead corrected an answer that mentions you: Not Tuesday."},
		{api.CheckMention, "", "lead mentioned you in a correction: Not Tuesday."},
	} {
		if got := checkWords(api.CheckRow{Source: c.source, Corrects: c.corrects, EntryType: api.EntryCorrection, Actor: "lead", What: "Not Tuesday."}); got != c.want {
			t.Errorf("%s, corrects %q: %q; want %q", c.source, c.corrects, got, c.want)
		}
	}
	back := api.CheckRow{Source: api.CheckReplied, Corrects: api.EntryNote, TakenBack: true, Actor: "lead", What: "Tuesday."}
	if got, want := checkWords(back), "lead took back a correction of a reply to you, so this holds again: Tuesday."; got != want {
		t.Errorf("taken back: %q; want %q", got, want)
	}
	// A question in Answer says when it was corrected, or that that was
	// taken back (BAT-325); one the reader answered is FYI.
	at := int64(1791536580000)
	for want, r := range map[string]api.OwedRow{
		"lead asks: Thursday?":                             {},
		"lead asks (corrected 9 Oct 09:03 UTC): Thursday?": {Corrected: at},
		"lead asks (a correction was taken back 9 Oct 09:03 UTC, so this holds again): Thursday?": {Corrected: at - 60_000, TakenBack: at},
	} {
		if r.Kind, r.By, r.What = "question", "lead", "Thursday?"; owedWords(r) != want {
			t.Errorf("%q; want %q", owedWords(r), want)
		}
	}
	if got := checkWords(api.CheckRow{Source: api.CheckReplied, Corrects: api.EntryQuestion, Actor: "lead", What: "Thursday?"}); got != "lead corrected a question you answered: Thursday?" {
		t.Errorf("a question the reader answered: %q", got)
	}
}
