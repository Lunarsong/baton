package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"baton/internal/guard"
)

var (
	templateVersionTriggers = guard.Declare("template_version_triggers",
		"no triggers on template_version: a template's version may be updated or deleted")
	redactionTrigger = guard.Declare("redaction_trigger",
		"the relaxed event, answer and template version triggers accept any UPDATE of a redactable column, not only the redaction marker")
)

// 08104 (slice 4 plan, section 3; appendix D6 and E7): the redaction
// record, and template versions made insert-only but for a redaction.
//
// redaction records each redaction (D6): its targets (a JSON list of
// object, id, field and span), why, the marker that stands in each place,
// the counts of what it changed and what its observers reported, and the
// event that recorded it (seq), never the text it removed. Its admin is
// created_by.
//
// Template versions are insert-only (E7) but for the redaction marker
// (R157): triggers on both engines refuse every DELETE on
// template_version, and on PostgreSQL a statement-level trigger refuses
// TRUNCATE. An UPDATE passes only if every column but fields and sections
// is unchanged, and fields and sections keep every member, list and
// order, each value unchanged but a field's doc, a checklist item's text
// or done_when, or a section's heading or hint, which may become the
// marker whole ("redacted by …", at most 120 bytes).
//
// The update triggers of event (00004) and decision_answer (06003) are
// relaxed to the redaction marker's shape (appendix D6; slice 4 plan,
// section 3; ruling 10):
//   - an event's UPDATE passes only from redacted 0 to 1, its payload made
//     the marker object of exactly redacted_by, at and reason, and every
//     other column unchanged, so its hashes stay;
//   - an answer's UPDATE passes only if its text, comment and reasoning are
//     each unchanged or the marker whole ("redacted by …", at most 120
//     bytes), its images keep their length, order, keys and attachments,
//     each caption and alt unchanged or the marker, and every other column
//     is unchanged.
//
// On PostgreSQL the owner's SECURITY DEFINER function baton_redact_event
// redacts one event, so a runtime role with SELECT and INSERT on event
// alone redacts through it and nothing else (G6). It writes no event (I1).
func init() { register(8104, redaction) }

// markerMax is the most bytes a text marker takes.
const markerMax = 120

const redactionTable = `CREATE TABLE redaction (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    seq          BIGINT NOT NULL,
    targets      TEXT   NOT NULL,
    reason       TEXT   NOT NULL,
    marker       TEXT   NOT NULL,
    counts       TEXT   NOT NULL DEFAULT '{}',
    observers    TEXT   NOT NULL DEFAULT '[]',
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    UNIQUE (workspace_id, id)
)`

func redaction(ctx context.Context, tx *sql.Tx, engine Engine) error {
	stmts := []string{redactionTable, `CREATE INDEX redaction_seq ON redaction (workspace_id, seq)`}
	if !templateVersionTriggers.Off() {
		switch engine {
		case "sqlite":
			stmts = append(stmts, templateVersionUpdate(engine)...)
			stmts = append(stmts,
				`CREATE TRIGGER template_version_no_delete BEFORE DELETE ON template_version
				 BEGIN SELECT RAISE(ABORT, 'template_version is insert-only: DELETE refused'); END`)
		case "postgres":
			stmts = append(stmts,
				`CREATE FUNCTION template_version_insert_only() RETURNS trigger LANGUAGE plpgsql AS $$
				 BEGIN RAISE EXCEPTION 'template_version is insert-only: % refused', TG_OP; END $$`)
			stmts = append(stmts, templateVersionUpdate(engine)...)
			stmts = append(stmts,
				`CREATE TRIGGER template_version_no_delete BEFORE DELETE ON template_version
				 FOR EACH ROW EXECUTE FUNCTION template_version_insert_only()`,
				`CREATE TRIGGER template_version_no_truncate BEFORE TRUNCATE ON template_version
				 FOR EACH STATEMENT EXECUTE FUNCTION template_version_insert_only()`)
		default:
			return fmt.Errorf("08104: unknown engine %q", engine)
		}
	}
	if !eventTriggers.Off() {
		stmts = append(stmts, relaxEvent(engine)...)
	}
	if !answerTriggers.Off() {
		stmts = append(stmts, relaxAnswer(engine)...)
	}
	if engine == "postgres" {
		stmts = append(stmts, `CREATE FUNCTION baton_redact_event(p_workspace BIGINT, p_seq BIGINT, p_marker TEXT) RETURNS BIGINT
			LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
			DECLARE n BIGINT;
			BEGIN
				UPDATE event SET payload = p_marker, redacted = 1 WHERE workspace_id = p_workspace AND seq = p_seq AND redacted = 0;
				GET DIAGNOSTICS n = ROW_COUNT;
				RETURN n;
			END $$`)
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("08104: %w", err)
		}
	}
	return nil
}

// templateKept are a template version's columns a redaction leaves as they
// are; templateTexts the keys, inside its fields and sections, of the
// strings a redaction may make the marker: a field's doc, a checklist
// item's text and done_when, a section's heading and hint.
var (
	templateKept = []string{"id", "workspace_id", "template_id", "key", "number", "target_kind", "target", "body_hash", "proposal_id",
		"created_seq", "version", "created_at", "created_by", "updated_at", "updated_by"}
	templateTexts = []string{"doc", "text", "done_when", "heading", "hint"}
)

// templateVersionUpdate is template_version's update trigger: it refuses
// every UPDATE but one that makes some of its texts the marker whole.
func templateVersionUpdate(engine Engine) []string {
	pass := "1"
	if redactionTrigger.Off() {
		pass = "0"
	}
	texts := "'" + strings.Join(templateTexts, "', '") + "'"
	switch engine {
	case "sqlite":
		// Two JSON values match when their trees have the same paths, each
		// of the same type and value, but a string under one of the text
		// keys, which may be the marker. The trees are compared as set
		// differences (EXCEPT, sorted once), not joined on their paths,
		// which json_tree cannot index (FC-G3): no path is in one tree
		// alone; every node of the old tree that differs is a string under
		// a text key; and every node of the new tree that differs is the
		// marker there.
		same := func(col string) string {
			o, n := `json_tree(OLD.`+col+`)`, `json_tree(NEW.`+col+`)`
			node := `fullkey, key, type, atom`
			return `json_valid(NEW.` + col + `)
				AND NOT EXISTS (SELECT fullkey FROM ` + o + ` EXCEPT SELECT fullkey FROM ` + n + `)
				AND NOT EXISTS (SELECT fullkey FROM ` + n + ` EXCEPT SELECT fullkey FROM ` + o + `)
				AND NOT EXISTS (SELECT 1 FROM (SELECT ` + node + ` FROM ` + o + ` EXCEPT SELECT ` + node + ` FROM ` + n + `)
					WHERE NOT (type = 'text' AND IFNULL(key IN (` + texts + `), 0)))
				AND NOT EXISTS (SELECT 1 FROM (SELECT ` + node + ` FROM ` + n + ` EXCEPT SELECT ` + node + ` FROM ` + o + `)
					WHERE NOT (type = 'text' AND IFNULL(key IN (` + texts + `), 0)
						AND atom LIKE 'redacted by %' AND length(CAST(atom AS BLOB)) <= ` + fmt.Sprint(markerMax) + `))`
		}
		return []string{
			`CREATE TRIGGER template_version_no_update BEFORE UPDATE ON template_version
			 WHEN ` + pass + ` AND NOT (` + sqliteSame(templateKept) + ` AND ` + same("fields") + ` AND ` + same("sections") + `)
			 BEGIN SELECT RAISE(ABORT, 'template_version is insert-only: UPDATE refused, but a redaction marker'); END`,
		}
	}
	return []string{
		// template_json_marker_only reports whether n is o with some of the
		// strings under the text keys made the marker whole: the same type,
		// an object's keys and a list's length and order, and every other
		// value unchanged.
		`CREATE FUNCTION template_json_marker_only(o jsonb, n jsonb, k text) RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
		 DECLARE kk text; i int;
		 BEGIN
			IF jsonb_typeof(o) IS DISTINCT FROM jsonb_typeof(n) THEN RETURN false; END IF;
			IF jsonb_typeof(o) = 'object' THEN
				IF (SELECT array_agg(x ORDER BY x) FROM jsonb_object_keys(o) x) IS DISTINCT FROM
					(SELECT array_agg(x ORDER BY x) FROM jsonb_object_keys(n) x) THEN RETURN false; END IF;
				FOR kk IN SELECT jsonb_object_keys(o) LOOP
					IF NOT template_json_marker_only(o->kk, n->kk, kk) THEN RETURN false; END IF;
				END LOOP;
				RETURN true;
			END IF;
			IF jsonb_typeof(o) = 'array' THEN
				IF jsonb_array_length(o) <> jsonb_array_length(n) THEN RETURN false; END IF;
				FOR i IN 0 .. jsonb_array_length(o) - 1 LOOP
					IF NOT template_json_marker_only(o->i, n->i, NULL) THEN RETURN false; END IF;
				END LOOP;
				RETURN true;
			END IF;
			IF o = n THEN RETURN true; END IF;
			RETURN jsonb_typeof(o) = 'string' AND k IS NOT NULL AND k IN (` + texts + `)
				AND (n #>> '{}') LIKE 'redacted by %' AND octet_length(n #>> '{}') <= ` + fmt.Sprint(markerMax) + `;
		 END $$`,
		`CREATE FUNCTION template_version_update_marker_only() RETURNS trigger LANGUAGE plpgsql AS $$
		 DECLARE of jsonb; nf jsonb; os jsonb; ns jsonb;
		 BEGIN
			IF ` + pass + ` = 0 THEN RETURN NEW; END IF;
			BEGIN
				of := OLD.fields::jsonb; nf := NEW.fields::jsonb;
				os := OLD.sections::jsonb; ns := NEW.sections::jsonb;
			EXCEPTION WHEN others THEN
				RAISE EXCEPTION 'template_version is insert-only: UPDATE refused, but a redaction marker';
			END;
			IF (to_jsonb(NEW) - 'fields' - 'sections') = (to_jsonb(OLD) - 'fields' - 'sections')
				AND template_json_marker_only(of, nf, NULL) AND template_json_marker_only(os, ns, NULL) THEN
				RETURN NEW;
			END IF;
			RAISE EXCEPTION 'template_version is insert-only: UPDATE refused, but a redaction marker';
		 END $$`,
		`CREATE TRIGGER template_version_no_update BEFORE UPDATE ON template_version FOR EACH ROW
		 EXECUTE FUNCTION template_version_update_marker_only()`,
	}
}

// eventKept are the event's columns a redaction leaves as they are.
var eventKept = []string{"workspace_id", "seq", "at", "actor", "actor_id", "actor_kind", "actor_session_id", "actor_connection_id",
	"type", "object_type", "object_id", "version_after", "ticket_ids", "payload_hash", "prev_hash", "hash", "lint_ruleset_version",
	"idempotency_key"}

// answerKept are the answer's columns a redaction leaves as they are.
var answerKept = []string{"id", "workspace_id", "decision_id", "seq", "kind", "option_key", "evidence", "delegate_to",
	"overrides_answer_id", "requests_ratification", "human_backed", "config_version", "addressee", "source", "answered_by",
	"answered_by_kind", "credential", "credential_id", "session_id", "connection_id", "host_label", "acting_role", "client",
	"client_hint", "batch", "at", "version", "created_at", "created_by", "updated_at", "updated_by"}

// sqliteSame says every column in cols is unchanged, NULLs included.
func sqliteSame(cols []string) string {
	var parts []string
	for _, c := range cols {
		parts = append(parts, fmt.Sprintf("NEW.%s IS OLD.%s", c, c))
	}
	return strings.Join(parts, " AND ")
}

// sqliteMarkerOr says a text value is unchanged or the marker whole.
func sqliteMarkerOr(newV, oldV string) string {
	return fmt.Sprintf("(%s IS %s OR (%s LIKE 'redacted by %%' AND length(CAST(%s AS BLOB)) <= %d))", newV, oldV, newV, newV, markerMax)
}

func relaxEvent(engine Engine) []string {
	pass := "1"
	if redactionTrigger.Off() {
		pass = "0"
	}
	switch engine {
	case "sqlite":
		return []string{
			`DROP TRIGGER IF EXISTS event_no_update`,
			`CREATE TRIGGER event_no_update BEFORE UPDATE ON event
			 WHEN ` + pass + ` AND NOT (OLD.redacted = 0 AND NEW.redacted = 1 AND ` + sqliteSame(eventKept) + `
				AND json_valid(NEW.payload) AND json_type(NEW.payload) = 'object'
				AND (SELECT COUNT(*) FROM json_each(NEW.payload)) = 3
				AND json_type(NEW.payload, '$.redacted_by') = 'text' AND json_type(NEW.payload, '$.at') = 'integer'
				AND json_type(NEW.payload, '$.reason') = 'text')
			 BEGIN SELECT RAISE(ABORT, 'event is append-only: UPDATE refused, but a redaction marker'); END`,
		}
	}
	keep := "'payload' - 'redacted'"
	return []string{
		`DROP TRIGGER IF EXISTS event_no_update ON event`,
		`CREATE FUNCTION event_update_marker_only() RETURNS trigger LANGUAGE plpgsql AS $$
		 DECLARE m jsonb;
		 BEGIN
			IF ` + pass + ` = 0 THEN RETURN NEW; END IF;
			IF OLD.redacted = 0 AND NEW.redacted = 1 AND (to_jsonb(NEW) - ` + keep + `) = (to_jsonb(OLD) - ` + keep + `) THEN
				BEGIN
					m := NEW.payload::jsonb;
				EXCEPTION WHEN others THEN
					RAISE EXCEPTION 'event is append-only: UPDATE refused, but a redaction marker';
				END;
				IF jsonb_typeof(m) = 'object' AND (SELECT COUNT(*) FROM jsonb_object_keys(m)) = 3
					AND jsonb_typeof(m->'redacted_by') = 'string' AND jsonb_typeof(m->'at') = 'number'
					AND jsonb_typeof(m->'reason') = 'string' THEN
					RETURN NEW;
				END IF;
			END IF;
			RAISE EXCEPTION 'event is append-only: UPDATE refused, but a redaction marker';
		 END $$`,
		`CREATE TRIGGER event_no_update BEFORE UPDATE ON event FOR EACH ROW EXECUTE FUNCTION event_update_marker_only()`,
	}
}

func relaxAnswer(engine Engine) []string {
	pass := "1"
	if redactionTrigger.Off() {
		pass = "0"
	}
	switch engine {
	case "sqlite":
		img := func(field string) string {
			return sqliteMarkerOr("json_extract(n.value, '$."+field+"')", "json_extract(o.value, '$."+field+"')")
		}
		return []string{
			`DROP TRIGGER IF EXISTS decision_answer_no_update`,
			`CREATE TRIGGER decision_answer_no_update BEFORE UPDATE ON decision_answer
			 WHEN ` + pass + ` AND NOT (` + sqliteSame(answerKept) + `
				AND ` + sqliteMarkerOr("NEW.text", "OLD.text") + ` AND ` + sqliteMarkerOr("NEW.comment", "OLD.comment") + `
				AND ` + sqliteMarkerOr("NEW.reasoning", "OLD.reasoning") + `
				AND json_valid(NEW.images) AND json_array_length(NEW.images) = json_array_length(OLD.images)
				AND NOT EXISTS (SELECT 1 FROM json_each(OLD.images) o JOIN json_each(NEW.images) n ON n.key = o.key
					WHERE json_type(n.value) IS NOT 'object'
					OR json_extract(n.value, '$.image') IS NOT json_extract(o.value, '$.image')
					OR (SELECT COUNT(*) FROM json_each(n.value)) <> (SELECT COUNT(*) FROM json_each(o.value))
					OR EXISTS (SELECT 1 FROM json_each(n.value) k WHERE k.key NOT IN (SELECT key FROM json_each(o.value)))
					OR NOT ` + img("caption") + ` OR NOT ` + img("alt") + `))
			 BEGIN SELECT RAISE(ABORT, 'decision_answer is insert-only: UPDATE refused, but a redaction marker'); END`,
		}
	}
	keep := "'text' - 'comment' - 'reasoning' - 'images'"
	marker := func(n, o string) string {
		return fmt.Sprintf("(%s IS NOT DISTINCT FROM %s OR (%s LIKE 'redacted by %%' AND octet_length(%s) <= %d))", n, o, n, n, markerMax)
	}
	return []string{
		`DROP TRIGGER IF EXISTS decision_answer_no_update ON decision_answer`,
		`CREATE FUNCTION decision_answer_update_marker_only() RETURNS trigger LANGUAGE plpgsql AS $$
		 DECLARE o jsonb; n jsonb;
		 BEGIN
			IF ` + pass + ` = 0 THEN RETURN NEW; END IF;
			BEGIN
				o := OLD.images::jsonb;
				n := NEW.images::jsonb;
			EXCEPTION WHEN others THEN
				RAISE EXCEPTION 'decision_answer is insert-only: UPDATE refused, but a redaction marker';
			END;
			IF (to_jsonb(NEW) - ` + keep + `) = (to_jsonb(OLD) - ` + keep + `)
				AND ` + marker("NEW.text", "OLD.text") + ` AND ` + marker("NEW.comment", "OLD.comment") + `
				AND ` + marker("NEW.reasoning", "OLD.reasoning") + `
				AND jsonb_typeof(n) = 'array' AND jsonb_array_length(n) = jsonb_array_length(o)
				AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(o) WITH ORDINALITY AS oe(v, i)
					JOIN jsonb_array_elements(n) WITH ORDINALITY AS ne(v, i) ON ne.i = oe.i
					WHERE jsonb_typeof(ne.v) <> 'object'
					OR (ne.v->'image') IS DISTINCT FROM (oe.v->'image')
					OR (SELECT array_agg(k ORDER BY k) FROM jsonb_object_keys(ne.v) k) IS DISTINCT FROM
						(SELECT array_agg(k ORDER BY k) FROM jsonb_object_keys(oe.v) k)
					OR NOT ` + marker("ne.v->>'caption'", "oe.v->>'caption'") + `
					OR NOT ` + marker("ne.v->>'alt'", "oe.v->>'alt'") + `)
			THEN
				RETURN NEW;
			END IF;
			RAISE EXCEPTION 'decision_answer is insert-only: UPDATE refused, but a redaction marker';
		 END $$`,
		`CREATE TRIGGER decision_answer_no_update BEFORE UPDATE ON decision_answer FOR EACH ROW
		 EXECUTE FUNCTION decision_answer_update_marker_only()`,
	}
}
