package feed

import (
	"context"
	"time"

	"baton/internal/auth"
	"baton/internal/core"
	"baton/internal/store"
)

// AddressedPage is the statement and arguments of an addressed_to=me page
// of actor a in workspace ws: its events after after and no later than
// head, at most limit.
func AddressedPage(ctx context.Context, db store.Queryer, a *core.Actor, ws, after, head int64, limit int) (string, []any, error) {
	q := &query{limit: limit}
	q.addressed = true
	parties, err := audience(ctx, db, a, ws)
	if err != nil {
		return "", nil, err
	}
	stmt, args := q.sql(ws, after, head, parties)
	return stmt, args, nil
}

// SetAfterRead sets a hook that runs in a long-poll between an empty read and
// its wait. Set it before the poll starts.
func (f *Feed) SetAfterRead(fn func(ws int64)) { f.afterRead = fn }

// SetBeforeRead sets a hook that runs in a long-poll after a wait has
// returned (its recheck passed), before the next read. Set it before the
// poll starts.
func (f *Feed) SetBeforeRead(fn func(ws int64)) { f.beforeRead = fn }

// OpenPolls returns how many long-polls a credential holds open.
func (f *Feed) OpenPolls(credentialID string) int { return f.polls.count(credentialID) }

// Touches returns the touch tables the feed marks a held poll's session
// seen through.
func (f *Feed) Touches() *auth.Touches { return f.touches }

// SetKeepAlive sets how long a read of event.stream waits before its empty
// page. Set it before the stream opens.
func (f *Feed) SetKeepAlive(d time.Duration) { f.keepAlive = d }

// SetRecheckEvery sets how often a held long-poll rechecks its credential
// when nothing woke it. Set it before any poll opens.
func (f *Feed) SetRecheckEvery(d time.Duration) { f.recheckEvery = d }
