package problem_test

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/problem"
)

// TestReferenceHasEveryCode (BAT-85): section B of the API reference has a
// row for every registered code, at the code's status, and no row for a
// code that is not registered. Codes that share a status and a fix share a
// row; a code named only in another row's words has none.
func TestReferenceHasEveryCode(t *testing.T) {
	b, err := os.ReadFile("../../docs/phase-1/api-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "\n## B. Error codes\n")
	if !ok {
		t.Fatal("the API reference has no section B")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	code := regexp.MustCompile("`([a-z_]+)`")
	rows := map[string][]int{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			continue
		}
		status, err := strconv.Atoi(strings.TrimSpace(cells[1]))
		if err != nil {
			continue
		}
		for _, m := range code.FindAllStringSubmatch(cells[2], -1) {
			rows[m[1]] = append(rows[m[1]], status)
		}
	}
	for _, c := range problem.Codes() {
		info, _ := problem.Lookup(c)
		if len(rows[c]) == 0 {
			t.Errorf("section B has no row for %s (%d)", c, info.Status)
		} else if !slices.Contains(rows[c], info.Status) {
			t.Errorf("section B gives %s status %v; the registry sends %d", c, rows[c], info.Status)
		}
	}
	for c := range rows {
		if !problem.Known(c) {
			t.Errorf("section B has a row for %s, which is no registered code", c)
		}
	}
}
