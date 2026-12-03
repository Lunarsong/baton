package claim

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The states a claim's row takes (appendix E2). Only active is live, and
// only while its lease runs and its session is open (I7).
const (
	StateActive    = "active"
	StateReleased  = "released"
	StateExpired   = "expired"
	StateRevoked   = "revoked"
	StateTakenOver = "taken_over"
	StateBroken    = "broken"

	// IDPrefix is a claim id's prefix.
	IDPrefix = "c"
	// ObjectType is the events' object type.
	ObjectType = "claim"
)

// row is a claim as its row holds it, with its holder's handle and its
// session's end and expiry.
type row struct {
	ID, TicketID, SessionID, ActorID, Handle string
	ConnectionID                             sql.NullString
	Role                                     string
	Human, Forced, Resumed                   bool
	State                                    string
	TTLS, TakenAt, RenewedAt, ExpiresAt      int64
	Version                                  int64
	SessionEnded                             sql.NullInt64
	SessionExpires                           int64
	ProgressAt                               sql.NullInt64
	ProgressNote                             sql.NullString
	WS                                       int64
	// The run (A4): its start, its last activity, the stop at an idle
	// limit, and when the claim ended.
	RunStartedAt, RunActiveAt, IdleStoppedAt, EndedAt sql.NullInt64
	IdleStop                                          sql.NullString
}

// runStart is when the claim's run started: its own taking for a claim
// written before runs were recorded.
func (r *row) runStart() int64 {
	if r.RunStartedAt.Valid {
		return r.RunStartedAt.Int64
	}
	return r.TakenAt
}

// runActive is the run's last activity, never before its start.
func (r *row) runActive() int64 { return max(r.runStart(), r.RunActiveAt.Int64) }

// sessionOpen says whether the claim's session is open at now.
func (r *row) sessionOpen(now int64) bool { return !r.SessionEnded.Valid && now < r.SessionExpires }

// live is I7: active, its lease not run out, and its session open.
func (r *row) live(now int64) bool {
	return r.State == StateActive && now < r.ExpiresAt && r.sessionOpen(now)
}

// holder is the row as the fixed interfaces name it.
func (r *row) holder() *api.Holder {
	return &api.Holder{ClaimID: r.ID, Session: r.SessionID, Actor: r.ActorID, Connection: r.ConnectionID.String,
		Role: r.Role, ExpiresAt: r.ExpiresAt, Human: r.Human}
}

const rowCols = `c.id, c.ticket_id, c.session_id, c.actor_id, a.handle, c.connection_id, c.acting_role, c.human, c.forced, c.resumed,
	c.state, c.ttl_s, c.taken_at, c.renewed_at, c.expires_at, c.version, s.ended_at, s.expires_at, c.progress_at, c.progress_note, c.workspace_id,
	c.run_started_at, c.run_active_at, c.idle_stop, c.idle_stopped_at, c.ended_at`

const rowFrom = ` FROM claim c JOIN actor a ON a.id = c.actor_id JOIN session s ON s.id = c.session_id`

// rowsWhere reads the claims a condition on c names.
func rowsWhere(ctx context.Context, q store.Queryer, where string, args ...any) ([]row, error) {
	rs, err := q.QueryContext(ctx, `SELECT `+rowCols+rowFrom+` WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.ID, &r.TicketID, &r.SessionID, &r.ActorID, &r.Handle, &r.ConnectionID, &r.Role, &r.Human, &r.Forced, &r.Resumed,
			&r.State, &r.TTLS, &r.TakenAt, &r.RenewedAt, &r.ExpiresAt, &r.Version, &r.SessionEnded, &r.SessionExpires, &r.ProgressAt,
			&r.ProgressNote, &r.WS, &r.RunStartedAt, &r.RunActiveAt, &r.IdleStop, &r.IdleStoppedAt, &r.EndedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// active reads a ticket's active claims: at most one while the unique index
// stands, and any of them may be dead.
func active(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]row, error) {
	return rowsWhere(ctx, q, `c.workspace_id = ? AND c.ticket_id = ? AND c.state = 'active' ORDER BY c.taken_at, c.id`, ws, ticketID)
}

// Live reads a ticket's live claim's holder, nil when it has none, inside
// the caller's transaction. A claim whose lease ran out or whose session
// ended is not live, though the reaper may not have ended it yet.
func Live(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*api.Holder, error) {
	now, err := nowOf(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := active(ctx, q, ws, ticketID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].live(now) {
			return rows[i].holder(), nil
		}
	}
	return nil, nil
}

// HolderOf is wait's holder resolver: the live claim's holder of a ticket
// in the command's workspace, at the command's time.
func HolderOf(c *core.Cmd, ticketID string) (*api.Holder, error) {
	rows, err := active(c.Ctx, c.Q, c.WS, ticketID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].live(c.Now) {
			return rows[i].holder(), nil
		}
	}
	return nil, nil
}

// config reads a workspace's workflow config.
func config(c *core.Cmd, ws int64) (*workflow.Config, error) {
	var s string
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT config FROM workspace WHERE id = ?`, ws).Scan(&s); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(s), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}
