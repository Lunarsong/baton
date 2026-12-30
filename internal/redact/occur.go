package redact

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/textstore"
)

// The plan's search for a target's words elsewhere (R160; D6) and what the
// apply requires of it. A row holding the words is offered as a target, at
// the field a target names (fields.environment, options[1].label). An
// event of another object holding them is offered to tick; when that
// object's row still holds the words, the event names the row's fields in
// needs, and the apply takes the event only with each of them among the
// targets, so no event becomes the marker while its row keeps the text.
// An event of an object no redaction changes whose current value still
// holds them names the object's fields in edit_first, and the apply
// refuses it until the object is edited (R165). A retired template and a
// removed rule or allow entry, which no operation changes, are targets
// instead, in needs (R167).

var guardOccurrenceNeeds = guard.Declare("redact_occurrence_needs",
	"redaction.apply takes a ticked event of another object whose row still holds the words without that row among the targets, so the event becomes the marker while the row keeps the text")

var guardRedactItemsMade = guard.Declare("redact_items_made",
	"redaction.plan of an entry leaves out the items made of it, so its words stay on the ticket and nobody is told")

var guardOccurrenceHold = guard.Declare("redact_occurrence_hold",
	"redaction.apply takes a ticked event of an object no redaction changes (an active lint rule or allow entry, the config, a member) while the object still holds the words, so the event becomes the marker while the object keeps them")

// step is one step of a path into a JSON value: a key, or an index into a
// list.
type step struct {
	key   string
	index int
	list  bool
}

// walkStrings calls fn with each string in v and its path.
func walkStrings(v any, path []step, fn func(path []step, s string)) {
	switch x := v.(type) {
	case string:
		fn(path, x)
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walkStrings(x[k], append(append([]step(nil), path...), step{key: k}), fn)
		}
	case []any:
		for i, e := range x {
			walkStrings(e, append(append([]step(nil), path...), step{index: i, list: true}), fn)
		}
	}
}

// keyStep is a key a target's field can name.
var keyStep = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,39}$`)

// fieldOf renders a column and a path in it as a target names it
// (options[1].images[2].caption), and the path as locate reads it; ok is
// false when the API's field pattern cannot name it.
func fieldOf(column string, path []step) (field string, steps []string, ok bool) {
	var b strings.Builder
	b.WriteString(column)
	names, indexed := 1, false
	for _, s := range path {
		if s.list {
			if indexed || s.index > 999 {
				return "", nil, false
			}
			indexed = true
			fmt.Fprintf(&b, "[%d]", s.index)
			steps = append(steps, strconv.Itoa(s.index))
			continue
		}
		if !keyStep.MatchString(s.key) {
			return "", nil, false
		}
		names++
		indexed = false
		b.WriteString("." + s.key)
		steps = append(steps, s.key)
	}
	return b.String(), steps, names <= 8
}

// held is a place in a row's column holding a text: the field a target
// names, and where the text starts and ends in it, in characters.
type held struct {
	field      string
	start, end int
}

// placesIn lists the places in a registered column's value that hold
// text: an attachment's column whole, or each string at the column's text
// paths, or the column whole when it has none.
func placesIn(c textstore.Column, raw, text string) []held {
	span := func(s string) (int, int, bool) {
		i := strings.Index(s, text)
		if i < 0 {
			return 0, 0, false
		}
		start := utf8.RuneCountInString(s[:i])
		return start, start + utf8.RuneCountInString(text), true
	}
	if c.Object == "attachment" || len(c.Paths) == 0 {
		if start, end, ok := span(raw); ok {
			return []held{{c.Column, start, end}}
		}
		if c.Object == "attachment" && strings.Contains(raw, encoded(text)) {
			return []held{{c.Column, 0, 0}}
		}
		return nil
	}
	var doc any
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return nil
	}
	var out []held
	walkStrings(doc, nil, func(path []step, s string) {
		start, end, ok := span(s)
		if !ok {
			return
		}
		field, steps, named := fieldOf(c.Column, path)
		if !named {
			field = c.Column
		} else if !pathAllowed(c.Paths, steps) {
			return
		}
		out = append(out, held{field, start, end})
	})
	return out
}

// rowRef is a row a redaction names: its kind of object and its id.
type rowRef struct{ object, id string }

// eventRows lists the rows whose text an event's object carries: a
// ticket's row and its summary, a decision's row, its answers and its
// leanings, an approval wait's row and its leanings, a template's row and
// its versions, or the object's own row.
func eventRows(ctx context.Context, q store.Queryer, ws int64, objectType, objectID string) ([]rowRef, error) {
	children := func(kind, query string) ([]rowRef, error) {
		rs, err := q.QueryContext(ctx, query, ws, objectID)
		if err != nil {
			return nil, err
		}
		defer rs.Close()
		var out []rowRef
		for rs.Next() {
			var id string
			if err := rs.Scan(&id); err != nil {
				return nil, err
			}
			out = append(out, rowRef{kind, id})
		}
		return out, rs.Err()
	}
	switch objectType {
	case "ticket":
		return []rowRef{{"ticket", objectID}, {"summary", objectID}}, nil
	case "summary":
		return []rowRef{{"summary", "t_" + strings.TrimPrefix(objectID, "sm_")}}, nil
	case "decision":
		answers, err := children("decision_answer", "SELECT id FROM decision_answer WHERE workspace_id = ? AND decision_id = ? ORDER BY id")
		if err != nil {
			return nil, err
		}
		leanings, err := children("leaning", "SELECT id FROM leaning WHERE workspace_id = ? AND subject = 'decision' AND subject_id = ? ORDER BY id")
		return append(append([]rowRef{{"decision", objectID}}, answers...), leanings...), err
	case "template":
		versions, err := children("template_version", "SELECT id FROM template_version WHERE workspace_id = ? AND template_id = ? ORDER BY id")
		return append([]rowRef{{"template", objectID}}, versions...), err
	case "document":
		// A document's events name its ticket: doc.created carries the
		// title, and doc.saved a version's note.
		versions, err := children("document_version", "SELECT id FROM document_version WHERE workspace_id = ? AND ticket_id = ? ORDER BY id")
		return append([]rowRef{{"ticket", objectID}}, versions...), err
	case "wait":
		// An approval wait's events carry its leanings' lines (approval.leaned).
		leanings, err := children("leaning", "SELECT id FROM leaning WHERE workspace_id = ? AND subject = 'approval' AND subject_id = ? ORDER BY id")
		return append([]rowRef{{"wait", objectID}}, leanings...), err
	case "entry", "item", "link", "attachment", "proposal", "lint_rule", "lint_allow", "claim", "saved_view", "document_comment", "similar_pair":
		return []rowRef{{objectType, objectID}}, nil
	}
	return nil, nil
}

// rowNeeds finds, for each of an event's rows, the fields that hold text,
// as targets, and for an event of an object no redaction changes, its
// fields that hold it; it keeps each row's values for the plan or the
// apply.
type rowNeeds struct {
	values map[rowRef]map[string]string // a row's registered columns' values
	rows   map[string][]rowRef          // an event's object's rows
	held   map[string]heldValue         // an exempt object's current value
}

func newRowNeeds() *rowNeeds {
	return &rowNeeds{values: map[rowRef]map[string]string{}, rows: map[string][]rowRef{}, held: map[string]heldValue{}}
}

// holdQueries read the current value of each object whose events a
// redaction reaches but whose row it never changes (Exempt), by the
// workspace and the event's object id: the id the object's operations
// name it by, then each field's value (R165). A rule or allow entry is
// one while active; once removed, its fields are targets (heldState). The
// workspace's own events, and its name, are the instance's.
var holdQueries = map[string]struct {
	query  string
	fields []string
}{
	"lint_rule":  {`SELECT id, rule, pattern, reason FROM lint_rule WHERE workspace_id = ? AND id = ? AND state = 'active'`, []string{"rule", "pattern", "reason"}},
	"lint_allow": {`SELECT id, rule, pattern, reason FROM lint_allow WHERE workspace_id = ? AND id = ? AND state = 'active'`, []string{"rule", "pattern", "reason"}},
	"config":     {`SELECT key, config FROM workspace WHERE id = ? AND key = ?`, []string{"config"}},
	// The focus is a setting at the arcs permission's edit level, as the
	// config is an admin's: focus.change edits its release name before a
	// focus.changed event holding it can be redacted (R204, AC-G3).
	"focus": {`SELECT w.key, f.body FROM focus f JOIN workspace w ON w.id = f.workspace_id WHERE f.workspace_id = ? AND w.key = ?`, []string{"body"}},
	"member": {`SELECT a.handle, a.handle, COALESCE(m.role_labels, '[]') FROM actor a
		LEFT JOIN membership m ON m.actor_id = a.id AND m.workspace_id = ? WHERE a.id = ?`, []string{"handle", "roles"}},
}

// heldValue is an exempt object's id and its fields' values, in
// holdQueries' order; none when it is gone.
type heldValue struct {
	id     string
	values []string
}

// holds lists the fields of an event's object, when no redaction changes
// it, whose current value still holds text: the object is edited before
// the event can be redacted.
func (n *rowNeeds) holds(ctx context.Context, q store.Queryer, ws int64, objectType, objectID, text string) ([]api.RedactionHold, error) {
	hq, ok := holdQueries[objectType]
	if !ok {
		return nil, nil
	}
	key := objectType + ":" + objectID
	v, ok := n.held[key]
	if !ok {
		dest := make([]any, len(hq.fields)+1)
		for i := range dest {
			dest[i] = new(any)
		}
		err := q.QueryRowContext(ctx, hq.query, ws, objectID).Scan(dest...)
		if err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		if err == nil {
			v.id = asText(*(dest[0].(*any)))
			for _, d := range dest[1:] {
				v.values = append(v.values, asText(*(d.(*any))))
			}
		}
		n.held[key] = v
	}
	var out []api.RedactionHold
	for i, s := range v.values {
		if strings.Contains(s, text) || strings.Contains(s, encoded(text)) {
			out = append(out, api.RedactionHold{Object: objectType, ID: v.id, Field: hq.fields[i]})
		}
	}
	return out, nil
}

// of lists the targets an event of objectType objectID needs beside it to
// take text out of every row that still holds it.
func (n *rowNeeds) of(ctx context.Context, q store.Queryer, ws int64, objectType, objectID, text string) ([]api.RedactionTarget, error) {
	key := objectType + ":" + objectID
	refs, ok := n.rows[key]
	if !ok {
		var err error
		if refs, err = eventRows(ctx, q, ws, objectType, objectID); err != nil {
			return nil, err
		}
		n.rows[key] = refs
	}
	var out []api.RedactionTarget
	for _, r := range refs {
		values, err := n.row(ctx, q, ws, r)
		if err != nil {
			return nil, err
		}
		for _, c := range textstore.Columns() {
			if c.Object != r.object || !ours(c) {
				continue
			}
			for _, h := range placesIn(c, values[c.Column], text) {
				out = append(out, api.RedactionTarget{Object: r.object, ID: r.id, Field: h.field})
			}
		}
	}
	return out, nil
}

// row reads a row's registered columns once.
func (n *rowNeeds) row(ctx context.Context, q store.Queryer, ws int64, r rowRef) (map[string]string, error) {
	if v, ok := n.values[r]; ok {
		return v, nil
	}
	tb, ok := tables[r.object]
	if !ok {
		return nil, nil
	}
	var cols []string
	for _, c := range textstore.Columns() {
		if c.Object == r.object && ours(c) {
			cols = append(cols, c.Column)
		}
	}
	values := map[string]string{}
	if len(cols) > 0 {
		dest := make([]any, len(cols))
		for i := range dest {
			dest[i] = new(any)
		}
		err := q.QueryRowContext(ctx, `SELECT `+strings.Join(cols, ", ")+` FROM `+tb.table+` WHERE workspace_id = ? AND `+tb.idCol+` = ?`+
			onlyHeld(r.object), ws, r.id).Scan(dest...)
		if err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		if err == nil {
			for i, c := range cols {
				values[c] = asText(*(dest[i].(*any)))
			}
		}
	}
	n.values[r] = values
	return values, nil
}

// asText is a scanned column as text.
func asText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

// covers reports whether the located targets take text out of a needed
// place: a target of the same row and field, or a file's content, which
// takes its attachment's name, metadata and what was linted inside.
func covers(spots []*spot, need api.RedactionTarget) bool {
	for _, s := range spots {
		if s == nil || s.earlierOnly || s.t.Object != need.Object || s.rowID != need.ID {
			continue
		}
		if s.t.Object == "attachment" && s.t.Field == "content" {
			return true
		}
		if canonicalField(s.t.Field) == need.Field {
			return true
		}
	}
	return false
}

// canonicalField is a target's field as fieldOf renders it.
func canonicalField(field string) string {
	column, path, ok := parseField(field)
	if !ok {
		return field
	}
	var steps []step
	for _, p := range path {
		if i, err := strconv.Atoi(p); err == nil {
			steps = append(steps, step{index: i, list: true})
		} else {
			steps = append(steps, step{key: p})
		}
	}
	f, _, ok := fieldOf(column, steps)
	if !ok {
		return field
	}
	return f
}

// needsProblem refuses a ticked event whose object's row still holds the
// words without each such field among the targets.
func needsProblem(seq int64, missing []api.RedactionTarget) *problem.Problem {
	var names []string
	for _, m := range missing {
		names = append(names, m.Object+" "+m.ID+"'s "+m.Field)
	}
	p := problem.InvalidReference(fmt.Sprintf("Event %d is ticked, but %s still holds the same words, so the event would read the marker while the row keeps them.",
		seq, strings.Join(names, ", ")), "Send each place the occurrence's needs lists among the targets with the event, or leave the event unticked.")
	p.Field = "events"
	return p
}

// holdProblem refuses a ticked event of an object no redaction changes
// whose current value still holds the words.
func holdProblem(seq int64, holds []api.RedactionHold) *problem.Problem {
	var names []string
	seen := map[api.RedactionHold]bool{}
	for _, h := range holds {
		if !seen[h] {
			seen[h] = true
			names = append(names, h.Object+" "+h.ID+"'s "+h.Field)
		}
	}
	p := problem.InvalidReference(fmt.Sprintf("Event %d is ticked, but %s still holds the same words, and no redaction changes it, so the event would read the marker while it keeps them.",
		seq, strings.Join(names, ", ")), "Edit it first, or remove it when it is a lint rule or allow entry, so that it no longer holds the words; then the event can be redacted. Or leave the event unticked.")
	p.Field = "events"
	return p
}
