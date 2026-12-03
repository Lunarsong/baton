package doc

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// TestApplyOntoKeepsEverySave (R350): over seeded random edits, applyOnto
// either names a conflict or keeps every section of the current version
// the proposal leaves alone with the current version's text, every section
// the proposal changes or adds with the proposal's, and none that a save
// or the proposal removed. Saves and the proposal edit, rename, remove,
// add and move sections, the title included.
func TestApplyOntoKeepsEverySave(t *testing.T) {
	type sec struct{ head, body string }
	rng := rand.New(rand.NewSource(350))
	n := 0
	fresh := func() sec { n++; return sec{fmt.Sprintf("S%d", n), fmt.Sprintf("body %d", n)} }
	render := func(d []sec) string {
		var b strings.Builder
		for i, s := range d {
			level := "## "
			if i == 0 {
				level = "# "
			}
			b.WriteString(level + s.head + "\n\n" + s.body + "\n\n")
		}
		return b.String()
	}
	edit := func(d []sec) []sec {
		d = slices.Clone(d)
		for k := 1 + rng.Intn(2); k > 0; k-- {
			i := rng.Intn(len(d))
			switch op := rng.Intn(5); {
			case op == 0:
				d[i].body += " edited"
			case op == 1:
				d[i].head += "r"
			case op == 2 && i > 0 && len(d) > 2:
				d = slices.Delete(d, i, i+1)
			case op == 3:
				d = slices.Insert(d, 1+rng.Intn(len(d)), fresh())
			case op == 4 && i > 0 && len(d) > 2:
				s := d[i]
				d = slices.Delete(d, i, i+1)
				d = slices.Insert(d, 1+rng.Intn(len(d)), s)
			}
		}
		return d
	}
	applied, conflicts := 0, 0
	for iter := 0; iter < 4000; iter++ {
		var bd []sec
		for k := 2 + rng.Intn(5); k > 0; k-- {
			bd = append(bd, fresh())
		}
		base := render(bd)
		bs, bad := Split(base, nil, "")
		used := maxID(bs)
		cur, cs, cd := base, bs, bd
		for k := 1 + rng.Intn(2); k > 0; k-- {
			cd = edit(cd)
			next := render(cd)
			ns, bad2 := splitFrom(next, cs, cur, used)
			bad = append(bad, bad2...)
			cur, cs, used = next, ns, max(used, maxID(ns))
		}
		prop := render(edit(bd))
		ps, bad3 := splitFrom(prop, bs, base, used)
		if bad = append(bad, bad3...); len(bad) > 0 {
			t.Fatalf("iteration %d: split: %v", iter, bad)
		}
		text, conflict, err := applyOnto(base, prop, cur, bs, ps, cs)
		if err != nil {
			t.Fatalf("iteration %d: applyOnto: %v\nbase %q\nprop %q\ncur %q", iter, err, base, prop, cur)
		}
		if len(conflict) > 0 {
			conflicts++
			continue
		}
		applied++
		changes, _ := Diff(base, prop, bs, ps)
		mine := changeIDs(changes)
		span := func(text string, s Section) string { return text[s.Start:s.End] }
		var lost []string
		for _, s := range cs {
			if !slices.Contains(mine, s.ID) && !strings.Contains(text, span(cur, s)) {
				lost = append(lost, "the save's "+s.ID)
			}
		}
		for _, s := range ps {
			if slices.Contains(mine, s.ID) && !strings.Contains(text, span(prop, s)) {
				lost = append(lost, "the proposal's "+s.ID)
			}
		}
		for _, s := range bs {
			if (!containsID(cs, s.ID) || !containsID(ps, s.ID)) && strings.Contains(text, span(base, s)) {
				lost = append(lost, "removed "+s.ID+" kept")
			}
		}
		want := len(cs)
		for _, ch := range changes {
			switch ch.Change {
			case "added":
				want++
			case "removed":
				want--
			}
		}
		if got := len(parse(text)); got != want {
			lost = append(lost, fmt.Sprintf("%d sections, want %d", got, want))
		}
		if len(lost) > 0 {
			t.Fatalf("iteration %d: %v\nbase %q\nprop %q\ncur %q\ngot %q", iter, lost, base, prop, cur, text)
		}
	}
	if applied < 500 || conflicts < 500 {
		t.Errorf("applied %d, conflicts %d: the edits reach too few of either", applied, conflicts)
	}
	t.Logf("applied %d, conflicts %d", applied, conflicts)
}

// TestApplyOntoOverLimits (R350, R357): a proposal applied onto a version
// saved since can pass a document's 64 sections or its 256 KB; the result
// then does not split, which the approval and doc.approval answer
// doc_invalid (unsplit), never a text cut short: the merged text is over
// the limit, though the proposal's own text splits, and the fix is to deny
// it and ask its proposer for a smaller edit. A text that does not split
// on the version it was read from keeps the splitter's words.
func TestApplyOntoOverLimits(t *testing.T) {
	sections := func(k, size int) string {
		var b strings.Builder
		b.WriteString("# T\n\n")
		for i := 1; i < k; i++ {
			fmt.Fprintf(&b, "## S%d\n\n%s\n\n", i, strings.Repeat("w ", size/2))
		}
		return b.String()
	}
	cases := []struct{ name, base, add, want, over string }{
		{name: "64 sections", base: sections(63, 4), add: "## Added\n\nx\n\n", want: "65 sections, over the 64", over: "has 65 sections, over the 64 a document holds"},
		{name: "256 KB", base: sections(17, 15000), add: "## Added\n\n" + strings.Repeat("w ", 6000) + "\n\n", want: "over the 256 KB"},
	}
	for _, tc := range cases {
		cur := tc.base + "## Saved\n\n" + strings.Repeat("s ", 6000) + "\n\n"
		prop := tc.base + tc.add
		bs, bad := Split(tc.base, nil, "")
		cs, bad2 := splitFrom(cur, bs, tc.base, maxID(bs))
		ps, bad3 := splitFrom(prop, bs, tc.base, max(maxID(bs), maxID(cs)))
		if len(bad)+len(bad2)+len(bad3) > 0 {
			t.Fatalf("%s: split: %v %v %v", tc.name, bad, bad2, bad3)
		}
		text, conflict, err := applyOnto(tc.base, prop, cur, bs, ps, cs)
		if err != nil || len(conflict) > 0 || !strings.Contains(text, tc.add) || !strings.Contains(text, "## Saved") {
			t.Fatalf("%s: applyOnto = %d bytes, %v, %v; want both added", tc.name, len(text), conflict, err)
		}
		_, v := splitFrom(text, cs, cur, maxID(cs))
		if len(v) == 0 || !strings.Contains(v[0].Detail, tc.want) {
			t.Fatalf("%s: the result splits with %v, want %q", tc.name, v, tc.want)
		}
		if tc.over == "" {
			tc.over = fmt.Sprintf("is %d bytes, over the 256 KB a version holds", len(text))
		}
		p := unsplit(v, text, 2, "PA-P14", "plan-1")
		if want := "The merged text, PA-P14 applied onto version 2, " + tc.over + "."; p.Code != "doc_invalid" || p.Field != "text" || p.Detail != want {
			t.Errorf("%s: unsplit answers %s on %s: %q, want doc_invalid on text: %q", tc.name, p.Code, p.Field, p.Detail, want)
		}
		if want := "Deny PA-P14, and ask plan-1 for a smaller edit against version 2."; p.Fix != want {
			t.Errorf("%s: unsplit's fix %q, want %q", tc.name, p.Fix, want)
		}
		if q := unsplit(v, text, 0, "PA-P14", "plan-1"); q.Detail != v[0].Detail || q.Fix != "Deny the proposal: its text no longer splits into sections." {
			t.Errorf("%s: unsplit with nothing merged answers %q, %q; want the splitter's words", tc.name, q.Detail, q.Fix)
		}
	}
}
