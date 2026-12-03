// Package migrations holds Baton's schema: SQL files both engines share, and
// Go migrations for the dialect DDL (the event triggers), which goose runs in
// number order with the SQL files.
//
// Numbers are reserved per work package, so parallel additions never
// collide: 00001 to 00999 the foundation, 01000 to 01999 identity, 02000 to
// 02999 workspaces and workflow, 03000 to 03999 tickets, 04000 to 04999 the
// feed. A Go migration registers itself from its own file's init, so adding
// one edits no shared file.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"sync"

	"github.com/pressly/goose/v3"
)

// SQL holds the shared SQL migrations.
//
//go:embed *.sql
var SQL embed.FS

// Engine names the database a Go migration runs on: "sqlite" or "postgres".
type Engine string

// GoFunc is a Go migration's body, run in the migration's transaction.
type GoFunc func(ctx context.Context, tx *sql.Tx, engine Engine) error

var (
	mu      sync.Mutex
	goUps   = map[int64]GoFunc{}
	goDowns = map[int64]GoFunc{}
)

// register adds a Go migration; a version registered twice panics at start.
func register(version int64, up GoFunc) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := goUps[version]; dup {
		panic(fmt.Sprintf("migrations: Go migration %05d registered twice", version))
	}
	goUps[version] = up
}

// registerWithDown adds a Go migration that can be undone, as register
// does.
func registerWithDown(version int64, up, down GoFunc) {
	register(version, up)
	mu.Lock()
	defer mu.Unlock()
	goDowns[version] = down
}

// Go returns the Go migrations for one engine, in version order.
func Go(engine Engine) []*goose.Migration {
	mu.Lock()
	defer mu.Unlock()
	versions := make([]int64, 0, len(goUps))
	for v := range goUps {
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })
	out := make([]*goose.Migration, 0, len(versions))
	for _, v := range versions {
		up := goUps[v]
		var down *goose.GoFunc
		if d := goDowns[v]; d != nil {
			down = &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error { return d(ctx, tx, engine) }}
		}
		out = append(out, goose.NewGoMigration(v, &goose.GoFunc{
			RunTx: func(ctx context.Context, tx *sql.Tx) error { return up(ctx, tx, engine) },
		}, down))
	}
	return out
}
