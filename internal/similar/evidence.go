package similar

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
)

// Evidence writes the signal rows a hand-off's work, a finding's at or a
// commit link carries, sourced from it by id, then marks the ticket's
// profile with the command's seq (Index), so a re-score from an earlier
// seq reads them. A move carries none. Then a hand-off, a pull-request or
// commit link and a move list the open tickets the work may also resolve
// (related_open, similar/related.go): those the command's Prepare ranked,
// rescored, recorded as similar.related_shown.
func Evidence(c *core.Cmd, ref *ticket.Ref, source api.SignalSource, ranked *ticket.RelatedRanked) (related []api.RelatedRow, err error) {
	rows, err := sourceRows(c, source)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		if err := rewrite(c, ref.ID, source, rows); err != nil {
			return nil, err
		}
	}
	// An entry is in its ticket's profile whether it carries rows or not.
	if len(rows) > 0 || source.Kind == api.SignalFromEntry {
		if err := Index(c, ref.ID); err != nil {
			return nil, err
		}
	}
	start := time.Now()
	if lists, err := listsRelated(c, source); err != nil || !lists {
		return nil, err
	}
	related, err = relatedOpen(c, ref, ranked)
	if relatedTook != nil && err == nil {
		relatedTook(RelatedInLock, time.Since(start))
	}
	return related, err
}

// sourceRows are the signal rows an entry or a link carries, as its text
// stands in the command.
func sourceRows(c *core.Cmd, source api.SignalSource) ([]signalRow, error) {
	switch source.Kind {
	case api.SignalFromEntry:
		return entrySignals(c, source.ID)
	case api.SignalFromLink:
		return linkSignals(c, source.ID)
	}
	return nil, nil
}

// rewrite replaces a ticket's signal rows sourced from source with rows.
func rewrite(c *core.Cmd, ticketID string, source api.SignalSource, rows []signalRow) error {
	if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source = ? AND source_id = ?",
		c.WS, ticketID, source.Kind, source.ID); err != nil {
		return err
	}
	for _, s := range dedupe(rows) {
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
			VALUES (?, ?, ?, ?, ?, ?)`, c.WS, ticketID, s.kind, s.value, source.Kind, source.ID); err != nil {
			return err
		}
	}
	return nil
}

// entrySignals are the rows an entry carries: a hand-off's work paths and
// head, and a finding's at, its path without the line.
func entrySignals(c *core.Cmd, id string) ([]signalRow, error) {
	var fields sql.NullString
	err := c.Q.QueryRowContext(c.Ctx, "SELECT fields FROM entry WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&fields)
	if errors.Is(err, sql.ErrNoRows) || !fields.Valid || fields.String == "" {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var f api.EntryFields
	if err := json.Unmarshal([]byte(fields.String), &f); err != nil {
		return nil, err
	}
	var paths, commits []string
	if f.Work != nil {
		paths, commits = f.Work.Paths, []string{f.Work.Head}
	}
	if at := atPath(f.At); at != "" {
		paths = append(paths, at)
	}
	return signalRows(paths, "", nil, commitIDs(commits), nil), nil
}

// atLine is a finding's line, or line and column, after its path.
var atLine = regexp.MustCompile(`(:\d+)+$`)

// atPath is the path in a finding's at, such as checkout/totals.go for
// checkout/totals.go:88.
func atPath(at string) string {
	return strings.TrimSpace(atLine.ReplaceAllString(strings.TrimSpace(at), ""))
}

// linkSignals are the rows a link carries: an external link of url_kind
// commit, its commit.
func linkSignals(c *core.Cmd, id string) ([]signalRow, error) {
	var url, kind sql.NullString
	err := c.Q.QueryRowContext(c.Ctx, "SELECT url, url_kind FROM link WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&url, &kind)
	if errors.Is(err, sql.ErrNoRows) || kind.String != "commit" {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return signalRows(nil, "", nil, urlCommit(url.String), nil), nil
}

// urlCommit is the commit a commit link's url names: its last part, after
// a slash or an at sign, when that is a commit's id.
func urlCommit(url string) []string {
	u := strings.TrimRight(url, "/")
	return commitIDs([]string{u[strings.LastIndexAny(u, "/@")+1:]})
}

// workSignals are the paths and commits a request's work carries, as
// sourceRows reads them once it is written: a hand-off's paths and head,
// or a commit link's commit.
func workSignals(w ticket.RelatedWork) (paths, commits []string) {
	if w.Work != nil {
		paths, commits = w.Work.Paths, commitIDs([]string{w.Work.Head})
	}
	if w.URLKind == "commit" {
		commits = append(commits, urlCommit(w.URL)...)
	}
	return paths, commits
}

// commitID is a commit's hex id, 7 to 64 characters.
var commitID = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)

// commitIDs keeps the values that are a commit's hex id.
func commitIDs(vals []string) []string {
	var out []string
	for _, v := range vals {
		if v = strings.TrimSpace(v); commitID.MatchString(v) {
			out = append(out, v)
		}
	}
	return out
}
