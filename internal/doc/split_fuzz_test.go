package doc

import (
	"fmt"
	"strings"
	"testing"
)

// FuzzSplitDiff: for any two texts Split accepts, the second split from the
// first, the sections tile the text from the first heading, ids are unique
// and a new one is above every id before, and Diff and Names answer
// without a violation; a text diffed with itself has no change.
func FuzzSplitDiff(f *testing.F) {
	var long strings.Builder
	for i := 0; i < 64; i++ {
		fmt.Fprintf(&long, "## Section %02d of the design, with a heading near sixty bytes\nText PA-%d.\n", i, i+1)
	}
	for _, s := range [][2]string{
		{"# A\n```\n# not a heading\n```\n## B\n", "# A\n~~~\n## B\n~~~\n## C\n"},
		{"# A\nSetext\n======\n## B\n", "Setext\n======\n# A\n"},
		{"# A\n<pre>\n# in html\n</pre>\n", "# A\n<!--\n# in a comment\n-->\n## B\n"},
		{"# A\n    # indented code\n## B\n", "# A\n```\nunclosed\n## B\n"},
		{"# A #\r\n## B\r\n", "# #\n##   B   ##\n####### seven\n"},
		{long.String(), strings.Replace(long.String(), "Section 10", "Renamed", 1)},
		{"# A\n`PA-1` `doc.save` `a/b.go` `open`\n", "# A\nPA-D7 and PA-2\n## B\n`x` ``y``\n"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		as, v := Split(a, nil, "")
		if v != nil {
			return
		}
		bs, v := Split(b, as, a)
		if v != nil {
			return
		}
		for _, c := range []struct {
			text string
			s    []Section
		}{{a, as}, {b, bs}} {
			seen := map[string]bool{}
			for i, x := range c.s {
				if seen[x.ID] || (i > 0 && x.Start != c.s[i-1].End) || (i == len(c.s)-1 && x.End != len(c.text)) {
					t.Fatalf("sections %+v do not tile %q with unique ids", c.s, c.text)
				}
				seen[x.ID] = true
			}
		}
		for _, x := range bs {
			if !containsID(as, x.ID) && maxID([]Section{x}) <= maxID(as) {
				t.Fatalf("new section %s takes an id at or below %d", x.ID, maxID(as))
			}
		}
		if _, v := Diff(a, b, as, bs); v != nil {
			t.Fatalf("Diff: %v", v)
		}
		if ch, v := Diff(a, a, as, as); v != nil || len(ch) != 0 {
			t.Fatalf("Diff of a text with itself: %v %v", ch, v)
		}
		if _, v := Names(b, bs); v != nil {
			t.Fatalf("Names: %v", v)
		}
	})
}
