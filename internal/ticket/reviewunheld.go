package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// guardReviewUnheld is BAT-167's guard.
var guardReviewUnheld = guard.Declare("review_unheld",
	"A ticket in a review state whose roles no member able to submit the review holds says so in its flags")

// OwnWork names, by id, the actors that wrote or held ticket id, of type
// typ, since its work began under its type's workflow in cfg, and before
// its review began (a claim taken, or a change made, at or before it):
// a review of it is not theirs to give. pickup reads it through the hook
// app sets, so the assignee that did the work gets no assigned record
// for its review, while a reviewer that claims it in review and releases
// it is still owed one (R481), in that review state or a later one, a
// reject back to review included.
func OwnWork(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, typ, id string) (map[string]bool, error) {
	cfg = cfg.ForType(typ)
	until, err := reviewBegan(ctx, q, ws, cfg, id)
	if err != nil {
		return nil, err
	}
	return writersUntil(ctx, q, ws, cfg, id, until)
}

// reviewBegan is when ticket id's review began: its newest
// ticket.transitioned event that moved it into a review state from a
// state that is not one, by cfg's categories; with none, its entry into
// its current state.
func reviewBegan(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, id string) (int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT at, payload FROM event
		WHERE workspace_id = ? AND object_id = ? AND type || '' = ? ORDER BY seq DESC`, ws, id, EventTransitioned)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	review := func(state string) bool {
		s, ok := cfg.StateByName(state)
		return ok && s.Category == workflow.CategoryReview
	}
	for rows.Next() {
		var at int64
		var payload string
		if err := rows.Scan(&at, &payload); err != nil {
			return 0, err
		}
		var p struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if json.Unmarshal([]byte(payload), &p) == nil && review(p.To) && !review(p.From) {
			return at, nil
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var entered int64
	err = q.QueryRowContext(ctx, `SELECT state_entered_at FROM ticket WHERE workspace_id = ? AND id = ?`, ws, id).Scan(&entered)
	return entered, err
}

// reviewUnheld names the roles the review edges out of ticket tk's state
// name, as at now, when no member able to submit the review holds any of
// them, so its review reaches no one (BAT-167); nil otherwise, and for a
// state that is no review state or whose review edges name no role, which
// falls back (R346, R358). Able is as Review offers a row: a member above
// viewer, not disabled, holding one of the roles; a person, or an agent
// that may submit a review (reviewingAgents); never one that wrote or held
// the ticket since its work began, but an agent where a review edge takes
// a review by another session. The edges' allowed_roles refuse anyone
// else the move, admins too, so only an admin's giving a role reaches it.
func reviewUnheld(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, tk *row, now int64) ([]string, error) {
	if guardReviewUnheld.Off() || tk.Type == cfg.DesignType() {
		return nil, nil
	}
	tcfg := cfg
	if tk.Type == cfg.ArcType() {
		tcfg = cfg.ForType(tk.Type)
	}
	roles := reviewRoles(tcfg)[tk.State]
	if len(roles) == 0 {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.kind, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, ws)
	if err != nil {
		return nil, err
	}
	holders := map[string]string{} // by id, its kind
	for rows.Next() {
		var id, kind, labels string
		if err := rows.Scan(&id, &kind, &labels); err != nil {
			rows.Close()
			return nil, err
		}
		var held []string
		if err := json.Unmarshal([]byte(labels), &held); err != nil {
			rows.Close()
			return nil, fmt.Errorf("membership role_labels: %w", err)
		}
		if slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(held, r) }) {
			holders[id] = kind
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(holders) == 0 {
		return roles, nil
	}
	reviewers, err := reviewingAgents(ctx, q, ws, now)
	if err != nil {
		return nil, err
	}
	wrote, err := writers(ctx, q, ws, tcfg, tk.ID)
	if err != nil {
		return nil, err
	}
	session := bySession(tcfg, tk.State)
	for id, kind := range holders {
		agent := kind == core.KindAgent
		if agent && !reviewers[id] {
			continue
		}
		if wrote[id] && (!agent || !session) {
			continue
		}
		return nil, nil
	}
	return roles, nil
}
