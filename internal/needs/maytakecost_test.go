package needs_test

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestMayTakeCost measures what may_take costs lead's needs.get at 200
// rows of its own: 100 decisions, 60 proposals of a Won't fix and 40
// approvals, all in PA. It reads them with no coordinator named, then with
// one, two and four, on the default powers, so every row names each. Each
// phase logs p50, p95 and max over 20 reads after 3 warm-ups: mayTake
// alone, in a read transaction as needs.get calls it, the read of the owed
// rows before it, and needs.get whole beside, and the statements a read
// makes, which other load does not change. It runs only with
// BATON_MEASURE=1; it asserts nothing but the fixture's rows and that each
// names an agent exactly when a coordinator is named.
func TestMayTakeCost(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure may_take's cost")
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		want := map[string]int{"decision": 100, "proposal": 60, "approval": 40}
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		ctx, st := context.Background(), w.Store()
		var coords []any
		for i := range 4 {
			h := fmt.Sprintf("coord-of-day-%d", i+1)
			w.Agent(h, fmt.Sprintf("box-m%d", i+1), "planner", apitest.WithScopes("read", "write", "decide", "propose"))
			coords = append(coords, h)
		}
		start := time.Now()
		for range want["decision"] {
			w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		}
		for i := range want["proposal"] {
			s.propose(w.coord, w.ticket(apitest.PA, fmt.Sprintf("Old coupon banner %02d", i)))
		}
		for i := range want["approval"] {
			w.awaitingApproval(apitest.PA, fmt.Sprintf("Round invoice totals %02d", i))
		}
		testenv.Analyze(t, st)
		t.Logf("may_take cost %s: fixture %v in %s", eng, want, time.Since(start).Round(time.Millisecond))

		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		stmts := map[string]int{}
		read := func() needspkg.MayTakeRead {
			var opts *sql.TxOptions
			if eng == store.Postgres {
				opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
			}
			tx, err := st.R.BeginTx(ctx, opts)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			got, err := needspkg.MayTakeReads(core.WithClock(ctx, w.Clock), counted{tx, stmts}, lead, w.Clock.NowMs())
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, n := range []int{0, 1, 2, 4} {
			w.editConfig(func(c map[string]any) {
				delete(c, "coordinators")
				if n > 0 {
					c["coordinators"] = body{"agents": coords[:n]}
				}
			})
			var took, owed, whole []time.Duration
			clear(stmts)
			for i := range 23 {
				got := read()
				taken := want
				if n == 0 {
					taken = map[string]int{}
				}
				if !maps.Equal(got.Rows, want) || !maps.Equal(got.Taken, taken) {
					t.Fatalf("%d coordinators: rows %v, naming an agent %v; want %v, %v", n, got.Rows, got.Taken, want, taken)
				}
				t0 := time.Now()
				w.lead.Call("needs.get", nil, nil).WantStatus(t, 200)
				d := time.Since(t0)
				if i >= 3 {
					took, owed, whole = append(took, got.Took), append(owed, got.Owed), append(whole, d)
				}
			}
			all := 0
			for _, c := range stmts {
				all += c
			}
			top := slices.SortedFunc(maps.Keys(stmts), func(a, b string) int { return stmts[b] - stmts[a] })
			t.Logf("may_take cost %s, %d coordinators: %d statements with the owed rows' own", eng, n, all/23)
			for _, q := range top[:min(6, len(top))] {
				t.Logf("  %d of %.150s", stmts[q]/23, strings.Join(strings.Fields(q), " "))
			}
			t.Logf("may_take cost %s, %d coordinators: mayTake p50 %s p95 %s max %s; owed rows p50 %s; needs.get p50 %s p95 %s", eng, n,
				nearestRank(took, 50), nearestRank(took, 95), nearestRank(took, 100), nearestRank(owed, 50), nearestRank(whole, 50), nearestRank(whole, 95))
		}
	})
}

// counted is a read transaction that counts its statements, by text.
type counted struct {
	store.Queryer
	n map[string]int
}

func (c counted) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n[q]++
	return c.Queryer.QueryContext(ctx, q, args...)
}

func (c counted) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n[q]++
	return c.Queryer.QueryRowContext(ctx, q, args...)
}

// TestMayTakeReadsNoRows: judging which agents may take a decision or a
// proposal reads none of the row's own words again: naming coordinators
// adds no read of a decision's looks or of who asked. Every row
// still names both. The coordinators' connections are one read for them
// all, and a coordinator with more connections costs no more statements.
func TestMayTakeReadsNoRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes := apitest.WithScopes("read", "write", "decide", "propose")
		w.Agent("lead-coord", "box-c", "planner", scopes)
		w.Agent("night-coord", "box-n", "dispatcher", scopes)
		for range 3 {
			w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
			s.propose(w.coord, w.ticket(apitest.PA, "Old coupon banner"))
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		all, conns := 0, 0
		read := func(want map[string]int) (looks, handles int) {
			n := map[string]int{}
			got, err := needspkg.MayTakeReads(core.WithClock(context.Background(), w.Clock), counted{w.Store().R, n}, lead, w.Clock.NowMs())
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got.Taken, want) {
				t.Fatalf("rows naming an agent %v, want %v", got.Taken, want)
			}
			all, conns = 0, 0
			for q, c := range n {
				all += c
				if strings.Contains(q, "c.kind = 'connection_token'") {
					conns += c
				}
			}
			return n["SELECT looks FROM decision WHERE workspace_id = ? AND id = ?"], n["SELECT handle FROM actor WHERE id = ?"]
		}
		looks, handles := read(map[string]int{})
		if looks != 3 {
			t.Fatalf("the owed rows read %d decisions' looks, want 3: has the statement changed?", looks)
		}
		s.name(nil)
		if l, h := read(map[string]int{"decision": 3, "proposal": 3}); l != looks || h != handles {
			t.Errorf("with 2 coordinators named: %d reads of looks and %d of a handle, want %d and %d as with none", l, h, looks, handles)
		}
		if conns != 1 {
			t.Errorf("with 2 coordinators named: %d reads of connections, want 1", conns)
		}
		was := all
		w.Agent("lead-coord", "box-c2", "planner", scopes)
		w.Agent("lead-coord", "box-c3", "planner", apitest.WithScopes("read"))
		if read(map[string]int{"decision": 3, "proposal": 3}); all != was {
			t.Errorf("with 3 connections of lead-coord: %d statements, want %d as with one", all, was)
		}

		// One more coordinator costs the same statements at 4 more
		// proposals, of moves, a restore and a step's change, as at 12.
		withArcs := apitest.WithScopes("read", "write", "decide", "propose", "arcs")
		var agents []string
		for _, h := range []string{"arcs-one", "arcs-two"} {
			w.Agent(h, "box-"+h, "planner", withArcs)
			agents = append(agents, h)
		}
		arcs := workflow.ArcWorkflowSeed()
		for i, tr := range arcs.Transitions {
			if tr.To == "to-shape" && slices.Contains(tr.From, "idea") {
				arcs.Transitions[i].Guards.AllowedRoles = []string{"planner"}
			}
		}
		// lead reads a role's move only while it holds the role.
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": apitest.LeadHandle}, body{"idempotency_key": w.key("role"),
			"expected_version": s.member(apitest.LeadHandle), "roles": []string{"owner", "planner"}}).WantStatus(t, http.StatusOK)
		more := func(n, rows int) (stmts int) {
			w.editConfig(func(c map[string]any) { c["coordinators"], c["arc_workflow"] = body{"agents": agents[:n]}, arcs })
			if rows == 0 {
				return 0
			}
			c := map[string]int{}
			got, err := needspkg.MayTakeReads(core.WithClock(context.Background(), w.Clock), counted{w.Store().R, c}, lead, w.Clock.NowMs())
			if err != nil {
				t.Fatal(err)
			}
			for key, names := range got.Names {
				if strings.HasPrefix(key, "proposal/") && len(names) != n {
					t.Fatalf("%s names %v, want %v", key, names, agents[:n])
				}
			}
			if got.Rows["proposal"] != rows {
				t.Fatalf("%d proposals' rows, want %d", got.Rows["proposal"], rows)
			}
			for _, k := range c {
				stmts += k
			}
			return stmts
		}
		more(1, 0) // the edge's role is stored with each proposal
		var extra []int
		for sets, add := range []int{1, 2} {
			for range add {
				shaped, gone, stepped := s.create("Gift cards", body{"type": "arc"}), s.create("Gift wrap", body{"type": "arc"}), s.create("Refunds", body{"type": "arc"})
				s.suggest(w.coord, "ticket.transition", map[string]string{"key": shaped}, body{"to": "to-shape", "expected_version": s.version(shaped)})
				s.suggest(w.coord, "arcs.move", nil, body{"moves": []body{{"key": shaped, "to": "to-shape", "expected_version": s.version(shaped)}}})
				s.try(w.lead, gone, "dropped", body{"reason": "No budget."}).WantStatus(t, http.StatusOK)
				s.suggest(w.coord, "ticket.transition", map[string]string{"key": gone}, body{"to": "idea", "reason": "It has a budget.", "expected_version": s.version(gone)})
				var it api.ItemAddOut
				w.lead.Call("item.add", apitest.P{"key": stepped}, body{"idempotency_key": w.key("step"), "text": "Shoppers see the balance", "done_when": "A shopper sees it",
					"owner": "role:planner"}).WantSuccess(t).JSON(t, &it)
				s.suggest(w.coord, "item.update", map[string]string{"key": stepped, "id": it.Item.ID}, body{"expected_version": 1, "fields": body{"text": "Shoppers see it on the page"}})
			}
			rows := 3 + 4*(1+2*sets)
			one, two := more(1, rows), more(2, rows)
			t.Logf("%d proposals: %d statements with one coordinator, %d with two", rows, one, two)
			extra = append(extra, two-one)
		}
		if extra[0] != extra[1] {
			t.Errorf("one more coordinator costs %v statements as the proposals grow, want the same", extra)
		}
	})
}
