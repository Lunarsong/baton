package mdref

import (
	"encoding/json"
	"os"
	"testing"
)

// AskCase is one text of testdata/asks.json (R297).
type askCase struct {
	Name, Markdown, Author string
	People                 []string
	TicketPerson           string            `json:"ticket_person"`
	OpenBy                 map[string]string `json:"open_by"`
	Want                   []struct{ Addressee, Kind, Target, Sentence string }
}

// TestAsks (R297): Asks finds exactly the asks testdata/asks.json lists
// for each text an agent writes: to a person of the workspace by
// @handle, or by "you" on a person's ticket; a decision for choices, a
// decision with a default for "unless you say otherwise", an answer to
// that person's open question. A rhetorical question, code, a fence, a
// quote, a web address and a question to an agent hold none. Where a row
// gives the sentence, the ask carries it as written (R311).
func TestAsks(t *testing.T) {
	raw, err := os.ReadFile("testdata/asks.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Cases []askCase }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 15 {
		t.Fatalf("asks.json holds %d cases", len(file.Cases))
	}
	for _, c := range file.Cases {
		if c.Author == "person" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			people := map[string]bool{}
			for _, p := range c.People {
				people[p] = true
			}
			got := Asks(c.Markdown, AskContext{People: people, TicketPerson: c.TicketPerson, OpenBy: c.OpenBy})
			if len(got) != len(c.Want) {
				t.Fatalf("Asks(%q) = %+v; want %+v", c.Markdown, got, c.Want)
			}
			for i, w := range c.Want {
				if got[i].Addressee != w.Addressee || got[i].Kind != w.Kind || got[i].Target != w.Target || got[i].Sentence == "" ||
					(w.Sentence != "" && got[i].Sentence != w.Sentence) {
					t.Fatalf("Asks(%q)[%d] = %+v; want %+v", c.Markdown, i, got[i], w)
				}
			}
		})
	}
}
