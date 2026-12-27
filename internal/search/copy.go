package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// The places a text is in, search_text's place column.
const (
	PlaceTitle      = "title"
	PlaceGoal       = "goal"
	PlaceStatus     = "status"
	PlaceNextStep   = "next_step"
	PlaceNotes      = "notes"
	PlaceFields     = "fields"
	PlaceEntry      = "entry"
	PlaceEntryField = "entry_field"
	PlaceStep       = "step"
)

// At is where a text is on its ticket: its place, and the entry's or the
// step's id, empty for the title, the summary and the ticket's own fields.
type At struct{ Place, ID string }

// Source reads the texts of one object of a ticket as they are written,
// each with where it is: the title, the summary and the ticket's own fields
// (ticket.TextTicket), an entry or a step (ticket.TextEntry,
// ticket.TextItem) by its id, or with no id the ticket's every one. An
// entry's body is one text; those of its fields that hold words and why it
// was declined or withdrawn are another, in several parts, as the ticket's
// fields are and a step's text, done when, detail and why it was dropped.
// A reason the server gives by itself is no one's text and is left out: the
// state a question closed with, and "ticket done" or "ticket closed" on a
// step. So are a place with no text, and a part a redaction made its
// marker: every text redacted alike has its words.
func Source(ctx context.Context, q store.Queryer, ws int64, object, ticketID, id string) (map[At][]string, error) {
	query, args := "", []any{ws, ticketID}
	switch object {
	case ticket.TextTicket:
		query = `SELECT '', t.title, COALESCE(s.goal, ''), COALESCE(s.status, ''), COALESCE(s.next_step, ''), COALESCE(s.notes, ''), t.fields
			FROM ticket t LEFT JOIN summary s ON s.workspace_id = t.workspace_id AND s.ticket_id = t.id WHERE t.workspace_id = ? AND t.id = ?`
	case ticket.TextEntry:
		query = `SELECT id, type, body, fields, CASE WHEN state IN ('declined', 'withdrawn') THEN COALESCE(reason, '') ELSE '' END, '', ''
			FROM entry WHERE workspace_id = ? AND ticket_id = ?`
	case ticket.TextItem:
		// The two reasons are item.ReasonTicketDone and ReasonTicketClosed.
		query = `SELECT id, text, COALESCE(done_when, ''), COALESCE(detail, ''),
			CASE WHEN drop_reason IN ('ticket done', 'ticket closed') THEN '' ELSE COALESCE(drop_reason, '') END, '', ''
			FROM item WHERE workspace_id = ? AND ticket_id = ?`
	default:
		return nil, fmt.Errorf("search: no texts of a %q", object)
	}
	if id != "" {
		query, args = query+" AND id = ?", append(args, id)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[At][]string{}
	put := func(place, id string, texts ...string) {
		for _, s := range texts {
			if s != "" && !redacted(s) {
				out[At{place, id}] = append(out[At{place, id}], s)
			}
		}
	}
	for rows.Next() {
		var of string
		var v [6]string
		if err := rows.Scan(&of, &v[0], &v[1], &v[2], &v[3], &v[4], &v[5]); err != nil {
			return nil, err
		}
		switch object {
		case ticket.TextTicket:
			for i, place := range []string{PlaceTitle, PlaceGoal, PlaceStatus, PlaceNextStep, PlaceNotes} {
				put(place, "", v[i])
			}
			texts, err := ticketTexts(v[5])
			if err != nil {
				return nil, fmt.Errorf("search: ticket %s's fields: %w", ticketID, err)
			}
			put(PlaceFields, "", texts...)
		case ticket.TextEntry:
			put(PlaceEntry, of, v[1])
			texts, err := fieldTexts(v[0], v[2], v[3])
			if err != nil {
				return nil, fmt.Errorf("search: entry %s's fields: %w", of, err)
			}
			put(PlaceEntryField, of, texts...)
		case ticket.TextItem:
			put(PlaceStep, of, v[0], v[1], v[2], v[3])
		}
	}
	return out, rows.Err()
}

// ticketTexts are the texts in a ticket's own fields: every string there, in
// a table's cells and a picture's caption and callouts too, whatever type
// the workspace's config gives its field, since a change of the config
// writes no copy. The ids the server keeps there are left out: the step a
// ticket is made from, and a picture's image.
func ticketTexts(fields string) (out []string, err error) {
	var all map[string]any
	if err := json.Unmarshal([]byte(fields), &all); err != nil {
		return nil, err
	}
	delete(all, ticket.FieldFromItem)
	pictures, _ := all[ticket.FieldPictures].([]any)
	for _, p := range pictures {
		if p, ok := p.(map[string]any); ok {
			delete(p, "image")
		}
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			out = append(out, v)
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(v)) {
				walk(v[k])
			}
		}
	}
	walk(all)
	return out, nil
}

// fieldTexts are the texts among an entry's fields that a person would
// look for: where a hand-off stopped, its next steps, its branch and paths,
// where a finding is, and a decision's comment, why and pictures' words;
// and its reason, unless it is the server's on a request to assign the
// ticket. The rest are ids, hashes, handles and codes.
func fieldTexts(typ, fields, reason string) ([]string, error) {
	if fields == "" || fields == "{}" {
		return []string{reason}, nil
	}
	if typ == api.EntryDecision {
		var f api.DecisionEntryFields
		if err := json.Unmarshal([]byte(fields), &f); err != nil {
			return nil, err
		}
		out := []string{f.Comment, f.Reasoning}
		for _, im := range f.Images {
			out = append(out, im.Caption, im.Alt)
		}
		return out, nil
	}
	var f api.EntryFields
	if err := json.Unmarshal([]byte(fields), &f); err != nil {
		return nil, err
	}
	out := append([]string{f.StoppedAt}, f.Next...)
	if f.Work != nil {
		out = append(append(out, f.Work.Branch), f.Work.Paths...)
	}
	if f.AssignRequest && strings.HasPrefix(reason, ticket.RequestAssigned) {
		reason = ""
	}
	return append(out, f.At, reason), nil
}

// redacted reports whether a text is a redaction's marker (redact.Marker),
// as similar and redact test it.
func redacted(s string) bool {
	return strings.HasPrefix(s, "redacted by ") && len(s) <= api.RedactionMarkerMax
}

// fold is a source's texts as their row keeps them: each folded, a line end
// between two, which no folded word holds, so no word is found across them.
func fold(texts []string) string {
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = Fold(s)
	}
	return strings.Join(out, "\n")
}

// Copy writes the folded copy of one object's texts, in the command that
// wrote them: ticket.CopyText's, which app wires. Only a row that differs
// is written, so an edit of a status writes one. An entry's are written
// without comparing, at its append and when it gains the reason it was
// declined or withdrawn for: no text of it goes but by a redaction. A step
// that has left the ticket loses its row there.
func Copy(c *core.Cmd, object, ticketID, id string) error {
	if guardSearchCopy.Off() {
		return nil
	}
	want, err := Source(c.Ctx, c.Q, c.WS, object, ticketID, id)
	if err != nil {
		return err
	}
	var have map[At]string
	switch object {
	case ticket.TextTicket:
		have, err = stored(c.Ctx, c.Q, c.WS, ticketID, "AND source_id = ''")
	case ticket.TextItem:
		have, err = stored(c.Ctx, c.Q, c.WS, ticketID, "AND place = ? AND source_id = ?", PlaceStep, id)
	}
	if err != nil {
		return err
	}
	return write(c.Ctx, c.Q, c.WS, ticketID, want, have)
}

// stored are a ticket's rows, those that also hold of.
func stored(ctx context.Context, q store.Queryer, ws int64, ticketID, of string, args ...any) (map[At]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT place, source_id, folded FROM search_text WHERE workspace_id = ? AND ticket_id = ? "+of,
		append([]any{ws, ticketID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[At]string{}
	for rows.Next() {
		var at At
		var folded string
		if err := rows.Scan(&at.Place, &at.ID, &folded); err != nil {
			return nil, err
		}
		out[at] = folded
	}
	return out, rows.Err()
}

// differ is what makes a ticket's rows, have, those its texts want: the
// rows to put, folded, and the ones to take away.
func differ(want map[At][]string, have map[At]string) (put map[At]string, gone []At) {
	put = map[At]string{}
	for at, texts := range want {
		folded := fold(texts)
		if was, ok := have[at]; !ok || was != folded {
			put[at] = folded
		}
	}
	for at := range have {
		if _, ok := want[at]; !ok {
			gone = append(gone, at)
		}
	}
	return put, gone
}

// write makes a ticket's rows, have, those its texts want.
func write(ctx context.Context, q store.Queryer, ws int64, ticketID string, want map[At][]string, have map[At]string) error {
	put, gone := differ(want, have)
	for _, at := range gone {
		if _, err := q.ExecContext(ctx, "DELETE FROM search_text WHERE workspace_id = ? AND ticket_id = ? AND place = ? AND source_id = ?",
			ws, ticketID, at.Place, at.ID); err != nil {
			return err
		}
	}
	for at, folded := range put {
		if _, err := q.ExecContext(ctx, `INSERT INTO search_text (workspace_id, ticket_id, place, source_id, folded) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (workspace_id, ticket_id, place, source_id) DO UPDATE SET folded = excluded.folded`,
			ws, ticketID, at.Place, at.ID, folded); err != nil {
			return err
		}
	}
	return nil
}

// whole reads every text of a ticket and every row it has.
func whole(ctx context.Context, q store.Queryer, ws int64, ticketID string) (want map[At][]string, have map[At]string, err error) {
	want = map[At][]string{}
	for _, object := range []string{ticket.TextTicket, ticket.TextEntry, ticket.TextItem} {
		texts, err := Source(ctx, q, ws, object, ticketID, "")
		if err != nil {
			return nil, nil, err
		}
		for at, s := range texts {
			want[at] = s
		}
	}
	have, err = stored(ctx, q, ws, ticketID, "")
	return want, have, err
}

// Redact makes the rows of the tickets a redaction changed anew from their
// texts as redacted, in its command: app registers it as an observer. It
// goes over the whole ticket, since one redaction reaches an answer and its
// decision's entries on several, and writes the rows that differ.
func Redact(c *core.Cmd, keys []string) error {
	if guardSearchRedact.Off() {
		return nil
	}
	for _, key := range keys {
		ref, err := ticket.LoadRef(c, key)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			continue
		} else if err != nil {
			return err
		}
		want, have, err := whole(c.Ctx, c.Q, c.WS, ref.ID)
		if err != nil {
			return err
		}
		if err := write(c.Ctx, c.Q, c.WS, ref.ID, want, have); err != nil {
			return err
		}
	}
	return nil
}

// Consistent is search_consistent: the rows of every ticket that is not
// still to be filled equal its texts folded now, and no row is of a ticket
// that is not there. It names each difference by its place, never its text.
func Consistent(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT t.workspace_id, t.number, t.id FROM ticket t WHERE NOT EXISTS
		(SELECT 1 FROM search_fill f WHERE f.workspace_id = t.workspace_id AND f.ticket_id = t.id) ORDER BY t.workspace_id, t.number`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type ref struct {
		ws, number int64
		id         string
	}
	var all []ref
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.ws, &r.number, &r.id); err != nil {
			return err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	var errs []error
	for _, r := range all {
		want, have, err := whole(ctx, q, r.ws, r.id)
		if err != nil {
			return err
		}
		differs := func(at At, how string) {
			if !guardSearchCheck.Off() {
				errs = append(errs, fmt.Errorf("search_consistent: ticket %d/%d's %s %s %s", r.ws, r.number, at.Place, at.ID, how))
			}
		}
		put, gone := differ(want, have)
		for at := range put {
			if _, ok := have[at]; ok {
				differs(at, "is not as its copy")
			} else {
				differs(at, "has no copy")
			}
		}
		for _, at := range gone {
			differs(at, "has a copy and no text")
		}
	}
	var lost int64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM search_text s WHERE NOT EXISTS
		(SELECT 1 FROM ticket t WHERE t.workspace_id = s.workspace_id AND t.id = s.ticket_id)`).Scan(&lost); err != nil {
		return err
	}
	if lost > 0 {
		errs = append(errs, fmt.Errorf("search_consistent: %d rows are of no ticket", lost))
	}
	return errors.Join(errs...)
}
