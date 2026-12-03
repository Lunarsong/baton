package store_test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"baton/internal/store"
	"baton/internal/testenv"
)

// The schema appendix H1's script builds, in the subset both engines share
// (the event table and its triggers are TestEventsAppendOnly's).
var h1Schema = []string{
	`CREATE TABLE workspace(id INTEGER PRIMARY KEY, lock_count INT NOT NULL DEFAULT 0, event_seq INT NOT NULL DEFAULT 0, head_hash TEXT NOT NULL DEFAULT '')`,
	`INSERT INTO workspace(id) VALUES (1)`,
	`CREATE TABLE claim(id TEXT PRIMARY KEY, workspace_id INT, ticket_id INT, session_id TEXT, state TEXT, expires_at INT, version INT NOT NULL DEFAULT 1)`,
	`CREATE UNIQUE INDEX one_live_claim ON claim(workspace_id, ticket_id) WHERE state = 'active'`,
	`CREATE TABLE summary(ticket_id INT PRIMARY KEY, status TEXT, version INT NOT NULL)`,
	`INSERT INTO summary VALUES (42, 'old', 6)`,
	`CREATE TABLE idempotency(workspace_id INT, actor_id TEXT, key TEXT, op TEXT, request_hash TEXT, UNIQUE(workspace_id, actor_id, key))`,
	`CREATE TABLE decision(id TEXT PRIMARY KEY, workspace_id INT, state TEXT, supersedes_id TEXT, superseded_by_id TEXT, reclassified_to_id TEXT)`,
	`CREATE UNIQUE INDEX one_superseder ON decision(workspace_id, supersedes_id) WHERE state IN ('answered','defaulted') AND supersedes_id IS NOT NULL`,
	`INSERT INTO decision VALUES ('D3', 1, 'answered', NULL, NULL, NULL), ('D8', 1, 'open', 'D3', NULL, NULL), ('D9', 1, 'open', 'D3', NULL, NULL),
	  ('D4', 1, 'answered', NULL, NULL, NULL), ('D12', 1, 'open', 'D4', NULL, NULL), ('D13', 1, 'open', 'D4', NULL, NULL)`,
}

// h1 runs appendix H1's checks against one database.
type h1 struct {
	t        *testing.T
	eng      store.Engine
	dsn      string
	db       *sql.DB
	pass     int
	skipped  int
	failures int
}

// open opens a separate pool on the test's database: SQLite with WAL, as
// Baton opens it, and the given busy timeout.
func (h *h1) open(busyMs int) *sql.DB {
	h.t.Helper()
	var db *sql.DB
	var err error
	if h.eng == store.SQLite {
		db, err = sql.Open("sqlite", h.dsn+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout("+itoa(busyMs)+")")
	} else {
		db, err = sql.Open("pgx", h.dsn)
	}
	must(h.t, err)
	h.t.Cleanup(func() { db.Close() })
	return db
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func (h *h1) ok(name string) {
	h.pass++
	h.t.Logf("PASS %s", name)
}

func (h *h1) bad(name, format string, args ...any) {
	h.failures++
	h.t.Errorf("FAIL %s: "+format, append([]any{name}, args...)...)
}

func (h *h1) skip(name, why string) {
	h.skipped++
	h.t.Logf("SKIP %s on %s: %s", name, h.eng, why)
}

// changes runs a statement and returns the rows it changed. The statements
// carry their values inline, as the script does, so they need no rebinding.
func (h *h1) changes(q string) int64 {
	h.t.Helper()
	r, err := h.db.ExecContext(ctx, q)
	if err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
	n, err := r.RowsAffected()
	must(h.t, err)
	return n
}

func (h *h1) expect(name string, want, got any) {
	if want == got {
		h.ok(name)
	} else {
		h.bad(name, "expected %v, got %v", want, got)
	}
}

func (h *h1) expectUnique(name, q string) {
	_, err := h.db.ExecContext(ctx, q)
	if err != nil && store.IsUniqueViolation(err) {
		h.ok(name)
	} else {
		h.bad(name, "want a unique violation, got %v", err)
	}
}

func (h *h1) scalar(q string) string {
	h.t.Helper()
	var s sql.NullString
	if err := h.db.QueryRowContext(ctx, q).Scan(&s); err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
	return s.String
}

// Appendix H1's 28 checks, re-run through the Go driver: on SQLite all of
// them, and on PostgreSQL every check whose statement is the same on both
// engines (design evidence table; plan section 3). The trigger checks, 15 to
// 20, run against Baton's own event table in TestEventsAppendOnly. Statements
// are as in the script; "SELECT changes()" becomes the driver's rows-affected
// count, which both engines report.
func TestH1ChecksThroughGoDriver(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		h := &h1{t: t, eng: eng, dsn: testenv.DSN(t, eng)}
		h.db = h.open(5000)
		for _, s := range h1Schema {
			if _, err := h.db.ExecContext(ctx, s); err != nil {
				t.Fatalf("%s: %v", s, err)
			}
		}
		lite := eng == store.SQLite

		if lite {
			h.expect("01 journal mode is WAL", "wal", h.scalar("PRAGMA journal_mode"))
			conn, err := h.db.Conn(ctx)
			must(t, err)
			_, err = conn.ExecContext(ctx, "PRAGMA synchronous=FULL")
			must(t, err)
			var sync int
			must(t, conn.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&sync))
			conn.Close()
			h.expect("02 synchronous=FULL is accepted per connection", 2, sync)
		} else {
			h.skip("01 journal mode is WAL", "a SQLite setting")
			h.skip("02 synchronous=FULL is accepted per connection", "a SQLite setting")
		}

		var seq int64
		var head string
		must(t, h.db.QueryRowContext(ctx, "UPDATE workspace SET lock_count = lock_count + 1 WHERE id = 1 RETURNING event_seq, head_hash").Scan(&seq, &head))
		h.expect("03 lock statement increments and returns the sequence and head", "0|", itoa(int(seq))+"|"+head)

		// 04 and 05: a first writer holds the lock for a while, then
		// commits an event_seq of 1.
		holder := h.open(5000)
		tx, err := holder.BeginTx(ctx, nil)
		must(t, err)
		_, err = tx.ExecContext(ctx, "UPDATE workspace SET lock_count = lock_count + 1, event_seq = event_seq + 1 WHERE id = 1")
		must(t, err)
		if lite {
			other := h.open(200)
			otx, err := other.BeginTx(ctx, nil)
			if err == nil {
				otx.Rollback()
			}
			if err != nil && store.IsBusy(err) {
				h.ok("04 a second BEGIN IMMEDIATE is refused while the lock is held (busy after its timeout)")
			} else {
				h.bad("04 a second BEGIN IMMEDIATE is refused while the lock is held", "got %v", err)
			}
		} else {
			h.skip("04 a second BEGIN IMMEDIATE is refused while the lock is held", "BEGIN IMMEDIATE is SQLite's; TestLockWaiterSeesEarlierCommit shows PostgreSQL's waiter")
		}
		waited := make(chan int64, 1)
		waitErr := make(chan error, 1)
		go func() {
			w := h.open(5000)
			wtx, err := w.BeginTx(ctx, nil)
			if err != nil {
				waitErr <- err
				return
			}
			defer wtx.Rollback()
			var s int64
			if err := wtx.QueryRowContext(ctx, "UPDATE workspace SET lock_count = lock_count + 1 WHERE id = 1 RETURNING event_seq").Scan(&s); err != nil {
				waitErr <- err
				return
			}
			if err := wtx.Commit(); err != nil {
				waitErr <- err
				return
			}
			waited <- s
		}()
		time.Sleep(500 * time.Millisecond)
		select {
		case s := <-waited:
			h.bad("05 a writer that waited for the lock sees the earlier commit", "the second writer did not wait (saw %d)", s)
		default:
		}
		must(t, tx.Commit())
		select {
		case s := <-waited:
			h.expect("05 a writer that waited for the lock sees the earlier commit", int64(1), s)
		case err := <-waitErr:
			h.bad("05 a writer that waited for the lock sees the earlier commit", "%v", err)
		case <-time.After(10 * time.Second):
			h.bad("05 a writer that waited for the lock sees the earlier commit", "the waiter never got the lock")
		}

		h.changes("INSERT INTO claim VALUES ('c91', 1, 42, 's_3QX9', 'active', 1000, 1)")
		h.expectUnique("06 unique partial index refuses a second active claim on one ticket", "INSERT INTO claim VALUES ('c99', 1, 42, 's_7K2F', 'active', 2000, 1)")
		h.expect("07 expire-once: the first conditional update changes one row", int64(1),
			h.changes("UPDATE claim SET state='expired' WHERE id='c91' AND state='active' AND expires_at <= 1500"))
		h.expect("08 expire-once: the second changes none", int64(0),
			h.changes("UPDATE claim SET state='expired' WHERE id='c91' AND state='active' AND expires_at <= 1500"))
		h.expect("09 the index allows a new active claim once the old one has ended", int64(1),
			h.changes("INSERT INTO claim VALUES ('c92', 1, 42, 's_7K2F', 'active', 2000, 1)"))
		h.expect("10 a heartbeat update extends expires_at and leaves the claim version as it was", "1",
			h.scalar("UPDATE claim SET expires_at = 2900 WHERE id='c92' AND state='active' AND session_id='s_7K2F' RETURNING version"))
		h.changes("UPDATE claim SET version = version + 1, expires_at = 3000 WHERE id='c92' AND version = 1")
		h.expect("11 after a progress write raises the claim version, a takeover sent with the old version changes no row", int64(0),
			h.changes("UPDATE claim SET state='taken_over' WHERE id='c92' AND state='active' AND version = 1"))
		h.expect("12 a versioned update from the current version changes one row and returns the new version", "7",
			h.scalar("UPDATE summary SET status='new', version = version + 1 WHERE ticket_id = 42 AND version = 6 RETURNING version"))
		h.expect("13 the same update from the stale version changes no row", int64(0),
			h.changes("UPDATE summary SET status='other', version = version + 1 WHERE ticket_id = 42 AND version = 6"))
		h.changes("INSERT INTO idempotency VALUES (1, 'impl-1', 'PA-42:note:build-log', 'entry.append', 'h')")
		h.expectUnique("14 a duplicate idempotency key for one actor and workspace is refused",
			"INSERT INTO idempotency VALUES (1, 'impl-1', 'PA-42:note:build-log', 'entry.append', 'h2')")
		for _, n := range []string{"15", "16", "17", "18", "19", "20"} {
			h.skip(n+" (event triggers)", "run against Baton's event table by TestEventsAppendOnly")
		}
		h.expect("21 supersession: the first answer links the superseded decision", int64(1),
			h.changes("UPDATE decision SET superseded_by_id='D8' WHERE id='D3' AND superseded_by_id IS NULL AND (reclassified_to_id IS NULL OR reclassified_to_id='D8') AND state IN ('answered','defaulted')"))
		h.changes("UPDATE decision SET state='answered' WHERE id='D8'")
		h.expect("22 supersession: a second superseding answer changes no row", int64(0),
			h.changes("UPDATE decision SET superseded_by_id='D9' WHERE id='D3' AND superseded_by_id IS NULL AND (reclassified_to_id IS NULL OR reclassified_to_id='D9') AND state IN ('answered','defaulted')"))
		h.expectUnique("23 the partial unique index refuses two answered decisions superseding one", "UPDATE decision SET state='answered' WHERE id='D9'")
		rtx, err := h.db.BeginTx(ctx, nil)
		must(t, err)
		_, err = rtx.ExecContext(ctx, "UPDATE workspace SET event_seq = event_seq + 1 WHERE id = 1")
		must(t, err)
		must(t, rtx.Rollback())
		h.expect("24 a refused command leaves no trace: rollback restores the counter", "1", h.scalar("SELECT event_seq FROM workspace WHERE id = 1"))
		h.expect("25 reclassification: the conditional marker update changes one row", int64(1),
			h.changes("UPDATE decision SET reclassified_to_id='D12' WHERE id='D4' AND superseded_by_id IS NULL AND reclassified_to_id IS NULL AND state IN ('answered','defaulted')"))
		h.expect("26 reclassification: a second marker on a marked decision changes no row", int64(0),
			h.changes("UPDATE decision SET reclassified_to_id='D13' WHERE id='D4' AND superseded_by_id IS NULL AND reclassified_to_id IS NULL AND state IN ('answered','defaulted')"))
		h.expect("27 a marked decision refuses supersession by any request but its successor", int64(0),
			h.changes("UPDATE decision SET superseded_by_id='D13' WHERE id='D4' AND superseded_by_id IS NULL AND (reclassified_to_id IS NULL OR reclassified_to_id='D13') AND state IN ('answered','defaulted')"))
		h.expect("28 a marked decision accepts supersession by its successor", int64(1),
			h.changes("UPDATE decision SET superseded_by_id='D12' WHERE id='D4' AND superseded_by_id IS NULL AND (reclassified_to_id IS NULL OR reclassified_to_id='D12') AND state IN ('answered','defaulted')"))

		var version string
		if lite {
			version = h.scalar("SELECT sqlite_version()")
		} else {
			version = h.scalar("SHOW server_version")
		}
		t.Logf("%s %s: %d passed, %d failed, %d run elsewhere or not applicable", eng, strings.Fields(version)[0], h.pass, h.failures, h.skipped)
		if h.pass+h.failures+h.skipped != 28 {
			t.Fatalf("%d checks accounted for, want 28", h.pass+h.failures+h.skipped)
		}
	})
}
