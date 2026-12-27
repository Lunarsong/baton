package store_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestEachIn: a set past SetSize is read whole, each id once, its arguments
// going to every statement; no ids read nothing.
func TestEachIn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st, ctx := testenv.OpenEmpty(t, eng), context.Background()
		if _, err := st.W.ExecContext(ctx, "CREATE TABLE eachin (id TEXT PRIMARY KEY, kind TEXT NOT NULL)"); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for i := range 2*store.SetSize + 1 {
			ids = append(ids, fmt.Sprintf("x%d", i))
			if _, err := st.W.ExecContext(ctx, "INSERT INTO eachin VALUES (?, ?)", ids[i], []string{"even", "odd"}[i%2]); err != nil {
				t.Fatal(err)
			}
		}
		read := func(ids []string) map[string]int {
			got := map[string]int{}
			if err := store.EachIn(ctx, st.R, "SELECT id FROM eachin WHERE kind = ? AND id IN (?...)", []any{"even"}, ids, func(rows *sql.Rows) error {
				var id string
				err := rows.Scan(&id)
				got[id]++
				return err
			}); err != nil {
				t.Fatal(err)
			}
			return got
		}
		got := read(ids)
		for i, id := range ids {
			if got[id] != 1-i%2 {
				t.Errorf("%s was read %d times, want %d", id, got[id], 1-i%2)
			}
		}
		if got := read(nil); len(got) != 0 {
			t.Errorf("no ids gave %v", got)
		}
	})
}
