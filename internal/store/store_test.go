package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"baton/internal/store"
	"baton/internal/testenv"
)

var ctx = context.Background()

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// One server process serves a database (I22, appendix G2). Two servers
// started at once on a fresh database: exactly one opens it, and the other is
// refused by the instance lock, never by a half-applied migration. Once the
// first closes, a new one opens. Five rounds per engine.
func TestSecondServerRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for round := 0; round < 5; round++ {
			dsn := testenv.DSN(t, eng)
			type opened struct {
				st  *store.Store
				err error
			}
			results := make(chan opened, 2)
			start := make(chan struct{})
			for i := 0; i < 2; i++ {
				go func() {
					<-start
					st, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, LockTimeout: time.Second})
					results <- opened{st, err}
				}()
			}
			close(start)
			var winner *store.Store
			for i := 0; i < 2; i++ {
				r := <-results
				switch {
				case r.err == nil && winner == nil:
					winner = r.st
				case r.err == nil:
					r.st.Close()
					winner.Close()
					t.Fatalf("round %d: both servers opened the database", round)
				case !errors.Is(r.err, store.ErrInstanceLocked):
					t.Fatalf("round %d: refused by something other than the instance lock: %v", round, r.err)
				}
			}
			if winner == nil {
				t.Fatalf("round %d: neither server opened the database", round)
			}
			winner.Close()
			again, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, LockTimeout: time.Second})
			if err != nil {
				t.Fatalf("round %d: after the first closed: %v", round, err)
			}
			again.Close()
		}
	})
}

// insertEvent appends one event row by hand, as core would.
func insertEvent(t *testing.T, st *store.Store, seq int64) {
	t.Helper()
	must(t, store.InsertEvent(ctx, st.W, &store.Event{WS: 0, Seq: seq, At: 1, Actor: `{"handle":"system","kind":"system"}`,
		ActorID: "system", ActorKind: "system", Type: "test.recorded", ObjectType: "test", ObjectID: "x",
		TicketIDs: "[]", Payload: "{}", PayloadHash: "ph", PrevHash: "", Hash: fmt.Sprintf("h%d", seq), LintRulesetVersion: 1}))
}

// Events are append-only (I2, appendix E7): triggers refuse every UPDATE and
// DELETE on event, on both engines, and TRUNCATE on PostgreSQL, but a
// redaction's marker (08104; appendix D6). This covers appendix H1's checks
// 15 and 16 through the Go driver; TestTriggersAcceptOnlyMarker holds the
// marker's shape (H1 17 to 20).
func TestEventsAppendOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.OpenEmpty(t, eng)
		insertEvent(t, st, 1)
		insertEvent(t, st, 2)
		refused := func(what, q string) {
			t.Helper()
			_, err := st.W.ExecContext(ctx, q)
			if err == nil || !strings.Contains(err.Error(), "append-only") {
				t.Errorf("%s: %v, want the append-only refusal", what, err)
			}
		}
		refused("UPDATE", `UPDATE event SET payload = '{"text":"edited"}' WHERE seq = 1`)
		refused("an edit marked redacted", `UPDATE event SET redacted = 1, payload = '{"text":"edited"}' WHERE seq = 1`)
		refused("DELETE", `DELETE FROM event WHERE seq = 2`)
		refused("DELETE of every row", `DELETE FROM event`)
		if eng == store.Postgres {
			refused("TRUNCATE", `TRUNCATE event`)
		}
		var n int
		var payload string
		must(t, st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&n))
		must(t, st.R.QueryRowContext(ctx, "SELECT payload FROM event WHERE seq = 1").Scan(&payload))
		if n != 2 || payload != "{}" {
			t.Fatalf("after the refusals: %d events, payload %s", n, payload)
		}
		// A redaction's marker is the one change an event takes.
		const marker = `{"at":1,"reason":"token","redacted_by":"admin"}`
		must(t, func() error {
			_, err := st.W.ExecContext(ctx, `UPDATE event SET redacted = 1, payload = '`+marker+`' WHERE seq = 1`)
			return err
		}())
		must(t, st.R.QueryRowContext(ctx, "SELECT payload FROM event WHERE seq = 1").Scan(&payload))
		if payload != marker {
			t.Fatalf("after the redaction: payload %s, want the marker", payload)
		}
	})
}

// The tables that carry no version (plan section 3): the instance row, the
// append-only event log and its audience, which the event's command writes
// once outside the hash, idempotency records, the security-event stream,
// the touch tables (read markers among them), the label and assignee side
// tables, which the ticket's version covers, and the tickets a decision is
// about, which the decision's covers (slice 2c plan, section 3); the
// references to attachments, derived state outside the hash, and where
// each workspace's references start, the blob store's job queue, which is
// bookkeeping, and the record of each workspace's lint rulesets, written
// once each (slice 4 plan, section 3); the members an entry mentions,
// written once with the entry, which is append-only (BAT-67). goose keeps
// its own table.
var unversioned = map[string]bool{
	"instance": true, "event": true, "event_audience": true, "idempotency": true, "security_event": true,
	"session_seen": true, "session_seq": true, "credential_use": true, "read_marker": true, "finished_read": true, "said_done_read": true, "ticket_label": true, "ticket_assignee": true,
	"decision_about": true, "goose_db_version": true,
	"attachment_ref": true, "attachment_ref_start": true, "blob_job": true, "lint_ruleset": true,
	"arc_type_upgrade": true, // the arc type's marks, written by migration 11102 and cleared at the first start (R260)
	"entry_mention":    true,
	"agent_check":      true,
	// Design documents' (design-docs plan, section 3): the names a
	// version cites, rebuilt on each save; a comment's mentions; the
	// design type's marks, written by migration 11304.
	"document_ref":             true,
	"document_comment_mention": true,
	"design_type_upgrade":      true,
	// A summary's mentions, written once with the change that made them (R376).
	"summary_mention": true,
	// A step's detail's mentions, written once with the change that made them (R390).
	"item_mention": true,
	// The find step's derived tables (find-step plan, section 3): a
	// ticket's terms, its signal rows and the pairs judged distinct or
	// dismissed, which the similar package writes in the command, outside
	// the hash, as event_audience is, and the indexer rebuilds at the first
	// start and when a source is redacted.
	"ticket_profile": true,
	"ticket_signal":  true,
	"similar_pair":   true,
	// The folded copy of every ticket's texts and the tickets it is still to
	// be made of, which internal/search writes in the command, outside the
	// hash (BAT-296).
	"search_text": true,
	"search_fill": true,
	// Automatic assignment's record of a ticket's pick (BAT-225), written
	// in the ticket's command, which the ticket's version covers, as
	// ticket_assignee.
	"ticket_auto_assign": true,
}

// Every mutable table has version, created_at, created_by, updated_at and
// updated_by (appendix E, plan section 3). Tables a later migration adds are
// checked too.
func TestEveryMutableTableHasVersion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		s := describe(t, testenv.OpenEmpty(t, eng))
		if len(s) < 15 {
			t.Fatalf("only %d tables: %v", len(s), keys(s))
		}
		for name, tb := range s {
			if unversioned[name] {
				continue
			}
			for _, col := range []string{"version", "created_at", "created_by", "updated_at", "updated_by"} {
				c, ok := tb.cols[col]
				if !ok {
					t.Errorf("table %s has no %s", name, col)
				} else if !c.notNull {
					t.Errorf("table %s: %s may be null", name, col)
				}
			}
		}
	})
}

// Both engines produce the same tables, columns (name, type and nullability),
// indexes and uniqueness rules after migrating (plan section 3).
func TestSchemaSameOnBothEngines(t *testing.T) {
	lite := describe(t, testenv.OpenEmpty(t, store.SQLite))
	testenv.NeedPG(t)
	pg := describe(t, testenv.OpenEmpty(t, store.Postgres))
	if a, b := strings.Join(keys(lite), ","), strings.Join(keys(pg), ","); a != b {
		t.Fatalf("tables differ:\nsqlite:   %s\npostgres: %s", a, b)
	}
	for _, name := range keys(lite) {
		l, p := lite[name], pg[name]
		for col, lc := range l.cols {
			pc, ok := p.cols[col]
			switch {
			case !ok:
				t.Errorf("%s.%s: not on PostgreSQL", name, col)
			case lc != pc:
				t.Errorf("%s.%s: sqlite %+v, postgres %+v", name, col, lc, pc)
			}
		}
		for col := range p.cols {
			if _, ok := l.cols[col]; !ok {
				t.Errorf("%s.%s: not on SQLite", name, col)
			}
		}
		if a, b := strings.Join(l.indexes, " "), strings.Join(p.indexes, " "); a != b {
			t.Errorf("%s: indexes differ:\nsqlite:   %s\npostgres: %s", name, a, b)
		}
	}
	t.Logf("%d tables compared", len(lite))
}

type column struct {
	typ     string
	notNull bool
}

type table struct {
	cols map[string]column
	// indexes are "unique|partial|col,col" signatures, sorted: names differ
	// between the engines for constraint indexes, the rules do not.
	indexes []string
}

func keys(m map[string]*table) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sig(unique, partial bool, cols string) string {
	u, p := "index", "full"
	if unique {
		u = "unique"
	}
	if partial {
		p = "partial"
	}
	return u + "|" + p + "|" + cols
}

func rows(t *testing.T, db *store.DB, q string, scan func(*sql.Rows) error) {
	t.Helper()
	r, err := db.QueryContext(ctx, q)
	must(t, err)
	defer r.Close()
	for r.Next() {
		must(t, scan(r))
	}
	must(t, r.Err())
}

// describe reads the schema: tables, columns and indexes, in a form both
// engines share.
func describe(t *testing.T, st *store.Store) map[string]*table {
	t.Helper()
	out := map[string]*table{}
	if st.Engine == store.SQLite {
		rows(t, st.R, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`, func(r *sql.Rows) error {
			var n string
			if err := r.Scan(&n); err != nil {
				return err
			}
			out[n] = &table{cols: map[string]column{}}
			return nil
		})
		for name, tb := range out {
			rows(t, st.R, "PRAGMA table_info("+name+")", func(r *sql.Rows) error {
				var cid, notNull, pk int
				var col, typ string
				var dflt sql.NullString
				if err := r.Scan(&cid, &col, &typ, &notNull, &dflt, &pk); err != nil {
					return err
				}
				tb.cols[col] = column{strings.ToLower(typ), notNull == 1 || pk > 0}
				return nil
			})
			type idx struct {
				name            string
				unique, partial bool
			}
			var idxs []idx
			rows(t, st.R, "PRAGMA index_list("+name+")", func(r *sql.Rows) error {
				var seq, unique, partial int
				var iname, origin string
				if err := r.Scan(&seq, &iname, &unique, &origin, &partial); err != nil {
					return err
				}
				idxs = append(idxs, idx{iname, unique == 1, partial == 1})
				return nil
			})
			for _, ix := range idxs {
				var cols []string
				rows(t, st.R, "PRAGMA index_info("+ix.name+")", func(r *sql.Rows) error {
					var seqno, cid int
					var col string
					if err := r.Scan(&seqno, &cid, &col); err != nil {
						return err
					}
					cols = append(cols, col)
					return nil
				})
				tb.indexes = append(tb.indexes, sig(ix.unique, ix.partial, strings.Join(cols, ",")))
			}
		}
	} else {
		rows(t, st.R, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`, func(r *sql.Rows) error {
			var n string
			if err := r.Scan(&n); err != nil {
				return err
			}
			out[n] = &table{cols: map[string]column{}}
			return nil
		})
		rows(t, st.R, `SELECT table_name, column_name, data_type, is_nullable FROM information_schema.columns WHERE table_schema = 'public'`, func(r *sql.Rows) error {
			var tn, col, typ, nullable string
			if err := r.Scan(&tn, &col, &typ, &nullable); err != nil {
				return err
			}
			if tb, ok := out[tn]; ok {
				tb.cols[col] = column{strings.ToLower(typ), nullable == "NO"}
			}
			return nil
		})
		rows(t, st.R, `SELECT tc.relname, ix.indisunique, ix.indpred IS NOT NULL,
			(SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM unnest(ix.indkey::int2[]) WITH ORDINALITY AS k(attnum, ord)
			 JOIN pg_attribute a ON a.attrelid = tc.oid AND a.attnum = k.attnum)
			FROM pg_index ix JOIN pg_class tc ON tc.oid = ix.indrelid JOIN pg_namespace n ON n.oid = tc.relnamespace
			WHERE n.nspname = 'public'`, func(r *sql.Rows) error {
			var tn, cols string
			var unique, partial bool
			if err := r.Scan(&tn, &unique, &partial, &cols); err != nil {
				return err
			}
			if tb, ok := out[tn]; ok {
				tb.indexes = append(tb.indexes, sig(unique, partial, cols))
			}
			return nil
		})
	}
	// goose's own bookkeeping differs by dialect and is not Baton's schema.
	delete(out, "goose_db_version")
	for _, tb := range out {
		sort.Strings(tb.indexes)
	}
	return out
}

// TestSeqBefore: a read of what happened since a time may start after the
// sequence number SeqBefore gives, in a stream with gaps and with times
// that stepped back by less than SeqMargin: every event of that time or
// later comes after it, and no event before that time less two margins
// does, but what follows one that is not. An empty stream gives 0.
func TestSeqBefore(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.OpenEmpty(t, eng)
		if seq, err := store.SeqBefore(ctx, st.R, 0, 1); err != nil || seq != 0 {
			t.Fatalf("an empty stream: %d, %v; want 0", seq, err)
		}
		type ev struct{ seq, at int64 }
		const minute = 60 * 1000
		var evs []ev
		tx, err := st.W.BeginTx(ctx, nil)
		must(t, err)
		for i := range int64(240) {
			e := ev{seq: 1 + i*3, at: 1e12 + i*17*minute}
			if i%7 == 3 {
				e.at -= 55 * minute // the clock was set back, then put right
			}
			evs = append(evs, e)
			must(t, store.InsertEvent(ctx, tx, &store.Event{WS: 0, Seq: e.seq, At: e.at, Actor: `{"handle":"system","kind":"system"}`,
				ActorID: "system", ActorKind: "system", Type: "test.recorded", ObjectType: "test", ObjectID: "x",
				TicketIDs: "[]", Payload: "{}", PayloadHash: "ph", Hash: fmt.Sprintf("h%d", e.seq), LintRulesetVersion: 1}))
		}
		must(t, tx.Commit())
		for _, of := range evs {
			for _, at := range []int64{of.at, of.at + 1} {
				seq, err := store.SeqBefore(ctx, st.R, 0, at)
				must(t, err)
				floor := int64(0) // the last event that every one before it, and it, is older than two margins before at
				for _, e := range evs {
					if e.at >= at-2*store.SeqMargin {
						break
					}
					floor = e.seq
				}
				if seq < floor {
					t.Errorf("since %d: starts after %d; want %d or later, or the read walks what it need not", at, seq, floor)
				}
				for _, e := range evs {
					if e.at >= at && e.seq <= seq {
						t.Fatalf("since %d: starts after %d, which leaves out event %d of %d", at, seq, e.seq, e.at)
					}
				}
			}
		}
	})
}

// TestInRead (BAT-332): only a reader's transaction that sees one moment
// says so: not a write's, not the pool itself, and not PostgreSQL's read
// committed, whose every statement sees a later moment.
func TestInRead(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		s := testenv.Open(t, eng)
		for _, x := range []struct {
			what  string
			db    *store.DB
			level sql.IsolationLevel
			want  bool
		}{
			{"a read", s.R, sql.LevelRepeatableRead, true},
			{"a read at the default level", s.R, sql.LevelDefault, eng == store.SQLite},
			{"a write", s.W, sql.LevelDefault, false},
		} {
			var opts *sql.TxOptions
			if x.level != sql.LevelDefault && eng == store.Postgres {
				opts = &sql.TxOptions{Isolation: x.level, ReadOnly: true}
			}
			tx, err := x.db.BeginTx(context.Background(), opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := store.InRead(tx); got != x.want {
				t.Errorf("%s: in a read %v, want %v", x.what, got, x.want)
			}
			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
		}
		if store.InRead(s.R) {
			t.Error("the pool itself is in a read")
		}
	})
}
