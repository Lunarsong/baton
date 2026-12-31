package needs

import (
	"context"
	"fmt"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

var guardMarkerForward = guard.Declare("read_marker_forward",
	"read_marker.set moves a marker back as readily as forward, so an old tab undoes what a newer one acknowledged")

var guardMarkerAgain = guard.Declare("read_marker_again",
	"a look at a project with nothing new in the workspace leaves the time of the look before it, so its page says that the person last looked then (BAT-82)")

// The read marker scopes (appendix C3, E2; R83e).
const (
	scopeWorkspace = "workspace"
	scopeTicket    = "ticket"
	scopeFYI       = "fyi"
	scopeCheck     = "check"
	scopeNotify    = "notify"
	// scopeQuestion accepts the answer to one of the caller's questions
	// (R241): its object is the question, and it moves to the time the
	// question was answered, so an answer after a reopen counts again. Its
	// asker's reopen of an answered question moves it too, in
	// entry.set_state, to when the answer it lets go was written (R306).
	scopeQuestion = "question"
)

// marker is where read_marker.set moves one of the caller's markers to.
type marker struct {
	ws             int64
	scope, object  string
	seq, at        int64
	id             string
	byTime         bool
	wsKey, ticketK string
}

// setMarker is read_marker.set: it moves one of the caller's read markers
// forward, never back (E2): bookkeeping written outside a command, which
// records no event. Check's marker is the last acknowledged row's time and
// id, so it never moves past a row not shown (P-15); moved for a person,
// it marks each Check line it passes (R403). So is the notify
// marker with no workspace, the bell's sign-in rows'; every other marker
// is a sequence number of its workspace, at most its head.
func setMarker(ctx context.Context, c *core.ReadCmd, in *api.ReadMarkerSetIn) (*api.ReadMarkerSetOut, error) {
	b := in.Body
	m := marker{scope: b.Scope}
	var lines []marker
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		if b.Group != "" && b.Scope != scopeCheck {
			return problem.Validation("group", fmt.Sprintf("A %s marker names no group: a group is one of Check's lines.", b.Scope))
		}
		switch b.Scope {
		case scopeCheck:
			if b.Workspace != "" || b.Ticket != "" {
				return problem.Validation("workspace", "Check's marker spans every workspace: send at and id, with no workspace or ticket.")
			}
			if b.ID == "" || b.At <= 0 {
				return problem.Validation("id", "Check's marker moves to the last acknowledged row: send its at and id.")
			}
			// With group, the group's own marker (R403): its line's at and
			// id, which leaves Check's cursor and the other lines. A marker
			// is the caller's own bookkeeping, so a group nobody has finds
			// no row and hides none.
			m.at, m.id, m.byTime, m.object = b.At, b.ID, true, b.Group
			// Check's cursor, Acknowledge these n: it passes a person's line
			// by the line's newest ticket, and marks each line it passes as
			// the line's own Acknowledge does, so a ticket joining the line
			// later comes back alone (R403, P-15).
			if b.Group != "" || c.Actor.Kind != core.KindHuman || guardCheckCursorMarks.Off() {
				return nil
			}
			spaces, err := scopeOf(ctx, q, c.Actor)
			if err != nil {
				return err
			}
			// Check's lines alone: FYI's rows, and so Answer's questions, go unused.
			days := checkSince(c.Now)
			rows, _, _, err := checkRows(ctx, q, c, spaces, false, false, nil, days, actsOnce(c.Actor, spaces, days))
			if err != nil {
				return err
			}
			for g, end := range lineEnds(rows, spaceIDs(spaces)) {
				if !afterCheck(end, api.CheckCursor{At: b.At, ID: b.ID}) {
					lines = append(lines, marker{scope: scopeCheck, object: g, at: end.At, id: end.ID, byTime: true})
				}
			}
			return nil
		case scopeNotify:
			if b.Entry != "" {
				return problem.Validation("entry", fmt.Sprintf("A %s marker names no entry.", b.Scope))
			}
			// With no workspace, the marker of the bell's sign-in rows,
			// which belong to the account, not a workspace: by time and
			// id, as Check's.
			if b.Workspace == "" {
				if b.Ticket != "" || b.ID == "" || b.At <= 0 {
					return problem.Validation("id", "A notify marker with no workspace moves to the last sign-in notification read: send its at and id, with no ticket.")
				}
				m.at, m.id, m.byTime = b.At, b.ID, true
				return nil
			}
		case scopeQuestion:
			if b.Entry == "" || b.At <= 0 || b.Ticket != "" || b.Seq != 0 || b.ID != "" {
				return problem.Validation("entry", "A question marker accepts an answer: send workspace, entry and the row's answered_at as at.")
			}
		case scopeWorkspace, scopeTicket, scopeFYI:
			if b.Entry != "" {
				return problem.Validation("entry", fmt.Sprintf("A %s marker names no entry.", b.Scope))
			}
		default:
			return problem.Validation("scope", "scope is workspace, ticket, fyi, check, notify or question.")
		}
		if b.Workspace == "" {
			return problem.Validation("workspace", fmt.Sprintf("A %s marker names its workspace.", b.Scope))
		}
		spaces, err := scopeOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		var head int64 = -1
		for _, s := range spaces {
			if s.key == b.Workspace {
				m.ws, head = s.id, s.head
			}
		}
		if head < 0 {
			return problem.NotFound("Workspace " + b.Workspace)
		}
		if b.Seq > head {
			return problem.Validation("seq", fmt.Sprintf("seq is %d, beyond %s's latest sequence number, %d.", b.Seq, b.Workspace, head))
		}
		m.seq = b.Seq
		switch {
		case b.Scope == scopeQuestion:
			// The caller's own question, of this workspace: a marker is its
			// own bookkeeping, so this is all it checks.
			m.at, m.id, m.byTime, m.object = b.At, b.Entry, true, b.Entry
			var n int
			err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND id = ? AND type = ? AND author_id = ?",
				m.ws, b.Entry, api.EntryQuestion, c.Actor.ID).Scan(&n)
			if err == nil && n == 0 {
				return problem.NotFound("Question " + b.Entry + " of yours")
			}
			return err
		case b.Scope == scopeTicket && b.Ticket == "":
			return problem.Validation("ticket", "A ticket marker names its ticket.")
		case b.Scope == scopeTicket:
			ws, n, _ := core.SplitTicketKey(b.Ticket)
			if ws != b.Workspace {
				// A key naming another workspace is not found there, as an
				// unknown key is (R251).
				return problem.NotFound("Ticket " + b.Ticket)
			}
			err := q.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", m.ws, n).Scan(&m.object)
			if store.IsNoRows(err) {
				return problem.NotFound("Ticket " + b.Ticket)
			}
			return err
		case b.Ticket != "":
			return problem.Validation("ticket", fmt.Sprintf("A %s marker names no ticket.", b.Scope))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := &api.ReadMarkerSetOut{Scope: b.Scope}
	st := c.Engine().Store()
	move := func(ctx context.Context, tx *store.Tx, m marker, out *api.ReadMarkerSetOut) error {
		var prevSeq, prevAt int64
		var prevID string
		found := true
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(seq, 0), COALESCE(check_at, 0), COALESCE(check_id, '') FROM read_marker
			WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ?`, c.Actor.ID, m.ws, m.scope, m.object).Scan(&prevSeq, &prevAt, &prevID)
		if store.IsNoRows(err) {
			found = false
		} else if err != nil {
			return err
		}
		forward := !found || (m.byTime && (m.at > prevAt || m.at == prevAt && m.id > prevID)) || (!m.byTime && m.seq > prevSeq)
		if !forward && !guardMarkerForward.Off() {
			out.Seq, out.At, out.ID = prevSeq, prevAt, prevID
			if m.scope != scopeTicket || m.seq != prevSeq || guardMarkerAgain.Off() {
				return nil
			}
			// A look with nothing new since the last one is a look too:
			// since_seen says when it was.
			_, err := tx.ExecContext(ctx, `UPDATE read_marker SET updated_at = ?
				WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ?`, c.Now, c.Actor.ID, m.ws, m.scope, m.object)
			return err
		}
		out.Moved = true
		var seq, prev, at, id any
		if m.byTime {
			at, id = m.at, m.id
			out.At, out.ID = m.at, m.id
		} else {
			seq = m.seq
			out.Seq = m.seq
			if found {
				prev = prevSeq
				out.PreviousSeq = prevSeq
			}
		}
		if !found {
			_, err := tx.ExecContext(ctx, `INSERT INTO read_marker (actor_id, workspace_id, scope, object, seq, previous_seq, check_at, check_id,
				updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.Actor.ID, m.ws, m.scope, m.object, seq, prev, at, id, c.Now)
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE read_marker SET seq = ?, previous_seq = ?, check_at = ?, check_id = ?, updated_at = ?
			WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ?`, seq, prev, at, id, c.Now, c.Actor.ID, m.ws, m.scope, m.object)
		return err
	}
	err = bookkeep(ctx, st, func(ctx context.Context, tx *store.Tx) error {
		if err := move(ctx, tx, m, out); err != nil {
			return err
		}
		for _, l := range lines {
			if err := move(ctx, tx, l, &api.ReadMarkerSetOut{}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// bookkeep runs fn in a short write transaction outside a command, on the
// writer pool, as the touch tables are written (appendix E2): detached
// from the caller, at the writer within 5 s and done within 5 more.
func bookkeep(ctx context.Context, st *store.Store, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx = context.WithoutCancel(ctx)
	release, _, err := st.AcquireWriterWithin(ctx, 5*time.Second)
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
