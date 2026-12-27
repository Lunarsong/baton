package core_test

import (
	"testing"

	"baton/internal/core"
)

// TestArticle: a refusal's "a" or "an" before the server's own words.
func TestArticle(t *testing.T) {
	for word, want := range map[string]string{"evidence": "an evidence", "open": "an open", "agent session token": "an agent session token", "enrolment code": "an enrolment code", "note": "a note", "human CLI session token": "a human CLI session token", "question": "a question"} {
		if got := core.Article(word); got != want {
			t.Errorf("Article(%q) = %q, want %q", word, got, want)
		}
		if got, want := core.CapitalArticle(word), "A"+want[1:]; got != want {
			t.Errorf("CapitalArticle(%q) = %q, want %q", word, got, want)
		}
	}
}
