package identity

import (
	"encoding/json"
	"fmt"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/workflow"
)

// agentRules is session.start's agent_rules list for an agent (R297,
// R298, R299): each acting workspace's rules, by workspace key, within
// api.AgentRulesBudget bytes. Every workspace with rules is listed cut,
// with a fix naming config.get, which gives them whole; then, in key
// order, each takes its rules whole where the list still fits. At the
// schema's 50 workspaces of 10-character keys the cut list is about
// 5.4 KB. A workspace with no rules is left out.
func agentRules(c *core.Cmd, roles map[int64]string, all map[int64]workspace) ([]api.SessionAgentRules, error) {
	ids := make([]int64, 0, len(roles))
	for id := range roles {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return all[ids[i]].Key < all[ids[j]].Key })
	var out []api.SessionAgentRules
	var rules []string
	var byReview []bool
	for _, id := range ids {
		var raw string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT config FROM workspace WHERE id = ?", id).Scan(&raw); err != nil {
			return nil, err
		}
		var cfg struct {
			AgentRules      string `json:"agent_rules"`
			ApproveByReview *struct {
				On bool `json:"on"`
			} `json:"approve_by_review"`
		}
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, fmt.Errorf("workspace %d: config: %w", id, err)
		}
		on := cfg.ApproveByReview != nil && cfg.ApproveByReview.On
		if cfg.AgentRules == "" && !on {
			continue
		}
		key := all[id].Key
		out = append(out, api.SessionAgentRules{Workspace: key, Cut: true,
			Fix: fmt.Sprintf("baton call config.get ws=%s gives its agent_rules whole", key)})
		rules = append(rules, cfg.AgentRules)
		byReview = append(byReview, on)
	}
	for i := range out {
		cut := out[i]
		out[i] = api.SessionAgentRules{Workspace: cut.Workspace, Rules: rules[i]}
		if byReview[i] {
			out[i].ApproveByReview = workflow.ApproveByReviewRules
		}
		if core.EncodedLen(out) > api.AgentRulesBudget {
			out[i] = cut
		}
	}
	return out, nil
}
