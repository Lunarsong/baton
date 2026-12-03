package doc

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/check"
	"baton/internal/store"
)

// replayRows is doc_rows_replay (R345): each workspace's document events,
// replayed in sequence order, rebuild its comments with their mentions and
// resolution, its asks, and each document's agent, as entry and wait
// replay rebuild theirs. doc.commented creates a comment and its mentions,
// by the handles it names; doc.comment_resolved and doc.comment_reopened
// set its resolution; doc.update_asked creates an ask at its seq;
// doc.created and doc.agent_set name a document's agent. A redacted event
// carries no payload, so what it held is the redaction's record's, as is a
// row's text that reads the marker. An ask closes at no event of its own,
// so its closed_seq is only after its creation.
func replayRows(ctx context.Context, q store.Queryer) error {
	idOf := map[string]string{}
	if err := scanRows(ctx, q, "SELECT id, handle FROM actor", func(scan func(...any) error) error {
		var id, handle string
		err := scan(&id, &handle)
		idOf[handle] = id
		return err
	}); err != nil {
		return err
	}
	ids := func(handles []string) []string {
		out := make([]string, len(handles))
		for i, h := range handles {
			out[i] = idOf[h]
		}
		slices.Sort(out)
		return out
	}
	type comment struct {
		section, replyTo, quote, body string
		mentions                      []string
		seq, resolved                 int64
		redacted                      bool
	}
	type ask struct {
		id, ticket, agent, note string
		sections                []string
		redacted                bool
	}
	type agent struct {
		id    string
		known bool
	}
	comments, asks, agents := map[string]*comment{}, map[string]*ask{}, map[string]agent{}
	var bad []string
	err := scanRows(ctx, q, `SELECT workspace_id, seq, type, object_id, payload, redacted FROM event
		WHERE type IN ('doc.created', 'doc.agent_set', 'doc.commented', 'doc.comment_resolved', 'doc.comment_reopened', 'doc.update_asked')
		ORDER BY workspace_id, seq`, func(scan func(...any) error) error {
		var ws, seq, redacted int64
		var typ, obj, payload string
		if err := scan(&ws, &seq, &typ, &obj, &payload, &redacted); err != nil {
			return err
		}
		var p struct {
			Ask, Agent, Section, Quote, Body, Note string
			ReplyTo                                string `json:"reply_to"`
			Sections, Mentions                     []string
		}
		if redacted == 0 {
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				return fmt.Errorf("%s at seq %d: %w", typ, seq, err)
			}
		}
		at := fmt.Sprintf("%d %s", ws, obj)
		switch typ {
		case "doc.created", "doc.agent_set":
			agents[at] = agent{id: idOf[p.Agent], known: redacted == 0}
		case "doc.commented":
			comments[at] = &comment{section: p.Section, replyTo: p.ReplyTo, quote: p.Quote, body: p.Body, mentions: ids(p.Mentions),
				seq: seq, redacted: redacted == 1}
		case "doc.comment_resolved", "doc.comment_reopened":
			c := comments[at]
			switch {
			case c == nil:
				bad = append(bad, fmt.Sprintf("%s at seq %d names no comment", typ, seq))
			case typ == "doc.comment_resolved":
				c.resolved = seq
			default:
				c.resolved = 0
			}
		case "doc.update_asked":
			asks[fmt.Sprintf("%d %d", ws, seq)] = &ask{id: p.Ask, ticket: obj, agent: idOf[p.Agent], note: p.Note,
				sections: p.Sections, redacted: redacted == 1}
		}
		return nil
	})
	if err != nil {
		return err
	}
	marker := func(s string) bool { return strings.HasPrefix(s, "redacted by ") }
	mentions := map[string][]string{}
	if err := scanRows(ctx, q, "SELECT workspace_id, comment_id, actor_id FROM document_comment_mention", func(scan func(...any) error) error {
		var ws int64
		var id, actor string
		err := scan(&ws, &id, &actor)
		at := fmt.Sprintf("%d %s", ws, id)
		mentions[at] = append(mentions[at], actor)
		return err
	}); err != nil {
		return err
	}
	seen := map[string]bool{}
	if err := scanRows(ctx, q, `SELECT workspace_id, id, section_id, COALESCE(reply_to, ''), COALESCE(quote, ''), body, created_seq,
		COALESCE(resolved_seq, 0) FROM document_comment`, func(scan func(...any) error) error {
		var ws, seq, resolved int64
		var id, section, replyTo, quote, body string
		if err := scan(&ws, &id, &section, &replyTo, &quote, &body, &seq, &resolved); err != nil {
			return err
		}
		at := fmt.Sprintf("%d %s", ws, id)
		seen[at] = true
		c, got := comments[at], slices.Sorted(slices.Values(mentions[at]))
		switch {
		case c == nil:
			bad = append(bad, "comment "+id+" has no doc.commented")
		case c.seq != seq || c.resolved != resolved:
			bad = append(bad, fmt.Sprintf("comment %s is at seq %d, resolved at %d; its events say %d, %d", id, seq, resolved, c.seq, c.resolved))
		case c.redacted:
		case c.section != section || c.replyTo != replyTo || !slices.Equal(c.mentions, got) ||
			c.quote != quote && !marker(quote) || c.body != body && !marker(body):
			bad = append(bad, "comment "+id+"'s section, reply, quote, body or mentions are not its doc.commented's")
		}
		return nil
	}); err != nil {
		return err
	}
	for at := range comments {
		if !seen[at] {
			bad = append(bad, "doc.commented names no comment row: "+at)
		}
	}
	if err := scanRows(ctx, q, `SELECT workspace_id, id, ticket_id, section_ids, COALESCE(agent_actor_id, ''), COALESCE(note, ''), created_seq,
		COALESCE(closed_seq, 0) FROM document_ask`, func(scan func(...any) error) error {
		var ws, seq, closed int64
		var id, ticket, raw, agent, note string
		if err := scan(&ws, &id, &ticket, &raw, &agent, &note, &seq, &closed); err != nil {
			return err
		}
		var secs []string
		if err := json.Unmarshal([]byte(raw), &secs); err != nil {
			return fmt.Errorf("ask %s: sections: %w", id, err)
		}
		at := fmt.Sprintf("%d %d", ws, seq)
		a := asks[at]
		delete(asks, at)
		switch {
		case a == nil || a.ticket != ticket:
			bad = append(bad, fmt.Sprintf("ask %s has no doc.update_asked of its document at seq %d", id, seq))
		case closed != 0 && closed <= seq:
			bad = append(bad, fmt.Sprintf("ask %s closes at seq %d, not after its creation at %d", id, closed, seq))
		case a.redacted:
		case a.id != id || a.agent != agent || !slices.Equal(a.sections, secs) || a.note != note && !marker(note):
			bad = append(bad, "ask "+id+"'s agent, sections or note are not its doc.update_asked's")
		}
		return nil
	}); err != nil {
		return err
	}
	for at := range asks {
		bad = append(bad, "doc.update_asked names no ask row: "+at)
	}
	if err := scanRows(ctx, q, "SELECT workspace_id, ticket_id, COALESCE(agent_actor_id, '') FROM document", func(scan func(...any) error) error {
		var ws int64
		var ticket, id string
		err := scan(&ws, &ticket, &id)
		if a, ok := agents[fmt.Sprintf("%d %s", ws, ticket)]; !ok || a.known && a.id != id {
			bad = append(bad, fmt.Sprintf("document %s's agent %q is not its doc.created's or doc.agent_set's", ticket, id))
		}
		return err
	}); err != nil {
		return err
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return fmt.Errorf("%d rows that their events do not rebuild: %s", len(bad), strings.Join(bad[:min(len(bad), 5)], "; "))
	}
	return nil
}

// scanRows runs query and calls row with each row's Scan.
func scanRows(ctx context.Context, q store.Queryer, query string, row func(scan func(...any) error) error) error {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// rowsReplay is the doc_rows_replay check.
func rowsReplay() check.Check {
	return check.Check{Name: "a document comment, mention, ask or agent its events do not rebuild (doc_rows_replay)", Group: check.GroupDocs,
		Run: replayRows}
}
