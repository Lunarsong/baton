package mdref

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"baton/internal/api"
)

// TestBareParity (R223.2): Bare finds exactly the ids testdata/bare.json
// lists for each text, each once, in order: in the text, but never in an
// image, a link, an address found in prose or code, and never touching a
// letter, a digit or an underscore. The web's parity test reads the same
// corpus through markdown-it.
func TestBareParity(t *testing.T) {
	b, err := os.ReadFile("testdata/bare.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Cases []struct {
			Name     string   `json:"name"`
			Markdown string   `json:"markdown"`
			Bare     []string `json:"bare"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Cases) < 20 {
		t.Fatalf("the corpus holds %d cases", len(c.Cases))
	}
	for _, x := range c.Cases {
		t.Run(x.Name, func(t *testing.T) {
			if got := Bare(x.Markdown); !slices.Equal(got, x.Bare) {
				t.Errorf("bare %q, want %q in\n%s", got, x.Bare, x.Markdown)
			}
		})
	}
}

// TestBarePlain: plain text, a decision's option, is read as it is: an id
// in backticks or after a link's words is bare there.
func TestBarePlain(t *testing.T) {
	const a, b = "at_01JBAAAAAAAAAAAAAAAAAAAAAA", "at_01JBBBBBBBBBBBBBBBBBBBBBBB"
	got := BarePlain("`" + a + "` then [x](" + b + ") then " + a + " and x" + b)
	if !slices.Equal(got, []string{a, b}) {
		t.Errorf("BarePlain: %q", got)
	}
	if BarePlain("no ids here") != nil {
		t.Error("BarePlain found an id in plain words")
	}
}

// TestCiteIsOneReference: the line api.AttachmentCite writes is exactly one
// reference to the id, whatever its words hold, and names no id bare.
func TestCiteIsOneReference(t *testing.T) {
	const id = "at_01JBAAAAAAAAAAAAAAAAAAAAAA"
	for _, words := range []string{"checkout-after.png", "", "a ] closes [ and ( opens", `ends \`, "two\nlines\tand  spaces",
		"`code ]` and *stars*", "![nested](attachment:at_01JBBBBBBBBBBBBBBBBBBBBBBB)", "<b>html</b> &amp;"} {
		line := api.AttachmentCite(words, id)
		if got := IDs(line); !slices.Equal(got, []string{id}) {
			t.Errorf("%q: the line %q references %q", words, line, got)
		}
		if got := Bare(line); got != nil {
			t.Errorf("%q: the line %q names %q bare", words, line, got)
		}
	}
}
