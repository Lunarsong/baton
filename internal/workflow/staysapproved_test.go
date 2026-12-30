package workflow

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestStaysApproved: in which states a ticket was approved and is not
// closed. The page judges the same cases with a rule of its own
// (web/src/lib/notMoved.test.ts reads the file), so a rule changed on one
// side alone fails the other's test.
func TestStaysApproved(t *testing.T) {
	raw, err := os.ReadFile("testdata/stays_approved.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string   `json:"name"`
		Stays []string `json:"stays"`
		Workflow
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		cfg, got := &Config{Workflow: c.Workflow}, []string{}
		for _, s := range c.States {
			if cfg.StaysApproved(s.Name) {
				got = append(got, s.Name)
			}
		}
		if !slices.Equal(got, c.Stays) {
			t.Errorf("%s: %v stay approved; want %v", c.Name, got, c.Stays)
		}
	}
}
