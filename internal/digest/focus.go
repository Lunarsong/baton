package digest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/store"
)

// FocusBudget is the digest's focus line's budget in bytes, encoded less
// the quotes (arcs plan, section 5; CMA-G6).
const FocusBudget = 200

// FocusLine is the focus's line for the digest (arcs plan, section 2):
// ws's focus in at most budget bytes, as in "Release 1.4: PA-20, PA-10
// now; PA-30 paused", and "" before any focus is set.
type FocusLine func(ctx context.Context, q store.Queryer, ws int64, budget int) (string, error)

var focusLineHook atomic.Pointer[FocusLine]

// UseFocusLine registers the focus's line; internal/app wires it and
// refuses to start without it (arc_hook), and a digest is not read
// without it (errNoFocusLine). A nil line removes it.
func UseFocusLine(f FocusLine) {
	if f == nil {
		focusLineHook.Store(nil)
		return
	}
	focusLineHook.Store(&f)
}

// FocusLineHook returns the registered focus line, or nil when there is
// none.
func FocusLineHook() FocusLine {
	f := focusLineHook.Load()
	if f == nil {
		return nil
	}
	return *f
}

// errNoFocusLine answers a digest read when no focus line is registered:
// it is refused, never answered without the focus.
var errNoFocusLine = errors.New("digest: no focus line is registered, so the digest cannot name the focus")

// joinFocus is the digest's one focus line from each workspace's, in the
// header's order: whole lines joined by " | " while they fit in budget
// bytes, the rest counted ("1 more workspace"); the first line alone when
// not even the count fits beside it, and "" when no workspace has a focus.
func joinFocus(lines []string, budget int) string {
	for n := len(lines); n > 0; n-- {
		s := strings.Join(lines[:n], " | ")
		switch rest := len(lines) - n; {
		case rest == 1:
			s += " | 1 more workspace"
		case rest > 1:
			s += fmt.Sprintf(" | %d more workspaces", rest)
		}
		if core.EncodedLen(s)-2 <= budget {
			return s
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}
