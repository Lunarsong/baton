package doc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// The store of documents (design-docs plan, section 3): a document's row,
// its insert-only versions, and the names its current version cites,
// rebuilt on every save (P3's A).

// objectType names a document in its events.
const objectType = "document"

// docRow is a document as the commands read it.
type docRow struct {
	TicketID, Key, Title string
	Current              int64
	AgentID, Agent       string
}

// versionRow is one stored version.
type versionRow struct {
	Number                              int64
	Text                                string
	Sections                            []Section
	Note, By, ApprovedBy, Session, Prop string
	At, RestoreOf                       int64
	// Redacted says its text is a redaction's marker, not the one saved.
	Redacted bool
}

// storedSection is a section as document_version.sections holds it.
type storedSection struct {
	ID      string `json:"id"`
	Heading string `json:"heading"`
	Level   int    `json:"level"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

func encodeSections(s []Section) (string, error) {
	out := make([]storedSection, len(s))
	for i, x := range s {
		out[i] = storedSection{x.ID, x.Heading, x.Level, x.Start, x.End}
	}
	b, err := json.Marshal(out)
	return string(b), err
}

func decodeSections(raw string) ([]Section, error) {
	var in []storedSection
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return nil, fmt.Errorf("document_version.sections: %w", err)
	}
	out := make([]Section, len(in))
	for i, x := range in {
		out[i] = Section{ID: x.ID, Heading: x.Heading, Level: x.Level, Start: x.Start, End: x.End}
	}
	return out, nil
}

// keyNumber is the number of a key in the workspace keyed wsKey.
func keyNumber(wsKey, key string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimPrefix(key, wsKey+"-"), 10, 64)
	return n, err == nil && strings.HasPrefix(key, wsKey+"-") && n > 0
}

func keyOf(wsKey string, n int64) string { return wsKey + "-" + strconv.FormatInt(n, 10) }

// loadDoc reads the document a key names in the workspace; an unknown key,
// or a ticket that is no document, is a 404.
func loadDoc(ctx context.Context, q store.Queryer, ws int64, wsKey, key string) (*docRow, error) {
	n, ok := keyNumber(wsKey, key)
	if !ok {
		return nil, problem.NotFound("Document " + key)
	}
	d := &docRow{Key: key}
	err := q.QueryRowContext(ctx, `SELECT t.id, t.title, d.current_version, COALESCE(d.agent_actor_id, ''), COALESCE(a.handle, '')
		FROM document d JOIN ticket t ON t.id = d.ticket_id LEFT JOIN actor a ON a.id = d.agent_actor_id
		WHERE t.workspace_id = ? AND t.number = ?`, ws, n).Scan(&d.TicketID, &d.Title, &d.Current, &d.AgentID, &d.Agent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, problem.NotFound("Document " + key)
	}
	return d, err
}

// loadVersion reads version n of a document; a version it does not have is
// a 404.
func loadVersion(ctx context.Context, q store.Queryer, d *docRow, n int64) (*versionRow, error) {
	v := &versionRow{Number: n}
	var raw, hash string
	err := q.QueryRowContext(ctx, `SELECT v.text, v.sections, COALESCE(v.note, ''), s.handle, v.created_at, COALESCE(ap.handle, ''),
		COALESCE(v.approver_session_id, ''), COALESCE(v.proposal_id, ''), COALESCE(v.restore_of, 0), v.body_hash
		FROM document_version v JOIN actor s ON s.id = v.saved_by LEFT JOIN actor ap ON ap.id = v.approved_by
		WHERE v.ticket_id = ? AND v.number = ?`, d.TicketID, n).
		Scan(&v.Text, &raw, &v.Note, &v.By, &v.At, &v.ApprovedBy, &v.Session, &v.Prop, &v.RestoreOf, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, problem.NotFound(fmt.Sprintf("Version %d of %s", n, d.Key))
	}
	if err != nil {
		return nil, err
	}
	if v.Sections, err = decodeSections(raw); err != nil {
		return nil, err
	}
	// A redacted text is the marker whole (R321), and the sections'
	// offsets name the words it replaced: the first section reads the
	// marker, and the others nothing, after it. Redaction takes whole
	// fields, and 11300's triggers let a text change only to the marker
	// ("redacted by …", within its bound), so any other text that is not
	// the one saved is a damaged version (R335).
	if sum := sha256.Sum256([]byte(v.Text)); hex.EncodeToString(sum[:]) != hash {
		if !core.IsRedactionMarker(v.Text) {
			return nil, problem.Internal(fmt.Sprintf("%s version %d is damaged: its text is neither the one saved nor a redaction's marker.", d.Key, n))
		}
		v.Redacted = true
		markerSections(v.Text, v.Sections)
	}
	return v, nil
}

// markerSections places a redacted version's sections on its marker: the
// first section reads the marker, and the others nothing, after it. The
// names redaction rebuilds (RebuildRedacted) and doc_refs_match both read
// the marker so.
func markerSections(marker string, s []Section) {
	for i := range s {
		s[i].Start, s[i].End = len(marker), len(marker)
	}
	if len(s) > 0 {
		s[0].Start = 0
	}
}

// usedIDs is the highest section id number any version of the document has
// used, so that a new section never takes an id an earlier one held.
func usedIDs(ctx context.Context, q store.Queryer, ticketID string) (int, error) {
	rows, err := q.QueryContext(ctx, "SELECT sections FROM document_version WHERE ticket_id = ?", ticketID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	used := 0
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return 0, err
		}
		s, err := decodeSections(raw)
		if err != nil {
			return 0, err
		}
		used = max(used, maxID(s))
	}
	return used, rows.Err()
}

// loadConfig is the workspace's config.
func loadConfig(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}

// named is a ticket a document names: its key, type and state.
type named struct{ ID, Type, State, Title string }

// tickets reads the workspace's tickets among keys, by key. Each number is
// asked once: a 256 KB text holds fewer distinct keys than SQLite's 32,766
// variables, but its sections can name the same ones many times over.
func tickets(ctx context.Context, q store.Queryer, ws int64, wsKey string, keys []string) (map[string]named, error) {
	out := map[string]named{}
	var nums []any
	asked := map[int64]bool{}
	for _, k := range keys {
		if n, ok := keyNumber(wsKey, k); ok && !asked[n] {
			asked[n] = true
			nums = append(nums, n)
		}
	}
	if len(nums) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT number, id, type, state, title FROM ticket WHERE workspace_id = ? AND number IN (?`+
		strings.Repeat(", ?", len(nums)-1)+`)`, append([]any{ws}, nums...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var t named
		if err := rows.Scan(&n, &t.ID, &t.Type, &t.State, &t.Title); err != nil {
			return nil, err
		}
		out[keyOf(wsKey, n)] = t
	}
	return out, rows.Err()
}

// classify reads Names' refs against the workspace: a key whose ticket is
// an arc is kind arc, and a state the workflows do not have is dropped. It
// returns each named ticket's state, by key.
func classify(ctx context.Context, q store.Queryer, ws int64, wsKey string, cfg *workflow.Config, refs []Ref) ([]Ref, map[string]string, error) {
	var keys []string
	for _, r := range refs {
		if r.Kind == "ticket" {
			keys = append(keys, r.Name)
		}
	}
	found, err := tickets(ctx, q, ws, wsKey, keys)
	if err != nil {
		return nil, nil, err
	}
	states := map[string]bool{}
	for _, wf := range []workflow.Workflow{cfg.Workflow, cfg.ArcWorkflowOf()} {
		for _, s := range wf.States {
			states[s.Name] = true
		}
	}
	state := map[string]string{}
	out := refs[:0:0]
	for _, r := range refs {
		switch r.Kind {
		case "ticket":
			if t, ok := found[r.Name]; ok {
				state[r.Name] = t.State
				if t.Type == cfg.ArcType() {
					r.Kind = "arc"
				}
			}
		case "state":
			if !states[r.Name] {
				continue
			}
		}
		out = append(out, r)
	}
	return out, state, nil
}

// newVersion is a version to save. An approved proposal's names its author,
// the proposer (the caller when ""), and the approver, the approving
// session (an agent's alone; R330) and the proposal's key.
type newVersion struct {
	// ID is the version's id, a new one when "".
	ID        string
	Text      string
	Sections  []Section
	Note      string
	RestoreOf int64
	Author    string
	Approver  string
	Session   string
	Proposal  string
	// Edited is a person's approval with their own edits (R338).
	Edited bool
	// AppliedOnto is the version an approval was applied onto, when the
	// document was saved since its proposal's version (R350).
	AppliedOnto int64
	// ImportCommit is the repository commit an imported version was read
	// at (doc.import).
	ImportCommit string
}

// savedPayload is doc.saved's: at most 2 KB (appendix A3), the sections
// changed 20 then a count, and the note cut to 600 bytes; an approved
// version's also names the approver and its session, and core adds the
// proposal and its proposer, and in an act for people the command.
type savedPayload struct {
	Doc        string   `json:"doc"`
	Version    int64    `json:"version"`
	Sections   []string `json:"sections_changed"`
	More       int      `json:"sections_more,omitempty"`
	Note       string   `json:"note,omitempty"`
	RestoreOf  int64    `json:"restore_of,omitempty"`
	ApprovedBy string   `json:"approved_by,omitempty"`
	Session    string   `json:"approver_session_id,omitempty"`
	// AsCoordinator marks a version saved by a coordinator approving its
	// edit for people (core.Cmd.ActsForPeople).
	AsCoordinator bool `json:"as_coordinator,omitempty"`
}

// cut is s cut to at most n bytes, at a character's start.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8Start(s[n]) {
		n--
	}
	return s[:n]
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// addLink adds the document's relates-to link to the ticket target, whose
// key is key, as link.add does (R324): link.added names both tickets and
// is addressed to the target's assignees, the row's created_seq is its
// seq, and the target's updated_seq moves to it. The document's own moves
// at its doc.saved.
func addLink(c *core.Cmd, d *docRow, key, target string) error {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT DISTINCT actor_id FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? ORDER BY actor_id",
		c.WS, target)
	if err != nil {
		return err
	}
	var aud []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		aud = append(aud, core.AudienceActor+id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	id := clock.NewID("l")
	seq, err := c.Emit(core.EventIn{Type: "link.added", ObjectType: "link", ObjectID: id, VersionAfter: 1, TicketIDs: []string{d.TicketID, target},
		Payload: map[string]string{"ticket": d.Key, "kind": "relates-to", "target": key}, Audience: aud})
	if err != nil {
		return err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO link (id, workspace_id, ticket_id, kind, target_ticket_id, created_seq,
		version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, 'relates-to', ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, d.TicketID, target, seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
		return err
	}
	return ticket.Touch(c, target, seq, false)
}

// saveVersion saves the document's next version: doc.saved, the version's
// row, the document's current version, and the names rebuilt (P3's A).
// prev is the current version, nil for version 1. It is the one writer of
// a version, an approved proposal's included (R330).
func saveVersion(c *core.Cmd, d *docRow, cfg *workflow.Config, prev *versionRow, nv newVersion) (*api.DocAck, error) {
	n := d.Current + 1
	var prevText string
	var prevSecs []Section
	if prev != nil {
		prevText, prevSecs = prev.Text, prev.Sections
	}
	changes, v := Diff(prevText, nv.Text, prevSecs, nv.Sections)
	if len(v) > 0 {
		return nil, fmt.Errorf("%s version %d: diff: %v", d.Key, n, v)
	}
	pl := savedPayload{Doc: d.Key, Version: n, Sections: []string{}, Note: cut(nv.Note, 600), RestoreOf: nv.RestoreOf,
		ApprovedBy: nv.Approver, Session: nv.Session, AsCoordinator: c.ActedForPeople()}
	for _, ch := range changes {
		if len(pl.Sections) < 20 {
			pl.Sections = append(pl.Sections, ch.SectionID)
		} else {
			pl.More++
		}
	}
	seq, err := c.Emit(core.EventIn{Type: "doc.saved", ObjectType: objectType, ObjectID: d.TicketID, VersionAfter: n,
		TicketIDs: []string{d.TicketID}, Payload: pl})
	if err != nil {
		return nil, err
	}
	// doc.saved names the ticket, so it is the ticket's last event.
	if err := ticket.Touch(c, d.TicketID, seq, false); err != nil {
		return nil, err
	}
	secs, err := encodeSections(nv.Sections)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(nv.Text))
	var restoreOf, appliedOnto any
	if nv.RestoreOf > 0 {
		restoreOf = nv.RestoreOf
	}
	if nv.AppliedOnto > 0 {
		appliedOnto = nv.AppliedOnto
	}
	by, author := c.Actor.ID, nv.Author
	if author == "" {
		author = by
	}
	edited := 0
	if nv.Edited {
		edited = 1
	}
	id := nv.ID
	if id == "" {
		id = clock.NewID("dv")
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO document_version (id, workspace_id, ticket_id, number, text, sections, body_hash,
		note, saved_by, approved_by, approver_session_id, edited, applied_onto, proposal_id, restore_of, import_commit, created_seq, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, d.TicketID, n, nv.Text, secs, hex.EncodeToString(sum[:]), nullable(nv.Note), author,
		nullable(nv.Approver), nullable(nv.Session), edited, appliedOnto, nullable(nv.Proposal), restoreOf, nullable(nv.ImportCommit), seq, c.Now, by, c.Now, by); err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE document SET current_version = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE ticket_id = ?`, n, c.Now, by, d.TicketID); err != nil {
		return nil, err
	}
	if err := rebuildRefs(c, d, cfg, prev, nv, seq); err != nil {
		return nil, err
	}
	return &api.DocAck{Doc: d.Key, Version: n, EventSeq: seq}, nil
}

// nullable is s, or NULL when it is "".
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// commentLayout is the reader's comment layout from doc.prefs (BAT-D47;
// R335): empty for a reader who never chose, or who is no member.
func commentLayout(ctx context.Context, q store.Queryer, ws int64, actorID string) (string, error) {
	var layout string
	err := q.QueryRowContext(ctx, "SELECT doc_comments FROM membership WHERE actor_id = ? AND workspace_id = ?", actorID, ws).Scan(&layout)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return layout, err
}

// RebuildRedacted rebuilds the names of each document whose current
// version a redaction rewrote, from the text as redacted (R335), in the
// redaction's command at its event's seq: document_ref holds the current
// version's names alone, so an earlier version's redaction leaves them be.
// A name that survives keeps the seq it was last seen at. App hands it to
// redact, which imports no doc.
func RebuildRedacted(c *core.Cmd, versionIDs []string, seq int64) error {
	done := map[string]bool{}
	for _, id := range versionIDs {
		var ticketID string
		var number, current int64
		err := c.Q.QueryRowContext(c.Ctx, `SELECT v.ticket_id, v.number, d.current_version FROM document_version v
			JOIN document d ON d.ticket_id = v.ticket_id WHERE v.workspace_id = ? AND v.id = ?`, c.WS, id).Scan(&ticketID, &number, &current)
		if err != nil {
			return fmt.Errorf("version %s: %w", id, err)
		}
		if number != current || done[ticketID] {
			continue
		}
		done[ticketID] = true
		d := &docRow{TicketID: ticketID, Current: current}
		var n int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT number FROM ticket WHERE id = ?", ticketID).Scan(&n); err != nil {
			return err
		}
		d.Key = c.WSKey + "-" + strconv.FormatInt(n, 10)
		v, err := loadVersion(c.Ctx, c.Q, d, current)
		if err != nil {
			return err
		}
		cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
		if err != nil {
			return err
		}
		if err := rebuildRefs(c, d, cfg, v, newVersion{Text: v.Text, Sections: v.Sections}, seq); err != nil {
			return err
		}
	}
	return nil
}

// rebuildRefs replaces the document's names with the new version's (P3's
// A). A name a section kept with the section's text unchanged keeps the seq
// it was last seen at; every other is seen at this save's.
func rebuildRefs(c *core.Cmd, d *docRow, cfg *workflow.Config, prev *versionRow, nv newVersion, seq int64) error {
	refs, v := Names(nv.Text, nv.Sections)
	if len(v) > 0 {
		return fmt.Errorf("%s: names: %v", d.Key, v)
	}
	refs, _, err := classify(c.Ctx, c.Q, c.WS, c.WSKey, cfg, refs)
	if err != nil {
		return err
	}
	same := map[string]bool{}
	if prev != nil {
		old := map[string]string{}
		for _, s := range prev.Sections {
			old[s.ID] = prev.Text[s.Start:s.End]
		}
		for _, s := range nv.Sections {
			if t, ok := old[s.ID]; ok && t == nv.Text[s.Start:s.End] {
				same[s.ID] = true
			}
		}
	}
	seen := map[Ref]int64{}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT section_id, kind, name, seen_seq FROM document_ref WHERE ticket_id = ?", d.TicketID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var r Ref
		var s int64
		if err := rows.Scan(&r.SectionID, &r.Kind, &r.Name, &s); err != nil {
			rows.Close()
			return err
		}
		seen[r] = s
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM document_ref WHERE ticket_id = ?", d.TicketID); err != nil {
		return err
	}
	gone, err := unresolved(c, refs)
	if err != nil {
		return err
	}
	for _, r := range refs {
		at := seq
		if s, ok := seen[r]; ok && same[r.SectionID] {
			at = s
		} else if gone[r] {
			continue
		}
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO document_ref (workspace_id, ticket_id, section_id, kind, name, seen_seq)
			VALUES (?, ?, ?, ?, ?, ?)`, c.WS, d.TicketID, r.SectionID, r.Kind, r.Name, at); err != nil {
			return err
		}
	}
	return nil
}
