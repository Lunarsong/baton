package app

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/auth"
	"baton/internal/clock"
	"baton/internal/guard"
	"baton/internal/search"
	"baton/internal/store"
)

var guardUptimeKept = guard.Declare("uptime_kept",
	"a server's start knows nothing of its last one: a person who was asked about a quiet ticket is asked again, or its row goes back in time and they are never asked")

var guardSearchOlder = guard.Declare("search_older",
	"a start goes on with the folded copies that an older build, which writes none, left behind: a word it redacted stays in them")

// uptime is what instance.uptime holds, as JSON: when the server was away,
// Until, when it last said that it ran, and whether it Stopped then; and the
// search.Version of the folded copies it kept, Copies. Every build writes
// the whole of it as it starts to serve, so one that keeps no copies leaves
// no Copies here.
type uptime struct {
	Until   int64        `json:"until,omitempty"`
	Stopped bool         `json:"stopped,omitempty"`
	Away    []clock.Away `json:"away,omitempty"`
	Copies  int          `json:"copies,omitempty"`
}

func readUptime(ctx context.Context, q store.Queryer) (u uptime, err error) {
	var text string
	if err := q.QueryRowContext(ctx, "SELECT uptime FROM instance WHERE id = 1").Scan(&text); err != nil {
		return u, fmt.Errorf("reading when the server was away: %w", err)
	}
	if err := json.Unmarshal([]byte(text), &u); err != nil {
		return u, fmt.Errorf("instance.uptime: %w", err)
	}
	return u, nil
}

func (u uptime) write(ctx context.Context, tx *store.Tx) error {
	text, err := json.Marshal(u)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE instance SET uptime = ? WHERE id = 1", string(text))
	return err
}

// copiesAnew has every ticket's folded copies made anew when the last server
// on the store of st kept none, or others than this build's. A build older
// than instance.uptime leaves no word that it ran, so it is not seen.
func copiesAnew(ctx context.Context, st *store.Store) error {
	return auth.Bookkeep(ctx, st, func(ctx context.Context, tx *store.Tx) error {
		u, err := readUptime(ctx, tx)
		if err != nil || u.Copies == search.Version || guardSearchOlder.Off() {
			return err
		}
		if err := search.Anew(ctx, tx); err != nil {
			return err
		}
		u.Copies = search.Version
		return u.write(ctx, tx)
	})
}

// StoredUptime is the uptime of a server that starts at start on the store of q,
// whose newest event was at newest: it ran until it said that it stopped,
// for one after that is of a start that failed, or of a tool. One that did
// not say so ran until its newest event, or until it last said that it ran.
func StoredUptime(ctx context.Context, q store.Queryer, newest, start int64) (*clock.Uptime, error) {
	u, err := readUptime(ctx, q)
	if err != nil {
		return nil, err
	}
	if guardUptimeKept.Off() {
		u = uptime{}
	}
	last := max(newest, u.Until)
	if u.Stopped {
		last = u.Until
	}
	return clock.NewUptime(last, start, u.Away...), nil
}

// SaveUptime stores u and that the server runs at now, or stopped then, for
// its next start. The copies are this build's by then (copiesAnew).
func SaveUptime(ctx context.Context, st *store.Store, u *clock.Uptime, now int64, stopped bool) error {
	return auth.Bookkeep(ctx, st, uptime{Until: now, Stopped: stopped, Away: u.Away(), Copies: search.Version}.write)
}
