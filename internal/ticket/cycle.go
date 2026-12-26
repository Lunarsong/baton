package ticket

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/problem"
	"baton/internal/store"
)

// The cycle check (I21; slice 2c plan, section 4): three relations between
// a workspace's tickets, each kept acyclic on its own, under the workspace
// lock at stage 10 of the command that would add an edge: open ticket
// waits (a ticket waits on another), parents (a child names its parent),
// and supersedes with duplicates (a link drawn from the obsolete ticket to
// the canonical one). One combined graph would refuse a parent waiting on
// its children, and only waits block, so the three are checked apart.
// The wait, ticket and link packages each give their relation's edges;
// this file finds the path that would close a cycle, and names it.

// MaxCyclePath is how many keys a dependency_cycle refusal lists of the
// path before counting the rest.
const MaxCyclePath = 20

// Edges gives, for each ticket id asked about, the ids its edges of one
// relation lead to.
type Edges func(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string][]string, error)

// Path finds a path of edges from from to to, breadth first, and returns
// its ticket ids, from and to included; nil when to cannot be reached.
// Adding an edge to → from would then close a cycle.
func Path(ctx context.Context, q store.Queryer, ws int64, from, to string, next Edges) ([]string, error) {
	if from == to {
		return []string{from}, nil
	}
	prev := map[string]string{from: ""}
	frontier := []string{from}
	for len(frontier) > 0 {
		out, err := next(ctx, q, ws, frontier)
		if err != nil {
			return nil, err
		}
		var more []string
		for _, id := range frontier {
			targets := append([]string(nil), out[id]...)
			sort.Strings(targets)
			for _, t := range targets {
				if _, seen := prev[t]; seen {
					continue
				}
				prev[t] = id
				if t == to {
					path := []string{to}
					for at := id; at != ""; at = prev[at] {
						path = append(path, at)
					}
					for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
						path[i], path[j] = path[j], path[i]
					}
					return path, nil
				}
				more = append(more, t)
			}
		}
		frontier = more
	}
	return nil, nil
}

// Keys names tickets of a workspace by key, by id.
func Keys(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, w.key, t.number FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND t.id IN (`+placeholders(len(ids))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, wsKey string
		var n int64
		if err := rows.Scan(&id, &wsKey, &n); err != nil {
			return nil, err
		}
		out[id] = wsKey + "-" + strconv.FormatInt(n, 10)
	}
	return out, rows.Err()
}

// CycleProblem is the 422 dependency_cycle of an edge that would close a
// cycle: what would close it, and the cycle's path by key, the first
// MaxCyclePath listed and the rest counted. fix says how to break it, and
// fixCall, when given, is the call that does.
func CycleProblem(ctx context.Context, q store.Queryer, ws int64, what string, ids []string, fix string, fixCall *problem.FixCall) (*problem.Problem, error) {
	keys, err := Keys(ctx, q, ws, ids)
	if err != nil {
		return nil, err
	}
	path := make([]string, 0, len(ids))
	for _, id := range ids {
		k := keys[id]
		if k == "" {
			k = id
		}
		path = append(path, k)
	}
	path, more := cutPath(path)
	detail := fmt.Sprintf("%s would close a cycle: %s.", what, strings.Join(path, " → "))
	if more > 0 {
		detail = fmt.Sprintf("%s would close a cycle of %d tickets: %s → …", what, len(ids)-1, strings.Join(path, " → "))
	}
	p := problem.DependencyCycle(detail, path, more, fixCall)
	if fix != "" {
		p.Fix = fix
	}
	return p, nil
}

// cutPath is the first MaxCyclePath keys of a path, and how many more it has.
func cutPath(path []string) ([]string, int) {
	if len(path) <= MaxCyclePath {
		return path, 0
	}
	return path[:MaxCyclePath], len(path) - MaxCyclePath
}

// ParentEdges is the parent relation: each ticket to its parent.
func ParentEdges(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT id, parent_id FROM ticket WHERE workspace_id = ? AND parent_id IS NOT NULL AND id IN ("+
		placeholders(len(ids))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent string
		if err := rows.Scan(&id, &parent); err != nil {
			return nil, err
		}
		out[id] = append(out[id], parent)
	}
	return out, rows.Err()
}

// FindCycle reports the first cycle a relation holds among a workspace's
// tickets, as its ids, nil when it holds none: the audit's check that I21
// holds.
func FindCycle(edges map[string][]string) []string {
	const (
		unseen = iota
		onPath
		done
	)
	state := map[string]int{}
	var stack []string
	var found []string
	var visit func(id string) bool
	visit = func(id string) bool {
		state[id] = onPath
		stack = append(stack, id)
		next := append([]string(nil), edges[id]...)
		sort.Strings(next)
		for _, t := range next {
			switch state[t] {
			case onPath:
				for i, s := range stack {
					if s == t {
						found = append(append([]string(nil), stack[i:]...), t)
						return true
					}
				}
			case unseen:
				if visit(t) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = done
		return false
	}
	ids := make([]string, 0, len(edges))
	for id := range edges {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if state[id] == unseen && visit(id) {
			return found
		}
	}
	return nil
}

// ChangedAt is an event's time, sequence number and actor, compact: what a
// row's added or closed names. seq 0 is a row a migration made, by the
// system at at.
func ChangedAt(ctx context.Context, q store.Queryer, ws, seq, at int64) (api.Changed, error) {
	if seq == 0 {
		return api.Changed{At: at, By: api.Actor{Handle: "system", Kind: "system", Credential: "system"}}, nil
	}
	var actor string
	err := q.QueryRowContext(ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", ws, seq).Scan(&at, &actor)
	if err != nil {
		return api.Changed{}, err
	}
	return api.Changed{At: at, Seq: seq, By: eventActor(actor, true)}, nil
}
