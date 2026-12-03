package focus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// world is a workspace's arcs for the tests: PA-10, PA-20 and PA-30 are
// arcs, PA-38 and PA-39 smaller arcs inside PA-30, PA-50 inside PA-38,
// PA-40 a closed arc, and PA-1 a task.
var world = map[string]ArcRef{
	"PA-10": {Key: "PA-10", Arc: true},
	"PA-20": {Key: "PA-20", Arc: true},
	"PA-30": {Key: "PA-30", Arc: true},
	"PA-38": {Key: "PA-38", Arc: true, Parent: "PA-30"},
	"PA-39": {Key: "PA-39", Arc: true, Parent: "PA-30"},
	"PA-50": {Key: "PA-50", Arc: true, Parent: "PA-38"},
	"PA-40": {Key: "PA-40", Arc: true, Closed: true},
	"PA-1":  {Key: "PA-1"},
}

// TestValidateRules (arcs plan, section 2): each focus_invalid violation
// names the arc's place in its field and the arc and a fix in its detail;
// a closed arc still listed warns and never refuses.
func TestValidateRules(t *testing.T) {
	cases := []struct {
		name  string
		f     Focus
		want  string // code@field, comma-separated
		warns string
	}{
		{"a valid focus", Focus{Capacity: 3, Now: []Place{{Arc: "PA-20", AtLeast: 1}, {Arc: "PA-10", AtLeast: 1, AtMost: 2}},
			Next: []Place{{Arc: "PA-40"}}, Paused: []Pause{{Arc: "PA-30", Except: []string{"PA-38", "PA-50"}}}}, "", "arc_closed@next[0].arc"},
		{"arc_unknown", Focus{Now: []Place{{Arc: "PA-99"}}}, "arc_unknown@now[0].arc", ""},
		{"not_an_arc", Focus{Next: []Place{{Arc: "PA-1"}}}, "not_an_arc@next[0].arc", ""},
		{"arc_listed_twice", Focus{Now: []Place{{Arc: "PA-20"}}, Next: []Place{{Arc: "PA-20"}}}, "arc_listed_twice@next[0].arc", ""},
		{"an exception listed again", Focus{Now: []Place{{Arc: "PA-38"}}, Paused: []Pause{{Arc: "PA-30", Except: []string{"PA-38"}}}},
			"arc_listed_twice@paused[0].except[0]", ""},
		{"too_many_in_now at the default 3", Focus{Now: []Place{{Arc: "PA-10"}, {Arc: "PA-20"}, {Arc: "PA-30"}, {Arc: "PA-38"}}},
			"too_many_in_now@now", ""},
		{"now_max raised", Focus{NowMax: 4, Now: []Place{{Arc: "PA-10"}, {Arc: "PA-20"}, {Arc: "PA-30"}, {Arc: "PA-38"}}}, "", ""},
		{"minimums_over_capacity", Focus{Capacity: 2, Now: []Place{{Arc: "PA-10", AtLeast: 2}, {Arc: "PA-20", AtLeast: 1}}},
			"minimums_over_capacity@now", ""},
		{"no capacity is no limit", Focus{Now: []Place{{Arc: "PA-10", AtLeast: 20}}}, "", ""},
		{"at_least_over_at_most", Focus{Now: []Place{{Arc: "PA-10", AtLeast: 3, AtMost: 2}}}, "at_least_over_at_most@now[0].at_least", ""},
		{"exception_not_inside", Focus{Paused: []Pause{{Arc: "PA-20", Except: []string{"PA-38"}}}}, "exception_not_inside@paused[0].except[0]", ""},
	}
	for _, tc := range cases {
		problems, warnings := Validate(tc.f, world)
		var got, gotW []string
		for _, v := range problems {
			got = append(got, v.Code+"@"+v.Field)
			if !strings.Contains(v.Detail, "Fix:") {
				t.Errorf("%s: %s names no fix: %q", tc.name, v.Code, v.Detail)
			}
		}
		for _, v := range warnings {
			gotW = append(gotW, v.Code+"@"+v.Field)
		}
		if strings.Join(got, ",") != tc.want || strings.Join(gotW, ",") != tc.warns {
			t.Errorf("%s: problems %v warnings %v, want %q and %q", tc.name, got, gotW, tc.want, tc.warns)
		}
	}
}

// TestWhere (arcs plan, sections 2 and 4; BAT-D35): Now ranks by place, an
// exception runs in Now after Now's arcs, a paused arc ranks among the
// paused, an unlisted arc is later, work under no arc is loose at the
// loose-work row's place, and before any focus everything is loose in Now.
func TestWhere(t *testing.T) {
	f := Focus{Version: 4, LooseAt: 1, Now: []Place{{Arc: "PA-20"}, {Arc: "PA-10"}}, Next: []Place{{Arc: "PA-60"}},
		Paused: []Pause{{Arc: "PA-30", Except: []string{"PA-39", "PA-38"}}}}
	for _, tc := range []struct {
		key     string
		section string
		rank    int
	}{{"PA-20", "now", 1}, {"PA-10", "now", 2}, {"PA-39", "now", 3}, {"PA-38", "now", 4}, {"PA-60", "next", 1},
		{"PA-30", "paused", 1}, {"PA-70", "later", 0}, {"", "loose", 2}} {
		if s, r := Where(f, tc.key); s != tc.section || r != tc.rank {
			t.Errorf("Where(%q) = %s #%d, want %s #%d", tc.key, s, r, tc.section, tc.rank)
		}
	}
	if s, r := Where(Focus{}, "PA-20"); s != "loose" || r != 1 {
		t.Errorf("no focus set: %s #%d, want loose #1", s, r)
	}
	if !Listed(f, "PA-38") || Listed(f, "PA-70") {
		t.Errorf("Listed: PA-38 is an exception, PA-70 is not listed")
	}
	// R218 (BAT-D35): an exception runs where its paused arc was in Now,
	// before the arc now at that rank; a pause with no At (stored before
	// At, or paused from outside Now) or an At past Now's arcs runs after
	// them, in the pauses' order. Loose work comes first in its slot.
	f = Focus{Version: 5, LooseAt: 1, Now: []Place{{Arc: "PA-20"}, {Arc: "PA-10"}, {Arc: "PA-50"}},
		Paused: []Pause{{Arc: "PA-40", Except: []string{"PA-48"}}, {Arc: "PA-30", At: 2, Except: []string{"PA-39", "PA-38"}},
			{Arc: "PA-70", At: 9, Except: []string{"PA-78"}}}}
	for _, tc := range []struct {
		key  string
		rank int
	}{{"PA-20", 1}, {"PA-39", 2}, {"PA-38", 3}, {"PA-10", 4}, {"PA-50", 5}, {"PA-48", 6}, {"PA-78", 7}, {"", 2}} {
		want := "now"
		if tc.key == "" {
			want = "loose"
		}
		if s, r := Where(f, tc.key); s != want || r != tc.rank {
			t.Errorf("with At: Where(%q) = %s #%d, want %s #%d", tc.key, s, r, want, tc.rank)
		}
	}
	if s, r := Where(f, "PA-30"); s != "paused" || r != 2 {
		t.Errorf("with At: the paused arc PA-30 is %s #%d, want paused #2", s, r)
	}
}

// TestPausedAt (R218): a pause's At is derived, never sent: the arc's
// rank in the focus before when this change pauses it from Now, the At
// it kept when it was paused already, else 0. focus.change and replay
// derive it alike.
func TestPausedAt(t *testing.T) {
	before := Focus{Version: 1, Now: []Place{{Arc: "PA-20"}, {Arc: "PA-10"}}, Next: []Place{{Arc: "PA-60"}},
		Paused: []Pause{{Arc: "PA-30", At: 3}}}
	for arc, want := range map[string]int{"PA-10": 2, "PA-20": 1, "PA-30": 3, "PA-60": 0, "PA-90": 0} {
		if got := pausedAt(before, arc); got != want {
			t.Errorf("pausedAt(%s) = %d, want %d", arc, got, want)
		}
	}
}

// TestChangesReplay (R206, AC-G16): Changes words each change with its
// whole new value, so Apply rebuilds the next version from the one before
// it, byte for byte as the focus row stores it; the payload lists the
// changes while they fit, else carries the body.
func TestChangesReplay(t *testing.T) {
	v1 := Focus{Release: &Release{Name: "Release 1.4", Date: "2026-12-01"}, Now: []Place{{Arc: "PA-20", AtLeast: 1}, {Arc: "PA-10", AtLeast: 1, AtMost: 2}},
		Next: []Place{{Arc: "PA-60"}}, Paused: []Pause{{Arc: "PA-30", Except: []string{"PA-38"}}}}
	v2 := Focus{Release: &Release{Name: "R to \"2\"", Date: ""}, NowMax: 4, LooseAt: 1, Now: []Place{{Arc: "PA-10", AtLeast: 2}, {Arc: "PA-30", AtLeast: 1}},
		Paused: []Pause{{Arc: "PA-20", At: 1, Except: []string{"PA-21", "PA-22"}}}, Next: []Place{{Arc: "PA-60"}, {Arc: "PA-38"}}}
	// v2b pauses PA-60 from Next (no At) ahead of PA-20, which keeps its
	// At; v1b is v1 with PA-30 paused from Now's #2 in v2b.
	v2b := v2
	v2b.Next = []Place{{Arc: "PA-38"}}
	v2b.Paused = []Pause{{Arc: "PA-60"}, {Arc: "PA-20", At: 1, Except: []string{"PA-21", "PA-22"}}}
	v1b := v1
	v1b.Paused = []Pause{{Arc: "PA-30", At: 2, Except: []string{"PA-38"}}}
	steps := []Focus{{}, v1, v2, v2b, v1b, {}}
	for i := 1; i < len(steps); i++ {
		before, after := steps[i-1], steps[i]
		changes := Changes(before, after)
		got, err := Apply(before, changes)
		if err != nil {
			t.Fatalf("step %d: %v\n%s", i, err, strings.Join(changes, "\n"))
		}
		if !bytes.Equal(Encode(got), Encode(after)) {
			t.Errorf("step %d: replay %s, want %s\n%s", i, Encode(got), Encode(after), strings.Join(changes, "\n"))
		}
	}
	if got := Changes(v1, v2); got[3] != "PA-10: now #2 (at least 1, at most 2) to now #1 (at least 2)" {
		t.Errorf("an arc's change: %q", got[3])
	}
	if len(Changes(v1, v1)) != 0 {
		t.Errorf("no change words nothing: %v", Changes(v1, v1))
	}
	// 21 arcs into Next: the body form.
	var big Focus
	for i := 1; i <= 21; i++ {
		big.Next = append(big.Next, Place{Arc: fmt.Sprintf("PA-%d", 100+i)})
	}
	p := Payload(2, Focus{}, big, "")
	if p.Changes != nil || !bytes.Equal(p.Body, Encode(big)) {
		t.Errorf("21 changes: %+v, want the body form", p)
	}
	big.Next = big.Next[:20]
	if p := Payload(2, Focus{}, big, ""); len(p.Changes) != 20 || p.Body != nil {
		t.Errorf("20 changes: %+v, want the listed form", p)
	}
	// 20 changes too long for 2 KB, at the key pattern's 29 characters:
	// 19 exceptions move into Now and their paused arc leaves.
	paused := Focus{NowMax: 20, Paused: []Pause{{Arc: "ABCDEFGHIJ-123456789012345600"}}}
	into := Focus{NowMax: 20}
	for i := 1; i <= 19; i++ {
		k := fmt.Sprintf("ABCDEFGHIJ-1234567890123456%02d", i)
		paused.Paused[0].Except = append(paused.Paused[0].Except, k)
		into.Now = append(into.Now, Place{Arc: k, AtLeast: 20, AtMost: 20})
	}
	listed, _ := json.Marshal(ChangedPayload{Version: 2, Changes: Changes(paused, into)})
	if p := Payload(2, paused, into, ""); len(listed) <= ChangedBudget || p.Changes != nil || !bytes.Equal(p.Body, Encode(into)) {
		t.Errorf("20 long changes, %d bytes listed: %+v, want the body form", len(listed), p)
	}
}
