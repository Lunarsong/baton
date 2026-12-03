package needs_test

import (
	"context"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestFixedByCost measures the fixed_by Check source's cost on needs.get
// (R455) at 10,000 tickets in PA, 5,000 of them each fixed by one of the
// other 5,000. First every link is 60 days old and both its tickets are
// done, so none is due; then 100 of the fixed tickets are open, assigned
// to no one (so each row reads the admins), their fixers done an hour ago.
// Each phase logs ticket.FixedByCheck's p50, p95 and max over 20 reads
// after 3 warm-ups, as needs.get calls it for the lead, its rows, and
// needs.get's whole p50 and p95 beside. The rows go in through SQL, which
// no event records, so it runs no world check. It runs only with
// BATON_MEASURE=1; it records and asserts nothing but the fixture's rows.
func TestFixedByCost(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure the fixed_by source's cost")
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		const n, links, due = 10000, 5000, 100
		w := newWorld(t, eng)
		ctx, st, ws := context.Background(), w.Store(), w.WS(apitest.PA)
		w.ticket(apitest.PA, "The fixture's type")
		var typ string
		var last int64
		if err := st.R.QueryRowContext(ctx, "SELECT type, number FROM ticket WHERE workspace_id = ? ORDER BY number DESC LIMIT 1", ws).Scan(&typ, &last); err != nil {
			t.Fatal(err)
		}
		lead, now := w.ActorID(apitest.LeadHandle), w.Clock.NowMs()
		old := now - (60 * 24 * time.Hour).Milliseconds()
		start := time.Now()
		tx, err := st.W.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		exec := func(q string, args ...any) {
			if _, err := tx.ExecContext(ctx, q, args...); err != nil {
				tx.Rollback()
				t.Fatalf("%s: %v", q, err)
			}
		}
		ids := make([]string, n)
		for i := range ids {
			ids[i] = clock.NewID(clock.TicketPrefix)
			exec(`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields, state_entered_at, updated_seq,
				state_entered_seq, version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, 'done', '', '{}', ?, 0, 0, 1, ?, ?, ?, ?)`,
				ids[i], ws, last+1+int64(i), typ, fmt.Sprintf("Fixture ticket %05d", i), old, old, lead, old, lead)
			exec(`INSERT INTO summary (workspace_id, ticket_id, version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, 1, ?, ?, ?, ?)`,
				ws, ids[i], old, lead, old, lead)
		}
		for i := range links {
			exec(`INSERT INTO link (id, workspace_id, ticket_id, kind, target_ticket_id, created_seq, version, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, 0, 1, ?, ?, ?, ?)`, fmt.Sprintf("l_fixedbycost%05d", i), ws, ids[i], api.LinkFixedBy, ids[links+i], old, lead, old, lead)
		}
		exec("UPDATE workspace SET next_ticket_no = ? WHERE id = ?", last+1+int64(n), ws)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		testenv.Analyze(t, st)
		t.Logf("fixed_by cost %s: %d tickets and %d links in %s", eng, n, links, time.Since(start).Round(time.Millisecond))
		since := api.CheckCursor{At: now - (api.CheckDays * 24 * time.Hour).Milliseconds()}
		measure := func(phase string, want int) {
			var direct, whole []time.Duration
			rows := 0
			for i := range 23 {
				t0 := time.Now()
				got, err := ticket.FixedByCheck(ctx, st.R, lead, []int64{ws}, since, true)
				d := time.Since(t0)
				if err != nil {
					t.Fatal(err)
				}
				rows = len(got)
				t0 = time.Now()
				needs(t, w.lead, nil)
				dn := time.Since(t0)
				if i >= 3 {
					direct, whole = append(direct, d), append(whole, dn)
				}
			}
			if rows != want {
				t.Fatalf("%s: FixedByCheck lists %d rows; want %d", phase, rows, want)
			}
			t.Logf("fixed_by cost %s, %s: %d rows; FixedByCheck p50 %s p95 %s max %s; needs.get p50 %s p95 %s", eng, phase, rows,
				nearestRank(direct, 50), nearestRank(direct, 95), nearestRank(direct, 100), nearestRank(whole, 50), nearestRank(whole, 95))
		}
		measure("none due", 0)
		for i := range due {
			if _, err := st.W.ExecContext(ctx, "UPDATE ticket SET state = 'ready', state_entered_at = ? WHERE workspace_id = ? AND id = ?", now, ws, ids[i]); err != nil {
				t.Fatal(err)
			}
			if _, err := st.W.ExecContext(ctx, "UPDATE ticket SET state_entered_at = ? WHERE workspace_id = ? AND id = ?", now-time.Hour.Milliseconds(), ws, ids[links+i]); err != nil {
				t.Fatal(err)
			}
		}
		testenv.Analyze(t, st)
		measure(fmt.Sprintf("%d due", due), due)
	})
}

// nearestRank is the p-th percentile of ds, by nearest rank.
func nearestRank(ds []time.Duration, p int) time.Duration {
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(a, b int) bool { return s[a] < s[b] })
	i := (p*len(s) + 99) / 100
	if i < 1 {
		i = 1
	}
	return s[i-1].Round(10 * time.Microsecond)
}
