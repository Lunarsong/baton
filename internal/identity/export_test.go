package identity

import (
	"testing"

	"baton/internal/core"
)

// SetBeforeExtend runs f in each approval's transaction just before it
// extends a connection (BAT-25), until the test ends.
func SetBeforeExtend(t testing.TB, f func(c *core.Cmd)) {
	old := beforeExtend.Load()
	beforeExtend.Store(&f)
	t.Cleanup(func() { beforeExtend.Store(old) })
}
