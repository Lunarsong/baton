package needs

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/seen"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// News (BAT-240): what happened to the caller's own things after a cursor
// the caller holds. A waiting row comes from the state now and leaves when
// it is handled; a news row comes from an event and leaves when the cursor
// passes it. The read moves nothing, so a lost reply repeats rows and
// never drops one, and next_since passes only the rows the answer carries.

var (
	guardNewsOwn = guard.Declare("needs_news_own",
		"news lists every such event on the tickets the caller holds or is assigned, not only those on its own decisions, questions and waits")
	guardNewsPlace = guard.Declare("needs_news_place",
		"next_since is each workspace's head though rows were left for the next read, which never gives them")
	guardNewsRestart = guard.Declare("needs_news_restart",
		"a cursor of another epoch, or one past its workspace's head, is read from as it stands, so the events up to it are never given")
	guardNewsCut = guard.Declare("needs_news_cut",
		"a marked place is read from as a bare number, so news a restore replaced under the same numbers is never given")
	guardNewsLeftOut = guard.Declare("needs_news_left_out",
		"a workspace since names that the caller may not read is dropped without a word")
	guardClaimLapsing = guard.Declare("needs_claim_lapsing",
		"an agent is not told that its claim is about to lapse")
)

// newsCursor is since as sent: each workspace's place, or none for
// since=session.
type newsCursor map[string]api.Place

// parseNews reads since=KEY:seq,... or session.
func parseNews(s string) (newsCursor, error) {
	at := newsCursor{}
	if s == api.SinceSession {
		return at, nil
	}
	for _, part := range strings.Split(s, ",") {
		key, place, ok := api.ParsePlace(part)
		if !ok {
			return nil, problem.Validation("since", "since is the last answer's next_since, KEY:seq-mark, comma-separated, as PA:1131-1a2b3c4d or PA:1131, or session.")
		}
		if _, dup := at[key]; dup {
			return nil, problem.Validation("since", fmt.Sprintf("since names %s twice.", key))
		}
		at[key] = place
	}
	return at, nil
}

// checkNews refuses what since, epoch and section=news do not go with.
func checkNews(in *api.NeedsGetIn) error {
	switch {
	case in.Since == "" && in.Section == api.SectionNews:
		return problem.Validation("since", "section=news needs since: the last answer's next_since, or session for where this session's digest last read.")
	case in.Since == "" && in.Epoch != "":
		return problem.Validation("epoch", "epoch says which server since came from: send it with since.")
	case in.Section == api.SectionNews && in.Cursor != "":
		return problem.Validation("cursor", "news goes on by next_since: send it as since, with no cursor.")
	}
	return nil
}

// newsSpace is one workspace's news: the place it is read from, how many
// rows follow it, the first of them with the place of each, and when the event
// at that place was.
type newsSpace struct {
	space
	from   api.Place
	fromAt int64
	total  int
	rows   []api.CheckRow
	places []api.Place
}

// newsRead is a read's news.
type newsRead struct {
	epoch                        string
	spaces                       []*newsSpace
	left                         newsCursor
	leftOut, restarted, fromHead []string
	// order is the space of each row, in the order they are given.
	order []*newsSpace
	rows  []api.CheckRow
	// shown is how many rows the answer may give: those of the workspace
	// asked for.
	shown int
}

// readNews reads the news of actor a in spaces after at, limit rows in all,
// those of workspace only when it is set: one statement for the epoch, one
// a workspace, and seen.Since's for each workspace with no cursor that
// holds.
func readNews(ctx context.Context, q store.Queryer, a *core.Actor, spaces []space, at newsCursor, in *api.NeedsGetIn, limit int) (*newsRead, error) {
	n := &newsRead{left: newsCursor{}}
	if err := q.QueryRowContext(ctx, "SELECT epoch FROM instance WHERE id = 1").Scan(&n.epoch); err != nil {
		return nil, err
	}
	restored := in.Epoch != "" && in.Epoch != n.epoch && !guardNewsRestart.Off()
	for key, place := range at {
		if slices.ContainsFunc(spaces, func(s space) bool { return s.key == key }) || guardNewsLeftOut.Off() {
			continue
		}
		n.leftOut = append(n.leftOut, key)
		// A restore voids this place too: with none, the workspace starts
		// as one since leaves out once the caller may read it.
		if !restored {
			n.left[key] = place
		}
	}
	slices.Sort(n.leftOut)
	for _, s := range spaces {
		ns := &newsSpace{space: s}
		place, named := at[s.key]
		if named && !restored && (place.Seq <= s.head || guardNewsRestart.Off()) {
			ns.from = place
			held, err := ns.read(ctx, q, a, limit)
			if err != nil {
				return nil, err
			}
			if held {
				n.spaces = append(n.spaces, ns)
				continue
			}
			// The place is another event's now: read again from where one with
			// no place starts.
			ns = &newsSpace{space: s}
		}
		if named || restored {
			n.restarted = append(n.restarted, s.key)
		}
		switch {
		case a.SessionID == "":
			ns.from, n.fromHead = api.PlaceAt(s.head, s.headHash), append(n.fromHead, s.key)
		default:
			mark, err := seen.Since(ctx, q, a.SessionID, a.ID, s.id)
			if err != nil {
				return nil, err
			}
			ns.from = api.Place{Seq: min(mark, s.head)}
		}
		if _, err := ns.read(ctx, q, a, limit); err != nil {
			return nil, err
		}
		n.spaces = append(n.spaces, ns)
	}
	n.merge(in.Workspace, limit)
	return n, nil
}

// merge orders the spaces' rows by time, limit in all, each space's in its
// events' order whatever their times say: the rows given of a workspace
// are always its first, so its cursor passes none that is not.
func (n *newsRead) merge(only string, limit int) {
	next := map[*newsSpace]int{}
	for _, s := range n.spaces {
		if only == "" || s.key == only {
			n.shown += s.total
		}
	}
	for len(n.rows) < limit {
		var first *newsSpace
		for _, s := range n.spaces {
			if i := next[s]; i < len(s.rows) && (only == "" || s.key == only) && (first == nil || s.rows[i].At < first.rows[next[first]].At) {
				first = s
			}
		}
		if first == nil {
			return
		}
		n.rows, n.order = append(n.rows, first.rows[next[first]]), append(n.order, first)
		next[first]++
	}
}

// section is News as the answer gives it.
func (n *newsRead) section() api.NeedsSection {
	s := api.NeedsSection{Section: api.SectionNews}
	if n == nil {
		return s
	}
	for _, x := range n.spaces {
		s.Count += x.total
	}
	s.Checks, s.More = fittedChecks(n.rows), n.shown-len(n.rows)
	return s
}

// place sets the answer's next_since for its first given news rows: past
// every event a workspace was read to when none of its rows is left, else
// its last row given, else where it was.
func (n *newsRead) place(out *api.NeedsGetOut) {
	if n == nil {
		return
	}
	given := 0
	for _, s := range out.Sections {
		if s.Section == api.SectionNews {
			given = len(s.Checks)
		}
	}
	count := map[*newsSpace]int{}
	for _, s := range n.order[:given] {
		count[s]++
	}
	at := newsCursor{}
	for key, place := range n.left {
		at[key] = place
	}
	for _, s := range n.spaces {
		switch c := count[s]; {
		case c == s.total || guardNewsPlace.Off():
			at[s.key] = api.PlaceAt(s.head, s.headHash)
		case c > 0:
			at[s.key] = s.places[c-1]
		default:
			at[s.key] = s.from
		}
	}
	keys := make([]string, 0, len(at))
	for key := range at {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for i, key := range keys {
		keys[i] = key + ":" + at[key].String()
	}
	out.Epoch, out.NextSince = n.epoch, strings.Join(keys, ",")
	if out.NextSince == "" {
		out.NextSince = api.SinceSession
	}
	out.LeftOut, out.Restarted, out.FromHead = n.leftOut, n.restarted, n.fromHead
}

// mark marks as new the waiting rows that began after their workspace's
// cursor event, and the questions corrected since.
func (n *newsRead) mark(rows []api.OwedRow, checks ...[]api.CheckRow) {
	if n == nil {
		return
	}
	at := map[string]int64{}
	for _, s := range n.spaces {
		at[s.key] = s.fromAt
	}
	began := func(ws string, when int64) bool {
		from, ok := at[ws]
		return ok && when > from
	}
	for i := range rows {
		rows[i].New = began(rows[i].Workspace, max(rows[i].Since, rows[i].Told))
	}
	for _, list := range checks {
		for i := range list {
			list[i].New = began(list[i].Workspace, list[i].At)
		}
	}
}

// ownAudience keeps, of the events addressed to the caller, those on its
// own things: the audience names too whoever holds or is assigned the
// ticket. A question's change of state is news when it is the one that
// left it answered, with an entry already written. An answer by another
// session of the caller's agent to a question that names no one is news to
// the session that asked, and once it is gone to the others
// (entry.ToldSession).
var ownAudience = ` AND (e.type IN ('decision.answered', 'decision.defaulted', 'decision.superseded', 'decision.moot', 'decision.withdrawn', 'decision.reclassified', 'ratification.stood')
		AND EXISTS (SELECT 1 FROM decision d WHERE d.workspace_id = e.workspace_id AND d.id = e.object_id AND d.raised_by = ?)
	OR e.type IN ('wait.satisfied', 'wait.closed', 'wait.cancelled')
		AND EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = e.workspace_id AND w.id = e.object_id AND w.owed_to = ?)
	OR e.type = 'entry.appended'
		AND EXISTS (SELECT 1 FROM entry x JOIN entry y ON y.workspace_id = x.workspace_id AND y.id = x.target_entry_id
			WHERE x.workspace_id = e.workspace_id AND x.id = e.object_id AND x.type = 'answer' AND y.type = 'question' AND y.author_id = ?
				AND (e.actor_id <> y.author_id OR e.actor_session_id <> y.author_session_id AND ` + entry.ToldSession("y") + `))
	OR e.type = 'entry.state_set'
		AND EXISTS (SELECT 1 FROM entry x WHERE x.workspace_id = e.workspace_id AND x.id = e.object_id AND x.type = 'question' AND x.author_id = ?
			AND x.state = 'answered' AND x.closed_at = e.at AND (e.actor_id <> x.author_id OR ` + entry.ToldSession("x") + `)))`

// anyAudience is ownAudience with needs_news_own off.
const anyAudience = ` AND e.type IN ('decision.answered', 'decision.defaulted', 'decision.superseded', 'decision.moot', 'decision.withdrawn', 'decision.reclassified', 'ratification.stood',
	'wait.satisfied', 'wait.closed', 'wait.cancelled') AND ? <> '' AND ? <> '' AND ? <> '' AND CAST(? AS TEXT) IS NOT NULL AND CAST(? AS BIGINT) >= 0 AND CAST(? AS TEXT) IS NOT NULL
	AND ? <> '' AND CAST(? AS TEXT) IS NOT NULL AND CAST(? AS BIGINT) >= 0 AND CAST(? AS TEXT) IS NOT NULL`

// newsQuery reads a workspace's news: the time and the hash of the event at
// the cursor;
// then the first rows after it, up to the head the read saw, with how many
// there are; each with what its words name. The events addressed to the
// caller are found by event_audience's key: CROSS JOIN keeps SQLite, which
// has no statistics, from walking the workspace's every event after the
// cursor instead. The losses of its claims, which address no one, are found
// by event_type; a loss is the claim's own, or for a takeover the one it
// replaced. The caller's own acts are left out, but another session's of its
// agent on an entry (ownAudience), its releases among them, so
// a release here is a move or a close by someone else that ended the claim;
// but a lapse and a session's end are news, whichever command found them.
// A lapse whose ticket has gone back to ready since is told by that: the
// return comes after it (r.seq > e.seq), which keeps PostgreSQL on
// event_object instead of hashing the workspace's events.
func newsQuery(audience string) string {
	return `SELECT COALESCE((SELECT c.at FROM event c WHERE c.workspace_id = ? AND c.seq = ?), 0),
	COALESCE((SELECT c.hash FROM event c WHERE c.workspace_id = ? AND c.seq = ?), ''), COALESCE(n.total, 0),
	COALESCE(e.seq, 0), COALESCE(e.at, 0), COALESCE(e.type, ''), COALESCE(e.actor, ''), COALESCE(e.payload, ''), COALESCE(e.redacted, 0), COALESCE(e.object_id, ''), COALESCE(e.hash, ''),
	COALESCE(d.number, 0), COALESCE(d.question, ''), COALESCE(d.options, ''), COALESCE(t.number, 0),
	COALESCE(w.kind, ''), COALESCE(w.target, ''), COALESCE(w.condition, ''), COALESCE(wt.number, 0), COALESCE(wd.number, 0), COALESCE(wa.handle, '')
	FROM (SELECT 1 AS one) o LEFT JOIN (SELECT m.workspace_id, m.seq, COUNT(*) OVER () AS total FROM (
		SELECT a.workspace_id, a.seq FROM event_audience a CROSS JOIN event e
			WHERE e.workspace_id = a.workspace_id AND e.seq = a.seq AND a.workspace_id = ? AND a.party = ? AND a.seq > ? AND a.seq <= ?
				AND (e.actor_id <> ? OR e.type IN ('entry.appended', 'entry.state_set') AND e.actor_session_id <> COALESCE(NULLIF(?, ''), e.actor_session_id))` + audience + `
		UNION ALL
		SELECT e.workspace_id, e.seq FROM event e JOIN claim c ON c.workspace_id = e.workspace_id AND c.id = e.object_id
			LEFT JOIN claim p ON p.workspace_id = c.workspace_id AND p.id = c.replaces
			WHERE e.workspace_id = ? AND e.type IN ('claim.taken_over', 'claim.broken', 'claim.expired', 'claim.revoked', 'claim.returned', 'claim.released') AND e.seq > ? AND e.seq <= ?
			AND CASE WHEN e.type = 'claim.taken_over' THEN p.actor_id ELSE c.actor_id END = ? AND (e.actor_id <> ? OR e.type IN ('claim.expired', 'claim.revoked'))
			AND NOT (e.type = 'claim.expired' AND EXISTS (SELECT 1 FROM event r WHERE r.workspace_id = e.workspace_id AND r.object_id = e.object_id
				AND r.type || '' = 'claim.returned' AND r.seq > e.seq AND r.seq <= ?))
		) m ORDER BY m.seq LIMIT ?) n ON 1 = 1
	LEFT JOIN event e ON e.workspace_id = n.workspace_id AND e.seq = n.seq
	LEFT JOIN decision d ON d.workspace_id = e.workspace_id AND d.id = e.object_id
	LEFT JOIN wait w ON w.workspace_id = e.workspace_id AND w.id = e.object_id
	LEFT JOIN entry x ON x.workspace_id = e.workspace_id AND x.id = e.object_id
	LEFT JOIN claim c ON c.workspace_id = e.workspace_id AND c.id = e.object_id
	LEFT JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = COALESCE(w.ticket_id, x.ticket_id, c.ticket_id)
	LEFT JOIN ticket wt ON w.kind = 'ticket' AND wt.workspace_id = w.workspace_id AND wt.id = w.target
	LEFT JOIN decision wd ON w.kind = 'decision' AND wd.workspace_id = w.workspace_id AND wd.id = w.target
	LEFT JOIN actor wa ON w.kind = 'actor' AND wa.id = w.target
	ORDER BY n.seq`
}

// read reads s's news of actor a after s.from, its first limit rows. It
// reports whether s.from holds: a marked place whose event is another, or
// none, does not, and its rows are not to be given.
func (s *newsSpace) read(ctx context.Context, q store.Queryer, a *core.Actor, limit int) (bool, error) {
	audience := ownAudience
	if guardNewsOwn.Off() {
		audience = anyAudience
	}
	session := agentSession(a)
	now, _ := core.NowOf(ctx)
	rows, err := q.QueryContext(ctx, newsQuery(audience), s.id, s.from.Seq, s.id, s.from.Seq,
		s.id, core.AudienceActor+a.ID, s.from.Seq, s.head, a.ID, session, a.ID, a.ID, a.ID, session, now, session, a.ID, session, now, session,
		s.id, s.from.Seq, s.head, a.ID, a.ID, s.head, limit)
	if err != nil {
		return false, fmt.Errorf("news of %s: %w", s.key, err)
	}
	defer rows.Close()
	var fromHash string
	died := map[int]string{}   // the claims that ran out or ended with their session, by row
	marked := map[int]string{} // the entries questions were marked answered with, by row
	for rows.Next() {
		var e newsEvent
		if err := rows.Scan(&s.fromAt, &fromHash, &s.total, &e.seq, &e.at, &e.typ, &e.actor, &e.payload, &e.redacted, &e.object, &e.hash,
			&e.decision, &e.question, &e.options, &e.ticket, &e.kind, &e.target, &e.condition, &e.onTicket, &e.onDecision, &e.onActor); err != nil {
			return false, err
		}
		if e.seq > 0 {
			if e.typ == entry.EventStateSet && e.redacted == 0 {
				var pl struct {
					Answer string `json:"answer"`
				}
				_ = json.Unmarshal([]byte(e.payload), &pl)
				marked[len(s.rows)] = pl.Answer
			}
			if e.redacted == 0 && slices.Contains([]string{"claim.expired", "claim.revoked", "claim.returned"}, e.typ) {
				died[len(s.rows)] = e.object
			}
			s.rows, s.places = append(s.rows, s.row(&e)), append(s.places, api.PlaceAt(e.seq, e.hash))
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if s.from.Cut(fromHash) && !guardNewsCut.Off() {
		return false, nil
	}
	if err := s.lost(ctx, q, a, died); err != nil {
		return false, err
	}
	// Such a row names the entry and gives its words, as an answer's does.
	for i, id := range marked {
		var body string
		err := q.QueryRowContext(ctx, "SELECT body FROM entry WHERE workspace_id = ? AND id = ?", s.id, id).Scan(&body)
		if store.IsNoRows(err) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("news of %s: %w", s.key, err)
		}
		s.rows[i].Object, s.rows[i].What = id, mdref.OwnWordsFirst(body)
	}
	return true, s.corrected(ctx, q)
}

// corrected gives the rows of answers that were corrected since their
// newest correction's words (BAT-316).
func (s *newsSpace) corrected(ctx context.Context, q store.Queryer) error {
	var ids []string
	for _, r := range s.rows {
		if r.Source == api.NewsQuestionAnswered && r.What != "" {
			ids = append(ids, r.Object)
		}
	}
	newer, err := entry.Corrections(ctx, q, ids)
	if err != nil {
		return fmt.Errorf("news of %s: %w", s.key, err)
	}
	for i, r := range s.rows {
		if c, ok := newer[r.Object]; ok && r.Source == api.NewsQuestionAnswered && r.What != "" {
			s.rows[i].What = mdref.OwnWordsFirst(c.Body)
		}
	}
	return nil
}

// lost puts, in the rows of claims that died, by row, what became of each
// claim's ticket since: quiet, back in ready or held by another. The row of
// one that is none of them keeps its own words.
func (s *newsSpace) lost(ctx context.Context, q store.Queryer, a *core.Actor, died map[int]string) error {
	now, ok := core.NowOf(ctx)
	if len(died) == 0 || a.Kind != core.KindAgent || !ok {
		return nil
	}
	words := map[string]string{}
	for _, read := range []func(context.Context, store.Queryer, string, []int64, string, int64) ([]api.LostTicket, error){ticket.Lost, ticket.LostTo} {
		lost, err := read(ctx, q, a.ID, []int64{s.id}, "", now)
		if err != nil {
			return fmt.Errorf("news of %s: %w", s.key, err)
		}
		for i := range lost {
			words[lost[i].Claim] = lost[i].Words()
		}
	}
	for i, claim := range died {
		if w := words[claim]; w != "" {
			s.rows[i].What = w
		}
	}
	return nil
}

// newsEvent is one event newsQuery reads, with what its words name.
type newsEvent struct {
	seq, at                           int64
	typ, actor, payload, object, hash string
	redacted                          int64
	decision, ticket                  int64
	question, options                 string
	kind, target, condition           string
	onTicket, onDecision              int64
	onActor                           string
}

// row is event e as a news row; one redacted since has no words.
func (s *newsSpace) row(e *newsEvent) api.CheckRow {
	r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", s.id, e.seq), At: e.at, Workspace: s.key, Object: e.object, Read: "ticket.get"}
	var by struct {
		Handle string `json:"handle"`
		Kind   string `json:"kind"`
	}
	_ = json.Unmarshal([]byte(e.actor), &by)
	if by.Kind != core.KindSystem {
		r.Actor = by.Handle
	}
	if e.ticket > 0 {
		r.Ticket = fmt.Sprintf("%s-%d", s.key, e.ticket)
	}
	switch {
	case e.decision > 0:
		n := decision.NewsOf(e.typ, e.payload, e.options)
		r.Object, r.Read, r.What = fmt.Sprintf("%s-D%d", s.key, e.decision), "decision.get", e.question
		r.Source, r.Option, r.Answer, r.Target, r.Reason, r.Truncated = n.Source, n.Option, n.Answer, n.By, n.Reason, n.Truncated
	case e.kind != "":
		name := e.onActor
		if e.onTicket > 0 {
			name = fmt.Sprintf("%s-%d", s.key, e.onTicket)
		} else if e.onDecision > 0 {
			name = fmt.Sprintf("%s-D%d", s.key, e.onDecision)
		}
		n := wait.NewsOf(e.typ, e.payload, e.kind, e.target, e.condition, name)
		r.Source, r.Target, r.What = n.Source, n.Target, n.What
	case strings.HasPrefix(e.typ, "claim."):
		r.Source, r.Code = api.NewsClaimLost, strings.TrimPrefix(e.typ, "claim.")
		var pl struct {
			Reason  string `json:"reason"`
			MovedTo string `json:"moved_to"`
		}
		_ = json.Unmarshal([]byte(e.payload), &pl)
		switch r.Code {
		case "released":
			r.Code, r.What = "closed", "your claim ended: the ticket was closed"
			if pl.MovedTo != "" {
				r.Code, r.What = "moved", "your claim ended: the ticket was moved to "+pl.MovedTo
			}
		case "taken_over":
			r.What = "your claim was taken over"
		case "broken":
			r.What = "your claim was broken"
		case "revoked":
			r.What, r.Actor = "your claim ended with your session", ""
		case "returned":
			r.What = "your claim lapsed, and the ticket went back to " + pl.MovedTo
		default:
			r.What, r.Actor = "your claim lapsed", ""
		}
		if pl.Reason != "" {
			r.What += ": " + pl.Reason
		}
	default:
		var pl struct {
			Body string `json:"body"`
		}
		_ = json.Unmarshal([]byte(e.payload), &pl)
		r.Source, r.Read, r.What = api.NewsQuestionAnswered, "entry.get", mdref.OwnWordsFirst(pl.Body)
	}
	if e.redacted != 0 {
		r.What, r.Option, r.Answer, r.Target, r.Reason, r.Truncated = "", "", "", "", "", false
	}
	return r
}

// lapsing is the live claims of a's session in the last third of their
// lease, each since that third began, in one statement.
func lapsing(ctx context.Context, q store.Queryer, a *core.Actor, spaces []space, now int64) ([]api.CheckRow, error) {
	if a.SessionID == "" || len(spaces) == 0 || guardClaimLapsing.Off() {
		return nil, nil
	}
	key := map[int64]string{}
	args := []any{a.SessionID, now}
	for _, s := range spaces {
		key[s.id] = s.key
		args = append(args, s.id)
	}
	rows, err := q.QueryContext(ctx, `SELECT c.workspace_id, c.id, t.number, c.expires_at, c.ttl_s FROM claim c
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		WHERE c.session_id = ? AND c.state = 'active' AND c.expires_at > ? AND c.workspace_id IN (?`+strings.Repeat(", ?", len(spaces)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.CheckRow
	for rows.Next() {
		var ws, number, expires, ttl int64
		var id string
		if err := rows.Scan(&ws, &id, &number, &expires, &ttl); err != nil {
			return nil, err
		}
		third := expires - ttl*1000/3
		if now < third {
			continue
		}
		out = append(out, api.CheckRow{ID: id, At: third, Source: api.CheckClaimLapsing, Workspace: key[ws], Ticket: fmt.Sprintf("%s-%d", key[ws], number),
			What: fmt.Sprintf("your claim lapses in %d min", (expires-now+59_999)/60_000), Read: "ticket.get"})
	}
	return out, rows.Err()
}
