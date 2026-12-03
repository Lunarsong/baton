package namescan

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// TestResidue is the residue scan (RS-I09; R115a, ruling 14). By default it reads
// the four converted world fixtures, which must all exist. Three variables
// point it elsewhere, read-only:
//   - BATON_RESIDUE_DATA=DIR: a SQLite data directory's baton.db (the
//     owner's rehearsal copy, and CHECK and DIR at the cutover);
//   - BATON_RESIDUE_DATABASE_URL=URL: a PostgreSQL database;
//   - BATON_RESIDUE_FIXTURES=DIR: every *.json fixture in DIR, instead of
//     the four.
func TestResidue(t *testing.T) {
	m := Default()
	var sets []Dataset
	switch {
	case os.Getenv("BATON_RESIDUE_DATA") != "":
		ds, err := ReadSQLite(filepath.Join(os.Getenv("BATON_RESIDUE_DATA"), "baton.db"))
		if err != nil {
			t.Fatal(err)
		}
		sets = append(sets, ds)
	case os.Getenv("BATON_RESIDUE_DATABASE_URL") != "":
		ds, err := ReadPostgres(os.Getenv("BATON_RESIDUE_DATABASE_URL"))
		if err != nil {
			t.Fatal(err)
		}
		sets = append(sets, ds)
	default:
		var paths []string
		if dir := os.Getenv("BATON_RESIDUE_FIXTURES"); dir != "" {
			found, err := filepath.Glob(filepath.Join(dir, "*.json"))
			if err != nil || len(found) == 0 {
				t.Fatalf("BATON_RESIDUE_FIXTURES=%s holds no *.json fixture (%v)", dir, err)
			}
			paths = found
		} else {
			root, err := RepoRoot(".")
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range WorldFixtures {
				paths = append(paths, filepath.Join(root, filepath.FromSlash(p)))
			}
		}
		for _, p := range paths {
			ds, err := ReadFixture(p)
			if err != nil {
				t.Error(err)
				continue
			}
			sets = append(sets, ds)
		}
	}
	var found []Finding
	for _, ds := range sets {
		r := Residue(ds, m)
		found = append(found, r.Findings...)
		places := make([]string, 0, len(r.Allowed))
		for p := range r.Allowed {
			places = append(places, p)
		}
		sort.Strings(places)
		t.Logf("%s: %d strings read; user text holding a word, by allowlisted place:", ds.Name, r.Values)
		for _, p := range places {
			t.Logf("  %s: %d", p, r.Allowed[p])
		}
	}
	report(t, found)
}

// seededFixture is a scratch fixture in testdata's form. Each place that
// holds a stand-in word is either user text the allowlist names or a place
// the scan must report.
func seededFixture() map[string]any {
	j := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		return string(b)
	}
	return map[string]any{
		"meta":   map[string]any{"migration": 7003, "events": 8, "note": "a world with a wombat"},
		"logins": map[string]any{"wombat": "secret"},
		"tables": map[string]any{
			"actor":        []any{map[string]any{"id": "a_1", "kind": "agent", "handle": "wombat-1", "display_name": "Wombat"}},
			"wombat_table": []any{map[string]any{"id": "x"}},
			"credential":   []any{map[string]any{"id": "cr_1", "kind": "wombat_token", "label": "my wombat", "wombat_id": "c_1"}},
			"security_event": []any{map[string]any{"id": "se_1", "code": "pangolins_mismatch",
				"bucket": "1|wombat-typed|127.0.0.1|pangolins_mismatch|r1"}},
			"workspace": []any{map[string]any{"id": 1, "key": "WOMBAT", "name": "Wombat works",
				"config": j(map[string]any{"labels": []any{"wombat"}, "fields": map[string]any{"wombat_notes": map[string]any{"type": "text", "wombat": 1}},
					"workflow": map[string]any{"transitions": []any{
						map[string]any{"to": "done", "guards": map[string]any{"no_open_waits": []any{"decision", "wombat"}}}}}})}},
			"ticket": []any{map[string]any{"id": "t_1", "title": "x",
				"fields": j(map[string]any{"wombat_check": []any{map[string]any{"wombat_col": "ok"}}, "notes": map[string]any{"wombat": "x"}})}},
			"wait": []any{map[string]any{"id": "w_1", "target": "wombat:wombat", "owed_by": j([]any{"role:wombat", "me"}), "reason": "wombat"}},
			// Slice 2c's places (slice 2c plan, section 2, Names).
			"item": []any{map[string]any{"id": "i_1", "text": "a wombat", "done_when": "wombat done", "drop_reason": "no wombat", "detail": "the wombat notes", "state": "wombat",
				"owner": "role:wombat", "evidence": j([]any{map[string]any{"url": "https://wombat.example.org/1"}})}},
			"link":           []any{map[string]any{"id": "l_1", "url": "https://wombat.example.org/pr/1", "kind": "wombat"}},
			"event_audience": []any{map[string]any{"workspace_id": 1, "seq": 3, "party": "role:wombat"}},
			"decision": []any{map[string]any{"id": "d_1", "question": "x", "looks": j([]any{map[string]any{"url": "https://wombat.example.org/m",
				"label": "the wombat mock-up", "kind": "design"}})}},
			"idempotency": []any{map[string]any{"key": "k:wombat", "op": "wombat.add",
				"target":        j(map[string]any{"handle": "wombat-1", "id": "c_1"}),
				"response_body": j(map[string]any{"wombat": map[string]any{"handle": "wombat-1", "kind": "wombat"}, "items": []any{map[string]any{"title": "a wombat"}}})}},
			"event": []any{
				map[string]any{"workspace_id": 0, "seq": 1, "type": "workspace.created", "object_type": "workspace", "object_id": "WOMBAT",
					"actor":   j(map[string]any{"id": "a_1", "handle": "wombat-1", "kind": "agent", "credential": "wombat_token"}),
					"payload": j(map[string]any{"key": "WOMBAT", "name": "Wombat works", "wombat": 1})},
				map[string]any{"workspace_id": 1, "seq": 1, "type": "config.changed", "object_type": "config", "object_id": "WOMBAT",
					"actor": j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"proposal": "WOMBAT-P1", "config": map[string]any{"labels": []any{"wombat"}, "workflow": map[string]any{"transitions": []any{
						map[string]any{"guards": map[string]any{"no_open_waits": []any{"wombat"}}}}}}})},
				map[string]any{"workspace_id": 1, "seq": 2, "type": "wombat.added", "object_type": "ticket", "object_id": "t_wombat",
					"idempotency_key": "fixture:wombat",
					"actor":           j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload":         j(map[string]any{"title": "wombat"})},
				map[string]any{"workspace_id": 1, "seq": 3, "type": "wait.added", "object_type": "wait", "object_id": "w_1",
					"actor": j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"ticket": "WOMBAT-1", "kind": "wombat", "target": "a_1", "name": "wombat-1", "reason": "the wombat",
						"owed_by": "role:wombat", "owed_to": "a_1", "condition": map[string]any{"ref": "wombat", "event": "wombat.done"}})},
				map[string]any{"workspace_id": 1, "seq": 4, "type": "item.updated", "object_type": "item", "object_id": "i_1",
					"actor": j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"ticket": "WOMBAT-1", "reason": "wombat", "set": map[string]any{"text": "a wombat", "drop_reason": "wombat",
						"detail": "wombat notes", "state": "wombat"}, "was": map[string]any{"owner": "wombat-1", "detail": "old wombat notes"}})},
				map[string]any{"workspace_id": 1, "seq": 5, "type": "link.added", "object_type": "link", "object_id": "l_1",
					"actor":   j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"ticket": "WOMBAT-1", "kind": "external", "url": "https://wombat.example.org/pr/1", "url_kind": "wombat"})},
				map[string]any{"workspace_id": 1, "seq": 6, "type": "decision.raised", "object_type": "decision", "object_id": "d_1",
					"actor": j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"key": "WOMBAT-D1", "question": "x", "about": []any{"WOMBAT-2"},
						"looks": []any{map[string]any{"url": "https://wombat.example.org/m", "label": "wombat", "kind": "design"}}})},
				map[string]any{"workspace_id": 1, "seq": 7, "type": "ticket.updated", "object_type": "ticket", "object_id": "t_1",
					"actor":   j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"key": "WOMBAT-1", "set": map[string]any{"parent": "WOMBAT-2"}, "was": map[string]any{"parent": nil}})},
				map[string]any{"workspace_id": 0, "seq": 2, "type": "session.started", "object_type": "session", "object_id": "s_1",
					"actor":   j(map[string]any{"id": "a_1", "handle": "pat", "kind": "human"}),
					"payload": j(map[string]any{"session": "s_1", "kind": "agent_run", "acting_roles": map[string]any{"WOMBAT": "owner"}})},
			},
		},
	}
}

// seededResidueWant is every place the scan must report in seededFixture.
var seededResidueWant = []string{
	"column credential.wombat_id",
	"event[0].actor at credential",
	"event[0].payload key wombat",
	"event[1].payload at config.workflow.transitions.[].guards.no_open_waits.[]",
	"event[2].object_id",
	"event[2].payload at title",
	"event[2].type",
	"credential[0].kind",
	"idempotency[0].op",
	"idempotency[0].response_body at wombat.kind",
	"idempotency[0].response_body key wombat",
	"meta note",
	"security_event[0].bucket field 4",
	"security_event[0].code",
	"table wombat_table",
	"ticket[0].fields key notes.wombat",
	"wait[0].target (a party's prefix)",
	"workspace[0].config at workflow.transitions.[].guards.no_open_waits.[]",
	"workspace[0].config key fields.wombat_notes.wombat",
	// Slice 2c's: a wait's kind, an item's state and a link's kind and
	// url_kind are Baton's own words.
	"event[3].payload at kind",
	"event[4].payload at set.state",
	"event[5].payload at url_kind",
	"item[0].state",
	"link[0].kind",
}

// seededResidueAllowed is the user text the scan must let through, by
// allowlisted place.
var seededResidueAllowed = map[string]int{
	"actor.display_name":    1,
	"actor.handle":          1,
	"credential.label":      1,
	"event.idempotency_key": 1,
	"event.object_id":       2,
	"event.actor handle":    1,
	"event config.changed payload config.labels.[]":         1,
	"event config.changed payload proposal":                 1,
	"event session.started payload key acting_roles.WOMBAT": 1,
	"event workspace.created payload key":                   1,
	"event workspace.created payload name":                  1,
	"idempotency.key":                                       1,
	"idempotency.response_body items.[].title":              1,
	"idempotency.response_body wombat.handle":               1,
	"idempotency.target handle":                             1,
	"security_event.bucket who":                             1,
	"ticket.fields key wombat_check":                        1,
	"ticket.fields key wombat_check.[].wombat_col":          1,
	"wait.owed_by": 1,
	"wait.reason":  1,
	"wait.target":  1,
	"workspace.config key fields.wombat_notes": 1,
	"workspace.config labels.[]":               1,
	"workspace.key":                            1,
	"workspace.name":                           1,
	// Slice 2c's user text.
	"decision.looks [].label":                      1,
	"decision.looks [].url":                        1,
	"event decision.raised payload about.[]":       1,
	"event decision.raised payload key":            1,
	"event decision.raised payload looks.[].label": 1,
	"event decision.raised payload looks.[].url":   1,
	"event item.updated payload reason":            1,
	"event item.updated payload set.detail":        1,
	"event item.updated payload set.drop_reason":   1,
	"event item.updated payload set.text":          1,
	"event item.updated payload ticket":            1,
	"event item.updated payload was.detail":        1,
	"event item.updated payload was.owner":         1,
	"event link.added payload ticket":              1,
	"event link.added payload url":                 1,
	"event ticket.updated payload key":             1,
	"event ticket.updated payload set.parent":      1,
	"event wait.added payload condition.event":     1,
	"event wait.added payload condition.ref":       1,
	"event wait.added payload name":                1,
	"event wait.added payload owed_by":             1,
	"event wait.added payload reason":              1,
	"event wait.added payload ticket":              1,
	"event_audience.party":                         1,
	"item.detail":                                  1,
	"item.done_when":                               1,
	"item.drop_reason":                             1,
	"item.evidence [].url":                         1,
	"item.owner":                                   1,
	"item.text":                                    1,
	"link.url":                                     1,
}

// TestResidueSeeded plants the stand-in words in a scratch fixture: the
// scan reports every place outside user text, every key but those a person
// chose (a config's field names, a ticket's fields and a table's columns, a
// workspace key keying acting roles), and the wait kinds inside a config,
// and lets each allowlisted place through.
func TestResidueSeeded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seeded-world.json")
	b, err := json.Marshal(seededFixture())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	ds, err := ReadFixture(path)
	if err != nil {
		t.Fatal(err)
	}
	r := Residue(ds, NewMatcher(standInWords))
	var got []string
	for _, f := range r.Findings {
		got = append(got, f.What)
	}
	sort.Strings(got)
	want := append([]string(nil), seededResidueWant...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings:\n got %q\nwant %q", got, want)
	}
	if !reflect.DeepEqual(r.Allowed, seededResidueAllowed) {
		t.Errorf("allowed:\n got %v\nwant %v", r.Allowed, seededResidueAllowed)
	}
}

// TestResidueSeededSQLite builds a scratch SQLite database whose schema and
// rows hold the stand-in words, and reads it as BATON_RESIDUE_DATA does:
// table, column, index and trigger names and the stored schema text are
// reported, and so is a value outside user text.
func TestResidueSeededSQLite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "baton.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range seededSchema {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()
	ds, err := ReadSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	checkSeededDatabase(t, ds)
}

// TestResidueSeededPostgres is the same on PostgreSQL, in a scratch schema
// of the database BATON_TEST_PG_URL names (scripts/with-postgres.sh).
func TestResidueSeededPostgres(t *testing.T) {
	base := os.Getenv("BATON_TEST_PG_URL")
	if base == "" {
		t.Skip("BATON_TEST_PG_URL is not set; run through scripts/with-postgres.sh")
	}
	db, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := fmt.Sprintf("residue_seeded_%d", os.Getpid())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	sdb, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := sdb.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range seededSchemaPostgres {
		if _, err := conn.ExecContext(context.Background(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	conn.Close()
	sdb.Close()
	ds, err := ReadPostgres(u.String())
	if err != nil {
		t.Fatal(err)
	}
	checkSeededDatabase(t, ds)
}

var seededSchema = []string{
	`CREATE TABLE wombat (id TEXT PRIMARY KEY, kind TEXT, handle TEXT)`,
	`CREATE TABLE actor (id TEXT PRIMARY KEY, handle TEXT, display_name TEXT, wombat_id TEXT)`,
	`CREATE INDEX actor_wombat ON actor (wombat_id)`,
	`CREATE TRIGGER wombat_no_update BEFORE UPDATE ON actor BEGIN SELECT RAISE(ABORT, 'no'); END`,
	`INSERT INTO wombat VALUES ('w_1', 'wombat_token', 'x')`,
	`INSERT INTO actor VALUES ('a_1', 'wombat-1', 'Wombat', 'w_1')`,
}

var seededSchemaPostgres = []string{
	`CREATE TABLE wombat (id TEXT PRIMARY KEY, kind TEXT, handle TEXT)`,
	`CREATE TABLE actor (id TEXT PRIMARY KEY, handle TEXT, display_name TEXT, wombat_id TEXT REFERENCES wombat (id))`,
	`CREATE INDEX actor_wombat ON actor (wombat_id)`,
	`CREATE FUNCTION wombat_refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'no'; END $$`,
	`CREATE TRIGGER wombat_no_update BEFORE UPDATE ON actor FOR EACH ROW EXECUTE FUNCTION wombat_refuse()`,
	`INSERT INTO wombat VALUES ('w_1', 'wombat_token', 'x')`,
	`INSERT INTO actor VALUES ('a_1', 'wombat-1', 'Wombat', 'w_1')`,
}

// checkSeededDatabase: every schema name planted is reported, the value
// outside user text is reported, and the actor's handle and display name
// are let through.
func checkSeededDatabase(t *testing.T, ds Dataset) {
	t.Helper()
	r := Residue(ds, NewMatcher(standInWords))
	var got []string
	for _, f := range r.Findings {
		got = append(got, f.What)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"table wombat", "column actor.wombat_id", "index actor_wombat", "trigger wombat_no_update", "wombat[0].kind"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no finding for %q in:\n%s", want, joined)
		}
	}
	for _, p := range []string{"actor.handle", "actor.display_name"} {
		if r.Allowed[p] != 1 {
			t.Errorf("allowed[%s] = %d, want 1 (%v)", p, r.Allowed[p], r.Allowed)
		}
	}
	for _, f := range got {
		if strings.HasPrefix(f, "actor[0].handle") || strings.HasPrefix(f, "actor[0].display_name") {
			t.Errorf("user text reported: %s", f)
		}
	}
}
