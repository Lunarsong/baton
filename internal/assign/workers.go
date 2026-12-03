package assign

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// kept is one ranked ticket the pick reads: score at least the workspace's
// possible band.
type kept struct {
	id, key string
	score   int
}

// keptRows maps the ranking's ticket rows at or over possible to their
// ids, in rank order. Arcs and design documents are left out, as the find
// check leaves them out: nobody is assigned one from the board.
func keptRows(ctx context.Context, q store.Queryer, ws int64, rows []api.SimilarRow, possible int) ([]kept, error) {
	var out []kept
	var nums []any
	for _, r := range rows {
		if r.Kind != api.SimilarKindTicket || r.Score < possible {
			continue
		}
		i := strings.LastIndexByte(r.Key, '-')
		n, err := strconv.ParseInt(r.Key[i+1:], 10, 64)
		if err != nil {
			continue
		}
		out = append(out, kept{key: r.Key, score: r.Score})
		nums = append(nums, n)
	}
	if len(out) == 0 {
		return nil, nil
	}
	ids := map[int64]string{}
	err := each(ctx, q, `SELECT number, id FROM ticket WHERE workspace_id = ? AND number IN (`+marks(len(nums))+`)`,
		append([]any{ws}, nums...), func(r *sql.Rows) error {
			var n int64
			var id string
			if err := r.Scan(&n, &id); err != nil {
				return err
			}
			ids[n] = id
			return nil
		})
	for i := range out {
		out[i].id = ids[nums[i].(int64)]
	}
	return out, err
}

// workersOf joins kept tickets to the agents who worked on them, one query
// per table: the agents holding any claim (ended or not), the authors of
// hand-offs, and the current agent assignees. An assignee whose only tie
// is an uncleared automatic pick has not worked on the ticket: the pick
// never feeds itself. It returns each agent's tickets by actor id.
func workersOf(ctx context.Context, q store.Queryer, ws int64, ks []kept) (map[string][]int, error) {
	idx := map[string]int{}
	var ids []any
	for i, k := range ks {
		idx[k.id] = i
		ids = append(ids, k.id)
	}
	in := marks(len(ks))
	selfFeed := ` AND NOT EXISTS (SELECT 1 FROM ticket_auto_assign r WHERE r.ticket_id = a.ticket_id AND r.to_actor_id = a.actor_id
		AND r.cleared_at IS NULL)`
	if guardAssignSelfFeed.Off() {
		selfFeed = ""
	}
	by := map[string]map[int]bool{}
	for _, t := range []struct {
		query string
		head  []any
	}{
		{`SELECT ticket_id, actor_id FROM claim WHERE workspace_id = ? AND human = ? AND ticket_id IN (` + in + `)`, []any{ws, false}},
		{`SELECT ticket_id, author_id FROM entry WHERE workspace_id = ? AND type = 'handoff' AND author_kind = ? AND ticket_id IN (` + in + `)`,
			[]any{ws, "agent"}},
		{`SELECT a.ticket_id, a.actor_id FROM ticket_assignee a JOIN actor x ON x.id = a.actor_id AND x.kind = ?
			WHERE a.workspace_id = ? AND a.ticket_id IN (` + in + `)` + selfFeed, []any{"agent", ws}},
	} {
		err := each(ctx, q, t.query, append(t.head, ids...), func(r *sql.Rows) error {
			var tid, aid string
			if err := r.Scan(&tid, &aid); err != nil {
				return err
			}
			if by[aid] == nil {
				by[aid] = map[int]bool{}
			}
			by[aid][idx[tid]] = true
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	out := make(map[string][]int, len(by))
	for aid, set := range by {
		for i := range set {
			out[aid] = append(out[aid], i)
		}
		slices.Sort(out[aid])
	}
	return out, nil
}

// member is what eligibility reads of a worker.
type member struct {
	handle   string
	disabled bool
	agent    bool // an agent member of the workspace
	roles    []string
	started  int64 // its newest session's start
}

// members reads the workers' memberships in ws, their newest sessions,
// and their handles. A worker no longer a member reads as not an agent
// member.
func members(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]*member, error) {
	out := map[string]*member{}
	in, args := marks(len(ids)), make([]any, 0, len(ids)+1)
	scope := " AND m.workspace_id = ?"
	if guardAssignScope.Off() {
		scope = ""
	} else {
		args = append(args, ws)
	}
	for _, id := range ids {
		args = append(args, id)
	}
	err := each(ctx, q, `SELECT a.id, a.handle, a.disabled_at, m.access, m.role_labels FROM actor a
		LEFT JOIN membership m ON m.actor_id = a.id`+scope+` WHERE a.id IN (`+in+`) ORDER BY a.id, m.workspace_id`, args,
		func(r *sql.Rows) error {
			var id, handle string
			var disabled sql.NullInt64
			var access, roles sql.NullString
			if err := r.Scan(&id, &handle, &disabled, &access, &roles); err != nil {
				return err
			}
			m := out[id]
			if m == nil {
				m = &member{handle: handle, disabled: disabled.Valid}
				out[id] = m
			}
			if !m.agent && access.String == "agent" {
				m.agent = true
				if err := json.Unmarshal([]byte(roles.String), &m.roles); err != nil {
					return err
				}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT actor_id, MAX(started_at) FROM session WHERE actor_id IN (`+in+`) GROUP BY actor_id`, args[len(args)-len(ids):],
		func(r *sql.Rows) error {
			var id string
			var at sql.NullInt64
			if err := r.Scan(&id, &at); err != nil {
				return err
			}
			if m := out[id]; m != nil {
				m.started = at.Int64
			}
			return nil
		})
	return out, err
}

// load is the workers' live claims and their open assigned tickets, by
// actor id.
func load(ctx context.Context, q store.Queryer, ws, now int64, cfg *workflow.Config, ids []string) (claims, open map[string]int, err error) {
	claims, open = map[string]int{}, map[string]int{}
	in := marks(len(ids))
	args := []any{ws, now, now}
	for _, id := range ids {
		args = append(args, id)
	}
	count := func(into map[string]int) func(*sql.Rows) error {
		return func(r *sql.Rows) error {
			var id string
			var n int
			if err := r.Scan(&id, &n); err != nil {
				return err
			}
			into[id] = n
			return nil
		}
	}
	if err = each(ctx, q, `SELECT c.actor_id, COUNT(*) FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ?
		AND c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ? AND c.actor_id IN (`+in+`)
		GROUP BY c.actor_id`, args, count(claims)); err != nil {
		return nil, nil, err
	}
	states := openStates(cfg)
	off := cfg.OffBoardTypes()
	oargs := []any{ws}
	for _, s := range states {
		oargs = append(oargs, s)
	}
	for _, t := range off {
		oargs = append(oargs, t)
	}
	for _, id := range ids {
		oargs = append(oargs, id)
	}
	err = each(ctx, q, `SELECT a.actor_id, COUNT(*) FROM ticket_assignee a JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
		WHERE a.workspace_id = ? AND t.state IN (`+marks(len(states))+`) AND t.type NOT IN (`+marks(len(off))+`)
		AND a.actor_id IN (`+in+`) GROUP BY a.actor_id`, oargs, count(open))
	return claims, open, err
}

// openStates is the workflow's states in the ready and active categories:
// the tickets an agent has in hand or is offered.
func openStates(cfg *workflow.Config) []string {
	out := []string{""}
	for _, s := range cfg.Workflow.States {
		if s.Category == workflow.CategoryReady || s.Category == workflow.CategoryActive {
			out = append(out, s.Name)
		}
	}
	return out
}

// startState is where a ticket of the type is offered: its workflow's
// first ready state, where assign auto files it, else its initial state.
func startState(cfg *workflow.Config) string {
	for _, s := range cfg.Workflow.States {
		if s.Category == workflow.CategoryReady {
			return s.Name
		}
	}
	return cfg.Workflow.Initial
}

// outOf is why m may not be picked for a ticket of the type cfg reads,
// offered in state, in
// order: disabled (or no longer an agent member), its role, away, its
// claim limit, its open tickets; "" when it may be.
func outOf(m *member, cfg *workflow.Config, state string, now int64, claims, open int) string {
	limit := cfg.ClaimLimits().Agents[m.handle]
	switch {
	case m.disabled || !m.agent:
		return api.AssignDetailDisabled
	case !ticket.AgentMayStart(cfg, state, m.roles):
		return api.AssignDetailRole
	case m.started < now-recentMs:
		return api.AssignDetailAway
	case limit > 0 && claims >= limit:
		return api.AssignDetailClaims
	case open >= openCap:
		return api.AssignDetailOpen
	}
	return ""
}

func marks(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func each(ctx context.Context, q store.Queryer, query string, args []any, f func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := f(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
