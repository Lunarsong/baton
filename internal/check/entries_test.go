package check_test

import (
	"testing"

	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestVerifyEntriesMarksOnlyAnswers: of a workspace's entries only an
// answer may be marked as_coordinator. needs.get finds coordinators' acts
// among entries by the answers alone, so any other marked entry would be
// missing from the Dashboard.
func TestVerifyEntriesMarksOnlyAnswers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newDecisionWorld(t, eng)
		write := func(id, typ string) {
			seq := w.event("entry.appended", id, map[string]any{"type": typ, "body": "Said.", "fields": map[string]any{}, "as_coordinator": true})
			w.exec(`INSERT INTO entry (id, workspace_id, ticket_id, type, body, state, created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by)
				VALUES (?, 1, 't_1', ?, 'Said.', 'current', ?, 'p_2', 'agent', 1, 'p_2', 1, 'p_2')`, id, typ, seq)
		}
		write("e_1", "answer")
		if err := check.VerifyEntries(ctx, w.st.R); err != nil {
			t.Fatalf("a marked answer: %v", err)
		}
		write("e_2", "note")
		wantCaught(t, check.VerifyEntries(ctx, w.st.R), "e_2: a note marked as_coordinator")
	})
}
