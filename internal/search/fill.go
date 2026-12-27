package search

import (
	"context"
	"sync/atomic"
	"time"

	"baton/internal/check"
	"baton/internal/deps"
	"baton/internal/store"
)

// Module returns the package's plug-in for internal/app: the job that fills
// the folded copy at the first start after the upgrade. It looks once a
// second until nothing is left, then no more: only the migration and
// Rebuild, neither beside a server, name a ticket to be filled.
func Module() deps.Module {
	return deps.Module{Name: "search", Checks: []check.Check{{Name: "a text whose folded copy is not as it (search_consistent)", Group: "search",
		Run: Consistent}}, Jobs: func(d deps.Deps) []deps.Job {
		var done atomic.Bool
		return []deps.Job{{Name: "search_fill", Every: time.Second, Run: func(ctx context.Context) error {
			if done.Load() {
				return nil
			}
			if _, err := Fill(ctx, d.Store, true); err != nil {
				return err
			}
			done.Store(true)
			return nil
		}}}
	}}
}

// A slice of the fill holds the write lock for about sliceTime, and at
// least one ticket, at most sliceTickets.
const sliceTime = 20 * time.Millisecond

var sliceTickets = 200

// Fill makes the rows of every ticket search_fill names, in slices, and
// returns how many tickets it filled. With gently, a server's, it leaves
// the write lock free as long after each slice as the slice held it, so
// other writes go between. Stopped, it goes on at the next call.
func Fill(ctx context.Context, st *store.Store, gently bool) (int, error) {
	all := 0
	for {
		n, held, err := fillSlice(ctx, st)
		all += n
		if err != nil || n == 0 {
			return all, err
		}
		if gently {
			select {
			case <-ctx.Done():
				return all, ctx.Err()
			case <-time.After(held):
			}
		}
	}
}

// fillSlice fills some tickets of one workspace in one transaction, under
// the lock every write of the workspace takes, so no text changes, and none
// is redacted, between its read and its copy's write.
func fillSlice(ctx context.Context, st *store.Store) (n int, held time.Duration, err error) {
	release, err := st.AcquireWriter(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer release()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	var ws []int64
	if err := each(ctx, tx, "SELECT workspace_id FROM search_fill ORDER BY workspace_id LIMIT 1", &ws); err != nil || len(ws) == 0 {
		return 0, 0, err
	}
	if st.Engine == store.Postgres {
		if _, err := tx.ExecContext(ctx, "SELECT id FROM workspace WHERE id = ? FOR UPDATE", ws[0]); err != nil {
			return 0, 0, err
		}
	}
	t0 := time.Now()
	var ids []string
	if err := each(ctx, tx, "SELECT ticket_id FROM search_fill WHERE workspace_id = ? ORDER BY ticket_id LIMIT ?", &ids, ws[0], sliceTickets); err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		want, have, err := whole(ctx, tx, ws[0], id)
		if err != nil {
			return 0, 0, err
		}
		if err := write(ctx, tx, ws[0], id, want, have); err != nil {
			return 0, 0, err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM search_fill WHERE workspace_id = ? AND ticket_id = ?", ws[0], id); err != nil {
			return 0, 0, err
		}
		if n++; time.Since(t0) >= sliceTime {
			break
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return n, time.Since(t0), nil
}

// each reads a query's one column.
func each[T any](ctx context.Context, q store.Queryer, query string, out *[]T, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v T
		if err := rows.Scan(&v); err != nil {
			return err
		}
		*out = append(*out, v)
	}
	return rows.Err()
}

// Filled reports whether every text of a workspace can be found. Until it
// is, a search can miss a ticket that has the words, and must say so.
func Filled(ctx context.Context, q store.Queryer, ws int64) (bool, error) {
	var left int64
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM (SELECT 1 FROM search_fill WHERE workspace_id = ? LIMIT 1) f", ws).Scan(&left)
	return left == 0, err
}

// Rebuild makes the whole copy anew from the texts, and returns how many
// tickets it went over. It runs only while no server does. Stopped in the
// middle, the next start goes on with it.
func Rebuild(ctx context.Context, st *store.Store) (int, error) {
	if err := begin(ctx, st); err != nil {
		return 0, err
	}
	return Fill(ctx, st, false)
}

// begin empties the copy and names every ticket to be filled.
func begin(ctx context.Context, st *store.Store) error {
	release, err := st.AcquireWriter(ctx)
	if err != nil {
		return err
	}
	defer release()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, s := range []string{"DELETE FROM search_text", "DELETE FROM search_fill",
		"INSERT INTO search_fill (workspace_id, ticket_id) SELECT workspace_id, id FROM ticket"} {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	return tx.Commit()
}
