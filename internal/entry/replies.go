package entry

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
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

var guardOwnRecordQuiet = guard.Declare("own_record_quiet",
	"each decision an agent recorded as its own is an FYI row for whoever made its ticket")

var guardReplyOwn = guard.Declare("fyi_reply_own",
	"FYI shows the person's own entries on a ticket it filed, and answers to its own questions, which You asked shows")

var guardReplyNewest = guard.Declare("reply_newest",
	"each ticket a person filed brings its every entry of 7 days into FYI's read, which shows one")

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
// (BAT-212), and a correction of one, a lapsed claim's note, of which only its agent is told
// (BAT-247), and a decision an agent recorded as its own, which waits
// under Ratify (BAT-185). A finding written with its
// review, in the same review.submit, folds into the review's row (R294):
// the row leads to the review and its words start with the verdict. With
// words false a row carries no title or text, for a read that counts them.
// The read starts at days, a time no later than since whose place in each
// workspace is known.
func Replies(ctx context.Context, q store.Queryer, human string, answer map[string]bool, ws []int64, days *store.Since, since int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	own, asked := !guardReplyOwn.Off(), !guardReplySkipsAsked.Off()
	fixes := map[string]bool{} // the corrections of the questions in answer
	if len(answer) > 0 && !guardCorrectedQuestionOnce.Off() {
		if err := eachCorrection(ctx, q, slices.Collect(maps.Keys(answer)), func(_ string, c Correction, _ string, _ int64) { fixes[c.ID] = true }); err != nil {
			return nil, err
		}
	}
	// counts is when entry x of a ticket is the one that its row can show: the
	// entries it skips leave the ticket to an older one.
	counts, skips := "", []any{}
	if !guardOwnRecordQuiet.Off() {
		counts += ` AND NOT EXISTS (SELECT 1 FROM decision d WHERE d.workspace_id = x.workspace_id AND d.id = x.decision_id
			AND d.source IS NOT NULL AND d.raised_by_kind = 'agent' AND d.raised_by = x.author_id)`
	}
	counts += fmt.Sprintf(" AND NOT (x.type = ? AND x.author_id = ? AND substr(x.body, 1, %d) = ?)", len(ticket.LapseNote))
	skips = append(skips, api.EntryNote, core.System("").ID, ticket.LapseNote)
	if own {
		counts += ` AND NOT (x.type = ? AND EXISTS (SELECT 1 FROM entry y WHERE y.workspace_id = x.workspace_id AND y.id = x.target_entry_id AND y.author_id = ?))`
		skips = append(skips, api.EntryAnswer, human)
	}
	if asked && len(answer) > 0 {
		counts += " AND NOT (x.type = ? AND x.id IN " + store.Marks(len(answer)) + ")"
		skips = append(skips, api.EntryQuestion)
		for id := range answer {
			skips = append(skips, id)
		}
	}
	if asked && len(fixes) > 0 {
		counts += " AND x.id NOT IN " + store.Marks(len(fixes))
		for id := range fixes {
			skips = append(skips, id)
		}
	}
	only := "="
	if guardReplyNewest.Off() {
		only = "<="
	}
	for _, w := range ws {
		from, err := days.Seq(ctx, q, w)
		if err != nil {
			return nil, err
		}
		// The person's tickets first, each with the place of its newest entry
		// that counts (n), walked back from the newest by entry_ticket_seq;
		// then those entries whole, of the newest RepliesMax tickets alone
		// (top). CROSS JOIN keeps that order on SQLite.
		// r is the review a finding names as its target, by the finding's
		// author in the same write: only review.submit gives a finding a
		// target, and it writes the review and its findings at one time.
		args := append([]any{from, since, api.EntryWithdrawn}, skips...)
		args = append(args, w, human, RepliesMax, api.EntryFinding, api.EntryReview, w, from)
		rows, err := q.QueryContext(ctx, `WITH n AS MATERIALIZED (SELECT t.id AS id, (SELECT x.created_seq FROM entry x
				WHERE x.workspace_id = t.workspace_id AND x.ticket_id = t.id AND x.created_seq > ? AND x.created_at >= ? AND x.state <> ?`+counts+`
				ORDER BY x.created_seq DESC LIMIT 1) AS seq FROM ticket t WHERE t.workspace_id = ? AND t.created_by = ?),
			top AS MATERIALIZED (SELECT n.id AS id, n.seq AS seq FROM n WHERE n.seq IS NOT NULL ORDER BY n.seq DESC LIMIT ?)
			SELECT e.id, e.ticket_id, k.key, t.number, t.title, e.type, e.body, COALESCE(e.fields, ''), e.created_at, e.created_seq,
			COALESCE(a.handle, ''), e.author_id, COALESCE(r.id, ''), COALESCE(r.body, ''), COALESCE(r.fields, ''), COALESCE(r.created_seq, 0)
			FROM top CROSS JOIN entry e
			JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
			JOIN workspace k ON k.id = e.workspace_id
			LEFT JOIN actor a ON a.id = e.author_id
			LEFT JOIN entry r ON e.type = ? AND r.workspace_id = e.workspace_id AND r.id = e.target_entry_id AND r.type = ?
				AND r.author_id = e.author_id AND r.created_at = e.created_at
			WHERE e.workspace_id = ? AND e.ticket_id = top.id AND e.created_seq `+only+` top.seq AND e.created_seq > ?
			ORDER BY e.created_seq DESC`, args...)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for rows.Next() {
			var id, ticketID, key, title, typ, body, fields, by, author, review, rbody, rfields string
			var n, at, seq, rseq int64
			if err := rows.Scan(&id, &ticketID, &key, &n, &title, &typ, &body, &fields, &at, &seq, &by, &author,
				&review, &rbody, &rfields, &rseq); err != nil {
				rows.Close()
				return nil, err
			}
			if review != "" {
				id, typ, seq, body = review, api.EntryReview, rseq, verdictFirst(rfields, rbody)
			}
			if seen[ticketID] {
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
// an answer to the person's own question (You asked shows it). Beside them
// stand the notes that reply to an entry the person wrote (fields.target),
// of source replied: one that mentions them too is shown once, as a reply.
// A correction of an entry that was for the person, by its root (Roots),
// stands in its place with corrects, the root's type: source replied when
// the root replied to them, answered their question or is one they answered,
// else mention. Of an entry and its corrections the newest is shown; one
// taken back since it was told has a row of its own event (takenBack), with
// the words that hold now. A question that is in the person's Answer, which
// inAnswer says of those named, has its corrections there and no row.
// With words false a row carries no title or text, for a read that counts
// them. The replies are found by their events' audience, from days on, a
// time no later than since whose place in each workspace is known.
func MentionRows(ctx context.Context, q store.Queryer, human, handle string, ws []int64, days *store.Since, since int64, words bool, inAnswer func(ids []string) (map[string]bool, error)) ([]api.CheckRow, error) {
	if guardFyiMentions.Off() {
		return nil, nil
	}
	var out []api.CheckRow
	skip := !guardMentionSkip.Off()
	replied := api.EntryNote
	if guardFyiReplied.Off() {
		replied = ""
	}
	corrected := api.EntryCorrection
	if guardCorrectedFyi.Off() {
		corrected = ""
	}
	for _, w := range ws {
		from, err := days.Seq(ctx, q, w)
		if err != nil {
			return nil, err
		}
		// CROSS JOIN reads the person's audience rows first on SQLite, which
		// would walk the workspace's every event.
		rows, err := q.QueryContext(ctx, `SELECT e.id, k.key, t.number, t.title, e.type, e.body, COALESCE(e.fields, ''), e.created_at, e.created_seq,
			COALESCE(a.handle, ''), COALESCE(e.addressee, ''), COALESCE(x.author_id, ''), m.replied
			FROM (SELECT workspace_id, entry_id, 0 AS replied FROM entry_mention WHERE actor_id = ? AND workspace_id = ? AND created_at >= ?
				UNION ALL SELECT r.workspace_id, r.id, CASE WHEN r.type = ? THEN 2 ELSE 1 END FROM event_audience u CROSS JOIN event v
					JOIN entry r ON r.workspace_id = v.workspace_id AND r.id = v.object_id
					JOIN entry y ON y.workspace_id = r.workspace_id AND y.id = r.target_entry_id
					WHERE v.workspace_id = u.workspace_id AND v.seq = u.seq AND u.workspace_id = ? AND u.party = ? AND u.seq > ?
					AND v.type = ? AND (r.type = ? AND y.author_id = ? OR r.type = ?) AND r.created_at >= ? AND r.author_id <> ?) m
			JOIN entry e ON e.workspace_id = m.workspace_id AND e.id = m.entry_id
			JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
			JOIN workspace k ON k.id = e.workspace_id
			LEFT JOIN actor a ON a.id = e.author_id
			LEFT JOIN entry x ON e.type = ? AND x.workspace_id = e.workspace_id AND x.id = e.target_entry_id
			WHERE e.state <> ?
			ORDER BY e.created_seq DESC, m.replied DESC`, human, w, since, api.EntryCorrection, w, core.AudienceActor+human, from, EventAppended,
			replied, human, corrected, since, human,
			api.EntryAnswer, api.EntryWithdrawn)
		if err != nil {
			return nil, err
		}
		var found []mentionRow
		var corrections []string
		for rows.Next() {
			var x mentionRow
			var key, title, body, fields, by, addressee, asker string
			var num, at, seq int64
			if err := rows.Scan(&x.Object, &key, &num, &title, &x.EntryType, &body, &fields, &at, &seq, &by, &addressee, &asker, &x.reply); err != nil {
				rows.Close()
				return nil, err
			}
			if skip && (x.EntryType == api.EntryQuestion && addressee == handle || asker == human) {
				continue
			}
			x.seq, x.ID, x.At, x.Source, x.Workspace = seq, fmt.Sprintf("e%d.%d", w, seq), at, api.CheckMention, key
			x.Ticket, x.Actor, x.Read = fmt.Sprintf("%s-%d", key, num), by, "entry.get"
			if x.reply == 1 {
				x.Source = api.CheckReplied
			}
			if words {
				x.Title, _ = core.CutText(title, 80)
				x.What, _ = core.CutText(ownFirst(x.EntryType, body, fields), replyTextLen)
			}
			if x.EntryType == api.EntryCorrection {
				corrections = append(corrections, x.Object)
			}
			found = append(found, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		back, err := takenBack(ctx, q, w, human, from, since)
		if err != nil {
			return nil, err
		}
		for _, x := range back {
			corrections = append(corrections, x.Object)
		}
		roots, err := Roots(ctx, q, w, human, corrections)
		if err != nil {
			return nil, err
		}
		if back, err = wordsBack(ctx, q, w, back, roots, words); err != nil {
			return nil, err
		}
		if found = append(found, back...); len(back) > 0 {
			slices.SortStableFunc(found, func(a, b mentionRow) int { return cmp.Compare(b.seq, a.seq) })
		}
		answer := map[string]bool{}
		if inAnswer != nil && !guardCorrectedQuestionOnce.Off() {
			var open []string
			for _, r := range roots {
				if r.Type == api.EntryQuestion && r.State == api.EntryOpen {
					open = append(open, r.ID)
				}
			}
			if len(open) > 0 {
				if answer, err = inAnswer(open); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, newestOf(found, roots, human, answer)...)
	}
	return out, nil
}

// mentionRow is a row MentionRows found: reply is 0 for a mention, 1 for a
// reply to the reader's entry and 2 for a correction addressed to it, which
// may be for being assigned to its ticket. seq is its event's, and fix the
// correction it is about when that is not Object: one taken back.
type mentionRow struct {
	api.CheckRow
	reply, seq int64
	fix        string
}

// takenBack lists the corrections withdrawn since since, in workspace w,
// whose withdrawal was addressed to human (takenBackAudience), or to the
// assigned of its ticket: rows of the withdrawal, each with its correction
// as Object until wordsBack.
func takenBack(ctx context.Context, q store.Queryer, w int64, human string, from, since int64) ([]mentionRow, error) {
	if guardTakenBackFyi.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT r.id, k.key, t.number, t.title, v.at, v.seq, COALESCE(a.handle, ''),
		CASE WHEN EXISTS (SELECT 1 FROM entry_mention m WHERE m.workspace_id = r.workspace_id AND m.entry_id = r.id AND m.actor_id = ?) THEN 0 ELSE 2 END
		FROM event_audience u CROSS JOIN event v
		JOIN entry r ON r.workspace_id = v.workspace_id AND r.id = v.object_id
		JOIN ticket t ON t.workspace_id = r.workspace_id AND t.id = r.ticket_id
		JOIN workspace k ON k.id = r.workspace_id
		LEFT JOIN actor a ON a.id = v.actor_id
		WHERE v.workspace_id = u.workspace_id AND v.seq = u.seq AND u.workspace_id = ? AND u.party = ? AND u.seq > ?
		AND v.type = ? AND v.at >= ? AND v.actor_id <> ? AND r.type = ? AND r.state = ?`,
		human, w, core.AudienceActor+human, from, EventStateSet, since, human, api.EntryCorrection, api.EntryWithdrawn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []mentionRow
	for rows.Next() {
		var x mentionRow
		var num int64
		if err := rows.Scan(&x.Object, &x.Workspace, &num, &x.Title, &x.At, &x.seq, &x.Actor, &x.reply); err != nil {
			return nil, err
		}
		x.ID, x.Source, x.Read, x.TakenBack, x.fix = fmt.Sprintf("e%d.%d", w, x.seq), api.CheckMention, "entry.get", true, x.Object
		x.Ticket = fmt.Sprintf("%s-%d", x.Workspace, num)
		out = append(out, x)
	}
	return out, rows.Err()
}

// wordsBack gives each of back the entry whose words hold since: its root's
// newest correction, else the root. One whose root is withdrawn, or whose
// words did not hold when it was withdrawn, is left out.
func wordsBack(ctx context.Context, q store.Queryer, w int64, back []mentionRow, roots map[string]*Root, words bool) ([]mentionRow, error) {
	var ids []string
	for _, x := range back {
		ids = append(ids, roots[x.fix].ID)
	}
	on, err := corrections(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	back = slices.DeleteFunc(back, func(x mentionRow) bool {
		r := roots[x.fix]
		return r.ID == "" || r.State == api.EntryWithdrawn || on[r.ID].back != x.fix
	})
	at := map[string][]int{}
	var holds []string
	for i := range back {
		x := &back[i]
		if x.Object = roots[x.fix].ID; on[x.Object].ID != "" {
			x.Object = on[x.Object].ID
		}
		if at[x.Object] == nil {
			holds = append(holds, x.Object)
		}
		at[x.Object] = append(at[x.Object], i)
	}
	return back, store.EachIn(ctx, q, "SELECT id, type, body, COALESCE(fields, '') FROM entry WHERE workspace_id = ? AND id IN (?...)", []any{w}, holds, func(rows *sql.Rows) error {
		var id, typ, body, fields string
		if err := rows.Scan(&id, &typ, &body, &fields); err != nil {
			return err
		}
		for _, i := range at[id] {
			x := &back[i]
			if x.EntryType = typ; !words {
				x.Title = ""
				continue
			}
			x.Title, _ = core.CutText(x.Title, 80)
			x.What, _ = core.CutText(ownFirst(typ, body, fields), replyTextLen)
		}
		return nil
	})
}

// newestOf is found, newest first, as MentionRows gives it to human: each
// entry once, and of an entry and its corrections, whose roots are roots,
// the newest alone, and none of a question in answer; MentionsMax at most.
func newestOf(found []mentionRow, roots map[string]*Root, human string, answer map[string]bool) []api.CheckRow {
	var out []api.CheckRow
	seen := map[string]bool{}
	for _, x := range found {
		root := x.Object
		if r := roots[cmp.Or(x.fix, x.Object)]; r != nil {
			if answer[r.ID] {
				seen[r.ID], seen[x.Object] = true, true
				continue
			}
			as := r.ToldAs(human)
			if as == "" && x.reply == 2 && !guardCorrectedForMe.Off() {
				continue
			}
			if as != "" && !guardCorrectedFyi.Off() {
				x.Source, x.Corrects = as, r.Type
			} else if x.TakenBack {
				x.Corrects = r.Type
			}
			if r.ID != "" && !guardCorrectedOnce.Off() {
				root = r.ID
			}
		}
		if len(out) >= MentionsMax || seen[root] || seen[x.Object] {
			continue
		}
		seen[root], seen[x.Object] = true, true
		out = append(out, x.CheckRow)
	}
	return out
}
