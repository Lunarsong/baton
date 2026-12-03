package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"baton/internal/guard"
)

var backupFirst = guard.Declare("backup_first", "migrate applies pending migrations to an SQLite database with no copy of it taken first, and with no check of the space a copy needs")

// The backup's settings by default (G5): the newest three copies are kept,
// and a migration is refused while less than 1.2 times the database's size
// is free beside it.
const (
	DefaultBackupKeep      = 3
	DefaultBackupFreeRatio = 1.2
)

// BackupDir is the directory, beside an SQLite database, that holds the
// copies taken before migrating.
const BackupDir = "backups"

// ErrBackupSpace is the refusal to migrate an SQLite database when its copy
// would not fit.
var ErrBackupSpace = errors.New("not enough free space to copy the database before migrating")

// freeBytes is the space free on dir's volume; a test replaces it.
var freeBytes = volumeFree

// backupBeforeMigrating copies an SQLite database that has migrations
// applied and some pending to backups/ beside it with VACUUM INTO, before
// any is applied, keeps the newest s.backupKeep copies and returns the
// copy's path. A new database, one with nothing pending, PostgreSQL and a
// negative keep take no copy. Less than s.backupFreeRatio times the
// database's size free beside it is refused, and nothing is migrated.
func (s *Store) backupBeforeMigrating(ctx context.Context, current, target int64) (string, error) {
	if backupFirst.Off() || s.Engine != SQLite || s.backupKeep < 0 || current <= 0 || current >= target {
		return "", nil
	}
	var pages, pageSize int64
	if err := s.W.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pages); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	if err := s.W.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	dir := filepath.Join(filepath.Dir(s.dsn), BackupDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	size := pages * pageSize
	free, err := freeBytes(dir)
	if err != nil {
		return "", fmt.Errorf("backup: free space: %w", err)
	}
	if need := int64(float64(size) * s.backupFreeRatio); free < need {
		return "", fmt.Errorf("%w: the copy of %d bytes needs %d free in %s, and %d are: free some space, then migrate",
			ErrBackupSpace, size, need, dir, free)
	}
	name := fmt.Sprintf("baton-%s-from-%05d.db", time.Now().UTC().Format("20060102T150405.000Z"), current)
	path := filepath.Join(dir, name)
	if _, err := s.W.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	return path, pruneBackups(dir, s.backupKeep)
}

// pruneBackups removes all but the newest keep copies in dir. Only files
// named as a copy are counted or removed.
func pruneBackups(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	var copies []string
	for _, e := range entries {
		if n := e.Name(); e.Type().IsRegular() && strings.HasPrefix(n, "baton-") && strings.HasSuffix(n, ".db") {
			copies = append(copies, n)
		}
	}
	sort.Strings(copies)
	for len(copies) > keep {
		if err := os.Remove(filepath.Join(dir, copies[0])); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		copies = copies[1:]
	}
	return nil
}
