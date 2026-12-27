package store_test

import (
	"slices"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAutoAssignKeys: ticket_auto_assign is keyed as ticket_assignee is,
// by (workspace_id, ticket_id), with a foreign key to its ticket: a row
// for a ticket that does not exist is refused.
func TestAutoAssignKeys(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.OpenEmpty(t, eng)
		if ix := describe(t, st)["ticket_auto_assign"].indexes; !slices.Contains(ix, "unique|full|workspace_id,ticket_id") {
			t.Errorf("ticket_auto_assign's indexes %v; want the key (workspace_id, ticket_id)", ix)
		}
		_, err := st.W.ExecContext(ctx, `INSERT INTO ticket_auto_assign (ticket_id, workspace_id, reason, picked_at)
			VALUES ('t_none', 1, 'no_history', 1)`)
		if err == nil {
			t.Error("a row for a ticket that does not exist was written; want the foreign key's refusal")
		}
	})
}
