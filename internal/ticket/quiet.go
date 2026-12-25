package ticket

import (
	"context"
	"database/sql"

	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// A ticket goes quiet when its last claim ran out, or ended with its
// session, and nobody has taken it, handed it off or put it to a person
// since (BAT-D121). It stays where it is for the workspace's quiet hours;
// then a lapse's goes back to ready (claim.reap), and one that stays is
// stranded (BAT-238).

var guardQuietSigns = guard.Declare("quiet_signs",
	"a quiet ticket's hours run from its claim's end, though its last holder wrote on it or its wait closed since")

// Quiet is a ticket nobody has held since its last claim died.
type Quiet struct {
	WS                               int64
	Ticket, Type, State              string
	Number, TicketVersion, EnteredAt int64
	Claim, Session, Actor            string
	Human                            bool
	// Lapsed says that its claim ran out; else it ended with its session.
	Lapsed bool
	// Since is when it went quiet: the last of its claim's end, its last
	// holder's own writes on it (an entry, an item), the close of its last
	// wait and its entry into its state. A read is no sign of an agent.
	Since int64
}

// Due is when q's wait ends in a workspace with config cfg.
func (q *Quiet) Due(cfg *workflow.Config) int64 { return q.Since + cfg.QuietMs() }

// quietSQL reads the quiet tickets where more, a condition on their last
// claim c and ticket t, holds. A claim still active counts once it is
// dead, which the reaper records so.
func quietSQL(more string) string {
	return `SELECT c.workspace_id, t.id, t.type, t.state, t.number, t.version, t.state_entered_at, c.id, c.session_id, c.actor_id, c.human, c.state,
		c.expires_at, COALESCE(c.ended_at, 0), COALESCE(s.ended_at, 0), s.expires_at,
		COALESCE((SELECT MAX(n.created_at) FROM entry n WHERE n.workspace_id = c.workspace_id AND n.ticket_id = c.ticket_id AND n.author_id = c.actor_id), 0),
		COALESCE((SELECT MAX(i.updated_at) FROM item i WHERE i.workspace_id = c.workspace_id AND i.ticket_id = c.ticket_id AND i.updated_by = c.actor_id), 0),
		COALESCE((SELECT MAX(w.closed_at) FROM wait w WHERE w.workspace_id = c.workspace_id AND w.ticket_id = c.ticket_id), 0)
		FROM claim c CROSS JOIN ticket t JOIN session s ON s.id = c.session_id
		WHERE t.workspace_id = c.workspace_id AND t.id = c.ticket_id AND c.state IN ('active', 'expired', 'revoked')
		AND NOT EXISTS (SELECT 1 FROM claim n WHERE n.workspace_id = c.workspace_id AND n.ticket_id = c.ticket_id
			AND (n.taken_at > c.taken_at OR n.taken_at = c.taken_at AND n.id > c.id))
		AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = c.workspace_id AND w.ticket_id = c.ticket_id AND w.state = 'open'
			AND w.kind IN ('decision', 'question', 'approval'))
		AND NOT EXISTS (SELECT 1 FROM entry h WHERE h.workspace_id = c.workspace_id AND h.ticket_id = c.ticket_id AND h.type = 'handoff'
			AND h.created_at >= c.taken_at)
		AND ` + more
}

// scanQuiet reads one row of quietSQL at now, nil for a live claim's.
func scanQuiet(rows *sql.Rows, now int64) (*Quiet, error) {
	var q Quiet
	var state string
	var expires, ended, sessionEnded, sessionExpires, wrote, ticked, closed int64
	if err := rows.Scan(&q.WS, &q.Ticket, &q.Type, &q.State, &q.Number, &q.TicketVersion, &q.EnteredAt, &q.Claim, &q.Session, &q.Actor, &q.Human, &state,
		&expires, &ended, &sessionEnded, &sessionExpires, &wrote, &ticked, &closed); err != nil {
		return nil, err
	}
	q.Lapsed = state == "expired"
	if state == "active" {
		// Dead and not reaped yet: it ends as claim.reap will record it.
		if sessionEnded > 0 {
			sessionExpires = min(sessionExpires, sessionEnded)
		}
		ended = min(expires, sessionExpires)
		q.Lapsed = expires <= sessionExpires
		if ended > now {
			return nil, nil
		}
	}
	q.Since = ended
	if !guardQuietSigns.Off() {
		q.Since = max(ended, wrote, ticked, closed, q.EnteredAt)
	}
	return &q, nil
}

// QuietOf reads which of workspace ws's tickets ids are quiet at now, by
// ticket id, whatever their state and however long ago: the caller says
// whether the state is an active one and compares Due.
func QuietOf(ctx context.Context, q store.Queryer, ws int64, ids []string, now int64) (map[string]*Quiet, error) {
	out := map[string]*Quiet{}
	err := store.EachIn(ctx, q, quietSQL(`c.workspace_id = ? AND c.ticket_id IN (?...)`), []any{ws}, ids, func(rows *sql.Rows) error {
		x, err := scanQuiet(rows, now)
		if x != nil {
			out[x.Ticket] = x
		}
		return err
	})
	return out, err
}

// QuietEnds says, of workspace ws's tickets ids, when each quiet one's
// hours end, past or to come, by ticket id: until then nobody is told that
// its agent has not picked it up (pickup).
func QuietEnds(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ids []string, now int64) (map[string]int64, error) {
	quiet, err := QuietOf(ctx, q, ws, ids, now)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for id, x := range quiet {
		if categoryOf(cfg.ForType(x.Type), x.State) == workflow.CategoryActive {
			out[id] = x.Due(cfg)
		}
	}
	return out, nil
}

// quietWindow is how far back a lapse is read for its ticket's move back:
// well past the longest wait, 168 hours.
const quietWindow = 30 * 24 * 3600 * 1000

// Lapsed reads the tickets of every workspace whose last claim ran out in
// the last 30 days and that have not moved since, for the reaper: one
// statement, by claim_state_expiry.
func Lapsed(ctx context.Context, q store.Queryer, now int64) ([]*Quiet, error) {
	rows, err := q.QueryContext(ctx, quietSQL(`c.state = 'expired' AND c.expires_at > ? AND c.expires_at <= ? AND t.state_entered_at <= c.ended_at
		ORDER BY c.workspace_id, t.number`), now-quietWindow, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Quiet
	for rows.Next() {
		x, err := scanQuiet(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
