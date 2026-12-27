package ticket

import (
	"context"
	"encoding/json"
	"slices"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Live claims as the board's cards, its Agents strip and the list's rows
// show them (R200, CM3-G1, CM3-G2; board-3.html). ticket reads them by SQL
// in one query, as heldTickets does, since it cannot import claim.

// liveClaim is a ticket's live claim. RunActive is its run's last activity
// (the later of the run's start and run_active_at, as claim reads it), and
// IdleStoppedAt when the run stopped at an idle limit, 0 when it has not.
// Responsible is its connection's responsible human as it is now, by
// handle; empty for a person's claim. TakenAt is the claim's start, which
// a renewal does not move.
type liveClaim struct {
	Session, ActorID, Handle, HostLabel         string
	Responsible                                 string
	Human                                       bool
	TakenAt, ExpiresAt, RenewedAt, TTLS, SeenAt int64
	RunActive, IdleStoppedAt                    int64
}

// notRenewing reports whether the holder has missed two renewals at now:
// two thirds of its lease passed since the last, as claim judges it.
func (l *liveClaim) notRenewing(now int64) bool { return now >= l.RenewedAt+2*l.TTLS*1000/3 }

// LiveClaimCond is when a claim c, its session joined as s, is live: active,
// its lease not run out, its session neither ended nor expired. Its two
// arguments are now, twice. liveClaims, claimed_by, ready_for=me, a sent
// back plan's notice, an arc's steps, needs.get's Start here and a focus's
// claims and ready tickets read it alike.
const LiveClaimCond = `c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?`

var guardResponsible = guard.Declare("responsible_beside_agent",
	"the board card's holder, snapshot.get's live claim and ticket.get's agent assignees name the agent's responsible human as it is now (R367)")

var guardClaimedBy = guard.Declare("claimed_by",
	"ticket.list's claimed_by= lists only the tickets whose live claim the named handle (me: the caller) holds, and nothing for an unknown handle")

// claimedBy is ticket.list's claimed_by= condition on the ticket t (slice 3
// plan, section 2): its live claim is held by handle, or with "me" by the
// caller's actor. An unknown handle matches nothing; empty says no caller
// can match, so the page is empty.
func claimedBy(c *core.ReadCmd, handle string) (cond string, args []any, empty bool) {
	cond = "EXISTS (SELECT 1 FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND " +
		LiveClaimCond + " AND c.actor_id = "
	if handle == "me" {
		if c.Actor == nil || c.Actor.ID == "" {
			return "", nil, true
		}
		return cond + "?)", []any{c.Now, c.Now, c.Actor.ID}, false
	}
	return cond + "(SELECT p.id FROM actor p WHERE p.handle = ?))", []any{c.Now, c.Now, handle}, false
}

// liveClaims reads the workspace's live claims at now, by ticket id.
func liveClaims(ctx context.Context, q store.Queryer, ws, now int64) (map[string]*liveClaim, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.ticket_id, c.session_id, c.actor_id, a.handle, COALESCE(n.host_label, ''), COALESCE(rh.handle, ''), c.human,
		c.taken_at, c.expires_at, c.renewed_at, c.ttl_s, COALESCE(ss.last_seen_at, 0),
		COALESCE(c.run_started_at, c.taken_at), COALESCE(c.run_active_at, 0), CASE WHEN c.idle_stop IS NULL THEN 0 ELSE COALESCE(c.idle_stopped_at, 0) END
		FROM claim c JOIN session s ON s.id = c.session_id JOIN actor a ON a.id = c.actor_id
		LEFT JOIN connection n ON n.id = c.connection_id LEFT JOIN actor rh ON rh.id = n.responsible_human
		LEFT JOIN session_seen ss ON ss.session_id = c.session_id
		WHERE c.workspace_id = ? AND `+LiveClaimCond, ws, now, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*liveClaim{}
	for rows.Next() {
		var id string
		l := &liveClaim{}
		var started, active int64
		if err := rows.Scan(&id, &l.Session, &l.ActorID, &l.Handle, &l.HostLabel, &l.Responsible, &l.Human, &l.TakenAt, &l.ExpiresAt, &l.RenewedAt, &l.TTLS,
			&l.SeenAt, &started, &active, &l.IdleStoppedAt); err != nil {
			return nil, err
		}
		l.RunActive = max(started, active)
		out[id] = l
	}
	return out, rows.Err()
}

// cardHolder is a card's holder line and its lease ring, with the
// holder's responsible human for its hover text (R367) and when its hold
// began.
func cardHolder(l *liveClaim, now int64) *api.CardHolder {
	h := &api.CardHolder{Actor: l.Handle, HostLabel: l.HostLabel, Responsible: l.Responsible, Human: l.Human, TakenAt: l.TakenAt, ExpiresAt: l.ExpiresAt,
		LeaseS: l.TTLS, NotRenewing: l.notRenewing(now)}
	if guardResponsible.Off() {
		h.Responsible = ""
	}
	return h
}

// assigneeResponsible names each agent assignee of r's responsible humans
// in workspace ws at now (R367): the humans its live connections to ws
// name, those not revoked and not expired, by handle and sorted. An
// assignee with none, a person among them, is left out. Connections list
// their workspaces as JSON, so the workspace is matched here, as the
// arcs approvers' read matches it.
func assigneeResponsible(ctx context.Context, q store.Queryer, ws, now int64, r *row) (map[string][]string, error) {
	by, err := assigneesResponsible(ctx, q, ws, now, []*row{r})
	return by[r.ID], err
}

// assigneesResponsible is assigneeResponsible for each ticket of list, by
// its id, in one read for all of them.
func assigneesResponsible(ctx context.Context, q store.Queryer, ws, now int64, list []*row) (map[string]map[string][]string, error) {
	var ids []string
	seen := map[string]bool{}
	for _, r := range list {
		for _, a := range r.Assignees {
			if !seen[a.ID] {
				seen[a.ID] = true
				ids = append(ids, a.ID)
			}
		}
	}
	if len(ids) == 0 || guardResponsible.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT a.handle, n.workspaces, rh.handle FROM connection n JOIN actor a ON a.id = n.agent_id
		JOIN actor rh ON rh.id = n.responsible_human
		WHERE n.revoked_at IS NULL AND (n.expires_at IS NULL OR n.expires_at > ?) AND n.agent_id IN (`+placeholders(len(ids))+`)`, append([]any{now}, toAny(ids)...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	humans := map[string][]string{}
	for rows.Next() {
		var agent, spaces, human string
		if err := rows.Scan(&agent, &spaces, &human); err != nil {
			return nil, err
		}
		var in []int64
		if json.Unmarshal([]byte(spaces), &in) != nil || !slices.Contains(in, ws) || slices.Contains(humans[agent], human) {
			continue
		}
		humans[agent] = append(humans[agent], human)
	}
	for _, of := range humans {
		sort.Strings(of)
	}
	out := map[string]map[string][]string{}
	for _, r := range list {
		for _, a := range r.Assignees {
			if of := humans[a.Handle]; of != nil {
				if out[r.ID] == nil {
					out[r.ID] = map[string][]string{}
				}
				out[r.ID][a.Handle] = of
			}
		}
	}
	return out, rows.Err()
}

// rowHolder is a list row's short claim values: "me" when session holds
// it, else "other", and "not_renewing" once its holder missed two
// renewals.
func rowHolder(l *liveClaim, session string, now int64) (holder, lease string) {
	holder = api.RowHolderOther
	if session != "" && l.Session == session {
		holder = api.RowHolderMe
	}
	if l.notRenewing(now) {
		lease = api.RowLeaseNotRenewing
	}
	return holder, lease
}

// boardAgents is the Agents strip (R102): each agent holding claims here,
// by handle, with its count, its limit and when it was last seen, at most
// api.AgentRows; count is how many there are when more than are listed.
func boardAgents(held map[string]*liveClaim, cfg *workflow.Config) (agents []api.BoardAgent, count int) {
	type agent struct {
		handle, host    string
		claims          int
		renewed, seenAt int64
	}
	by := map[string]*agent{}
	for _, l := range held {
		if l.Human {
			continue
		}
		a := by[l.ActorID]
		if a == nil {
			a = &agent{handle: l.Handle}
			by[l.ActorID] = a
		}
		a.claims++
		if l.RenewedAt >= a.renewed {
			a.renewed, a.host = l.RenewedAt, l.HostLabel
		}
		a.seenAt = max(a.seenAt, l.SeenAt, l.RenewedAt)
	}
	list := make([]*agent, 0, len(by))
	for _, a := range by {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].handle < list[j].handle })
	limits := cfg.ClaimLimits()
	for _, a := range list {
		if len(agents) == api.AgentRows {
			return agents, len(list)
		}
		b := api.BoardAgent{Actor: a.handle, HostLabel: a.host, Claims: api.CountText(a.claims), LastSeenAt: a.seenAt}
		if n := limits.Agents[a.handle]; n > 0 {
			b.Limit = api.CountText(n)
		}
		fitAgent(&b)
		agents = append(agents, b)
	}
	return agents, 0
}
