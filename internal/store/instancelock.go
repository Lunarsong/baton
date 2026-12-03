package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"baton/internal/guard"
)

var instanceLock = guard.Declare("instance_lock", "take no instance lock before migrating and serving")

// ErrInstanceLocked is returned by Open when another process holds the
// database's instance lock (I22, G2).
var ErrInstanceLocked = errors.New("another Baton process holds this database's instance lock")

// instanceLockKey is the PostgreSQL advisory lock key ("baton" in ASCII).
// Advisory lock keys are scoped to the current database.
const instanceLockKey = 0x6261746f6e

// lockApp prefixes the application_name of the connection holding the
// advisory lock; the rest names the holder.
const lockApp = "baton instance lock: "

// unlockTimeout bounds the explicit unlock when the lock is released, so a
// server that has stopped answering cannot hold up a shutdown. It is its own
// bound, not Options.LockTimeout, which is the budget for taking locks.
const unlockTimeout = 5 * time.Second

// lockInstance takes the exclusive instance lock before migrating or serving,
// and returns a function that releases it. On SQLite it is an exclusive lock
// on a file beside the database; on PostgreSQL a session advisory lock held
// by a dedicated connection. Without it, two servers started on a fresh
// database race the migrations: goose reads the version outside its
// migration transaction. A refused start names the holder.
func lockInstance(ctx context.Context, o Options) (func(), error) {
	if instanceLock.Off() {
		return func() {}, nil
	}
	holder := hostAndPID()
	switch o.Engine {
	case SQLite:
		return lockFile(o.DSN+".lock", holder)
	case Postgres:
		cfg, err := pgx.ParseConfig(o.DSN)
		if err != nil {
			return nil, err
		}
		if cfg.RuntimeParams == nil {
			cfg.RuntimeParams = map[string]string{}
		}
		cfg.RuntimeParams["application_name"] = truncate(lockApp+holder, 63)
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
			var who string
			_ = conn.QueryRow(ctx, `SELECT a.application_name FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
				WHERE l.locktype = 'advisory' AND l.granted AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
				AND (l.classid::bigint << 32 | l.objid::bigint) = $1 LIMIT 1`, int64(instanceLockKey)).Scan(&who)
			conn.Close(ctx)
			if len(who) > len(lockApp) && who[:len(lockApp)] == lockApp {
				return nil, fmt.Errorf("%w (held by %s)", ErrInstanceLocked, who[len(lockApp):])
			}
			return nil, ErrInstanceLocked
		}
		// The release unlocks before it closes. The server drops a session's
		// advisory locks only when its backend exits, after the socket has
		// closed, so a start right after a bare close (`baton migrate`, then
		// `baton serve`) could still find the lock held. A failed unlock still
		// closes, and the server then drops the lock as the backend exits.
		return func() {
			uctx, cancel := context.WithTimeout(context.Background(), unlockTimeout)
			defer cancel()
			_, _ = conn.Exec(uctx, "SELECT pg_advisory_unlock($1)", int64(instanceLockKey))
			conn.Close(context.Background())
		}, nil
	}
	return nil, fmt.Errorf("unknown engine %q", o.Engine)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
