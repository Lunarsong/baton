package migrations_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// Template versions are insert-only (appendix E7; slice 4 plan, section
// 3) but for the redaction marker (R157): 08104's triggers refuse every
// DELETE on template_version, on both engines, and TRUNCATE on
// PostgreSQL, and every UPDATE but one that makes a field's doc, a
// checklist item's text or done_when, or a section's heading or hint the
// marker whole, keeping every other value, member, list and order. So a
// ticket created from a version always names the fields and sections it
// was checked against, and a redaction reaches the text. Guards
// template_version_triggers and redaction_trigger.
func TestTemplateVersionsInsertOnly(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.OpenEmpty(t, eng)
		exec := func(q string, args ...any) error {
			_, err := st.W.ExecContext(ctx, q, args...)
			return err
		}
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (1, 'PA', 'Project A', '{}', 0, 'system', 0, 'system')`))
		must(exec(`INSERT INTO template (id, workspace_id, key, target_kind, state, active_version, created_at, created_by, updated_at, updated_by)
			VALUES ('tp_1', 1, 'bug-report', 'ticket', 'active', 1, 0, 'p_lead', 0, 'p_lead')`))
		fields := `[{"doc":"Where it happens","name":"environment","required":true,"type":"text"},` +
			`{"name":"browser","type":"enum","values":["firefox","safari"]},` +
			`{"items":[{"done_when":"A failing test shows it","text":"Reproduce it"}],"name":"checks","type":"checklist"}]`
		sections := `[{"heading":"Steps","hint":"From a clean start.","required":true},{"heading":"Expected"}]`
		must(exec(`INSERT INTO template_version (id, workspace_id, template_id, key, number, target_kind, target, fields, sections, body_hash,
			created_seq, created_at, created_by, updated_at, updated_by)
			VALUES ('tv_1', 1, 'tp_1', 'bug-report', 1, 'ticket', 'bug', ?, ?, 'h1', 1, 0, 'p_lead', 0, 'p_lead')`, fields, sections))

		marker := "redacted by lead, 29 Oct: a host name"
		refused := func(what, q string, args ...any) {
			t.Helper()
			err := exec(q, args...)
			if err == nil || !strings.Contains(err.Error(), "insert-only") {
				t.Errorf("%s: %v, want the insert-only refusal", what, err)
			}
		}
		set := func(col, from, to string) string {
			v := fields
			if col == "sections" {
				v = sections
			}
			if !strings.Contains(v, from) {
				t.Fatalf("%s holds no %s", col, from)
			}
			return strings.Replace(v, from, to, 1)
		}
		refused("UPDATE of the fields to none", `UPDATE template_version SET fields = '[]' WHERE id = 'tv_1'`)
		refused("UPDATE of the number", `UPDATE template_version SET number = 2 WHERE id = 'tv_1'`)
		refused("a doc set to other text", `UPDATE template_version SET fields = ? WHERE id = 'tv_1'`, set("fields", "Where it happens", "Anywhere"))
		refused("a field's name set to the marker", `UPDATE template_version SET fields = ? WHERE id = 'tv_1'`,
			set("fields", `"environment"`, `"`+marker+`"`))
		refused("an enum's value set to the marker", `UPDATE template_version SET fields = ? WHERE id = 'tv_1'`, set("fields", "safari", marker))
		refused("a field made optional", `UPDATE template_version SET fields = ? WHERE id = 'tv_1'`, set("fields", `"required":true`, `"required":false`))
		refused("a key added", `UPDATE template_version SET fields = ? WHERE id = 'tv_1'`, set("fields", `"type":"text"`, `"type":"text","max":9`))
		refused("an item added", `UPDATE template_version SET fields = ? WHERE id = 'tv_1'`,
			set("fields", `"text":"Reproduce it"}`, `"text":"Reproduce it"},{"text":"More"}`))
		refused("two sections swapped", `UPDATE template_version SET sections = ? WHERE id = 'tv_1'`,
			`[{"heading":"Expected"},{"heading":"Steps","hint":"From a clean start.","required":true}]`)
		refused("a hint set to a marker past 120 bytes", `UPDATE template_version SET sections = ? WHERE id = 'tv_1'`,
			set("sections", "From a clean start.", "redacted by "+strings.Repeat("x", 120)))
		refused("the body hash moved with a marker", `UPDATE template_version SET sections = ?, body_hash = 'h2' WHERE id = 'tv_1'`,
			set("sections", "From a clean start.", marker))
		refused("fields that are no JSON", `UPDATE template_version SET fields = 'redacted by lead' WHERE id = 'tv_1'`)
		refused("DELETE", `DELETE FROM template_version WHERE id = 'tv_1'`)
		if eng == store.Postgres {
			refused("TRUNCATE", `TRUNCATE template_version`)
		}
		var n int
		var got string
		must(st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM template_version").Scan(&n))
		must(st.R.QueryRowContext(ctx, "SELECT fields FROM template_version WHERE id = 'tv_1'").Scan(&got))
		if n != 1 || got != fields {
			t.Fatalf("after the refusals: %d versions, fields %s; want 1, as written", n, got)
		}

		// What a redaction writes is accepted: a doc, an item's text and
		// done_when, a heading and a hint, each the marker whole.
		redacted := strings.NewReplacer("Where it happens", marker, "A failing test shows it", marker, "Reproduce it", marker).Replace(fields)
		must(exec(`UPDATE template_version SET fields = ? WHERE id = 'tv_1'`, redacted))
		must(exec(`UPDATE template_version SET sections = ? WHERE id = 'tv_1'`,
			strings.NewReplacer("Steps", marker, "From a clean start.", marker).Replace(sections)))
		must(st.R.QueryRowContext(ctx, "SELECT fields FROM template_version WHERE id = 'tv_1'").Scan(&got))
		if !strings.Contains(got, marker) || strings.Contains(got, "Where it happens") {
			t.Errorf("the redacted fields read %s", got)
		}
		// The pointer row is not insert-only: activating a version moves it.
		must(exec(`UPDATE template SET active_version = 1, version = 2 WHERE id = 'tp_1'`))
	})
}

// TestTriggersAcceptOnlyMarker: after 08104 an event is updated only to the
// redaction marker, keeping every other column, and an answer only by
// making a text field or a picture's caption or alt the marker whole,
// keeping its pictures' length, order, keys and attachments (slice 4 plan,
// section 3; ruling 10). Everything else is refused on both engines. Guard
// redaction_trigger.
func TestTriggersAcceptOnlyMarker(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.OpenEmpty(t, eng)
		exec := func(q string, args ...any) error {
			_, err := st.W.ExecContext(ctx, q, args...)
			return err
		}
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (1, 'PA', 'Project A', '{}', 0, 'system', 0, 'system')`))
		must(exec(`INSERT INTO event (workspace_id, seq, at, actor, actor_id, actor_kind, actor_session_id, actor_connection_id, type,
			object_type, object_id, version_after, ticket_ids, payload, payload_hash, prev_hash, hash, lint_ruleset_version, idempotency_key, redacted)
			VALUES (1, 1, 5, '{}', 'p_lead', 'human', '', '', 'entry.appended', 'entry', 'e_1', 1, '[]', '{"body":"a secret"}', 'ph', '', 'h', 2, '', 0)`))
		must(exec(`INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state, raised_by, raised_by_kind, created_seq,
			created_at, created_by, updated_at, updated_by) VALUES ('d_1', 1, 1, 'scope', 'Which?', 'role:owner', 'answered', 'p_lead', 'human', 1,
			0, 'p_lead', 0, 'p_lead')`))
		images := `[{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y","caption":"On a desktop","alt":"The page"},{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"}]`
		must(exec(`INSERT INTO decision_answer (id, workspace_id, decision_id, seq, kind, option_key, text, comment, config_version, answered_by,
			answered_by_kind, credential, at, images, created_at, created_by, updated_at, updated_by)
			VALUES ('da_1', 1, 'd_1', 1, 'option', 'A', 'A, then B', 'token in it', 1, 'p_lead', 'human', 'web_session', 5, ?, 0, 'p_lead', 0, 'p_lead')`,
			images))
		marker := "redacted by lead, 27 Oct: token in comment"
		eventMarker := `{"redacted_by":"lead","at":7,"reason":"token"}`

		refused := func(what, q string, args ...any) {
			t.Helper()
			if err := exec(q, args...); err == nil {
				t.Errorf("%s was accepted", what)
			}
		}
		// The event: only to the marker, every other column kept.
		refused("an event's payload set to other text", `UPDATE event SET payload = '{"body":"other"}', redacted = 1 WHERE seq = 1`)
		refused("an event's payload set to the marker without redacted", `UPDATE event SET payload = ? WHERE seq = 1`, eventMarker)
		refused("an event's marker with a fourth key", `UPDATE event SET payload = '{"redacted_by":"lead","at":7,"reason":"x","more":1}', redacted = 1 WHERE seq = 1`)
		refused("an event's hash changed with its marker", `UPDATE event SET payload = ?, redacted = 1, hash = 'h2' WHERE seq = 1`, eventMarker)
		refused("an event's type changed", `UPDATE event SET type = 'note.added' WHERE seq = 1`)
		// The answer: its pictures keep their place.
		swap := strings.Replace(images, "9Y\"", "9X\"", 1)
		refused("a picture swapped for another attachment", `UPDATE decision_answer SET images = ? WHERE id = 'da_1'`, swap)
		refused("a picture dropped", `UPDATE decision_answer SET images = '[{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}]' WHERE id = 'da_1'`)
		refused("a picture added", `UPDATE decision_answer SET images = ? WHERE id = 'da_1'`,
			strings.TrimSuffix(images, "]")+`,{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9W"}]`)
		refused("two pictures reordered", `UPDATE decision_answer SET images = '[{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"},{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y","caption":"On a desktop","alt":"The page"}]' WHERE id = 'da_1'`)
		refused("a key added to a picture", `UPDATE decision_answer SET images = ? WHERE id = 'da_1'`,
			strings.Replace(images, `"alt":"The page"`, `"alt":"The page","note":"x"`, 1))
		refused("a caption set to other text", `UPDATE decision_answer SET images = ? WHERE id = 'da_1'`, strings.Replace(images, "On a desktop", "On a phone", 1))
		refused("a comment set to other text", `UPDATE decision_answer SET comment = 'nothing to see' WHERE id = 'da_1'`)
		refused("a marker past 120 bytes", `UPDATE decision_answer SET comment = ? WHERE id = 'da_1'`, "redacted by "+strings.Repeat("x", 120))
		refused("the option changed with a marker", `UPDATE decision_answer SET comment = ?, option_key = 'B' WHERE id = 'da_1'`, marker)
		refused("the version moved with a marker", `UPDATE decision_answer SET comment = ?, version = 2 WHERE id = 'da_1'`, marker)

		// What a redaction writes is accepted.
		must(exec(`UPDATE event SET payload = ?, redacted = 1 WHERE seq = 1`, eventMarker))
		must(exec(`UPDATE decision_answer SET comment = ? WHERE id = 'da_1'`, marker))
		must(exec(`UPDATE decision_answer SET images = ? WHERE id = 'da_1'`, strings.Replace(strings.Replace(images, "On a desktop", marker, 1),
			"The page", marker, 1)))
		refused("an event redacted twice", `UPDATE event SET payload = ?, redacted = 1 WHERE seq = 1`, `{"redacted_by":"x","at":8,"reason":"y"}`)
		refused("a delete", `DELETE FROM decision_answer WHERE id = 'da_1'`)
		if eng == store.Postgres {
			// G6: the owner's function redacts one event, through the
			// same trigger.
			must(exec(`INSERT INTO event (workspace_id, seq, at, actor, actor_id, actor_kind, actor_session_id, actor_connection_id, type,
				object_type, object_id, version_after, ticket_ids, payload, payload_hash, prev_hash, hash, lint_ruleset_version, idempotency_key, redacted)
				VALUES (1, 2, 6, '{}', 'p_lead', 'human', '', '', 'entry.appended', 'entry', 'e_2', 1, '[]', '{"body":"x"}', 'ph2', 'h', 'h2', 2, '', 0)`))
			var n int64
			must(st.W.QueryRowContext(ctx, `SELECT baton_redact_event(1, 2, ?)`, eventMarker).Scan(&n))
			if n != 1 {
				t.Errorf("baton_redact_event redacted %d events", n)
			}
			if err := st.W.QueryRowContext(ctx, `SELECT baton_redact_event(1, 1, '{"body":"x"}')`).Scan(&n); err == nil && n > 0 {
				t.Error("baton_redact_event wrote something other than the marker")
			}
		}
	})
}
