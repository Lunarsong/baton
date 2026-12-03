package doc

import (
	"strings"
	"testing"
)

func ids(s []Section) []string {
	out := make([]string, len(s))
	for i, x := range s {
		out[i] = x.ID
	}
	return out
}

func mustSplit(t *testing.T, text string, prev []Section, prevText string) []Section {
	t.Helper()
	s, v := Split(text, prev, prevText)
	if len(v) > 0 {
		t.Fatalf("Split refused %q: %v", text, v)
	}
	return s
}

// TestSectionIdsKept (design-docs plan, appendix A6; P2's A): a section's
// hidden id survives a rename and a move, a split keeps it on the first
// part, and a new section never takes an id an earlier one held.
func TestSectionIdsKept(t *testing.T) {
	t1 := "# Intro\nWhy.\n\n## Goals\nFast.\n\n## Risks\nNone.\n"
	v1 := mustSplit(t, t1, nil, "")
	if got := strings.Join(ids(v1), " "); got != "h1 h2 h3" {
		t.Fatalf("version 1's ids are %q, want h1 h2 h3", got)
	}
	cases := []struct{ name, text, want string }{
		{"a rename", "# Intro\nWhy.\n\n## Aims\nFast.\n\n## Risks\nNone.\n", "h1 h2 h3"},
		{"a delete and an add", "# Intro\nWhy.\n\n## Costs\nLow.\n\n## Risks\nNone.\n", "h1 h4 h3"},
		{"a move", "## Risks\nNone.\n\n# Intro\nWhy.\n\n## Goals\nFast.\n", "h3 h1 h2"},
		{"a split", "# Intro\nWhy.\n\n## Goals\nFast.\n\n## Goals, later\nCheap.\n\n## Risks\nNone.\n", "h1 h2 h4 h3"},
		{"a heading in code", "# Intro\n```\n# not a heading\n```\n\n## Goals\nFast.\n\n## Risks\nNone.\n", "h1 h2 h3"},
	}
	for _, c := range cases {
		if got := strings.Join(ids(mustSplit(t, c.text, v1, t1)), " "); got != c.want {
			t.Errorf("%s: ids %q, want %q", c.name, got, c.want)
		}
	}
	// h3 removed, then a section added: with every id used so far (h3),
	// it takes h4, never h3 again, though the previous version holds h2 at
	// most.
	t2 := "# Intro\nWhy.\n\n## Goals\nFast.\n"
	v2 := mustSplit(t, t2, v1, t1)
	v3, _ := splitFrom("# Intro\nWhy.\n\n## Goals\nFast.\n\n## Costs\nLow.\n", v2, t2, 3)
	if got := strings.Join(ids(v3), " "); got != "h1 h2 h4" {
		t.Errorf("after a removal, ids %q, want h1 h2 h4", got)
	}
}

// TestSplitRefuses: a doc_invalid violation for text before the first
// heading, a section over 16 KB, and more than 64 sections.
func TestSplitRefuses(t *testing.T) {
	for name, text := range map[string]string{
		"a heading missing": "Text before any heading.\n# Intro\n",
		"a section too big": "# Big\n" + strings.Repeat("x", MaxSectionBytes),
		"too many sections": strings.Repeat("# S\n", MaxSections+1),
	} {
		if _, v := Split(text, nil, ""); len(v) == 0 {
			t.Errorf("%s: Split accepted it", name)
		}
	}
	if s, v := Split("", nil, ""); len(v) > 0 || len(s) > 0 {
		t.Errorf("an empty text: %v %v, want no section and no violation", s, v)
	}
}

// TestDiffAndNamesSayParseFailed (R322): with sections that do not fit
// the text, Diff and Names answer a violation, never an empty success.
func TestDiffAndNamesSayParseFailed(t *testing.T) {
	text := "# Intro\nSee PA-40.\n"
	if _, v := Names(text, nil); len(v) == 0 {
		t.Error("Names with no sections for a text with a heading answered no violation")
	}
	if _, v := Diff(text, text, []Section{{ID: "h1", Start: 0, End: 999}}, nil); len(v) == 0 {
		t.Error("Diff with sections past the text's end answered no violation")
	}
}

// TestDiffAndNames: the diff by section and by word, and the names each
// section cites.
func TestDiffAndNames(t *testing.T) {
	a := "# Intro\nWhy we build it.\n\n## Goals\nFast.\n"
	b := "# Intro\nWhy we ship it.\n\n## Aims\nFast.\n\n## Risks\nSee PA-40, PA-D7, `doc.save`, `internal/doc/core.go` and `review`.\n"
	as := mustSplit(t, a, nil, "")
	bs := mustSplit(t, b, as, a)
	ch, v := Diff(a, b, as, bs)
	if len(v) > 0 {
		t.Fatalf("Diff: %v", v)
	}
	got := map[string]string{}
	for _, c := range ch {
		got[c.SectionID] = c.Change
	}
	if got["h1"] != "changed" || got["h2"] != "renamed" || got["h3"] != "added" || len(got) != 3 {
		t.Errorf("changes %v", got)
	}
	if ch[0].Words == "" || !strings.Contains(ch[0].Words, "[-build-]{+ship+}") {
		t.Errorf("Intro's words %q", ch[0].Words)
	}
	refs, v := Names(b, bs)
	if len(v) > 0 {
		t.Fatalf("Names: %v", v)
	}
	var names []string
	for _, r := range refs {
		names = append(names, r.SectionID+":"+r.Kind+":"+r.Name)
	}
	want := "h3:ticket:PA-40 h3:decision:PA-D7 h3:operation:doc.save h3:file:internal/doc/core.go h3:state:review"
	if strings.Join(names, " ") != want {
		t.Errorf("names %q, want %q", strings.Join(names, " "), want)
	}
}
