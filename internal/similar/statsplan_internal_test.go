package similar

import (
	"context"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPeersByTicket (BAT-338): on SQLite, which keeps no statistics, the
// tickets that share a path with one are found from that one's paths, not
// among the workspace's every path.
func TestPeersByTicket(t *testing.T) {
	p := &testenv.Planned{Queryer: testenv.Open(t, store.SQLite).R, T: t}
	if _, err := structuralPeers(context.Background(), p, 1, "t_1"); err != nil {
		t.Fatal(err)
	}
	p.Want(`^SEARCH a USING INDEX ticket_signal_ticket \(workspace_id=\? AND ticket_id=\?\)`, `^SCAN (a|b)\b|^SEARCH (a|b) .*\(workspace_id=\?\)`)
}
