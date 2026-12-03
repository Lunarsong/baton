package api_test

import (
	"os"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestA10NamesEveryEvent: the API reference's section A10 names every
// event type an operation declares, the system operations' included.
func TestA10NamesEveryEvent(t *testing.T) {
	b, err := os.ReadFile("../../docs/phase-1/api-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	start := strings.Index(text, "### A10. Event types")
	if start < 0 {
		t.Fatal("the API reference has no section A10")
	}
	a10 := text[start:]
	if end := strings.Index(a10[1:], "\n### "); end >= 0 {
		a10 = a10[:end+1]
	}
	seen := map[string]bool{}
	for _, s := range api.Specs() {
		for _, e := range s.Events {
			if !seen[e] && !strings.Contains(a10, "`"+e+"`") {
				t.Errorf("A10 does not name %s, which %s records", e, s.Name)
			}
			seen[e] = true
		}
	}
}
