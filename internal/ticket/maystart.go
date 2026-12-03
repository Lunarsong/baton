package ticket

import (
	"baton/internal/core"
	"baton/internal/workflow"
)

// AgentMayStart reports whether an agent holding roles may make a move out
// of state into an active state, as the ready list judges who is offered a
// ticket (takerRole). Automatic assignment picks only such an agent.
func AgentMayStart(cfg *workflow.Config, state string, roles []string) bool {
	_, ok := takerRole(cfg, state, &core.Actor{Kind: core.KindAgent}, roles)
	return ok
}
