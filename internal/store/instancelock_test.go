package store_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"baton/internal/store"
	"baton/internal/testenv"
)

// A released instance lock is free at once (I22, G2): `baton migrate` and
// then `baton serve` on PostgreSQL must not find the migrate's lock still
// held. 200 rounds: take the lock, release it, and try it straight away from
// another connection, already open; every try must succeed.
func TestInstanceLockFreeOnRelease(t *testing.T) {
	const rounds = 200
	dsn := testenv.DSN(t, store.Postgres)
	probe, err := pgx.Connect(ctx, dsn)
	must(t, err)
	defer probe.Close(ctx)
	try := func() bool {
		var got bool
		must(t, probe.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", int64(store.InstanceLockKey)).Scan(&got))
		return got
	}
	held := 0
	for i := 0; i < rounds; i++ {
		release, err := store.LockInstance(ctx, store.Options{Engine: store.Postgres, DSN: dsn})
		if err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		release()
		if !try() {
			held++
			// Wait for the old session to end, so the next round starts free.
			deadline := time.Now().Add(5 * time.Second)
			for !try() {
				if time.Now().After(deadline) {
					t.Fatalf("round %d: the lock is still held 5 s after its release", i)
				}
				time.Sleep(time.Millisecond)
			}
		}
		var freed bool
		must(t, probe.QueryRow(ctx, "SELECT pg_advisory_unlock($1)", int64(store.InstanceLockKey)).Scan(&freed))
		if !freed {
			t.Fatalf("round %d: the probe could not release the lock it took", i)
		}
	}
	if held > 0 {
		t.Errorf("%d of %d tries found the lock still held right after its release", held, rounds)
	}
}
