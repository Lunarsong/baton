package store

import (
	"context"
	"database/sql"

	"baton/internal/guard"
)

var fileWarm = guard.Declare("file_warm", "SQLite only: a start leaves the database file on the disk, so the first pages wait for each part they read")

// WarmLimit is how much of the SQLite database file a start of the server
// reads into the system's memory, from its first page.
const WarmLimit = 1 << 30

// warmBytes is how much of the file one statement of Warm reads: between
// two of them no read is open, and a checkpoint passes.
const warmBytes = 8 << 20

// Warm reads the SQLite database file once, in the order it lies on the
// disk, up to limit bytes, so that the reads that follow find it in the
// system's memory: a Dashboard read after a start touches thousands of
// pages all over the file, and waits for the disk at each. It stops when ctx
// ends. It answers the bytes read and the database's size, pages still in the
// log included; on PostgreSQL, which keeps its own cache, both are 0.
//
// It reads through a connection of its own, by sqlite_dbpage. That one maps
// nothing: the system reads ahead of plain reads made in order, and through
// a map it waits for the disk at each part. And it is SQLite that opens and
// closes the file: its locks are the process's (POSIX), and closing any
// other descriptor of the file would drop them all, so another process that
// then opened and closed the database could delete the log this one writes
// to. SQLite keeps a descriptor open while the process holds a lock.
func (s *Store) Warm(ctx context.Context, limit int64) (read, size int64, err error) {
	if s.Engine != SQLite || fileWarm.Off() {
		return 0, 0, nil
	}
	db, err := sql.Open("sqlite", sqliteDSN(s.dsn, "deferred", s.lockTimeout, true, s.nonDurable, 0))
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var pages, page int64
	if err := db.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pages); err != nil {
		return 0, 0, err
	}
	if err := db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&page); err != nil {
		return 0, 0, err
	}
	size = pages * page
	last := min(pages, limit/page)
	for from := int64(1); from <= last; {
		to := min(last, from+warmBytes/page-1)
		var n int64
		// The numbers first, then the page of each: sqlite_dbpage finds a
		// page by its number, and has no range of them.
		err := db.QueryRowContext(ctx, `WITH RECURSIVE p(n) AS (SELECT ? UNION ALL SELECT n + 1 FROM p WHERE n < ?)
			SELECT COALESCE(SUM(LENGTH(d.data)), 0) FROM p CROSS JOIN sqlite_dbpage d WHERE d.pgno = p.n`, from, to).Scan(&n)
		if err != nil {
			return read, size, err
		}
		read, from = read+n, to+1
	}
	return read, size, nil
}
