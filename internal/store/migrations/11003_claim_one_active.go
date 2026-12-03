package migrations

import (
	"context"
	"database/sql"

	"baton/internal/guard"
)

var claimUnique = guard.Declare("claim_unique_index",
	"no unique index on a ticket's active claim: only the lock keeps one active claim per ticket")

// I5 (slice 3 plan, section 4): at most one active claim per ticket, by
// the workspace lock under which claim.take reads the live claim, and by
// this partial unique index, each alone sufficient. It is a Go migration so
// that a guard case can leave it out and show the lock alone holds.
func init() { registerWithDown(11003, claimOneActiveUp, claimOneActiveDown) }

func claimOneActiveUp(ctx context.Context, tx *sql.Tx, _ Engine) error {
	if claimUnique.Off() {
		return nil
	}
	_, err := tx.ExecContext(ctx, `CREATE UNIQUE INDEX claim_one_active ON claim (workspace_id, ticket_id) WHERE state = 'active'`)
	return err
}

func claimOneActiveDown(ctx context.Context, tx *sql.Tx, _ Engine) error {
	_, err := tx.ExecContext(ctx, `DROP INDEX IF EXISTS claim_one_active`)
	return err
}
