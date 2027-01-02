package wait

import (
	"context"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestOpenWaitsPlan (BAT-338): on SQLite, which keeps no statistics, the
// open waits of a workspace are found by having no event that met them, not
// among every wait it ever had.
func TestOpenWaitsPlan(t *testing.T) {
	p := &testenv.Planned{Queryer: testenv.Open(t, store.SQLite).R, T: t}
	if _, err := openWaits(context.Background(), p, 1); err != nil {
		t.Fatal(err)
	}
	p.Want(`^SEARCH x USING INDEX wait_satisfied_by \(workspace_id=\? AND satisfied_by_seq=\?\)`, `^SCAN x\b|^SEARCH x .*\(workspace_id=\?\)`)
}
