// Package store opens Baton's database on SQLite (modernc.org/sqlite, pure Go)
// or PostgreSQL (pgx v5 through database/sql, in its extended protocol, so
// arguments travel as server-side parameters), takes the instance lock and
// applies the migrations.
//
// SQLite gets one writer connection whose transactions begin IMMEDIATE,
// behind a first-come-first-served gate, plus a pool of read-only
// connections; WAL and synchronous=FULL on every connection, and on macOS
// fullfsync and checkpoint_fullfsync, without which a commit there is not
// durable. PostgreSQL gets a writer pool and a separate reader pool, READ
// COMMITTED. The write path bounds each lock wait with statement_timeout
// (SetStatementTimeout); lock_timeout is set to the whole budget as a
// backstop.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"baton/internal/clock"
	"baton/internal/guard"
)

var (
	singleWriter = guard.Declare("single_writer", "SQLite only: a pool of 8 writer connections with deferred transactions")
	writerFIFO   = guard.Declare("writer_fifo", "no first-come-first-served gate in front of SQLite's writer: database/sql hands the connection to a random waiter")
	readMap      = guard.Declare("read_map", "SQLite only: the readers read the database file in pieces of a page, none of it mapped into memory")
	readPool     = guard.Declare("read_pool", "PostgreSQL reads share the writers' pool")
	// BusyTimeout is read by core too: switched off, nothing bounds a
	// write's wait for the lock.
	BusyTimeout = guard.Declare("busy_timeout", "no limit on the lock wait")
)

// Engine names a database engine.
type Engine string

// The two engines.
const (
	SQLite   Engine = "sqlite"
	Postgres Engine = "postgres"
)

// Options configure Open.
type Options struct {
	Engine Engine
	// DSN is a file path for SQLite and a URL for PostgreSQL.
	DSN string
	// LockTimeout is the lock budget (design 1.3: 5 s): SQLite's
	// busy_timeout and PostgreSQL's lock_timeout backstop.
	LockTimeout time.Duration
	// NonDurable leaves out SQLite's fullfsync on macOS. For comparison only.
	NonDurable bool
	// ReadConns is the size of the read pool (default 8).
	ReadConns int
	// MapSize is how many bytes of the SQLite database file each read
	// connection maps into memory (mmap_size); 0 maps none. A page read
	// through the map counts as in use, so a system short of memory keeps
	// it: macOS drops pages read in pieces within seconds, and a Dashboard
	// that reads thousands waits for the disk each time. An error of the
	// disk under a mapped page, or a file cut short, ends the process, where
	// a plain read would answer an error. Each connection has its own map, so
	// the process's resident size counts a page once for each that read it.
	// The writer maps nothing.
	MapSize int64
	// WriteConns is the PostgreSQL writer pool's size (default 32): more
	// than the writers that queue on one workspace, so that writers wait on
	// the row lock rather than for a connection.
	WriteConns int
	// ReadOnly opens the readers only, takes no instance lock and applies no
	// migration: for `baton audit verify` beside a running server.
	ReadOnly bool
	// SkipMigrate takes the instance lock but applies no migration: for
	// `baton migrate --plan`.
	SkipMigrate bool
	// BackupKeep is how many copies of an SQLite database taken before
	// migrating are kept: 0 means DefaultBackupKeep, and a negative value
	// takes none.
	BackupKeep int
	// BackupFreeRatio is the free space a copy needs, as a multiple of the
	// database's size: 0 means DefaultBackupFreeRatio.
	BackupFreeRatio float64
	// Logger is the server's log, for what migrating keeps going past;
	// nil means slog.Default.
	Logger *slog.Logger
}

// Store holds the writer and reader pools, separate on both engines.
type Store struct {
	Engine Engine
	// W is the writer pool: one connection on SQLite.
	W *DB
	// R is the reader pool: read-only connections on SQLite.
	R *DB

	dsn    string
	unlock func()
	// gate admits one write transaction at a time, first come first served
	// (SQLite only): database/sql hands a freed connection to a random
	// waiter, so the single writer connection alone would not queue writers
	// in arrival order.
	gate chan struct{}
	// holds is how long clears have held the writer, which a write's budget
	// leaves out.
	holds holdClock
	// clear bounds a clear beside people (SetClearLimits), and clearSlow
	// says that one was stopped after its hold; clearFailing is since when
	// they fail (SetClearFailing).
	clear        ClearLimits
	clearSlow    atomic.Bool
	clearFailing atomic.Int64
	// connects counts connections opened to the server (PostgreSQL only).
	connects atomic.Int64
	// lockTimeout and nonDurable are Options', for a connection of Warm's.
	lockTimeout time.Duration
	nonDurable  bool
	// backupKeep and backupFreeRatio are Options' backup settings.
	backupKeep      int
	backupFreeRatio float64
	// log is Options' Logger, or slog.Default.
	log *slog.Logger
}

// Open opens the database: the pools, then the instance lock, then the
// migrations, in that order (G2: no migration runs beside a server).
func Open(ctx context.Context, o Options) (*Store, error) {
	if o.LockTimeout <= 0 {
		o.LockTimeout = 5 * time.Second
	}
	if o.ReadConns <= 0 {
		o.ReadConns = 8
	}
	if o.WriteConns <= 0 {
		o.WriteConns = 32
	}
	var s *Store
	var err error
	switch o.Engine {
	case SQLite:
		s, err = openSQLite(o)
	case Postgres:
		s, err = openPostgres(o)
	default:
		return nil, fmt.Errorf("unknown engine %q", o.Engine)
	}
	if err != nil {
		return nil, err
	}
	s.dsn, s.lockTimeout, s.nonDurable = o.DSN, o.LockTimeout, o.NonDurable
	s.backupKeep, s.backupFreeRatio = o.BackupKeep, o.BackupFreeRatio
	if s.log = o.Logger; s.log == nil {
		s.log = slog.Default()
	}
	if s.backupKeep == 0 {
		s.backupKeep = DefaultBackupKeep
	}
	if s.backupFreeRatio <= 0 {
		s.backupFreeRatio = DefaultBackupFreeRatio
	}
	if o.ReadOnly {
		return s, nil
	}
	if s.unlock, err = lockInstance(ctx, o); err != nil {
		s.Close()
		return nil, err
	}
	if o.SkipMigrate {
		return s, nil
	}
	if err := s.Migrate(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// DSN returns the database the store opened.
func (s *Store) DSN() string { return s.dsn }

func sqliteDSN(path, txlock string, lockTimeout time.Duration, readOnly, nonDurable bool, mapSize int64) string {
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
	if mapSize > 0 && !readMap.Off() {
		q.Add("_pragma", "mmap_size("+strconv.FormatInt(mapSize, 10)+")")
	}
	q.Set("_txlock", txlock)
	return path + "?" + q.Encode()
}

func openSQLite(o Options) (*Store, error) {
	txlock, writers := "immediate", 1
	if singleWriter.Off() {
		txlock, writers = "deferred", 8
	}
	s := &Store{Engine: SQLite, clear: defaultClearLimits()}
	if !o.ReadOnly {
		w, err := sql.Open("sqlite", sqliteDSN(o.DSN, txlock, o.LockTimeout, false, o.NonDurable, 0))
		if err != nil {
			return nil, err
		}
		w.SetMaxOpenConns(writers)
		w.SetMaxIdleConns(writers)
		w.SetConnMaxLifetime(0)
		w.SetConnMaxIdleTime(0)
		s.W = &DB{raw: w}
	}
	r, err := sql.Open("sqlite", sqliteDSN(o.DSN, "deferred", o.LockTimeout, true, o.NonDurable, o.MapSize))
	if err != nil {
		if s.W != nil {
			s.W.Close()
		}
		return nil, err
	}
	r.SetMaxOpenConns(o.ReadConns)
	r.SetMaxIdleConns(o.ReadConns)
	s.R = &DB{raw: r, reads: true}
	if !writerFIFO.Off() {
		s.gate = make(chan struct{}, 1)
	}
	return s, nil
}

func openPostgres(o Options) (*Store, error) {
	cfg, err := pgx.ParseConfig(o.DSN)
	if err != nil {
		return nil, err
	}
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	if !BusyTimeout.Off() {
		cfg.RuntimeParams["lock_timeout"] = strconv.FormatInt(o.LockTimeout.Milliseconds(), 10)
	}
	cfg.RuntimeParams["default_transaction_isolation"] = "read committed"
	if cfg.RuntimeParams["application_name"] == "" {
		cfg.RuntimeParams["application_name"] = "baton"
	}
	s := &Store{Engine: Postgres}
	pool := func(n int) *DB {
		db := stdlib.OpenDB(*cfg, stdlib.OptionAfterConnect(func(context.Context, *pgx.Conn) error {
			s.connects.Add(1)
			return nil
		}))
		db.SetMaxOpenConns(n)
		db.SetMaxIdleConns(n)
		return &DB{raw: db, pg: true}
	}
	if o.ReadOnly {
		s.R = pool(o.ReadConns)
		s.R.reads = true
		return s, nil
	}
	if readPool.Off() { // one pool for both
		s.W = pool(o.WriteConns + o.ReadConns)
		s.R = s.W
		return s, nil
	}
	s.W, s.R = pool(o.WriteConns), pool(o.ReadConns)
	s.R.reads = true
	return s, nil
}

// Close closes both pools, then releases the instance lock.
func (s *Store) Close() error {
	var err error
	if s.W != nil {
		err = s.W.Close()
	}
	if s.R != nil && s.R != s.W {
		if e := s.R.Close(); err == nil {
			err = e
		}
	}
	if s.unlock != nil {
		s.unlock()
		s.unlock = nil
	}
	return err
}

// Connects returns how many connections the pools have opened to the
// server, or -1 on SQLite, which opens files rather than connections.
func (s *Store) Connects() int64 {
	if s.Engine != Postgres {
		return -1
	}
	return s.connects.Load()
}

// AcquireWriter waits, in arrival order, for the right to begin a write
// transaction, until ctx ends. On PostgreSQL it returns at once: writers
// queue on the lock row instead.
func (s *Store) AcquireWriter(ctx context.Context) (release func(), err error) {
	if s.gate == nil {
		return func() {}, nil
	}
	select {
	case s.gate <- struct{}{}:
		return func() { <-s.gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SetStatementTimeout bounds each following statement of a PostgreSQL
// transaction as a whole, every lock wait in it included, until it is set
// again; 0 removes the bound. A statement that runs out is cancelled by the
// server (SQLSTATE 57014, which IsBusy reports), and the connection stays
// usable. It is a no-op on SQLite.
func (s *Store) SetStatementTimeout(ctx context.Context, tx *Tx, limit time.Duration) error {
	if s.Engine != Postgres {
		return nil
	}
	ms := limit.Milliseconds()
	if limit > 0 && ms < 1 {
		ms = 1
	}
	_, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout = "+strconv.FormatInt(ms, 10))
	return err
}

// SetLockTimeout sets lock_timeout for the rest of a PostgreSQL transaction.
// It bounds each lock acquisition attempt, not a statement's whole wait;
// only the whole_budget guard's test build uses it.
func (s *Store) SetLockTimeout(ctx context.Context, tx *Tx, remaining time.Duration) error {
	if s.Engine != Postgres || BusyTimeout.Off() {
		return nil
	}
	ms := remaining.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	_, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = "+strconv.FormatInt(ms, 10))
	return err
}

// Version returns the engine's name and version.
func (s *Store) Version(ctx context.Context) (string, error) {
	var v string
	q := "SELECT sqlite_version()"
	if s.Engine == Postgres {
		q = "SHOW server_version"
	}
	err := s.R.QueryRowContext(ctx, q).Scan(&v)
	return string(s.Engine) + " " + v, err
}

// IsBusy reports whether err is a lock wait that ran out: SQLITE_BUSY or
// SQLITE_LOCKED on SQLite; lock_not_available or query_canceled (a
// statement_timeout) on PostgreSQL.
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

// IsSelfLocked reports whether err is SQLite's SQLITE_LOCKED: a conflict
// with a lock the same connection holds (a table one of its own pending
// statements reads), never another session's, so waiting does not end it.
func IsSelfLocked(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_LOCKED
}

// DriverCode names a database error by its driver's code, for a log:
// SQLITE_BUSY or SQLITE_LOCKED (another SQLite code by its number), or
// PostgreSQL's SQLSTATE; "" for an error from neither driver.
func DriverCode(err error) string {
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch c := se.Code() & 0xff; c {
		case sqlite3.SQLITE_BUSY:
			return "SQLITE_BUSY"
		case sqlite3.SQLITE_LOCKED:
			return "SQLITE_LOCKED"
		default:
			return "SQLITE " + strconv.Itoa(c)
		}
	}
	return SQLState(err)
}

// IsConnLost reports whether err is a lost or unusable connection:
// database/sql's ErrBadConn, a failed connect, PostgreSQL's connection
// exception class (08), or a backend the server ended or will not start
// (57P: admin_shutdown, crash_shutdown, cannot_connect_now and the rest of
// its kind). Before COMMIT nothing was committed, so the command may be
// retried.
func IsConnLost(err error) bool {
	if errors.Is(err, driver.ErrBadConn) {
		return true
	}
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) {
		return true
	}
	var pe *pgconn.PgError
	return errors.As(err, &pe) && (strings.HasPrefix(pe.Code, "08") || strings.HasPrefix(pe.Code, "57P"))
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
	return false
}

// SQLState returns a PostgreSQL error's SQLSTATE, or "".
func SQLState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// newEpoch returns a fresh instance epoch, which names the server's data: it
// is made with the data and kept in it, so a restore from a backup has the
// same one, and a reader's place says by its mark which history it is of (A9).
func newEpoch() string { return clock.Secret(10) }

// hostAndPID names this process in the instance lock, so that a refused
// second server can say who holds it (G2).
func hostAndPID() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		h = "unknown host"
	}
	return fmt.Sprintf("process %d on %s", os.Getpid(), h)
}

// IsNoRows reports whether err is database/sql's "no rows in result set".
func IsNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
