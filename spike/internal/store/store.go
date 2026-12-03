// Package store opens the spike's database on SQLite (modernc.org/sqlite, pure
// Go) or PostgreSQL (pgx v5), both under bun, and applies the embedded goose
// migrations.
//
// SQLite gets one writer connection whose transactions begin IMMEDIATE, behind
// a first-come-first-served gate, plus a pool of read-only connections; WAL and
// synchronous=FULL on every connection. PostgreSQL gets a writer pool and a
// separate reader pool, READ COMMITTED, with lock_timeout set to the
// lock-wait limit.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"baton/spike/internal/guard"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Engine names a database engine.
type Engine string

const (
	SQLite   Engine = "sqlite"
	Postgres Engine = "postgres"
)

// Options configure Open.
type Options struct {
	Engine Engine
	// DSN is a file path for SQLite and a URL for PostgreSQL.
	DSN string
	// LockTimeout bounds a wait for the write lock (design 1.3: 5 s).
	LockTimeout time.Duration
	// NonDurable leaves out SQLite's fullfsync on macOS, where fsync does not
	// flush the drive's cache: commits are then about 75 times faster and a
	// power loss may lose the latest of them. For comparison only.
	NonDurable bool
	// ReadConns is the size of the read pool (default 8).
	ReadConns int
	// WriteConns is the PostgreSQL pool size for writers (default 32). It
	// should exceed the number of concurrent writers, so that writers wait on
	// the workspace row lock rather than for a connection. Reads have their
	// own pool, so writers queued on a lock never hold every connection a
	// read needs; writers of other workspaces can still wait for a writer
	// connection once more than WriteConns queue on one workspace.
	WriteConns int
}

// DB holds the writer and reader handles: separate pools on both engines.
type DB struct {
	Engine Engine
	W      *bun.DB
	R      *bun.DB
	// unlock releases the instance lock (I22).
	unlock func()
	// gate admits one write transaction at a time, first come first served
	// (SQLite only). database/sql hands a freed connection to a random waiter,
	// so the single writer connection alone would not queue writers fairly.
	gate chan struct{}
	// connects counts the connections opened to the server (PostgreSQL only).
	connects atomic.Int64
}

// Connects returns how many connections the pool has opened to the server, or
// -1 on SQLite, which opens files rather than server connections.
func (d *DB) Connects() int64 {
	if d.Engine != Postgres {
		return -1
	}
	return d.connects.Load()
}

// AcquireWriter waits, in arrival order, for the right to begin a write
// transaction, until ctx is done. On PostgreSQL it returns at once: writers
// queue on the workspace row lock instead.
func (d *DB) AcquireWriter(ctx context.Context) (release func(), err error) {
	if d.gate == nil {
		return func() {}, nil
	}
	select {
	case d.gate <- struct{}{}:
		return func() { <-d.gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SetLockBudget sets lock_timeout for the rest of a PostgreSQL transaction.
// lock_timeout bounds each lock acquisition attempt, not a statement's whole
// wait: a writer queued behind another waiter waits first on the tuple lock,
// then afresh on the holder's transaction. Only the whole_budget guard's
// test build still uses it; see SetStatementTimeout.
func (d *DB) SetLockBudget(ctx context.Context, tx bun.Tx, remaining time.Duration) error {
	if d.Engine != Postgres || guard.Off("busy_timeout") {
		return nil
	}
	ms := remaining.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	_, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = "+strconv.FormatInt(ms, 10))
	return err
}

// SetStatementTimeout bounds each following statement of a PostgreSQL
// transaction as a whole, every lock wait in it included, until it is set
// again; 0 removes the bound. A statement that runs out is cancelled by the
// server (SQLSTATE 57014, which IsBusy reports), and the connection stays
// usable. It is a no-op on SQLite.
func (d *DB) SetStatementTimeout(ctx context.Context, tx bun.Tx, limit time.Duration) error {
	if d.Engine != Postgres {
		return nil
	}
	ms := limit.Milliseconds()
	if limit > 0 && ms < 1 {
		ms = 1
	}
	_, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout = "+strconv.FormatInt(ms, 10))
	return err
}

// Open opens the database and applies migrations.
func Open(ctx context.Context, o Options) (*DB, error) {
	if o.LockTimeout <= 0 {
		o.LockTimeout = 5 * time.Second
	}
	if o.ReadConns <= 0 {
		o.ReadConns = 8
	}
	if o.WriteConns <= 0 {
		o.WriteConns = 32
	}
	var d *DB
	var err error
	switch o.Engine {
	case SQLite:
		d, err = openSQLite(o)
	case Postgres:
		d, err = openPostgres(o)
	default:
		return nil, fmt.Errorf("unknown engine %q", o.Engine)
	}
	if err != nil {
		return nil, err
	}
	// The instance lock comes before migrating or serving (I22, G2).
	if d.unlock, err = lockInstance(ctx, o); err != nil {
		d.Close()
		return nil, fmt.Errorf("instance lock: %w", err)
	}
	if err := d.migrate(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func sqliteDSN(path string, txlock string, lockTimeout time.Duration, readOnly, nonDurable bool) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout("+strconv.FormatInt(lockTimeout.Milliseconds(), 10)+")")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(FULL)")
	if !nonDurable {
		// On macOS synchronous=FULL calls fsync, which does not flush the
		// drive's cache; F_FULLFSYNC does. Elsewhere these have no effect.
		q.Add("_pragma", "fullfsync(1)")
		q.Add("_pragma", "checkpoint_fullfsync(1)")
	}
	q.Add("_pragma", "foreign_keys(1)")
	if readOnly {
		q.Add("_pragma", "query_only(1)")
	}
	q.Set("_txlock", txlock)
	return path + "?" + q.Encode()
}

func openSQLite(o Options) (*DB, error) {
	txlock, writers := "immediate", 1
	if guard.Off("single_writer") {
		txlock, writers = "deferred", 8
	}
	w, err := sql.Open("sqlite", sqliteDSN(o.DSN, txlock, o.LockTimeout, false, o.NonDurable))
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(writers)
	w.SetMaxIdleConns(writers)
	w.SetConnMaxLifetime(0)
	w.SetConnMaxIdleTime(0)
	r, err := sql.Open("sqlite", sqliteDSN(o.DSN, "deferred", o.LockTimeout, true, o.NonDurable))
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(o.ReadConns)
	r.SetMaxIdleConns(o.ReadConns)
	d := &DB{Engine: SQLite, W: bun.NewDB(w, sqlitedialect.New()), R: bun.NewDB(r, sqlitedialect.New())}
	if !guard.Off("writer_fifo") {
		d.gate = make(chan struct{}, 1)
	}
	return d, nil
}

func openPostgres(o Options) (*DB, error) {
	cfg, err := pgx.ParseConfig(o.DSN)
	if err != nil {
		return nil, err
	}
	// bun formats arguments into the SQL text itself, so every statement is
	// sent without parameters; the simple protocol avoids preparing each one.
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	if !guard.Off("busy_timeout") {
		cfg.RuntimeParams["lock_timeout"] = strconv.FormatInt(o.LockTimeout.Milliseconds(), 10)
	}
	cfg.RuntimeParams["default_transaction_isolation"] = "read committed"
	d := &DB{Engine: Postgres}
	pool := func(n int) *bun.DB {
		sqldb := stdlib.OpenDB(*cfg, stdlib.OptionAfterConnect(func(context.Context, *pgx.Conn) error {
			d.connects.Add(1)
			return nil
		}))
		sqldb.SetMaxOpenConns(n)
		sqldb.SetMaxIdleConns(n)
		return bun.NewDB(sqldb, pgdialect.New())
	}
	if guard.Off("read_pool") { // one pool for both, as before
		d.W = pool(o.WriteConns + o.ReadConns)
		d.R = d.W
		return d, nil
	}
	d.W, d.R = pool(o.WriteConns), pool(o.ReadConns)
	return d, nil
}

func (d *DB) migrate(ctx context.Context) error {
	dialect := goose.DialectSQLite3
	if d.Engine == Postgres {
		dialect = goose.DialectPostgres
	}
	p, err := goose.NewProvider(dialect, d.W.DB, mustSub(migrations, "migrations"))
	if err != nil {
		return err
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if guard.Off("claim_index") {
		if _, err := d.W.ExecContext(ctx, "DROP INDEX claim_one_active"); err != nil {
			return err
		}
	}
	return nil
}

// Close closes both handles, then releases the instance lock.
func (d *DB) Close() error {
	err := d.W.Close()
	if d.R != d.W {
		if e := d.R.Close(); err == nil {
			err = e
		}
	}
	if d.unlock != nil {
		d.unlock()
		d.unlock = nil
	}
	return err
}

// Version returns the engine's version string.
func (d *DB) Version(ctx context.Context) (string, error) {
	var v string
	q := "SELECT sqlite_version()"
	if d.Engine == Postgres {
		q = "SHOW server_version"
	}
	err := d.R.QueryRowContext(ctx, q).Scan(&v)
	return string(d.Engine) + " " + v, err
}

// IsBusy reports whether err is a lock wait that ran out: SQLITE_BUSY on
// SQLite, lock_not_available or query_canceled on PostgreSQL.
func IsBusy(err error) bool {
	var se *sqlite.Error
	if errors.As(err, &se) {
		c := se.Code() & 0xff
		return c == sqlite3.SQLITE_BUSY || c == sqlite3.SQLITE_LOCKED
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code == "55P03" || pe.Code == "57014"
	}
	return false
}

// IsConnLost reports whether err is a lost or unusable database connection:
// database/sql's ErrBadConn, a failed connect, or PostgreSQL's connection
// exception class (08). Before COMMIT nothing was committed, so the command
// may be retried.
func IsConnLost(err error) bool {
	if errors.Is(err, driver.ErrBadConn) {
		return true
	}
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) {
		return true
	}
	var pe *pgconn.PgError
	return errors.As(err, &pe) && strings.HasPrefix(pe.Code, "08")
}

// IsUniqueViolation reports whether err is a unique-constraint failure.
func IsUniqueViolation(err error) bool {
	var se *sqlite.Error
	if errors.As(err, &se) {
		return se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || se.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code == "23505"
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
