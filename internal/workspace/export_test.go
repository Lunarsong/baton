package workspace

import (
	"context"
	"errors"

	"baton/internal/store"
)

// CheckOnly runs every rows-against-events check of the package on the
// workspaces keep accepts: a test world built by apitest.New inserts PA's
// and PB's rows without events, so a test checks the workspaces it made
// through the operations.
func CheckOnly(ctx context.Context, q store.Queryer, keep func(ws int64) bool) error {
	return errors.Join(checkCreated(ctx, q, keep), replayConfigs(ctx, q, keep), replayMembers(ctx, q, keep))
}
