package doc

import (
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
)

// worstOutline is R333's worst case: 64 sections, each with a long
// heading, a two-digit comment count and a needs-updating flag, under a
// 200-byte title and 20 names of each kind.
func worstOutline() *api.DocReadOut {
	out := &api.DocReadOut{Key: "PA-4000", Title: strings.Repeat("t", 200), Version: 99, Agent: "plan-1"}
	for i := 1; i <= 20; i++ {
		out.Decisions = append(out.Decisions, fmt.Sprintf("PA-D%d", 1000+i))
		out.Tickets = append(out.Tickets, fmt.Sprintf("PA-%d", 1000+i))
		out.Arcs = append(out.Arcs, fmt.Sprintf("PA-%d", 2000+i))
	}
	for i := 1; i <= 64; i++ {
		out.Outline = append(out.Outline, api.DocOutline{ID: fmt.Sprintf("h%d", i), Heading: strings.Repeat("Heading words ", 9),
			Level: 2, Comments: 99, Stale: true})
	}
	return out
}

// floorOutline is the worst outline with its headings at their floor.
func floorOutline() *api.DocReadOut {
	out := worstOutline()
	fitOutline(out)
	return out
}

// TestOutlineAlwaysFits (R333): the worst outline fits 4 KB whole; a
// smaller budget drops decision names, then the other names, then comment
// counts, then flags, each only when the one before is not enough; and one
// smaller still ends at a section, with sections_more and the fix.
func TestOutlineAlwaysFits(t *testing.T) {
	out := floorOutline()
	fitOutlineMore(out, outlineBudget)
	if n := size(out); n > outlineBudget || len(out.Outline) != 64 || out.SectionsMore != 0 || out.Fix != "" {
		t.Errorf("the worst outline is %d bytes with %d sections and %d more, want all 64 within 4 KB", n, len(out.Outline), out.SectionsMore)
	}
	// sizes[k] is the outline's size after the first k drops.
	o := floorOutline()
	sizes := []int{size(o)}
	o.NamesMore, o.Decisions = 20, nil
	sizes = append(sizes, size(o))
	o.NamesMore, o.Tickets, o.Arcs = 60, nil, nil
	sizes = append(sizes, size(o))
	for i := range o.Outline {
		o.Outline[i].Comments = 0
	}
	sizes = append(sizes, size(o))
	for i := range o.Outline {
		o.Outline[i].Stale = false
	}
	sizes = append(sizes, size(o))
	for k := 1; k <= 4; k++ {
		out := floorOutline()
		fitOutlineMore(out, sizes[k])
		got := [4]bool{out.Decisions == nil, out.Tickets == nil && out.Arcs == nil, out.Outline[0].Comments == 0, !out.Outline[0].Stale}
		for step, dropped := range got {
			if dropped != (step < k) {
				t.Errorf("at %d bytes the outline dropped %v, want the first %d of decisions, names, counts and flags", sizes[k], got, k)
				break
			}
		}
		if want := map[bool]int{true: 20, false: 60}[k == 1]; out.NamesMore != want || len(out.Outline) != 64 || size(out) > sizes[k] {
			t.Errorf("at %d bytes: names_more %d, %d sections, %d bytes; want names_more %d and all 64 sections", sizes[k], out.NamesMore,
				len(out.Outline), size(out), want)
		}
	}
	out = floorOutline()
	fitOutlineMore(out, 1500)
	if n := size(out); n > 1500 || out.SectionsMore == 0 || len(out.Outline)+out.SectionsMore != 64 || out.Fix != outlineFix {
		t.Errorf("at 1500 bytes the outline is %d bytes with %d sections and %d more, fix %q; want it cut at a section with the fix",
			n, len(out.Outline), out.SectionsMore, out.Fix)
	}
}
