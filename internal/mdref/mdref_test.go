package mdref

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// corpus is testdata/corpus.json: each text and the ids its references
// name, in order.
type corpus struct {
	Cases []struct {
		Name     string   `json:"name"`
		Markdown string   `json:"markdown"`
		Refs     []string `json:"refs"`
	} `json:"cases"`
}

func readCorpus(t *testing.T) corpus {
	t.Helper()
	b, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var c corpus
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Cases) < 40 {
		t.Fatalf("the corpus holds %d cases", len(c.Cases))
	}
	return c
}

// TestAttachmentRefParity (guards ref_parser, ref_parity): goldmark, set as
// the web's markdown-it is set, finds exactly the references the corpus
// lists for each text, in order; the web's parity test reads the same
// corpus through markdown-it. Each reference's offsets name its
// destination as written.
func TestAttachmentRefParity(t *testing.T) {
	for _, c := range readCorpus(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			refs := Refs(c.Markdown)
			var got []string
			for _, r := range refs {
				got = append(got, r.ID)
				if r.Start < 0 || r.End <= r.Start || r.End > len(c.Markdown) {
					t.Errorf("%s: offsets %d to %d", r.ID, r.Start, r.End)
					continue
				}
				dest := c.Markdown[r.Start:r.End]
				if string(destination([]byte(dest))) != Scheme+r.ID {
					t.Errorf("%s: offsets name %q", r.ID, dest)
				}
			}
			if !slices.Equal(got, c.Refs) {
				t.Errorf("refs %q, want %q in\n%s", got, c.Refs, c.Markdown)
			}
		})
	}
}

func TestIDs(t *testing.T) {
	const a, b = "at_01JBAAAAAAAAAAAAAAAAAAAAAA", "at_01JBBBBBBBBBBBBBBBBBBBBBBB"
	got := IDs("![1](attachment:" + a + ") ![2](attachment:" + b + ") ![3](attachment:" + a + ")")
	if !slices.Equal(got, []string{a, b}) {
		t.Errorf("IDs = %q", got)
	}
	if got := Refs("no references here"); got != nil {
		t.Errorf("Refs of plain text = %v", got)
	}
	for dest, want := range map[string]bool{"attachment:" + a: true, "attachment:" + a + "x": false, a: false, "attachment:at_": false} {
		if _, ok := ID(dest); ok != want {
			t.Errorf("ID(%q) = %v", dest, ok)
		}
	}
}

// FuzzRefs: any text parses without a panic, and every reference's offsets
// fall inside it.
func FuzzRefs(f *testing.F) {
	f.Add("![x](attachment:at_01JBAAAAAAAAAAAAAAAAAAAAAA)")
	f.Add("![x][r]\n\n[r]: <attachment:at_01JBAAAAAAAAAAAAAAAAAAAAAA>")
	f.Add("[![x](attachment:at_01JBAAAAAAAAAAAAAAAAAAAAAA)](https://example.org)")
	f.Fuzz(func(t *testing.T, s string) {
		for _, r := range Refs(s) {
			if r.Start != -1 && (r.Start < 0 || r.End < r.Start || r.End > len(s)) {
				t.Fatalf("offsets %d to %d in %d bytes", r.Start, r.End, len(s))
			}
		}
	})
}

// TestCode: a code span's text and a fenced or indented code block are
// code, as markdown-it reads them; a list item's paragraph indented four
// spaces and a mark before a code span are not.
func TestCode(t *testing.T) {
	in := func(v, part string) bool {
		at := strings.Index(v, part)
		for _, r := range Code(v) {
			if r[0] <= at && at < r[1] {
				return true
			}
		}
		return false
	}
	for _, c := range []struct {
		v, part string
		code    bool
	}{
		{"Run `[C:\\x](host:win-1)` now.", "[C:", true},
		{"Run ``a [C:\\x](host:win-1) b`` now.", "[C:", true},
		{"Run\n\n```\n[C:\\x](host:win-1)\n```\n", "[C:", true},
		{"> ~~~ps1\n> [C:\\x](host:win-1)\n> ~~~\n", "[C:", true},
		{"Run\n\n    [C:\\x](host:win-1)\n", "[C:", true},
		{"- item\n\n  ```\n  [C:\\x](host:win-1)\n  ```\n", "[C:", true},
		{"Run [C:\\x](host:win-1) and `code`.", "[C:", false},
		{"[a `b](host:win-1)` c", "[a", false},
		{"1.  item\n\n    [C:\\x](host:win-1)\n", "[C:", false},
		{"Run [C:\\x](host:win-1).", "[C:", false},
	} {
		if got := in(c.v, c.part); got != c.code {
			t.Errorf("%q: %s is code %v, want %v (ranges %v)", c.v, c.part, got, c.code, Code(c.v))
		}
	}
}

// TestLocalPath (R340): a picture doc.import reads is a relative path
// inside the text's folder, however it is written; an escape, an absolute
// path, a backslash (a separator on Windows) or an address is none.
func TestLocalPath(t *testing.T) {
	for _, c := range []struct{ dest, want string }{
		{"images/flow.png", "images/flow.png"},
		{"./images/flow.png?w=1#top", "images/flow.png"},
		{"images/../flow.png", "flow.png"},
		{"images/flow%20chart.png", "images/flow chart.png"},
		{"../flow.png", "../flow.png"},
		{"images/../../flow.png", "../flow.png"},
		{"%2e%2e/flow.png", "../flow.png"},
		{"..%2fflow.png", "../flow.png"},
		{"../../images/./flow.png", "../../images/flow.png"},
		{"../..", ""},
		{"images/../..", ""},
		{"./", ""},
		{"/etc/passwd", ""},
		{"%2fetc/passwd", ""},
		{`\\host\share\flow.png`, ""},
		{`images\..\..\flow.png`, ""},
		{"images%5c..%5c..%5cflow.png", ""},
		{"C%3a/flow.png", ""},
		{"https://example.invalid/flow.png", ""},
		{"attachment:at_0123456789", ""},
		{"#top", ""},
		{"..", ""},
		{"", ""},
	} {
		got, ok := LocalPath(c.dest)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("LocalPath(%q) = %q, %v; want %q", c.dest, got, ok, c.want)
		}
	}
}
