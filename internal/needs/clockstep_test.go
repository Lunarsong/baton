package needs_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// fromStart answers store.SeqBefore with 0, so a read through it starts at
// its workspace's first event.
type fromStart struct{ store.Queryer }

func (f fromStart) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	if strings.Contains(q, "RECURSIVE b (pos, step)") {
		return f.Queryer.QueryRowContext(ctx, "SELECT CAST(0 AS BIGINT)")
	}
	return f.Queryer.QueryRowContext(ctx, q, args...)
}

// TestCheckAcrossClockSteps: a server whose clock was ahead by far more
// than store.SeqMargin, was set right, and later was behind, leaves no row
// out of Check, FYI and Finished: from each event's own time and the moment
// after, they hold what they hold when read from the workspace's first
// event. A stream's times stand still while its clock is behind them
// (core's setNow), so where the days start comes before every event of
// theirs.
func TestCheckAcrossClockSteps(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write"))
		w.SetConfig(apitest.PA, func(c map[string]any) { c["coordinators"] = body{"agents": []any{"lead-coord"}} })
		// Ahead by nine hours, set right, an hour on, behind by five, set right: a session lasts them all.
		for i, step := range []time.Duration{0, 9 * time.Hour, -9 * time.Hour, time.Hour, -5 * time.Hour, 5 * time.Hour} {
			w.Clock.Advance(step)
			for range 2 {
				w.Advance(time.Minute)
				w.answer(w.impl, w.raise(w.lead, apitest.PA, "impl-1", nil))
				key := w.ticket(apitest.PA, fmt.Sprintf("Export fails, step %d", i))
				w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Seen."}).
					WantStatus(t, http.StatusCreated)
				w.move(coord, w.ticket(apitest.PA, "A second export"), "wont-fix", body{"fields": body{"wont_fix_reason": "Out of scope."}})
				var made api.TicketCreateOut
				w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("PA:ticket"), "title": "Receipt shows the total",
					"summary": body{"goal": "The total is right."}, "assignees": []string{"lead"}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
				var on api.WaitAddOut
				w.impl.Call("wait.add", apitest.P{"key": made.Ticket.Key}, body{"idempotency_key": w.key("wait"), "reason": "Needed first.",
					"kind": "actor", "target": "pat"}).WantStatus(t, http.StatusCreated).JSON(t, &on)
				w.pat.Call("wait.close", apitest.P{"key": made.Ticket.Key, "id": on.Wait.ID}, body{"idempotency_key": w.key("close"),
					"expected_version": on.Wait.Version, "reason": "Confirmed."}).WantStatus(t, http.StatusOK)
			}
		}
		ctx, q := context.Background(), w.Store().R
		var times []int64
		rows, err := q.QueryContext(ctx, "SELECT DISTINCT at FROM event WHERE workspace_id = ? ORDER BY at", w.WS(apitest.PA))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var at int64
			if err := rows.Scan(&at); err != nil {
				t.Fatal(err)
			}
			times = append(times, at)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		most := map[string]int{}
		for _, at := range times {
			for _, days := range []int{api.CheckDays, api.ReplyDays} {
				for _, now := range []int64{at, at + 1} {
					now += (time.Duration(days) * 24 * time.Hour).Milliseconds()
					got, err := needspkg.CheckAndFinished(ctx, q, lead, now)
					if err != nil {
						t.Fatal(err)
					}
					want, err := needspkg.CheckAndFinished(ctx, fromStart{q}, lead, now)
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("read %d days after %d: %v; from the first event: %v", days, at, got, want)
					}
					for source, ids := range want {
						most[source] = max(most[source], len(ids))
					}
				}
			}
		}
		for _, source := range []string{"agent_answer", api.CheckReply, "wait_satisfied", "finished"} {
			if most[source] != 12 {
				t.Errorf("the world holds %d rows of %s; want the 12 made: %v", most[source], source, most)
			}
		}
	})
}
