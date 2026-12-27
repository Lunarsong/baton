package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// A folded copy of every text a ticket holds, for finding a ticket by the
// words in it (BAT-296). It is derived: internal/search writes it, checks
// it and can make it anew from the texts.
//
// search_text has a row for each text: ticket_id is the ticket it is on,
// place says which of its texts it is (title, goal, status, next_step,
// notes, fields, entry, entry_field, step), source_id is the entry's or the
// step's id, empty for the ticket's own six, and folded is the text without
// case, accents and width. A search walks a workspace's tickets from the
// one changed last and asks each for its words, so the key begins with the
// workspace and the ticket, and there is no other index: none would be
// read. On SQLite the rows lie in the key's order (WITHOUT ROWID), a
// ticket's together. PostgreSQL keeps the text as it is, since a search
// reads every byte of it and unpacking took half the time.
//
// search_fill names the tickets whose rows are still to be made, all of
// them at first: the server makes them beside its other work and deletes
// each name with its ticket's rows, so a restart goes on where it was, and
// an empty table says that every text can be found.
//
// No event (I1).
func init() { registerWithDown(12012, searchText, searchTextDown) }

func searchText(ctx context.Context, tx *sql.Tx, engine Engine) error {
	create := `CREATE TABLE search_text (
		workspace_id BIGINT NOT NULL,
		ticket_id    TEXT   NOT NULL,
		place        TEXT   NOT NULL,
		source_id    TEXT   NOT NULL,
		folded       TEXT   NOT NULL,
		PRIMARY KEY (workspace_id, ticket_id, place, source_id)
	)`
	var stmts []string
	switch engine {
	case "sqlite":
		stmts = []string{create + " WITHOUT ROWID"}
	case "postgres":
		stmts = []string{create,
			"ALTER TABLE search_text ALTER COLUMN folded SET STORAGE EXTERNAL",
			"ALTER TABLE search_text SET (toast_tuple_target = 8160)"}
	default:
		return fmt.Errorf("search_text: unknown engine %q", engine)
	}
	stmts = append(stmts,
		"CREATE TABLE search_fill (workspace_id BIGINT NOT NULL, ticket_id TEXT NOT NULL, PRIMARY KEY (workspace_id, ticket_id))",
		"INSERT INTO search_fill (workspace_id, ticket_id) SELECT workspace_id, id FROM ticket")
	return execAll(ctx, tx, stmts)
}

func searchTextDown(ctx context.Context, tx *sql.Tx, _ Engine) error {
	return execAll(ctx, tx, []string{"DROP TABLE search_fill", "DROP TABLE search_text"})
}
