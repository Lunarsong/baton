package migrations_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDocumentVersionsInsertOnly (design-docs plan, section 3; R321, R322):
// a document's versions are insert-only, as a template's are, but for the
// redaction marker. 11300's triggers refuse every DELETE on
// document_version, on both engines, and TRUNCATE on PostgreSQL; an UPDATE
// passes only if it makes the version's text, its note or a section's
// heading the marker whole ("redacted by …", at most 120 bytes), keeping
// every other column, section, key and value, so every version saved stays
// as it was saved but for what a redaction reaches. The document's own row
// still moves. Guard document_version_triggers.
func TestDocumentVersionsInsertOnly(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.OpenEmpty(t, eng)
		exec := func(q string, args ...any) error {
			_, err := st.W.ExecContext(ctx, q, args...)
			return err
		}
		sections := `[{"id":"s_1","heading":"Plan","level":1},{"id":"s_2","heading":"Risks","level":2}]`
		for _, q := range []string{
			`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
				VALUES (1, 'PA', 'Project A', '{}', 0, 'system', 0, 'system')`,
			`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, state_entered_at, updated_seq,
				created_at, created_by, updated_at, updated_by) VALUES ('t_1', 1, 1, 'design', 'A design', 'draft', 'normal', 0, 1, 0, 'p_lead', 0, 'p_lead')`,
			`INSERT INTO document (workspace_id, ticket_id, current_version, created_at, created_by, updated_at, updated_by)
				VALUES (1, 't_1', 1, 0, 'p_lead', 0, 'p_lead')`,
			`INSERT INTO document_version (id, workspace_id, ticket_id, number, text, sections, body_hash, note, saved_by, created_seq,
				created_at, created_by, updated_at, updated_by) VALUES ('dv_1', 1, 't_1', 1, '# Plan', '` + sections + `', 'h1', 'first', 'p_lead', 1, 0, 'p_lead', 0, 'p_lead')`,
		} {
			if err := exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		marker := "redacted by lead, 8 Nov: a host name"
		long := "redacted by " + strings.Repeat("x", 120)
		refused := func(what, q string, args ...any) {
			t.Helper()
			if err := exec(q, args...); err == nil || !strings.Contains(err.Error(), "insert-only") {
				t.Errorf("%s: %v, want the insert-only refusal", what, err)
			}
		}
		refused("the text set to other text", `UPDATE document_version SET text = '# Changed' WHERE id = 'dv_1'`)
		refused("the note set to other text", `UPDATE document_version SET note = 'second' WHERE id = 'dv_1'`)
		refused("the note cleared", `UPDATE document_version SET note = NULL WHERE id = 'dv_1'`)
		refused("the text set to a marker past 120 bytes", `UPDATE document_version SET text = ? WHERE id = 'dv_1'`, long)
		refused("the body hash moved with a marker", `UPDATE document_version SET text = ?, body_hash = 'h2' WHERE id = 'dv_1'`, marker)
		refused("the version moved", `UPDATE document_version SET version = version + 1 WHERE id = 'dv_1'`)
		refused("the number moved with a marker", `UPDATE document_version SET note = ?, number = 2 WHERE id = 'dv_1'`, marker)
		refused("a heading set to other text", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
			strings.Replace(sections, `"Plan"`, `"Goals"`, 1))
		refused("a heading set to a marker past 120 bytes", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
			strings.Replace(sections, `"Plan"`, `"`+long+`"`, 1))
		refused("a section's id set to the marker", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
			strings.Replace(sections, `"s_1"`, `"`+marker+`"`, 1))
		refused("a level changed with a heading's marker", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
			strings.Replace(strings.Replace(sections, `"Plan"`, `"`+marker+`"`, 1), `"level":2`, `"level":3`, 1))
		refused("a section added", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
			strings.Replace(sections, `]`, `,{"id":"s_3","heading":"`+marker+`","level":2}]`, 1))
		refused("a key added", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
			strings.Replace(sections, `"level":1`, `"level":1,"start":0`, 1))
		refused("sections that are no JSON", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`, marker)
		refused("DELETE", `DELETE FROM document_version WHERE id = 'dv_1'`)
		if eng == store.Postgres {
			refused("TRUNCATE", `TRUNCATE document_version`)
		}
		var text, note, got string
		read := func() {
			t.Helper()
			if err := st.R.QueryRowContext(ctx, `SELECT text, note, sections FROM document_version WHERE id = 'dv_1'`).Scan(&text, &note, &got); err != nil {
				t.Fatalf("the version is gone: %v", err)
			}
		}
		read()
		if text != "# Plan" || note != "first" || got != sections {
			t.Errorf("the version reads %q, %q, %s; want it as saved", text, note, got)
		}
		// What a redaction writes passes: the text, the note and a heading,
		// each the marker whole, one at a time or in one UPDATE, as
		// redaction writes a row once; its JSON may come back with its keys
		// in another order.
		for _, step := range []struct {
			what, q string
			args    []any
		}{
			{"the text made the marker", `UPDATE document_version SET text = ? WHERE id = 'dv_1'`, []any{marker}},
			{"the note made the marker", `UPDATE document_version SET note = ? WHERE id = 'dv_1'`, []any{marker}},
			{"a heading made the marker, keys reordered", `UPDATE document_version SET sections = ? WHERE id = 'dv_1'`,
				[]any{`[{"heading":"` + marker + `","id":"s_1","level":1},{"heading":"Risks","id":"s_2","level":2}]`}},
			{"all three in one UPDATE", `UPDATE document_version SET text = ?, sections = ?, note = ? WHERE id = 'dv_1'`,
				[]any{marker, `[{"heading":"` + marker + `","id":"s_1","level":1},{"heading":"` + marker + `","id":"s_2","level":2}]`, marker}},
		} {
			if err := exec(step.q, step.args...); err != nil {
				t.Errorf("%s: %v, want it to pass", step.what, err)
			}
		}
		read()
		if text != marker || note != marker || strings.Contains(got, "Plan") || strings.Contains(got, "Risks") || !strings.Contains(got, "s_2") {
			t.Errorf("the redacted version reads %q, %q, %s", text, note, got)
		}
		// The document's row is not insert-only: a save moves its current
		// version.
		if err := exec(`UPDATE document SET current_version = 2, version = version + 1 WHERE ticket_id = 't_1'`); err != nil {
			t.Errorf("moving the document's current version: %v", err)
		}
	})
}
