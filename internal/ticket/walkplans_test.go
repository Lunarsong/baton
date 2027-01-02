package ticket

import (
	"context"
	"database/sql"
	"testing"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestReadsWalkNoWorkspace (BAT-338): on SQLite, which keeps no statistics,
// a claim's notes are found by the claim, and the open tickets whose items
// are all settled by their states and then each one's items, and what an
// agent was warned of on a ticket it holds by the time it has stood there, not
// among the workspace's every event, every item and every warning.
func TestReadsWalkNoWorkspace(t *testing.T) {
	ctx := context.Background()
	st := testenv.Open(t, store.SQLite)
	t.Run("notes", func(t *testing.T) {
		p := &testenv.Planned{Queryer: st.R, T: t}
		if _, _, err := claimProgress(ctx, p, 1, []any{"c_1", "c_2"}); err != nil {
			t.Fatal(err)
		}
		p.Want(`^SEARCH event USING INDEX event_object \(workspace_id=\? AND object_id=\?\)`, `INDEX sqlite_autoindex_event_1`)
	})
	t.Run("settled", func(t *testing.T) {
		p := &testenv.Planned{Queryer: st.R, T: t}
		cfg := workflow.Normalise(workflow.Basic())
		if _, err := itemsSettledUnmoved(ctx, p, 1, &cfg, nil, 0); err != nil {
			t.Fatal(err)
		}
		p.Want(`^SEARCH t USING INDEX ticket_state \(workspace_id=\? AND state=\?\)`, `^SCAN (i|t)\b|^SEARCH (i|t) .*\(workspace_id=\?\)`)
	})
	t.Run("warned", func(t *testing.T) {
		p := &testenv.Planned{Queryer: st.R, T: t}
		cfg := workflow.Normalise(workflow.Basic())
		if _, err := flowMarks(api.BehindDone, false, NotReviewed...)(ctx, p, 1, &cfg, []string{"t_1", "t_2"}, 0); err != nil {
			t.Fatal(err)
		}
		p.Want(`^SEARCH k USING INDEX agent_check_time \(workspace_id=\? AND created_at>\?\)`, `^SCAN (k|t|e)\b|^SEARCH k .*\(workspace_id=\?\)`)
	})
}

// TestFirstSince (BAT-338): the first event since a time is the first at or
// after it, looked for from near that time and not from the first event on.
func TestFirstSince(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.Open(t, eng)
		const hour = 3600_000
		for i := int64(1); i <= 60; i++ {
			if _, err := st.W.ExecContext(ctx, `INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash)
				VALUES (1, ?, ?, 'a', 'agent', '{}', 'entry.appended', 'entry', 'e', 1, '{}', '', '', '')`, i, i*hour); err != nil {
				t.Fatal(err)
			}
		}
		q := &bounds{Queryer: st.R}
		for _, x := range []struct{ asOf, at, want int64 }{{60, 40 * hour, 40}, {60, 40*hour + 1, 41}, {60, 0, 1}, {60, 61 * hour, 0}, {39, 40 * hour, 0}, {40, 40 * hour, 40}} {
			got, err := firstSince(ctx, q, 1, x.asOf, x.at)
			if err != nil || got.Valid != (x.want > 0) || got.Int64 != x.want {
				t.Errorf("the first event since %d as of %d: %v, %v; want %d", x.at, x.asOf, got, err, x.want)
			}
		}
		if from := q.from[0]; from < 30 || from >= 40 {
			t.Errorf("the read since hour 40 starts after event %d; want from just before event 40", from)
		}
	})
}

// bounds notes where each read of a first event starts.
type bounds struct {
	store.Queryer
	from []int64
}

func (b *bounds) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	if len(a) == 4 {
		b.from = append(b.from, a[1].(int64))
	}
	return b.Queryer.QueryRowContext(ctx, s, a...)
}
