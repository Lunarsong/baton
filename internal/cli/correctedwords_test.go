package cli

import (
	"testing"

	"baton/internal/api"
)

// TestCorrectedWords (BAT-316): baton needs says that a correction corrects,
// and what it was to the reader; a correction that only mentions them says
// so.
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
}
