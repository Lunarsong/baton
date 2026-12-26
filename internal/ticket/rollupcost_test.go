package ticket_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// rollupReads counts the statements an arc's rollup makes.
type rollupReads struct {
	store.Queryer
	n *int
}

func (c rollupReads) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	*c.n++
	return c.Queryer.QueryContext(ctx, q, args...)
}

func (c rollupReads) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	*c.n++
	return c.Queryer.QueryRowContext(ctx, q, args...)
}

// blockedArc makes an arc in building with n tickets, each held by a
// decision asked of dev-1 and every second one by one asked of lead too,
// at every urgency in turn.
func (w *world) blockedArc(title string, n int) string {
	w.t.Helper()
	arc := w.arcIn("building", title)
	urgencies := []string{"low", "normal", "high", "normal", "urgent"}
	for i := range n {
		kid := w.child(arc, fmt.Sprintf("%s, part %03d", title, i))
		w.holding(kid, "dev-1", urgencies[i%len(urgencies)], nil)
		if i%2 == 1 {
			w.holding(kid, "lead", urgencies[(i+2)%len(urgencies)], nil)
		}
	}
	return arc
}

// otherWaits adds n rounds of tickets to arc, each round one held by a
// question to lead, one by lead, one by a role, one by a ticket and one by
// an approval.
func (w *world) otherWaits(arc string, n int) {
	w.t.Helper()
	outside := w.create(w.lead, apitest.PA, body{"title": "Payments page copy"})
	for range n {
		for _, kind := range []string{"question", "actor", "role", "ticket", "approval"} {
			kid := w.child(arc, "Waits on a "+kind)
			target := map[string]string{"actor": "lead", "role": "owner", "ticket": outside}[kind]
			switch kind {
			case "approval":
				w.walk(w.lead, kid, "awaiting-approval")
				continue
			case "question":
				target = w.appendEntry(w.lead, outside, body{"type": "question", "body": "Which page does the email link?",
					"fields": body{"addressee": "lead"}}).Entry.ID
			}
			w.lead.Call("wait.add", apitest.P{"key": kid}, body{"idempotency_key": "rollup-" + kid, "kind": kind, "target": target,
				"reason": "The page waits on it."}).WantStatus(w.t, http.StatusCreated)
		}
	}
}

// readRollup reads arc's rollup as lead, and says how many statements it
// took and how long.
func (w *world) readRollup(arc string) (*api.ArcRollup, int, time.Duration) {
	w.t.Helper()
	lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
	n, q := 0, w.Store().R
	start := time.Now()
	got, err := ticket.ArcRollup(core.WithClock(context.Background(), w.Clock), q, rollupReads{q, &n}, w.WS(apitest.PA), w.Clock.NowMs(), lead, arc)
	took := time.Since(start)
	if err != nil {
		w.t.Fatal(err)
	}
	return got, n, took
}

// TestRollupStatements: an arc's rollup makes as many statements with
// twelve tickets held by decisions as with two, whoever they ask, and with
// four held by each other kind of wait as with one.
func TestRollupStatements(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		few, many := w.blockedArc("Checkout redesign", 2), w.blockedArc("Refunds redesign", 12)
		w.otherWaits(few, 1)
		w.otherWaits(many, 4)
		_, a, _ := w.readRollup(few)
		got, b, _ := w.readRollup(many)
		if len(got.Blocked)+got.BlockedCount != 32 {
			t.Fatalf("rollup %+v; want 32 blocked", got)
		}
		t.Logf("%s: %d statements with every kind of wait", engine, b)
		if a != b {
			t.Errorf("%d statements with 7 blocked tickets, %d with 32; want the same", a, b)
		}
	})
}

// keptAll keeps each statement a read makes, those of one row too.
type keptAll struct{ keptReads }

func (r keptAll) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	*r.kept = append(*r.kept, append([]any{q}, args...))
	return r.Queryer.QueryRowContext(ctx, q, args...)
}

// everyEvent is a plan step, SQLite's or PostgreSQL's, that reads every event
// of a workspace.
var everyEvent = regexp.MustCompile(`USING (COVERING )?INDEX (event_\w+|sqlite_autoindex_event_1) \(workspace_id=\?\)|SCAN (e|event)\b|Seq Scan on event\b` +
	`|(using|on) event_\w+ .*\n\s*Index Cond: \(workspace_id = \S+\)\n`)

// TestRollupReadsNoStream: no statement of an arc's rollup reads every event
// of the workspace. The Board and Arcs read each arc of a workspace so, and
// again after its events. SQLite plans with no statistics; PostgreSQL by
// those of a workspace of many tickets (manyMore).
func TestRollupReadsNoStream(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.blockedArc("Checkout redesign", 2)
		w.otherWaits(arc, 1)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		q := w.Store().R
		var kept [][]any
		if _, err := ticket.ArcRollup(core.WithClock(context.Background(), w.Clock), q, keptAll{keptReads{q, &kept}}, w.WS(apitest.PA), w.Clock.NowMs(), lead, arc); err != nil {
			t.Fatal(err)
		}
		tx, err := w.Store().W.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		explain, byObject := "EXPLAIN QUERY PLAN ", regexp.MustCompile(`INDEX event_object \(workspace_id=\? AND object_id=\?`)
		if engine == store.Postgres {
			manyMore(t, w, tx)
			explain, byObject = "EXPLAIN ", regexp.MustCompile(`(using|on) event_object\b.*\n\s*Index Cond: \(.*\(object_id = `)
		}
		events := 0
		for _, k := range kept {
			rows, err := tx.QueryContext(context.Background(), explain+k[0].(string), k[1:]...)
			if err != nil {
				t.Fatal(err)
			}
			plan := ""
			for rows.Next() {
				var id, parent, unused int
				var step string
				into := []any{&id, &parent, &unused, &step}
				if engine == store.Postgres {
					into = into[3:]
				}
				if err := rows.Scan(into...); err != nil {
					t.Fatal(err)
				}
				plan += step + "\n"
			}
			rows.Close()
			if byObject.MatchString(plan) {
				events++
			}
			if step := everyEvent.FindString(plan); step != "" {
				t.Errorf("an arc's rollup reads every event of its workspace (%s):\n%s\nits plan:\n%s", step, k[0], plan)
			}
		}
		if events == 0 {
			t.Errorf("none of the rollup's %d statements finds events by what they name", len(kept))
		}
	})
}

// TestRollupCost measures an arc's rollup, and ticket.get of the arc, with
// 6 blocked tickets held by 9 decisions and with 200 held by 300. It runs
// only with BATON_MEASURE=1; it asserts nothing but the fixture. A
// guardtest build with rollup_reader_decision off measures it without the
// reads of what is the reader's.
func TestRollupCost(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure an arc's rollup at 200 blocked tickets")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		sizes := []int{6, 200}
		var arcs []string
		for _, n := range sizes {
			arcs = append(arcs, w.blockedArc(fmt.Sprintf("Checkout redesign %d", n), n))
		}
		testenv.Analyze(t, w.Store())
		ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
		for j, n := range sizes {
			var alone, whole []float64
			stmts := 0
			for i := range 43 {
				got, made, took := w.readRollup(arcs[j])
				if len(got.Blocked)+got.BlockedCount != n {
					t.Fatalf("rollup %+v; want %d blocked", got, n)
				}
				t0 := time.Now()
				w.lead.Call("ticket.get", apitest.P{"key": arcs[j]}, nil).WantStatus(t, http.StatusOK)
				if i >= 3 {
					alone, whole = append(alone, ms(took)), append(whole, ms(time.Since(t0)))
				}
				stmts = made
			}
			slices.Sort(alone)
			slices.Sort(whole)
			t.Logf("%s: %d blocked tickets, %d decisions: the rollup %d statements; median %.1f ms, least %.1f; ticket.get median %.1f ms, least %.1f",
				engine, n, n+n/2, stmts, alone[len(alone)/2], alone[0], whole[len(whole)/2], whole[0])
		}
	})
}

// TestProjectsListCost measures the Projects list's reads of thirty arcs,
// one ticket.get each, with ten blocked tickets apiece: held by decisions
// alone, and by every kind of wait. It runs only with BATON_MEASURE=1 and
// asserts nothing but the fixture; a guardtest build with
// rollup_reader_decision off measures it without the reads of what is the
// reader's.
func TestProjectsListCost(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure the Projects list at 30 arcs")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		sets := map[string][]string{}
		names := []string{"decisions alone", "every kind of wait"}
		for i := range 30 {
			sets[names[0]] = append(sets[names[0]], w.blockedArc(fmt.Sprintf("Checkout redesign %d", i), 10))
			mixed := w.blockedArc(fmt.Sprintf("Refunds redesign %d", i), 5)
			w.otherWaits(mixed, 1)
			sets[names[1]] = append(sets[names[1]], mixed)
		}
		testenv.Analyze(t, w.Store())
		for _, name := range names {
			var whole []float64
			stmts := 0
			for i := range 13 {
				stmts = 0
				for _, arc := range sets[name] {
					got, made, _ := w.readRollup(arc)
					if len(got.Blocked)+got.BlockedCount != 10 {
						t.Fatalf("rollup %+v; want 10 blocked", got)
					}
					stmts += made
				}
				start := time.Now()
				for _, arc := range sets[name] {
					w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK)
				}
				if i >= 3 {
					whole = append(whole, float64(time.Since(start).Microseconds())/1000)
				}
			}
			slices.Sort(whole)
			t.Logf("%s: 30 arcs, %s: the rollups %d statements; 30 ticket.get one after another median %.0f ms, least %.0f", engine, name, stmts, whole[len(whole)/2], whole[0])
		}
	})
}
