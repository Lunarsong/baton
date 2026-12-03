// Package check states the spike's invariants as queries over a quiescent
// database, so the cancellation test and the soak assert the same things
// after their writes have finished:
//
//   - never two active claims on one ticket (I5);
//   - no active claim belongs to an ended session (A4);
//   - every stream is gap-free and its hash chain verifies (I2, I3);
//   - no WIP scope holds more live claims than its limit (I9);
//   - one effect per idempotency key, and each key names its event (I11);
//   - no takeover of another principal's claim without the coordinator role,
//     and no renewal or release recorded by a session that did not hold the
//     claim (A4, I6), over the events added since the last check;
//   - no partial state: rows and the events that created or changed them
//     agree (tickets, summaries, claims, sessions).
package check

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"baton/spike/internal/core"
)

// Checker keeps the chain verifier's position between calls, so repeated
// checks only verify the new events.
type Checker struct {
	s *core.Service
	v *core.Verifier
}

// New returns a checker for s.
func New(s *core.Service) *Checker { return &Checker{s: s, v: core.NewVerifier()} }

type rule struct {
	name  string
	query string // counts violations
	args  func(now int64) []any
}

var rules = []rule{
	{"two active claims on one ticket", `SELECT COUNT(*) FROM (SELECT workspace_id, ticket_id FROM claim
		WHERE state = 'active' GROUP BY workspace_id, ticket_id HAVING COUNT(*) > 1) d`, nil},
	{"an active claim of an ended session", `SELECT COUNT(*) FROM claim c JOIN session s ON s.id = c.session_id
		WHERE c.state = 'active' AND s.ended_at IS NOT NULL`, nil},
	{"a WIP scope over its limit", `SELECT COUNT(*) FROM wip_limit l WHERE l.lim < (SELECT COUNT(*) FROM claim c
		JOIN session s ON s.id = c.session_id
		WHERE c.workspace_id = l.workspace_id AND c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?
		AND (l.scope = 'workspace' OR (l.scope = 'role' AND c.acting_role = l.subject) OR (l.scope = 'principal' AND c.principal_id = l.subject)))`,
		func(now int64) []any { return []any{now, now} }},
	{"more than one effect for an idempotency key", `SELECT COUNT(*) FROM (SELECT workspace_id, actor_principal, idempotency_key
		FROM event WHERE idempotency_key <> '' GROUP BY workspace_id, actor_principal, idempotency_key HAVING COUNT(*) > 1) d`, nil},
	{"an idempotency record without its event", `SELECT COUNT(*) FROM idempotency i WHERE NOT EXISTS (SELECT 1 FROM event e
		WHERE e.workspace_id = i.workspace_id AND e.seq = i.event_seq AND e.idempotency_key = i.key AND e.actor_principal = i.principal_id)`, nil},
	{"a keyed event without its idempotency record", `SELECT COUNT(*) FROM event e WHERE e.idempotency_key <> '' AND NOT EXISTS
		(SELECT 1 FROM idempotency i WHERE i.workspace_id = e.workspace_id AND i.principal_id = e.actor_principal AND i.key = e.idempotency_key)`, nil},
	{"a ticket without exactly one ticket.created", `SELECT COUNT(*) FROM ticket t WHERE (SELECT COUNT(*) FROM event e
		WHERE e.workspace_id = t.workspace_id AND e.type = 'ticket.created' AND e.object_id = t.id) <> 1`, nil},
	{"a ticket.created without its ticket", `SELECT COUNT(*) FROM event e WHERE e.type = 'ticket.created'
		AND NOT EXISTS (SELECT 1 FROM ticket t WHERE t.id = e.object_id)`, nil},
	{"a ticket without its summary", `SELECT COUNT(*) FROM ticket t WHERE NOT EXISTS (SELECT 1 FROM summary s WHERE s.ticket_id = t.id)`, nil},
	{"a summary whose version disagrees with its events", `SELECT COUNT(*) FROM summary s WHERE s.version - 1 <> (SELECT COUNT(*) FROM event e
		WHERE e.workspace_id = s.workspace_id AND e.type = 'summary.updated' AND e.object_id = s.ticket_id)`, nil},
	{"a claim without exactly one creating event", `SELECT COUNT(*) FROM claim c WHERE (SELECT COUNT(*) FROM event e
		WHERE e.workspace_id = c.workspace_id AND e.object_id = c.id AND e.type IN ('claim.taken', 'claim.taken_over')) <> 1`, nil},
	{"an ended claim without exactly one ending record", `SELECT COUNT(*) FROM claim c WHERE c.state <> 'active' AND 1 <> CASE c.state
		WHEN 'taken_over' THEN (SELECT COUNT(*) FROM claim n WHERE n.replaces = c.id)
		ELSE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = c.workspace_id AND e.object_id = c.id AND e.type =
			CASE c.state WHEN 'released' THEN 'claim.released' WHEN 'expired' THEN 'claim.expired' ELSE 'claim.revoked' END) END`, nil},
	{"a claim version that disagrees with its events", `SELECT COUNT(*) FROM claim c WHERE c.version <> 1
		+ (SELECT COUNT(*) FROM event e WHERE e.workspace_id = c.workspace_id AND e.object_id = c.id AND e.type = 'claim.renewed')
		+ CASE WHEN c.state = 'active' THEN 0 ELSE 1 END`, nil},
	{"a session without exactly one session.started", `SELECT COUNT(*) FROM session s WHERE (SELECT COUNT(*) FROM event e
		WHERE e.workspace_id = 0 AND e.type = 'session.started' AND e.object_id = s.id) <> 1`, nil},
	{"an ended session without exactly one session.ended", `SELECT COUNT(*) FROM session s WHERE (s.ended_at IS NOT NULL) <>
		((SELECT COUNT(*) FROM event e WHERE e.workspace_id = 0 AND e.type = 'session.ended' AND e.object_id = s.id) = 1)`, nil},
}

// roundRules are the checks cheap enough to run after every soak round: they
// read only active claims, the WIP limits and (below) the new events.
var roundRules = rules[:3]

// All runs every check at now (the service's clock) and returns the
// violations found.
func (c *Checker) All(ctx context.Context, now int64) []error { return c.run(ctx, now, rules) }

// Round runs the per-round checks: one active claim per ticket, none of an
// ended session, WIP within limits, and, over the events added since the
// last check, one effect per idempotency key and a verified hash chain.
func (c *Checker) Round(ctx context.Context, now int64) []error { return c.run(ctx, now, roundRules) }

func (c *Checker) run(ctx context.Context, now int64, rules []rule) []error {
	var errs []error
	db := c.s.DB().R
	for _, r := range rules {
		var args []any
		if r.args != nil {
			args = r.args(now)
		}
		var n int
		if err := db.QueryRowContext(ctx, r.query, args...).Scan(&n); err != nil {
			errs = append(errs, fmt.Errorf("%s: query: %w", r.name, err))
			continue
		}
		if n != 0 {
			errs = append(errs, fmt.Errorf("%s: %d", r.name, n))
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT 0 UNION SELECT id FROM workspace ORDER BY 1")
	if err != nil {
		return append(errs, err)
	}
	var streams []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return append(errs, err)
		}
		streams = append(streams, id)
	}
	rows.Close()
	for _, ws := range streams {
		after := c.v.Verified(ws)
		// Holder-only updates, over the new events: a progress note
		// (claim.renewed) or a release recorded by a session other than the
		// claim's holder.
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM event e JOIN claim c ON c.id = e.object_id
			WHERE e.workspace_id = ? AND e.seq > ? AND e.type IN ('claim.renewed', 'claim.released')
			AND e.actor_session <> c.session_id`, ws, after).Scan(&n); err != nil {
			errs = append(errs, err)
		} else if n != 0 {
			errs = append(errs, fmt.Errorf("stream %d: %d renewals or releases by a session that did not hold the claim", ws, n))
		}
		// Takeover authority, over the new events: another principal's claim
		// needs the coordinator role.
		if err := takeoverAuthority(ctx, db, ws, after); err != nil {
			errs = append(errs, err)
		}
		// One effect per key, over the new events: each keyed event must be
		// the one its key's record names (a second effect cannot be).
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM event e WHERE e.workspace_id = ? AND e.seq > ?
			AND e.idempotency_key <> '' AND NOT EXISTS (SELECT 1 FROM idempotency i WHERE i.workspace_id = e.workspace_id
			AND i.principal_id = e.actor_principal AND i.key = e.idempotency_key AND i.event_seq = e.seq)`, ws, after).Scan(&n); err != nil {
			errs = append(errs, err)
		} else if n != 0 {
			errs = append(errs, fmt.Errorf("stream %d: %d keyed events are not their key's one effect", ws, n))
		}
		if err := c.v.Verify(ctx, db, ws); err != nil {
			errs = append(errs, fmt.Errorf("hash chain: %w", err))
		}
	}
	return errs
}

// takeoverAuthority checks the claim.taken_over events after seq: a takeover
// of another principal's claim needs the acting role coordinator (A4).
func takeoverAuthority(ctx context.Context, db queryer, ws, after int64) error {
	rows, err := db.QueryContext(ctx, `SELECT seq, actor_principal, payload FROM event
		WHERE workspace_id = ? AND seq > ? AND type = 'claim.taken_over' ORDER BY seq`, ws, after)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var actor, payload string
		if err := rows.Scan(&seq, &actor, &payload); err != nil {
			return err
		}
		var p struct {
			ActingRole string `json:"acting_role"`
			Previous   struct {
				Principal string `json:"principal"`
			} `json:"previous"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return fmt.Errorf("stream %d seq %d: %w", ws, seq, err)
		}
		if p.Previous.Principal != actor && p.ActingRole != "coordinator" {
			return fmt.Errorf("stream %d seq %d: %s, acting as %s, took over %s's claim", ws, seq, actor, p.ActingRole, p.Previous.Principal)
		}
	}
	return rows.Err()
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}
