package redact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/attach"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/textstore"
)

// The redaction's events and objects.
const (
	EventApplied = "redaction.applied"
	ObjectType   = "redaction"
	IDPrefix     = "rd"
	// withheld is what a stored response holding redacted text becomes
	// (ruling 9): the record stays, so a retry never applies twice.
	withheld = `{"withheld":["redacted"]}`
	// maxPlaces is the most rows and events one redaction changes (slice
	// 4 plan, section 11).
	maxPlaces = 20000
)

var (
	guardRedactEvents = guard.Declare("redact_events",
		"a redaction leaves the events that carry the text as they were")
	guardRedactCopies = guard.Declare("redact_copies",
		"a redaction of an answer leaves the decision entries it wrote as they were")
	guardIdemEmptied = guard.Declare("idem_emptied",
		"a redaction leaves stored idempotency responses holding the text as they were")
	guardRedactObserve = guard.Declare("redact_observe",
		"a redaction calls none of the registered observers")
	guardCoverage = guard.Declare("textstore_coverage",
		"the redaction registers none of 2c's places (items, links, waits), so their text is kept where no redaction reaches")
	guardRedactBlob = guard.Declare("redact_blob",
		"a file's redaction leaves its bytes and its hash live")
	guardRedactFileName = guard.Declare("redact_file_name",
		"a file's redaction leaves the names and metadata of the attachments that share it, in their rows and their events, as they were")
	guardRuntimeRole = guard.Declare("runtime_role",
		"on PostgreSQL a redaction updates event itself rather than through the owner's function, which the runtime role may not (G6)")
	guardRedactAnswer = guard.Declare("redact_answer",
		"the redaction registers no place of a decision answer, so an answer's text, comment and captions are kept where no redaction reaches")
	guardStalePlan = guard.Declare("redact_stale_plan",
		"redaction.apply redacts a field that changed after the plan's as_of_seq, so it reaches places the admin's plan never listed")
	guardMarkerSent = guard.Declare("marker_sent",
		"a redaction's marker is cut to 120 bytes as stored, so a reason's escapes take it past 120 bytes as a response sends it")
	guardRedactTemplate = guard.Declare("redact_template",
		"the redaction registers no place of a template version, so a version's docs, checklist items, headings and hints are kept where no redaction reaches")
	guardRedactTickets = guard.Declare("redact_names_tickets",
		"redaction.applied names no ticket, so a ticket page that is open goes on showing the words until it is loaded again")
	guardRedactTicketsFew = guard.Declare("redact_names_few_tickets",
		"redaction.applied names every ticket whose history held the words, however many, so one event carries them to every page and agent that follows the workspace")
	guardRedactHeld = guard.Declare("redact_held_values",
		"the redaction registers no place of a retired template's reason or a removed lint rule's or allow entry's rule, pattern and reason, which no operation changes, so their text is kept where no redaction reaches")
)

// Module returns the package's plug-in for internal/app. Its Provide
// registers every place text is kept and the redactors that reach them;
// its Bind binds the redaction operations and lint.scan, which reads the
// same places; and its job has what was redacted cleared from the SQLite
// database's own files.
func Module() deps.Module {
	cl := &clearer{}
	return deps.Module{Name: "redact", Jobs: cl.jobs, Provide: func(d *deps.Deps) {
		cl.start = d.Clock.NowMs()
		for _, c := range columns {
			if (c.Object == "item" || c.Object == "link" || c.Object == "wait") && guardCoverage.Off() {
				continue
			}
			if c.Object == "decision_answer" && guardRedactAnswer.Off() {
				continue
			}
			if c.Object == "template_version" && guardRedactTemplate.Off() {
				continue
			}
			if heldState[c.Object] != "" && guardRedactHeld.Off() {
				continue
			}
			if !registered(c) {
				textstore.Register(c)
			}
		}
		textstore.UseRedactor(rows{})
		textstore.UseRedactor(files{})
	}, Bind: bind}
}

func registered(c textstore.Column) bool {
	for _, x := range textstore.Columns() {
		if x.Name() == c.Name() && x.Object == c.Object {
			return true
		}
	}
	return false
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindRead(r, "redaction.plan", planRedaction)
	core.BindWrite(r, "redaction.apply", applyHandler())
	core.BindRead(r, "lint.scan", scanLint)
}

// Marker is what stands in a redacted field (appendix D6): who redacted
// it, the day and why, cut to RedactionMarkerMax bytes as a response sends
// it, its escapes counted, so a marker in any response, a template
// version's included, takes at most that much (R157).
func Marker(handle string, at int64, reason string) string {
	m := fmt.Sprintf(core.RedactionMarkerPrefix+"%s, %s: %s", handle, time.UnixMilli(at).UTC().Format("2 Jan"), reason)
	for len(m) > api.RedactionMarkerMax || core.EncodedLen(m)-2 > api.RedactionMarkerMax && !guardMarkerSent.Off() {
		_, n := utf8.DecodeLastRuneInString(m)
		m = m[:len(m)-n]
	}
	return m
}

// eventMarker is what a redacted event's payload becomes: exactly
// redacted_by, at and reason (internal/check's verifier).
func eventMarker(handle string, at int64, reason string) string {
	return string(canon.MustMarshal(map[string]any{"redacted_by": handle, "at": at, "reason": cutBytes(reason, api.RedactionMarkerMax)}))
}

func cutBytes(s string, n int) string {
	for len(s) > n {
		_, k := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-k]
	}
	return s
}

// work is one redaction command's running record: the events it
// redacted, its counts, and the tickets whose text changed.
type work struct {
	events  []eventRef
	counts  api.RedactionCounts
	tickets map[string]bool
	// objects are the event objects of what it redacted, whose events name
	// the tickets that show them.
	objects []string
	reason  string
	files   []string // hashes whose files are redacted
	// versions are the document versions whose rows it rewrote, whose
	// documents' names are rebuilt (R335).
	versions []string
	// decisions are the decisions whose text or answer's text it rewrote,
	// whose search copies are made anew.
	decisions []string
	// rows are the rows the targets rewrite, each written once after
	// every target is found (FC-G3), in the order first named; located
	// names each target place found, so a place named twice is redacted
	// already.
	rows    []*rowWrite
	rowOf   map[string]*rowWrite
	located map[string]bool
}

// rowWrite is one row's rewrite: the marker at each place in it a target
// names.
type rowWrite struct {
	table, idCol, rowID string
	sets                []colSet
}

// colSet is the marker in a column: the column whole, or the string at a
// path in it.
type colSet struct {
	column string
	path   []string
	marker string
}

// running holds each redaction command's work, so the redactors the
// textstore calls add to it.
var running sync.Map // *core.Cmd -> *work

func workOf(c *core.Cmd) *work {
	if w, ok := running.Load(c); ok {
		return w.(*work)
	}
	w := &work{tickets: map[string]bool{}, rowOf: map[string]*rowWrite{}, located: map[string]bool{}}
	running.Store(c, w)
	return w
}

func hasEarlierOnly(ts []api.RedactionTarget) bool {
	for _, t := range ts {
		if t.EarlierOnly {
			return true
		}
	}
	return false
}

// changedSincePlan refuses a target whose text was written after the
// plan's as_of_seq (slice 4 plan, section 2; R159): an event of its object
// past the plan carries the text it holds now, so the plan the admin read
// did not list that place, and the field changed since. 409
// version_conflict names the events, and the fix is a fresh plan.
func changedSincePlan(c *core.Cmd, s *spot, asOf int64) (*problem.Problem, error) {
	if s.text == "" {
		return nil, nil // a file's bytes, which no event carries
	}
	evs, err := carriers(c.Ctx, c.Q, c.WS, s.objects, s.text)
	if err != nil {
		return nil, err
	}
	var since []problem.EventRef
	for _, e := range evs {
		if e.Seq <= asOf || len(since) == core.MaxEventsSince {
			continue
		}
		r := problem.EventRef{Seq: e.Seq, Type: e.typ}
		var actor string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", c.WS, e.Seq).Scan(&r.At, &actor); err != nil {
			return nil, err
		}
		var a map[string]any
		if json.Unmarshal([]byte(actor), &a) == nil {
			r.Actor = map[string]any{"handle": a["handle"], "kind": a["kind"]}
		}
		since = append(since, r)
	}
	if len(since) == 0 {
		return nil, nil
	}
	p := problem.VersionConflict(fmt.Sprintf("%s %s's %s changed after the plan (as_of_seq %d), at seq %d.", s.t.Object, s.t.ID, s.t.Field,
		asOf, since[len(since)-1].Seq), nil, since,
		"Plan the redaction again (redaction.plan), check every place it lists, and apply with its as_of_seq.")
	p.Field = "targets"
	return p, nil
}

// redactEvents makes each carrying event's payload the marker, keeping
// every hash: on PostgreSQL through the owner's function (G6).
func redactEvents(c *core.Cmd, w *work, evs []eventRef) error {
	if guardRedactEvents.Off() {
		return nil
	}
	m := eventMarker(c.Actor.Handle, c.Now, w.reason)
	for _, e := range evs {
		var err error
		if c.Engine().Store().Engine == store.Postgres && !guardRuntimeRole.Off() {
			var n int64
			err = c.Q.QueryRowContext(c.Ctx, "SELECT baton_redact_event(?, ?, ?)", c.WS, e.Seq, m).Scan(&n)
		} else {
			_, err = c.Q.ExecContext(c.Ctx, "UPDATE event SET payload = ?, redacted = 1 WHERE workspace_id = ? AND seq = ? AND redacted = 0", m, c.WS, e.Seq)
		}
		if err != nil {
			return fmt.Errorf("redact event %d: %w", e.Seq, err)
		}
		w.events = append(w.events, e)
		w.counts.Events++
	}
	return nil
}

// emptyResponses empties the stored responses that hold text (ruling 9).
func emptyResponses(c *core.Cmd, w *work, text string) error {
	if guardIdemEmptied.Off() || text == "" {
		return nil
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE idempotency SET response_body = ? WHERE workspace_id = ? AND `+holding("response_body"),
		withheld, c.WS, encoded(text))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	w.counts.Responses += int(n)
	return nil
}

// rows redacts the text registered columns keep, but a file's.
type rows struct{}

func (rows) Covers(c textstore.Column) bool { return c.Object != "attachment" && ours(c) }

// ours reports whether c is one of the places this package registers.
func ours(c textstore.Column) bool {
	for _, x := range columns {
		if x.Object == c.Object && x.Table == c.Table && x.Column == c.Column {
			return true
		}
	}
	return false
}

func (rows) Redact(c *core.Cmd, col textstore.Column, t textstore.Target, marker string) (textstore.Change, error) {
	w := workOf(c)
	s, p, err := locate(c.Ctx, c.Q, c.WS, c.WSKey, t)
	if err != nil {
		return textstore.Change{}, err
	}
	if p != nil {
		return textstore.Change{}, p
	}
	before := w.counts
	place := s.t.Object + "|" + s.rowID + "|" + canonicalField(s.t.Field)
	if w.located[place] {
		return textstore.Change{}, notFound(t, fmt.Sprintf("%s is redacted already", t.Field))
	}
	w.located[place] = true
	w.queue(s, marker)
	w.counts.Rows++
	if s.ticketKey != "" {
		w.tickets[s.ticketKey] = true
	}
	if (t.Object == "decision" || t.Object == "decision_answer") && !slices.Contains(w.decisions, s.decisionID) {
		w.decisions = append(w.decisions, s.decisionID)
	}
	objects := append([]string(nil), s.objects...)
	// An answer's copies: its decision entries, byte for byte (I13).
	if col.Copies != nil && !guardRedactCopies.Off() {
		places, err := col.Copies(c.Ctx, c.Q, c.WS, t)
		if err != nil {
			return textstore.Change{}, err
		}
		for _, pl := range places {
			if err := redactCopy(c, s, pl.ID, marker); err != nil {
				return textstore.Change{}, err
			}
			// The copy's ticket changed with it, so its observers make what
			// they derived from the entry anew.
			var number int64
			if err := c.Q.QueryRowContext(c.Ctx, `SELECT t.number FROM entry e JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
				WHERE e.workspace_id = ? AND e.id = ?`, c.WS, pl.ID).Scan(&number); err != nil {
				return textstore.Change{}, err
			}
			w.tickets[fmt.Sprintf("%s-%d", c.WSKey, number)] = true
			w.counts.Copies++
			objects = append(objects, pl.ID)
		}
	}
	w.objects = append(w.objects, objects...)
	evs, err := carriers(c.Ctx, c.Q, c.WS, objects, s.text)
	if err != nil {
		return textstore.Change{}, err
	}
	if err := redactEvents(c, w, evs); err != nil {
		return textstore.Change{}, err
	}
	if err := emptyResponses(c, w, s.text); err != nil {
		return textstore.Change{}, err
	}
	return textstore.Change{Rows: w.counts.Rows - before.Rows, Events: w.counts.Events - before.Events,
		Copies: w.counts.Copies - before.Copies, Responses: w.counts.Responses - before.Responses}, nil
}

// queue adds a spot's marker to its row's rewrite.
func (w *work) queue(s *spot, marker string) {
	key := s.table + "|" + s.rowID
	rw := w.rowOf[key]
	if rw == nil {
		rw = &rowWrite{table: s.table, idCol: s.idCol, rowID: s.rowID}
		w.rowOf[key] = rw
		w.rows = append(w.rows, rw)
	}
	rw.sets = append(rw.sets, colSet{column: s.col.Column, path: s.path, marker: marker})
}

// writeRows writes each row the targets rewrite once, with every place in
// it the marker (FC-G3): a template version's insert-only trigger then
// checks it once, however many of its texts a redaction names. Each row is
// read as it is now, so an answer's copy rewritten meanwhile is kept.
func writeRows(c *core.Cmd, w *work) error {
	for _, rw := range w.rows {
		if rw.table == "document_version" {
			w.versions = append(w.versions, rw.rowID)
		}
		var cols []string
		for _, cs := range rw.sets {
			if !slices.Contains(cols, cs.column) {
				cols = append(cols, cs.column)
			}
		}
		dest := make([]any, len(cols))
		for i := range dest {
			dest[i] = new(any)
		}
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT `+strings.Join(cols, ", ")+` FROM `+rw.table+` WHERE workspace_id = ? AND `+rw.idCol+` = ?`,
			c.WS, rw.rowID).Scan(dest...); err != nil {
			return err
		}
		values := make([]any, len(cols))
		set := make([]string, len(cols))
		for i, col := range cols {
			value := asText(*(dest[i].(*any)))
			var doc any
			decoded := false
			for _, cs := range rw.sets {
				if cs.column != col {
					continue
				}
				if len(cs.path) == 0 {
					value, decoded = cs.marker, false
					continue
				}
				if !decoded {
					if err := json.Unmarshal([]byte(value), &doc); err != nil {
						return err
					}
					decoded = true
				}
				if !setAt(doc, cs.path, cs.marker) {
					return fmt.Errorf("%s: no text at %s", rw.table, strings.Join(cs.path, "."))
				}
			}
			if decoded {
				value = string(canon.MustMarshal(doc))
			}
			values[i], set[i] = value, col+" = ?"
		}
		if _, err := c.Q.ExecContext(c.Ctx, `UPDATE `+rw.table+` SET `+strings.Join(set, ", ")+` WHERE workspace_id = ? AND `+rw.idCol+` = ?`,
			append(values, c.WS, rw.rowID)...); err != nil {
			return err
		}
	}
	w.rows, w.rowOf = nil, map[string]*rowWrite{}
	return nil
}

// redactCopy redacts an answer's text in one of its decision entries: the
// body for its text, the entry's fields for its comment, reasoning or
// pictures.
func redactCopy(c *core.Cmd, s *spot, entryID, marker string) error {
	var body, fields string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT body, fields FROM entry WHERE workspace_id = ? AND id = ?", c.WS, entryID).
		Scan(&body, &fields); err != nil {
		return err
	}
	if s.col.Column == "text" {
		if body != s.text {
			return nil
		}
		_, err := c.Q.ExecContext(c.Ctx, "UPDATE entry SET body = ? WHERE workspace_id = ? AND id = ?", marker, c.WS, entryID)
		return err
	}
	var doc any
	if err := json.Unmarshal([]byte(fields), &doc); err != nil {
		return err
	}
	path := append([]string{s.col.Column}, s.path...)
	if v, ok := at(doc, path); !ok || v != s.text {
		return nil
	}
	setAt(doc, path, marker)
	_, err := c.Q.ExecContext(c.Ctx, "UPDATE entry SET fields = ? WHERE workspace_id = ? AND id = ?", string(canon.MustMarshal(doc)), c.WS, entryID)
	return err
}

// files redacts attachments: a file's bytes, through every attachment
// that shares its hash, and its name and metadata; or the name or the
// metadata alone, keeping the bytes (ruling 10).
type files struct{}

func (files) Covers(c textstore.Column) bool { return c.Object == "attachment" && ours(c) }

func (files) Redact(c *core.Cmd, col textstore.Column, t textstore.Target, marker string) (textstore.Change, error) {
	w := workOf(c)
	s, p, err := locate(c.Ctx, c.Q, c.WS, c.WSKey, t)
	if err != nil {
		return textstore.Change{}, err
	}
	if p != nil {
		return textstore.Change{}, p
	}
	before := w.counts
	ids := []string{t.ID}
	if t.Field == "content" {
		if ids, err = sharing(c.Ctx, c.Q, c.WS, s.sha); err != nil {
			return textstore.Change{}, err
		}
	}
	metaMarker := string(canon.MustMarshal(map[string]string{"redacted": marker}))
	// content takes the name and metadata of every attachment sharing the
	// file; filename, meta, linted_inside and a page's title take that
	// column alone.
	column, _, _ := parseField(t.Field)
	for _, id := range ids {
		var filename, ticketID string
		var inside, title any
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT filename, linted_inside, title, ticket_id FROM attachment WHERE workspace_id = ? AND id = ?",
			c.WS, id).Scan(&filename, &inside, &title, &ticketID); err != nil {
			return textstore.Change{}, err
		}
		set, args := []string{}, []any{}
		named := !guardRedactFileName.Off()
		if (column == "content" || column == "filename") && named {
			set, args = append(set, "filename = ?"), append(args, marker)
		}
		if (column == "content" || column == "meta") && named {
			set, args = append(set, "meta = ?"), append(args, metaMarker)
		}
		if inside != nil && column == "content" && named {
			set = append(set, "linted_inside = NULL")
		}
		if inside != nil && column == "linted_inside" {
			set, args = append(set, "linted_inside = ?"), append(args, marker)
		}
		if title != nil && column == "content" && named {
			set = append(set, "title = NULL")
		}
		if title != nil && column == "title" {
			set, args = append(set, "title = ?"), append(args, marker)
		}
		if len(set) > 0 {
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE attachment SET `+strings.Join(set, ", ")+` WHERE workspace_id = ? AND id = ?`,
				append(args, c.WS, id)...); err != nil {
				return textstore.Change{}, err
			}
			w.counts.Rows++
		}
		var number int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, ticketID).Scan(&number); err == nil {
			w.tickets[fmt.Sprintf("%s-%d", c.WSKey, number)] = true
		}
		w.objects = append(w.objects, id)
		// Its own events carry its name and metadata: each becomes the
		// marker.
		evs, err := objectEvents(c.Ctx, c.Q, c.WS, id)
		if err != nil {
			return textstore.Change{}, err
		}
		if !named {
			evs = nil
		}
		if err := redactEvents(c, w, evs); err != nil {
			return textstore.Change{}, err
		}
		if err := emptyResponses(c, w, filename); err != nil {
			return textstore.Change{}, err
		}
	}
	if t.Field == "content" && !guardRedactBlob.Off() {
		if err := redactBlob(c, w, s.sha); err != nil {
			return textstore.Change{}, err
		}
	}
	return textstore.Change{Rows: w.counts.Rows - before.Rows, Events: w.counts.Events - before.Events,
		Responses: w.counts.Responses - before.Responses}, nil
}

// sharing lists the workspace's attachments of a file: the plan and the
// apply read them alike.
func sharing(ctx context.Context, q store.Queryer, ws int64, sha string) ([]string, error) {
	rs, err := q.QueryContext(ctx, "SELECT id FROM attachment WHERE workspace_id = ? AND blob_sha256 = ? ORDER BY created_seq", ws, sha)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var id string
		if err := rs.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rs.Err()
}

// objectEvents lists an attachment's own events not yet redacted.
func objectEvents(ctx context.Context, q store.Queryer, ws int64, id string) ([]eventRef, error) {
	rs, err := q.QueryContext(ctx, `SELECT seq, payload_hash, type, object_type, object_id FROM event WHERE workspace_id = ? AND object_id = ?
		AND redacted = 0 ORDER BY seq`, ws, id)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []eventRef
	for rs.Next() {
		var e eventRef
		if err := rs.Scan(&e.Seq, &e.PayloadHash, &e.typ, &e.object, &e.objectID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rs.Err()
}

// responsesHolding lists the stored responses that hold text, by actor and
// key: the ones emptyResponses empties.
func responsesHolding(ctx context.Context, q store.Queryer, ws int64, text string) ([]string, error) {
	if text == "" {
		return nil, nil
	}
	rs, err := q.QueryContext(ctx, `SELECT actor_id, key FROM idempotency WHERE workspace_id = ? AND `+holding("response_body"),
		ws, encoded(text))
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var actor, key string
		if err := rs.Scan(&actor, &key); err != nil {
			return nil, err
		}
		out = append(out, actor+"|"+key)
	}
	return out, rs.Err()
}

// redactBlob counts a file whose bytes the redaction covers, and the
// decision pictures that show it, which keep their place and show
// Redacted. The attachment package marks the bytes redacted by the
// redaction's event once it is recorded (attach.RedactBytes).
func redactBlob(c *core.Cmd, w *work, sha string) error {
	var pics int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM attachment_ref r JOIN attachment a ON a.workspace_id = r.workspace_id AND a.id = r.attachment_id
		WHERE r.workspace_id = ? AND a.blob_sha256 = ? AND r.object IN ('decision', 'decision_answer')`, c.WS, sha).Scan(&pics); err != nil {
		return err
	}
	w.counts.Files++
	w.counts.Pictures += pics
	w.files = append(w.files, sha)
	return nil
}

// ticketsNamedMax is how many tickets redaction.applied names at most. A
// page of another ticket learns of the redaction from the counts it reads
// (needs.get's redactions).
var ticketsNamedMax = 200

// ticketsNamed are the ids of the tickets redaction.applied names: those
// the events of what it redacted name (an entry's ticket, a decision's
// tickets, an item's present and former one), then those the ticked events
// name, whose history shows them; ticketsNamedMax of them at most, each
// part sorted.
func ticketsNamed(c *core.Cmd, w *work) ([]string, error) {
	if guardRedactTickets.Off() {
		return nil, nil
	}
	ids := map[string]bool{}
	read := func(column string, of []any) error {
		for chunk := range slices.Chunk(of, 500) {
			rows, err := c.Q.QueryContext(c.Ctx, `SELECT DISTINCT ticket_ids FROM event WHERE workspace_id = ? AND `+column+
				` IN (?`+strings.Repeat(", ?", len(chunk)-1)+`)`, append([]any{c.WS}, chunk...)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var raw string
				var list []string
				if err = rows.Scan(&raw); err == nil {
					err = json.Unmarshal([]byte(raw), &list)
				}
				if err != nil {
					break
				}
				for _, id := range list {
					ids[id] = true
				}
			}
			if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
				return fmt.Errorf("the tickets a redaction names: %w", err)
			}
		}
		return nil
	}
	var objects, seqs []any
	for _, o := range w.objects {
		objects = append(objects, o)
	}
	for _, e := range w.events {
		seqs = append(seqs, e.Seq)
	}
	if err := read("object_id", objects); err != nil {
		return nil, err
	}
	named := sortedKeys(ids)
	if err := read("seq", seqs); err != nil {
		return nil, err
	}
	for _, id := range named {
		delete(ids, id)
	}
	if named = append(named, sortedKeys(ids)...); len(named) > ticketsNamedMax && !guardRedactTicketsFew.Off() {
		named = named[:ticketsNamedMax]
	}
	return named, nil
}

// appliedPayload is redaction.applied's payload: the events it redacted,
// each with its original payload hash (internal/check's verifier), the
// targets by id, the marker and why, the counts and the observers' lines;
// never the text.
type appliedPayload struct {
	Events    []eventRef            `json:"events"`
	Targets   []api.RedactionTarget `json:"targets"`
	Reason    string                `json:"reason"`
	Marker    string                `json:"marker"`
	Counts    api.RedactionCounts   `json:"counts"`
	Observers []string              `json:"observers,omitempty"`
}

// applyHandler is redaction.apply: up to 50 targets, every place each is
// kept, in one command, then the observers, then redaction.applied.
// applyState is what the apply's Rules read under the lock for its Apply:
// the located targets and what the plan offers to tick, read once for the
// command (FC-G2).
type applyState struct {
	spots []*spot
	offer *offer
	err   error
}

func applyHandler() core.Write[api.RedactionApplyIn, applyState, api.RedactionApplyOut] {
	return core.Write[api.RedactionApplyIn, applyState, api.RedactionApplyOut]{
		Load: func(c *core.Cmd, in *api.RedactionApplyIn) (*applyState, error) {
			c.SetTarget(ObjectType, "", "The redaction")
			return &applyState{}, nil
		},
		Rules: func(c *core.Cmd, in *api.RedactionApplyIn, st *applyState, v *core.Violations) {
			var head int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err == nil && in.Body.AsOfSeq > head {
				v.Add(problem.Validation("as_of_seq", fmt.Sprintf("as_of_seq %d is past %s's last event, %d: send the plan's.", in.Body.AsOfSeq, c.WSKey, head)))
			}
			spots := make([]*spot, len(in.Body.Targets))
			st.spots = spots
			for i, t := range in.Body.Targets {
				s, p, err := locate(c.Ctx, c.Q, c.WS, c.WSKey, target(t))
				if err != nil {
					st.err = err
					return
				}
				if p != nil {
					v.Add(p)
				}
				if p == nil {
					spots[i] = s
					s.earlierOnly = t.EarlierOnly
					if !guardStalePlan.Off() {
						if p, err := changedSincePlan(c, s, in.Body.AsOfSeq); err == nil && p != nil {
							v.Add(p)
						}
					}
				}
			}
			// The ticked events: each one the plan lists for these targets;
			// and a target that leaves its text now has one of its own.
			if len(in.Body.Events) > 0 || hasEarlierOnly(in.Body.Targets) {
				o, err := offered(c, spots)
				if err != nil {
					st.err = err
					return
				}
				st.offer = o
				es := o.earlier
				chosen := map[int64]bool{}
				for _, seq := range in.Body.Events {
					chosen[seq] = true
				}
				for i, t := range in.Body.Targets {
					if !t.EarlierOnly {
						continue
					}
					own := false
					for _, e := range es {
						own = own || e.target == i && chosen[e.ref.Seq]
					}
					if p := earlierOnlyProblem(i, t, own); p != nil {
						v.Add(p)
					}
				}
				for _, seq := range in.Body.Events {
					if _, ok := o.texts[seq]; !ok || seq > in.Body.AsOfSeq {
						p := problem.InvalidReference(fmt.Sprintf("Event %d holds no earlier value of these targets and none of their words, as of the plan.", seq),
							"Tick only the events redaction.plan lists under earlier or among the occurrences, and apply with its as_of_seq.")
						p.Field = "events"
						v.Add(p)
						continue
					}
					// An event of an object no redaction changes goes only
					// once the object no longer holds the words (R165).
					if hs := o.holds[seq]; len(hs) > 0 {
						v.Add(holdProblem(seq, hs))
					}
					// An event of another object whose row still holds the
					// words goes only with that row's fields among the
					// targets.
					if guardOccurrenceNeeds.Off() {
						continue
					}
					var missing []api.RedactionTarget
					seen := map[string]bool{}
					for _, n := range o.needs[seq] {
						k := n.Object + "|" + n.ID + "|" + n.Field
						if !seen[k] && !covers(spots, n) {
							missing = append(missing, n)
						}
						seen[k] = true
					}
					if len(missing) > 0 {
						v.Add(needsProblem(seq, missing))
					}
				}
			}
		},
		Apply: func(c *core.Cmd, in *api.RedactionApplyIn, st *applyState) (*api.RedactionApplyOut, error) {
			if st.err != nil {
				return nil, st.err
			}
			w := workOf(c)
			defer running.Delete(c)
			b := &in.Body
			w.reason = b.Reason
			marker := Marker(c.Actor.Handle, c.Now, b.Reason)
			// What the ticked events hold, read in Rules before any target
			// changed.
			var offered map[int64][]string
			if st.offer != nil {
				offered = st.offer.texts
			}
			// The words that go, for the lint rules and allow entries that hold
			// them too.
			var gone []string
			for _, seq := range b.Events {
				gone = append(gone, offered[seq]...)
			}
			var targets []Target
			for i, rt := range b.Targets {
				t := target(rt)
				targets = append(targets, t)
				if s := st.spots[i]; s != nil && !rt.EarlierOnly && s.text != "" {
					gone = append(gone, s.text)
				}
				// Its text now stays as it is: only its ticked earlier
				// values change, below.
				if rt.EarlierOnly && !guardEarlierOnly.Off() {
					continue
				}
				col, r := redactorFor(t)
				if r == nil {
					return nil, fmt.Errorf("redaction: no redactor covers %s.%s", t.Object, t.Field)
				}
				if _, err := r.Redact(c, col, t, marker); err != nil {
					return nil, err
				}
				if w.counts.Rows+w.counts.Events > maxPlaces {
					return nil, problem.RedactionTooLarge(fmt.Sprintf("The redaction changes more than %d rows and events; split its targets.", maxPlaces))
				}
			}
			if err := writeRows(c, w); err != nil {
				return nil, err
			}
			// A decision's search copy is made anew from its texts as
			// redacted: words replaced in the copy would leave the rest of a
			// text that held one redacted before it.
			if len(w.decisions) > 0 {
				if searchRebuild == nil {
					return nil, fmt.Errorf("redaction: nothing makes the search copies of decisions %v anew (app's find hooks set it)", w.decisions)
				}
				if err := searchRebuild(c, w.decisions); err != nil {
					return nil, err
				}
			}
			// The ticked events, which hold a target's earlier values or its
			// words elsewhere (R160): each payload the marker, and the stored
			// responses holding those texts emptied.
			if err := redactTicked(c, w, b.Events, offered); err != nil {
				return nil, err
			}
			tickets := sortedKeys(w.tickets)
			var lines []string
			if !guardRedactObserve.Off() {
				for _, o := range observersNow() {
					got, err := o.fn(c, Redacted{Targets: targets, Tickets: tickets})
					if err != nil {
						return nil, fmt.Errorf("redaction observer %s: %w", o.name, err)
					}
					lines = append(lines, got...)
				}
			}
			id := clock.NewID(IDPrefix)
			evs := w.events
			if evs == nil {
				evs = []eventRef{}
			}
			named, err := ticketsNamed(c, w)
			if err != nil {
				return nil, err
			}
			// It names those tickets for the pages that show them, and tells
			// no one: a redaction is no work on a ticket.
			seq, err := c.Emit(core.EventIn{Type: EventApplied, ObjectType: ObjectType, ObjectID: id, VersionAfter: 1,
				TicketIDs: named, Unaddressed: true,
				Payload: appliedPayload{Events: evs, Targets: b.Targets, Reason: b.Reason, Marker: marker, Counts: w.counts, Observers: lines}})
			if err != nil {
				return nil, err
			}
			// A document's names are derived from its current version's
			// text, so they are rebuilt from the text as redacted, at this
			// event (R335).
			if len(w.versions) > 0 {
				if namesRebuild == nil {
					return nil, fmt.Errorf("redaction: nothing rebuilds the names of documents %v (app's doc hooks set it)", w.versions)
				}
				if err := namesRebuild(c, w.versions, seq); err != nil {
					return nil, err
				}
			}
			// A file's bytes, marked redacted by this event: their deletion
			// is queued for after commit.
			for _, sha := range w.files {
				if _, err := attach.RedactBytes(c, sha, seq); err != nil {
					return nil, err
				}
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO redaction (id, workspace_id, seq, targets, reason, marker, counts, observers, version,
				created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
				id, c.WS, seq, string(canon.MustMarshal(b.Targets)), b.Reason, marker, string(canon.MustMarshal(w.counts)),
				string(canon.MustMarshal(nonNil(lines))), c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			out := &api.RedactionApplyOut{Redaction: api.RedactionAck{ID: id, Marker: marker, Counts: w.counts}, EventSeq: seq}
			if len(lines) > api.RedactionObserversMax {
				lines = lines[:api.RedactionObserversMax]
			}
			out.Redaction.Observers = lines
			if out.Redaction.OldText, err = attach.OldText(c.Ctx, c.Engine().Store(), c.Q, c.WS); err != nil {
				return nil, err
			}
			kept, err := keptByLint(c.Ctx, c.Q, c.WS, gone, false)
			if err != nil {
				return nil, err
			}
			out.Redaction.LintRulesCount, out.Redaction.LintAllowCount = len(kept.rules), len(kept.allow)
			out.Redaction.LintRules = kept.rules[:min(len(kept.rules), api.RedactionRulesMax)]
			out.Redaction.LintAllow = kept.allow[:min(len(kept.allow), api.RedactionRulesMax)]
			fitAck(out)
			return out, nil
		},
	}
}

// fitAck keeps the answer within its size: observers' lines go first, then
// allow entries, which stay counted.
func fitAck(out *api.RedactionApplyOut) {
	for core.EncodedLen(out) > api.RedactionAckMax && len(out.Redaction.Observers) > 0 {
		out.Redaction.Observers = out.Redaction.Observers[:len(out.Redaction.Observers)-1]
	}
	for core.EncodedLen(out) > api.RedactionAckMax && len(out.Redaction.LintAllow) > 0 {
		out.Redaction.LintAllow = out.Redaction.LintAllow[:len(out.Redaction.LintAllow)-1]
	}
}

// target is an API target as the textstore names it.
func target(t api.RedactionTarget) Target {
	out := Target{Object: t.Object, ID: t.ID, Field: t.Field}
	if len(t.Span) == 2 {
		out.Span = &[2]int{t.Span[0], t.Span[1]}
	}
	return out
}

// redactorFor finds the registered column a target names and the
// redactor that covers it.
func redactorFor(t Target) (textstore.Column, textstore.Redactor) {
	column, _, _ := parseField(t.Field)
	if t.Object == "attachment" && t.Field == "content" {
		column = "filename"
	}
	for _, c := range textstore.Columns() {
		if c.Object == t.Object && c.Column == column {
			return c, textstore.RedactorFor(c)
		}
	}
	return textstore.Column{}, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// observersNow returns the registered observers, in the order registered.
func observersNow() []observer {
	mu.Lock()
	defer mu.Unlock()
	return append([]observer(nil), observers...)
}
