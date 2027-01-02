package redact

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/textstore"
)

// spot is a target found: its column, its row, the ticket it is on, the
// objects whose events may carry its text, the JSON path to it inside the
// column, and the text it holds now.
type spot struct {
	t         Target
	col       textstore.Column
	table     string
	idCol     string
	rowID     string
	ticketID  string
	ticketKey string
	// objects are the event objects whose payloads may carry the text.
	objects []string
	path    []string
	raw     string // the column's value
	text    string // the text at the path, or the whole value
	// decisionID is the decision an answer belongs to.
	decisionID string
	// sha is an attachment's file, for its redaction.
	sha string
	// templateID is a template version's template, whose events carry
	// its text.
	templateID string
	// earlierOnly is a target that leaves its text now as it is: only its
	// earlier values are offered, in every event that holds one.
	earlierOnly bool
}

// fieldStep is one step of a target's field: a name, then an index or
// further names (options[1].images[2].caption).
var fieldStep = regexp.MustCompile(`^([a-z_][a-z0-9_]*)((?:\[[0-9]+\])?)$`)

// parseField splits a field into its column and the JSON path in it.
func parseField(field string) (column string, path []string, ok bool) {
	for i, part := range strings.Split(field, ".") {
		m := fieldStep.FindStringSubmatch(part)
		if m == nil {
			return "", nil, false
		}
		if i == 0 {
			column = m[1]
		} else {
			path = append(path, m[1])
		}
		if m[2] != "" {
			path = append(path, strings.Trim(m[2], "[]"))
		}
	}
	return column, path, true
}

// pathAllowed reports whether a concrete path fits one of a column's text
// paths: ** anything, * a key at the top, [] an index.
func pathAllowed(patterns, path []string) bool {
	if len(patterns) == 0 {
		return len(path) == 0
	}
	for _, p := range patterns {
		if p == "**" && len(path) > 0 {
			return true
		}
		steps := []string{}
		for _, s := range strings.Split(p, ".") {
			if strings.HasPrefix(s, "[]") {
				steps = append(steps, "[]")
				if rest := strings.TrimPrefix(s, "[]"); rest != "" {
					steps = append(steps, rest)
				}
				continue
			}
			if strings.HasSuffix(s, "[]") {
				steps = append(steps, strings.TrimSuffix(s, "[]"), "[]")
				continue
			}
			steps = append(steps, s)
		}
		if len(steps) != len(path) {
			continue
		}
		match := true
		for i, s := range steps {
			_, isIndex := strconv.Atoi(path[i])
			switch {
			case s == "[]":
				match = match && isIndex == nil
			case s == "*":
				match = match && isIndex != nil
			default:
				match = match && s == path[i]
			}
		}
		if match {
			return true
		}
	}
	return false
}

// tables names each object's table and the column its ids are in.
var tables = map[string]struct{ table, idCol string }{
	"ticket": {"ticket", "id"}, "summary": {"summary", "ticket_id"}, "entry": {"entry", "id"}, "decision": {"decision", "id"},
	"decision_answer": {"decision_answer", "id"}, "leaning": {"leaning", "id"}, "item": {"item", "id"}, "link": {"link", "id"}, "wait": {"wait", "id"},
	"attachment": {"attachment", "id"}, "template_version": {"template_version", "id"}, "proposal": {"proposal", "id"},
	"template": {"template", "id"}, "lint_rule": {"lint_rule", "id"}, "lint_allow": {"lint_allow", "id"},
	"claim": {"claim", "id"}, "saved_view": {"saved_view", "id"}, "similar_pair": {"similar_pair", "id"},
	"document_version": {"document_version", "id"}, "document_comment": {"document_comment", "id"}, "document_ask": {"document_ask", "id"},
}

func notFound(t Target, detail string) *problem.Problem {
	p := problem.InvalidReference(fmt.Sprintf("%s %s: %s", t.Object, t.ID, detail), "Name what to redact as redaction.plan's places name it.")
	p.Field = "targets"
	return p
}

// locate finds a target in workspace ws: its row and the text it holds.
func locate(ctx context.Context, q store.Queryer, ws int64, wsKey string, t Target) (*spot, *problem.Problem, error) {
	if t.Span != nil {
		p := problem.Validation("targets", "A redaction takes whole fields; send the target without span.")
		return nil, p, nil
	}
	tb, ok := tables[t.Object]
	if !ok {
		return nil, notFound(t, "no such kind of object"), nil
	}
	s := &spot{t: t, table: tb.table, idCol: tb.idCol}
	// The row, by its id or key.
	switch t.Object {
	case "ticket", "summary":
		var id string
		var number int64
		err := q.QueryRowContext(ctx, `SELECT id, number FROM ticket WHERE workspace_id = ? AND (id = ? OR number = ?)`, ws, t.ID, keyNumber(t.ID, wsKey, "")).
			Scan(&id, &number)
		if store.IsNoRows(err) {
			return nil, notFound(t, "no ticket of "+wsKey), nil
		}
		if err != nil {
			return nil, nil, err
		}
		s.rowID, s.ticketID, s.ticketKey = id, id, wsKey+"-"+strconv.FormatInt(number, 10)
		s.objects = []string{id}
		if t.Object == "summary" {
			s.objects = append(s.objects, "sm_"+strings.TrimPrefix(id, "t_"))
		}
	case "decision":
		err := q.QueryRowContext(ctx, `SELECT id FROM decision WHERE workspace_id = ? AND (id = ? OR number = ?)`, ws, t.ID, keyNumber(t.ID, wsKey, "D")).
			Scan(&s.rowID)
		if store.IsNoRows(err) {
			return nil, notFound(t, "no decision of "+wsKey), nil
		}
		if err != nil {
			return nil, nil, err
		}
		s.objects, s.decisionID = []string{s.rowID}, s.rowID
	case "proposal":
		// A proposal, by its id or key (PA-P3): its reason, its body's
		// strings and why it was denied or withdrawn, carried by its own
		// events.
		err := q.QueryRowContext(ctx, `SELECT id FROM proposal WHERE workspace_id = ? AND (id = ? OR number = ?)`, ws, t.ID, keyNumber(t.ID, wsKey, "P")).
			Scan(&s.rowID)
		if store.IsNoRows(err) {
			return nil, notFound(t, "no proposal of "+wsKey), nil
		}
		if err != nil {
			return nil, nil, err
		}
		s.objects = []string{s.rowID}
	case "template_version":
		// A version's text is carried by its template's events: the
		// template.edited that wrote it, and any other of that template's
		// holding the same text.
		err := q.QueryRowContext(ctx, `SELECT id, template_id FROM template_version WHERE workspace_id = ? AND id = ?`, ws, t.ID).
			Scan(&s.rowID, &s.templateID)
		if store.IsNoRows(err) {
			return nil, notFound(t, "no template version of "+wsKey+" has this id (a seed, version 0, is built in and stores nothing)"), nil
		}
		if err != nil {
			return nil, nil, err
		}
		s.objects = []string{s.templateID}
	case "template", "lint_rule", "lint_allow":
		// A value no operation changes (R167): a retired template's
		// reason, by the template's id or key; a removed rule's or allow
		// entry's rule, pattern or reason. Its own events carry it.
		key := "id"
		if t.Object == "template" {
			key = "key"
		}
		var state string
		err := q.QueryRowContext(ctx, `SELECT id, state FROM `+tb.table+` WHERE workspace_id = ? AND (id = ? OR `+key+` = ?)`, ws, t.ID, t.ID).
			Scan(&s.rowID, &state)
		if store.IsNoRows(err) {
			return nil, notFound(t, "nothing of "+wsKey+" has this id"), nil
		}
		if err != nil {
			return nil, nil, err
		}
		if t.Object != "template" && state != heldState[t.Object] {
			p := problem.InvalidReference(fmt.Sprintf("%s %s is %s, and %s.update or %s.remove changes its %s, not a redaction.",
				t.Object, t.ID, state, t.Object, t.Object, t.Field),
				fmt.Sprintf("Edit it with %s.update, or remove it with %s.remove: once removed, its rule, pattern and reason are targets.", t.Object, t.Object))
			p.Field = "targets"
			return nil, p, nil
		}
		s.objects = []string{s.rowID}
	case "leaning":
		// A leaning's line (R406 part 4), or a decision leaning's Other
		// words (R422), carried by its subject's events:
		// a decision's (decision.leaned, the answer's leanings) or an
		// approval wait's (approval.leaned), whose ticket it is on.
		var subject, subjectID string
		err := q.QueryRowContext(ctx, `SELECT subject, subject_id FROM leaning WHERE workspace_id = ? AND id = ?`, ws, t.ID).
			Scan(&subject, &subjectID)
		if store.IsNoRows(err) {
			return nil, notFound(t, "nothing of "+wsKey+" has this id"), nil
		}
		if err != nil {
			return nil, nil, err
		}
		s.rowID, s.objects = t.ID, []string{subjectID}
		if subject == "decision" {
			s.decisionID = subjectID
		} else if err := q.QueryRowContext(ctx, `SELECT ticket_id FROM wait WHERE workspace_id = ? AND id = ?`, ws, subjectID).
			Scan(&s.ticketID); err != nil {
			return nil, nil, err
		}
	default:
		s.rowID = t.ID
		var ticket any = ""
		ticketCol := "ticket_id"
		if t.Object == "decision_answer" {
			ticketCol = "decision_id"
		}
		err := q.QueryRowContext(ctx, `SELECT `+ticketCol+` FROM `+tb.table+` WHERE workspace_id = ? AND id = ?`, ws, t.ID).Scan(&ticket)
		if store.IsNoRows(err) {
			return nil, notFound(t, "nothing of "+wsKey+" has this id"), nil
		}
		if err != nil {
			return nil, nil, err
		}
		owner, _ := ticket.(string)
		if b, ok := ticket.([]byte); ok {
			owner = string(b)
		}
		if t.Object == "decision_answer" {
			s.decisionID = owner
			s.objects = []string{owner}
		} else {
			s.ticketID = owner
			s.objects = []string{t.ID}
		}
		if t.Object == "document_version" || t.Object == "document_ask" {
			// A document's events name its ticket: doc.saved carries a
			// version's note.
			s.objects = append(s.objects, owner)
		}
	}
	if s.ticketID != "" && s.ticketKey == "" {
		var number int64
		if err := q.QueryRowContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND id = ?", ws, s.ticketID).Scan(&number); err == nil {
			s.ticketKey = wsKey + "-" + strconv.FormatInt(number, 10)
		}
	}
	if t.Object == "attachment" {
		if err := q.QueryRowContext(ctx, "SELECT blob_sha256 FROM attachment WHERE workspace_id = ? AND id = ?", ws, t.ID).Scan(&s.sha); err != nil {
			return nil, nil, err
		}
		if t.Field == "content" {
			return s, nil, nil
		}
	}
	// The field: a registered column, and a path its patterns allow.
	column, path, ok := parseField(t.Field)
	if !ok {
		return nil, notFound(t, fmt.Sprintf("%q is no field", t.Field)), nil
	}
	found := false
	for _, c := range textstore.Columns() {
		if c.Object == t.Object && c.Column == column {
			s.col, found = c, true
		}
	}
	if !found {
		return nil, notFound(t, fmt.Sprintf("%s keeps no text a redaction reaches", t.Field)), nil
	}
	// An attachment's name and metadata are redacted whole.
	if t.Object == "attachment" {
		path = nil
	}
	if len(s.col.Paths) > 0 && len(path) == 0 && t.Object != "attachment" {
		return nil, notFound(t, fmt.Sprintf("%s holds a list or object: name the text in it, as %s[0]…", t.Field, t.Field)), nil
	}
	if !pathAllowed(s.col.Paths, path) && t.Object != "attachment" {
		return nil, notFound(t, fmt.Sprintf("%s keeps no text a redaction reaches", t.Field)), nil
	}
	s.path = path
	var raw any
	if err := q.QueryRowContext(ctx, `SELECT `+column+` FROM `+s.table+` WHERE workspace_id = ? AND `+s.idCol+` = ?`, ws, s.rowID).
		Scan(&raw); err != nil {
		return nil, nil, err
	}
	switch v := raw.(type) {
	case string:
		s.raw = v
	case []byte:
		s.raw = string(v)
	}
	if len(path) == 0 {
		s.text = s.raw
	} else {
		var doc any // none in a column with no value: the resolution of an open finding
		if s.raw != "" {
			if err := json.Unmarshal([]byte(s.raw), &doc); err != nil {
				return nil, nil, fmt.Errorf("%s.%s: %w", s.table, column, err)
			}
		}
		v, ok := at(doc, path)
		str, isString := v.(string)
		if !ok || !isString {
			return nil, notFound(t, fmt.Sprintf("%s holds no text", t.Field)), nil
		}
		s.text = str
	}
	if strings.TrimSpace(s.text) == "" {
		return nil, notFound(t, fmt.Sprintf("%s is empty", t.Field)), nil
	}
	if s.text == s.markerless() || t.Object == "attachment" && column == "meta" && redactedMeta(s.raw) {
		return nil, notFound(t, fmt.Sprintf("%s is redacted already", t.Field)), nil
	}
	return s, nil, nil
}

// markerless is "" unless the text is a marker already.
func (s *spot) markerless() string {
	if isMarker(s.text) {
		return s.text
	}
	return ""
}

// redactedMeta reports whether an attachment's metadata is a redaction's
// marker already: {"redacted": marker}.
func redactedMeta(raw string) bool {
	var m map[string]string
	if json.Unmarshal([]byte(raw), &m) != nil || len(m) != 1 {
		return false
	}
	r, ok := m["redacted"]
	return ok && isMarker(r)
}

// keyNumber is the number a key names (PA-7, PA-D7), or -1.
func keyNumber(id, wsKey, letter string) int64 {
	rest, ok := strings.CutPrefix(id, wsKey+"-"+letter)
	if !ok {
		return -1
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// at reads the value at a JSON path.
func at(doc any, path []string) (any, bool) {
	cur := doc
	for _, p := range path {
		switch x := cur.(type) {
		case map[string]any:
			v, ok := x[p]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			cur = x[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// setAt sets the string at a JSON path.
func setAt(doc any, path []string, v string) bool {
	if len(path) == 0 {
		return false
	}
	parent, ok := at(doc, path[:len(path)-1])
	if !ok {
		return false
	}
	last := path[len(path)-1]
	switch x := parent.(type) {
	case map[string]any:
		x[last] = v
		return true
	case []any:
		i, err := strconv.Atoi(last)
		if err != nil || i < 0 || i >= len(x) {
			return false
		}
		x[i] = v
		return true
	}
	return false
}

// encoded is a text as canonical JSON writes it inside a string, for
// finding the payloads and responses that carry it.
func encoded(text string) string {
	b := canon.MustMarshal(text)
	return string(b[1 : len(b)-1])
}

// holding is the condition that a column's text holds the one bound, as
// written and of any length: SQLite refuses a LIKE pattern over 50,000 bytes,
// and a document's text may be five times as long.
func holding(column string) string { return `replace(` + column + `, ?, '') <> ` + column }

// carriers lists the events of objects whose payloads hold text, not yet
// redacted.
func carriers(ctx context.Context, q store.Queryer, ws int64, objects []string, text string) ([]eventRef, error) {
	if len(objects) == 0 || text == "" {
		return nil, nil
	}
	args := []any{ws}
	marks := make([]string, len(objects))
	for i, o := range objects {
		args = append(args, o)
		marks[i] = "?"
	}
	args = append(args, encoded(text))
	rows, err := q.QueryContext(ctx, `SELECT seq, payload_hash, type, object_type, object_id FROM event WHERE workspace_id = ? AND object_id IN (`+
		strings.Join(marks, ", ")+`) AND redacted = 0 AND `+holding("payload")+` ORDER BY seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []eventRef
	for rows.Next() {
		var e eventRef
		if err := rows.Scan(&e.Seq, &e.PayloadHash, &e.typ, &e.object, &e.objectID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// eventRef is a redacted event as redaction.applied names it.
type eventRef struct {
	Seq         int64  `json:"seq"`
	PayloadHash string `json:"payload_hash"`
	typ         string
	object      string
	objectID    string
}

// answerCopies finds the decision entries an answer wrote (I13).
func answerCopies(ctx context.Context, q store.Queryer, ws int64, t textstore.Target) ([]textstore.Place, error) {
	rows, err := q.QueryContext(ctx, "SELECT id FROM entry WHERE workspace_id = ? AND decision_answer_id = ? ORDER BY created_seq", ws, t.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []textstore.Place
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, textstore.Place{Object: "entry", ID: id, Table: "entry"})
	}
	return out, rows.Err()
}

// compactActor is an event's compact actor, for a marker's who.
func handleOf(c *core.Cmd) string { return c.Actor.Handle }
