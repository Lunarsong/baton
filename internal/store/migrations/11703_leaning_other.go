package migrations

import (
	"context"
	"database/sql"
)

// 11703 (R422, BAT-200): a leaning on a decision can be Other, the
// person's own words instead of an option. leaning gains other (the
// words, byte for byte, empty for an option's leaning), and option_key
// takes NULL, which an Other leaning holds. The table keeps its key and
// its one leaning per person and subject. PostgreSQL drops the column's
// NOT NULL in place; SQLite cannot, so it copies the table into one that
// allows it, as 11701 made it with other added. Nothing refers to
// leaning, and nothing is indexed or triggered on it but its keys.
//
// Down takes the Other leanings out (they have no option to keep), then
// drops the words and makes option_key NOT NULL again.
func init() { registerWithDown(11703, leaningOtherUp, leaningOtherDown) }

// leaningTable is 11701's leaning, with option_key NOT NULL or not, and
// other or not.
func leaningTable(name string, other bool) string {
	optionKey, words := "option_key   TEXT   NOT NULL,", ""
	if other {
		optionKey, words = "option_key   TEXT,", "\n    other        TEXT   NOT NULL DEFAULT '',"
	}
	return `CREATE TABLE ` + name + ` (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    subject      TEXT   NOT NULL,
    subject_id   TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    ` + optionKey + `
    line         TEXT   NOT NULL DEFAULT '',` + words + `
    seq          BIGINT NOT NULL,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    UNIQUE (workspace_id, subject, subject_id, actor_id)
)`
}

// leaningCopy rebuilds leaning on SQLite: into the new shape, the columns
// both shapes have, then in place of the old.
func leaningCopy(other bool) []string {
	const cols = `id, workspace_id, subject, subject_id, actor_id, option_key, line, seq, version, created_at, created_by, updated_at, updated_by`
	return []string{
		leaningTable("leaning_next", other),
		`INSERT INTO leaning_next (` + cols + `) SELECT ` + cols + ` FROM leaning`,
		`DROP TABLE leaning`,
		`ALTER TABLE leaning_next RENAME TO leaning`,
	}
}

func leaningOtherUp(ctx context.Context, tx *sql.Tx, engine Engine) error {
	stmts := leaningCopy(true)
	if engine == "postgres" {
		stmts = []string{
			`ALTER TABLE leaning ADD COLUMN other TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE leaning ALTER COLUMN option_key DROP NOT NULL`,
		}
	}
	return execAll(ctx, tx, stmts)
}

func leaningOtherDown(ctx context.Context, tx *sql.Tx, engine Engine) error {
	stmts := append([]string{`DELETE FROM leaning WHERE option_key IS NULL`}, leaningCopy(false)...)
	if engine == "postgres" {
		stmts = []string{
			`DELETE FROM leaning WHERE option_key IS NULL`,
			`ALTER TABLE leaning DROP COLUMN other`,
			`ALTER TABLE leaning ALTER COLUMN option_key SET NOT NULL`,
		}
	}
	return execAll(ctx, tx, stmts)
}

func execAll(ctx context.Context, tx *sql.Tx, stmts []string) error {
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
