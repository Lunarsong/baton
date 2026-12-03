package testenv

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Two sessions that want one template at once build it once: the second
// waits on the template's lock while the first builds, then finds it built,
// as every later test process of a run does.
func TestTemplateBuiltOnce(t *testing.T) {
	admin := NeedPG(t)
	name := scratchDatabases(t, admin, 1)[0]
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var mu sync.Mutex
	builds := 0
	build := func(ctx context.Context, conn *sql.Conn, _, name string) error {
		mu.Lock()
		builds++
		mu.Unlock()
		// Build only once the other session waits on this template's lock.
		for {
			var waiting bool
			if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
				AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
				AND (classid::bigint << 32 | objid::bigint) = $1)`, templateLock(name)).Scan(&waiting); err != nil {
				return fmt.Errorf("no other session waited on the lock: %w", err)
			}
			if waiting {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_, err := conn.ExecContext(ctx, `CREATE DATABASE "`+name+`"`)
		return err
	}
	built, errs := ensureAtOnce(ctx, admin, []string{name, name}, build)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("session %d: %v", i+1, err)
		}
	}
	if builds != 1 || built[0] == built[1] {
		t.Fatalf("%d builds, sessions built %v: want one build", builds, built)
	}
}

// Templates of different names build at once: each build here goes on only
// once the other has started.
func TestTemplatesBuildAtOnce(t *testing.T) {
	admin := NeedPG(t)
	names := scratchDatabases(t, admin, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	started := map[string]chan struct{}{names[0]: make(chan struct{}), names[1]: make(chan struct{})}
	build := func(ctx context.Context, conn *sql.Conn, _, name string) error {
		close(started[name])
		other := names[0]
		if name == other {
			other = names[1]
		}
		select {
		case <-started[other]:
		case <-time.After(5 * time.Second):
			return fmt.Errorf("the build of %s did not start within 5s of this one", other)
		}
		_, err := conn.ExecContext(ctx, `CREATE DATABASE "`+name+`"`)
		return err
	}
	built, errs := ensureAtOnce(ctx, admin, names, build)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("template %d: %v", i+1, err)
		}
	}
	if !built[0] || !built[1] {
		t.Fatalf("templates built: %v, want both", built)
	}
}

// ensureAtOnce calls ensureTemplate for each name at once, each on its own
// connection, as separate test processes do.
func ensureAtOnce(ctx context.Context, admin string, names []string, build func(context.Context, *sql.Conn, string, string) error) ([]bool, []error) {
	built, errs := make([]bool, len(names)), make([]error, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			built[i], errs[i] = ensureTemplate(ctx, admin, name, build)
		}()
	}
	wg.Wait()
	return built, errs
}

// scratchDatabases returns n new database names, dropped at cleanup.
func scratchDatabases(t *testing.T, admin string, n int) []string {
	t.Helper()
	var names []string
	for range n {
		var r [6]byte
		if _, err := rand.Read(r[:]); err != nil {
			t.Fatal(err)
		}
		names = append(names, "lockt_"+hex.EncodeToString(r[:]))
	}
	t.Cleanup(func() {
		db, err := sql.Open("pgx", admin)
		if err != nil {
			t.Error(err)
			return
		}
		defer db.Close()
		for _, name := range names {
			if _, err := db.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`); err != nil {
				t.Error(err)
			}
		}
	})
	return names
}
