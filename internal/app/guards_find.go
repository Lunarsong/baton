package app

import "baton/internal/guard"

// guardFindHooks is the fail-closed start for the find step (find-step
// plan, section 7; R33): app.New refuses to start while ticket's finder or
// merger, or core's refusal recorder, is unregistered.
var guardFindHooks = guard.Declare("find_hooks",
	"app.New starts with no finder, merger or refusal recorder, so an agent's near-duplicate is filed unchecked")
