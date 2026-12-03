package mdref

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestMentionParity (BAT-67; R417): Mentions finds exactly the handles
// testdata/mentions.json lists for each text, in lower case whatever the
// capitals typed, each once, in order: in the text, but never in code, a
// link or an address, never touching a letter, a digit, "_", "." or "/"
// before the "@", and never a handle that runs on past 40 characters or
// into another "@". Guard mention_prose.
func TestMentionParity(t *testing.T) {
	raw, err := os.ReadFile("testdata/mentions.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			Name, Markdown string
			Mentions       []string
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := Mentions(c.Markdown); !slices.Equal(got, c.Mentions) && len(got)+len(c.Mentions) > 0 {
				t.Fatalf("Mentions(%q) = %q; want %q", c.Markdown, got, c.Mentions)
			}
		})
	}
}

// TestPlainMentions (R390): a plain text, as a document comment is, names
// a handle between backticks or brackets too, but never an address.
func TestPlainMentions(t *testing.T) {
	if got := PlainMentions("Run `@impl-2 wait`, then [@pat](x); mail lead@example.com"); !slices.Equal(got, []string{"impl-2", "pat"}) {
		t.Fatalf("PlainMentions = %q; want impl-2 and pat", got)
	}
}
