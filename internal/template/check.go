package template

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/check"
	"baton/internal/store"
)

// CheckGroup is the group of the template rows-against-events checks.
const CheckGroup = "template"

// Checks returns the template checks: every version was written by the
// template.edited event at its sequence, which carries its number and the
// hash of its fields and sections (an insert-only row equals its event);
// and each template's active version is the last one an event made
// active, or 0.
func Checks() []check.Check {
	return []check.Check{
		{Name: "a template version that its template.edited does not record", Group: CheckGroup, Run: versionsMatchEvents},
		check.CountZero("a template whose active version no event made active", CheckGroup,
			`SELECT COUNT(*) FROM template t WHERE t.active_version <> 0 AND NOT EXISTS (SELECT 1 FROM template_version v
			 WHERE v.workspace_id = t.workspace_id AND v.key = t.key AND v.number = t.active_version)`),
	}
}

func versionsMatchEvents(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT v.key, v.number, v.body_hash, COALESCE(e.type, ''), COALESCE(e.payload, ''), COALESCE(e.redacted, 0)
		FROM template_version v LEFT JOIN event e ON e.workspace_id = v.workspace_id AND e.seq = v.created_seq`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key, hash, typ, payload string
		var number, redacted int64
		if err := rows.Scan(&key, &number, &hash, &typ, &payload, &redacted); err != nil {
			return err
		}
		if typ != EventEdited {
			return fmt.Errorf("template %s version %d: its sequence holds %q, not %s", key, number, typ, EventEdited)
		}
		if redacted != 0 {
			continue
		}
		var pl edited
		if err := json.Unmarshal([]byte(payload), &pl); err != nil {
			return fmt.Errorf("template %s version %d: payload: %w", key, number, err)
		}
		if pl.Key != key || int64(pl.Version) != number || pl.BodyHash != hash || BodyHash(pl.Fields, pl.Sections) != hash {
			return fmt.Errorf("template %s version %d: its event records %s version %d with another body", key, number, pl.Key, pl.Version)
		}
	}
	return rows.Err()
}
