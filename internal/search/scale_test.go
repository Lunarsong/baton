package search_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/search"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestScale measures, with BATON_SEARCH_SCALE entries of about 1 KB, ten a
// ticket: the fill's time and its longest hold of the write lock, what a
// note's copy costs inside the lock (at most 1 ms at p95), and the walk.
func TestScale(t *testing.T) {
	entries, _ := strconv.Atoi(os.Getenv("BATON_SEARCH_SCALE"))
	if entries == 0 {
		t.Skip("a measurement: set BATON_SEARCH_SCALE to a number of entries")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Failure", "summary": body{"goal": "It works"}})
		note := x.call("entry.append", k, body{"type": "note", "body": "Quince"})
		st, ws := x.w.Store(), x.w.WS(apitest.PA)
		rng := rand.New(rand.NewPCG(1, 2))
		text := func() string {
			var b strings.Builder
			for b.Len() < 1000 {
				fmt.Fprintf(&b, "w%dx ", int(rng.ExpFloat64()*3000))
			}
			return b.String() + "für"
		}
		tx, err := st.W.BeginTx(x.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		do := func(q string, args ...any) {
			if _, err := tx.ExecContext(x.ctx, q, args...); err != nil {
				t.Fatal(err)
			}
		}
		const same = "version, created_at, created_by, updated_at, updated_by"
		for i := range entries {
			id := fmt.Sprintf("t_%07d", i/10)
			if i%10 == 0 {
				do("INSERT INTO ticket (id, number, updated_seq, title, workspace_id, type, state, priority, fields, state_entered_at, state_entered_seq, "+same+
					") SELECT ?, ?, ?, ?, workspace_id, type, state, priority, fields, state_entered_at, state_entered_seq, "+same+
					" FROM ticket WHERE workspace_id = ? AND number = ?", id, i+1000, i+1000, "Ticket "+id, ws, k[3:])
				do("INSERT INTO search_fill (workspace_id, ticket_id) VALUES (?, ?)", ws, id)
			}
			do("INSERT INTO entry (id, ticket_id, body, workspace_id, type, fields, evidence, state, created_seq, author_id, author_kind, "+same+
				") SELECT ?, ?, ?, workspace_id, type, fields, evidence, state, created_seq, author_id, author_kind, "+same+" FROM entry WHERE id = ?",
				fmt.Sprintf("e_%07d", i), id, text(), note)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		n, err := search.Fill(x.ctx, st, true)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d entries, %d tickets filled beside other writes in %v", engine, entries, n, time.Since(t0))
		if engine == store.Postgres {
			x.exec("ANALYZE")
		}
		p := func(what string, most time.Duration, n int, f func(i int)) {
			var took []time.Duration
			for i := range n {
				t0 := time.Now()
				f(i)
				took = append(took, time.Since(t0))
			}
			slices.Sort(took)
			t.Logf("%s: %s: p50 %v, p95 %v, longest %v", engine, what, took[n/2], took[n*95/100], took[n-1])
			if most > 0 && took[n*95/100] > most {
				t.Errorf("%s: %s takes %v at p95; at most %v", engine, what, took[n*95/100], most)
			}
		}
		if tx, err = st.W.BeginTx(x.ctx, nil); err != nil {
			t.Fatal(err)
		}
		c := &core.Cmd{Ctx: x.ctx, Q: tx, WS: ws}
		do("DELETE FROM search_text WHERE place = 'entry' AND source_id LIKE 'e_%7'")
		p("a note's copy", time.Millisecond, min(500, entries/10), func(i int) {
			if err := search.Copy(c, ticket.TextEntry, fmt.Sprintf("t_%07d", i), fmt.Sprintf("e_%07d", i*10+7)); err != nil {
				t.Fatal(err)
			}
		})
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		for _, w := range []string{"w10x", "w20000x w3x", "20x", "nowhere"} {
			words := search.Words(w)
			args := []any{ws}
			for _, w := range words {
				args = append(args, search.Like(w))
			}
			p("the walk for "+w, 0, 20, func(int) {
				rows, err := st.R.QueryContext(x.ctx, search.Walk(len(words)), append(args, 11)...)
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
				}
				rows.Close()
			})
		}
	})
}
