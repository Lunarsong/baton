package core

import (
	"context"

	"baton/internal/problem"
)

// RefusalRecorder records a refused write after it rolls back, outside the
// command: the workspace, the actor, the idempotency key when one was sent,
// and the refusal (find-step plan, section 4; R414). ticket's records a
// possible_duplicate refusal as an agent_check row.
type RefusalRecorder func(ctx context.Context, ws int64, actor *Actor, key string, p *problem.Problem)

var refusalRecorder RefusalRecorder

// UseRefusalRecorder registers the refusal recorder; app.New refuses to
// start without one (R33).
func UseRefusalRecorder(f func(ctx context.Context, ws int64, actor *Actor, key string, p *problem.Problem)) {
	refusalRecorder = f
}

// RefusalRecorderSet says a refusal recorder is registered.
func RefusalRecorderSet() bool { return refusalRecorder != nil }
