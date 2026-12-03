package similar_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/similar"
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

// TestRescoreSignalPlan (R456): Rescore reads the signals of the tickets
// written since the ranking by their ids. On SQLite its plan starts from
// those tickets' rows, by ticket_signal_ticket, and joins each one's
// ticket, never walking every row that shares a signal first; the CROSS
// JOIN in rank.go fixes that order. PostgreSQL's plan is logged.
func TestRescoreSignalPlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/giftcard.go"}
		x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close.", ErrorText: totalsPanic, Paths: paths})
		x.file(apitest.PA, filing{Title: "Gift card total wrong at checkout", Type: "bug", Goal: "The total is right.", ErrorText: totalsPanic, Paths: paths})
		x.index()
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		in := api.SimilarQuery{Text: "Gift card total wrong at checkout", Error: totalsPanic, Paths: paths, Limit: 1}
		rows, asOf, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		x.file(apitest.PA, filing{Title: "Totals panic again on gift cards", Type: "bug", Goal: "No panic.", ErrorText: totalsPanic, Paths: paths})
		pr := &planReads{Queryer: st.R}
		if _, err := similar.Rescore(&core.Cmd{Ctx: ctx, Q: pr, WS: ws}, in, rows, asOf); err != nil {
			t.Fatal(err)
		}
		read := 0
		for i, s := range pr.stmts {
			if !strings.Contains(s, "FROM ticket_signal s") || !strings.Contains(s, "s.ticket_id IN (") {
				continue
			}
			read++
			plan := queryPlan(t, st.R, engine, s, pr.args[i])
			t.Logf("%s: Rescore's signal read, its plan:\n%s", engine, strings.Join(plan, "\n"))
			if engine != store.SQLite {
				continue
			}
			var first string
			for _, l := range plan {
				if strings.HasPrefix(l, "SEARCH ") || strings.HasPrefix(l, "SCAN ") {
					first = l
					break
				}
			}
			if !strings.HasPrefix(first, "SEARCH s USING INDEX ticket_signal_ticket ") {
				t.Errorf("Rescore's signal read starts at %q, not the listed tickets' rows by ticket_signal_ticket:\n%s\nits plan:\n%s", first, s, strings.Join(plan, "\n"))
			}
		}
		if read == 0 {
			t.Fatalf("Rescore read no signals by ticket id; its reads:\n%s", strings.Join(pr.stmts, "\n"))
		}
	})
}
