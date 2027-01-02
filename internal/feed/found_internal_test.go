package feed

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFoundByIndex (BAT-338): a page of a decision's events, or of some
// types alone, of event.read and event.list, holds the events a walk of the workspace would find, in
// either order and within the same bounds; and on SQLite, which keeps no
// statistics, it finds them by event_object and event_type and walks no
// other events. A page of a ticket's events starts where the ticket was made.
func TestFoundByIndex(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.Open(t, eng)
		ex := func(q string, a ...any) {
			t.Helper()
			if _, err := st.W.ExecContext(ctx, q, a...); err != nil {
				t.Fatal(err)
			}
		}
		const hour = 3600_000
		ex(`INSERT INTO workspace (id, key, name, config, config_version, next_ticket_no, created_at, created_by, updated_at, updated_by) VALUES (1, 'PA', 'A', '{}', 1, 1, 1, 's', 1, 's')`)
		ex(`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, state_entered_at, updated_seq, created_at, created_by, updated_at, updated_by)
			VALUES ('t_1', 1, 7, 'task', 'T', 'ready', 'low', 1, 120, ?, 'a', 1, 'a')`, 90*hour)
		type ev struct {
			seq     int64
			typ, id string
		}
		var all []ev
		for i := int64(1); i <= 120; i++ {
			e := ev{i, []string{"entry.appended", "entry.appended", "config.changed", "decision.raised", "entry.appended", "decision.answered", "member.added"}[i*i%7], fmt.Sprint("d_", i%9)}
			kind := "entry"
			if e.typ[0] == 'd' {
				kind = "decision"
			}
			all = append(all, e)
			ex(`INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash)
				VALUES (1, ?, ?, 'a', 'agent', '{}', ?, ?, ?, 1, '{}', '', '', '')`, e.seq, e.seq*hour, e.typ, kind, e.id)
		}
		page := func(r store.Queryer, text string, args []any) (got []int64) {
			t.Helper()
			rows, err := r.QueryContext(ctx, text, args...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var seq, at, v int64
				var s [8]string
				if err := rows.Scan(&seq, &at, &s[0], &s[1], &s[2], &s[3], &v, &s[4], &s[5], &s[6], &s[7]); err != nil {
					t.Fatal(err)
				}
				got = append(got, seq)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			return got
		}
		for name, x := range map[string]struct {
			fl    filter
			index string
		}{
			"one type":   {filter{types: []string{"config.changed"}}, "event_type"},
			"a decision": {filter{decisionKey: "PA-D1", decisionID: "d_4", decisionWS: "PA", decisionWSID: 1}, "event_object"},
			"some types": {filter{types: []string{"decision.raised", "entry.appended", "member.added", "decision.raised"}}, "event_type"},
		} {
			for _, newest := range []bool{false, true} {
				for _, limit := range []int{2, 200} {
					for _, b := range [][2]int64{{0, 120}, {40, 97}, {120, 120}} {
						q := &query{filter: x.fl, limit: limit, newest: newest}
						var want []int64
						for _, e := range all {
							if e.seq > b[0] && e.seq <= b[1] && (slices.Contains(x.fl.types, e.typ) || e.id == x.fl.decisionID && e.typ[0] == 'd') {
								want = append(want, e.seq)
							}
						}
						if newest {
							slices.Reverse(want)
						}
						want = want[:min(len(want), limit+1)]
						for _, op := range []string{"event.read", "event.list"} {
							text, args := q.sql(1, b[0], b[1], "", addressees{})
							if op == "event.list" {
								if newest {
									continue // event.list reads on, never back.
								}
								text, args = (&listQuery{filter: x.fl, limit: limit}).sql(1, b[0], b[1], "", addressees{})
							}
							r := store.Queryer(st.R)
							p := &testenv.Planned{Queryer: st.R, T: t}
							if eng == store.SQLite {
								r = p
							}
							if got := page(r, text, args); !slices.Equal(got, want) {
								t.Errorf("%s: %s, newest %v, limit %d, after %d to %d: %v; want %v", op, name, newest, limit, b[0], b[1], got, want)
							}
							if eng == store.SQLite {
								p.Want(`USING COVERING INDEX `+x.index+` `, `^SCAN event\b|INDEX sqlite_autoindex_event_1 \(workspace_id=\?( AND seq[<>]\?)*\)`)
							}
						}
					}
				}
			}
		}
		q := &query{ticketKey: "PA-7", limit: 50}
		if err := q.findTicket(ctx, st.R, 1); err != nil || q.ticketID != "t_1" {
			t.Fatal(q.ticketID, err)
		}
		if _, args := q.sql(1, 0, 120, "", addressees{}); args[1].(int64) < 80 || args[1].(int64) >= 90 {
			t.Errorf("a page of the ticket made at event 90 starts after event %v; want from just before it", args[1])
		}
		if _, args := q.sql(1, 100, 120, "", addressees{}); args[1].(int64) != 100 {
			t.Errorf("a page after event 100 starts after %v", args[1])
		}
	})
}
