package focus

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
)

// TestCarriedGroupsExceptions (R259, B3-G7): the exceptions a parent move
// took out of a paused arc are one warning for the arc, at field
// paused[i].except, naming the arc, the count and the first five keys; a
// new exception outside its arc is still refused, one problem pointing at
// it.
func TestCarriedGroupsExceptions(t *testing.T) {
	arcs := maps.Clone(world)
	var out []string
	for i := range 9 {
		k := fmt.Sprintf("PA-%d", 101+i)
		arcs[k] = ArcRef{Key: k, Arc: true, Parent: "PA-10"}
		out = append(out, k)
	}
	before := Focus{Paused: []Pause{{Arc: "PA-20", Except: out[:7]}, {Arc: "PA-30", Except: []string{"PA-38", "PA-108"}}}}
	after := before
	after.Paused = []Pause{before.Paused[0], {Arc: "PA-30", Except: []string{"PA-38", "PA-108", "PA-109"}}}
	problems, warnings := Validate(after, arcs)
	problems, warnings = Carried(before, after, 0, problems, warnings)
	var got []string
	for _, w := range warnings {
		got = append(got, w.Code+"@"+w.Field+": "+w.Detail)
	}
	want := []string{
		"exception_not_inside@paused[0].except: 7 of PA-20's exceptions are not inside it: PA-101, PA-102, PA-103, PA-104, PA-105 and 2 more. " +
			"Fix: except only the smaller arcs inside the paused arc.",
		"exception_not_inside@paused[1].except: 1 of PA-30's exceptions is not inside it: PA-108. " +
			"Fix: except only the smaller arcs inside the paused arc.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("warnings:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(problems) != 1 || problems[0].Code != ProblemExceptionNotInside || problems[0].Field != "paused[1].except[2]" {
		t.Errorf("problems %+v; want the new exception PA-109 refused at paused[1].except[2]", problems)
	}
	if got := exceptionsOut("PA-20", []string{"PA-1", "PA-2", "PA-3"}); !strings.HasPrefix(got, "3 of PA-20's exceptions are not inside it: PA-1, PA-2 and PA-3.") {
		t.Errorf("three exceptions: %q", got)
	}
}

// TestFitGet (R259, B3-G7): focus.get over 8 KB is cut to it and says
// truncated: the warnings from the last, counted in warnings_more, then the
// history from the oldest. One within 8 KB is left whole.
func TestFitGet(t *testing.T) {
	wide := func(warnings, history int) *api.FocusGetOut {
		out := &api.FocusGetOut{Workspace: "PA"}
		for i := range warnings {
			out.Warnings = append(out.Warnings, problem.Violation{Code: ProblemExceptionNotInside, Field: fmt.Sprintf("paused[%d].except", i),
				Detail: strings.Repeat("x", 300)})
		}
		for i := range history {
			out.History = append(out.History, api.FocusVersion{Version: int64(history - i), Change: strings.Repeat("y", 3000)})
		}
		return out
	}
	out := wide(50, 3)
	FitGet(out)
	if n := core.EncodedLen(out); n > getBudget || !out.Truncated || len(out.Warnings) != 0 || out.WarningsMore != 50 || len(out.History) == 0 ||
		len(out.History) == 3 || out.History[0].Version != 3 {
		t.Errorf("50 warnings and 3 long versions: %d bytes, truncated %v, %d warnings and %d more, %d versions; want within %d, truncated, "+
			"the warnings out and counted, the oldest version out", n, out.Truncated, len(out.Warnings), out.WarningsMore, len(out.History), getBudget)
	}
	out = wide(50, 0)
	FitGet(out)
	if n := core.EncodedLen(out); n > getBudget || !out.Truncated || len(out.Warnings) == 0 || len(out.Warnings)+out.WarningsMore != 50 {
		t.Errorf("50 warnings: %d bytes, truncated %v, %d warnings and %d more; want within %d, the first kept and the rest counted",
			n, out.Truncated, len(out.Warnings), out.WarningsMore, getBudget)
	}
	out = wide(4, 1)
	FitGet(out)
	if out.Truncated || out.WarningsMore != 0 || len(out.Warnings) != 4 || len(out.History) != 1 {
		t.Errorf("within 8 KB: truncated %v, %d warnings and %d more, %d versions; want it whole", out.Truncated, len(out.Warnings),
			out.WarningsMore, len(out.History))
	}
}
