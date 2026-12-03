package similar

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// sourceMerge is the source of the signal rows a merge copies onto the
// ticket it goes into: the duplicate's rows, the duplicate's id their
// source id, which the unmerge removes (find-step plan, section 5; R435).
const sourceMerge = "merge"

// Redact is what a redaction's observer, which app registers (find-step
// plan, section 3), hands similar in the redaction's command, before its
// event: the objects redacted and the tickets whose text changed. Each
// redacted entry's and link's signal rows are rebuilt from its text as
// redacted, each ticket whose text or rows changed is indexed again, so
// its profile drops the redacted terms, and every merge's copy of such a
// ticket's rows is copied again from its rows as they now stand, its
// holder in turn, so a chain of merges is reached. The profiles take the
// seq the redaction's event takes, the stream's next, so the in-memory
// postings and a re-score from an earlier seq read them. It reports no
// line: the rebuild is bookkeeping. Guard similar_redact.
func Redact(c *core.Cmd, redacted []api.SignalSource, tickets []string) ([]string, error) {
	if guardSimilarRedact.Off() {
		return nil, nil
	}
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, source := range redacted {
		if source.Kind != api.SignalFromEntry && source.Kind != api.SignalFromLink {
			continue
		}
		held, err := holders(c, source)
		if err != nil {
			return nil, err
		}
		if len(held) == 0 {
			continue
		}
		rows, err := sourceRows(c, source)
		if err != nil {
			return nil, err
		}
		for _, id := range held {
			if err := rewrite(c, id, source, rows); err != nil {
				return nil, err
			}
			add(id)
		}
	}
	for _, key := range tickets {
		ref, err := ticket.LoadRef(c, key)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			continue
		} else if err != nil {
			return nil, err
		}
		add(ref.ID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	seq, err := head(c)
	if err != nil {
		return nil, err
	}
	indexed := map[string]bool{}
	for _, id := range ids {
		if err := indexAt(c, id, seq+1); err != nil {
			return nil, err
		}
		indexed[id] = true
	}
	// Then each merge's copy of a changed ticket's rows is copied again,
	// and its holder, changed too, is indexed and visited in turn, so a
	// chain of merges is reached whichever ticket came first. A ticket
	// merged is never merged into, so the chain ends.
	for queue := ids; len(queue) > 0; queue = queue[1:] {
		held, err := holders(c, api.SignalSource{Kind: sourceMerge, ID: queue[0]})
		if err != nil {
			return nil, err
		}
		for _, into := range held {
			if err := copyMerged(c, queue[0], into); err != nil {
				return nil, err
			}
			if !indexed[into] {
				if err := indexAt(c, into, seq+1); err != nil {
					return nil, err
				}
				indexed[into] = true
			}
			queue = append(queue, into)
		}
	}
	return nil, nil
}

// copyMerged copies a merged ticket's signal rows, as they now stand, onto
// the ticket it went into, in place of the copy its merge made.
func copyMerged(c *core.Cmd, from, into string) error {
	if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source = ? AND source_id = ?",
		c.WS, into, sourceMerge, from); err != nil {
		return err
	}
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
		SELECT workspace_id, ?, kind, value, ?, ? FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ?`,
		into, sourceMerge, from, c.WS, from)
	return err
}

// holders are the tickets holding signal rows sourced from source.
func holders(c *core.Cmd, source api.SignalSource) ([]string, error) {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT DISTINCT ticket_id FROM ticket_signal WHERE workspace_id = ? AND source = ? AND source_id = ?",
		c.WS, source.Kind, source.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
