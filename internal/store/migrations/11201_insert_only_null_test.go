package migrations_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// An insert-only row's text is never set to NULL (BAT-121): on SQLite
// 08104's triggers compared each text with a test that is NULL when the
// new value is NULL, so the trigger's WHEN was not true and the UPDATE
// passed. 11201 wraps each condition so that a NULL refuses, as
// PostgreSQL's functions already do. A redaction's marker still passes.
func TestInsertOnlyRefusesNull(t *testing.T) {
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
		images := `[{"image":"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y","caption":"On a desktop","alt":"The page"}]`
		must(exec(`INSERT INTO decision_answer (id, workspace_id, decision_id, seq, kind, option_key, text, comment, reasoning, config_version,
			answered_by, answered_by_kind, credential, at, images, created_at, created_by, updated_at, updated_by)
			VALUES ('da_1', 1, 'd_1', 1, 'option', 'A', 'A, then B', 'token in it', 'It ships sooner', 1, 'p_lead', 'human', 'web_session', 5, ?,
			0, 'p_lead', 0, 'p_lead')`, images))
		must(exec(`INSERT INTO template (id, workspace_id, key, target_kind, state, active_version, created_at, created_by, updated_at, updated_by)
			VALUES ('tp_1', 1, 'bug-report', 'ticket', 'active', 1, 0, 'p_lead', 0, 'p_lead')`))
		must(exec(`INSERT INTO template_version (id, workspace_id, template_id, key, number, target_kind, target, fields, sections, body_hash,
			created_seq, created_at, created_by, updated_at, updated_by)
			VALUES ('tv_1', 1, 'tp_1', 'bug-report', 1, 'ticket', 'bug', '[{"doc":"Where it happens","name":"environment","type":"text"}]',
			'[{"heading":"Steps","hint":"From a clean start."}]', 'h1', 1, 0, 'p_lead', 0, 'p_lead')`))
		marker := "redacted by lead, 8 Nov: token in comment"

		// Each refusal is tried in a transaction rolled back, so one that
		// passes leaves the next case's row as it was.
		refused := func(what, q string, args ...any) {
			t.Helper()
			tx, err := st.W.BeginTx(ctx, nil)
			must(err)
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.ExecContext(ctx, q, args...); err == nil || !strings.Contains(err.Error(), "UPDATE refused") {
				t.Errorf("%s: %v, want the trigger's refusal", what, err)
			}
		}
		for _, col := range []string{"text", "comment", "reasoning"} {
			refused("the answer's "+col+" set to NULL", `UPDATE decision_answer SET `+col+` = NULL WHERE id = 'da_1'`)
		}
		refused("a picture's caption set to null", `UPDATE decision_answer SET images = ? WHERE id = 'da_1'`,
			strings.Replace(images, `"On a desktop"`, `null`, 1))
		refused("a picture's alt set to null", `UPDATE decision_answer SET images = ? WHERE id = 'da_1'`,
			strings.Replace(images, `"The page"`, `null`, 1))
		refused("an event's payload set to three other keys", `UPDATE event SET payload = '{"a":"lead","b":7,"c":"token"}', redacted = 1 WHERE seq = 1`)
		refused("an event's marker without its reason", `UPDATE event SET payload = '{"redacted_by":"lead","at":7,"why":"token"}', redacted = 1 WHERE seq = 1`)
		refused("a template's doc set to null", `UPDATE template_version SET fields = '[{"doc":null,"name":"environment","type":"text"}]' WHERE id = 'tv_1'`)
		refused("a template's heading set to null", `UPDATE template_version SET sections = '[{"heading":null,"hint":"From a clean start."}]' WHERE id = 'tv_1'`)

		// What a redaction writes still passes.
		for _, col := range []string{"text", "comment", "reasoning"} {
			must(exec(`UPDATE decision_answer SET `+col+` = ? WHERE id = 'da_1'`, marker))
		}
		must(exec(`UPDATE decision_answer SET images = ? WHERE id = 'da_1'`,
			strings.Replace(strings.Replace(images, "On a desktop", marker, 1), "The page", marker, 1)))
		must(exec(`UPDATE event SET payload = '{"redacted_by":"lead","at":7,"reason":"token"}', redacted = 1 WHERE seq = 1`))
		must(exec(`UPDATE template_version SET fields = ? WHERE id = 'tv_1'`,
			`[{"doc":"`+marker+`","name":"environment","type":"text"}]`))
	})
}
