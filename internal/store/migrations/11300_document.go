package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"baton/internal/guard"
)

var documentVersionTriggers = guard.Declare("document_version_triggers",
	"no triggers on document_version: a document's version may be updated or deleted")

// 11300 (design-docs plan, section 3; R316 H, R321): a document is a
// ticket of the design type, and these tables hold what a ticket does not.
// document: one row per document, its current version, its agent and the
// repository path and commit it was imported from, indexed by workspace
// and by agent. document_version: each
// version, its text plain markdown and sections each heading's hidden id
// (P2's A); saved_by and approved_by name who saved and approved it,
// approver_session_id the approving session, edited 1 where a person
// approved with their own edits (R338), applied_onto the version an
// approval was applied onto when its document was saved since the
// proposal's version (R350), restore_of the version a restore copied.
// document_ref: the names the current version's sections cite, rebuilt on
// every save (P3's A). document_ask: a person's ask of the document's agent
// to update sections, open until closed_seq.
//
// Document versions are insert-only, as template versions are (08104), but
// for the redaction marker (R322): triggers on both engines refuse every
// DELETE on document_version, and on PostgreSQL a statement-level trigger
// refuses TRUNCATE. An UPDATE passes only if every column but text, note
// and sections is unchanged, sections keeps every member, key, value and
// order but a heading, and the text, the note and each heading stay as
// they are or become the marker whole ("redacted by …", at most 120
// bytes): the places a redaction reaches. It is a Go migration for the
// triggers' dialects. No data, no event (I1).
func init() { registerWithDown(11300, documentUp, documentDown) }

var documentTables = []string{
	`CREATE TABLE document (
    workspace_id    BIGINT NOT NULL REFERENCES workspace (id),
    ticket_id       TEXT   NOT NULL PRIMARY KEY REFERENCES ticket (id),
    current_version BIGINT NOT NULL DEFAULT 0,
    agent_actor_id  TEXT,
    repo_path       TEXT,
    repo_commit     TEXT,
    version         BIGINT NOT NULL DEFAULT 1,
    created_at      BIGINT NOT NULL,
    created_by      TEXT   NOT NULL,
    updated_at      BIGINT NOT NULL,
    updated_by      TEXT   NOT NULL
)`,
	`CREATE INDEX document_workspace ON document (workspace_id)`,
	`CREATE INDEX document_agent ON document (agent_actor_id)`,
	`CREATE TABLE document_version (
    id                  TEXT   NOT NULL PRIMARY KEY,
    workspace_id        BIGINT NOT NULL,
    ticket_id           TEXT   NOT NULL,
    number              BIGINT NOT NULL,
    text                TEXT   NOT NULL,
    sections            TEXT   NOT NULL DEFAULT '[]',
    body_hash           TEXT   NOT NULL,
    note                TEXT,
    saved_by            TEXT   NOT NULL,
    approved_by         TEXT,
    approver_session_id TEXT,
    edited              BIGINT NOT NULL DEFAULT 0,
    applied_onto        BIGINT,
    proposal_id         TEXT,
    restore_of          BIGINT,
    import_commit       TEXT,
    created_seq         BIGINT NOT NULL,
    version             BIGINT NOT NULL DEFAULT 1,
    created_at          BIGINT NOT NULL,
    created_by          TEXT   NOT NULL,
    updated_at          BIGINT NOT NULL,
    updated_by          TEXT   NOT NULL,
    UNIQUE (ticket_id, number)
)`,
	`CREATE TABLE document_ref (
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    section_id   TEXT   NOT NULL,
    kind         TEXT   NOT NULL,
    name         TEXT   NOT NULL,
    seen_seq     BIGINT NOT NULL,
    PRIMARY KEY (ticket_id, section_id, kind, name)
)`,
	`CREATE INDEX document_ref_name ON document_ref (workspace_id, kind, name)`,
	`CREATE TABLE document_ask (
    id             TEXT   NOT NULL PRIMARY KEY,
    workspace_id   BIGINT NOT NULL,
    ticket_id      TEXT   NOT NULL,
    section_ids    TEXT   NOT NULL DEFAULT '[]',
    agent_actor_id TEXT   NOT NULL,
    asked_by       TEXT   NOT NULL,
    note           TEXT,
    created_seq    BIGINT NOT NULL,
    closed_seq     BIGINT,
    version        BIGINT NOT NULL DEFAULT 1,
    created_at     BIGINT NOT NULL,
    created_by     TEXT   NOT NULL,
    updated_at     BIGINT NOT NULL,
    updated_by     TEXT   NOT NULL
)`,
	`CREATE INDEX document_ask_ticket ON document_ask (ticket_id, closed_seq)`,
	`CREATE INDEX document_ask_agent ON document_ask (agent_actor_id, closed_seq)`,
}

// documentVersionKept are a document version's columns a redaction leaves
// as they are.
var documentVersionKept = []string{"id", "workspace_id", "ticket_id", "number", "body_hash", "saved_by", "approved_by",
	"approver_session_id", "edited", "applied_onto", "proposal_id", "restore_of", "import_commit", "created_seq", "version", "created_at", "created_by",
	"updated_at", "updated_by"}

// documentVersionMarkerMax is the marker's bound as each dialect's SQL
// reads it.
var documentVersionMarkerMax = fmt.Sprint(markerMax)

func documentUp(ctx context.Context, tx *sql.Tx, engine Engine) error {
	stmts := append([]string{}, documentTables...)
	if !documentVersionTriggers.Off() {
		switch engine {
		case "sqlite":
			// sections matches as 08104's template JSON does: the same
			// paths, each of the same type and value, but a heading, which
			// may be the marker. The trees are compared as set differences.
			// A NULL anywhere refuses.
			o, n := `json_tree(OLD.sections)`, `json_tree(NEW.sections)`
			node := `fullkey, key, type, atom`
			sections := `json_valid(NEW.sections)
				AND NOT EXISTS (SELECT fullkey FROM ` + o + ` EXCEPT SELECT fullkey FROM ` + n + `)
				AND NOT EXISTS (SELECT fullkey FROM ` + n + ` EXCEPT SELECT fullkey FROM ` + o + `)
				AND NOT EXISTS (SELECT 1 FROM (SELECT ` + node + ` FROM ` + o + ` EXCEPT SELECT ` + node + ` FROM ` + n + `)
					WHERE NOT (type = 'text' AND IFNULL(key = 'heading', 0)))
				AND NOT EXISTS (SELECT 1 FROM (SELECT ` + node + ` FROM ` + n + ` EXCEPT SELECT ` + node + ` FROM ` + o + `)
					WHERE NOT (type = 'text' AND IFNULL(key = 'heading', 0)
						AND atom LIKE 'redacted by %' AND length(CAST(atom AS BLOB)) <= ` + documentVersionMarkerMax + `))`
			stmts = append(stmts,
				`CREATE TRIGGER document_version_no_update BEFORE UPDATE ON document_version
				 WHEN NOT IFNULL((`+sqliteSame(documentVersionKept)+` AND `+sqliteMarkerOr("NEW.text", "OLD.text")+`
					AND `+sqliteMarkerOr("NEW.note", "OLD.note")+` AND `+sections+`), 0)
				 BEGIN SELECT RAISE(ABORT, 'document_version is insert-only: UPDATE refused, but a redaction marker'); END`,
				`CREATE TRIGGER document_version_no_delete BEFORE DELETE ON document_version
				 BEGIN SELECT RAISE(ABORT, 'document_version is insert-only: DELETE refused'); END`)
		case "postgres":
			marker := func(n, o string) string {
				return fmt.Sprintf("(%s IS NOT DISTINCT FROM %s OR (%s LIKE 'redacted by %%' AND octet_length(%s) <= %d))", n, o, n, n, markerMax)
			}
			stmts = append(stmts,
				`CREATE FUNCTION document_version_insert_only() RETURNS trigger LANGUAGE plpgsql AS $$
				 BEGIN RAISE EXCEPTION 'document_version is insert-only: % refused', TG_OP; END $$`,
				// document_json_marker_only reports whether n is o with some
				// of its headings made the marker whole: the same type, an
				// object's keys and a list's length and order, and every
				// other value unchanged.
				`CREATE FUNCTION document_json_marker_only(o jsonb, n jsonb, k text) RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
				 DECLARE kk text; i int;
				 BEGIN
					IF jsonb_typeof(o) IS DISTINCT FROM jsonb_typeof(n) THEN RETURN false; END IF;
					IF jsonb_typeof(o) = 'object' THEN
						IF (SELECT array_agg(x ORDER BY x) FROM jsonb_object_keys(o) x) IS DISTINCT FROM
							(SELECT array_agg(x ORDER BY x) FROM jsonb_object_keys(n) x) THEN RETURN false; END IF;
						FOR kk IN SELECT jsonb_object_keys(o) LOOP
							IF NOT document_json_marker_only(o->kk, n->kk, kk) THEN RETURN false; END IF;
						END LOOP;
						RETURN true;
					END IF;
					IF jsonb_typeof(o) = 'array' THEN
						IF jsonb_array_length(o) <> jsonb_array_length(n) THEN RETURN false; END IF;
						FOR i IN 0 .. jsonb_array_length(o) - 1 LOOP
							IF NOT document_json_marker_only(o->i, n->i, NULL) THEN RETURN false; END IF;
						END LOOP;
						RETURN true;
					END IF;
					IF o = n THEN RETURN true; END IF;
					RETURN jsonb_typeof(o) = 'string' AND k IS NOT DISTINCT FROM 'heading'
						AND (n #>> '{}') LIKE 'redacted by %' AND octet_length(n #>> '{}') <= `+documentVersionMarkerMax+`;
				 END $$`,
				`CREATE FUNCTION document_version_update_marker_only() RETURNS trigger LANGUAGE plpgsql AS $$
				 DECLARE os jsonb; ns jsonb;
				 BEGIN
					BEGIN
						os := OLD.sections::jsonb; ns := NEW.sections::jsonb;
					EXCEPTION WHEN others THEN
						RAISE EXCEPTION 'document_version is insert-only: UPDATE refused, but a redaction marker';
					END;
					IF (to_jsonb(NEW) - 'text' - 'note' - 'sections') = (to_jsonb(OLD) - 'text' - 'note' - 'sections')
						AND `+marker("NEW.text", "OLD.text")+` AND `+marker("NEW.note", "OLD.note")+`
						AND document_json_marker_only(os, ns, NULL) THEN
						RETURN NEW;
					END IF;
					RAISE EXCEPTION 'document_version is insert-only: UPDATE refused, but a redaction marker';
				 END $$`,
				`CREATE TRIGGER document_version_no_update BEFORE UPDATE ON document_version
				 FOR EACH ROW EXECUTE FUNCTION document_version_update_marker_only()`,
				`CREATE TRIGGER document_version_no_delete BEFORE DELETE ON document_version
				 FOR EACH ROW EXECUTE FUNCTION document_version_insert_only()`,
				`CREATE TRIGGER document_version_no_truncate BEFORE TRUNCATE ON document_version
				 FOR EACH STATEMENT EXECUTE FUNCTION document_version_insert_only()`)
		default:
			return fmt.Errorf("11300: unknown engine %q", engine)
		}
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("11300: %w", err)
		}
	}
	return nil
}

// documentDown drops the tables, their triggers with them, and on
// PostgreSQL the triggers' functions.
func documentDown(ctx context.Context, tx *sql.Tx, engine Engine) error {
	stmts := []string{`DROP TABLE document_ask`, `DROP TABLE document_ref`, `DROP TABLE document_version`, `DROP TABLE document`}
	if engine == "postgres" {
		stmts = append(stmts, `DROP FUNCTION IF EXISTS document_version_insert_only()`,
			`DROP FUNCTION IF EXISTS document_version_update_marker_only()`,
			`DROP FUNCTION IF EXISTS document_json_marker_only(jsonb, jsonb, text)`)
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("11300 down: %w", err)
		}
	}
	return nil
}
