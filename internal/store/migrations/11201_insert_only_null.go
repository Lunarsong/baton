package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"baton/internal/guard"
)

var insertOnlyNull = guard.Declare("insert_only_null",
	"an insert-only row's text set to NULL, or a picture's caption or alt set to null, passes its update trigger, as an event's payload lacking a marker key does on SQLite")

// 11201 (BAT-121): a NULL never passes 08104's update triggers. On SQLite
// each trigger's WHEN was NOT (conditions), and a condition on a NULL is
// NULL, so the WHEN was not true and the UPDATE passed: a decision
// answer's text, comment or reasoning set to NULL; a picture's caption or
// alt set to null; an event's payload whose redacted_by, at or reason is
// missing. Each condition is now IFNULL(..., 0), as document_version's
// is. On PostgreSQL the function's IF refuses a NULL already, but not
// inside the pictures' NOT EXISTS, where a null caption or alt dropped
// the row out of the test; those two are COALESCE(..., false) now. The
// triggers keep redaction_trigger's switch. template_version's trigger
// compares with IS and NOT EXISTS over columns that are never NULL, so
// no NULL reaches its WHEN; it is unchanged.
func init() { register(11201, insertOnlyNullUp) }

func insertOnlyNullUp(ctx context.Context, tx *sql.Tx, engine Engine) error {
	var stmts []string
	if engine == "sqlite" {
		stmts = append(stmts, sqliteAnswerNoNull()...)
		stmts = append(stmts, sqliteEventNoNull()...)
	} else {
		stmts = append(stmts, pgAnswerNoNull())
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// notNull wraps a trigger's condition so that NULL counts as false.
func notNull(cond, falseV string) string {
	if insertOnlyNull.Off() {
		return cond
	}
	return "IFNULL(" + cond + ", " + falseV + ")"
}

// redactionPass is 1 while redaction_trigger is on, as 08104's pass is.
func redactionPass() string {
	if redactionTrigger.Off() {
		return "0"
	}
	return "1"
}

func sqliteAnswerNoNull() []string {
	img := func(field string) string {
		return notNull(sqliteMarkerOr("json_extract(n.value, '$."+field+"')", "json_extract(o.value, '$."+field+"')"), "0")
	}
	return []string{
		`DROP TRIGGER IF EXISTS decision_answer_no_update`,
		`CREATE TRIGGER decision_answer_no_update BEFORE UPDATE ON decision_answer
		 WHEN ` + redactionPass() + ` AND NOT ` + notNull(`(`+sqliteSame(answerKept)+`
			AND `+sqliteMarkerOr("NEW.text", "OLD.text")+` AND `+sqliteMarkerOr("NEW.comment", "OLD.comment")+`
			AND `+sqliteMarkerOr("NEW.reasoning", "OLD.reasoning")+`
			AND json_valid(NEW.images) AND json_array_length(NEW.images) = json_array_length(OLD.images)
			AND NOT EXISTS (SELECT 1 FROM json_each(OLD.images) o JOIN json_each(NEW.images) n ON n.key = o.key
				WHERE json_type(n.value) IS NOT 'object'
				OR json_extract(n.value, '$.image') IS NOT json_extract(o.value, '$.image')
				OR (SELECT COUNT(*) FROM json_each(n.value)) <> (SELECT COUNT(*) FROM json_each(o.value))
				OR EXISTS (SELECT 1 FROM json_each(n.value) k WHERE k.key NOT IN (SELECT key FROM json_each(o.value)))
				OR NOT `+img("caption")+` OR NOT `+img("alt")+`))`, "0") + `
		 BEGIN SELECT RAISE(ABORT, 'decision_answer is insert-only: UPDATE refused, but a redaction marker'); END`,
	}
}

func sqliteEventNoNull() []string {
	return []string{
		`DROP TRIGGER IF EXISTS event_no_update`,
		`CREATE TRIGGER event_no_update BEFORE UPDATE ON event
		 WHEN ` + redactionPass() + ` AND NOT ` + notNull(`(OLD.redacted = 0 AND NEW.redacted = 1 AND `+sqliteSame(eventKept)+`
			AND json_valid(NEW.payload) AND json_type(NEW.payload) = 'object'
			AND (SELECT COUNT(*) FROM json_each(NEW.payload)) = 3
			AND json_type(NEW.payload, '$.redacted_by') = 'text' AND json_type(NEW.payload, '$.at') = 'integer'
			AND json_type(NEW.payload, '$.reason') = 'text')`, "0") + `
		 BEGIN SELECT RAISE(ABORT, 'event is append-only: UPDATE refused, but a redaction marker'); END`,
	}
}

// pgAnswerNoNull replaces 08104's decision_answer_update_marker_only, the
// pictures' caption and alt tests wrapped; its trigger calls it by name.
func pgAnswerNoNull() string {
	keep := "'text' - 'comment' - 'reasoning' - 'images'"
	marker := func(n, o string) string {
		return fmt.Sprintf("(%s IS NOT DISTINCT FROM %s OR (%s LIKE 'redacted by %%' AND octet_length(%s) <= %d))", n, o, n, n, markerMax)
	}
	img := func(field string) string {
		c := marker("ne.v->>'"+field+"'", "oe.v->>'"+field+"'")
		if insertOnlyNull.Off() {
			return c
		}
		return "COALESCE(" + c + ", false)"
	}
	return `CREATE OR REPLACE FUNCTION decision_answer_update_marker_only() RETURNS trigger LANGUAGE plpgsql AS $$
		 DECLARE o jsonb; n jsonb;
		 BEGIN
			IF ` + redactionPass() + ` = 0 THEN RETURN NEW; END IF;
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
					OR NOT ` + img("caption") + `
					OR NOT ` + img("alt") + `)
			THEN
				RETURN NEW;
			END IF;
			RAISE EXCEPTION 'decision_answer is insert-only: UPDATE refused, but a redaction marker';
		 END $$`
}
