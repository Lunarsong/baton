package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
)

// facts is what the soak reads of a pool ticket before and after a request,
// in one read transaction: the ticket, its summary, its open findings and
// questions, whether a current hand-off is newer than its entry into its
// state, its open decision waits, and how many of its workspace's tickets
// are in each state. From
// them the workflow model predicts a move's answer (slice 2a plan, section
// 4); comparing two readings tells a race from a wrong answer.
type facts struct {
	id              string
	state, priority string
	version         int64
	fields          map[string]any
	enteredSeq      int64 // the event that moved the ticket into its state

	sumVersion int64
	goal       string
	status     string
	nextStep   string
	notes      string
	editedSeq  int64 // the summary's last edit's event; 0 when never edited

	openFindings  map[string]int // open findings by severity
	openQuestions int
	handoffSince  bool           // a current hand-off newer than enteredSeq
	openWaits     map[string]int // open waits by kind (slice 2b, 2c)
	// openItems are the open items; unverifiedItems the done ones with no
	// evidence, or assumed (slice 2c, F2).
	openItems, unverifiedItems int
	// unsettled counts, by owner, the open items not touched since the
	// later of the ticket's entry into its state, its summary's last edit
	// and its newest evidence or hand-off entry: what settle_items refuses
	// an agent owning them, or holding their role (slice 2d, F3).
	unsettled map[string]int

	inState map[string]int // the workspace's tickets by state

	// claims are the ticket's claims, newest first; active, whether its
	// state is of the active category; now, the clock when read (slice 3).
	claims []claimFact
	active bool
	now    int64

	head int64 // the workspace's head event when read
}

// summaryField returns a summary field by its name without "summary.".
func (f facts) summaryField(name string) string {
	switch name {
	case "goal":
		return f.goal
	case "status":
		return f.status
	case "next_step":
		return f.nextStep
	case "notes":
		return f.notes
	}
	return ""
}

// summaryEdited reports whether the summary was edited since the ticket
// entered its state (slice 2a plan, ruling 2).
func (f facts) summaryEdited() bool { return f.editedSeq > f.enteredSeq }

// readFacts reads a pool ticket's facts in one read transaction, so that
// they agree with each other: a snapshot on SQLite's WAL, repeatable read
// on PostgreSQL.
func (s *soak) readFacts(t ticketRef) (facts, bool) {
	ctx := context.Background()
	st := s.app.Deps.Store
	opts := &sql.TxOptions{ReadOnly: true}
	if st.Engine == "postgres" { // the store's Engine; tools may not import store (the fixed import graph)
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := st.R.BeginTx(ctx, opts)
	if err != nil {
		s.bad("reading %s: %v", t.key, err)
		return facts{}, false
	}
	defer tx.Rollback()
	f := facts{openFindings: map[string]int{}, inState: map[string]int{}}
	ws := s.ws[t.ws]
	var fields string
	if err := tx.QueryRowContext(ctx, `SELECT id, state, priority, version, fields, state_entered_seq FROM ticket
		WHERE workspace_id = ? AND number = ?`, ws, t.number).Scan(&f.id, &f.state, &f.priority, &f.version, &fields, &f.enteredSeq); err != nil {
		s.bad("reading %s: %v", t.key, err)
		return f, false
	}
	if err := json.Unmarshal([]byte(fields), &f.fields); err != nil {
		s.bad("reading %s: fields: %v", t.key, err)
		return f, false
	}
	var edited sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT version, goal, status, next_step, notes, edited_seq FROM summary
		WHERE workspace_id = ? AND ticket_id = ?`, ws, f.id).Scan(&f.sumVersion, &f.goal, &f.status, &f.nextStep, &f.notes, &edited); err != nil {
		s.bad("reading %s's summary: %v", t.key, err)
		return f, false
	}
	f.editedSeq = edited.Int64
	rows, err := tx.QueryContext(ctx, `SELECT type, fields, created_seq FROM entry WHERE workspace_id = ? AND ticket_id = ?
		AND ((type IN ('finding', 'question') AND state = 'open') OR (type = 'handoff' AND state = 'current'))`, ws, f.id)
	if err != nil {
		s.bad("reading %s's entries: %v", t.key, err)
		return f, false
	}
	for rows.Next() {
		var typ, ef string
		var seq int64
		if err := rows.Scan(&typ, &ef, &seq); err != nil {
			rows.Close()
			s.bad("reading %s's entries: %v", t.key, err)
			return f, false
		}
		switch typ {
		case "finding":
			var x struct {
				Severity string `json:"severity"`
			}
			_ = json.Unmarshal([]byte(ef), &x)
			f.openFindings[x.Severity]++
		case "question":
			f.openQuestions++
		case "handoff":
			if seq > f.enteredSeq {
				f.handoffSince = true
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		s.bad("reading %s's entries: %v", t.key, err)
		return f, false
	}
	f.openWaits = map[string]int{}
	rows, err = tx.QueryContext(ctx, "SELECT kind, COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open' GROUP BY kind",
		ws, f.id)
	if err != nil {
		s.bad("reading %s's waits: %v", t.key, err)
		return f, false
	}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			rows.Close()
			s.bad("reading %s's waits: %v", t.key, err)
			return f, false
		}
		f.openWaits[kind] = n
	}
	rows.Close()
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN state = 'open' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN state = 'done' AND (evidence = '[]' OR confidence = 'assumed') THEN 1 ELSE 0 END), 0)
		FROM item WHERE workspace_id = ? AND ticket_id = ?`, ws, f.id).Scan(&f.openItems, &f.unverifiedItems); err != nil {
		s.bad("reading %s's items: %v", t.key, err)
		return f, false
	}
	var since int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(created_seq), 0) FROM entry WHERE workspace_id = ? AND ticket_id = ?
		AND type IN ('evidence', 'handoff')`, ws, f.id).Scan(&since); err != nil {
		s.bad("reading %s's evidence and hand-offs: %v", t.key, err)
		return f, false
	}
	since = max(since, f.enteredSeq, f.editedSeq)
	f.unsettled = map[string]int{}
	rows, err = tx.QueryContext(ctx, `SELECT COALESCE(owner, ''), COUNT(*) FROM item WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'
		AND touched_seq < ? GROUP BY owner`, ws, f.id, since)
	if err != nil {
		s.bad("reading %s's unsettled items: %v", t.key, err)
		return f, false
	}
	for rows.Next() {
		var owner string
		var n int
		if err := rows.Scan(&owner, &n); err != nil {
			rows.Close()
			s.bad("reading %s's unsettled items: %v", t.key, err)
			return f, false
		}
		f.unsettled[owner] = n
	}
	rows.Close()
	if f.claims, err = readClaims(ctx, tx, ws, f.id); err != nil {
		s.bad("reading %s's claims: %v", t.key, err)
		return f, false
	}
	f.active, f.now = s.model(t.ws).active[f.state], s.clock.NowMs()
	if err := tx.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", ws).Scan(&f.head); err != nil {
		s.bad("reading %s's workspace head: %v", t.key, err)
		return f, false
	}
	m := s.model(t.ws)
	if f.inState, err = readColumns(ctx, tx, ws, m.arcType, m.designType); err != nil {
		s.bad("reading %s's workspace: %v", t.key, err)
		return f, false
	}
	return f, true
}

// wipRow is a ticket as a column's count reads it: its id, key, type,
// state and parent's id ("" for none).
type wipRow struct{ id, key, typ, state, parent string }

// focusBody is what a column's count reads of the workspace's focus, as
// its row stores it: the arcs in Now and Next, and the paused arcs, each
// with the smaller arcs inside it that its pause excepts.
type focusBody struct {
	Now, Next []struct {
		Arc string `json:"arc"`
	}
	Paused []struct {
		Arc    string   `json:"arc"`
		Except []string `json:"except"`
	}
}

// readColumns reads the workspace's tickets and its focus in the caller's
// read transaction and counts them by state as a column's WIP limit
// counts them (columnCounts).
func readColumns(ctx context.Context, q queryer, ws int64, arcType, designType string) (map[string]int, error) {
	var f focusBody
	var body string
	switch err := q.QueryRowContext(ctx, "SELECT body FROM focus WHERE workspace_id = ?", ws).Scan(&body); err {
	case nil:
		if err := json.Unmarshal([]byte(body), &f); err != nil {
			return nil, fmt.Errorf("the focus: %w", err)
		}
	case sql.ErrNoRows:
	default:
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, w.key || '-' || t.number, t.type, t.state, COALESCE(t.parent_id, '') FROM ticket t
		JOIN workspace w ON w.id = t.workspace_id WHERE t.workspace_id = ?`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tickets []wipRow
	for rows.Next() {
		var r wipRow
		if err := rows.Scan(&r.id, &r.key, &r.typ, &r.state, &r.parent); err != nil {
			return nil, err
		}
		tickets = append(tickets, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return columnCounts(tickets, f, arcType, designType), nil
}

// columnCounts counts tickets by state as a column's WIP limit counts them
// (internal/ticket's facts): no document (R327), and no ticket a pause
// holds (R245; arcs plan, section 0). A ticket's work is its nearest
// arc's, the first arc up its parents (an arc's, its own), walked on up to
// the first arc the focus lists in Now, Next or Paused, or as a pause's
// exception; a pause holds the ticket when that arc is a paused one, so a
// smaller arc a pause excepts runs, and so do the tickets inside it.
func columnCounts(tickets []wipRow, f focusBody, arcType, designType string) map[string]int {
	byID := map[string]wipRow{}
	byKey := map[string]wipRow{}
	for _, r := range tickets {
		byID[r.id], byKey[r.key] = r, r
	}
	listed, paused := map[string]bool{}, map[string]bool{}
	for _, p := range append(f.Now, f.Next...) {
		listed[p.Arc] = true
	}
	for _, p := range f.Paused {
		listed[p.Arc], paused[p.Arc] = true, true
		for _, a := range p.Except {
			listed[a] = true
		}
	}
	// above is the first arc up from the ticket with id parent, itself
	// included; walks stop after len(tickets) steps.
	above := func(parent string) string {
		for range tickets {
			r, ok := byID[parent]
			if !ok {
				return ""
			}
			if r.typ == arcType {
				return r.key
			}
			parent = r.parent
		}
		return ""
	}
	held := func(r wipRow) bool {
		arc := above(r.parent)
		if r.typ == arcType {
			arc = r.key
		}
		for range tickets {
			if arc == "" || listed[arc] {
				break
			}
			arc = above(byKey[arc].parent)
		}
		return paused[arc]
	}
	out := map[string]int{}
	for _, r := range tickets {
		if r.typ != designType && !held(r) {
			out[r.state]++
		}
	}
	return out
}

// sameFacts reports whether nothing a prediction reads changed between two
// readings.
func sameFacts(a, b facts) bool {
	a.head, b.head = 0, 0
	return reflect.DeepEqual(a, b)
}

// logged is one event another writer recorded between a reading and a
// write: what explains an answer the reading did not call for.
type logged struct {
	typ, object string
	tickets     []string
	payload     map[string]any
}

// names reports whether the event names the ticket.
func (e logged) names(ticketID string) bool {
	for _, id := range e.tickets {
		if id == ticketID {
			return true
		}
	}
	return false
}

// eventsBetween reads a workspace's events after seq from and before seq
// to: what other writers recorded between a reading and a write.
func (s *soak) eventsBetween(ws string, from, to int64) []logged {
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), `SELECT type, object_id, ticket_ids, payload FROM event
		WHERE workspace_id = ? AND seq > ? AND seq < ? ORDER BY seq`, s.ws[ws], from, to)
	if err != nil {
		s.bad("reading %s's events %d to %d: %v", ws, from, to, err)
		return nil
	}
	defer rows.Close()
	var out []logged
	for rows.Next() {
		var e logged
		var tickets, payload string
		if err := rows.Scan(&e.typ, &e.object, &tickets, &payload); err != nil {
			s.bad("reading %s's events: %v", ws, err)
			return nil
		}
		_ = json.Unmarshal([]byte(tickets), &e.tickets)
		_ = json.Unmarshal([]byte(payload), &e.payload)
		out = append(out, e)
	}
	return out
}
