package claim

import (
	"slices"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

var guardHolderCheck = guard.Declare("holder_check",
	"a renewal extends the ticket's active claim whichever session holds it (I6)")

var guardResumeSeen = guard.Declare("takeover_resume_seen",
	"a resume: true takeover is flagged forced when the session it replaced renews again")

// QuietMaxMs is how far ahead a renewal's quiet_until may be: 8 hours.
const QuietMaxMs = 8 * 3600 * 1000

// renewItem is one ticket a renewal names, as Load resolved it.
type renewItem struct {
	key, ticketID string
	ws            int64
}

// renewTarget is the tickets a renewal names, in the order named, without
// repeats.
type renewTarget struct{ items []renewItem }

// renewedPayload is claim.renewed's payload: a renewal with progress.
type renewedPayload struct {
	Claim      string           `json:"claim"`
	Ticket     string           `json:"ticket"`
	Note       string           `json:"note,omitempty"`
	Work       *api.WorkPointer `json:"work,omitempty"`
	QuietUntil int64            `json:"quiet_until,omitempty"`
}

// renewHandler is claim.renew, the heartbeat (design 4.1, A4): only the
// holder's session renews (I6), and only before its lease ran out (I7). A
// plain renewal moves expires_at and records nothing; one with progress
// records it on the claim, raises its version and writes claim.renewed.
// Each ticket the session cannot renew is reported, never the whole call
// refused.
func renewHandler() core.Write[api.ClaimRenewIn, renewTarget, api.ClaimRenewOut] {
	return core.Write[api.ClaimRenewIn, renewTarget, api.ClaimRenewOut]{
		Load: func(c *core.Cmd, in *api.ClaimRenewIn) (*renewTarget, error) {
			c.SetTarget("session", c.Actor.SessionID)
			t := &renewTarget{}
			var wss []int64
			for _, key := range in.Body.Tickets {
				if slices.ContainsFunc(t.items, func(it renewItem) bool { return it.key == key }) {
					continue
				}
				it := renewItem{key: key}
				prefix, number, ok := core.SplitTicketKey(key)
				if ok {
					err := c.Q.QueryRowContext(c.Ctx, `SELECT t.workspace_id, t.id FROM ticket t JOIN workspace w ON w.id = t.workspace_id
						WHERE w.key = ? AND t.number = ?`, prefix, number).Scan(&it.ws, &it.ticketID)
					if err != nil && !store.IsNoRows(err) {
						return nil, err
					}
				}
				if it.ws != 0 && !slices.Contains(wss, it.ws) {
					wss = append(wss, it.ws)
				}
				t.items = append(t.items, it)
			}
			slices.Sort(wss)
			if len(wss) > 0 {
				if err := c.LockWorkspaces(wss); err != nil {
					return nil, err
				}
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.ClaimRenewIn, t *renewTarget, v *core.Violations) {
			if p := in.Body.Progress; p != nil && p.QuietUntil != 0 && (p.QuietUntil <= c.Now || p.QuietUntil > c.Now+QuietMaxMs) {
				v.Add(problem.Validation("progress.quiet_until", "quiet_until is a time within the next 8 hours."))
			}
		},
		Apply: func(c *core.Cmd, in *api.ClaimRenewIn, t *renewTarget) (*api.ClaimRenewOut, error) {
			out := &api.ClaimRenewOut{Renewed: []string{}}
			p := in.Body.Progress
			if p != nil && p.Note == "" && p.Work == nil && p.QuietUntil == 0 {
				p = nil
			}
			var work any
			if p != nil && p.Work != nil {
				b, err := canon.Marshal(p.Work)
				if err != nil {
					return nil, err
				}
				work = string(b)
			}
			for _, it := range t.items {
				r, code, err := renewOne(c, it, p, work)
				if err != nil {
					return nil, err
				}
				if code != "" {
					out.Failed = append(out.Failed, api.ClaimFailure{Key: it.key, Code: code})
					continue
				}
				out.Renewed = append(out.Renewed, it.key)
				if out.ExpiresAt == 0 || r.ExpiresAt < out.ExpiresAt {
					out.ExpiresAt = r.ExpiresAt
				}
			}
			out.FailedCount = len(out.Failed)
			return out, nil
		},
	}
}

// renewOne renews the caller's claim on one ticket, or says why it cannot:
// not_holder, claim_lost, claim_expired, or idle once its run passed an
// idle limit (A4), which it records on the claim: the claim then renews no
// more and ends when its lease runs out.
func renewOne(c *core.Cmd, it renewItem, p *api.ClaimProgressIn, work any) (*row, string, error) {
	if it.ticketID == "" {
		return nil, problem.CodeNotHolder, nil
	}
	where := `c.workspace_id = ? AND c.ticket_id = ? AND c.state = 'active' AND c.expires_at > ?`
	args := []any{it.ws, it.ticketID, c.Now}
	if !guardHolderCheck.Off() {
		where += ` AND c.session_id = ?`
		args = append(args, c.Actor.SessionID)
	}
	rows, err := rowsWhere(c.Ctx, c.Q, where, args...)
	if err != nil {
		return nil, "", err
	}
	if len(rows) == 0 {
		code, err := diagnose(c, it)
		return nil, code, err
	}
	r := &rows[0]
	active, stop, err := renewalClock(c, it.ws, r, p)
	if err != nil {
		return nil, "", err
	}
	if stop != "" {
		if !r.IdleStop.Valid {
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE claim SET idle_stop = ?, idle_stopped_at = ?, updated_at = ?, updated_by = ?
				WHERE workspace_id = ? AND id = ?`, stop, c.Now, c.Now, c.Actor.ID, it.ws, r.ID); err != nil {
				return nil, "", err
			}
		}
		return nil, problem.CodeIdle, nil
	}
	set := `renewed_at = ?, expires_at = ? + ttl_s * 1000, run_active_at = ?`
	sargs := []any{c.Now, c.Now, active}
	if p != nil {
		set += `, progress_at = ?, progress_note = ?, work = ?, quiet_until = ?, version = version + 1, updated_at = ?, updated_by = ?`
		sargs = append(sargs, c.Now, nullString(p.Note), work, nullInt(p.QuietUntil), c.Now, c.Actor.ID)
		r.Version++
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE claim SET `+set+` WHERE workspace_id = ? AND id = ?`, append(sargs, it.ws, r.ID)...); err != nil {
		return nil, "", err
	}
	r.ExpiresAt = c.Now + r.TTLS*1000
	if p != nil {
		_, err := c.Emit(core.EventIn{Stream: it.ws, Type: EventRenewed, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version,
			TicketIDs: []string{it.ticketID}, Payload: renewedPayload{Claim: r.ID, Ticket: it.key, Note: p.Note, Work: p.Work,
				QuietUntil: p.QuietUntil}})
		if err != nil {
			return nil, "", err
		}
	}
	return r, "", nil
}

// diagnose says why a renewal changed no row: the caller's newest claim on
// the ticket decides (its lease ran out, or it was taken over, broken or
// revoked); otherwise the caller is not the holder. A session renewing a
// claim taken over from it is seen again (resumeSeen).
func diagnose(c *core.Cmd, it renewItem) (string, error) {
	mine, err := rowsWhere(c.Ctx, c.Q, `c.workspace_id = ? AND c.ticket_id = ? AND c.session_id = ? ORDER BY c.taken_at DESC, c.id DESC`,
		it.ws, it.ticketID, c.Actor.SessionID)
	if err != nil || len(mine) == 0 {
		return problem.CodeNotHolder, err
	}
	switch mine[0].State {
	case StateActive, StateExpired:
		return problem.CodeClaimExpired, nil
	case StateTakenOver:
		return problem.CodeClaimLost, resumeSeen(c, it.ws, mine[0].ID)
	case StateBroken, StateRevoked:
		return problem.CodeClaimLost, nil
	}
	return problem.CodeNotHolder, nil
}

// resumeSeen flags as forced the resume: true takeover that replaced claim
// id, now that the session it replaced is seen again (API reference,
// takeover): a rollover done as A3 describes sends nothing under the old
// session but its session.end, so it is never flagged. The renewal stands
// as the write the old session sends; the other writes under its token
// are checked where a write requires the claim (Require).
func resumeSeen(c *core.Cmd, ws int64, id string) error {
	if guardResumeSeen.Off() {
		return nil
	}
	_, err := c.Q.ExecContext(c.Ctx, `UPDATE claim SET forced = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND replaces = ? AND resumed = ? AND forced = ?`, true, c.Now, c.Actor.ID, ws, id, true, false)
	return err
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}
