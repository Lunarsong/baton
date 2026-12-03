package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"baton/spike/internal/guard"
)

// ErrInstanceLocked is returned by Open when another server holds the
// database's instance lock.
var ErrInstanceLocked = errors.New("another server process holds this database's instance lock")

// instanceLockKey is the PostgreSQL advisory lock key ("baton" in ASCII).
// Advisory lock keys are scoped to the current database.
const instanceLockKey = 0x6261746f6e

// lockInstance takes the exclusive instance lock (design I22, appendix G2)
// before migrating or serving, and returns a function that releases it. On
// SQLite it is an exclusive lock on a file beside the database; on
// PostgreSQL a session advisory lock held by a dedicated connection. Without
// it, two servers started on a fresh database race the migrations: goose
// reads the version outside its migration transaction.
func lockInstance(ctx context.Context, o Options) (func(), error) {
	if guard.Off("instance_lock") {
		return func() {}, nil
	}
	switch o.Engine {
	case SQLite:
		return lockFile(o.DSN + ".lock")
	case Postgres:
		cfg, err := pgx.ParseConfig(o.DSN)
		if err != nil {
			return nil, err
		}
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			return nil, err
		}
		var got bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", int64(instanceLockKey)).Scan(&got); err != nil {
			conn.Close(ctx)
			return nil, err
		}
		if !got {
			conn.Close(ctx)
			return nil, ErrInstanceLocked
		}
		return func() { conn.Close(context.Background()) }, nil
	}
	return nil, fmt.Errorf("unknown engine %q", o.Engine)
}
