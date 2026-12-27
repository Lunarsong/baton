package migrations_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// Decision answers are insert-only (I13, appendix E7; slice 2b plan,
// section 3): 06003's triggers refuse every UPDATE and DELETE on
// decision_answer, on both engines, and TRUNCATE on PostgreSQL, so an
// answer's words never change but by slice 4's audited redaction. An
// insert is accepted. Guard answer_triggers.
func TestAnswersInsertOnly(t *testing.T) {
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
		must(exec(`INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state, raised_by, raised_by_kind,
			created_seq, created_at, created_by, updated_at, updated_by)
			VALUES ('d_1', 1, 1, 'scope', 'Which applies first?', 'any_human', 'answered', 'p_impl', 'agent', 1, 0, 'p_impl', 0, 'p_impl')`))
		words := "A, but list the discount above the gift card.\r\n​👍"
		must(exec(`INSERT INTO decision_answer (id, workspace_id, decision_id, seq, kind, option_key, text, config_version, answered_by,
			answered_by_kind, credential, at, created_at, created_by, updated_at, updated_by)
			VALUES ('da_1', 1, 'd_1', 2, 'change', 'A', ?, 1, 'p_lead', 'human', 'web_session', 0, 0, 'p_lead', 0, 'p_lead')`, words))

		refused := func(what, q string) {
			t.Helper()
			err := exec(q)
			if err == nil || !strings.Contains(err.Error(), "insert-only") {
				t.Errorf("%s: %v, want the insert-only refusal", what, err)
			}
		}
		refused("UPDATE of the text", `UPDATE decision_answer SET text = 'B, edited' WHERE id = 'da_1'`)
		refused("UPDATE of the answerer", `UPDATE decision_answer SET answered_by = 'p_other' WHERE id = 'da_1'`)
		refused("DELETE", `DELETE FROM decision_answer WHERE id = 'da_1'`)
		if eng == store.Postgres {
			refused("TRUNCATE", `TRUNCATE decision_answer`)
		}
		var n int
		var text, by string
		must(st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM decision_answer").Scan(&n))
		must(st.R.QueryRowContext(ctx, "SELECT text, answered_by FROM decision_answer WHERE id = 'da_1'").Scan(&text, &by))
		if n != 1 || text != words || by != "p_lead" {
			t.Fatalf("after the refusals: %d answers, text %q by %s; want 1, the words as written, by p_lead", n, text, by)
		}
	})
}
