package apitest

// The upgrades from released slices: a database as a released slice left
// it, loaded at its last migration, migrated to the head, and then used
// through the newer operations. From slice 1 (slice 2a plan, sections 3
// and 7; rulings R36 and R37): testdata/slice1-world.json, at 01001. From
// slice 2a (slice 2b plan, section 7): testdata/slice2a-world.json, at
// 05003. From slice 2b (the slice 2b follow-up plan, section 7; ruling
// R55): testdata/slice2b-world.json, at 06003. From the slice 2b follow-up
// (R113b): testdata/followup-world.json, at 07003,
// with testdata/followup-configdir/, an agent's configuration directory
// from the same world. Each fixture is identified by its file and its
// migration, and the residue scan (tools/namescan) reads it once loaded,
// on each engine.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/check"
	"baton/internal/cli"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
	"baton/internal/workflow"
	"baton/tools/namescan"
)

// worldFixture is a dump of a released slice's database: every table but
// goose's, each row as sqlite3 -json writes it, in insertion order.
type worldFixture struct {
	Meta struct {
		Migration int64  `json:"migration"`
		Events    int    `json:"events"`
		Note      string `json:"note"`
	} `json:"meta"`
	// Logins holds lead's password: the test signs in as lead.
	Logins map[string]string           `json:"logins"`
	Tables map[string][]map[string]any `json:"tables"`
	// Files holds the stored files a disk store keeps under the data
	// directory (blobs/<workspace>/<sha256>, slice 4 onward), by their path
	// there, as base64.
	Files map[string]string `json:"files"`

	spec *fixtureSpec
}

// fixtureSpec says where a released slice's fixture is, what it must be,
// and how its rows go in.
type fixtureSpec struct {
	// path is the fixture, relative to this package.
	path string
	// migration is its slice's last migration, which the fixture is at.
	migration int64
	// tables is the order rows go in, parents before the rows that
	// reference them. instance is updated, not inserted: migration 00001
	// makes its one row.
	tables []string
	// deferred names, per table, the columns that may reference a row
	// inserted after it (an entry's superseded_by; an actor's grant_id and
	// a connection's request_id, whose rows reference theirs): its rows go
	// in with them empty, and an update sets them once every table's rows
	// are in, so that a foreign key checked per statement (PostgreSQL)
	// never meets a row not yet inserted.
	deferred map[string][]string
	// next lists the first migrations the upgrade must apply, in order,
	// those the next slice's plan names; a later slice may add more above.
	next []int64
}

// The released slices' fixtures.
var (
	slice1World = &fixtureSpec{path: "testdata/slice1-world.json", migration: 1001,
		tables: []string{"actor", "workspace", "connection", "credential", "session", "membership", "ticket",
			"ticket_label", "ticket_assignee", "event", "idempotency", "security_event", "session_seen", "credential_use"},
		// The migrations slice 2a plan section 3 names.
		next: []int64{5000, 5001, 5002}}
	slice2aWorld = &fixtureSpec{path: "testdata/slice2a-world.json", migration: 5003,
		tables: []string{"actor", "workspace", "connection", "credential", "session", "membership", "ticket",
			"ticket_label", "ticket_assignee", "summary", "entry", "event", "idempotency", "security_event", "session_seen",
			"credential_use"},
		deferred: map[string][]string{"entry": {"superseded_by"}},
		// The migrations slice 2b plan section 3 names.
		next: []int64{6000, 6001, 6002, 6003}}
	slice2bWorld = &fixtureSpec{path: "testdata/slice2b-world.json", migration: 6003,
		tables: []string{"actor", "workspace", "connection", "credential", "session", "membership", "ticket",
			"ticket_label", "ticket_assignee", "summary", "decision", "decision_answer", "entry", "wait", "event", "idempotency",
			"security_event", "session_seen", "credential_use"},
		// A decision may name a newer one that superseded it, or that it
		// was reclassified to.
		deferred: map[string][]string{"entry": {"superseded_by"}, "decision": {"superseded_by_id", "reclassified_to_id"}},
		// The migrations the follow-up plan section 3 names.
		next: []int64{7000, 7001, 7002, 7003}}
	followupWorld = &fixtureSpec{path: "testdata/followup-world.json", migration: 7003,
		tables: []string{"actor", "workspace", "provisioning_grant", "connection", "credential", "session", "enrolment_request", "membership",
			"ticket", "ticket_label", "ticket_assignee", "summary", "decision", "decision_answer", "entry", "wait", "proposal", "event",
			"idempotency", "security_event", "session_seen", "credential_use"},
		// An actor or a membership made under a grant names it, and the
		// grant names its grantee; a connection made from an enrolment
		// request names it, and the request names the connection.
		deferred: map[string][]string{"actor": {"grant_id"}, "connection": {"request_id"}, "entry": {"superseded_by"},
			"decision": {"superseded_by_id", "reclassified_to_id"}},
		// The migration the look step plan names.
		next: []int64{7500}}
)

func readFixture(t testing.TB, spec *fixtureSpec) *worldFixture {
	t.Helper()
	f, err := os.Open(spec.path)
	if err != nil {
		t.Fatalf("the upgrade fixture: %v", err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.UseNumber() // timestamps and sequence numbers stay integers
	fx := &worldFixture{spec: spec}
	if err := dec.Decode(fx); err != nil {
		t.Fatalf("the upgrade fixture: %v", err)
	}
	if fx.Meta.Migration != spec.migration || fx.Meta.Events == 0 || fx.Logins[LeadHandle] == "" {
		t.Fatalf("the upgrade fixture %s is not the one at migration %05d, with its events and lead's password: %+v", spec.path,
			spec.migration, fx.Meta)
	}
	known := map[string]bool{"instance": true}
	for _, name := range spec.tables {
		known[name] = true
	}
	for name := range fx.Tables {
		if !known[name] {
			t.Fatalf("the upgrade fixture has a table %s that the loader does not insert", name)
		}
	}
	return fx
}

// sqlValue converts a fixture value to a query argument: slice 1's columns
// are BIGINT, TEXT or NULL.
func sqlValue(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		return x, nil
	case json.Number:
		i, err := x.Int64()
		if err != nil {
			return nil, fmt.Errorf("%s is not an integer", x)
		}
		return i, nil
	}
	return nil, fmt.Errorf("a %T", v)
}

// num reads an integer column of a fixture row.
func num(t testing.TB, row map[string]any, col string) int64 {
	t.Helper()
	n, ok := row[col].(json.Number)
	if !ok {
		t.Fatalf("fixture: %s is %T, not a number", col, row[col])
	}
	i, err := n.Int64()
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// text reads a text column of a fixture row ("" for NULL).
func text(row map[string]any, col string) string {
	s, _ := row[col].(string)
	return s
}

// lastTime is the latest time the released slice wrote: the fake clock
// starts after it, since a stream's times never go back (E7).
func (fx *worldFixture) lastTime(t testing.TB) int64 {
	var last int64
	for _, c := range []struct{ table, col string }{{"event", "at"}, {"instance", "last_now"}, {"workspace", "last_now"},
		{"session_seen", "last_seen_at"}, {"credential_use", "last_used_at"}, {"security_event", "last_at"}} {
		for _, row := range fx.Tables[c.table] {
			last = max(last, num(t, row, c.col))
		}
	}
	return last
}

// loadFixture migrates a fresh database to the fixture's migration, as
// its slice left it, and inserts every row with parameters, so one text
// fixture serves both engines.
func loadFixture(t testing.TB, engine store.Engine, dsn string, fx *worldFixture) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, store.Options{Engine: engine, DSN: dsn, SkipMigrate: true, NonDurable: true})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dialect := goose.DialectSQLite3
	if engine == store.Postgres {
		dialect = goose.DialectPostgres
	}
	p, err := goose.NewProvider(dialect, st.W.Raw(), migrations.SQL,
		goose.WithGoMigrations(migrations.Go(migrations.Engine(engine))...), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, fx.Meta.Migration); err != nil {
		t.Fatalf("migrating to %05d: %v", fx.Meta.Migration, err)
	}
	if v, err := p.GetDBVersion(ctx); err != nil || v != fx.Meta.Migration {
		t.Fatalf("the database is at %d (%v), not %05d", v, err, fx.Meta.Migration)
	}

	// SQLite stores a boolean as 0 or 1, which a PostgreSQL BOOLEAN column
	// (slice 3's claim) takes only as a bool.
	bools := map[string]bool{}
	if engine == store.Postgres {
		rows, err := st.W.QueryContext(ctx, `SELECT table_name, column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND data_type = 'boolean'`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var table, col string
			if err := rows.Scan(&table, &col); err != nil {
				t.Fatal(err)
			}
			bools[table+"."+col] = true
		}
		rows.Close()
	}

	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(table, q string, args ...any) {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("fixture %s: %v\n%s", table, err, q)
		}
	}
	insert := func(table string, row map[string]any) {
		cols := make([]string, 0, len(row))
		for c := range row {
			cols = append(cols, c)
		}
		sort.Strings(cols)
		later := map[string]bool{}
		for _, c := range fx.spec.deferred[table] {
			later[c] = true
		}
		args := make([]any, len(cols))
		quoted := make([]string, len(cols))
		marks := make([]string, len(cols))
		for i, c := range cols {
			v, err := sqlValue(row[c])
			if err != nil {
				t.Fatalf("fixture %s.%s: %v", table, c, err)
			}
			if later[c] {
				v = nil
			}
			if n, ok := v.(int64); ok && bools[table+"."+c] {
				v = n != 0
			}
			args[i], quoted[i], marks[i] = v, `"`+c+`"`, "?"
		}
		if table == "instance" {
			sets := make([]string, 0, len(cols))
			var rest []any
			for i, c := range quoted {
				if cols[i] != "id" {
					sets = append(sets, c+" = ?")
					rest = append(rest, args[i])
				}
			}
			exec(table, "UPDATE instance SET "+strings.Join(sets, ", ")+" WHERE id = 1", rest...)
			return
		}
		exec(table, "INSERT INTO "+table+" ("+strings.Join(quoted, ", ")+") VALUES ("+strings.Join(marks, ", ")+")", args...)
	}
	if len(fx.Tables["instance"]) != 1 {
		t.Fatalf("the fixture has %d instance rows, not 1", len(fx.Tables["instance"]))
	}
	insert("instance", fx.Tables["instance"][0])
	for _, table := range fx.spec.tables {
		for _, row := range fx.Tables[table] {
			insert(table, row)
		}
	}
	// The deferred columns, now that every row they may name is in.
	for _, table := range fx.spec.tables {
		for _, c := range fx.spec.deferred[table] {
			for _, row := range fx.Tables[table] {
				if row[c] == nil {
					continue
				}
				v, err := sqlValue(row[c])
				if err != nil {
					t.Fatalf("fixture %s.%s: %v", table, c, err)
				}
				if _, inWorkspace := row["workspace_id"]; inWorkspace {
					exec(table, "UPDATE "+table+` SET "`+c+`" = ? WHERE workspace_id = ? AND id = ?`, v, num(t, row, "workspace_id"), text(row, "id"))
				} else {
					exec(table, "UPDATE "+table+` SET "`+c+`" = ? WHERE id = ?`, v, text(row, "id"))
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// residueScan runs the residue scan (tools/namescan; R117b) on a loaded
// fixture's database, read-only: neither
// forbidden word appears outside user text, in the schema's names and
// stored text (SQLite's sqlite_master; PostgreSQL's tables, columns,
// indexes, constraints, triggers, sequences and functions) or in any row.
// The scan reads every table the fixture holds, with as many rows, or the
// test fails.
func residueScan(t testing.TB, engine store.Engine, dsn string, fx *worldFixture) {
	t.Helper()
	read := namescan.ReadSQLite
	if engine == store.Postgres {
		read = namescan.ReadPostgres
	}
	ds, err := read(dsn)
	if err != nil {
		t.Fatalf("the residue scan cannot read the loaded %s: %v", fx.spec.path, err)
	}
	rows := map[string]int{}
	for _, tb := range ds.Tables {
		rows[tb.Name] = len(tb.Rows)
	}
	for name, want := range fx.Tables {
		if rows[name] != len(want) {
			t.Fatalf("the residue scan read %d rows of %s in the loaded %s, which holds %d", rows[name], name, fx.spec.path, len(want))
		}
	}
	r := namescan.Residue(ds, namescan.Default())
	for _, f := range r.Findings {
		t.Errorf("the residue scan on the loaded %s: %s holds word %d", fx.spec.path, f.What, f.Word)
	}
	if r.Values == 0 {
		t.Fatalf("the residue scan read no string in the loaded %s", fx.spec.path)
	}
	allowed := 0
	for _, n := range r.Allowed {
		allowed += n
	}
	t.Logf("the residue scan on the loaded %s: %d names and %d strings read, %d findings; %d strings of user text hold a word",
		fx.spec.path, len(ds.Names), r.Values, len(r.Findings), allowed)
}

// upgradedWorld loads the fixture at its slice's last migration, runs the
// residue scan on it, checks that baton migrate --plan lists exactly every
// later migration, the next slice's first, applies them as baton migrate
// does, and serves the app on the result, as apitest.New serves a fresh
// one, with a fake clock after the fixture's last write. Every actor of the
// fixture then reads the Slate palette with single-key shortcuts on (07500). Its cast is the
// fixture's: lead signs in with its password; agents added with Agent get
// new connections through the real operations. It also returns how many
// events the database held once the app had started, before lead's sign-in
// records one.
func upgradedWorld(t *testing.T, engine store.Engine, fx *worldFixture) (*World, int) {
	t.Helper()
	ctx := context.Background()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	cfg := config.Default()
	cfg.Data = t.TempDir()
	cfg.Listen = ln.Addr().String()
	cfg.PublicURL = url
	cfg.NonDurable = true
	if engine == store.Postgres {
		cfg.DatabaseURL = testenv.DSN(t, engine)
	}
	loadFixture(t, engine, cfg.DSN(), fx)
	residueScan(t, engine, cfg.DSN(), fx)
	// The stored files go back under the data directory, as the slice
	// kept them.
	for name, data := range fx.Files {
		b, err := base64.StdEncoding.DecodeString(data)
		if err != nil || !strings.HasPrefix(name, "blobs/") || !filepath.IsLocal(name) {
			ln.Close()
			t.Fatalf("the upgrade fixture's file %q: %v", name, err)
		}
		p := filepath.Join(cfg.Data, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			ln.Close()
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			ln.Close()
			t.Fatal(err)
		}
	}

	// baton migrate --plan, then baton migrate: only the migrations above
	// the fixture's are pending, the next slice's first, after every one
	// its slice released.
	plan, err := app.Migrate(ctx, cfg, true)
	if err != nil {
		ln.Close()
		t.Fatal(err)
	}
	var pending []int64
	for _, m := range plan.Migrations {
		pending = append(pending, m.Version)
	}
	next := fx.spec.next
	if want := knownMigrations(t, fx.Meta.Migration); !reflect.DeepEqual(pending, want) || len(pending) < len(next) ||
		!reflect.DeepEqual(pending[:len(next)], next) {
		ln.Close()
		t.Fatalf("baton migrate --plan on the %s database lists %v, want every migration above %05d (%v), from %v", fx.spec.path,
			pending, fx.Meta.Migration, want, next)
	}
	if _, err := app.Migrate(ctx, cfg, false); err != nil {
		ln.Close()
		t.Fatalf("baton migrate on the %s database: %v", fx.spec.path, err)
	}

	fake := clock.NewFake(fx.lastTime(t) + 60_000)
	w := &World{T: t, Engine: engine, URL: url, ws: map[string]int64{}, actors: map[string]string{}, passwords: map[string]string{},
		real: true, dataDir: cfg.Data, cfg: cfg, built: map[string]bool{}}
	w.Clock = &Clock{Fake: fake, w: w}
	a, err := app.New(ctx, cfg, app.Options{Clock: fake, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		ln.Close()
		t.Fatalf("the app does not start on the upgraded database: %v", err)
	}
	w.App, w.store, w.registry = a, a.Deps.Store, a.Registry
	w.server = &httptest.Server{Listener: ln, Config: &http.Server{Handler: a.Handler()}}
	w.server.Start()
	t.Cleanup(w.close)
	var events int
	if err := w.store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&events); err != nil {
		t.Fatal(err)
	}
	// 07500 (look step plan, section 2.2) gives every actor, people and
	// agents alike, the Slate palette with single-key shortcuts on, from
	// its columns' defaults.
	var actors, settled int
	if err := w.store.R.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN palette = 'slate' AND shortcuts = 1
		THEN 1 ELSE 0 END), 0) FROM actor`).Scan(&actors, &settled); err != nil {
		t.Fatal(err)
	}
	if actors != len(fx.Tables["actor"]) || settled != actors {
		t.Fatalf("after migrating the %s database, %d of its %d actors read slate with shortcuts on; the fixture holds %d", fx.spec.path,
			settled, actors, len(fx.Tables["actor"]))
	}

	rows, err := w.store.R.QueryContext(ctx, "SELECT id, handle FROM actor")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, handle string
		if err := rows.Scan(&id, &handle); err != nil {
			t.Fatal(err)
		}
		w.actors[handle] = id
	}
	rows.Close()
	for _, key := range []string{"BASIC", PA} {
		w.ws[key] = w.WS(key)
	}
	pw := fx.Logins[LeadHandle]
	r := w.Anonymous().Call("auth.login", nil, map[string]any{"handle": LeadHandle, "password": pw}).WantStatus(t, http.StatusOK)
	w.lead = w.signedIn(r, LeadHandle, pw)
	return w, events
}

// head is a stream's sequence number and hash.
type head struct {
	seq  int64
	hash string
}

func streamHead(t testing.TB, q store.Queryer, stream int64) head {
	t.Helper()
	seq, hash, err := store.StreamHead(context.Background(), q, stream)
	if err != nil {
		t.Fatal(err)
	}
	return head{seq, hash}
}

// verifyChains verifies every event chain, head first, as baton audit
// verify does.
func verifyChains(t testing.TB, q store.Queryer) {
	t.Helper()
	if err := check.NewVerifier().VerifyAll(context.Background(), q); err != nil {
		t.Fatalf("an event chain does not verify: %v", err)
	}
}

// TestUpgradeFromSlice1World loads a database that slice 1's last commit
// wrote (the demo, then about forty tickets through every state), migrates
// it to the head on each engine, and checks what the migrations promise:
// no event is written (I1); every chain still verifies and every check the
// app registers passes; every ticket has an empty version-1 summary by the
// system actor and the state_entered_seq of the event that moved it into
// its state; and the workspaces, PA and BASIC included, read the new
// config fields' defaults (ruling R36). Then the 2a operations extend the
// old chains: a summary edit, an entry, a move into ready refused for want
// of a goal and then made with one, and a blocker finding that blocks a
// move on PA's config, which names no severities, so that its guard reads
// the defaults; and the upgraded ticket in ready without a goal is flagged,
// not blocked.
func TestUpgradeFromSlice1World(t *testing.T) {
	fx := readFixture(t, slice1World)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// I1: neither the migrations nor the app's start write an event;
		// each workspace's head is where slice 1 left it, and every chain
		// verifies.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after the upgrade there are %d events; slice 1 left %d", events, len(fx.Tables["event"]))
		}
		heads := map[string]head{}
		for _, key := range []string{"BASIC", PA} {
			heads[key] = streamHead(t, q, w.WS(key))
			for _, row := range fx.Tables["workspace"] {
				if text(row, "key") == key && (num(t, row, "event_seq") != heads[key].seq || text(row, "head_hash") != heads[key].hash) {
					t.Fatalf("%s's head moved in the upgrade: %+v, slice 1 left %d", key, heads[key], num(t, row, "event_seq"))
				}
			}
		}
		verifyChains(t, q)
		w.Check(t)
		// 08006: each ticket waiting for approval has its approval wait.
		if n := backfilled(t, q); n != 4 {
			t.Fatalf("the upgrade gave %d tickets an approval wait; slice 1's world has 4 in awaiting-approval", n)
		}

		// Every ticket: an empty version-1 summary by the system actor, at
		// the ticket's own creation time.
		type summaryRow struct {
			goal, status, nextStep, notes, evidence, createdBy, updatedBy string
			version, createdAt                                            int64
			confidence, editedBy                                          *string
			editedAt                                                      *int64
		}
		tickets := fx.Tables["ticket"]
		var summaries int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM summary").Scan(&summaries); err != nil {
			t.Fatal(err)
		}
		if summaries != len(tickets) {
			t.Fatalf("%d summaries for %d tickets", summaries, len(tickets))
		}
		var entries int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM entry").Scan(&entries); err != nil {
			t.Fatal(err)
		}
		if entries != 0 {
			t.Fatalf("the upgrade made %d entries", entries)
		}

		// The event that moved each ticket into its state, read from the
		// fixture: its latest ticket.created or ticket.transitioned.
		entered := map[string]map[string]any{}
		for _, ev := range fx.Tables["event"] {
			if ty := text(ev, "type"); ty != "ticket.created" && ty != "ticket.transitioned" {
				continue
			}
			id := text(ev, "object_id")
			if prev, ok := entered[id]; !ok || num(t, ev, "seq") > num(t, prev, "seq") {
				entered[id] = ev
			}
		}
		for _, tk := range tickets {
			id := text(tk, "id")
			var s summaryRow
			if err := q.QueryRowContext(ctx, `SELECT goal, status, next_step, notes, status_evidence, created_by, updated_by, version,
				created_at, status_confidence, edited_by, edited_at FROM summary WHERE workspace_id = ? AND ticket_id = ?`,
				num(t, tk, "workspace_id"), id).Scan(&s.goal, &s.status, &s.nextStep, &s.notes, &s.evidence, &s.createdBy, &s.updatedBy,
				&s.version, &s.createdAt, &s.confidence, &s.editedBy, &s.editedAt); err != nil {
				t.Fatalf("ticket %s's summary: %v", id, err)
			}
			if s.version != 1 || s.goal != "" || s.status != "" || s.nextStep != "" || s.notes != "" || s.evidence != "[]" ||
				s.createdBy != "system" || s.updatedBy != "system" || s.createdAt != num(t, tk, "created_at") ||
				s.confidence != nil || s.editedBy != nil || s.editedAt != nil {
				t.Fatalf("ticket %s's summary is not an empty version-1 summary by the system: %+v", id, s)
			}

			ev, ok := entered[id]
			if !ok {
				t.Fatalf("ticket %s: no ticket.created event in the fixture", id)
			}
			// That event is the one slice 1 timed the ticket's state by,
			// and it moved the ticket into the state it is in.
			var payload struct {
				State string `json:"state"`
				To    string `json:"to"`
			}
			if err := json.Unmarshal([]byte(text(ev, "payload")), &payload); err != nil {
				t.Fatal(err)
			}
			if num(t, ev, "at") != num(t, tk, "state_entered_at") || payload.State+payload.To != text(tk, "state") {
				t.Fatalf("ticket %s: the fixture's last move (%s, at %d, to %q) is not its state's (%q since %d)", id, text(ev, "type"),
					num(t, ev, "at"), payload.State+payload.To, text(tk, "state"), num(t, tk, "state_entered_at"))
			}
			var seq int64
			var since *int64
			if err := q.QueryRowContext(ctx, "SELECT state_entered_seq, unsummarised_since FROM ticket WHERE id = ?", id).Scan(&seq, &since); err != nil {
				t.Fatal(err)
			}
			if seq != num(t, ev, "seq") || since != nil {
				t.Fatalf("ticket %s: state_entered_seq %d, unsummarised_since %v; want %d (its %s) and none", id, seq, since,
					num(t, ev, "seq"), text(ev, "type"))
			}
		}

		// Ruling R36: every workspace reads the new config fields'
		// defaults, PA and BASIC included, though slice 1 stored neither.
		for _, key := range []string{"BASIC", PA} {
			var stored string
			if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", key).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			var got struct {
				Config workflow.Config `json:"config"`
			}
			w.Lead().Call("config.get", P{"ws": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if !reflect.DeepEqual(got.Config.Severities, workflow.DefaultSeverities) {
				t.Errorf("%s: config.get gives severities %v after the upgrade, want the defaults %v (the stored config names them: %v)",
					key, got.Config.Severities, workflow.DefaultSeverities, strings.Contains(stored, `"severities"`))
			}
			if got.Config.Grants != nil && len(got.Config.Grants.FindingDecline) != 0 {
				t.Errorf("%s: config.get grants finding_decline to %v after the upgrade, want none", key, got.Config.Grants.FindingDecline)
			}
		}

		// A ticket's summary reads as version 1, never edited.
		ticketIn := func(ws, state string) []string {
			var keys []string
			for _, tk := range tickets {
				if text(tk, "state") == state && num(t, tk, "workspace_id") == w.WS(ws) {
					keys = append(keys, ws+"-"+strconv.FormatInt(num(t, tk, "number"), 10))
				}
			}
			sort.Slice(keys, func(i, j int) bool {
				return len(keys[i]) < len(keys[j]) || len(keys[i]) == len(keys[j]) && keys[i] < keys[j]
			})
			if len(keys) == 0 {
				t.Fatalf("the fixture has no %s ticket in %s", ws, state)
			}
			return keys
		}
		var sum api.SummaryGetOut
		w.Lead().Call("summary.get", P{"key": ticketIn(PA, "done")[0]}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		if sum.Summary.Version != 1 || sum.Summary.Edited != nil || sum.Summary.Goal != "" {
			t.Fatalf("an upgraded ticket's summary: %+v", sum.Summary)
		}

		// The upgraded tickets in ready have no goal: flagged, not blocked.
		readies := ticketIn(PA, "ready")
		ready, stays := readies[0], readies[1]
		impl := w.Agent("impl-1", "box-d", "implementer")
		rev := w.Agent("rev-1", "box-e", "reviewer")
		moveBody := func(key, to string, extra map[string]any) map[string]any {
			var g api.TicketGetOut
			w.Lead().Call("ticket.get", P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			b := map[string]any{"expected_version": g.Ticket.Version, "to": to}
			for k, v := range extra {
				b[k] = v
			}
			return b
		}
		impl.ClaimFirst(t, ready, "in-progress")
		impl.Call("ticket.transition", P{"key": ready}, moveBody(ready, "in-progress", nil)).WantStatus(t, http.StatusOK)

		// The first write after the upgrade extends PA's old chain.
		paHead := heads[PA]
		edit := w.Lead().Call("summary.update", P{"key": ticketIn(PA, "done")[0]},
			map[string]any{"expected_version": 1, "goal": "Totals match the receipt for every discount."}).WantStatus(t, http.StatusOK)
		var edited api.SummaryUpdateOut
		edit.JSON(t, &edited)
		if edited.Summary.Version != 2 || edited.EventSeq <= paHead.seq {
			t.Fatalf("summary.update on an upgraded ticket: %s", edit.Body)
		}
		var firstPrev string
		if err := q.QueryRowContext(ctx, "SELECT prev_hash FROM event WHERE workspace_id = ? AND seq = ?", w.WS(PA), paHead.seq+1).
			Scan(&firstPrev); err != nil {
			t.Fatal(err)
		}
		if firstPrev != paHead.hash {
			t.Fatalf("PA's first event after the upgrade does not link to slice 1's head: %s, want %s", firstPrev, paHead.hash)
		}

		// An agent's entry on an upgraded ticket.
		inProgress := ticketIn(PA, "in-progress")[0]
		impl.Call("entry.append", P{"key": inProgress}, map[string]any{"idempotency_key": inProgress + ":note:upgrade", "type": "note",
			"body": "Picked up again after the upgrade."}).WantStatus(t, http.StatusCreated)

		// A move into ready: refused without a goal, then made with one in
		// the same command, which records the move and the summary edit.
		backlog := ticketIn(PA, "backlog")[0]
		p := impl.Call("ticket.transition", P{"key": backlog}, moveBody(backlog, "ready", nil)).
			WantProblem(t, http.StatusUnprocessableEntity, "required_fields_missing")
		if !namesField(p, "summary.goal") {
			t.Fatalf("the refused move into ready does not name summary.goal: %+v", p)
		}
		before := streamHead(t, q, w.WS(PA))
		moved := impl.Call("ticket.transition", P{"key": backlog}, moveBody(backlog, "ready", map[string]any{
			"summary": map[string]any{"expected_version": 1, "goal": "Search finds a ticket by any word of its title."}})).
			WantStatus(t, http.StatusOK)
		var out api.TicketTransitionOut
		moved.JSON(t, &out)
		if out.Summary == nil || out.Summary.Version != 2 {
			t.Fatalf("the move into ready with a goal: %s", moved.Body)
		}
		after := streamHead(t, q, w.WS(PA))
		var types []string
		evRows, err := q.QueryContext(ctx, "SELECT type FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq", w.WS(PA), before.seq)
		if err != nil {
			t.Fatal(err)
		}
		for evRows.Next() {
			var ty string
			if err := evRows.Scan(&ty); err != nil {
				t.Fatal(err)
			}
			types = append(types, ty)
		}
		evRows.Close()
		sort.Strings(types)
		if after.seq != before.seq+2 || !reflect.DeepEqual(types, []string{"summary.updated", "ticket.transitioned"}) {
			t.Fatalf("the move with a goal recorded %v (seq %d to %d), want ticket.transitioned and summary.updated", types, before.seq, after.seq)
		}

		// Ruling R36's guard: PA's stored config names no severities, and
		// a blocker finding still blocks the move out of review; grants
		// are absent, so only the finding's author or a human declines it.
		review := ticketIn(PA, "in-review")[0]
		var finding api.EntryAppendOut
		rev.Call("entry.append", P{"key": review}, map[string]any{"idempotency_key": review + ":finding:upgrade", "type": "finding",
			"body": "The total is wrong when two discounts apply.", "fields": map[string]any{"severity": "blocker", "at": "checkout/totals.go:88"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &finding)
		blocked := impl.Call("ticket.transition", P{"key": review}, moveBody(review, "awaiting-approval", nil)).
			WantProblem(t, http.StatusConflict, "blocked")
		if !strings.Contains(fmt.Sprint(blocked.Violations, blocked.Extra, blocked.Detail), finding.Entry.Number) {
			t.Fatalf("the blocked move does not name %s: %+v", finding.Entry.Number, blocked)
		}
		impl.Call("entry.set_state", P{"key": review, "id": finding.Entry.ID}, map[string]any{"expected_version": finding.Entry.Version,
			"state": "declined", "reason": "Not a defect"}).WantProblem(t, http.StatusForbidden, "not_author")
		rev.Call("entry.set_state", P{"key": review, "id": finding.Entry.ID}, map[string]any{"expected_version": finding.Entry.Version,
			"state": "resolved", "resolution": map[string]any{"revision": "9c41e7a"}}).WantStatus(t, http.StatusOK)
		impl.ReviewFirst(t, rev, review, "awaiting-approval")
		impl.Call("ticket.transition", P{"key": review}, moveBody(review, "awaiting-approval", nil)).WantStatus(t, http.StatusOK)

		// After every write: the chains still verify from slice 1's first
		// event, and every check passes, the summaries' and entries'
		// replays included.
		verifyChains(t, q)
		w.Check(t)

		var cur api.TicketGetOut
		w.Lead().Call("ticket.get", P{"key": stays, "view": "current"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cur)
		if cur.Current == nil || !reflect.DeepEqual(cur.Current.Flags.FieldsMissing, []string{"summary.goal"}) {
			t.Fatalf("%s, upgraded in ready without a goal, is not flagged as missing it: %+v", stays, cur.Current)
		}
	})
}

// TestUpgradeFromSlice2aWorld loads a database that slice 2a's last commit
// wrote (its demo with --keep, then tickets through every state with
// entries of every type and state, a move past the WIP limit lead
// confirmed, and refusals), migrates it to the head on each engine, and
// checks what slice 2b's migrations promise (slice 2b plan, section 7):
// baton migrate --plan lists 06000 to 06003 first; no event is written
// (I1); every chain and every check passes; the new tables start empty,
// every workspace numbers its decisions from PA-D1, and no entry names a
// decision; the connections and tokens keep their scopes, so none gains
// decide until an admin adds it (ruling 5); and PA and BASIC, whose stored
// configs name no authority, read design 8's seed (ruling R36). Then
// slice 2b's operations extend PA's chain from 2a's head: impl-1 raises a
// request to lead blocking an upgraded ticket in review, its move on is
// refused naming the request, lead answers on the web, the answer's words
// are stored and written onto the ticket byte for byte, and the move is
// made.
func TestUpgradeFromSlice2aWorld(t *testing.T) {
	fx := readFixture(t, slice2aWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R
		count := func(query string, args ...any) int {
			t.Helper()
			var n int
			if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
			return n
		}

		// I1: neither the migrations nor the app's start write an event;
		// each workspace's head is where slice 2a left it; every chain
		// verifies and every check passes, the entries' rows against
		// their events included.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after the upgrade there are %d events; slice 2a left %d", events, len(fx.Tables["event"]))
		}
		heads := map[string]head{}
		for _, key := range []string{"BASIC", PA} {
			heads[key] = streamHead(t, q, w.WS(key))
			for _, row := range fx.Tables["workspace"] {
				if text(row, "key") == key && (num(t, row, "event_seq") != heads[key].seq || text(row, "head_hash") != heads[key].hash) {
					t.Fatalf("%s's head moved in the upgrade: %+v, slice 2a left %d", key, heads[key], num(t, row, "event_seq"))
				}
			}
		}
		verifyChains(t, q)
		w.Check(t)

		// The new tables start empty, but for 08006's approval waits, one
		// for each ticket waiting for approval (ruling 32); every
		// workspace numbers its decisions from 1; the entries are slice
		// 2a's, byte for byte, and none names a decision or an answer.
		for _, table := range []string{"decision", "decision_answer", "wait WHERE NOT (created_seq = 0 AND created_by = 'system')"} {
			if n := count("SELECT COUNT(*) FROM " + table); n != 0 {
				t.Fatalf("the upgrade put %d rows in %s", n, table)
			}
		}
		if n := backfilled(t, q); n != 4 {
			t.Fatalf("the upgrade gave %d tickets an approval wait; slice 2a's world has 4 in awaiting-approval", n)
		}
		if n := count("SELECT COUNT(*) FROM workspace WHERE next_decision_no <> 1"); n != 0 {
			t.Fatalf("%d workspaces do not number their decisions from 1", n)
		}
		entries := fx.Tables["entry"]
		if n := count("SELECT COUNT(*) FROM entry"); n != len(entries) || n == 0 {
			t.Fatalf("%d entries after the upgrade; slice 2a left %d", n, len(entries))
		}
		if n := count("SELECT COUNT(*) FROM entry WHERE decision_id IS NOT NULL OR decision_answer_id IS NOT NULL"); n != 0 {
			t.Fatalf("%d upgraded entries name a decision or an answer", n)
		}
		for _, e := range entries {
			var body, fields, state string
			if err := q.QueryRowContext(ctx, "SELECT body, fields, state FROM entry WHERE id = ?", text(e, "id")).Scan(&body, &fields, &state); err != nil {
				t.Fatal(err)
			}
			if body != text(e, "body") || fields != text(e, "fields") || state != text(e, "state") {
				t.Fatalf("entry %s changed in the upgrade: %q %s %s, slice 2a left %q %s %s", text(e, "id"), body, fields, state,
					text(e, "body"), text(e, "fields"), text(e, "state"))
			}
		}

		// I13: answers are insert-only on the upgraded database too: the
		// triggers refusing UPDATE and DELETE (and TRUNCATE on PostgreSQL)
		// are in place.
		triggers := "SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'decision_answer_no_%'"
		want := 2
		if engine == store.Postgres {
			triggers, want = "SELECT COUNT(*) FROM pg_trigger WHERE tgname LIKE 'decision_answer_no_%'", 3
		}
		if n := count(triggers); n != want {
			t.Fatalf("the upgraded database has %d of decision_answer's %d insert-only triggers", n, want)
		}

		// Ruling 5: the upgrade gives no connection or token the decide scope;
		// each keeps the scopes slice 2a stored.
		for _, table := range []string{"connection", "credential"} {
			for _, row := range fx.Tables[table] {
				var scopes *string
				if err := q.QueryRowContext(ctx, "SELECT scopes FROM "+table+" WHERE id = ?", text(row, "id")).Scan(&scopes); err != nil {
					t.Fatal(err)
				}
				got := ""
				if scopes != nil {
					got = *scopes
				}
				if got != text(row, "scopes") || strings.Contains(got, `"decide"`) {
					t.Fatalf("%s %s's scopes are %q after the upgrade; slice 2a stored %q", table, text(row, "id"), got, text(row, "scopes"))
				}
			}
		}

		// Ruling R36: PA and BASIC stored no authority, and read design
		// 8's seed: the decision kinds strictest first, the raise rules,
		// and answers needing the web.
		for _, key := range []string{"BASIC", PA} {
			var stored string
			if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", key).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{`"decision_kinds"`, `"raise_rules"`, `"answers_need_web"`} {
				if strings.Contains(stored, field) {
					t.Fatalf("%s's stored config names %s after the upgrade: the upgrade rewrote it", key, field)
				}
			}
			var cfg workflow.Config
			if err := json.Unmarshal([]byte(stored), &cfg); err != nil {
				t.Fatal(err)
			}
			if got := cfg.DecisionKindList(); !reflect.DeepEqual(got, workflow.SeedDecisionKinds()) {
				t.Fatalf("%s's stored config reads the decision kinds %+v, want design 8's seed", key, got)
			}
			if got := cfg.RaiseRuleSet(); !reflect.DeepEqual(got, workflow.SeedRaiseRules()) {
				t.Fatalf("%s's stored config reads the raise rules %+v, want design 8's seed", key, got)
			}
			if cfg.AnswersNeedWeb != nil {
				t.Fatalf("%s's stored config sets answers_need_web", key)
			}
			var got struct {
				Config workflow.Config `json:"config"`
			}
			w.Lead().Call("config.get", P{"ws": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			var names []string
			for _, k := range got.Config.DecisionKindList() {
				names = append(names, k.Name)
			}
			if want := []string{"reversal", "product-direction", "merge", "scope", "process", "technical"}; !reflect.DeepEqual(names, want) ||
				!reflect.DeepEqual(got.Config.RaiseRuleSet(), workflow.SeedRaiseRules()) {
				t.Fatalf("%s: config.get reads the kinds %v and raise rules %+v after the upgrade, want the seed's %v", key, names,
					got.Config.RaiseRuleSet(), want)
			}
		}

		// Slice 2b's operations on the upgraded world: a raise, a refused
		// move, lead's answer and the move.
		var review string
		for _, tk := range fx.Tables["ticket"] {
			if text(tk, "state") != "in-review" || num(t, tk, "workspace_id") != w.WS(PA) {
				continue
			}
			// One without an open blocker finding, which would block the
			// move on its own.
			var blockers int
			blockers = count(`SELECT COUNT(*) FROM entry WHERE ticket_id = ? AND type = 'finding' AND state = 'open'
				AND fields LIKE '%"severity":"blocker"%'`, text(tk, "id"))
			if blockers == 0 {
				review = PA + "-" + strconv.FormatInt(num(t, tk, "number"), 10)
				break
			}
		}
		if review == "" {
			t.Fatal("the fixture has no PA ticket in review without an open blocker finding")
		}
		impl := w.Agent("impl-1", "box-d", "implementer")
		paHead := heads[PA]
		var raised api.DecisionRaiseOut
		// No kind: an agent's request takes the raise rules'
		// agent_default_kind, scope in the seed PA reads.
		impl.Call("decision.raise", P{"ws": PA}, map[string]any{"idempotency_key": review + ":decision:upgrade",
			"question": "Ship the export with the header row on every page, or once?",
			"options": []map[string]any{{"key": "A", "label": "Once", "trade_off": "Smaller files"},
				{"key": "B", "label": "Every page", "trade_off": "Printable pages"}},
			"recommendation": map[string]any{"option": "A", "reason": "Spreadsheets expect one header."},
			"addressee":      LeadHandle, "fields": map[string]any{"blocks": []string{review}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &raised)
		if raised.Decision.Key != PA+"-D1" || raised.Decision.State != api.DecisionOpen || raised.WaitsCreatedCount != 1 ||
			len(raised.WaitsCreated) != 1 || raised.WaitsCreated[0].Ticket != review {
			t.Fatalf("the first raise after the upgrade: %+v", raised)
		}
		var got api.DecisionGetOut
		w.Lead().Call("decision.get", P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Decision.Kind != workflow.SeedRaiseRules().AgentDefaultKind || !got.Decision.HumanOnly {
			t.Fatalf("an agent's request with no kind, to lead, on the upgraded PA: kind %q, human-only %v; want the seed's %q, human-only",
				got.Decision.Kind, got.Decision.HumanOnly, workflow.SeedRaiseRules().AgentDefaultKind)
		}
		// The first write after the upgrade extends PA's old chain.
		var firstPrev string
		if err := q.QueryRowContext(ctx, "SELECT prev_hash FROM event WHERE workspace_id = ? AND seq = ?", w.WS(PA), paHead.seq+1).
			Scan(&firstPrev); err != nil {
			t.Fatal(err)
		}
		if firstPrev != paHead.hash {
			t.Fatalf("PA's first event after the upgrade does not link to slice 2a's head: %s, want %s", firstPrev, paHead.hash)
		}

		moveBody := func(key, to string) map[string]any {
			var g api.TicketGetOut
			w.Lead().Call("ticket.get", P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return map[string]any{"expected_version": g.Ticket.Version, "to": to}
		}
		blocked := impl.Call("ticket.transition", P{"key": review}, moveBody(review, "awaiting-approval")).
			WantProblem(t, http.StatusConflict, "blocked")
		if !strings.Contains(fmt.Sprint(blocked.Violations, blocked.Extra, blocked.Detail), raised.Decision.Key) {
			t.Fatalf("the move past the open request does not name %s: %+v", raised.Decision.Key, blocked)
		}

		// lead answers on the web: a change with a comment, whose words
		// hold what a normaliser would rewrite.
		words := "Once, at the top.\r\nKeep é and ​ as typed \U0001F4C4."
		comment := "Re-check the printed view."
		var answered api.DecisionAnswerOut
		w.Lead().Call("decision.answer", P{"key": raised.Decision.Key}, map[string]any{"expected_version": raised.Decision.Version,
			"kind": "change", "option": "A", "text": words, "comment": comment}).WantStatus(t, http.StatusCreated).JSON(t, &answered)
		if answered.Decision.State != api.DecisionAnswered || !reflect.DeepEqual(answered.Unblocked, []string{review}) ||
			answered.EntriesCreatedCount != 1 {
			t.Fatalf("lead's answer: %+v", answered)
		}
		var gotText, gotComment string
		if err := q.QueryRowContext(ctx, "SELECT text, comment FROM decision_answer WHERE id = ?", answered.Answer).Scan(&gotText, &gotComment); err != nil {
			t.Fatal(err)
		}
		var body string
		if err := q.QueryRowContext(ctx, "SELECT body FROM entry WHERE id = ? AND type = 'decision'", answered.EntriesCreated[0].Entry).
			Scan(&body); err != nil {
			t.Fatal(err)
		}
		if gotText != words || gotComment != comment || body != words {
			t.Fatalf("the answer was not stored byte for byte: text %q, comment %q, entry %q", gotText, gotComment, body)
		}
		impl.ReviewFirst(t, w.Lead(), review, "awaiting-approval")
		impl.Call("ticket.transition", P{"key": review}, moveBody(review, "awaiting-approval")).WantStatus(t, http.StatusOK)

		// After every write: the chains still verify from their first
		// event, and every check passes, the decisions', the waits' and the
		// answers' included.
		verifyChains(t, q)
		w.Check(t)
	})
}

// TestUpgradeFromSlice2bWorld (slice 2b follow-up plan, section 7; ruling
// R55) loads a database that slice 2b's confirmed commit wrote (its demo,
// with its decisions, answers, waits and 30 more requests, then slice 2a's
// world of tickets and entries, and connections whose scopes differ), migrates
// it to the head on each engine, and checks what migrations 07000 to 07003
// promise: they apply, the next after 06003, with no event (I1); every
// chain still verifies and every check passes; the new tables start empty,
// every workspace numbers its proposals from 1, and no connection, member or
// actor names a grant or a request; the decisions' answers are slice
// 2b's byte for byte; every connection and token keeps the scopes slice 2b
// stored (read only, read and write, read, write and decide); and PA and
// BASIC, which store neither setting, read others_may_answer as true and
// provisioning_grants as false (ruling R36). Then the follow-up's
// operations extend the old chains: an agent enrolled on the upgraded
// world proposes turning others_may_answer off, which changes nothing
// until lead approves the body as proposed, and then reads false.
func TestUpgradeFromSlice2bWorld(t *testing.T) {
	fx := readFixture(t, slice2bWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R
		count := func(query string, args ...any) int {
			t.Helper()
			var n int
			if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
			return n
		}

		// I1: neither the migrations nor the app's start write an event;
		// each workspace's head is where slice 2b left it; every chain
		// verifies and every check passes.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after the upgrade there are %d events; slice 2b left %d", events, len(fx.Tables["event"]))
		}
		heads := map[string]head{}
		for _, key := range []string{"BASIC", PA} {
			heads[key] = streamHead(t, q, w.WS(key))
			for _, row := range fx.Tables["workspace"] {
				if text(row, "key") == key && (num(t, row, "event_seq") != heads[key].seq || text(row, "head_hash") != heads[key].hash) {
					t.Fatalf("%s's head moved in the upgrade: %+v, slice 2b left %d", key, heads[key], num(t, row, "event_seq"))
				}
			}
		}
		verifyChains(t, q)
		w.Check(t)

		// The new tables start empty, proposals are numbered from 1, and
		// nothing was made under a grant or a request.
		for _, table := range []string{"enrolment_request", "proposal", "provisioning_grant"} {
			if n := count("SELECT COUNT(*) FROM " + table); n != 0 {
				t.Fatalf("the upgrade put %d rows in %s", n, table)
			}
		}
		if n := count("SELECT COUNT(*) FROM workspace WHERE next_proposal_no <> 1"); n != 0 {
			t.Fatalf("%d workspaces do not number their proposals from 1", n)
		}
		for _, c := range []string{"connection WHERE grant_id IS NOT NULL OR request_id IS NOT NULL", "membership WHERE grant_id IS NOT NULL",
			"actor WHERE grant_id IS NOT NULL"} {
			if n := count("SELECT COUNT(*) FROM " + c); n != 0 {
				t.Fatalf("%d rows of %s after the upgrade", n, c)
			}
		}
		if len(fx.Tables["decision"]) == 0 || len(fx.Tables["decision_answer"]) == 0 || len(fx.Tables["wait"]) == 0 {
			t.Fatalf("the fixture has %d decisions, %d answers and %d waits; slice 2b's demo makes each", len(fx.Tables["decision"]),
				len(fx.Tables["decision_answer"]), len(fx.Tables["wait"]))
		}
		// The rows slice 2b left, and in wait 08006's approval waits too,
		// one for each ticket waiting for approval (ruling 32).
		added := backfilled(t, q)
		if added != 3 {
			t.Fatalf("the upgrade gave %d tickets an approval wait; slice 2b's world has 3 in awaiting-approval", added)
		}
		for _, table := range []string{"decision", "decision_answer", "wait", "entry"} {
			want := len(fx.Tables[table])
			if table == "wait" {
				want += added
			}
			if n := count("SELECT COUNT(*) FROM " + table); n != want {
				t.Fatalf("%d rows of %s after the upgrade; slice 2b left %d, and 08006 adds %d", n, table, len(fx.Tables[table]), added)
			}
		}
		// I13: the answers' words are slice 2b's, byte for byte.
		for _, a := range fx.Tables["decision_answer"] {
			var answerText, comment *string
			if err := q.QueryRowContext(ctx, "SELECT text, comment FROM decision_answer WHERE id = ?", text(a, "id")).Scan(&answerText, &comment); err != nil {
				t.Fatal(err)
			}
			if deref(answerText) != text(a, "text") || deref(comment) != text(a, "comment") {
				t.Fatalf("answer %s changed in the upgrade: %q %q, slice 2b left %q %q", text(a, "id"), deref(answerText), deref(comment),
					text(a, "text"), text(a, "comment"))
			}
		}

		// Connections and tokens keep the scopes slice 2b stored: the
		// upgrade gives none propose or provision, and takes nothing away.
		byLabel := map[string]string{}
		for _, table := range []string{"connection", "credential"} {
			for _, row := range fx.Tables[table] {
				var scopes *string
				if err := q.QueryRowContext(ctx, "SELECT scopes FROM "+table+" WHERE id = ?", text(row, "id")).Scan(&scopes); err != nil {
					t.Fatal(err)
				}
				if got := deref(scopes); got != text(row, "scopes") || strings.Contains(got, `"propose"`) || strings.Contains(got, `"provision"`) {
					t.Fatalf("%s %s's scopes are %q after the upgrade; slice 2b stored %q", table, text(row, "id"), got, text(row, "scopes"))
				}
				if table == "connection" {
					byLabel[text(row, "host_label")] = text(row, "scopes")
				}
			}
		}
		want := map[string]string{"box-a": `["decide","read","write"]`, "box-c": `["decide","read","write"]`, "box-r": `["read"]`, "box-d": `["read","write"]`}
		if !reflect.DeepEqual(byLabel, want) {
			t.Fatalf("the fixture's connections have the scopes %v; want %v", byLabel, want)
		}
		var listed api.ConnectionListOut
		w.Lead().Call("connection.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &listed)
		for _, m := range listed.Connections {
			if b, _ := json.Marshal(m.Scopes); string(b) != byLabel[m.HostLabel] {
				t.Fatalf("connection.list shows %s with %s after the upgrade; slice 2b stored %s", m.HostLabel, b, byLabel[m.HostLabel])
			}
		}

		// Ruling R36: PA and BASIC store neither setting, and read
		// others_may_answer as true and provisioning_grants as false.
		for _, key := range []string{"BASIC", PA} {
			var stored string
			if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", key).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{`"others_may_answer"`, `"provisioning_grants"`} {
				if strings.Contains(stored, field) {
					t.Fatalf("%s's stored config names %s after the upgrade: the upgrade rewrote it", key, field)
				}
			}
			var got struct {
				Config workflow.Config `json:"config"`
			}
			w.Lead().Call("config.get", P{"ws": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if !got.Config.OthersMayAnswerOn() || got.Config.ProvisioningGrantsOn() {
				t.Fatalf("%s reads others_may_answer %v and provisioning_grants %v after the upgrade; want true and false", key,
					got.Config.OthersMayAnswerOn(), got.Config.ProvisioningGrantsOn())
			}
		}

		// The follow-up's operations on the upgraded world: an agent with
		// the propose scope proposes turning others_may_answer off.
		coord := w.Agent("coord-1", "box-k", "coordinator", WithScopes("read", "write", "propose"))
		var cfg struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.Lead().Call("config.get", P{"ws": PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config["others_may_answer"] = false
		paHead := heads[PA]
		var proposed api.ProposalCreateOut
		coord.Call("proposal.create", P{"ws": PA}, map[string]any{"idempotency_key": "upgrade:propose:others", "operation": "config.change",
			"body": map[string]any{"expected_version": cfg.ConfigVersion, "config": cfg.Config}, "reason": "Only the person asked should answer."}).
			WantStatus(t, http.StatusCreated).JSON(t, &proposed)
		if proposed.Proposal.Key != PA+"-P1" {
			t.Fatalf("the first proposal on the upgraded PA is %s, want %s-P1", proposed.Proposal.Key, PA)
		}
		// The first write after the upgrade extends PA's old chain.
		var firstPrev string
		if err := q.QueryRowContext(ctx, "SELECT prev_hash FROM event WHERE workspace_id = ? AND seq = ?", w.WS(PA), paHead.seq+1).
			Scan(&firstPrev); err != nil {
			t.Fatal(err)
		}
		if firstPrev != paHead.hash {
			t.Fatalf("PA's first event after the upgrade does not link to slice 2b's head: %s, want %s", firstPrev, paHead.hash)
		}
		readOthers := func() bool {
			var got struct {
				Config workflow.Config `json:"config"`
			}
			w.Lead().Call("config.get", P{"ws": PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Config.OthersMayAnswerOn()
		}
		if !readOthers() {
			t.Fatal("a proposal changed PA's config before any approval")
		}
		// lead approves on the web, sending the body exactly as proposed.
		var view struct {
			Proposal struct {
				Body json.RawMessage `json:"body"`
			} `json:"proposal"`
		}
		w.Lead().Call("proposal.get", P{"key": proposed.Proposal.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &view)
		var approval map[string]any
		if err := json.Unmarshal(view.Proposal.Body, &approval); err != nil {
			t.Fatal(err)
		}
		approval["proposal"] = proposed.Proposal.Key
		w.Lead().Call("config.change", P{"ws": PA}, approval).WantStatus(t, http.StatusOK)
		if readOthers() {
			t.Fatal("PA still reads others_may_answer true after lead approved turning it off")
		}
		var state string
		if err := q.QueryRowContext(ctx, "SELECT state FROM proposal WHERE workspace_id = ? AND number = 1", w.WS(PA)).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != "approved" {
			t.Fatalf("%s is %s after its approval", proposed.Proposal.Key, state)
		}

		// After every write: the chains still verify from their first
		// event, and every check passes, the proposals' included.
		verifyChains(t, q)
		w.Check(t)
	})
}

// keptCredentials is the follow-up world's configuration directory's
// credentials.json: an agent's connection, enrolled in that world.
type keptCredentials struct {
	Server          string                 `json:"server"`
	InstallID       string                 `json:"install_id"`
	Connection      api.ConnectionEnrolled `json:"connection"`
	ConnectionToken string                 `json:"connection_token"`
}

// keptConfigDir copies testdata/followup-configdir into a new directory,
// owner-only (0700, its files 0600) as the CLI keeps one, with its server
// set to url, and returns the copy and its credentials.
func keptConfigDir(t testing.TB, url string) (string, keptCredentials) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("testdata/followup-configdir")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile("testdata/followup-configdir/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/"+e.Name(), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(dir + "/credentials.json")
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	server, _ := json.Marshal(url)
	file["server"] = server
	out, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/credentials.json", append(out, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	var creds keptCredentials
	if err := json.Unmarshal(out, &creds); err != nil {
		t.Fatal(err)
	}
	if creds.Connection.ID == "" || creds.ConnectionToken == "" || creds.InstallID == "" {
		t.Fatalf("the kept configuration directory holds no connection and token: %+v", creds.Connection)
	}
	return dir, creds
}

// TestUpgradeFromFollowupWorld (R113b) loads a world
// the slice 2b follow-up left, with proposals of every proposable operation
// in every state, grants, enrolment requests in each state and connections
// with every permission set, at 07003, on each engine. Only 07500 is
// pending, the account's palette and shortcuts, and baton migrate applies
// it with no event: every stream's head is the fixture's; every actor reads
// the Slate palette with single-key shortcuts on; every chain verifies, and
// every check passes, those baton audit verify runs on a read-only open
// included. The world then works end to end: lead's me.update sets both
// settings, which auth.session and person.list then read, and the other
// people keep theirs; lead approves its pending connection.update
// proposal, confirming the power it adds; a client older than the world's
// minimum version gets 426 at session.start and connection.enroll; coord-1
// starts a session with the connection token its configuration directory
// holds, which keeps the letter it was issued with, and collects its
// approved connection.add proposal within the hour; connection.list lists
// the world's connections; a new connection's id and token, and a new
// person's and agent's ids, take the new letters (R115a, ruling 21). Eight days
// on, the proposals still pending read expired, the pending enrolment
// requests expired, and the approved ones never picked up pickup_expired.
func TestUpgradeFromFollowupWorld(t *testing.T) {
	fx := readFixture(t, followupWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// No event is added: every stream's head is the fixture's.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after loading there are %d events; the fixture holds %d", events, fx.Meta.Events)
		}
		// The instance's head is the fixture's, then lead's sign-in.
		inst := fx.Tables["instance"][0]
		var at, next string
		if err := q.QueryRowContext(ctx, "SELECT hash FROM event WHERE workspace_id = 0 AND seq = ?", num(t, inst, "event_seq")).Scan(&at); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(ctx, "SELECT type FROM event WHERE workspace_id = 0 AND seq = ?", num(t, inst, "event_seq")+1).Scan(&next); err != nil {
			t.Fatal(err)
		}
		if h := streamHead(t, q, store.InstanceStream); at != text(inst, "head_hash") || next != "session.started" || h.seq != num(t, inst, "event_seq")+1 {
			t.Fatalf("the instance's head is %+v, after %s; the fixture's is %d", h, next, num(t, inst, "event_seq"))
		}
		heads := map[string]head{}
		for _, row := range fx.Tables["workspace"] {
			key := text(row, "key")
			heads[key] = streamHead(t, q, w.WS(key))
			if heads[key].seq != num(t, row, "event_seq") || heads[key].hash != text(row, "head_hash") {
				t.Fatalf("%s's head is %+v; the fixture's is %d", key, heads[key], num(t, row, "event_seq"))
			}
		}
		verifyChains(t, q)
		w.Check(t)
		// 08006: each ticket waiting for approval has its approval wait.
		if n := backfilled(t, q); n != 1 {
			t.Fatalf("the upgrade gave %d tickets an approval wait; the follow-up's world has 1 in awaiting-approval", n)
		}
		audit := func() {
			t.Helper()
			st := w.OpenReadOnly(t)
			r, err := app.AuditVerify(ctx, st, w.Config())
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range r.Streams {
				if s.Err != nil {
					t.Errorf("baton audit verify: %s: %v", s.Name, s.Err)
				}
			}
			for _, c := range r.Checks {
				if c.Err != nil {
					t.Errorf("baton audit verify: %s: %v", c.Name, c.Err)
				}
			}
			if len(r.Streams) != len(fx.Tables["workspace"])+1 || len(r.Checks) == 0 {
				t.Errorf("baton audit verify ran %d streams and %d checks", len(r.Streams), len(r.Checks))
			}
		}
		audit()

		// The account's settings (look step plan, section 7): lead reads
		// slate with shortcuts on, and me.update then sets both, for lead
		// alone.
		var session api.AuthSessionOut
		w.Lead().Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &session)
		if p := session.Person; p.Palette != "slate" || !p.Shortcuts {
			t.Fatalf("lead reads palette %s, shortcuts %v on the upgraded world; want slate with shortcuts on", p.Palette, p.Shortcuts)
		}
		w.Lead().Call("me.update", nil, map[string]any{"expected_version": session.Person.Version, "palette": "graphite", "shortcuts": false}).
			WantStatus(t, http.StatusOK)
		w.Lead().Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &session)
		if p := session.Person; p.Palette != "graphite" || p.Shortcuts {
			t.Fatalf("after me.update, lead reads palette %s, shortcuts %v; want graphite with shortcuts off", p.Palette, p.Shortcuts)
		}
		var people api.PersonListOut
		w.Lead().CallQuery("person.list", nil, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &people)
		if len(people.People) < 2 || people.NextCursor != "" {
			t.Fatalf("person.list on the upgraded world lists %d people, next cursor %q; want every person, lead and others", len(people.People),
				people.NextCursor)
		}
		for _, p := range people.People {
			palette, shortcuts := "slate", true
			if p.Handle == LeadHandle {
				palette, shortcuts = "graphite", false
			}
			if p.Palette != palette || p.Shortcuts != shortcuts {
				t.Errorf("person.list: %s reads palette %s, shortcuts %v; want %s, %v", p.Handle, p.Palette, p.Shortcuts, palette, shortcuts)
			}
		}
		verifyChains(t, q)

		proposal := func(key string) api.ProposalView {
			t.Helper()
			var out api.ProposalGetOut
			w.Lead().Call("proposal.get", P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Proposal
		}
		var pending []string
		for _, row := range fx.Tables["proposal"] {
			if text(row, "state") == "pending" {
				pending = append(pending, PA+"-P"+strconv.FormatInt(num(t, row, "number"), 10))
			}
		}
		for _, key := range pending {
			if v := proposal(key); v.State != "pending" {
				t.Fatalf("%s reads %s at the fixture's time, want pending", key, v.State)
			}
		}

		// lead approves the pending connection.update, which adds decide,
		// confirming it.
		update, collect := "", ""
		for _, row := range fx.Tables["proposal"] {
			key := PA + "-P" + strconv.FormatInt(num(t, row, "number"), 10)
			switch {
			case text(row, "operation") == "connection.update" && text(row, "state") == "pending":
				update = key
			case text(row, "operation") == "connection.add" && text(row, "state") == "approved" && row["collected_at"] == nil:
				collect = key
			}
		}
		if update == "" || collect == "" {
			t.Fatal("the fixture has no pending connection.update proposal, or no uncollected connection.add")
		}
		v := proposal(update)
		var body map[string]any
		raw, _ := json.Marshal(v.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		body["proposal"] = update
		params := P{}
		for k, val := range v.Params {
			params[k] = val
		}
		w.Lead().Call("connection.update", params, body).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
		body["confirm"] = []string{"decide"}
		w.Lead().Call("connection.update", params, body).WantStatus(t, http.StatusOK)
		if v := proposal(update); v.State != "approved" {
			t.Fatalf("%s is %s after its approval", update, v.State)
		}

		// coord-1 starts a session with the token its configuration
		// directory keeps, issued with the letter m.
		_, kept := keptConfigDir(t, w.URL)
		if !strings.HasPrefix(kept.ConnectionToken, "bt_m_") || !strings.HasPrefix(kept.Connection.ID, "m_") {
			t.Fatalf("the kept directory's connection %s and token are not the letters they were issued with", kept.Connection.ID)
		}
		// The world's minimum client version is the CLI's: an older client
		// gets 426, at session.start as at connection.enroll.
		start := map[string]any{"acting_roles": map[string]string{PA: "coordinator"}, "install_id": kept.InstallID,
			"host_label": kept.Connection.HostLabel, "client_version": "0.1.0-dev"}
		w.Token(kept.ConnectionToken).From("127.0.0.1").Call("session.start", nil, start).WantProblem(t, http.StatusUpgradeRequired, problem.CodeClientTooOld)
		var code api.ConnectionAddOut
		w.Lead().Call("connection.add", P{"handle": kept.Connection.Agent}, map[string]any{"host_label": "box-k9", "workspaces": []string{PA},
			"scopes": []string{"read"}, "responsible": LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &code)
		w.Token(code.EnrolmentCode).From("10.40.0.9").Call("connection.enroll", nil, map[string]any{"install_id": clock.Secret(16),
			"host_label": "box-k9", "client_version": "0.1.0-dev"}).WantProblem(t, http.StatusUpgradeRequired, problem.CodeClientTooOld)
		start["client_version"] = ClientVersion
		var started api.SessionStartOut
		w.Token(kept.ConnectionToken).From("127.0.0.1").Call("session.start", nil, start).WantStatus(t, http.StatusCreated).JSON(t, &started)
		if started.Session.Connection != kept.Connection.ID || started.Session.Actor != kept.Connection.Agent {
			t.Fatalf("the session from the kept directory: %+v", started.Session)
		}
		coord := w.Token(started.SessionToken).From("127.0.0.1")
		var collected api.ProposalCollectOut
		coord.Call("proposal.collect", P{"key": collect}, map[string]any{"idempotency_key": "upgrade:collect"}).WantStatus(t, http.StatusCreated).
			JSON(t, &collected)
		if collected.EnrolmentCode == "" || !strings.HasPrefix(collected.Connection.ID, "m_") {
			t.Fatalf("proposal.collect: %+v", collected)
		}

		var listed api.ConnectionListOut
		w.Lead().Call("connection.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &listed)
		ids := map[string]bool{}
		for _, m := range listed.Connections {
			ids[m.ID] = true
		}
		for _, row := range fx.Tables["connection"] {
			if row["revoked_at"] == nil && !ids[text(row, "id")] {
				t.Errorf("connection.list does not list %s", text(row, "id"))
			}
		}

		// New ids and tokens take the new letters.
		a := w.Agent("impl-9", "box-9", "implementer")
		if !strings.HasPrefix(a.ConnectionID, "c_") || !strings.HasPrefix(a.connection.secret, "bt_c_") {
			t.Errorf("a new connection is %s with a token %.5s…; want c_ and bt_c_", a.ConnectionID, a.connection.secret)
		}
		w.Lead().Call("person.create", nil, map[string]any{"handle": "dev-9"}).WantStatus(t, http.StatusCreated)
		for _, h := range []string{"impl-9", "dev-9"} {
			var id string
			if err := q.QueryRowContext(ctx, "SELECT id FROM actor WHERE handle = ?", h).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(id, "a_") {
				t.Errorf("%s's id is %s, want a_", h, id)
			}
		}
		verifyChains(t, q)
		w.Check(t)

		// Eight days on: the proposals still pending read expired, and so
		// do the pending enrolment requests; the approved ones never picked
		// up read pickup_expired.
		w.Clock.Advance(8 * 24 * time.Hour)
		for _, key := range pending {
			if key == update {
				continue
			}
			if v := proposal(key); v.State != "expired" {
				t.Errorf("%s reads %s eight days on, want expired", key, v.State)
			}
		}
		var sawPending, sawPickup bool
		for _, row := range fx.Tables["enrolment_request"] {
			var out api.EnrolmentGetOut
			w.Lead().Call("enrolment.get", P{"id": text(row, "id")}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			want := text(row, "state")
			switch {
			case want == "pending":
				want, sawPending = "expired", true
			case want == "approved" && row["connection_id"] != nil:
				var install *string
				if err := q.QueryRowContext(ctx, "SELECT install_id FROM connection WHERE id = ?", text(row, "connection_id")).Scan(&install); err != nil {
					t.Fatal(err)
				}
				if install == nil {
					want, sawPickup = "pickup_expired", true
				}
			}
			if out.Request.State != want {
				t.Errorf("enrolment request %s reads %s eight days on, want %s", text(row, "id"), out.Request.State, want)
			}
		}
		if !sawPending || !sawPickup {
			t.Errorf("the fixture has a pending request %v and one approved but never picked up %v; want both", sawPending, sawPickup)
		}
		audit()
	})
}

// TestKeptConfigDirStarts (R113b): a copy of
// the follow-up world's configuration directory, owner-only and with its
// server set to the world, starts a session with baton session start on the
// follow-up world, with the connection token it holds, and the session's
// token then reads.
func TestKeptConfigDirStarts(t *testing.T) {
	fx := readFixture(t, followupWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, _ := upgradedWorld(t, engine, fx)
		dir, kept := keptConfigDir(t, w.URL)
		ctx := context.Background()
		var out, errb strings.Builder
		if rc := cli.Main(ctx, []string{"--config-dir", dir, "session", "start", "--role", PA + "=coordinator"}, &out, &errb); rc != 0 {
			t.Fatalf("baton session start from the kept directory exits %d: %s%s", rc, out.String(), errb.String())
		}
		var n int
		if err := w.Store().R.QueryRowContext(ctx, `SELECT COUNT(*) FROM session WHERE connection_id = ? AND ended_at IS NULL
			AND client_version = ?`, kept.Connection.ID, cli.Version).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("%d live sessions on %s from the CLI, want 1", n, kept.Connection.ID)
		}
		out.Reset()
		errb.Reset()
		if rc := cli.Main(ctx, []string{"--config-dir", dir, "call", "workspace.get", "ws=" + PA}, &out, &errb); rc != 0 ||
			!strings.Contains(out.String(), `"key"`) {
			t.Fatalf("baton call workspace.get with the session exits %d: %s%s", rc, out.String(), errb.String())
		}
	})
}

// deref is a nullable text column's value, "" for NULL.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// namesField reports whether a refusal names field, as its own field or a
// violation's.
func namesField(p *problem.Problem, field string) bool {
	if p.Field == field {
		return true
	}
	for _, v := range p.Violations {
		if v.Field == field {
			return true
		}
	}
	return false
}

// knownMigrations lists every migration Baton knows, SQL or Go, numbered
// above from, in order.
func knownMigrations(t testing.TB, from int64) []int64 {
	t.Helper()
	var out []int64
	for v := range migrationFiles(t) {
		if v > from {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// migrationFiles maps every migration Baton knows to its file, or to "(Go)"
// for a Go migration.
func migrationFiles(t testing.TB) map[int64]string {
	t.Helper()
	versions := map[int64]string{}
	err := fs.WalkDir(migrations.SQL, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		v, err := strconv.ParseInt(strings.SplitN(path, "_", 2)[0], 10, 64)
		if err != nil {
			return fmt.Errorf("%s: no number: %w", path, err)
		}
		versions[v] = path
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations.Go(migrations.Engine(store.SQLite)) {
		if _, ok := versions[m.Version]; !ok {
			versions[m.Version] = fmt.Sprintf("%05d (Go)", m.Version)
		}
	}
	return versions
}

// backfilled checks migration 08006's rows (slice 2c plan, section 3;
// ruling 32): every ticket in a state that awaits a human, by its
// workspace's config, has exactly one approval wait the system wrote at
// sequence 0, open at version 1, whose target is that state, and no other
// ticket has one. It returns how many there are.
func backfilled(t *testing.T, q store.Queryer) int {
	t.Helper()
	ctx := context.Background()
	awaits := map[int64]map[string]bool{}
	rows, err := q.QueryContext(ctx, "SELECT id, config FROM workspace")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Workflow struct {
				States []struct {
					Name        string `json:"name"`
					AwaitsHuman bool   `json:"awaits_human"`
				} `json:"states"`
			} `json:"workflow"`
		}
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			t.Fatalf("workspace %d's config: %v", id, err)
		}
		awaits[id] = map[string]bool{}
		for _, s := range cfg.Workflow.States {
			awaits[id][s.Name] = s.AwaitsHuman
		}
	}
	rows.Close()
	want := map[string]string{}
	tickets, err := q.QueryContext(ctx, "SELECT workspace_id, id, state FROM ticket")
	if err != nil {
		t.Fatal(err)
	}
	for tickets.Next() {
		var ws int64
		var id, state string
		if err := tickets.Scan(&ws, &id, &state); err != nil {
			t.Fatal(err)
		}
		if awaits[ws][state] {
			want[id] = state
		}
	}
	tickets.Close()
	got := map[string]string{}
	waits, err := q.QueryContext(ctx, `SELECT ticket_id, kind, target, state, version, created_by FROM wait WHERE created_seq = 0`)
	if err != nil {
		t.Fatal(err)
	}
	for waits.Next() {
		var ticket, kind, target, state, by string
		var version int64
		if err := waits.Scan(&ticket, &kind, &target, &state, &version, &by); err != nil {
			t.Fatal(err)
		}
		if kind != "approval" || state != "open" || version != 1 || by != "system" {
			t.Fatalf("08006 wrote a %s wait on %s, %s at version %d by %s; want an open approval wait at version 1 by the system",
				kind, ticket, state, version, by)
		}
		if _, dup := got[ticket]; dup {
			t.Fatalf("08006 gave %s two approval waits", ticket)
		}
		got[ticket] = target
	}
	waits.Close()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("08006's approval waits by ticket are %v; the tickets waiting for approval, by state, are %v", got, want)
	}
	return len(got)
}
