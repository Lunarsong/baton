package app

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/auth"
	"baton/internal/clock"
	"baton/internal/guard"
	"baton/internal/store"
)

var guardUptimeKept = guard.Declare("uptime_kept",
	"a server's start knows nothing of its last one: a person who was asked about a quiet ticket is asked again, or its row goes back in time and they are never asked")

// uptime is what instance.uptime holds, as JSON: when the server was away,
// Until, when it last said that it ran, and whether it Stopped then.
type uptime struct {
	Until   int64        `json:"until,omitempty"`
	Stopped bool         `json:"stopped,omitempty"`
	Away    []clock.Away `json:"away,omitempty"`
}

// StoredUptime is the uptime of a server that starts at start on the store of q,
// whose newest event was at newest: it ran until it said that it stopped,
// for one after that is of a start that failed, or of a tool. One that did
// not say so ran until its newest event, or until it last said that it ran.
func StoredUptime(ctx context.Context, q store.Queryer, newest, start int64) (*clock.Uptime, error) {
	var text string
	if err := q.QueryRowContext(ctx, "SELECT uptime FROM instance WHERE id = 1").Scan(&text); err != nil {
		return nil, fmt.Errorf("reading when the server was away: %w", err)
	}
	var u uptime
	if err := json.Unmarshal([]byte(text), &u); err != nil {
		return nil, fmt.Errorf("instance.uptime: %w", err)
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
// its next start.
func SaveUptime(ctx context.Context, st *store.Store, u *clock.Uptime, now int64, stopped bool) error {
	text, err := json.Marshal(uptime{Until: now, Stopped: stopped, Away: u.Away()})
	if err != nil {
		return err
	}
	return auth.Bookkeep(ctx, st, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE instance SET uptime = ? WHERE id = 1", string(text))
		return err
	})
}
