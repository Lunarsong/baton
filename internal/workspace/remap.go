package workspace

import (
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/workflow"
)

// Remapper moves every ticket in state from to state to, in config.change's
// command c, as version v of the workspace's config, and returns each
// ticket it moved (slice 2d plan, section 4). The ticket package provides
// it (ticket.Remap) and internal/app registers it here, so neither package
// imports the other. app.New refuses to start without it, and
// config.change refuses a state map that would move a ticket when it is
// missing.
type Remapper func(c *core.Cmd, from, to workflow.State, v int64) ([]api.Remapped, error)

var remapper atomic.Pointer[Remapper]

// UseRemapper registers r; internal/app calls it with ticket.Remap. A nil
// r removes it.
func UseRemapper(r func(c *core.Cmd, from, to workflow.State, v int64) ([]api.Remapped, error)) {
	if r == nil {
		remapper.Store(nil)
		return
	}
	f := Remapper(r)
	remapper.Store(&f)
}

// RemapperHook returns the registered function, or nil when there is none.
func RemapperHook() Remapper {
	p := remapper.Load()
	if p == nil {
		return nil
	}
	return *p
}
