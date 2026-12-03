package needs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// markedEvent is one event a command wrote with the as_coordinator mark:
// its seq, time, type and command_seq.
type markedEvent struct {
	seq, at, cmd int64
	typ          string
}

// headSeq is workspace ws's last event seq.
func headSeq(t *testing.T, w *world, ws string) int64 {
	t.Helper()
	var seq int64
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?`, w.WS(ws)).Scan(&seq); err != nil {
		t.Fatal(err)
	}
	return seq
}

// markedSince lists workspace ws's events after seq from that carry the
// as_coordinator mark, in order. An event without the mark that carries
// command_seq fails the test: the stamp is the mark's alone.
func markedSince(t *testing.T, w *world, ws string, from int64) []markedEvent {
	t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT seq, at, type, payload FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq`, w.WS(ws), from)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []markedEvent
	for rows.Next() {
		var e markedEvent
		var pl string
		if err := rows.Scan(&e.seq, &e.at, &e.typ, &pl); err != nil {
			t.Fatal(err)
		}
		var p struct {
			AsCoordinator bool  `json:"as_coordinator"`
			CommandSeq    int64 `json:"command_seq"`
		}
		if err := json.Unmarshal([]byte(pl), &p); err != nil {
			t.Fatal(err)
		}
		e.cmd = p.CommandSeq
		switch {
		case p.AsCoordinator:
			out = append(out, e)
		case strings.Contains(pl, `"command_seq"`):
			t.Errorf("unmarked event %d %s carries command_seq: %s", e.seq, e.typ, pl)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// actorWait adds a wait on ticket key owed by pat, as lead, and returns it.
func (w *world) actorWait(key string) api.WaitView {
	w.t.Helper()
	var added api.WaitAddOut
	w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "actor", "target": "pat", "reason": "Pat's sign-off."}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &added)
	var got api.WaitGetOut
	w.lead.Call("wait.get", apitest.P{"key": key, "id": added.Wait.ID}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
	return got.Wait
}

// TestDoneForYouOneCommand (the L2 review rulings, part 4): a coordinator's
// Won't fix of a ticket holding an open wait writes two marked events, the
// move and the wait's cancel (ticket closed), and makes one row: lead, an
// admin, and pat, who owed the wait, each see the move once, with reopen.
// Its Won't fix of a ticket awaiting approval satisfies the approval wait,
// which makes no row of its own: rev, who owed the approval, sees the move
// once.
func TestDoneForYouOneCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		rev := w.HumanWithRoles("rev", apitest.Member, []string{"reviewer"}, apitest.PA)
		w.approveRoles("reviewer")
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}, "powers": body{"pass_roles": true}}
		})
		held := w.ticket(apitest.PA, "Waiting on pat")
		w.move(w.lead, held, "ready", nil)
		w.actorWait(held)
		from := headSeq(t, w, apitest.PA)
		w.move(lc, held, "wont-fix", body{"idempotency_key": w.key("wf"), "fields": body{"wont_fix_reason": "A duplicate."}})
		got := markedSince(t, w, apitest.PA, from)
		if len(got) != 2 || got[0].typ != "ticket.transitioned" || got[1].typ != "wait.cancelled" {
			t.Fatalf("the Won't fix wrote marked events %+v, want the move and the wait's cancel", got)
		}
		if got[0].cmd != 0 || got[1].cmd != got[0].seq {
			t.Fatalf("the Won't fix's command_seq: move %d, cancel %d; want none, then the move's seq %d", got[0].cmd, got[1].cmd, got[0].seq)
		}
		// rev's own Won't fix of a ticket holding a wait is marked nowhere,
		// so its cancel carries no command_seq (markedSince fails on one).
		own := w.ticket(apitest.PA, "Waiting on pat too")
		w.move(w.lead, own, "ready", nil)
		w.actorWait(own)
		mine := headSeq(t, w, apitest.PA)
		w.move(rev, own, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate."}})
		if got := markedSince(t, w, apitest.PA, mine); len(got) != 0 {
			t.Fatalf("rev's own Won't fix wrote marked events %+v, want none", got)
		}
		for who, c := range map[string]*apitest.Client{"lead": w.lead, "pat": w.pat} {
			if rows := rowsOn(t, c, held); len(rows) != 1 || rows[0].Undo != "reopen" {
				t.Fatalf("%s sees Done for you %+v on %s, want the Won't fix once, with reopen", who, rows, held)
			}
		}

		key := w.awaitingApproval(apitest.PA, "Round invoice totals")
		w.move(lc, key, "wont-fix", body{"idempotency_key": w.key("drop"), "fields": body{"wont_fix_reason": "A duplicate."}})
		for who, c := range map[string]*apitest.Client{"lead": w.lead, "rev": rev} {
			if rows := rowsOn(t, c, key); len(rows) != 1 || rows[0].Undo != "reopen" {
				t.Fatalf("%s sees Done for you %+v on %s, want the Won't fix once, with reopen", who, rows, key)
			}
		}
		// The stamped payloads verify: their chain and every check's rebuild.
		w.Audit(t)
	})
}

// TestDoneForYouSameMillisecond (the L2 review rulings, part 4): two
// commands one coordinator makes in the same millisecond stay two rows.
// Its cancel of a wait on one ticket does not fold into its Won't fix of
// another ticket, made next at the same time.
func TestDoneForYouSameMillisecond(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}, "powers": body{"cancel_wait": true}}
		})
		waited := w.ticket(apitest.PA, "Waiting on pat")
		wt := w.actorWait(waited)
		closed := w.ticket(apitest.PA, "A duplicate")
		w.move(w.lead, closed, "ready", nil)
		from := headSeq(t, w, apitest.PA)
		lc.Call("wait.cancel", apitest.P{"key": waited, "id": wt.ID}, body{"idempotency_key": w.key("cancel"),
			"expected_version": wt.Version, "reason": "Nobody needs it."}).WantSuccess(t)
		w.move(lc, closed, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate."}})
		got := markedSince(t, w, apitest.PA, from)
		if len(got) != 2 || got[0].typ != "wait.cancelled" || got[1].typ != "ticket.transitioned" || got[0].at != got[1].at {
			t.Fatalf("the two commands wrote marked events %+v, want a cancel and a move in one millisecond", got)
		}
		if rows := rowsOn(t, w.lead, waited); len(rows) != 1 || rows[0].Undo != "ticket" {
			t.Fatalf("lead sees Done for you %+v on %s, want the cancel once", rows, waited)
		}
		if rows := rowsOn(t, w.lead, closed); len(rows) != 1 || rows[0].Undo != "reopen" {
			t.Fatalf("lead sees Done for you %+v on %s, want the Won't fix once", rows, closed)
		}
	})
}

// TestDoneForYouAnyHumanDecision (the L2 review rulings, part 2): a
// decision addressed to any_human is no one person's. A coordinator's
// answer to it shows in Done for you to lead, an admin, and to no other
// member, and tells no member.
func TestDoneForYouAnyHumanDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.editConfig(func(c map[string]any) { c["coordinators"] = body{"agents": []any{"lead-coord"}} })
		key := w.raise(w.impl, apitest.PA, "any_human", nil)
		w.answer(lc, key)
		count := func(c *apitest.Client) int {
			rows, _ := doneRows(t, c)
			n := 0
			for _, r := range rows {
				if r.Object == key {
					n++
				}
			}
			return n
		}
		if n := count(w.lead); n != 1 {
			t.Fatalf("lead, an admin, sees lead-coord's answer to %s %d times in Done for you, want once", key, n)
		}
		for who, c := range map[string]*apitest.Client{"ann": ann, "pat": w.pat} {
			if n := count(c); n != 0 {
				t.Fatalf("%s, a member, sees lead-coord's answer to %s, addressed to any_human, in Done for you", who, key)
			}
			for _, n := range notifications(t, c).Notifications {
				if n.Kind == "coordinator_acted" {
					t.Fatalf("%s is told %+v of an answer to a decision addressed to any_human", who, n)
				}
			}
		}
	})
}
