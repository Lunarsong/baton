package entry

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/store"
	"baton/internal/ticket"
)

// ownFirst is an entry's words for an FYI row: a question's with its own
// words first (R288), so the row's cut keeps them, and a hand-off's from
// its fields (BAT-105).
func ownFirst(typ, body, fields string) string {
	switch typ {
	case api.EntryQuestion:
		return mdref.OwnWordsFirst(body)
	case api.EntryHandoff:
		return handoffWords(fields, body)
	}
	return body
}

// handoffWords is a hand-off on one line, where the work stopped, then its
// next steps: "F3 fixed. Next: Reviewer re-checks F3; Merge." It is the
// body when the fields have neither.
func handoffWords(fields, body string) string {
	var f api.HandoffFields
	if json.Unmarshal([]byte(fields), &f) != nil {
		return body
	}
	words := sentence(oneLine(f.StoppedAt))
	// A step with no words is left out, and the clause with it when no
	// step has any; the last step's own end mark ends the clause.
	var next []string
	for _, n := range f.Next {
		if n = strings.TrimRight(oneLine(n), "."); n != "" {
			next = append(next, n)
		}
	}
	if len(next) > 0 {
		words = strings.TrimSpace(words + " " + sentence("Next: "+strings.Join(next, "; ")))
	}
	if words == "" {
		return body
	}
	return words
}

// sentence ends s with a full stop unless it ends with a mark that ends a
// sentence in any script ("." "?" "!" "。" "？"), or with an ellipsis; ""
// stays "".
func sentence(s string) string {
	if r, _ := utf8.DecodeLastRuneInString(s); s == "" || r == '…' || unicode.Is(unicode.Sentence_Terminal, r) {
		return s
	}
	return s + "."
}

// verdictFirst is a review's words for an FYI row: its verdict, from its
// fields, then its body.
func verdictFirst(fields, body string) string {
	var f reviewFields
	if json.Unmarshal([]byte(fields), &f) != nil || f.Verdict == "" {
		return body
	}
	if body == "" {
		return f.Verdict
	}
	return f.Verdict + ". " + body
}

// Replies on the tickets a person filed, for FYI (D67; R241): never
// counted, within D71's 7 days, the newest of each ticket.

var guardReplyOwn = guard.Declare("fyi_reply_own",
	"FYI shows the person's own entries on a ticket it filed, and answers to its own questions, which You asked shows")

// RepliesMax is how many tickets' replies FYI reads at most: the newest
// go in, the oldest are left out.
const RepliesMax = 50

// replyTextLen is how much of a reply's words a row keeps before it is
// fitted.
const replyTextLen = 120

// Replies lists, for person human, the newest entry by someone else on
// each ticket it created in workspaces ws, written since since: an FYI
// row of source reply, its id the entry's event (e<workspace>.<seq>), so
// the fyi marker dismisses it. A ticket whose newest entry is the
// person's own shows none; an answer to one of the person's own
// questions is left out, since You asked shows it, and so is a question
// in answer, the questions the person's Answer lists, by entry id
// (BAT-212), and a lapsed claim's note, of which only its agent is told
// (BAT-247). A finding written with its
// review, in the same review.submit, folds into the review's row (R294):
// the row leads to the review and its words start with the verdict. With
// words false a row carries no title or text, for a read that counts them.
// The read starts at days, a time no later than since whose place in each
// workspace is known.
func Replies(ctx context.Context, q store.Queryer, human string, answer map[string]bool, ws []int64, days *store.Since, since int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	own, asked := !guardReplyOwn.Off(), !guardReplySkipsAsked.Off()
	for _, w := range ws {
		from, err := days.Seq(ctx, q, w)
		if err != nil {
			return nil, err
		}
		// r is the review a finding names as its target, by the finding's
		// author in the same write: only review.submit gives a finding a
		// target, and it writes the review and its findings at one time.
		// CROSS JOIN reads the person's tickets first, then each one's
		// entries, on SQLite, which would walk the workspace's every entry.
		rows, err := q.QueryContext(ctx, `SELECT e.id, e.ticket_id, k.key, t.number, t.title, e.type, e.body, COALESCE(e.fields, ''), e.created_at, e.created_seq,
			COALESCE(a.handle, ''), e.author_id, COALESCE(x.author_id, ''),
			COALESCE(r.id, ''), COALESCE(r.body, ''), COALESCE(r.fields, ''), COALESCE(r.created_seq, 0)
			FROM ticket t CROSS JOIN entry e
			JOIN workspace k ON k.id = e.workspace_id
			LEFT JOIN actor a ON a.id = e.author_id
			LEFT JOIN entry x ON e.type = ? AND x.workspace_id = e.workspace_id AND x.id = e.target_entry_id
			LEFT JOIN entry r ON e.type = ? AND r.workspace_id = e.workspace_id AND r.id = e.target_entry_id AND r.type = ?
				AND r.author_id = e.author_id AND r.created_at = e.created_at
			WHERE t.workspace_id = ? AND e.workspace_id = t.workspace_id AND e.ticket_id = t.id AND t.created_by = ?
			AND e.created_seq > ? AND e.created_at >= ? AND e.state <> ?
			ORDER BY e.created_seq DESC`, api.EntryAnswer, api.EntryFinding, api.EntryReview, w, human, from, since, api.EntryWithdrawn)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for rows.Next() {
			var id, ticketID, key, title, typ, body, fields, by, author, asker, review, rbody, rfields string
			var n, at, seq, rseq int64
			if err := rows.Scan(&id, &ticketID, &key, &n, &title, &typ, &body, &fields, &at, &seq, &by, &author, &asker,
				&review, &rbody, &rfields, &rseq); err != nil {
				rows.Close()
				return nil, err
			}
			if review != "" {
				id, typ, seq, body = review, api.EntryReview, rseq, verdictFirst(rfields, rbody)
			}
			if typ == api.EntryNote && author == core.System("").ID && strings.HasPrefix(body, ticket.LapseNote) {
				continue
			}
			if seen[ticketID] || len(seen) >= RepliesMax || own && asker == human || asked && typ == api.EntryQuestion && answer[id] {
				continue
			}
			// The person's own entry, newer than the rest, answers them.
			seen[ticketID] = true
			if own && author == human {
				continue
			}
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", w, seq), At: at, Source: api.CheckReply, Workspace: key,
				Ticket: fmt.Sprintf("%s-%d", key, n), Object: id, Actor: by, EntryType: typ, Read: "entry.get"}
			if words {
				r.Title, _ = core.CutText(title, 80)
				r.What, _ = core.CutText(ownFirst(typ, body, fields), replyTextLen)
			}
			out = append(out, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Mentions of a person, for FYI (BAT-67; R254): never counted, within
// D71's 7 days, as replies are.

var (
	guardFyiMentions = guard.Declare("fyi_mentions",
		"FYI shows no row for an entry that mentions the person")
	guardMentionSkip = guard.Declare("fyi_mention_skip",
		"FYI shows a mention in a question to the person, which Answer shows, and in an answer to its own question, which You asked shows")
)

// MentionsMax is how many mentions FYI reads in a workspace at most: the
// newest go in, the oldest are left out.
const MentionsMax = 50

// MentionRows lists, for person human (handle), the entries by someone
// else that mention it in workspaces ws, written since since, the newest
// first: FYI rows of source mention, each id the entry's event
// (e<workspace>.<seq>), so the fyi marker dismisses it. A withdrawn entry
// shows none, nor a question to the person by handle (Answer shows it) or
// an answer to the person's own question (You asked shows it). With words
// false a row carries no title or text, for a read that counts them.
func MentionRows(ctx context.Context, q store.Queryer, human, handle string, ws []int64, since int64, words bool) ([]api.CheckRow, error) {
	if guardFyiMentions.Off() {
		return nil, nil
	}
	var out []api.CheckRow
	skip := !guardMentionSkip.Off()
	for _, w := range ws {
		rows, err := q.QueryContext(ctx, `SELECT e.id, k.key, t.number, t.title, e.type, e.body, COALESCE(e.fields, ''), e.created_at, e.created_seq,
			COALESCE(a.handle, ''), COALESCE(e.addressee, ''), COALESCE(x.author_id, '')
			FROM entry_mention m JOIN entry e ON e.workspace_id = m.workspace_id AND e.id = m.entry_id
			JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
			JOIN workspace k ON k.id = e.workspace_id
			LEFT JOIN actor a ON a.id = e.author_id
			LEFT JOIN entry x ON e.type = ? AND x.workspace_id = e.workspace_id AND x.id = e.target_entry_id
			WHERE m.actor_id = ? AND m.workspace_id = ? AND m.created_at >= ? AND e.state <> ?
			ORDER BY e.created_seq DESC`, api.EntryAnswer, human, w, since, api.EntryWithdrawn)
		if err != nil {
			return nil, err
		}
		n := 0
		for rows.Next() {
			var id, key, title, typ, body, fields, by, addressee, asker string
			var num, at, seq int64
			if err := rows.Scan(&id, &key, &num, &title, &typ, &body, &fields, &at, &seq, &by, &addressee, &asker); err != nil {
				rows.Close()
				return nil, err
			}
			if n >= MentionsMax || skip && (typ == api.EntryQuestion && addressee == handle || asker == human) {
				continue
			}
			n++
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", w, seq), At: at, Source: api.CheckMention, Workspace: key,
				Ticket: fmt.Sprintf("%s-%d", key, num), Object: id, Actor: by, EntryType: typ, Read: "entry.get"}
			if words {
				r.Title, _ = core.CutText(title, 80)
				r.What, _ = core.CutText(ownFirst(typ, body, fields), replyTextLen)
			}
			out = append(out, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
