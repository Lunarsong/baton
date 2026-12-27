package similar

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// The profile's fields (design section 3): BM25F weighs the title 3, the
// goal 2, the status, next step and notes 1, and current entries 0.5,
// their first 1 KB each.
const (
	fieldTitle = iota
	fieldGoal
	fieldBody
	fieldEntries
	nFields
)

var (
	fieldTag    = [nFields]string{"t", "g", "b", "e"}
	fieldWeight = [nFields]float64{3, 2, 1, 0.5}
)

// profileMax is a profile's terms' limit: 16 KB, title and summary first,
// then the newest current entries.
const profileMax = 16 << 10

// entryMax is how much of each current entry counts.
const entryMax = 1 << 10

// The kinds of signal rows.
const (
	kindPath   = "path"
	kindDir    = "dir"
	kindFP     = "fp"
	kindTest   = "test"
	kindCommit = "commit"
	kindLabel  = "label"
)

// sourceField is a signal row from the ticket's own signals and labels.
const sourceField = "field"

// signalRow is one ticket_signal row's kind and value.
type signalRow struct{ kind, value string }

// derived is what Index writes for a ticket: its profile's terms, their
// count, and its field-sourced signal rows.
type derived struct {
	terms   string
	count   int
	signals []signalRow
}

// derive reads a ticket's title, summary, current entries, signals and
// labels, and returns its derived rows. It is the one derivation: Index,
// the first-start build, Rebuild and Consistent all call it.
func derive(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*derived, error) {
	var title, goal, status, next, notes string
	var signals sql.NullString
	err := q.QueryRowContext(ctx, `SELECT t.title, t.signals, COALESCE(s.goal, ''), COALESCE(s.status, ''), COALESCE(s.next_step, ''),
		COALESCE(s.notes, '') FROM ticket t LEFT JOIN summary s ON s.workspace_id = t.workspace_id AND s.ticket_id = t.id
		WHERE t.workspace_id = ? AND t.id = ?`, ws, ticketID).Scan(&title, &signals, &goal, &status, &next, &notes)
	if err != nil {
		return nil, fmt.Errorf("similar: ticket %s: %w", ticketID, err)
	}
	// A text a redaction made its marker gives no terms (R440): every text
	// redacted alike shares the marker's words.
	for _, s := range []*string{&title, &goal, &status, &next, &notes} {
		if redacted(*s) {
			*s = ""
		}
	}
	var fields [nFields][]string
	fields[fieldTitle] = Terms(title)
	fields[fieldGoal] = Terms(goal)
	fields[fieldBody] = Terms(status + "\n" + next + "\n" + notes)
	rows, err := q.QueryContext(ctx, `SELECT body FROM entry WHERE workspace_id = ? AND ticket_id = ? AND state = 'current'
		ORDER BY created_seq DESC, id`, ws, ticketID)
	if err != nil {
		return nil, err
	}
	var bodies []string
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			rows.Close()
			return nil, err
		}
		if !redacted(b) {
			bodies = append(bodies, cut(b, entryMax))
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	d := &derived{}
	var sb strings.Builder
	for f := fieldTitle; f < fieldEntries; f++ {
		writeField(&sb, f, fields[f], &d.count)
	}
	var entryTerms []string
	for _, b := range bodies {
		ts := Terms(b)
		if sb.Len()+len(strings.Join(append(entryTerms, ts...), " "))+3 > profileMax {
			break
		}
		entryTerms = append(entryTerms, ts...)
	}
	writeField(&sb, fieldEntries, entryTerms, &d.count)
	d.terms = cut(sb.String(), profileMax)

	if signals.Valid && signals.String != "" {
		var s api.Signals
		if err := json.Unmarshal([]byte(signals.String), &s); err != nil {
			return nil, fmt.Errorf("similar: ticket %s: signals: %w", ticketID, err)
		}
		d.signals = append(d.signals, signalRows(s.Paths, errorFP(s.Error), s.Tests, s.Commits, nil)...)
	}
	labels, err := ticketLabels(ctx, q, ws, ticketID)
	if err != nil {
		return nil, err
	}
	d.signals = dedupe(append(d.signals, signalRows(nil, "", nil, nil, labels)...))
	return d, nil
}

// writeField appends one field's line, "tag<TAB>terms", to a profile.
func writeField(sb *strings.Builder, f int, terms []string, count *int) {
	if len(terms) == 0 {
		return
	}
	sb.WriteString(fieldTag[f])
	sb.WriteByte('\t')
	sb.WriteString(strings.Join(terms, " "))
	sb.WriteByte('\n')
	*count += len(terms)
}

// parseProfile splits a profile's terms back into its fields.
func parseProfile(terms string) [nFields][]string {
	var out [nFields][]string
	for _, line := range strings.Split(terms, "\n") {
		tag, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		for f := range fieldTag {
			if fieldTag[f] == tag {
				out[f] = append(out[f], strings.Fields(rest)...)
			}
		}
	}
	return out
}

// errorFP is a signal error's fingerprint: the signature's, computed here
// as the client computes it, whenever a signature is sent (a client's
// fingerprint is never trusted beside it); the one given only alone.
func errorFP(e *api.SignalError) string {
	if e == nil || redacted(e.Signature) {
		return ""
	}
	if strings.TrimSpace(e.Signature) != "" {
		_, fp := Fingerprint(e.Signature)
		return fp
	}
	return e.Fingerprint
}

// signalRows are the rows a set of signals gives: each path and its
// directory, the fingerprint, each test by its top-level name, each commit
// by its first 7 characters, each label. A value redacted gives none.
func signalRows(paths []string, fp string, tests, commits, labels []string) []signalRow {
	var out []signalRow
	for _, p := range paths {
		if p = cleanPath(p); p != "" && !redacted(p) {
			out = append(out, signalRow{kindPath, p})
			if d := path.Dir(p); d != "." && d != "/" {
				out = append(out, signalRow{kindDir, d})
			}
		}
	}
	if fp != "" && !redacted(fp) {
		out = append(out, signalRow{kindFP, fp})
	}
	for _, t := range tests {
		if t = strings.TrimSpace(strings.SplitN(t, "/", 2)[0]); t != "" && !redacted(t) {
			out = append(out, signalRow{kindTest, t})
		}
	}
	for _, c := range commits {
		if c = strings.ToLower(strings.TrimSpace(c)); len(c) >= 7 && !redacted(c) {
			out = append(out, signalRow{kindCommit, c[:7]})
		}
	}
	for _, l := range labels {
		out = append(out, signalRow{kindLabel, l})
	}
	return out
}

// cleanPath is a repository-relative path with ./, a/ and b/ and
// backslashes normalised (design section 3).
func cleanPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	for _, pre := range []string{"./", "a/", "b/"} {
		p = strings.TrimPrefix(p, pre)
	}
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

// redacted reports whether a text or a signal's value, or its start, is a
// redaction's marker, "redacted by <handle>, <day>: <reason>", which
// redact.Marker writes in place of the whole value: it gives no terms and
// no row, since every value redacted alike would share them. The test is
// redact's own (isMarker), the marker as it is written: in lower case and
// within its bytes, so a title that begins "Redacted by" keeps its words
// (R442), and a path or test cut at a slash in the reason is still caught.
func redacted(v string) bool {
	return strings.HasPrefix(v, "redacted by ") && len(v) <= api.RedactionMarkerMax
}

// dedupe sorts rows and drops repeats, so both engines write them alike.
func dedupe(rows []signalRow) []signalRow {
	slices.SortFunc(rows, func(a, b signalRow) int {
		if c := strings.Compare(a.kind, b.kind); c != 0 {
			return c
		}
		return strings.Compare(a.value, b.value)
	})
	return slices.Compact(rows)
}

func ticketLabels(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT label FROM ticket_label WHERE workspace_id = ? AND ticket_id = ?", ws, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// write replaces a ticket's profile and field-sourced signal rows, at seq.
// Rows from other sources are left: entries', links', moves', and those a
// merge copied in (source "merge", 2a's api.SignalFromMerge), which only
// the unmerge removes (R435).
func write(ctx context.Context, q store.Queryer, ws int64, ticketID string, d *derived, seq int64) error {
	if _, err := q.ExecContext(ctx, "DELETE FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", ws, ticketID); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO ticket_profile (workspace_id, ticket_id, terms, term_count, updated_seq)
		VALUES (?, ?, ?, ?, ?)`, ws, ticketID, d.terms, d.count, seq); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, "DELETE FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source = ?",
		ws, ticketID, sourceField); err != nil {
		return err
	}
	for _, s := range d.signals {
		if _, err := q.ExecContext(ctx, `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
			VALUES (?, ?, ?, ?, ?, ?)`, ws, ticketID, s.kind, s.value, sourceField, ticketID); err != nil {
			return err
		}
	}
	return nil
}

// Index writes a ticket's derived rows in the command, outside the hash:
// its profile and its field-sourced signal rows, and sets the profile's
// updated_seq to the command's seq. The derived tables' only writer.
//
// The command's seq is the newest event of the command's workspace in its
// transaction, so Index is called AFTER the command emits the event that
// wrote the ticket (its ticket.created, ticket.updated, the entry's or the
// link's event); called before, the profile would carry the previous seq
// and a re-score from that seq would miss it.
func Index(c *core.Cmd, ticketID string) error {
	seq, err := head(c)
	if err != nil {
		return err
	}
	return indexAt(c, ticketID, seq)
}

// head is the newest event of the command's workspace in its transaction.
func head(c *core.Cmd) (int64, error) {
	var seq int64
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", c.WS).Scan(&seq)
	return seq, err
}

// indexAt is Index with the seq the profile takes.
func indexAt(c *core.Cmd, ticketID string, seq int64) error {
	if guardProfileSeq.Off() {
		// The profile keeps the mark it had.
		_ = c.Q.QueryRowContext(c.Ctx, "SELECT updated_seq FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", c.WS, ticketID).Scan(&seq)
	}
	d, err := derive(c.Ctx, c.Q, c.WS, ticketID)
	if err != nil {
		return err
	}
	return write(c.Ctx, c.Q, c.WS, ticketID, d, seq)
}

// Rebuild rebuilds every ticket's derived rows from its sources, as
// bookkeeping that writes no event (I1): offline, as migrate runs (baton
// similar rebuild), and at the first start. Each profile's updated_seq is
// its workspace's head. With missingOnly it builds only tickets with no
// profile, as at the first start after the migration, and those whose
// profile is older than the redaction of an answer they hold, whose words
// it may still have.
func Rebuild(ctx context.Context, st *store.Store, missingOnly bool) (int, error) {
	release, err := st.AcquireWriter(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	query := "SELECT t.workspace_id, t.id, w.event_seq FROM ticket t JOIN workspace w ON w.id = t.workspace_id"
	if missingOnly || guardSimilarRebuild.Off() {
		query += ` WHERE NOT EXISTS (SELECT 1 FROM ticket_profile p WHERE p.workspace_id = t.workspace_id AND p.ticket_id = t.id)
			OR EXISTS (SELECT 1 FROM redaction r JOIN entry e ON e.workspace_id = r.workspace_id AND r.targets LIKE '%' || e.decision_answer_id || '%'
				JOIN ticket_profile p ON p.workspace_id = e.workspace_id AND p.ticket_id = e.ticket_id AND p.updated_seq < r.seq
				WHERE e.workspace_id = t.workspace_id AND e.ticket_id = t.id AND e.decision_answer_id IS NOT NULL)`
	}
	rows, err := tx.QueryContext(ctx, query+" ORDER BY t.workspace_id, t.number")
	if err != nil {
		return 0, err
	}
	type todo struct {
		ws, head int64
		id       string
	}
	var all []todo
	for rows.Next() {
		var x todo
		if err := rows.Scan(&x.ws, &x.id, &x.head); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var keys []string
	for i, x := range all {
		d, err := derive(ctx, tx, x.ws, x.id)
		if err != nil {
			return 0, err
		}
		if err := write(ctx, tx, x.ws, x.id, d, x.head); err != nil {
			return 0, err
		}
		if i == 0 || all[i-1].ws != x.ws {
			_, _, genesis, _, err := heads(ctx, tx, x.ws, 0)
			if err != nil {
				return 0, err
			}
			keys = append(keys, cacheKey(x.ws, genesis))
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	// The rewritten profiles carry the head the held postings are already
	// at, so no catch-up would read them: each rebuilt workspace's go, and
	// its next ranking builds afresh.
	for _, k := range keys {
		postings.forget(k)
	}
	return len(all), nil
}

// Consistent is similar_consistent (appendix B's soak): every ticket's
// profile and field-sourced signal rows equal what derive gives from its
// sources now, and the process's postings for each workspace equal postings
// built afresh from its profiles. It reports every difference, joined, or
// nil. A ticket with no profile yet is reported only with requireAll, which
// the soak sets once every command indexes.
func Consistent(ctx context.Context, q store.Queryer, requireAll bool) error {
	rows, err := q.QueryContext(ctx, `SELECT t.workspace_id, t.id, t.number, p.terms, p.term_count FROM ticket t
		LEFT JOIN ticket_profile p ON p.workspace_id = t.workspace_id AND p.ticket_id = t.id ORDER BY t.workspace_id, t.number`)
	if err != nil {
		return err
	}
	type have struct {
		ws, n  int64
		id     string
		terms  sql.NullString
		count  sql.NullInt64
		fields []signalRow
	}
	var all []have
	for rows.Next() {
		var h have
		if err := rows.Scan(&h.ws, &h.id, &h.n, &h.terms, &h.count); err != nil {
			rows.Close()
			return err
		}
		all = append(all, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var diffs []string
	wss := map[int64]bool{}
	for _, h := range all {
		wss[h.ws] = true
		if !h.terms.Valid {
			if requireAll {
				diffs = append(diffs, fmt.Sprintf("ticket %d/%d has no profile", h.ws, h.n))
			}
			continue
		}
		d, err := derive(ctx, q, h.ws, h.id)
		if err != nil {
			return err
		}
		if d.terms != h.terms.String || int64(d.count) != h.count.Int64 {
			diffs = append(diffs, fmt.Sprintf("ticket %d/%d's profile differs from its sources", h.ws, h.n))
		}
		got, err := storedSignals(ctx, q, h.ws, h.id, sourceField)
		if err != nil {
			return err
		}
		if !slices.Equal(got, d.signals) {
			diffs = append(diffs, fmt.Sprintf("ticket %d/%d's signal rows are %v, its sources give %v", h.ws, h.n, got, d.signals))
		}
	}
	for ws := range wss {
		if msg, err := postingsConsistent(ctx, q, ws); err != nil {
			return err
		} else if msg != "" {
			diffs = append(diffs, msg)
		}
	}
	slices.Sort(diffs)
	if len(diffs) > 0 {
		return fmt.Errorf("similar_consistent: %s", strings.Join(diffs, "; "))
	}
	return nil
}

// storedSignals are a ticket's signal rows of one source, or of every
// source when source is "", sorted and without repeats.
func storedSignals(ctx context.Context, q store.Queryer, ws int64, ticketID, source string) ([]signalRow, error) {
	query, args := "SELECT kind, value FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ?", []any{ws, ticketID}
	if source != "" {
		query, args = query+" AND source = ?", append(args, source)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []signalRow
	for rows.Next() {
		var s signalRow
		if err := rows.Scan(&s.kind, &s.value); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return dedupe(out), rows.Err()
}
