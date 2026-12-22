package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"baton/internal/attach"
	"baton/internal/check"
	"baton/internal/config"
	"baton/internal/deps"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workspace"
)

// OpenStore opens the database cfg names for a local command: the data
// directory is created owner-only, the instance lock is taken first (so a
// local command that writes refuses while a server runs, A11), and the
// migrations are applied unless skipMigrate.
func OpenStore(ctx context.Context, cfg config.Config, skipMigrate bool) (*store.Store, error) {
	if cfg.Data == "" {
		return nil, fmt.Errorf("the data directory is required")
	}
	if err := os.MkdirAll(cfg.Data, 0o700); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	return store.Open(ctx, store.Options{
		Engine: store.Engine(cfg.Engine()), DSN: cfg.DSN(), LockTimeout: cfg.LockTimeout,
		NonDurable: cfg.NonDurable, SkipMigrate: skipMigrate,
	})
}

// OpenStoreReadOnly opens the database cfg names for reading only: no
// instance lock, no migration and no writer, so it runs beside a server
// that holds the lock (`baton audit verify`, plan section 7). It never
// creates a database: the caller checks that SQLite's file exists first.
func OpenStoreReadOnly(ctx context.Context, cfg config.Config) (*store.Store, error) {
	if cfg.Data == "" {
		return nil, fmt.Errorf("the data directory is required")
	}
	return store.Open(ctx, store.Options{
		Engine: store.Engine(cfg.Engine()), DSN: cfg.DSN(), LockTimeout: cfg.LockTimeout,
		NonDurable: cfg.NonDurable, ReadOnly: true,
	})
}

// AuditChecks returns every check `baton audit verify` runs besides
// verifying each stream's chain: the foundation's and every module's, as
// App.Checks has them, taken from Modules() without New, so nothing is
// migrated or started (R115a, ruling 8).
func AuditChecks() []check.Check {
	out := check.Foundation()
	for _, m := range Modules() {
		out = append(out, m.Checks...)
	}
	return out
}

// AuditSnapshot runs fn in one read-only transaction on st's readers, a
// snapshot on both engines: a read transaction on SQLite's WAL, and
// REPEATABLE READ READ ONLY on PostgreSQL. `baton audit verify` verifies
// every stream and runs AuditChecks inside it, all but the stored files',
// so a write committing beside it never shows as a break, and it needs no
// instance lock.
func AuditSnapshot(ctx context.Context, st *store.Store, fn func(ctx context.Context, q store.Queryer) error) error {
	var opts *sql.TxOptions
	if st.Engine == store.Postgres {
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	tx, err := st.R.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// AuditStream is one stream's result in AuditVerify.
type AuditStream struct {
	// ID is the stream: 0 for the instance, else the workspace's id.
	ID int64
	// Name is "instance" or the workspace's key.
	Name string
	// Events is how many events verified: the head's sequence number,
	// since sequence numbers have no gaps; 0 when the stream does not
	// verify.
	Events int64
	// HeadHash is the head event's hash, when the stream verifies.
	HeadHash string
	// Err says why the stream does not verify; nil when it does.
	Err error
}

// AuditCheck is one check's result in AuditVerify.
type AuditCheck struct {
	Name, Group string
	// Err says why the check fails; nil when it holds.
	Err error
	// NotChecked says that Err is why the check could not be made (the
	// stored files' store cannot be read, or is not known), not a break it
	// found.
	NotChecked bool
}

// AuditReport is what AuditVerify found: every stream, then every check
// besides the chain's, which the streams are.
type AuditReport struct {
	Streams []AuditStream
	Checks  []AuditCheck
}

// OK reports whether every stream and every check verified.
func (r *AuditReport) OK() bool {
	for _, s := range r.Streams {
		if s.Err != nil {
			return false
		}
	}
	for _, c := range r.Checks {
		if c.Err != nil {
			return false
		}
	}
	return true
}

// AuditVerify is `baton audit verify` (R115a, ruling 8): in one snapshot
// (AuditSnapshot), it verifies each stream, the instance's first and then
// each workspace's by id, with its head's hash, and runs every check
// AuditChecks returns besides the chain's. A stream or a check that fails
// is reported, not returned; the error is for a read that fails. While no
// server has set the doc package's reference hook, it sets one for its
// checks (auditRefHook, R485).
//
// The check of the stored files (check.Check's Files) runs last, after the
// snapshot, on the store cfg names, opened as the server opens it
// (attach.FilesOf) and only read. When that store cannot be read, the
// report says so and is not OK.
func AuditVerify(ctx context.Context, st *store.Store, cfg config.Config) (*AuditReport, error) {
	defer auditRefHook()()
	r := &AuditReport{}
	var ofFiles []check.Check
	err := AuditSnapshot(ctx, st, func(ctx context.Context, q store.Queryer) error {
		streams, err := check.Streams(ctx, q)
		if err != nil {
			return fmt.Errorf("reading the streams: %w", err)
		}
		names := map[int64]string{store.InstanceStream: "instance"}
		rows, err := q.QueryContext(ctx, "SELECT id, key FROM workspace")
		if err != nil {
			return fmt.Errorf("reading the workspaces: %w", err)
		}
		for rows.Next() {
			var id int64
			var key string
			if err := rows.Scan(&id, &key); err != nil {
				rows.Close()
				return err
			}
			names[id] = key
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		v := check.NewVerifier()
		for _, id := range streams {
			s := AuditStream{ID: id, Name: names[id]}
			if s.Name == "" {
				s.Name = fmt.Sprintf("workspace %d", id)
			}
			if s.Err = v.Verify(ctx, q, id); s.Err == nil {
				if _, s.HeadHash, err = store.StreamHead(ctx, q, id); err != nil {
					return fmt.Errorf("reading %s's head: %w", s.Name, err)
				}
			}
			s.Events = v.Verified(id)
			r.Streams = append(r.Streams, s)
		}
		for _, c := range AuditChecks() {
			if c.Group == check.GroupChain {
				continue
			}
			if c.Files {
				ofFiles = append(ofFiles, c)
				continue
			}
			r.Checks = append(r.Checks, AuditCheck{Name: c.Name, Group: c.Group, Err: c.Run(ctx, q)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, c := range ofFiles {
		err := attach.FilesOf(deps.Deps{Config: cfg}).Check(ctx, st.R)
		r.Checks = append(r.Checks, AuditCheck{Name: c.Name, Group: c.Group, Err: err, NotChecked: errors.Is(err, attach.ErrNotChecked)})
	}
	return r, nil
}

// MigrateResult is what `baton migrate` reports.
type MigrateResult struct {
	// Migrations are the migrations applied now, or with plan the ones
	// that are pending.
	Migrations []store.Migration `json:"migrations"`
	// Known is how many migrations Baton has in all.
	Known int `json:"known"`
	// Warnings name what the database holds that an admin must fix.
	Warnings []MigrateWarning `json:"warnings,omitempty"`
	// Backup is the copy of an SQLite database taken before migrating.
	Backup string `json:"backup,omitempty"`
}

// MigrateWarning names one thing in the database an admin must fix: a
// workspace whose state awaits a person with no approving edge out, whose
// tickets' approval waits could never be approved, and which baton audit
// verify reports.
type MigrateWarning struct {
	Workspace string `json:"workspace"`
	State     string `json:"state"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Fix       string `json:"fix"`
}

// Migrate applies the pending migrations under the instance lock, or with
// plan only lists them. Either way, a database whose schema this build
// does not make is refused (store.CheckSchema).
func Migrate(ctx context.Context, cfg config.Config, plan bool) (*MigrateResult, error) {
	st, err := OpenStore(ctx, cfg, true)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	if err := st.CheckSchema(ctx); err != nil {
		return nil, err
	}
	all, err := st.Migrations(ctx)
	if err != nil {
		return nil, err
	}
	res := &MigrateResult{Migrations: []store.Migration{}, Known: len(all)}
	for _, m := range all {
		if !m.Applied {
			res.Migrations = append(res.Migrations, m)
		}
	}
	// A config made before slice 2c may leave a state awaiting a person
	// with no approving edge out: 08006 gives its tickets approval waits
	// no one can approve, and the audit refuses the config. Named before
	// and after migrating, with the fix (2c's review round 1, S3).
	// A new database has no workspace table until 00002 makes it.
	// Only a plan made while 08000 is pending offers turning awaits_human
	// off: the config.change it names refuses that for an occupied state
	// once 2c's are applied (2c's review round 2, N1).
	made, pending2c := false, false
	for _, m := range all {
		made = made || m.Version == 2 && m.Applied
		pending2c = pending2c || m.Version == 8000 && !m.Applied
	}
	var noExits []workspace.NoExit
	if made {
		if noExits, err = workspace.ApprovalNoExits(ctx, st.R); err != nil {
			return nil, err
		}
	}
	fix := workspace.NoExitFix
	if plan && pending2c {
		fix = workspace.NoExitFixBeforeMigrating
	}
	for _, x := range noExits {
		res.Warnings = append(res.Warnings, MigrateWarning{Workspace: x.Workspace, State: x.State, Code: problem.CodeApprovalNoExit,
			Detail: fmt.Sprintf("the state %q awaits a person, but no human-only edge leads out of it to a state that is neither done nor closed, "+
				"so the approval waits of its tickets could never be approved, and baton audit verify reports approval_no_exit", x.State),
			Fix: fix})
	}
	if plan {
		return res, nil
	}
	if res.Backup, err = st.MigrateWithBackup(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
