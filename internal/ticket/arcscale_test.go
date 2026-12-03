package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadyAtScale measures ticket.list ready_for=me at 2,000 tickets with
// arcs nested three deep (arcs plan, ruling 8; R231): ten arcs, each with
// two smaller arcs, each with two more, and the rest of the 2,000 tickets
// ready under the forty deepest. The focus lists the ten top arcs, three
// in Now and seven in Next, so every ticket's walk climbs three arcs. One
// task is in review, with no assignee, and falls to the agent (R346), so
// the agent's read holds its review row (R358). It
// logs an agent's read, which the focus's ready filter judges, beside a
// person's, which it does not, and then an agent's claim.take whose
// reserved check looks through every ready ticket (R234), and, with two
// arcs paused, board.get and a move into a column with a WIP limit, which
// read the paused work (R245). It runs only
// with BATON_MEASURE=1, since the fixture's 2,000 creates take a while; it
// asserts no time.
func TestReadyAtScale(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure ready_for=me at 2,000 tickets")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		start := time.Now()
		var top []string
		n := 0
		arc := func(parent, title string) string {
			b := body{"type": "arc", "title": title}
			if parent != "" {
				b["parent"] = parent
			}
			k := w.create(w.lead, apitest.PA, b)
			w.setState(k, "building")
			n++
			return k
		}
		var deepest []string
		for i := range 10 {
			a := arc("", "Area "+strconv.Itoa(i))
			top = append(top, a)
			for j := range 2 {
				b := arc(a, "Part "+strconv.Itoa(j))
				for k := range 2 {
					deepest = append(deepest, arc(b, "Piece "+strconv.Itoa(k)))
				}
			}
		}
		var first, last string
		var moves []string // six tasks under top[0], which stays in Now
		for i := 0; n < 2000; i++ {
			k := w.child(deepest[i%len(deepest)], "Task "+strconv.Itoa(i))
			last = k
			if i == 0 {
				first = k
			} else if i%len(deepest) < 4 && len(moves) < 6 {
				moves = append(moves, k)
			}
			n++
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'ready' WHERE workspace_id = ? AND type <> 'arc'",
			w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		w.ReviewByOtherAs(t, apitest.PA, true)
		w.setState(last, "in-review")
		now, next := []body{}, []body{}
		for i, a := range top {
			if i < 3 {
				now = append(now, body{"arc": a})
			} else {
				next = append(next, body{"arc": a})
			}
		}
		w.changeFocus(body{"now": now, "next": next})
		t.Logf("fixture: %d tickets, %d arcs, in %v", n, 70, time.Since(start).Round(time.Millisecond))

		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		var rl api.TicketListOut
		impl.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &rl)
		if !slices.ContainsFunc(rl.Tickets, func(r api.TicketRow) bool { return r.Key == last }) {
			t.Fatalf("the agent's ready_for=me holds no review row for %s", last)
		}
		testenv.Analyze(t, w.Store())
		measure := func(c *apitest.Client) (ms []float64) {
			for i := range 6 {
				t0 := time.Now()
				c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).WantStatus(t, http.StatusOK)
				if i > 0 {
					ms = append(ms, float64(time.Since(t0).Microseconds())/1000)
				}
			}
			slices.Sort(ms)
			return ms
		}
		for _, c := range []struct {
			who string
			c   *apitest.Client
		}{{"agent", impl}, {"person", dev}} {
			ms := measure(c.c)
			t.Logf("ready_for=me, %s, %s: warm reads %v ms (median %.1f)", engine, c.who, ms, ms[len(ms)/2])
		}

		// An arc's rollup (R239): ticket.get of one of the forty deepest
		// arcs, each holding about 49 direct children, whose quiet reads
		// the latest event on the arc or a child.
		var rms []float64
		for i := range 6 {
			t0 := time.Now()
			if w.get(w.lead, deepest[0], nil).Rollup == nil {
				t.Fatalf("%s has no rollup", deepest[0])
			}
			if i > 0 {
				rms = append(rms, float64(time.Since(t0).Microseconds())/1000)
			}
		}
		slices.Sort(rms)
		t.Logf("ticket.get of an arc with %d children, %s: warm reads %v ms (median %.1f)", (n-70)/len(deepest), engine, rms, rms[len(rms)/2])

		// claim.take (R234): with Capacity 1, the first arc in Now at least
		// 0 beside an arc at least 1 with no work, the reserved check of each
		// claim under the first arc looks through every ready ticket for the
		// empty arc's work, finds none, and lets the claim stand.
		spare := arc("", "Spare")
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 1} })
		w.changeFocus(body{"now": []body{{"arc": top[0]}, {"arc": spare, "at_least": 1}}, "next": append(now[1:], next...)})
		var ms []float64
		for i := range 6 {
			t0 := time.Now()
			impl.Call("claim.take", apitest.P{"key": first}, body{}).WantSuccess(t)
			if i > 0 {
				ms = append(ms, float64(time.Since(t0).Microseconds())/1000)
			}
			impl.Call("claim.release", apitest.P{"key": first}, body{}).WantSuccess(t)
		}
		slices.Sort(ms)
		t.Logf("claim.take, %s, agent: warm takes %v ms (median %.1f)", engine, ms, ms[len(ms)/2])

		// Paused work (R245): with two of Now's three arcs paused, board.get,
		// which marks each card a pause holds and leaves it out of its
		// column's count, and a move into a column with a WIP limit, whose
		// count leaves paused tickets out, each read every ticket's nearest
		// arc and the focus's paused work.
		w.changeFocus(body{"now": []body{{"arc": top[0]}}, "paused": []body{{"arc": top[1]}, {"arc": top[2]}}, "next": next})
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["columns"] = map[string]any{"in-progress": map[string]any{"wip": 1000}}
		})
		var bms, mms []float64
		for i := range 6 {
			t0 := time.Now()
			w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
			if i > 0 {
				bms = append(bms, float64(time.Since(t0).Microseconds())/1000)
			}
		}
		for i, k := range moves {
			t0 := time.Now()
			w.move(w.lead, k, "in-progress", nil)
			if i > 0 {
				mms = append(mms, float64(time.Since(t0).Microseconds())/1000)
			}
		}
		slices.Sort(bms)
		slices.Sort(mms)
		t.Logf("board.get with paused work, %s: warm reads %v ms (median %.1f)", engine, bms, bms[len(bms)/2])
		t.Logf("a move into in-progress at a WIP limit, %s: warm moves %v ms (median %.1f)", engine, mms, mms[len(mms)/2])
	})
}
