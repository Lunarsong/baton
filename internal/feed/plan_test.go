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

		// A coordinator that answers for people reads two parts: its own
		// audience, and the questions asked of any person.
		// SQLite reads as a server runs it, with no statistics; PostgreSQL
		// gathers its own.
		if eng == store.Postgres {
			exec(`ANALYZE`)
		}
		for _, coordinator := range []bool{false, true} {
			parts := 1
			if coordinator {
				parts = 2
				w.StoreConfig(apitest.PA, func(cfg map[string]any) {
					cfg["coordinators"] = map[string]any{"agents": []any{"impl-1"}, "powers": map[string]any{"questions": true}}
				})
			}
			head := first + many
			for _, after := range []int64{first, first + many/2, head - 500, head - 1, head} {
				stmt, args, err := feed.AddressedPage(ctx, q, me, ws, after, head, 50)
				if err != nil {
					t.Fatal(err)
				}
				if n := strings.Count(stmt, "seq > ? AND"); n != 1+parts {
					t.Fatalf("%s: %d of the audience's %d parts are bounded:\n%s", eng, n-1, parts, stmt)
				}
				got := pageSeqs(t, q, stmt, args)
				// The same read of the whole audience: its parts' bounds,
				// after the page's own and the two parties, opened wide.
				whole := slices.Clone(args)
				for _, at := range []int{6, 10}[:parts] {
					whole[at], whole[at+1] = int64(0), int64(1)<<60
				}
				if want := pageSeqs(t, q, stmt, whole); !slices.Equal(got, want) {
					t.Errorf("%s, after %d: the bounded read gives %d events, the whole one %d", eng, after, len(got), len(want))
				}
				if after != head-500 {
					continue
				}
				if want := map[bool]int{false: 50, true: 51}[coordinator]; len(got) != want {
					t.Errorf("%s: %d events after %d, want %d", eng, len(got), after, want)
				}
				plan := explained(t, q, eng, stmt, args)
				t.Logf("%s, coordinator %v, 500 events after the cursor:\n%s", eng, coordinator, plan)
				byKey := regexp.MustCompile(`event_audience(_1)? \(workspace_id=\? AND party=\? AND seq>\? AND seq<\?\)|Index Cond: \(\(workspace_id = [^)]*\) AND \(party = .*\(seq > .*\(seq <= `)
				walks := regexp.MustCompile(`SCAN (event|event_audience|q|x)\b|Seq Scan on event|SEARCH x USING INDEX \S+ \(workspace_id=\? AND seq>|event_type \(workspace_id=\? AND type=\?\)`)
				if len(byKey.FindAllString(plan, -1)) != parts || walks.MatchString(plan) {
					t.Errorf("%s: the page does not read its audience by event_audience's key between its bounds:\n%s", eng, plan)
				}
			}
		}
	})
}
