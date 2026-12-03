package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// GoesToCheck checks each decision kind's goes_to against the workspace's
// members (R407): what a raise asks of an addressee, config.change asks
// of each entry. internal/app registers decision.GoesToProblems, since
// neither package may import the other.
type GoesToCheck func(ctx context.Context, q store.Queryer, ws int64, cfg workflow.Config) ([]problem.Violation, error)

var goesToCheck atomic.Pointer[GoesToCheck]

// UseGoesToCheck registers the goes_to check; nil removes it.
func UseGoesToCheck(fn GoesToCheck) {
	if fn == nil {
		goesToCheck.Store(nil)
		return
	}
	goesToCheck.Store(&fn)
}

// The authority checks that read the workspace's rows (design 8; appendix
// A6; slice 2b plan, section 4 and ruling 11): a config change keeps a
// human who can answer each human-only decision kind and keeps every kind
// a decision has; a member change keeps a human who can answer each
// human-only kind (422 no_eligible_answerer).

// answerers lists the workspace's humans who could answer a decision: an
// active account, access other than viewer. A member change is judged on
// the list as it would leave it: without the actor skip, and with the
// labels and access of change applied to it.
func answerers(ctx context.Context, q store.Queryer, ws int64, skip string, change func(id string, access string, labels []string) (string, []string)) ([]workflow.Answerer, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.handle, m.access, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.kind = 'human' AND p.disabled_at IS NULL ORDER BY p.handle`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []workflow.Answerer
	for rows.Next() {
		var id, handle, access, raw string
		if err := rows.Scan(&id, &handle, &access, &raw); err != nil {
			return nil, err
		}
		if id == skip {
			continue
		}
		var labels []string
		if err := json.Unmarshal([]byte(raw), &labels); err != nil {
			return nil, fmt.Errorf("membership role_labels: %w", err)
		}
		if change != nil {
			access, labels = change(id, access, labels)
		}
		if access == AccessViewer {
			continue
		}
		out = append(out, workflow.Answerer{Handle: handle, Labels: labels})
	}
	return out, rows.Err()
}

// kindsInUse lists the decision kinds the workspace's decisions have.
func kindsInUse(ctx context.Context, q store.Queryer, ws int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT kind FROM decision WHERE workspace_id = ? ORDER BY kind", ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// authorityProblems are config.change's checks of a config's authority
// against the workspace's rows.
func authorityProblems(ctx context.Context, q store.Queryer, ws int64, cfg workflow.Config) ([]problem.Violation, error) {
	humans, err := answerers(ctx, q, ws, "", nil)
	if err != nil {
		return nil, err
	}
	used, err := kindsInUse(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	return workflow.AuthorityProblems(cfg, humans, used), nil
}

// lastAnswerer refuses a member change that would leave a human-only
// decision kind with no human who can answer it (422 no_eligible_answerer;
// slice 2b plan, ruling 11). who_can names the admins who can grant a
// role.
func lastAnswerer(c *core.Cmd, what string, skip string, change func(id, access string, labels []string) (string, []string)) (*problem.Problem, error) {
	var raw string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT config FROM workspace WHERE id = ?", c.WS).Scan(&raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %s: config: %w", c.WSKey, err)
	}
	before, err := answerers(c.Ctx, c.Q, c.WS, "", nil)
	if err != nil {
		return nil, err
	}
	after, err := answerers(c.Ctx, c.Q, c.WS, skip, change)
	if err != nil {
		return nil, err
	}
	was := map[string]bool{}
	for _, k := range workflow.UnanswerableKinds(&cfg, before) {
		was[k] = true
	}
	var lost []string
	for _, k := range workflow.UnanswerableKinds(&cfg, after) {
		if !was[k] {
			lost = append(lost, k)
		}
	}
	if len(lost) == 0 {
		return nil, nil
	}
	var roles []string
	for _, k := range lost {
		kk, _, _ := cfg.DecisionKindByName(k)
		roles = append(roles, kk.Roles...)
	}
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}})
	p := problem.New(problem.CodeNoEligibleAnswerer, fmt.Sprintf("%s would leave no human in %s who can answer the human-only kind %s, which needs role %s.",
		what, c.WSKey, quoteList(lost), strings.Join(uniqStrings(roles), " or ")), "Give another human the role first; ask someone named in who_can.")
	p.WhoCan = &who
	return p.With("kinds", lost), nil
}

func quoteList(list []string) string {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(q, " and ")
}

func uniqStrings(list []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
