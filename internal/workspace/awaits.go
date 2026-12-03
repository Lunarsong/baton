package workspace

import (
	"context"
	"encoding/json"
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardNoExitNamed = guard.Declare("approval_no_exit_named",
	"baton migrate names no workspace whose state awaits a person with no approving edge out, so the upgrade's audit fails with no word of what to fix")

// AwaitsHuman is the way config.change turns awaits_human on or off for an
// occupied state (slice 2c plan, ruling 28; slice 2d plan, section 4 and
// ruling 9): on adds an approval wait for each ticket in state, off
// cancels them, in command c, by the admin, and it returns the waits it
// added and cancelled. The wait package provides it and internal/app
// registers it here, so neither package imports the other.
type AwaitsHuman func(c *core.Cmd, state string, on bool) (added, cancelled []string, err error)

var awaitsHuman atomic.Pointer[AwaitsHuman]

// UseAwaitsHuman registers a; internal/app calls it with the wait
// package's. A nil a removes it.
func UseAwaitsHuman(a func(c *core.Cmd, state string, on bool) (added, cancelled []string, err error)) {
	if a == nil {
		awaitsHuman.Store(nil)
		return
	}
	f := AwaitsHuman(a)
	awaitsHuman.Store(&f)
}

// AwaitsHumanHook returns the registered function, or nil when there is
// none.
func AwaitsHumanHook() AwaitsHuman {
	p := awaitsHuman.Load()
	if p == nil {
		return nil
	}
	return *p
}

// NoExit is a state that awaits a human with no approving edge out
// (approval_no_exit): the approval waits of its tickets could never be
// approved. A config made before slice 2c may hold one, since only 2c's
// config.change refuses it.
type NoExit struct {
	Workspace, State string
}

// NoExitFix is what an admin does about a NoExit, as baton migrate and
// baton audit verify say it.
const NoExitFix = "give the state a human-only edge out, to approve or reject, with config.change"

// NoExitFixBeforeMigrating is NoExitFix as baton migrate --plan says it
// while 08000 is pending: until then config.change still turns
// awaits_human off for a state that holds tickets.
const NoExitFixBeforeMigrating = NoExitFix + "; before migrating, turning its awaits_human off also does"

// ApprovalNoExits names each state that awaits a human with no approving
// edge out, in every workspace's stored config, by workspace key: baton
// migrate reports them before and after migration 08006 gives their
// tickets approval waits. It reads only the workspace table's key and
// config, which every migration since the first holds. A config that does
// not decode is left to baton audit verify.
func ApprovalNoExits(ctx context.Context, q store.Queryer) ([]NoExit, error) {
	if guardNoExitNamed.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT key, config FROM workspace ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NoExit
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var cfg workflow.Config
		if json.Unmarshal([]byte(raw), &cfg) != nil {
			continue
		}
		for _, s := range cfg.Workflow.States {
			if s.OpensApproval() && len(cfg.ApprovingEdges(s.Name)) == 0 {
				out = append(out, NoExit{Workspace: key, State: s.Name})
			}
		}
	}
	return out, rows.Err()
}
