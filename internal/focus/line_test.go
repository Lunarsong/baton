package focus

import (
	"fmt"
	"strings"
	"testing"

	"baton/internal/core"
)

// TestFocusLine (arcs plan, section 2; CMA-G6): the digest's focus line
// names the release, Now's arcs by rank and the paused arcs, each list
// naming five and counting the rest; none before any focus is set.
func TestFocusLine(t *testing.T) {
	arcs := func(prefix string, n int) []Place {
		out := make([]Place, n)
		for i := range out {
			out[i] = Place{Arc: fmt.Sprintf("%s-%d", prefix, i+1)}
		}
		return out
	}
	pauses := func(n int) []Pause {
		out := make([]Pause, n)
		for i := range out {
			out[i] = Pause{Arc: fmt.Sprintf("PA-%d", 30+i)}
		}
		return out
	}
	for _, c := range []struct {
		f    Focus
		want string
	}{
		{Focus{}, ""},
		{Focus{Version: 1}, "Now: loose work"},
		{Focus{Version: 2, Release: &Release{Name: "Release 1.4"}, Now: []Place{{Arc: "PA-20"}, {Arc: "PA-10"}}, Paused: pauses(1)},
			"Release 1.4: PA-20, PA-10 now; PA-30 paused"},
		{Focus{Version: 3, Now: arcs("PA", 7), Paused: pauses(6)},
			"PA-1, PA-2, PA-3, PA-4, PA-5 and 2 more now; PA-30, PA-31, PA-32, PA-33, PA-34 and 1 more paused"},
		{Focus{Version: 4, Release: &Release{Name: "Q3"}, Paused: pauses(2)}, "Q3: Now: loose work; PA-30, PA-31 paused"},
	} {
		if got := Line(c.f, 200); got != c.want {
			t.Errorf("Line(%+v) = %q; want %q", c.f, got, c.want)
		}
	}
}

// TestFocusLineAtLimits (CMA-G6; guard focus_line_fit): at its widest, a
// 40-character release in each of four texts (Latin, a three-byte script,
// quote-heavy text and a six-byte escape), Now's twenty arcs and fifty
// paused arcs, every key at its 29 characters, the line is within 200
// bytes encoded: the release is cut to 29 bytes with an ellipsis, Now
// names five and counts fifteen, and the paused arcs are counted and then
// left out. A line within its budget whole is not cut.
func TestFocusLineAtLimits(t *testing.T) {
	key := func(i int) string { return fmt.Sprintf("ABCDEFGHIJ-%018d", i) } // 10 + 1 + 18 = 29
	f := Focus{Version: 9, NowMax: 20}
	for i := range 20 {
		f.Now = append(f.Now, Place{Arc: key(i)})
	}
	for i := range 50 {
		f.Paused = append(f.Paused, Pause{Arc: key(100 + i)})
	}
	nowPart := strings.Join([]string{key(0), key(1), key(2), key(3), key(4)}, ", ") + " and 15 more now"
	for _, text := range []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "界"}, {"quote-heavy", `"`}, {"six-byte", "\x01"}} {
		t.Run(text.name, func(t *testing.T) {
			name := strings.Repeat(text.fill, 40)
			f.Release = &Release{Name: name}
			got := Line(f, 200)
			if n := lineLen(got); n > 200 {
				t.Fatalf("the line is %d bytes, over 200: %q", n, got)
			}
			release, cut := core.CutText(name, LineRelease)
			if !cut {
				t.Fatalf("a 40-character release fits %d bytes whole", LineRelease)
			}
			if want := release + ": " + nowPart; got != want {
				t.Errorf("the line at its widest: %q; want %q", got, want)
			}
			t.Logf("%s: %d bytes", text.name, lineLen(got))

			// Within its budget whole, the line is not cut.
			small := Focus{Version: 1, Release: &Release{Name: name}, Now: f.Now[:5], Paused: f.Paused[:1]}
			whole := name + ": " + strings.Join([]string{key(0), key(1), key(2), key(3), key(4)}, ", ") + " now; " + key(100) + " paused"
			if got := Line(small, 1000); got != whole {
				t.Errorf("a line within its budget: %q; want %q", got, whole)
			}
		})
	}

	// Over budget, the paused arcs are counted from the last before they
	// are left out.
	g := Focus{Version: 1, Now: f.Now[:1], Paused: f.Paused[:3]}
	full := key(0) + " now; " + key(100) + ", " + key(101) + ", " + key(102) + " paused"
	for _, c := range []struct {
		budget int
		want   string
	}{
		{lineLen(full), full},
		{lineLen(full) - 1, key(0) + " now; " + key(100) + ", " + key(101) + " and 1 more paused"},
		{lineLen(key(0) + " now; 3 paused"), key(0) + " now; 3 paused"},
		{lineLen(key(0)+" now; 3 paused") - 1, key(0) + " now"},
	} {
		if got := Line(g, c.budget); got != c.want {
			t.Errorf("Line at %d bytes = %q; want %q", c.budget, got, c.want)
		}
	}
}
