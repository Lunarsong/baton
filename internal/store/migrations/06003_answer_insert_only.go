package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"baton/internal/guard"
)

var answerTriggers = guard.Declare("answer_triggers",
	"no triggers on decision_answer: an answer may be updated or deleted")

// Decision answers are insert-only (I13, appendix E7; slice 2b plan,
// section 3): triggers on both engines refuse every UPDATE and DELETE on
// decision_answer, as 00004's do on event, and on PostgreSQL a
// statement-level trigger refuses TRUNCATE. Slice 4's audited redaction
// relaxes the update trigger to the redaction marker's shape.
func init() { register(6003, answerInsertOnly) }

func answerInsertOnly(ctx context.Context, tx *sql.Tx, engine Engine) error {
	if answerTriggers.Off() {
		return nil
	}
	var stmts []string
	switch engine {
	case "sqlite":
		stmts = []string{
			`CREATE TRIGGER decision_answer_no_update BEFORE UPDATE ON decision_answer
			 BEGIN SELECT RAISE(ABORT, 'decision_answer is insert-only: UPDATE refused'); END`,
			`CREATE TRIGGER decision_answer_no_delete BEFORE DELETE ON decision_answer
			 BEGIN SELECT RAISE(ABORT, 'decision_answer is insert-only: DELETE refused'); END`,
		}
	case "postgres":
		stmts = []string{
			`CREATE FUNCTION decision_answer_insert_only() RETURNS trigger LANGUAGE plpgsql AS $$
			 BEGIN RAISE EXCEPTION 'decision_answer is insert-only: % refused', TG_OP; END $$`,
			`CREATE TRIGGER decision_answer_no_update BEFORE UPDATE ON decision_answer
			 FOR EACH ROW EXECUTE FUNCTION decision_answer_insert_only()`,
			`CREATE TRIGGER decision_answer_no_delete BEFORE DELETE ON decision_answer
			 FOR EACH ROW EXECUTE FUNCTION decision_answer_insert_only()`,
			`CREATE TRIGGER decision_answer_no_truncate BEFORE TRUNCATE ON decision_answer
			 FOR EACH STATEMENT EXECUTE FUNCTION decision_answer_insert_only()`,
		}
	default:
		return fmt.Errorf("decision_answer triggers: unknown engine %q", engine)
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("decision_answer triggers: %w", err)
		}
	}
	return nil
}
