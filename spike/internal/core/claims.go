package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"baton/spike/internal/guard"
	"baton/spike/internal/store"
)

// Claim is one claim row with its session's liveness (design 4.1, appendix E2).
type Claim struct {
	ID             string
	WS             int64
	TicketID       string
	SessionID      string
	PrincipalID    string
	MachineID      string
	ActingRole     string
	TTLs           int64
	AcquiredAt     int64
	RenewedAt      int64
	ExpiresAt      int64
	LastProgressAt sql.NullInt64
	ProgressNote   sql.NullString
	Version        int64
	State          string
	EndedBy        sql.NullString
	Replaces       sql.NullString
	SessionEnded   sql.NullInt64
	SessionExpires int64
}

// sessionOpen reports whether the claim's session is open at now.
func (c *Claim) sessionOpen(now int64) bool { return !c.SessionEnded.Valid && now < c.SessionExpires }

// Live is I7: active, unexpired and its session open.
func (c *Claim) Live(now int64) bool {
	return c.State == "active" && now < c.ExpiresAt && c.sessionOpen(now)
}

// missedTwoRenewals: renewals are due every third of the lease (design 4.1).
func (c *Claim) missedTwoRenewals(now int64) bool {
	return now >= c.RenewedAt+2*(c.TTLs*1000/3)
}

func (c *Claim) health(now int64) map[string]any {
	h := map[string]any{
		"last_renewal_s":   (now - c.RenewedAt) / 1000,
		"missed_renewals":  c.missedTwoRenewals(now),
		"session_open":     c.sessionOpen(now),
		"expires_in_s":     (c.ExpiresAt - now) / 1000,
		"idle":             false, // idle limits are slice 3; the spike never flags them
		"last_progress_s":  nil,
		"holder_session":   c.SessionID,
		"holder_principal": c.PrincipalID,
	}
	if c.LastProgressAt.Valid {
		h["last_progress_s"] = (now - c.LastProgressAt.Int64) / 1000
	}
	return h
}

func (c *Claim) view(now int64) ClaimView {
	return ClaimView{ID: c.ID, Version: c.Version, Ticket: c.TicketID, Session: c.SessionID,
		Principal: c.PrincipalID, State: c.State, ExpiresInS: (c.ExpiresAt - now) / 1000}
}

// ClaimView is a claim as replies show it.
type ClaimView struct {
	ID         string `json:"id"`
	Version    int64  `json:"version"`
	Ticket     string `json:"ticket"`
	Session    string `json:"session"`
	Principal  string `json:"principal"`
	State      string `json:"state"`
	ExpiresInS int64  `json:"expires_in_s"`
}

// ClaimResult is the reply to claim.take, claim.takeover, claim.renew and
// claim.release.
type ClaimResult struct {
	Claim     ClaimView  `json:"claim"`
	Previous  *ClaimView `json:"previous,omitempty"`
	EventSeq  int64      `json:"event_seq,omitempty"`
	Unchanged bool       `json:"unchanged,omitempty"` // a re-claim, or a plain renewal: no event
	Replayed  bool       `json:"replayed,omitempty"`  // a takeover or release retried by its session (A4)
}

// eventSeq returns the sequence of the event of type typ on an object.
func (w *wtx) eventSeq(ws int64, objectID, typ string) (int64, error) {
	var seq int64
	err := w.tx.QueryRowContext(w.ctx, "SELECT seq FROM event WHERE workspace_id = ? AND object_id = ? AND type = ? ORDER BY seq LIMIT 1",
		ws, objectID, typ).Scan(&seq)
	return seq, err
}

const claimCols = `c.id, c.workspace_id, c.ticket_id, c.session_id, c.principal_id, c.machine_id, c.acting_role, c.ttl_s,
	c.acquired_at, c.renewed_at, c.expires_at, c.last_progress_at, c.progress_note, c.version, c.state, c.ended_by, c.replaces,
	s.ended_at, s.expires_at`

func scanClaims(rows *sql.Rows) ([]Claim, error) {
	defer rows.Close()
	var out []Claim
	for rows.Next() {
		var c Claim
		if err := rows.Scan(&c.ID, &c.WS, &c.TicketID, &c.SessionID, &c.PrincipalID, &c.MachineID, &c.ActingRole, &c.TTLs,
			&c.AcquiredAt, &c.RenewedAt, &c.ExpiresAt, &c.LastProgressAt, &c.ProgressNote, &c.Version, &c.State,
			&c.EndedBy, &c.Replaces, &c.SessionEnded, &c.SessionExpires); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// claimsWhere reads claims, with their sessions, inside the write transaction.
func (w *wtx) claimsWhere(where string, args ...any) ([]Claim, error) {
	rows, err := w.tx.QueryContext(w.ctx, "SELECT "+claimCols+" FROM claim c JOIN session s ON s.id = c.session_id WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	return scanClaims(rows)
}

// ClaimsWhere reads claims outside any write (tests and the soak's checks).
func (s *Service) ClaimsWhere(ctx context.Context, where string, args ...any) ([]Claim, error) {
	rows, err := s.db.R.QueryContext(ctx, "SELECT "+claimCols+" FROM claim c JOIN session s ON s.id = c.session_id WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	return scanClaims(rows)
}

// ---- Refusals (appendix B) ----

func errClaimHeld(c *Claim, now int64, why string) *Problem {
	return problem(409, "claim_held", fmt.Sprintf("%s is claimed by session %s (%s); %s.", c.TicketID, c.SessionID, c.PrincipalID, why),
		"Pick another ready ticket, or take over only if its holder is unhealthy.",
		map[string]any{"holder_health": c.health(now)})
}

func errClaimChanged(expectedID string, expectedVersion int64, cur *Claim, now int64) *Problem {
	extra := map[string]any{"current": nil}
	detail := fmt.Sprintf("Claim %s is no longer the active claim.", expectedID)
	if cur != nil {
		v := cur.view(now)
		extra["current"] = map[string]any{"id": v.ID, "version": v.Version, "holder": v.Session, "expires_in_s": v.ExpiresInS,
			"progress_note": cur.ProgressNote.String, "last_progress_at": cur.LastProgressAt.Int64}
		if cur.ID == expectedID {
			detail = fmt.Sprintf("Claim %s is at version %d; you sent %d.", cur.ID, cur.Version, expectedVersion)
		}
	}
	return problem(409, "claim_changed", detail, "Re-read the claim; take it over only if its holder is still unhealthy.", extra)
}

func errNotHolder(ticket string, cur *Claim, caller string, now int64) *Problem {
	extra := map[string]any{}
	detail := fmt.Sprintf("%s has no live claim held by %s.", ticket, caller)
	if cur != nil {
		detail = fmt.Sprintf("%s is held by %s, not %s.", ticket, cur.SessionID, caller)
		extra["holder_health"] = cur.health(now)
	}
	return problem(409, "not_holder", detail, "Leave the ticket; take it over only where appendix A4 allows.", extra)
}

func errClaimExpired(c *Claim) *Problem {
	return problem(409, "claim_expired", fmt.Sprintf("Claim %s on %s has expired.", c.ID, c.TicketID),
		"Claim again if the ticket is still unheld.", nil)
}

func errClaimLost(c *Claim) *Problem {
	return problem(409, "claim_lost", fmt.Sprintf("Claim %s on %s ended: %s.", c.ID, c.TicketID, c.State),
		"Read the snapshot before doing anything else.", nil)
}

func errTakeoverNotAllowed(role string) *Problem {
	// Appendix B names no code for a takeover by another principal whose
	// acting role lacks claim.takeover; the spike uses role_not_held.
	return problem(403, "role_not_held", "Acting role '"+role+"' may not take over another principal's claim.",
		"Ask a coordinator, or a session of the holder's principal.",
		map[string]any{"who_can": map[string]any{"roles": []string{"coordinator"}}})
}

// ---- Shared steps ----

// ticketWS resolves a ticket outside the lock and preauthorizes the caller:
// a ticket in a workspace the session has no role in is "not found".
func (s *Service) ticketWS(ctx context.Context, a *Actor, ticketID string) (int64, error) {
	var ws int64
	err := s.db.R.QueryRowContext(ctx, "SELECT workspace_id FROM ticket WHERE id = ?", ticketID).Scan(&ws)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound("ticket " + ticketID)
	}
	if err != nil {
		return 0, err
	}
	if _, ok := a.Roles[ws]; !ok {
		return 0, errNotFound("ticket " + ticketID)
	}
	return ws, nil
}

// ticketOpen re-reads the ticket's state under the lock.
func (w *wtx) ticketOpen(ticketID string) error {
	var state string
	if err := w.tx.QueryRowContext(w.ctx, "SELECT state FROM ticket WHERE id = ?", ticketID).Scan(&state); err != nil {
		return err
	}
	if state == "done" || state == "closed" {
		return errTicketClosed(ticketID)
	}
	return nil
}

func (w *wtx) activeClaims(ws int64, ticketID string) ([]Claim, error) {
	return w.claimsWhere("c.workspace_id = ? AND c.ticket_id = ? AND c.state = 'active' ORDER BY c.acquired_at, c.id", ws, ticketID)
}

const endReturning = ` RETURNING id, workspace_id, ticket_id, session_id, principal_id, machine_id, version, last_progress_at, progress_note`

type endedClaim struct {
	ID, TicketID, SessionID, PrincipalID, MachineID string
	WS, Version                                     int64
	LastProgressAt                                  sql.NullInt64
	ProgressNote                                    sql.NullString
}

func (w *wtx) endOne(query string, args ...any) (*endedClaim, error) {
	var e endedClaim
	err := w.tx.QueryRowContext(w.ctx, query+endReturning, args...).Scan(&e.ID, &e.WS, &e.TicketID, &e.SessionID,
		&e.PrincipalID, &e.MachineID, &e.Version, &e.LastProgressAt, &e.ProgressNote)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// expireOnce is the expire-once conditional update (design 4.1): only the
// caller whose update changed the row records claim.expired. The reaper and
// the claim path both use it.
func (w *wtx) expireOnce(claimID, detectedBy string) (bool, error) {
	var e *endedClaim
	var err error
	if guard.Off("expire_once") {
		e, err = w.endOne(`UPDATE claim SET state = 'expired', ended_at = ?, ended_by = 'system', end_reason = 'lease_expired',
			version = version + 1 WHERE id = ?`, w.now, claimID)
	} else {
		e, err = w.endOne(`UPDATE claim SET state = 'expired', ended_at = ?, ended_by = 'system', end_reason = 'lease_expired',
			version = version + 1 WHERE id = ? AND state = 'active' AND expires_at <= ?`, w.now, claimID, w.now)
	}
	if err != nil || e == nil {
		return false, err
	}
	_, err = w.appendEvent(e.WS, EventIn{Actor: systemActor, Type: "claim.expired", ObjectType: "claim", ObjectID: e.ID,
		VersionAfter: e.Version, TicketIDs: []string{e.TicketID},
		Payload: map[string]any{"claim": e.ID, "ticket": e.TicketID, "holder": map[string]any{"session": e.SessionID,
			"principal": e.PrincipalID, "machine": e.MachineID}, "last_progress_note": e.ProgressNote.String,
			"handoff_exists": false, "detected_by": detectedBy}})
	return err == nil, err
}

// revokeOnce ends an active claim whose session has ended or expired,
// recorded as claim.revoked by the caller that changed the row (appendix A4).
func (w *wtx) revokeOnce(claimID, detectedBy string) (bool, error) {
	active := " AND state = 'active'"
	if guard.Off("revoke_once") {
		active = ""
	}
	e, err := w.endOne(`UPDATE claim SET state = 'revoked', ended_at = ?, ended_by = 'system', end_reason = 'session_ended',
		version = version + 1 WHERE id = ?`+active+`
		AND EXISTS (SELECT 1 FROM session s WHERE s.id = claim.session_id AND (s.ended_at IS NOT NULL OR s.expires_at <= ?))`,
		w.now, claimID, w.now)
	if err != nil || e == nil {
		return false, err
	}
	_, err = w.appendEvent(e.WS, EventIn{Actor: systemActor, Type: "claim.revoked", ObjectType: "claim", ObjectID: e.ID,
		VersionAfter: e.Version, TicketIDs: []string{e.TicketID},
		Payload: map[string]any{"claim": e.ID, "ticket": e.TicketID, "session": e.SessionID, "principal": e.PrincipalID,
			"machine": e.MachineID, "reason": "session_ended", "detected_by": detectedBy}})
	return err == nil, err
}

// endDead ends a dead active claim before a new claim on its ticket.
func (w *wtx) endDead(c *Claim, by string) error {
	var err error
	if !c.sessionOpen(w.now) {
		_, err = w.revokeOnce(c.ID, by)
	} else {
		_, err = w.expireOnce(c.ID, by)
	}
	return err
}

// checkWIP enforces I9: the workspace, role and principal limits, counting
// the live claims as they stand after the command, leaving out the claims it
// ends, plus the one it adds (design 4.2).
func (w *wtx) checkWIP(a *Actor, ws int64, role string, ending map[string]bool) error {
	if guard.Off("wip") {
		return nil
	}
	rows, err := w.tx.QueryContext(w.ctx, `SELECT scope, subject, lim FROM wip_limit WHERE workspace_id = ?
		AND (scope = 'workspace' OR (scope = 'role' AND subject = ?) OR (scope = 'principal' AND subject = ?))
		ORDER BY scope, subject`, ws, role, a.PrincipalID)
	if err != nil {
		return err
	}
	type limit struct {
		scope, subject string
		lim            int64
	}
	var limits []limit
	for rows.Next() {
		var l limit
		if err := rows.Scan(&l.scope, &l.subject, &l.lim); err != nil {
			rows.Close()
			return err
		}
		limits = append(limits, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, l := range limits {
		where := "c.workspace_id = ? AND c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?"
		args := []any{ws, w.now, w.now}
		switch l.scope {
		case "role":
			where += " AND c.acting_role = ?"
			args = append(args, l.subject)
		case "principal":
			where += " AND c.principal_id = ?"
			args = append(args, l.subject)
		}
		live, err := w.claimsWhere(where+" ORDER BY c.id", args...)
		if err != nil {
			return err
		}
		var holders []map[string]any
		for _, c := range live {
			if !ending[c.ID] {
				holders = append(holders, map[string]any{"ticket": c.TicketID, "session": c.SessionID})
			}
		}
		if int64(len(holders))+1 > l.lim {
			scope := l.scope
			if l.subject != "" {
				scope += ":" + l.subject
			}
			return problem(409, "wip_limit_reached", fmt.Sprintf("%s already holds %d of %d claims allowed.", scope, len(holders), l.lim),
				"Release or hand off a claim, or ask an admin to raise the limit.",
				map[string]any{"scope": scope, "limit": l.lim, "holders": holders})
		}
	}
	return nil
}

// insertClaim is the conditional insert backed by I5's unique partial index:
// a second active claim on the ticket changes no row (never a 500).
func (w *wtx) insertClaim(c *Claim, replaces string) (bool, error) {
	conflict := " ON CONFLICT (workspace_id, ticket_id) WHERE state = 'active' DO NOTHING"
	if guard.Off("claim_index") {
		conflict = "" // the index is dropped too; nothing backs the insert
	}
	var rep any
	if replaces != "" {
		rep = replaces
	}
	n, err := rowsAffected(w.tx.ExecContext(w.ctx, `INSERT INTO claim (id, workspace_id, ticket_id, session_id, principal_id,
		machine_id, acting_role, ttl_s, acquired_at, renewed_at, expires_at, version, state, replaces)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 'active', ?)`+conflict,
		c.ID, c.WS, c.TicketID, c.SessionID, c.PrincipalID, c.MachineID, c.ActingRole, c.TTLs, w.now, w.now, c.ExpiresAt, rep))
	if err != nil {
		if store.IsUniqueViolation(err) && !guard.Off("claim_index") {
			return false, nil
		}
		return false, err
	}
	return n == 1, nil
}

func validTTL(ttlS int64) (int64, error) {
	if ttlS == 0 {
		return 900, nil
	}
	if ttlS < 60 || ttlS > 7200 {
		return 0, errValidation("ttl_s", "ttl_s must be between 60 and 7200")
	}
	return ttlS, nil
}

// ---- claim.take ----

// TakeClaim claims a ticket for the caller's session (design 4.1, A4). A dead
// claim is first expired (or revoked) and recorded once; WIP is checked after
// the command; the insert is conditional on the unique partial index.
func (s *Service) TakeClaim(ctx context.Context, token, ticketID string, ttlS int64) (*ClaimResult, error) {
	var out *ClaimResult
	err := s.execute(ctx, "claim.take", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		if err := validID("ticket", ticketID); err != nil {
			return err
		}
		if ttlS, err = validTTL(ttlS); err != nil {
			return err
		}
		ws, err := s.ticketWS(ctx, a, ticketID)
		if err != nil {
			return err
		}
		w, err := s.begin(ctx, "claim.take", false, ws)
		if err != nil {
			return err
		}
		defer w.rollback()
		if err := w.recheck(a); err != nil {
			return err
		}
		if err := w.ticketOpen(ticketID); err != nil {
			return err
		}
		cur, err := w.activeClaims(ws, ticketID)
		if err != nil {
			return err
		}
		for i := range cur {
			c := &cur[i]
			if c.Live(w.now) {
				if c.SessionID == a.SessionID { // a re-claim: no new event (A4)
					out = &ClaimResult{Claim: c.view(w.now), Unchanged: true}
					return nil
				}
				return errClaimHeld(c, w.now, "its holder is live")
			}
			if err := w.endDead(c, a.SessionID); err != nil {
				return err
			}
		}
		role := a.Roles[ws]
		if err := w.checkWIP(a, ws, role, nil); err != nil {
			return err
		}
		c := &Claim{ID: newID("c"), WS: ws, TicketID: ticketID, SessionID: a.SessionID, PrincipalID: a.PrincipalID,
			MachineID: a.MachineID, ActingRole: role, TTLs: ttlS, ExpiresAt: w.now + ttlS*1000, Version: 1, State: "active",
			RenewedAt: w.now, SessionExpires: 1 << 62}
		ok, err := w.insertClaim(c, "")
		if err != nil {
			return err
		}
		if !ok {
			return problem(409, "claim_held", ticketID+" is claimed by another session.", "Pick another ready ticket.", nil)
		}
		seq, err := w.appendEvent(ws, EventIn{Actor: *a, Type: "claim.taken", ObjectType: "claim", ObjectID: c.ID, VersionAfter: 1,
			TicketIDs: []string{ticketID}, Payload: map[string]any{"claim": c.ID, "ticket": ticketID, "ttl_s": ttlS,
				"acting_role": role, "expires_at": c.ExpiresAt}})
		if err != nil {
			return err
		}
		if err := w.commit(); err != nil {
			return err
		}
		out = &ClaimResult{Claim: c.view(w.now), EventSeq: seq}
		return nil
	})
	return out, err
}

// diagnose explains why a holder-only update changed no row: the caller's
// own newest claim on the ticket decides (expired, or lost to a takeover,
// break or revocation); otherwise the caller is not the holder.
func (w *wtx) diagnose(a *Actor, ws int64, ticketID string) error {
	mine, err := w.claimsWhere("c.workspace_id = ? AND c.ticket_id = ? AND c.session_id = ? ORDER BY c.acquired_at DESC, c.id DESC", ws, ticketID, a.SessionID)
	if err != nil {
		return err
	}
	if len(mine) > 0 {
		switch mine[0].State {
		case "active", "expired": // an active claim of the caller that changed no row is past its expiry
			return errClaimExpired(&mine[0])
		case "taken_over", "broken", "revoked":
			return errClaimLost(&mine[0])
		}
	}
	cur, err := w.activeClaims(ws, ticketID)
	if err != nil {
		return err
	}
	if len(cur) > 0 {
		return errNotHolder(ticketID, &cur[0], a.SessionID, w.now)
	}
	return errNotHolder(ticketID, nil, a.SessionID, w.now)
}

// holderWhere is the condition of a holder-only update (I6, I7): the
// ticket's active claim, held by the caller's session, with its lease not yet
// run out. It appends its arguments to args.
func holderWhere(a *Actor, ws int64, ticketID string, now int64, args []any) (string, []any) {
	where := " WHERE workspace_id = ? AND ticket_id = ? AND state = 'active'"
	args = append(args, ws, ticketID)
	if !guard.Off("holder_session") {
		where += " AND session_id = ?"
		args = append(args, a.SessionID)
	}
	if !guard.Off("holder_expiry") {
		where += " AND expires_at > ?"
		args = append(args, now)
	}
	return where, args
}

// ---- claim.renew ----

// RenewClaim is the heartbeat (design 4.1, A4): holder session only. A plain
// renewal moves expires_at with no event and no new version; a progress note
// is recorded (claim.renewed) and raises the claim version.
func (s *Service) RenewClaim(ctx context.Context, token, ticketID, progressNote string) (*ClaimResult, error) {
	var out *ClaimResult
	err := s.execute(ctx, "claim.renew", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		if err := validID("ticket", ticketID); err != nil {
			return err
		}
		if err := validText("progress.note", progressNote, 0, 200); err != nil {
			return err
		}
		ws, err := s.ticketWS(ctx, a, ticketID)
		if err != nil {
			return err
		}
		w, err := s.begin(ctx, "claim.renew", false, ws)
		if err != nil {
			return err
		}
		defer w.rollback()
		if err := w.recheck(a); err != nil {
			return err
		}
		set := "renewed_at = ?, expires_at = ? + ttl_s * 1000"
		args := []any{w.now, w.now}
		if progressNote != "" {
			set += ", last_progress_at = ?, progress_note = ?, version = version + 1"
			args = append(args, w.now, progressNote)
		}
		where, args := holderWhere(a, ws, ticketID, w.now, args)
		var id string
		var version, expires int64
		err = w.tx.QueryRowContext(ctx, "UPDATE claim SET "+set+where+" RETURNING id, version, expires_at", args...).Scan(&id, &version, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return w.diagnose(a, ws, ticketID)
		}
		if err != nil {
			return err
		}
		view := ClaimView{ID: id, Version: version, Ticket: ticketID, Session: a.SessionID, Principal: a.PrincipalID,
			State: "active", ExpiresInS: (expires - w.now) / 1000}
		if progressNote == "" {
			if err := w.commit(); err != nil {
				return err
			}
			out = &ClaimResult{Claim: view, Unchanged: true}
			return nil
		}
		seq, err := w.appendEvent(ws, EventIn{Actor: *a, Type: "claim.renewed", ObjectType: "claim", ObjectID: id, VersionAfter: version,
			TicketIDs: []string{ticketID}, Payload: map[string]any{"claim": id, "ticket": ticketID, "progress": map[string]any{"note": progressNote}}})
		if err != nil {
			return err
		}
		if err := w.commit(); err != nil {
			return err
		}
		out = &ClaimResult{Claim: view, EventSeq: seq}
		return nil
	})
	return out, err
}

// ---- claim.release ----

// ReleaseClaim ends the caller's claim (holder only). The spike has no
// workflow states, so no hand-off is required.
func (s *Service) ReleaseClaim(ctx context.Context, token, ticketID string) (*ClaimResult, error) {
	var out *ClaimResult
	err := s.execute(ctx, "claim.release", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		if err := validID("ticket", ticketID); err != nil {
			return err
		}
		ws, err := s.ticketWS(ctx, a, ticketID)
		if err != nil {
			return err
		}
		w, err := s.begin(ctx, "claim.release", false, ws)
		if err != nil {
			return err
		}
		defer w.rollback()
		if err := w.recheck(a); err != nil {
			return err
		}
		where, args := holderWhere(a, ws, ticketID, w.now, []any{w.now, a.SessionID})
		e, err := w.endOne(`UPDATE claim SET state = 'released', ended_at = ?, ended_by = ?, end_reason = 'released',
			version = version + 1`+where, args...)
		if err != nil {
			return err
		}
		if e == nil {
			// A release retried by the session that made it, after its
			// response was lost: the caller's newest claim on the ticket is
			// the one it released. A4: it returns 200 with its result.
			if !guard.Off("retry_result") {
				mine, err := w.claimsWhere("c.workspace_id = ? AND c.ticket_id = ? AND c.session_id = ? ORDER BY c.acquired_at DESC, c.id DESC",
					ws, ticketID, a.SessionID)
				if err != nil {
					return err
				}
				if len(mine) > 0 && mine[0].State == "released" && mine[0].EndedBy.String == a.SessionID {
					seq, err := w.eventSeq(ws, mine[0].ID, "claim.released")
					if err != nil {
						return err
					}
					v := mine[0].view(w.now)
					v.ExpiresInS = 0 // as the release first answered
					out = &ClaimResult{Claim: v, EventSeq: seq, Replayed: true}
					return nil
				}
			}
			return w.diagnose(a, ws, ticketID)
		}
		seq, err := w.appendEvent(ws, EventIn{Actor: *a, Type: "claim.released", ObjectType: "claim", ObjectID: e.ID, VersionAfter: e.Version,
			TicketIDs: []string{ticketID}, Payload: map[string]any{"claim": e.ID, "ticket": ticketID}})
		if err != nil {
			return err
		}
		if err := w.commit(); err != nil {
			return err
		}
		out = &ClaimResult{Claim: ClaimView{ID: e.ID, Version: e.Version, Ticket: ticketID, Session: e.SessionID,
			Principal: e.PrincipalID, State: "released"}, EventSeq: seq}
		return nil
	})
	return out, err
}

// ---- claim.takeover ----

// TakeoverIn is claim.takeover's input.
type TakeoverIn struct {
	ExpectedClaimID      string `json:"expected_claim_id"`
	ExpectedClaimVersion int64  `json:"expected_claim_version"`
	Reason               string `json:"reason"`
	Force                bool   `json:"force,omitempty"`
	TTLs                 int64  `json:"ttl_s,omitempty"`
}

// Takeover ends another session's claim and starts the caller's, recorded
// (design 4.1, A4). Open to sessions of the same principal and to the
// coordinator role (403 otherwise, checked first); then a stale
// expected_claim_id or expected_claim_version gets 409 claim_changed; then an
// agent needs an unhealthy holder (missed two renewals, or a dead claim) or
// force. WIP is counted after the command.
func (s *Service) Takeover(ctx context.Context, token, ticketID string, in TakeoverIn) (*ClaimResult, error) {
	var out *ClaimResult
	err := s.execute(ctx, "claim.takeover", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		switch {
		case in.ExpectedClaimID == "":
			return errValidation("expected_claim_id", "expected_claim_id is required")
		case in.ExpectedClaimVersion < 1:
			return errValidation("expected_claim_version", "expected_claim_version is required")
		case strings.TrimSpace(in.Reason) == "":
			return errValidation("reason", "a reason of 1 to 200 characters is required")
		}
		for _, err := range []error{validID("ticket", ticketID), validID("expected_claim_id", in.ExpectedClaimID),
			validText("reason", in.Reason, 1, 200)} {
			if err != nil {
				return err
			}
		}
		ttlS, err := validTTL(in.TTLs)
		if err != nil {
			return err
		}
		ws, err := s.ticketWS(ctx, a, ticketID)
		if err != nil {
			return err
		}
		w, err := s.begin(ctx, "claim.takeover", false, ws)
		if err != nil {
			return err
		}
		defer w.rollback()
		if err := w.recheck(a); err != nil {
			return err
		}
		if err := w.ticketOpen(ticketID); err != nil {
			return err
		}
		cur, err := w.activeClaims(ws, ticketID)
		if err != nil {
			return err
		}
		if len(cur) == 0 { // nothing to take over; nothing revealed
			return errClaimChanged(in.ExpectedClaimID, in.ExpectedClaimVersion, nil, w.now)
		}
		// The order is authority, then the expected claim id and version,
		// then the holder's health. Authority comes first (design 1.1)
		// because a claim_changed refusal reveals the current claim: its
		// holder, version and progress note. It is judged against the
		// ticket's active claim, whatever claim id the caller sent.
		old := &cur[0]
		role := a.Roles[ws]
		if !guard.Off("takeover_authority") && old.PrincipalID != a.PrincipalID && role != "coordinator" {
			return errTakeoverNotAllowed(role)
		}
		if old.SessionID == a.SessionID {
			if old.ID == in.ExpectedClaimID { // already the caller's: return it (A4)
				out = &ClaimResult{Claim: old.view(w.now), Unchanged: true}
				return nil
			}
			// A takeover retried by the session that made it, after its
			// response was lost: the claim it made replaces the expected
			// one, which the takeover ended at the expected version plus
			// one. A4: it returns 200 with its result. The same claim named
			// at another version is a different request, refused below.
			if old.Replaces.String == in.ExpectedClaimID && !guard.Off("retry_result") {
				res, err := w.takeoverResult(old)
				if err != nil {
					return err
				}
				if res.Previous.Version == in.ExpectedClaimVersion+1 {
					out = res
					return nil
				}
			}
		}
		if old.ID != in.ExpectedClaimID && !guard.Off("claim_id") {
			return errClaimChanged(in.ExpectedClaimID, in.ExpectedClaimVersion, old, w.now)
		}
		checkVersion := !guard.Off("claim_version")
		if checkVersion && old.Version != in.ExpectedClaimVersion {
			return errClaimChanged(in.ExpectedClaimID, in.ExpectedClaimVersion, old, w.now)
		}
		unhealthy := !old.Live(w.now) || old.missedTwoRenewals(w.now)
		if !unhealthy && !in.Force {
			return errClaimHeld(old, w.now, "its holder is healthy; send force to take it over, flagged")
		}
		q := `UPDATE claim SET state = 'taken_over', ended_at = ?, ended_by = ?, end_reason = ?, version = version + 1
			WHERE id = ? AND state = 'active'`
		args := []any{w.now, a.SessionID, in.Reason, old.ID}
		if checkVersion {
			q += " AND version = ?"
			args = append(args, in.ExpectedClaimVersion)
		}
		e, err := w.endOne(q, args...)
		if err != nil {
			return err
		}
		if e == nil {
			return errClaimChanged(in.ExpectedClaimID, in.ExpectedClaimVersion, old, w.now)
		}
		if err := w.checkWIP(a, ws, role, map[string]bool{old.ID: true}); err != nil {
			return err
		}
		c := &Claim{ID: newID("c"), WS: ws, TicketID: ticketID, SessionID: a.SessionID, PrincipalID: a.PrincipalID,
			MachineID: a.MachineID, ActingRole: role, TTLs: ttlS, ExpiresAt: w.now + ttlS*1000, Version: 1, State: "active",
			RenewedAt: w.now, SessionExpires: 1 << 62}
		ok, err := w.insertClaim(c, old.ID)
		if err != nil {
			return err
		}
		if !ok {
			return problem(409, "claim_held", ticketID+" is claimed by another session.", "Pick another ready ticket.", nil)
		}
		seq, err := w.appendEvent(ws, EventIn{Actor: *a, Type: "claim.taken_over", ObjectType: "claim", ObjectID: c.ID, VersionAfter: 1,
			TicketIDs: []string{ticketID}, Payload: map[string]any{"claim": c.ID, "ticket": ticketID, "reason": in.Reason,
				"force": in.Force, "holder_unhealthy": unhealthy, "acting_role": role,
				"previous": map[string]any{"claim": old.ID, "version_after": e.Version, "session": old.SessionID,
					"principal": old.PrincipalID, "machine": old.MachineID}}})
		if err != nil {
			return err
		}
		if err := w.commit(); err != nil {
			return err
		}
		prev := old.view(w.now)
		prev.State, prev.Version = "taken_over", e.Version
		out = &ClaimResult{Claim: c.view(w.now), Previous: &prev, EventSeq: seq}
		return nil
	})
	return out, err
}

// takeoverResult rebuilds a takeover's result from the claim it made.
func (w *wtx) takeoverResult(c *Claim) (*ClaimResult, error) {
	prev, err := w.claimsWhere("c.id = ?", c.Replaces.String)
	if err != nil {
		return nil, err
	}
	if len(prev) != 1 {
		return nil, fmt.Errorf("claim %s replaces %s, which does not exist", c.ID, c.Replaces.String)
	}
	seq, err := w.eventSeq(c.WS, c.ID, "claim.taken_over")
	if err != nil {
		return nil, err
	}
	pv := prev[0].view(w.now)
	return &ClaimResult{Claim: c.view(w.now), Previous: &pv, EventSeq: seq, Replayed: true}, nil
}

// ---- The reaper ----

// ReapResult counts what one reaper pass recorded.
type ReapResult struct {
	Expired int `json:"expired"`
	Revoked int `json:"revoked"`
}

// Reap is one reaper pass (design 4.1, A4). It scans for dead active claims
// without a lock, then, per workspace under its lock, runs the conditional
// updates; only the caller whose update changed a row records it, so a
// claimer that got there first leaves the reaper nothing to record.
func (s *Service) Reap(ctx context.Context) (*ReapResult, error) {
	out := &ReapResult{}
	err := s.execute(ctx, "reaper", func(ctx context.Context) error {
		now := s.cfg.Clock.NowMs()
		rows, err := s.db.R.QueryContext(ctx, `SELECT c.id, c.workspace_id, CASE WHEN s.ended_at IS NOT NULL OR s.expires_at <= ? THEN 1 ELSE 0 END
			FROM claim c JOIN session s ON s.id = c.session_id
			WHERE c.state = 'active' AND (c.expires_at <= ? OR s.ended_at IS NOT NULL OR s.expires_at <= ?)
			ORDER BY c.workspace_id, c.id`, now, now, now)
		if err != nil {
			return err
		}
		type cand struct {
			id    string
			ended bool
			ws    int64
		}
		byWS := map[int64][]cand{}
		for rows.Next() {
			var c cand
			var ended int64
			if err := rows.Scan(&c.id, &c.ws, &ended); err != nil {
				rows.Close()
				return err
			}
			c.ended = ended == 1
			byWS[c.ws] = append(byWS[c.ws], c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if h := s.hooks().ReaperAfterScan; h != nil {
			ids := []string{}
			for _, ws := range sortedKeys(byWS) {
				for _, c := range byWS[ws] {
					ids = append(ids, c.id)
				}
			}
			h(ids)
		}
		// One transaction per workspace; each is rolled back unless it
		// committed, whatever ends the pass.
		reapWS := func(ws int64) error {
			w, err := s.begin(ctx, "reaper", false, ws)
			if err != nil {
				return err
			}
			defer w.rollback()
			expired, revoked := 0, 0
			for _, c := range byWS[ws] {
				var done bool
				if c.ended {
					done, err = w.revokeOnce(c.id, "reaper")
					if done {
						revoked++
					}
				} else {
					done, err = w.expireOnce(c.id, "reaper")
					if done {
						expired++
					}
				}
				if err != nil {
					return err
				}
			}
			if err := w.commit(); err != nil {
				return err
			}
			out.Expired += expired
			out.Revoked += revoked
			return nil
		}
		for _, ws := range sortedKeys(byWS) {
			if err := reapWS(ws); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.Stats.add(func(st *Stats) {
		st.ReaperExpired += int64(out.Expired)
		st.ReaperRevokedEndedSession += int64(out.Revoked)
	})
	return out, nil
}
