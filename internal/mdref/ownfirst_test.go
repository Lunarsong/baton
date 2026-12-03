package mdref

import (
	"encoding/json"
	"os"
	"testing"
)

// TestOwnWordsFirst (R288): each question of testdata/ownfirst.json comes
// back with its own words first, as its case says; the web's
// ownWordsFirst.test.ts reads the same corpus through ownWordsFirst.
func TestOwnWordsFirst(t *testing.T) {
	b, err := os.ReadFile("testdata/ownfirst.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Cases []struct {
			Name     string `json:"name"`
			Markdown string `json:"markdown"`
			Want     string `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Cases) < 20 {
		t.Fatalf("the corpus holds %d cases", len(c.Cases))
	}
	for _, k := range c.Cases {
		if got := OwnWordsFirst(k.Markdown); got != k.Want {
			t.Errorf("%s:\n got %q\nwant %q", k.Name, got, k.Want)
		}
	}
}
