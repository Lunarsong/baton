package migrations_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// TestDesignDocumentsMigrations (design-docs plan, section 3; R316 H): on
// a world at batch 22's last migration, 11200, with arcs' tables, types
// and an arc type set, migrations 11300 to 11304 apply on both engines and
// write no event; their tables start empty, with document's and
// document_ask's indexes, every membership reads its comments beside each
// section, and 11304 marks exactly the workspaces with tickets of the type
// design and no design_type, whatever types their configs name (R322): a
// config that dropped the type, or names none, still has those tickets.
// Down to 11200 and up again applies alike.
func TestDesignDocumentsMigrations(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st, err := store.Open(ctx, store.Options{Engine: eng, DSN: testenv.DSN(t, eng), SkipMigrate: true, NonDurable: true})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		dialect := goose.DialectSQLite3
		if eng == store.Postgres {
			dialect = goose.DialectPostgres
		}
		p, err := goose.NewProvider(dialect, st.W.Raw(), migrations.SQL,
			goose.WithGoMigrations(migrations.Go(migrations.Engine(eng))...), goose.WithDisableGlobalRegistry(true))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.UpTo(ctx, 11200); err != nil {
			t.Fatalf("migrating to 11200: %v", err)
		}
		exec := func(q string) {
			t.Helper()
			if _, err := st.W.ExecContext(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		// PA names design with a design ticket and no design_type: marked.
		// PD's config dropped the type design and kept its ticket, and PE's
		// names no types: both marked. PB has a design_type; PC no design
		// ticket. Each has a member.
		worlds := []struct {
			id               int64
			key, config, typ string
		}{
			{1, "PA", `{"types":["task","design"],"arc_type":"arc"}`, "design"},
			{2, "PB", `{"types":["design"],"design_type":"design-2"}`, "design"},
			{3, "PC", `{"types":["task","design"]}`, "task"},
			{4, "PD", `{"types":["task"]}`, "design"},
			{5, "PE", `{}`, "design"},
		}
		exec(`INSERT INTO actor (id, kind, handle, created_at, created_by, updated_at, updated_by)
			VALUES ('p_lead', 'person', 'lead', 0, 'system', 0, 'system'), ('a_impl', 'agent', 'impl', 0, 'system', 0, 'system')`)
		for _, w := range worlds {
			exec(fmt.Sprintf(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
				VALUES (%d, '%s', 'Project %s', '%s', 0, 'system', 0, 'system')`, w.id, w.key, w.key, w.config))
			exec(fmt.Sprintf(`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, state_entered_at, updated_seq,
				created_at, created_by, updated_at, updated_by) VALUES ('t_%d', %d, 1, '%s', 'A ticket', 'backlog', 'normal', 0, 1, 0, 'system', 0, 'system')`,
				w.id, w.id, w.typ))
			exec(fmt.Sprintf(`INSERT INTO membership (workspace_id, actor_id, access, created_at, created_by, updated_at, updated_by)
				VALUES (%d, 'p_lead', 'write', 0, 'system', 0, 'system')`, w.id))
		}
		exec(`INSERT INTO membership (workspace_id, actor_id, access, created_at, created_by, updated_at, updated_by)
			VALUES (1, 'a_impl', 'write', 0, 'system', 0, 'system')`)
		exec(`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, state_entered_at, updated_seq,
			created_at, created_by, updated_at, updated_by) VALUES ('t_arc', 1, 2, 'arc', 'An arc', 'planning', 'normal', 0, 2, 0, 'system', 0, 'system')`)
		exec(`INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
			VALUES (1, 'a_impl', 'ask_as_question', 'entry', 'e_1', 't_1', 0)`)
		count := func(q string) int {
			t.Helper()
			var n int
			if err := st.R.QueryRowContext(ctx, q).Scan(&n); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			return n
		}
		events := count(`SELECT COUNT(*) FROM event`)
		for round := range 2 {
			if _, err := p.Up(ctx); err != nil {
				t.Fatalf("round %d: migrating up: %v", round, err)
			}
			if v, err := p.GetDBVersion(ctx); err != nil || v < 11304 {
				t.Fatalf("round %d: the database is at %d (%v), want 11304 or later", round, v, err)
			}
			if n := count(`SELECT COUNT(*) FROM event`); n != events {
				t.Errorf("round %d: %d events, want %d: a migration writes none", round, n, events)
			}
			for _, table := range []string{"document", "document_version", "document_ref", "document_ask", "document_comment",
				"document_comment_mention"} {
				if n := count(`SELECT COUNT(*) FROM ` + table); n != 0 {
					t.Errorf("round %d: %s holds %d rows, want none", round, table, n)
				}
			}
			if n := count(`SELECT COUNT(*) FROM membership WHERE doc_comments = ''`); n != len(worlds)+1 {
				t.Errorf("round %d: %d memberships read their comments beside each section, want all %d", round, n, len(worlds)+1)
			}
			indexes := `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name IN `
			if eng == store.Postgres {
				indexes = `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname IN `
			}
			if n := count(indexes + `('document_workspace', 'document_agent', 'document_ask_agent')`); n != 3 {
				t.Errorf("round %d: %d of document's and document_ask's indexes by workspace and agent, want 3", round, n)
			}
			rows, err := st.R.QueryContext(ctx, `SELECT workspace_id FROM design_type_upgrade ORDER BY workspace_id`)
			if err != nil {
				t.Fatal(err)
			}
			var marked []int64
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					t.Fatal(err)
				}
				marked = append(marked, id)
			}
			rows.Close()
			if fmt.Sprint(marked) != "[1 4 5]" {
				t.Errorf("round %d: marked %v, want [1 4 5]: PA, PD and PE have a design ticket and no design_type", round, marked)
			}
			if round == 0 {
				if _, err := p.DownTo(ctx, 11200); err != nil {
					t.Fatalf("migrating down to 11200: %v", err)
				}
			}
		}
	})
}
