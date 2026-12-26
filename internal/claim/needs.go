package claim

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Check lists a person's Check rows of their agents' claims (R226), in the
// workspaces named, at or after since. An agent is the person's when its
// connection answers to them: for a claim, the connection it was taken
// through. Each row says what happened and on what, in words, and carries
// what the web words its why and its place from, as BAT-36's rows do.
//   - claim_forced: an agent's claim taken over by force, by anyone but
//     the person, at its claim.taken_over event; by the taker, with the
//     takeover's reason and the agent's last progress before it.
//   - claim_stranded: an agent's session ended holding a ticket (its claim
//     revoked) and the ticket's quiet hours are over, from then, while no
//     hand-off has been written on the ticket since the claim began or,
//     when it ran out, since its end (ticket.HandedOffFrom),
//     nobody has claimed it since, and it is in an active state. A claim
//     that lapsed makes one only when its ticket has no way back to ready,
//     at the end of those hours; else the ticket goes back, and its agent
//     alone is told (BAT-247, BAT-D121).
//   - claim_stopped: an agent's claim stopped at the 8-hour limit
//     (no_change), at the stop.
//   - stale: an active ticket assigned to an agent, that nobody holds,
//     with no open wait, unchanged for the workspace's stale_active_s,
//     from then: the board's stale moment (R230). An assignee its own
//     claim made counts as none (R368; claimAssigned).
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor, now int64) ([]api.CheckRow, error) {
	var out []api.CheckRow
	for _, ws := range workspaces {
		var key, raw string
		if err := q.QueryRowContext(ctx, `SELECT key, config FROM workspace WHERE id = ?`, ws).Scan(&key, &raw); err != nil {
			return nil, err
		}
		var cfg workflow.Config
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
		}
		s := checkSpace{ctx: ctx, q: q, ws: ws, key: key, cfg: &cfg, human: human, since: since.At, now: now}
		for _, read := range []func() ([]api.CheckRow, error){s.forced, s.stranded, s.stopped, s.stale} {
			rows, err := read()
			if err != nil {
				return nil, err
			}
			out = append(out, rows...)
		}
	}
	return out, nil
}

// checkSpace reads one workspace's claim rows for a person.
type checkSpace struct {
	ctx        context.Context
	q          store.Queryer
	ws         int64
	key, human string
	cfg        *workflow.Config
	since, now int64
}

func (s *checkSpace) ticketKey(number int64) string { return fmt.Sprintf("%s-%d", s.key, number) }

// active says whether state is an active one for a ticket of type typ, a
// project's in the projects' workflow.
func (s *checkSpace) active(typ, state string) bool {
	st, ok := s.cfg.ForType(typ).StateByName(state)
	return ok && st.Category == workflow.CategoryActive
}

func (s *checkSpace) forced() ([]api.CheckRow, error) {
	rows, err := s.q.QueryContext(s.ctx, `SELECT e.seq, e.at, e.payload, t.number, ta.handle, aa.handle, COALESCE(p.progress_at, 0)
		FROM event e
		JOIN claim c ON c.workspace_id = e.workspace_id AND c.id = e.object_id
		JOIN claim p ON p.workspace_id = c.workspace_id AND p.id = c.replaces
		JOIN connection cn ON cn.id = p.connection_id
		JOIN actor ta ON ta.id = c.actor_id
		JOIN actor aa ON aa.id = p.actor_id
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		WHERE e.workspace_id = ? AND e.type = ? AND e.at >= ? AND c.forced = ? AND p.human = ?
		AND cn.responsible_human = ? AND c.actor_id <> ? ORDER BY e.seq`,
		s.ws, EventTakenOver, s.since, true, false, s.human, s.human)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.CheckRow
	for rows.Next() {
		var seq, at, number, progress int64
		var payload, by, agent string
		if err := rows.Scan(&seq, &at, &payload, &number, &by, &agent, &progress); err != nil {
			return nil, err
		}
		var p struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		tk := s.ticketKey(number)
		out = append(out, api.CheckRow{ID: fmt.Sprintf("e%d.%d", s.ws, seq), At: at, Source: api.CheckClaimForced, Workspace: s.key,
			Ticket: tk, Actor: agent, By: by, Reason: p.Reason, ProgressAt: progress,
			What: fmt.Sprintf("%s took over %s from %s while it was still renewing", by, tk, agent), Read: "ticket.get"})
	}
	return out, rows.Err()
}

// stranded lists the claims that ran out or whose session ended while they
// were held, on tickets still active that nobody holds and that wait on no
// person, once the ticket's quiet hours are over (BAT-238): a lapse whose
// ticket goes back to ready is told to its agent alone (BAT-247), one
// whose ticket stays, with no way back there, to its person too, but for
// an old one recorded with no word of its quiet (ticket.Quiet.Old), unless
// their Check says that it was stopped (stopped). An arc being built has
// none: its tickets are worked under their own claims.
func (s *checkSpace) stranded() ([]api.CheckRow, error) {
	lapses := EventExpired
	if guardStrandedLapse.Off() {
		lapses = EventRevoked
	}
	var states []any
	for _, typ := range []string{"", s.cfg.ArcType(), s.cfg.DesignType()} {
		for _, st := range s.cfg.ForType(typ).Workflow.States {
			if s.active(typ, st.Name) && !slices.Contains(states, any(st.Name)) {
				states = append(states, st.Name)
			}
		}
	}
	if len(states) == 0 {
		return nil, nil
	}
	ended, args := `e.type || '' IN (?, ?)`, append(append([]any{s.ws}, states...), EventRevoked, lapses)
	if !guardLapseWaits.Off() {
		ended += ` AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = r.workspace_id AND w.ticket_id = r.ticket_id
			AND w.state = 'open' AND w.kind IN (?, ?, ?))`
		args = append(args, personWaits...)
	}
	// The tickets in an active state first, which are few, then each one's claims and each claim's own events: CROSS
	// JOIN keeps that order on SQLite, which has no statistics, and || keeps it off event_type, every claim's ends.
	rows, err := s.q.QueryContext(s.ctx, `SELECT e.seq, e.at, t.id, t.type, t.number, t.state, a.handle, COALESCE(r.end_reason, ''), r.state, e.payload
		FROM ticket t CROSS JOIN claim r CROSS JOIN event e
		JOIN connection cn ON cn.id = r.connection_id
		JOIN actor a ON a.id = r.actor_id
		WHERE t.workspace_id = ? AND t.state IN (?`+strings.Repeat(", ?", len(states)-1)+`)
		AND r.workspace_id = t.workspace_id AND r.ticket_id = t.id AND e.workspace_id = r.workspace_id AND e.object_id = r.id
		AND `+ended+` AND e.at >= ? AND r.human = ? AND cn.responsible_human = ?
		AND (r.state <> 'expired' OR COALESCE(r.idle_stop, '') <> '`+StopNoChange+`')
		AND NOT EXISTS (SELECT 1 FROM claim n WHERE n.workspace_id = r.workspace_id AND n.ticket_id = r.ticket_id
			AND n.id <> r.id AND n.taken_at >= r.taken_at)
		AND NOT EXISTS (SELECT 1 FROM entry h WHERE h.workspace_id = r.workspace_id AND h.ticket_id = r.ticket_id
			AND h.type = 'handoff' AND h.created_at >= `+ticket.HandedOffFrom("r")+`)
		ORDER BY +e.seq`, append(args, s.since, false, s.human)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.CheckRow
	var tickets []string // each row's
	var recorded []bool  // each row's: its lapse says that its ticket was quiet
	for rows.Next() {
		var seq, at, number int64
		var id, typ, state, agent, reason, died, payload string
		if err := rows.Scan(&seq, &at, &id, &typ, &number, &state, &agent, &reason, &died, &payload); err != nil {
			return nil, err
		}
		if !s.active(typ, state) || ticket.BeingBuilt(s.cfg, typ, state) {
			continue
		}
		tk := s.ticketKey(number)
		what := fmt.Sprintf("%s ended its session still holding %s, and nobody is working on it", agent, tk)
		if died == StateExpired {
			what = fmt.Sprintf("%s's claim on %s ran out, and nobody is working on it", agent, tk)
		}
		out = append(out, api.CheckRow{ID: fmt.Sprintf("e%d.%d", s.ws, seq), At: at, Source: api.CheckClaimStranded, Workspace: s.key,
			Ticket: tk, Actor: agent, State: state, Code: reason, What: what, Read: "ticket.get"})
		tickets, recorded = append(tickets, id), append(recorded, ticket.LapseQuiet(payload))
	}
	if err := rows.Err(); err != nil || guardStrandedWaits.Off() {
		return out, err
	}
	rows.Close()
	quiet, err := ticket.QuietOf(s.ctx, s.q, s.ws, tickets, s.now)
	if err != nil {
		return nil, err
	}
	// A row comes when its ticket's quiet hours end, dated then, so a Check
	// acknowledged meanwhile does not pass it.
	kept := out[:0]
	for i, r := range out {
		q := quiet[tickets[i]]
		if q == nil {
			if r.Code != lapsedReason {
				kept = append(kept, r)
			}
			continue
		}
		stays, err := q.Stays(s.cfg, s.now)
		if err != nil {
			return nil, err
		}
		if r.At = max(r.At, q.Due(s.cfg)); stays && !q.Old(s.cfg, s.now, recorded[i]) {
			kept = append(kept, r)
		}
	}
	return kept, nil
}

// lapsedReason is the end_reason of a claim that ran out.
const lapsedReason = "lease"

var guardStrandedLapse = guard.Declare("stranded_lapse",
	"no person is asked to look at a ticket whose claim ran out and that has no way back to ready, though its agent is told that one is")

var guardStrandedWaits = guard.Declare("stranded_waits",
	"a person's Check row says an agent left its ticket stranded as soon as its session ends, while the ticket is only quiet (BAT-238)")

func (s *checkSpace) stopped() ([]api.CheckRow, error) {
	rows, err := s.q.QueryContext(s.ctx, `SELECT c.id, c.idle_stopped_at, t.number, a.handle FROM claim c
		JOIN connection cn ON cn.id = c.connection_id
		JOIN actor a ON a.id = c.actor_id
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		WHERE c.workspace_id = ? AND c.idle_stop = ? AND c.idle_stopped_at >= ? AND c.human = ? AND cn.responsible_human = ?
		ORDER BY c.idle_stopped_at, c.id`, s.ws, StopNoChange, s.since, false, s.human)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.CheckRow
	for rows.Next() {
		var id, agent string
		var at, number int64
		if err := rows.Scan(&id, &at, &number, &agent); err != nil {
			return nil, err
		}
		tk := s.ticketKey(number)
		out = append(out, api.CheckRow{ID: "k" + id, At: at, Source: api.CheckClaimStopped, Workspace: s.key, Ticket: tk, Actor: agent,
			Code: StopNoChange, What: fmt.Sprintf("%s was stopped on %s: 8 hours with no change, so its claim ended", agent, tk),
			Read: "ticket.get"})
	}
	return out, rows.Err()
}

func (s *checkSpace) stale() ([]api.CheckRow, error) {
	type assigned struct {
		number                int64
		state, agent, agentID string
	}
	args := []any{s.ws}
	for _, st := range s.cfg.Workflow.States {
		if s.active("", st.Name) {
			args = append(args, st.Name)
		}
	}
	if len(args) == 1 {
		return nil, nil
	}
	// The tickets in an active state first, by ticket_state (CROSS JOIN and +, for SQLite, which has no statistics),
	// then who each is assigned to: most tickets ever assigned are done.
	rows, err := s.q.QueryContext(s.ctx, `SELECT t.id, t.number, t.state, a.handle, a.id FROM ticket t
		CROSS JOIN ticket_assignee ta JOIN actor a ON a.id = ta.actor_id
		WHERE t.workspace_id = ? AND t.state IN (?`+strings.Repeat(", ?", len(args)-2)+`) AND ta.workspace_id = t.workspace_id AND ta.ticket_id = t.id
		AND ta.actor_id IN (SELECT cn.agent_id FROM connection cn WHERE cn.responsible_human = ? AND cn.revoked_at IS NULL)
		ORDER BY +t.number, a.handle`, append(args, s.human)...)
	if err != nil {
		return nil, err
	}
	mine := map[string]assigned{}
	for rows.Next() {
		var id string
		var a assigned
		if err := rows.Scan(&id, &a.number, &a.state, &a.agent, &a.agentID); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := mine[id]; !ok && s.active("", a.state) {
			mine[id] = a
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil || len(mine) == 0 {
		return nil, err
	}
	unheld, err := ticket.Unheld(s.ctx, s.q, s.ws, s.cfg, s.now)
	if err != nil {
		return nil, err
	}
	after := int64(s.cfg.TimingSet().StaleActiveS)
	if guardCheckStaleTiming.Off() {
		after = 72 * 3600
	}
	var out []api.CheckRow
	for id, a := range mine {
		changed, ok := unheld[id]
		at := changed + after*1000
		if !ok || at > s.now || at < s.since {
			continue
		}
		if byClaim, err := s.claimAssigned(id); err != nil {
			return nil, err
		} else if byClaim {
			continue
		}
		tk := s.ticketKey(a.number)
		row := api.CheckRow{ID: fmt.Sprintf("t%d.%d.%d", s.ws, a.number, changed), At: at, Source: api.CheckStale,
			Workspace: s.key, Ticket: tk, Actor: a.agent, State: a.state,
			What: fmt.Sprintf("%s has not changed in %s, and nobody is working on it", tk, spanWords(after)), Read: "ticket.get",
			Of: api.CheckOf{Ticket: id, Agent: a.agentID, Situation: api.CheckStale}}
		if !guardCheckStaleSpan.Off() {
			row.SpanS = after
		}
		out = append(out, row)
	}
	return out, nil
}

// claimAssigned reports whether a ticket's assignee is the one its own
// claim made (R367, BAT-135): the newest event that set its assignees, a
// ticket.created's top-level assignees or a ticket.updated's
// set.assignees, names a claim at its top level. A stale row never goes
// to that holder's person: the ticket counts as unassigned, as it was
// before the claim, and the claim's own rows say what became of it
// (R368). Words in the event's fields are never read as a claim.
func (s *checkSpace) claimAssigned(ticketID string) (bool, error) {
	if guardCheckStaleClaimed.Off() {
		return false, nil
	}
	rows, err := s.q.QueryContext(s.ctx, `SELECT type, payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' IN (?, ?)
		AND payload LIKE '%"assignees":%' ORDER BY seq DESC`, s.ws, ticketID, ticket.EventCreated, ticket.EventUpdated)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var typ, payload string
		if err := rows.Scan(&typ, &payload); err != nil {
			return false, err
		}
		var p struct {
			Assignees json.RawMessage            `json:"assignees"`
			Set       map[string]json.RawMessage `json:"set"`
			Claim     string                     `json:"claim"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return false, err
		}
		if _, ok := p.Set["assignees"]; (typ == ticket.EventCreated && p.Assignees == nil) || (typ == ticket.EventUpdated && !ok) {
			continue
		}
		return p.Claim != "", nil
	}
	return false, rows.Err()
}

// guardCheckStaleClaimed is the stale row's rule for an assignee its own
// claim made (R368).
var guardCheckStaleClaimed = guard.Declare("check_stale_claimed",
	"Check's stale row goes to the person of an agent its own claim made the assignee, beside the claim's own rows")

// guardCheckStaleSpan is the stale row's span_s, so the web words its span
// from a field (R233).
var guardCheckStaleSpan = guard.Declare("check_stale_span",
	"Check's stale row says its span only in its words: span_s is never set, so the web reads the server's text")

// guardCheckStaleTiming is the stale row's one rule with the board (R230).
var guardCheckStaleTiming = guard.Declare("check_stale_timing",
	"Check's stale row comes after a fixed 3 days, whatever the workspace's stale_active_s, so it and the board's stale badge disagree")

// StaleGroupWords is a person's Check line for n stale tickets assigned
// to one agent (R403), as each one's row says it: "3 tickets assigned to
// docs-1 have not changed in 1 day, and nobody is working on them".
func StaleGroupWords(n int, agent string, spanS int64) string {
	return fmt.Sprintf("%d tickets assigned to %s have not changed in %s, and nobody is working on them", n, agent, spanWords(spanS))
}

// spanWords says a span of seconds in the words the board's badges and
// the web's stale row use (spanWords in web/src/lib/claims.ts): "45 min",
// "3 h", "2 h 10 min", "1 day", "3 days".
func spanWords(s int64) string {
	switch {
	case s < 3600:
		return fmt.Sprintf("%d min", max(1, s/60))
	case s < 86400:
		if m := s % 3600 / 60; m != 0 {
			return fmt.Sprintf("%d h %d min", s/3600, m)
		}
		return fmt.Sprintf("%d h", s/3600)
	case s < 2*86400:
		return "1 day"
	}
	return fmt.Sprintf("%d days", s/86400)
}
