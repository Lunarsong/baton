package namescan

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// historyNote matches a note on what came before: a look, a word or a name
// that is not Baton's any longer, or a change, which R114a rules out of
// everything that describes Baton. User text that says something was old,
// such as a demo's correction, and the product's own words for a change,
// such as a decision whose kind is changed, do not match. It is built in
// parts, so this file holds no match of its own.
var historyNote = regexp.MustCompile(`(?i)` + strings.Join([]string{
	// A look, a word or a part of a page called old, with at most one word
	// between.
	`\bthe ` + `old(\s+[\w-]+)?\s+(look|words?|wording|name|content|label|crumb|title|summary|layout|block|button|shape|order)\b`,
	`\b` + `old` + ` look\b`,
	`\bits ` + `old` + ` name\b`,
	// A citation, then a colon and a clause in the past tense.
	`\((round \d+, )?R\d+(-\d+)?[a-z]?(\([a-z]\))?: [^)]*\b(` + `was|were)\b`,
	// A name given after it, this or that, quoted or capitalised.
	`\b(it|this|that) ` + `was (named|called) (["\x60'\x{201C}]|(?-i:\p{Lu}))`,
	// A ruling said to have made a change.
	`\bR\d+[a-z]?(\([a-z]\))? ` + `made it\b`,
	// R114a's own list, and a ruling, a round or the owner's report as the
	// point things changed.
	`\bform` + `erly\b`,
	`\brenamed` + ` from\b`,
	`\b(was|were|been) ` + `changed to\b`,
	`\bwas\b[^.;:()"]{1,60}, ` + `now\b`,
	`\b(since|before) (ruling\b|R\d|round \d|the owner's ` + `report)`,
	// A count given for the time before, in brackets.
	`\b(\d+|two|three|four|five|six|seven|eight|nine|ten) ` + `before[);]`,
}, "|"))

// commentLead is a line's indent and comment marker, which a comment
// carried on to the next line repeats before its words.
var commentLead = regexp.MustCompile(`^\s*(//|#|--|<!--|/?\*+|\{/\*)?\s*`)

// noteLines lists the lines of text, numbered from 1, that hold a note: a
// line that matches historyNote, or one that matches when joined to the
// next line without its comment marker, as a note carried on to the next
// comment line reads.
func noteLines(text string) []int {
	lines := strings.Split(text, "\n")
	alone := make([]bool, len(lines))
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
		alone[i] = historyNote.MatchString(lines[i])
	}
	var found []int
	for i, l := range lines {
		if alone[i] || i+1 < len(lines) && !alone[i+1] &&
			historyNote.MatchString(strings.TrimRight(l, " \t")+" "+commentLead.ReplaceAllString(lines[i+1], "")) {
			found = append(found, i+1)
		}
	}
	return found
}

// historyNotes lists each line of the files in the tree scan's scope, read
// from root, that holds a note (noteLines), as path:line.
func historyNotes(root string, files []string) ([]string, int, error) {
	var found []string
	read := 0
	for _, rel := range files {
		if !InScope(rel) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue // deleted in the work tree, not yet in git
			}
			return nil, read, err
		}
		if bytes.IndexByte(b, 0) >= 0 {
			continue // not text
		}
		read++
		for _, n := range noteLines(string(b)) {
			found = append(found, fmt.Sprintf("%s:%d", rel, n))
		}
	}
	return found, read, nil
}

// TestNoHistoryNotes (R114a): no file in the tree scan's scope, this one
// included, notes what came before. A comment or a test cites the rule it
// follows ("round 1, R1-19") and says what is true.
func TestNoHistoryNotes(t *testing.T) {
	root, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := TreeFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	found, read, err := historyNotes(root, files)
	if err != nil {
		t.Fatal(err)
	}
	if read < 100 {
		t.Fatalf("only %d files read", read)
	}
	if len(found) > 0 {
		t.Errorf("%d lines note what came before (R114a): say what is true, citing the rule:\n%s", len(found), strings.Join(found, "\n"))
	}
}

// TestHistoryNoteSeeded: the matcher finds each seeded note, in any case,
// and passes over plain uses of its words: user text, a product's words
// for a change, and present-tense descriptions. Each line is built in
// parts, after "(round 1, " where it holds a citation.
func TestHistoryNoteSeeded(t *testing.T) {
	for line, want := range map[string]bool{
		// Notes, among them each line R114a's review found in the tree.
		"// (round 1, " + "R1-07: the bar's Sign out was the " + "old" + " look)":                                                            true,
		"// \"Swimlanes\" was THE " + "OLD" + " name":                                                                                        true,
		"// the " + "old words said only what an admin does":                                                                                 true,
		"    // board still in view above it (round 1, " + "R1-12: this assertion was about":                                                 true,
		"    // the " + "old full-screen look); a tap moves the card, and the counts follow.":                                                true,
		"  // Correct is in the entry's \"…\" menu (round 1, " + "R1-17: it was a button of its own).":                                       true,
		"  // What was asked for and is not granted is named in the bar (round 1, " + "R1-44: the " + "old summary left decide out unsaid).": true,
		"  // No empty state, in any words (R107 " + "made it \"Nothing to decide.\"): nothing is known to wait or not.":                     true,
		"  // Decide's first tab is Answer (round 1, " + "R1-23: it " + "was named Decide).":                                                 true,
		"  // One mark between the letter and the label (round 1, " + "R1-71: it was \"A: Discount first\").":                                true,
		"// Answer's tab (it " + "was named Decide)":                                                                                         true,
		"    // summary, where C4's 19 lines of the " + "old full-width block (3 decisions":                                                  true,
		"// owner's report F3; three " + "before), so it is cut.":                                                                            true,
		"  // report F3 (24 " + "before), then one line.":                                                                                    true,
		"  // one too since the owner's " + "report F3.":                                                                                     true,
		"// before " + "ruling R82c, is 403 grant_exceeded, the scopes limit saying":                                                         true,
		"// naming propose before " + "R82c.":                                                                                                true,
		"\t\t\t// The " + "old order, for the guard case: Prepare under the lock.":                                                           true,
		"// guard grouped_refusal off, it is the " + "old shape: one violation per key,":                                                     true,
		"// it was Decide, " + "now Answer":                                                                                                  true,
		"// renamed" + " from Decide":                                                                                                        true,
		"// the kind was " + "changed to scope":                                                                                              true,
		"// Answer, form" + "erly Decide":                                                                                                    true,
		// Not notes.
		"// the j key moves to the older entry":                                                   false,
		"// a stale reader holds the old version":                                                 false,
		"// threshold oldest first":                                                               false,
		"// events still name the old handle and host label, and the chain verifies.":             false,
		"// reclassifying an answered decision leaves the old answer in force":                    false,
		"Correction 3: that was the " + "old index.":                                              false,
		"Correction from worker 3: that was the " + "old basket.":                                 false,
		"Kind changed to scope: coord-1 may not answer scope.":                                    false,
		"r.reclassified_to && `kind changed to ${r.reclassified_to}`":                             false,
		"// the answer came from whom the question is addressed to, or open when it was a reply.": false,
		"// wait returns once the writer has written again since it was called.":                  false,
		"The address was named in a forwarding header by this local peer":                         false,
		"// hash-chained to the one before)":                                                      false,
		"fail \"the server exited before it was ready\"":                                          false,
		"t.Fatalf(\"config version %d, was %d\", now, v)":                                         false,
		"  // What was asked for and is not granted, named in the bar (round 1, " + "R1-44).":     false,
	} {
		if got := historyNote.MatchString(line); got != want {
			t.Errorf("%q: matched %v, want %v", line, got, want)
		}
	}
}

// TestHistoryNoteAcrossLines: a note carried from one comment line to the
// next is found at its first line, once, and so is a note on a line of
// its own; plain lines, joined or not, are not. Each note is built in
// parts.
func TestHistoryNoteAcrossLines(t *testing.T) {
	text := "x := 1\n" +
		"\t\t\t// Never through a grant, even one stored naming propose " + "before\n" +
		"\t\t\t// ruling " + "R82c (ruling 9).\n" +
		"y := 2\n" +
		"// \"Swimlanes\" was the " + "old name\n" +
		"# a stale reader holds\n" +
		"# the old version, never written again.\r\n" +
		" * the j key moves to the\n" +
		" * older entry\n"
	if got := fmt.Sprint(noteLines(text)); got != "[2 5]" {
		t.Errorf("notes on lines %s, want [2 5]", got)
	}
}
