package assign

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/problem"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Suggest is the board's pick for a new ticket's text, signals and type,
// or for an existing ticket (for), at now: it ranks the workspace's
// tickets, open and closed, keeps those at or over the possible band,
// joins them to the agents who worked on them, leaves out the agents that
// may not be picked, and applies the rule (judge). It returns the
// ranking's as_of_seq.
func Suggest(ctx context.Context, q store.Queryer, ws, now int64, b api.AssigneeSuggestBody) (api.AssignedView, int64, error) {
	cfg, typ, err := typeOf(ctx, q, ws, b)
	if err != nil {
		return api.AssignedView{}, 0, err
	}
	ks, asOf, err := ranked(ctx, q, ws, cfg, b)
	if err != nil {
		return api.AssignedView{}, 0, err
	}
	v, err := judge(ctx, q, ws, now, cfg, typ, "", ks)
	return v, asOf, err
}

// typeOf reads the workspace's config and the type a suggestion is for:
// for's own, else the body's, else the config's first; a ticket or type
// the workspace does not have is 422 invalid_reference.
func typeOf(ctx context.Context, q store.Queryer, ws int64, b api.AssigneeSuggestBody) (*workflow.Config, string, error) {
	cfg, err := loadConfig(ctx, q, ws)
	if err != nil {
		return nil, "", err
	}
	typ := b.Type
	if b.For != "" {
		ref, err := ticket.ReadRef(ctx, q, ws, b.For)
		if err != nil {
			return nil, "", problem.InvalidReference(fmt.Sprintf("for names %s, which is not a ticket of this workspace.", b.For),
				"Name a ticket of this workspace, or send a new ticket's text and signals instead.")
		}
		typ = ref.Type
	}
	if typ == "" && len(cfg.Types) > 0 {
		typ = cfg.Types[0]
	}
	if !slices.Contains(cfg.Types, typ) && typ != cfg.ArcType() && typ != cfg.DesignType() {
		return nil, "", problem.InvalidReference(fmt.Sprintf("type names %s, which is not one of this workspace's types.", typ),
			"Name one of the config's types: "+strings.Join(cfg.Types, ", ")+".")
	}
	return cfg, typ, nil
}

// ranked is the ranking a pick reads: the tickets at or over the possible
// band, most similar first, and the ranking's as_of_seq.
func ranked(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, b api.AssigneeSuggestBody) ([]kept, int64, error) {
	rows, asOf, err := similar.Rank(ctx, q, ws, query(b))
	if err != nil {
		return nil, 0, err
	}
	ks, err := keptRows(ctx, q, ws, rows, cfg.SimilarSettings().Possible)
	return ks, asOf, err
}

// judge is the pick from kept tickets, for a ticket of type typ offered in
// state ("" for the type's start state): the agents who worked on them,
// their eligibility read now, and the rule. ticket.create's pick runs it
// again under the lock on what it ranked before, so a pick no longer
// eligible takes the reason that now applies.
func judge(ctx context.Context, q store.Queryer, ws, now int64, cfg *workflow.Config, typ, state string, ks []kept) (api.AssignedView, error) {
	if len(ks) == 0 {
		return api.AssignedView{Reason: api.AssignNoHistory}, nil
	}
	// Similar tickets that no agent has worked on are no history either,
	// said truthfully: unworked.
	unworked := api.AssignedView{Reason: api.AssignNoHistory, Detail: api.AssignDetailUnworked}
	by, err := workersOf(ctx, q, ws, ks)
	if err != nil || len(by) == 0 {
		return unworked, err
	}
	ids := make([]string, 0, len(by))
	for id := range by {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ms, err := members(ctx, q, ws, ids)
	if err != nil {
		return api.AssignedView{}, err
	}
	claims, open, err := load(ctx, q, ws, now, cfg, ids)
	if err != nil {
		return api.AssignedView{}, err
	}
	forType := cfg.ForType(typ)
	if state == "" {
		state = startState(forType)
	}
	var workers []worker
	for _, id := range ids {
		m := ms[id]
		if m == nil {
			continue // not an agent's id: the joins name agents only
		}
		w := worker{handle: m.handle, out: outOf(m, forType, state, now, claims[id], open[id])}
		for _, i := range by[id] {
			w.score += ks[i].score
			w.keys = append(w.keys, ks[i].key)
		}
		workers = append(workers, w)
	}
	rank(workers)
	if len(workers) == 0 {
		return unworked, nil
	}
	return decide(workers), nil
}

// query is the ranking a suggestion reads: every ticket, open or closed,
// at most 20.
func query(b api.AssigneeSuggestBody) api.SimilarQuery {
	return api.SimilarQuery{Text: b.Text, Paths: b.Paths, Error: b.Error, Tests: b.Tests, Commits: b.Commits,
		Labels: b.Labels, For: b.For, State: "all", Limit: 20}
}

// loadConfig reads a workspace's config.
func loadConfig(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, fmt.Errorf("workspace %d: %w", ws, err)
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}
