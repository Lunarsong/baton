package ticket

import (
	"testing"

	"baton/internal/api"
)

// TestBehindWords (R170; R207, B3-G14): every Not moved reason, 2d's three
// and slice 3's two, has its words on the Check row, slice 3's in 3.md's,
// so no row reads by its code; working_unmoved's names its agent and state
// (R381), handoff_unmoved's its agent, in the one wording (R389).
func TestBehindWords(t *testing.T) {
	if got, w := WorkedWords("plan-1", "Backlog"), "plan-1 worked on this but hasn't moved it out of Backlog"; got != w {
		t.Errorf("working_unmoved reads %q on the Check row; want %q", got, w)
	}
	if got, w := HandoffWords("impl-2"), "impl-2 handed it off a day ago and nobody picked it up"; got != w {
		t.Errorf("handoff_unmoved reads %q on the Check row; want %q", got, w)
	}
	want := map[string]string{
		api.BehindItemsSettled:   "Not moved: items settled but not moved",
		api.BehindClaimed:        "Not moved: claimed, unmoved",
		api.BehindItemsUntouched: "Not moved: items untouched",
	}
	for code, w := range want {
		if got := behindWords[code]; got != w {
			t.Errorf("%s reads %q on the Check row; want %q", code, got, w)
		}
	}
}
