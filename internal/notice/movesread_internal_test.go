package notice

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestStateMovesMissing: a flagged ticket the move read does not find is
// an error, as when each ticket's move was read on its own, not a ticket
// in no state.
func TestStateMovesMissing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		st, err := store.Open(context.Background(), store.Options{Engine: engine, DSN: testenv.MigratedDSN(t, engine)})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		moves, err := stateMoves(context.Background(), st.R, []any{"tk_missing"})
		if !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("stateMoves of a ticket that is not there: %v, %v; want sql.ErrNoRows", moves, err)
		}
	})
}
