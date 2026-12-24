package feed_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/feed"
	"baton/internal/store"
	"baton/internal/testenv"
)

// pageSeqs runs an addressed page and returns its events' sequence numbers.
func pageSeqs(t *testing.T, q store.Queryer, stmt string, args []any) []int64 {
	t.Helper()
	rows, err := q.QueryContext(ctx, "SELECT p.seq FROM ("+stmt+") p ORDER BY p.seq", args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// explained is the engine's plan for stmt, one line a step.
func explained(t *testing.T, q store.Queryer, eng store.Engine, stmt string, args []any) string {
	t.Helper()
	explain := "EXPLAIN "
	if eng == store.SQLite {
		explain = "EXPLAIN QUERY PLAN "
	}
	rows, err := q.QueryContext(ctx, explain+stmt, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var plan []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, fmt.Sprint(vals[len(vals)-1]))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(plan, "\n")
}

// TestAddressedPlan (BAT-240): an addressed read takes the caller's
// audience between its cursor and the head, by event_audience's key, and
// gives the same events as a read of its whole audience, wherever the
// cursor is: on 40,000 events, one in ten of them the caller's.
func TestAddressedPlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer")
		me := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent, SessionID: impl.SessionID, Workspaces: []int64{w.WS(apitest.PA)},
			Scopes: []string{"read", "write"}, Roles: map[int64]string{w.WS(apitest.PA): "implementer"}}
		q, ws := w.Store().R, w.WS(apitest.PA)
		var first int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", ws).Scan(&first); err != nil {
			t.Fatal(err)
		}
		const many = 40_000
		exec := func(stmt string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, stmt, args...); err != nil {
				t.Fatal(err)
			}
		}
		gen := `WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n WHERE x < ` + fmt.Sprint(many) + `)`
		exec(gen+` INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash)
			SELECT CAST(? AS BIGINT), CAST(? AS BIGINT) + x, CAST(? AS BIGINT), CAST(? AS TEXT), 'human', '{"handle":"lead"}',
				CASE WHEN x % 25 = 0 THEN 'entry.appended' ELSE 'ticket.updated' END, 'ticket', 'x', 1, '{}', '', '', '' FROM n`,
			ws, first, w.Clock.NowMs(), w.ActorID(apitest.LeadHandle))
		exec(gen+` INSERT INTO event_audience (workspace_id, seq, party) SELECT CAST(? AS BIGINT), CAST(? AS BIGINT) + x,
			CASE WHEN x % 20 = 0 THEN CAST(? AS TEXT) WHEN x % 20 = 10 THEN 'role:implementer' WHEN x % 25 = 0 THEN 'any_human' ELSE 'actor:other' || (x % 7) END FROM n`,
			ws, first, core.AudienceActor+me.ID)
		exec(`UPDATE workspace SET event_seq = ? WHERE id = ?`, first+many, ws)
		exec(`ANALYZE`)

		head := first + many
		bound := regexp.MustCompile(` AND seq > \? AND seq <= \?\)`)
		for _, after := range []int64{first, first + many/2, head - 500, head - 1, head} {
			stmt, args, err := feed.AddressedPage(ctx, q, me, ws, after, head, 50)
			if err != nil {
				t.Fatal(err)
			}
			got := pageSeqs(t, q, stmt, args)
			// The same read with no bound on its audience: its two
			// arguments go with it, the last before the page's limit.
			whole := bound.ReplaceAllString(stmt, ")")
			if whole == stmt {
				t.Fatalf("%s: the audience is read with no bound:\n%s", eng, stmt)
			}
			free := append(slices.Clone(args[:len(args)-3]), args[len(args)-1])
			if want := pageSeqs(t, q, whole, free); !slices.Equal(got, want) {
				t.Errorf("%s, after %d: the bounded read gives %d events, the whole one %d", eng, after, len(got), len(want))
			}
			if after != head-500 {
				continue
			}
			if len(got) != 50 {
				t.Errorf("%s: %d events after %d, want 50", eng, len(got), after)
			}
			plan := explained(t, q, eng, stmt, args)
			t.Logf("%s, 500 events after the cursor:\n%s\n\nwith no bound:\n%s", eng, plan, explained(t, q, eng, whole, free))
			byKey := regexp.MustCompile(`event_audience(_1)? \(workspace_id=\? AND party=\? AND seq>\? AND seq<\?\)|event_audience_pkey[\s\S]*Index Cond: \(\(workspace_id = [^)]*\) AND \(party = ANY [\s\S]*\(seq > [\s\S]*\(seq <= `)
			walks := regexp.MustCompile(`SCAN (event|event_audience)\b|Seq Scan on event`)
			if !byKey.MatchString(plan) || walks.MatchString(plan) {
				t.Errorf("%s: the page does not read its audience by event_audience's key between its bounds:\n%s", eng, plan)
			}
		}
	})
}
