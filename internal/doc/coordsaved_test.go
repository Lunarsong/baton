package doc_test

import (
	"context"
	"encoding/json"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCoordinatorApprovedDocMarked: when a coordinator approves an edit
// for people, under the proposals power, the version's doc.saved carries
// as_coordinator and the command's first event, as the approval's own
// event does, so what the coordinator did is told from what an agent that
// approves as itself did (review-1, at the arcs permission's approve) and
// from a person's approval, whose doc.saved carry neither. Guard
// coord_mark (internal/core).
func TestCoordinatorApprovedDocMarked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		coord := w.Agent("lead-coord", "box-c", "coordinator", apitest.WithScopes("read", "write", "propose"))
		w.SetConfig(apitest.PA, func(cfg map[string]any) { cfg["coordinators"] = body{"agents": []any{"lead-coord"}} })
		type mark struct {
			Version    int64  `json:"version"`
			ApprovedBy string `json:"approved_by"`
			Coord      bool   `json:"as_coordinator"`
			CommandSeq int64  `json:"command_seq"`
		}
		last := func(typ string) (seq int64, m mark) {
			t.Helper()
			var raw string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT seq, payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC LIMIT 1",
				w.WS(apitest.PA), typ).Scan(&seq, &raw); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				t.Fatal(err)
			}
			return seq, m
		}
		for i, by := range []*apitest.Client{coord, w.review, w.lead} {
			read := int64(i + 1)
			text := []string{guestFlow, "# Guest checkout\n\n## Flow\n\nPay as a guest or a member.\n\n## Receipt\n\nSent by email.\n",
				"# Guest checkout\n\n## Flow\n\nPay in one step.\n\n## Receipt\n\nSent by email.\n"}[i]
			w.approve(by, w.proposed(read, text), read, text).WantSuccess(t)
			savedSeq, saved := last("doc.saved")
			approvedSeq, approved := last("proposal.approved")
			if saved.Version != read+1 || saved.ApprovedBy == "" {
				t.Fatalf("%s's approval recorded %+v", by.Handle, saved)
			}
			if want := by == coord; saved.Coord != want || approved.Coord != want {
				t.Errorf("%s's approval: doc.saved marked %v, proposal.approved %v; want both %v", by.Handle, saved.Coord, approved.Coord, want)
			}
			// The later of the two names the earlier as the command's first.
			first, later := savedSeq, approved.CommandSeq
			if approvedSeq < savedSeq {
				first, later = approvedSeq, saved.CommandSeq
			}
			if by == coord && later != first || by != coord && later != 0 {
				t.Errorf("%s's approval: command_seq %d, the command's first event %d", by.Handle, later, first)
			}
		}
		w.Check(t)
	})
}
