package claim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardExpireOnce = guard.Declare("expire_once",
		"a dead claim's end does not require the claim still active, so a second command that read it records its end again (I7)")
	guardRevokeDeadSession = guard.Declare("revoke_dead_session",
		"the reaper looks only for leases that ran out, so an ended session's claim stays active until its lease does (I7)")
	guardCloseEndsClaim = guard.Declare("close_ends_claim",
		"a ticket moved into done or closed keeps its live claim (I17)")
	guardMoveEndsClaim = guard.Declare("move_ends_claim",
		"a person's move of a held ticket out of the active states keeps its holder's claim, and records nothing to tell the holder")
	guardRestartExtend = guard.Declare("restart_extend",
		"server.restarted extends no claim, so a stop longer than a lease expires every claim live at the stop (A4)")
)

const (
	// ReapEvery is the reaper's tick (A4).
	ReapEvery = 15 * time.Second
	// JobReap is the reaper job's name, as apitest's RunJob takes it.
	JobReap = "claim.reap"
)

// Jobs is the claim-hooks module's reaper, every 15 s.
func Jobs(d deps.Deps) []deps.Job {
	return []deps.Job{{Name: JobReap, Every: ReapEvery, Run: func(ctx context.Context) error {
		return Reap(ctx, d.Core, d.Store, d.Clock.NowMs())
	}}}
}

// due is a claim the reaper found dead, read outside the lock.
type due struct{ key, claim string }

// dueClaims reads the active claims dead at now in every workspace: the
// lease ran out, or the session ended or expired.
func dueClaims(ctx context.Context, q store.Queryer, now int64) ([]due, error) {
	dead, args := `c.expires_at <= ? OR s.ended_at IS NOT NULL OR s.expires_at <= ?`, []any{now, now}
	if guardRevokeDeadSession.Off() {
		dead, args = `c.expires_at <= ?`, []any{now}
	}
	rs, err := q.QueryContext(ctx, `SELECT w.key, t.number, c.id FROM claim c JOIN session s ON s.id = c.session_id
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id JOIN workspace w ON w.id = c.workspace_id
		WHERE c.state = 'active' AND (`+dead+`) ORDER BY c.workspace_id, t.number, c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []due
	for rs.Next() {
		var d due
		var ws string
		var n int64
		if err := rs.Scan(&ws, &n, &d.claim); err != nil {
			return nil, err
		}
		d.key = fmt.Sprintf("%s-%d", ws, n)
		out = append(out, d)
	}
	return out, rs.Err()
}

// overdue reads the lapsed claims whose tickets' quiet hours are over at
// now, in every workspace: one statement, and one for each workspace with
// such a ticket, its config. One whose move back came to nothing is left
// for returnRetry.
func overdue(ctx context.Context, q store.Queryer, now int64) ([]due, error) {
	if guardLapseReturns.Off() {
		return nil, nil
	}
	lapsed, err := ticket.Lapsed(ctx, q, now)
	if err != nil {
		return nil, err
	}
	type space struct {
		key string
		cfg workflow.Config
	}
	spaces := map[int64]*space{}
	var out []due
	for _, x := range lapsed {
		if at, ok := returnTried.Load(x.Claim); ok && now < at.(int64)+returnRetry.Milliseconds() {
			continue
		}
		s := spaces[x.WS]
		if s == nil {
			s = &space{}
			var raw string
			if err := q.QueryRowContext(ctx, `SELECT key, config FROM workspace WHERE id = ?`, x.WS).Scan(&s.key, &raw); err != nil {
				return nil, err
			}
			if err := json.Unmarshal([]byte(raw), &s.cfg); err != nil {
				return nil, fmt.Errorf("workspace %s: config: %w", s.key, err)
			}
			spaces[x.WS] = s
		}
		if st, ok := s.cfg.ForType(x.Type).StateByName(x.State); !ok || st.Category != workflow.CategoryActive || now < x.Due(&s.cfg) {
			continue
		}
		out = append(out, due{key: fmt.Sprintf("%s-%d", s.key, x.Number), claim: x.Claim})
	}
	return out, nil
}

// returnRetry is how long the reaper leaves a ticket whose move back came
// to nothing (no edge back, or its rules refuse it) before it tries again,
// but for a passing error, which it tries again at its next tick;
// returnTried is when it last did, by claim, in this process alone.
const returnRetry = time.Hour

var returnTried sync.Map

// Reap runs one tick of the reaper: one claim.reap per dead active claim,
// then one per lapsed claim whose ticket's quiet hours are over, each
// re-judged under its workspace's lock.
func Reap(ctx context.Context, e *core.Engine, st *store.Store, now int64) error {
	list, err := dueClaims(ctx, st.R, now)
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range list {
		if _, err := e.ExecuteAs(ctx, "claim.reap", core.System(""), &api.ClaimReapIn{Key: d.key, Claim: d.claim}); err != nil {
			errs = append(errs, fmt.Errorf("reaping %s's claim %s: %w", d.key, d.claim, err))
		}
	}
	over, err := overdue(ctx, st.R, now)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, d := range over {
		rep, err := e.ExecuteAs(ctx, "claim.reap", core.System(""), &api.ClaimReapIn{Key: d.key, Claim: d.claim})
		if err != nil {
			errs = append(errs, fmt.Errorf("moving %s back after claim %s: %w", d.key, d.claim, err))
		}
		moved := false
		if err == nil {
			o, ok := rep.Value.(*api.ClaimReapOut)
			moved = ok && o.MovedTo != ""
		}
		if !moved && !passing(err) {
			returnTried.Store(d.claim, now)
		}
	}
	return errors.Join(errs...)
}

// passing says that err may be gone at the next tick, as a busy database's.
func passing(err error) bool {
	p := problem.As(err)
	return p != nil && p.Retryable
}

// reapTarget is the claim the reaper named, read again under the lock, in
// whatever state it is now; nil when the ticket has no such claim.
type reapTarget struct {
	ref *ticket.Ref
	r   *row
}

// reapHandler is claim.reap: a claim still dead under the lock is ended
// once; one renewed since, or ended by another command, is left alone. A
// lapse's ticket goes back to ready with it when the workspace's quiet
// hours are 0; else a later claim.reap of the same claim, once they are
// over, moves it (returnQuiet).
func reapHandler() core.Write[api.ClaimReapIn, reapTarget, api.ClaimReapOut] {
	return core.Write[api.ClaimReapIn, reapTarget, api.ClaimReapOut]{
		Load: func(c *core.Cmd, in *api.ClaimReapIn) (*reapTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, ref.ID, ref.Key)
			rows, err := rowsWhere(c.Ctx, c.Q, `c.workspace_id = ? AND c.ticket_id = ? AND c.id = ?`, c.WS, ref.ID, in.Claim)
			if err != nil {
				return nil, err
			}
			t := &reapTarget{ref: ref}
			if len(rows) == 1 {
				t.r = &rows[0]
			}
			return t, nil
		},
		Apply: func(c *core.Cmd, in *api.ClaimReapIn, t *reapTarget) (*api.ClaimReapOut, error) {
			out := &api.ClaimReapOut{}
			if t.r == nil || t.r.live(c.Now) {
				return out, nil
			}
			cfg, err := config(c, c.WS)
			if err != nil {
				return nil, err
			}
			if t.r.State == StateExpired {
				out.MovedTo, err = returnQuiet(c, cfg, t.ref, t.r)
				return out, err
			}
			// A lapse, not a session's end, is a release: the ticket goes
			// back to ready before the claim's end names where it went, or
			// waits quiet, and the end names where it goes and when.
			var l lapse
			if state, at := deathOf(t.r, c.Now); state == StateExpired && t.r.State == StateActive {
				due := ticket.LapseDue(cfg, at)
				if cfg.QuietMs() == 0 {
					// An answer just before the end leaves its agent time to
					// come back for it (Quiet.Due).
					quiet, err := ticket.QuietOf(c.Ctx, c.Q, c.WS, []string{t.ref.ID}, c.Now)
					if err != nil {
						return nil, err
					}
					if q := quiet[t.ref.ID]; q != nil {
						due = q.Due(cfg)
					}
				}
				if cfg.QuietMs() == 0 && c.Now >= due || guardLapseWaitsHours.Off() {
					l.movedTo, err = lapseBack(c, cfg, t.ref, t.r, "")
				} else if l.returnsTo, err = lapseTo(c, cfg, t.ref, t.r); l.returnsTo != "" {
					l.returnsAt = due
				}
				if err != nil {
					return nil, err
				}
			}
			out.MovedTo = l.movedTo
			ended, err := endDeadTo(c, c.WS, t.ref.Key, t.r, "", l)
			out.Ended = ended
			return out, err
		},
	}
}

// deathOf says how a dead claim ended (A4): expired at its expires_at when
// its lease ran out no later than its session closed, else revoked when
// its session ended or expired.
func deathOf(r *row, now int64) (state string, at int64) {
	closed := r.SessionExpires
	if r.SessionEnded.Valid && r.SessionEnded.Int64 < closed {
		closed = r.SessionEnded.Int64
	}
	if closed > now || r.ExpiresAt <= closed {
		return StateExpired, r.ExpiresAt
	}
	return StateRevoked, closed
}

// endDead ends a claim of the command's ticket found dead.
func endDead(c *core.Cmd, ref *ticket.Ref, r *row) error {
	_, err := endDeadIn(c, c.WS, ref.Key, r, "")
	return err
}

// endDeadIn ends r, found dead, in workspace ws: expired at its expiry, or
// revoked for why ("session_ended" when empty). The update is conditional
// on the claim still active, so only the command that changed the row
// records the end (I7). It says which state it ended the claim in, or "".
func endDeadIn(c *core.Cmd, ws int64, key string, r *row, why string) (string, error) {
	return endDeadTo(c, ws, key, r, why, lapse{})
}

// lapse is where a lapsed claim's ticket went: the ready state it moved
// back to with the claim's end, or the one it goes back to, and when,
// after its quiet hours.
type lapse struct {
	movedTo, returnsTo string
	returnsAt          int64
}

// endDeadTo is endDeadIn for the reaper, which names in l where a lapse's
// ticket went. An end is addressed to the claim's agent, who holds it no
// longer, so its listener hears of it.
func endDeadTo(c *core.Cmd, ws int64, key string, r *row, why string, l lapse) (string, error) {
	state, at := deathOf(r, c.Now)
	reason, typ := lapsedReason, EventExpired
	if state == StateRevoked {
		reason, typ = why, EventRevoked
		if reason == "" {
			reason = "session_ended"
		}
	}
	active := ` AND state = 'active'`
	if guardExpireOnce.Off() {
		active = ""
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE claim SET state = ?, ended_at = ?, ended_by = ?, end_reason = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ?`+active,
		state, at, c.Actor.ID, reason, c.Now, c.Actor.ID, ws, r.ID)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return "", err
	}
	handoff, err := handoffUnder(c, ws, r)
	if err != nil {
		return "", err
	}
	var audience []string
	if !r.Human {
		audience = []string{core.AudienceActor + r.ActorID}
	}
	_, err = c.Emit(core.EventIn{Stream: ws, Type: typ, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version + 1,
		TicketIDs: []string{r.TicketID}, Payload: endedPayload{Claim: r.ID, Ticket: key, Session: r.SessionID, Actor: r.ActorID,
			DetectedBy: c.Actor.ID, ProgressAt: r.ProgressAt.Int64, Handoff: handoff, MovedTo: l.movedTo, ReturnsTo: l.returnsTo, ReturnsAt: l.returnsAt,
			Quiet: typ == EventExpired && l.movedTo == ""}, Audience: audience})
	return state, err
}

// handoffUnder says whether r's session wrote a hand-off on its ticket
// since it took the claim.
func handoffUnder(c *core.Cmd, ws int64, r *row) (bool, error) {
	var n int
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'handoff'
		AND author_session_id = ? AND created_at >= ?`, ws, r.TicketID, r.SessionID, r.TakenAt).Scan(&n)
	return n > 0, err
}

// EndForSessions ends the active claims of sessions the command just ended
// (A4's Ended sessions): one whose lease had passed is expired at its
// expiry, the rest revoked for why. identity's endSessions calls it after
// lockFor locked, in Load, every workspace the sessions act in; a claim in a
// workspace the command has not locked is left to the reaper, since a claim
// is dead once its session ends.
func EndForSessions(c *core.Cmd, sessions []string, why string) (int, error) {
	if len(sessions) == 0 {
		return 0, nil
	}
	args := make([]any, len(sessions))
	for i, s := range sessions {
		args[i] = s
	}
	rows, err := rowsWhere(c.Ctx, c.Q, `c.state = 'active' AND c.session_id IN (`+strings.Repeat("?, ", len(sessions)-1)+`?)
		ORDER BY c.workspace_id, c.id`, args...)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range rows {
		r := &rows[i]
		if !c.Locked(r.WS) {
			// A workspace the session no longer acts in (a person removed
			// from it): the claim is dead with its session, and the reaper
			// revokes it under that workspace's lock.
			continue
		}
		key, err := ticketKey(c, r.WS, r.TicketID)
		if err != nil {
			return n, err
		}
		ended, err := endDeadIn(c, r.WS, key, r, why)
		if err != nil {
			return n, err
		}
		if ended != "" {
			n++
		}
	}
	return n, nil
}

// ticketKey is a ticket's key.
func ticketKey(c *core.Cmd, ws int64, ticketID string) (string, error) {
	var wsKey string
	var n int64
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT w.key, t.number FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND t.id = ?`, ws, ticketID).Scan(&wsKey, &n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%d", wsKey, n), nil
}

// EndOnClose ends the claim of a ticket entering done or closed (I17): a
// live claim is released (end_reason ticket_closed), a dead one ended as
// it died.
func EndOnClose(c *core.Cmd, t *ticket.Ref) error {
	if guardCloseEndsClaim.Off() {
		return nil
	}
	rows, err := active(c.Ctx, c.Q, t.WS, t.ID)
	if err != nil {
		return err
	}
	for i := range rows {
		r := &rows[i]
		if !r.live(c.Now) {
			if _, err := endDeadIn(c, t.WS, t.Key, r, ""); err != nil {
				return err
			}
			continue
		}
		ok, err := endClaim(c, r, StateReleased, "ticket_closed")
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if _, err := c.Emit(core.EventIn{Stream: t.WS, Type: EventReleased, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version + 1,
			TicketIDs: []string{t.ID}, Payload: releasedPayload{Claim: r.ID, Ticket: t.Key, Session: r.SessionID, Closed: true}}); err != nil {
			return err
		}
	}
	return nil
}

// EndOnMove ends, for a person's move of ticket t out of the active states
// into to (not done or closed, which EndOnClose ends), the live claim
// another actor holds (ticket-3.html: the holder is told, and its claim
// ends). It is released with end reason moved, and its claim.released
// names the holder's session and to, so the holder's notices can say who
// moved it where. The mover's own claim is kept, as an agent's is on its
// own move; a dead claim is left to the reaper.
func EndOnMove(c *core.Cmd, t *ticket.Ref, to string) error {
	if guardMoveEndsClaim.Off() {
		return nil
	}
	rows, err := active(c.Ctx, c.Q, t.WS, t.ID)
	if err != nil {
		return err
	}
	for i := range rows {
		r := &rows[i]
		if !r.live(c.Now) || r.ActorID == c.Actor.ID {
			continue
		}
		ok, err := endClaim(c, r, StateReleased, "moved")
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if _, err := c.Emit(core.EventIn{Stream: t.WS, Type: EventReleased, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version + 1,
			TicketIDs: []string{t.ID}, Payload: releasedPayload{Claim: r.ID, Ticket: t.Key, Session: r.SessionID, MovedTo: to}}); err != nil {
			return err
		}
	}
	return nil
}

// lastEventBefore is when workspace ws's last event before start was
// recorded, sql.ErrNoRows when it has none. It reads back from the newest:
// at has no index, and a start on a busy computer has no time to read the
// workspace's every event.
func lastEventBefore(ctx context.Context, q store.Queryer, ws, start int64) (at int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT at FROM event WHERE workspace_id = ? AND at < ? ORDER BY seq DESC LIMIT 1`, ws, start).Scan(&at)
	return at, err
}

// ExtendAll extends, for server.restarted in the command's workspace, each
// claim live at the last event recorded before start to at least start
// plus a third of its lease, so a client retrying its heartbeats after a
// long stop finds its claim (A4's Restarts). A claim dead before that event
// is left to the reaper. Like a plain renewal it records nothing and keeps
// the claim's version. It says how many it extended.
func ExtendAll(c *core.Cmd, start int64) (int, error) {
	if guardRestartExtend.Off() {
		return 0, nil
	}
	last, err := lastEventBefore(c.Ctx, c.Q, c.WS, start)
	if store.IsNoRows(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	rows, err := rowsWhere(c.Ctx, c.Q, `c.workspace_id = ? AND c.state = 'active' ORDER BY c.id`, c.WS)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range rows {
		r := &rows[i]
		to := start + r.TTLS*1000/3
		if !r.live(last) || r.ExpiresAt >= to {
			continue
		}
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE claim SET expires_at = ? WHERE workspace_id = ? AND id = ? AND state = 'active' AND expires_at < ?`,
			to, c.WS, r.ID, to)
		if err != nil {
			return n, err
		}
		if k, err := res.RowsAffected(); err != nil {
			return n, err
		} else if k == 1 {
			n++
		}
	}
	return n, nil
}
