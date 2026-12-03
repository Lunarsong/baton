package check_test

import (
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The idempotency checks follow a key's life (R449, R451; appendix A8): a
// key lasts core.IdemTTL, after which the same key is a new request and
// putIdem replaces the expired record. A key reused at least its life
// later, by an operation that records an event or by one that records
// none, leaves the earlier keyed event without a record, and the key's
// record made at least its life after that event; every rule holds. A key
// used twice within its life breaks them.

const (
	idemTwice    = "more than one effect for an idempotency key"
	idemNoRecord = "a keyed event without its idempotency record"
)

// idemResults runs the foundation's idempotency checks on q and returns
// each one's result by name.
func idemResults(q store.Queryer) map[string]error {
	out := map[string]error{}
	for _, c := range check.Foundation() {
		if c.Group == check.GroupIdempotency {
			out[c.Name] = c.Run(ctx, q)
		}
	}
	return out
}

// wantIdem checks each idempotency check's count of violations on q: the
// count want names, and zero for every check want leaves out.
func wantIdem(t *testing.T, q store.Queryer, want map[string]int64) {
	t.Helper()
	res := idemResults(q)
	for n := range want {
		if _, ok := res[n]; !ok {
			t.Fatalf("no idempotency check named %q", n)
		}
	}
	for n, err := range res {
		got := "0 found"
		if err != nil {
			got = err.Error()
		}
		if w := fmt.Sprintf("%d found", want[n]); got != w {
			t.Errorf("%s: %s, want %s", n, got, w)
		}
	}
}

// TestIdemKeyReusedAfterItsLife: the same ticket.create, key and body,
// sent again exactly the key's life later is a new request through the
// real command path: two tickets, two keyed events, and one record, which
// names the later event. Every check of the app, and baton audit verify,
// passes.
func TestIdemKeyReusedAfterItsLife(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		const key = "PA:idem:create"
		body := m{"idempotency_key": key, "title": "Checkout flow: wrong total"}
		var first, second api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body).WantStatus(t, http.StatusCreated).JSON(t, &first)
		w.Advance(core.IdemTTL)
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body).WantStatus(t, http.StatusCreated).JSON(t, &second)
		if first.Ticket.Key == second.Ticket.Key {
			t.Fatalf("the reuse replayed %s", first.Ticket.Key)
		}
		q := w.Store().R
		rows, err := q.QueryContext(ctx, "SELECT seq FROM event WHERE idempotency_key = ? ORDER BY seq", key)
		if err != nil {
			t.Fatal(err)
		}
		var seqs []int64
		for rows.Next() {
			var s int64
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			seqs = append(seqs, s)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		var rec int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM idempotency WHERE key = ?", key).Scan(&rec); err != nil {
			t.Fatal(err)
		}
		if len(seqs) != 2 || rec != seqs[1] {
			t.Fatalf("keyed events %v, record names %d: want two events and the later one's record", seqs, rec)
		}
		wantIdem(t, q, nil)
		w.Check(t)
		w.Audit(t)
	})
}

// TestIdemKeyReusedByAReadAfterItsLife: an agent's fyi.read with a key
// moves its FYI marker and records a keyed event; the same read sent again
// exactly the key's life later is a new request through the real command
// path that moves nothing and records no event, and its record, naming no
// event, replaces the expired one. The keyed event is left without a
// record, and every check of the app, and baton audit verify, passes.
func TestIdemKeyReusedByAReadAfterItsLife(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		plan := w.Agent("plan-1", "box-p", "coordinator")
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, m{"title": "Checkout flow: wrong total"}).WantStatus(t, http.StatusCreated)
		const key = "PA:idem:read"
		body := m{"idempotency_key": key, "seq": 1}
		var first, second api.FyiReadOut
		plan.Call("fyi.read", apitest.P{"ws": apitest.PA}, body).WantSuccess(t).JSON(t, &first)
		w.Advance(core.IdemTTL)
		// The session has ended by then; the same agent starts another.
		plan = w.Agent("plan-1", "box-q", "coordinator")
		plan.Call("fyi.read", apitest.P{"ws": apitest.PA}, body).WantSuccess(t).JSON(t, &second)
		if !first.Moved || second.Moved {
			t.Fatalf("reads %+v, then %+v: want the first to move the marker, and the second, a new request, to move nothing", first, second)
		}
		q := w.Store().R
		var events, rec int64
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE idempotency_key = ?", key).Scan(&events); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM idempotency WHERE key = ?", key).Scan(&rec); err != nil {
			t.Fatal(err)
		}
		if events != 1 || rec != 0 {
			t.Fatalf("%d keyed events, the record names %d: want one keyed event and a record naming none", events, rec)
		}
		wantIdem(t, q, nil)
		w.Check(t)
		w.Audit(t)
	})
}

// idemWorld is one fresh database with workspaces PA (1) and PB (2),
// holding keyed events and the records putIdem writes for them, inserted
// directly.
type idemWorld struct {
	t   *testing.T
	st  *store.Store
	seq int64
}

func newIdemWorld(t *testing.T, eng store.Engine) *idemWorld {
	t.Helper()
	w := &idemWorld{t: t, st: testenv.Open(t, eng, func(o *store.Options) { o.NonDurable = true })}
	w.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
		VALUES (1, 'PA', 'Project A', '{}', 1, 'system', 1, 'system'), (2, 'PB', 'Project B', '{}', 1, 'system', 1, 'system')`)
	return w
}

func (w *idemWorld) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.st.W.ExecContext(ctx, q, args...); err != nil {
		w.t.Fatalf("%v\n%s", err, q)
	}
}

// use appends a ticket.transitioned event of actor in workspace ws with
// key at time at, and with record stores the key's record naming it.
// Sequence numbers rise across both workspaces.
func (w *idemWorld) use(ws int64, actor, key string, at int64, record bool) {
	w.t.Helper()
	w.seq++
	if err := store.InsertEvent(ctx, w.st.W, &store.Event{WS: ws, Seq: w.seq, At: at, Actor: "{}", ActorID: actor, ActorKind: "agent",
		Type: "ticket.transitioned", ObjectType: "ticket", ObjectID: "t_1", TicketIDs: `["t_1"]`, Payload: "{}",
		PayloadHash: canon.SHA256([]byte("{}")), Hash: "h", IdempotencyKey: key}); err != nil {
		w.t.Fatal(err)
	}
	if record {
		w.record(ws, actor, key, at, w.seq)
	}
}

// record stores actor's record of key in workspace ws as putIdem does at
// time at: the expired record removed, the new one naming event seq (0
// for an operation that records no event) and expiring the key's life
// later.
func (w *idemWorld) record(ws int64, actor, key string, at, seq int64) {
	w.t.Helper()
	w.exec("DELETE FROM idempotency WHERE workspace_id = ? AND actor_id = ? AND key = ?", ws, actor, key)
	w.exec(`INSERT INTO idempotency (workspace_id, actor_id, key, op, target, request_hash, response_status, response_body,
		event_seq, expires_at) VALUES (?, ?, ?, 'ticket.transition', 't_1', 'h', 200, '{}', ?, ?)`,
		ws, actor, key, seq, at+core.IdemTTL.Milliseconds())
}

// TestIdemChecksFollowKeyLife: a key reused at its life passes both
// checks, beside the same key used within that life by another actor
// and in another workspace, and another key of the same actor, and so
// does a key whose record an operation recording no event made at its
// life. Reused 1 ms within its life, by an event both fail, by a record
// alone the record check fails; used three times within its life, the key
// counts once and each of its two earlier events once; reused within its
// life by two actors and in two workspaces, it counts once for each of
// the three. Unkeyed events
// count for neither check, however close together. A keyed event
// without its record fails when no later use reused its key, and when
// only another actor's, another key's or another workspace's use came at
// least its life later.
func TestIdemChecksFollowKeyLife(t *testing.T) {
	const t0, k, k2 = int64(1_700_000_000_000), "PA:idem:move", "PA:idem:other"
	life := core.IdemTTL.Milliseconds()
	cases := []struct {
		name  string
		build func(w *idemWorld)
		want  map[string]int64
	}{
		{"reused at its life", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, true)
			w.use(1, "p_b", k, t0+1, true)
			w.use(1, "p_a", k2, t0+1, true)
			w.use(2, "p_a", k, t0+1, true)
			w.use(1, "p_a", k, t0+life, true)
		}, nil},
		{"reused at its life by an operation that records no event", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, true)
			w.record(1, "p_a", k, t0+life, 0)
		}, nil},
		{"reused within its life", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, true)
			w.use(1, "p_a", k, t0+life-1, true)
		}, map[string]int64{idemTwice: 1, idemNoRecord: 1}},
		{"reused within its life by an operation that records no event", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, true)
			w.record(1, "p_a", k, t0+life-1, 0)
		}, map[string]int64{idemNoRecord: 1}},
		{"used three times within its life", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, true)
			w.use(1, "p_a", k, t0+1, true)
			w.use(1, "p_a", k, t0+2, true)
		}, map[string]int64{idemTwice: 1, idemNoRecord: 2}},
		{"reused within its life by two actors and in two workspaces", func(w *idemWorld) {
			for _, u := range []struct {
				ws    int64
				actor string
			}{{1, "p_a"}, {1, "p_b"}, {2, "p_a"}} {
				w.use(u.ws, u.actor, k, t0, true)
				w.use(u.ws, u.actor, k, t0+1, true)
			}
		}, map[string]int64{idemTwice: 3, idemNoRecord: 3}},
		{"unkeyed events of an actor 1 ms apart", func(w *idemWorld) {
			w.use(1, "p_a", "", t0, false)
			w.use(1, "p_a", "", t0+1, false)
		}, nil},
		{"record missing, no later use", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, false)
		}, map[string]int64{idemNoRecord: 1}},
		{"record missing, later uses by another actor, of another key, in another workspace", func(w *idemWorld) {
			w.use(1, "p_a", k, t0, false)
			w.use(1, "p_b", k, t0+life, true)
			w.use(1, "p_a", k2, t0+life, true)
			w.use(2, "p_a", k, t0+life, true)
		}, map[string]int64{idemNoRecord: 1}},
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				w := newIdemWorld(t, eng)
				c.build(w)
				wantIdem(t, w.st.R, c.want)
			})
		}
	})
}
