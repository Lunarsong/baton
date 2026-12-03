package needs_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// planReads is a store.Queryer that keeps the statements it reads rows
// with, and their arguments.
type planReads struct {
	store.Queryer
	stmts []string
	args  [][]any
}

func (p *planReads) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	p.stmts, p.args = append(p.stmts, query), append(p.args, args)
	return p.Queryer.QueryContext(ctx, query, args...)
}

// logWaitPlan logs the engine's plan for You asked's read of its rows'
// open waits.
func logWaitPlan(t *testing.T, w *world, eng store.Engine) {
	ctx := context.Background()
	pr := &planReads{Queryer: w.Store().R}
	p := api.Party{Kind: "actor", Actor: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Human: true,
		Workspaces: []int64{w.WS(apitest.PA)}}
	if _, err := decision.AskedOf(ctx, pr, p); err != nil {
		t.Fatal(err)
	}
	for i, s := range pr.stmts {
		if !strings.Contains(s, "FROM wait w") {
			continue
		}
		plan := queryPlan(t, w.Store().R, eng, s, pr.args[i])
		t.Logf("%s: You asked's wait read over %d targets, its plan:\n%s", eng, len(pr.args[i])-2, strings.Join(plan, "\n"))
	}
}

// queryPlan is the engine's plan for the statement with its arguments, a
// line a step: EXPLAIN QUERY PLAN's detail on SQLite, EXPLAIN's on
// PostgreSQL.
func queryPlan(t *testing.T, q store.Queryer, eng store.Engine, stmt string, args []any) []string {
	t.Helper()
	explain := "EXPLAIN "
	if eng == store.SQLite {
		explain = "EXPLAIN QUERY PLAN "
	}
	rows, err := q.QueryContext(context.Background(), explain+stmt, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var plan []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for j := range vals {
			ptrs[j] = &vals[j]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, fmt.Sprint(vals[len(vals)-1]))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return plan
}

// TestNeedsPartTimes times needs.get's parts (R225) on a world at the write
// limits: lead is owed 200 decisions, 20 approvals and 20 questions, has
// asked pat 200 decisions, and answers for impl-1, which answered 200;
// every decision's question, context and six options at their limits. It
// logs each part's median over 20 reads, whole and counts alone, and the
// plan of You asked's wait read. On demand:
//
//	BATON_NEEDS_TIMES=1 go test -run TestNeedsPartTimes -v ./internal/needs
func TestNeedsPartTimes(t *testing.T) {
	if os.Getenv("BATON_NEEDS_TIMES") == "" {
		t.Skip("times needs.get's parts on demand: BATON_NEEDS_TIMES=1")
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		var options []any
		for _, k := range []string{"A", "B", "C", "D", "E", "F"} {
			options = append(options, body{"key": k, "label": strings.Repeat(k, 80), "explanation": strings.Repeat("e", 300), "trade_off": strings.Repeat("t", 200)})
		}
		raise := func(c *apitest.Client, to string) string {
			b := body{"idempotency_key": w.key("times:raise"), "kind": "technical", "addressee": to,
				"question": strings.Repeat("q", 299) + "?", "options": options, "fields": body{"context": strings.Repeat("c", 4096)},
				"recommendation": body{"option": "A", "reason": strings.Repeat("r", 200)}}
			var out struct {
				Decision struct{ Key string } `json:"decision"`
			}
			c.Call("decision.raise", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Decision.Key
		}
		start := time.Now()
		for range 200 {
			raise(w.impl, apitest.LeadHandle)
			raise(w.lead, "pat")
			w.answer(w.impl, raise(w.pat, "impl-1"))
		}
		for i := range 20 {
			w.awaitingApproval(apitest.PA, fmt.Sprintf("%03d %s", i, strings.Repeat("t", 196)))
			w.ask(w.impl, w.ticket(apitest.PA, strings.Repeat("a", 200)), apitest.LeadHandle)
		}
		testenv.Analyze(t, w.Store())
		whole := needs(t, w.lead, nil)
		t.Logf("%s: the world in %v; counts %+v", eng, time.Since(start).Round(time.Millisecond), whole.Counts)
		starts := needspkg.PartStarts(t)
		for _, q := range []url.Values{nil, {"fields": {"counts"}}} {
			byPart := map[string][]time.Duration{}
			for i := range 23 {
				t0 := time.Now()
				needs(t, w.lead, q)
				end := time.Now()
				got := starts()
				if i < 3 {
					continue // warm-up
				}
				byPart["read"] = append(byPart["read"], end.Sub(t0))
				byPart["before"] = append(byPart["before"], got[0].At.Sub(t0))
				for j, s := range got {
					next := end
					if j+1 < len(got) {
						next = got[j+1].At
					}
					byPart[s.Part] = append(byPart[s.Part], next.Sub(s.At))
				}
			}
			var line []string
			for _, p := range []string{"read", "before", "owed", "asked", "check"} {
				d := byPart[p]
				sort.Slice(d, func(a, b int) bool { return d[a] < d[b] })
				line = append(line, fmt.Sprintf("%s %.1f ms", p, float64(d[len(d)/2].Microseconds())/1000))
			}
			t.Logf("%s, %v: medians of 20: %s", eng, q, strings.Join(line, ", "))
		}
		logWaitPlan(t, w, eng)
	})
}
