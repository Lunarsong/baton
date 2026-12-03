package focus

import (
	"reflect"
	"testing"
)

// TestPlaced (R221 G12; arcs plan, section 2): an approval's or a
// reopen's place takes the arc out of wherever the focus lists it and
// puts it at its section and rank. In Now it keeps its at least and at
// most, or takes 1 entering; past Now's end it goes last; Next's rank 0
// is last. The loose-work row keeps the arcs ahead of it, and a pause
// keeps its At when one of its exceptions leaves it.
func TestPlaced(t *testing.T) {
	before := Focus{Version: 3, NowMax: 4, LooseAt: 1, Now: []Place{{Arc: "PA-1", AtLeast: 2, AtMost: 3}, {Arc: "PA-2", AtLeast: 1}},
		Next: []Place{{Arc: "PA-3"}}, Paused: []Pause{{Arc: "PA-4", Except: []string{"PA-5"}, At: 2}}}
	keep := func(f Focus) Focus {
		f.NowMax, f.Paused = 4, []Pause{{Arc: "PA-4", Except: []string{"PA-5"}, At: 2}}
		return f
	}
	for _, c := range []struct {
		arc, section string
		rank         int
		want         Focus
	}{
		{"PA-3", SectionNow, 1, keep(Focus{LooseAt: 2, Now: []Place{{Arc: "PA-3", AtLeast: 1}, {Arc: "PA-1", AtLeast: 2, AtMost: 3}, {Arc: "PA-2", AtLeast: 1}}})},
		{"PA-3", SectionNow, 2, keep(Focus{LooseAt: 1, Now: []Place{{Arc: "PA-1", AtLeast: 2, AtMost: 3}, {Arc: "PA-3", AtLeast: 1}, {Arc: "PA-2", AtLeast: 1}}})},
		{"PA-1", SectionNext, 0, keep(Focus{LooseAt: 0, Now: []Place{{Arc: "PA-2", AtLeast: 1}}, Next: []Place{{Arc: "PA-3"}, {Arc: "PA-1"}}})},
		{"PA-1", SectionNext, 1, keep(Focus{LooseAt: 0, Now: []Place{{Arc: "PA-2", AtLeast: 1}}, Next: []Place{{Arc: "PA-1"}, {Arc: "PA-3"}}})},
		{"PA-2", SectionNow, 1, keep(Focus{LooseAt: 2, Now: []Place{{Arc: "PA-2", AtLeast: 1}, {Arc: "PA-1", AtLeast: 2, AtMost: 3}}, Next: []Place{{Arc: "PA-3"}}})},
		{"PA-1", SectionLater, 0, keep(Focus{LooseAt: 0, Now: []Place{{Arc: "PA-2", AtLeast: 1}}, Next: []Place{{Arc: "PA-3"}}})},
		{"PA-5", SectionNow, 9, Focus{NowMax: 4, LooseAt: 1, Now: []Place{{Arc: "PA-1", AtLeast: 2, AtMost: 3}, {Arc: "PA-2", AtLeast: 1}, {Arc: "PA-5", AtLeast: 1}},
			Next: []Place{{Arc: "PA-3"}}, Paused: []Pause{{Arc: "PA-4", At: 2}}}},
	} {
		b := placed(before, c.arc, c.section, c.rank)
		got := fromBody(&b, before)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s at %s %d:\n got %+v\nwant %+v", c.arc, c.section, c.rank, got, c.want)
		}
	}
}
