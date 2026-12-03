package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"baton/internal/guard"
)

var eventTriggers = guard.Declare("event_triggers",
	"no triggers on event: rows may be updated, deleted and truncated")

// Events are append-only (I2, appendix E7): triggers on both engines refuse
// every UPDATE and DELETE on event, and on PostgreSQL a statement-level
// trigger refuses TRUNCATE. Slice 4 relaxes the update trigger to the
// redaction marker's shape and adds the runtime role without UPDATE, DELETE
// or TRUNCATE on event (G6).
func init() { register(4, eventAppendOnly) }

func eventAppendOnly(ctx context.Context, tx *sql.Tx, engine Engine) error {
	if eventTriggers.Off() {
		return nil
	}
	var stmts []string
	switch engine {
	case "sqlite":
		stmts = []string{
			`CREATE TRIGGER event_no_update BEFORE UPDATE ON event
			 BEGIN SELECT RAISE(ABORT, 'event is append-only: UPDATE refused'); END`,
			`CREATE TRIGGER event_no_delete BEFORE DELETE ON event
			 BEGIN SELECT RAISE(ABORT, 'event is append-only: DELETE refused'); END`,
		}
	case "postgres":
		stmts = []string{
			`CREATE FUNCTION event_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
			 BEGIN RAISE EXCEPTION 'event is append-only: % refused', TG_OP; END $$`,
			`CREATE TRIGGER event_no_update BEFORE UPDATE ON event
			 FOR EACH ROW EXECUTE FUNCTION event_append_only()`,
			`CREATE TRIGGER event_no_delete BEFORE DELETE ON event
			 FOR EACH ROW EXECUTE FUNCTION event_append_only()`,
			`CREATE TRIGGER event_no_truncate BEFORE TRUNCATE ON event
			 FOR EACH STATEMENT EXECUTE FUNCTION event_append_only()`,
		}
	default:
		return fmt.Errorf("event triggers: unknown engine %q", engine)
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("event triggers: %w", err)
		}
	}
	return nil
}
