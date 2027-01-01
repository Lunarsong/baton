package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/redact"
	"baton/internal/store"
)

// ErrMigrateFirst is a database that an older build left, so it has no
// record of which redactions are cleared.
var ErrMigrateFirst = errors.New("the database is an older build's")

// ErrClearSQLiteOnly is a clear asked for on PostgreSQL.
var ErrClearSQLiteOnly = errors.New("on PostgreSQL the database's files are its own server's, and Baton cannot clear them")

// The store's and redact's, for the command, which may import neither.
type (
	ClearState      = store.ClearState
	ClearSpaceError = store.SpaceError
)

var ErrLogKept = redact.ErrLogKept

// RedactionClearResult is what `baton redaction clear` reports.
type RedactionClearResult struct {
	// Redactions are how many had their old text cleared.
	Redactions int `json:"redactions"`
	// RuleEdits are how many of them count again only since a lint rule's or
	// allow entry's pattern was edited.
	RuleEdits int `json:"rule_edits,omitempty"`
	// SizeBefore and Size are the database's size before and after.
	SizeBefore int64 `json:"size_before_bytes"`
	Size       int64 `json:"size_bytes"`
	// TookMs is how long it took.
	TookMs int64 `json:"took_ms"`
}

// RedactionClear is `baton redaction clear`: under the instance lock, as
// Migrate runs, so only while no server does, it clears the old text of
// redactions from the SQLite database's files (redact.ClearStopped). begin
// is told first how many there are, and how many of them for an edit of a lint
// rule alone, and what clearing them needs; with none,
// nothing is done and begin is not called. It never makes a database.
func RedactionClear(ctx context.Context, cfg config.Config, begin func(redactions, ruleEdits int, st store.ClearState)) (*RedactionClearResult, error) {
	if cfg.Engine() != string(store.SQLite) {
		return nil, ErrClearSQLiteOnly
	}
	if _, err := os.Stat(cfg.DSN()); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no database in %s", cfg.Data)
	}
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
	for _, m := range all {
		if !m.Applied {
			return nil, ErrMigrateFirst
		}
	}
	res := &RedactionClearResult{}
	if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(again_first) FROM redaction WHERE cleared_at IS NULL").Scan(&res.Redactions, &res.RuleEdits); err != nil {
		return nil, err
	}
	was, err := st.ClearState(ctx, st.R)
	if err != nil {
		return nil, err
	}
	res.SizeBefore, res.Size = was.Size, was.Size
	if res.Redactions == 0 {
		return res, nil
	}
	begin(res.Redactions, res.RuleEdits, was)
	began := time.Now()
	if res.Redactions, err = redact.ClearStopped(ctx, st, clock.Wall{}.NowMs()); err != nil {
		return nil, err
	}
	res.TookMs = time.Since(began).Milliseconds()
	is, err := st.ClearState(ctx, st.R)
	if err != nil {
		return nil, err
	}
	res.Size = is.Size
	return res, nil
}
