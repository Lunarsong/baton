package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/store"
)

// SignalsCurrentMax is the most bytes view=current's signals and
// signal_counts take (find-step plan, section 8).
const SignalsCurrentMax = 400

// loadSignals reads a ticket's signals column, by its own query: nil for
// none.
func loadSignals(ctx context.Context, q store.Queryer, ws int64, id string) (*api.Signals, error) {
	var col sql.NullString
	if err := q.QueryRowContext(ctx, "SELECT signals FROM ticket WHERE workspace_id = ? AND id = ?", ws, id).Scan(&col); err != nil {
		return nil, fmt.Errorf("ticket %s: signals: %w", id, err)
	}
	if !col.Valid || col.String == "" {
		return nil, nil
	}
	var s api.Signals
	if err := json.Unmarshal([]byte(col.String), &s); err != nil {
		return nil, fmt.Errorf("ticket %s: signals: %w", id, err)
	}
	return &s, nil
}

// CurrentSignals are a ticket's signals as view=current shows them: the
// error's fingerprint, none when its signature is a redaction's marker,
// since the fingerprint is of the text redacted (similar keeps none
// either); the first 3 paths, the last left out while the two members
// pass SignalsCurrentMax; and how many paths, tests and commits there are.
func CurrentSignals(s *api.Signals) (*api.Signals, *api.SignalCounts) {
	if signalsEmpty(s) {
		return nil, nil
	}
	counts := &api.SignalCounts{Paths: len(s.Paths), Tests: len(s.Tests), Commits: len(s.Commits)}
	cur := &api.Signals{Paths: slices.Clone(s.Paths[:min(3, len(s.Paths))])}
	if e := s.Error; e != nil && e.Fingerprint != "" && !markerText(e.Signature) && !markerText(e.Fingerprint) {
		cur.Error = &api.SignalError{Fingerprint: e.Fingerprint}
	}
	size := func() int {
		return core.EncodedLen(struct {
			Signals *api.Signals      `json:"signals"`
			Counts  *api.SignalCounts `json:"signal_counts"`
		}{cur, counts})
	}
	for len(cur.Paths) > 0 && size() > SignalsCurrentMax {
		cur.Paths = cur.Paths[:len(cur.Paths)-1]
	}
	if len(cur.Paths) == 0 && cur.Error == nil {
		cur = nil
	}
	return cur, counts
}

// markerText reports whether v is, or starts as, a redaction's marker,
// "redacted by <handle>, <day>: <reason>", which redact writes in place of
// the whole value.
func markerText(v string) bool {
	return strings.HasPrefix(strings.ToLower(v), "redacted by ")
}

// A ticket's signals (find-step plan, sections 2 and 3): ticket.create
// stores them, and ticket.update replaces them inside the version, with no
// claim (R413.5); each write then has the finder index the ticket after
// its Emit, so its profile's updated_seq is the command's seq (R429).

// signalsEmpty says s carries no signal.
func signalsEmpty(s *api.Signals) bool {
	return s == nil || len(s.Paths) == 0 && len(s.Tests) == 0 && len(s.Commits) == 0 &&
		(s.Error == nil || s.Error.Signature == "" && s.Error.Fingerprint == "")
}

// signalsColumn is the signals column's value: canonical JSON, or NULL for
// none.
func signalsColumn(s *api.Signals) (any, error) {
	if signalsEmpty(s) {
		return nil, nil
	}
	b, err := canon.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("ticket signals: %w", err)
	}
	return string(b), nil
}

// diffSignals adds the signals an update sends to its set and was, when
// they differ from the stored ones; an empty object clears them.
func diffSignals(c *core.Cmd, t *target, s *api.Signals) error {
	if s == nil {
		return nil
	}
	var stored sql.NullString
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT signals FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, t.tk.ID).
		Scan(&stored); err != nil {
		return err
	}
	next, err := signalsColumn(s)
	if err != nil {
		return err
	}
	nextStr, _ := next.(string)
	if nextStr == stored.String {
		return nil
	}
	var was any
	if stored.Valid {
		var old api.Signals
		if err := json.Unmarshal([]byte(stored.String), &old); err != nil {
			return fmt.Errorf("ticket %s: signals: %w", t.tk.ID, err)
		}
		was = &old
	}
	var to any
	if next != nil {
		to = s
	}
	t.set["signals"], t.was["signals"] = to, was
	return nil
}

// Index has the finder write a ticket's derived rows, after the command's
// Emit and the writes they read: every write of a ticket's title, summary,
// signals, labels or current entries calls it, so its profile equals its
// sources (similar_consistent). With no finder, as in this package's own
// tests, it does nothing.
func Index(c *core.Cmd, ticketID string) error {
	if finder == nil {
		return nil
	}
	return finder.Index(c, ticketID)
}
