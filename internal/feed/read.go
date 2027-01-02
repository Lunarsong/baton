package feed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/seen"
	"baton/internal/store"
)

// The feed's limits (appendix A9, C1).
const (
	// DefaultLimit is a page's size when limit is not sent.
	DefaultLimit = 50
	// MaxLimit is the largest page.
	MaxLimit = 500
	// MaxWait is the longest long-poll, in seconds.
	MaxWait = 600
	// MaxTypes is how many types or prefixes one read may filter on, and
	// MaxTypeLen how long each may be.
	MaxTypes   = 20
	MaxTypeLen = 80
	// OrderNewest is order's value for a read back from the head.
	OrderNewest = "newest"
)

var (
	// typePattern is one types entry: an event type (ticket.updated), or a
	// prefix ending in ".*" (ticket.*).
	typePattern   = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)*\.(\*|[a-z][a-z_]*)$`)
	ticketPattern = regexp.MustCompile(api.PatternTicket)
)

// query is one event.read request, checked.
type query struct {
	filter
	after api.Place
	wait  time.Duration
	limit int
	full  bool
	// newest reads back from the head, or from before when it is set.
	newest bool
	before int64
	// ticketKey names the ticket filter (PA-7); ticketID is its row's id,
	// found once the scope is checked.
	ticketKey, ticketID string
	// ticketFrom is a seq that the ticket's every event comes after.
	ticketFrom int64
	// started is set once the first page has checked the scope and found
	// the ticket and the decision.
	started bool
}

// read is event.read: one page of the workspace's events after the cursor,
// or, with wait and nothing to return yet, a long-poll held at most the
// server's --max-poll-wait.
func (f *Feed) read(ctx context.Context, c *core.ReadCmd, in *api.EventReadIn) (*api.EventReadOut, error) {
	q, err := parse(c, in)
	if err != nil {
		return nil, err
	}
	if q.wait == 0 {
		return f.page(ctx, c, q, q.after.Seq)
	}
	// The server's cap (--max-poll-wait): a longer wait is held only that
	// long, then answers the empty page, as one that ran out does.
	if f.maxWait > 0 && q.wait > f.maxWait && !pollWaitCap.Off() {
		q.wait = f.maxWait
	}
	return f.poll(ctx, c, q)
}

// start is what the first page checks in its own transaction, before it
// reads events: the caller's scope, then the ticket and the decision the
// filters name. Stage
// 2a refuses an out-of-scope workspace too; the feed checks it itself, since
// a long-poll must check it again while it waits.
func (q *query) start(ctx context.Context, db store.Queryer, c *core.ReadCmd) error {
	if err := checkScope(ctx, db, c); err != nil {
		return err
	}
	if err := q.findTicket(ctx, db, c.WS); err != nil {
		return err
	}
	if err := q.findDecision(ctx, db, c.WS); err != nil {
		return err
	}
	q.started = true
	return nil
}

// findTicket finds the ticket that the page's events name, and where in
// workspace ws they start: no event names a ticket before it is made.
func (q *query) findTicket(ctx context.Context, db store.Queryer, ws int64) error {
	if q.ticketKey == "" {
		return nil
	}
	_, n, _ := core.SplitTicketKey(q.ticketKey)
	var made int64
	err := db.QueryRowContext(ctx, "SELECT id, created_at FROM ticket WHERE workspace_id = ? AND number = ?", ws, n).Scan(&q.ticketID, &made)
	if store.IsNoRows(err) {
		return problem.NotFound("Ticket " + q.ticketKey)
	}
	if err != nil {
		return err
	}
	if !feedTicketFrom.Off() {
		if q.ticketFrom, err = store.SeqBefore(ctx, db, ws, made); err != nil {
			return err
		}
	}
	return nil
}

// poll reads, and while the page is empty waits on the workspace's
// watermark and reads again, until an event arrives, the wait runs out, the
// caller leaves, the server shuts down, or the recheck refuses. Every read
// is its own short transaction; the wait holds no connection.
//
// A page read after a wait is rechecked once more after the read. Ending a
// credential is final, so a recheck that passes after the read shows that
// the credential was live when the read's snapshot was taken: the poll never
// returns an event committed after its credential ended, even one committed
// between the wake-up's recheck and the read.
func (f *Feed) poll(ctx context.Context, c *core.ReadCmd, q *query) (*api.EventReadOut, error) {
	f.listen(c)
	deadline := time.Now().Add(q.wait)
	waitCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if !feedDrain.Off() {
		// The server is shutting down: end the wait with the empty page.
		defer context.AfterFunc(f.stopped, cancel)()
	}
	recheck := f.recheck(ctx, c)
	hub := c.Engine().Hub()
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	after, waited := q.after.Seq, false
	for {
		if waited && f.beforeRead != nil {
			f.beforeRead(c.WS)
		}
		p, err := f.page(ctx, c, q, after)
		if err != nil {
			return nil, err
		}
		if len(p.Events) > 0 || p.Restarted {
			if waited && recheck != nil && !feedAuthAfter.Off() {
				if err := recheck(); err != nil {
					return nil, err
				}
			}
			return p, nil
		}
		if release == nil {
			if release, err = f.polls.acquire(c.Actor, deadline); err != nil {
				return nil, err
			}
		}
		if f.afterRead != nil {
			f.afterRead(c.WS)
		}
		// An empty page's next_after is the head it read, past any events
		// the filters skipped.
		after = p.NextAfter
		err = hub.Wait(waitCtx, c.WS, after, recheck)
		switch {
		case err == nil:
			// Committed past the cursor: read again (Wait rechecked first).
			waited = true
		case ctx.Err() != nil:
			return nil, ctx.Err() // the caller left
		case waitCtx.Err() != nil && errors.Is(err, waitCtx.Err()):
			return p, nil // the wait ran out, or the server is stopping: the empty page
		default:
			return nil, err // the recheck refused
		}
	}
}

// recheck is what a waiting long-poll runs before each read, after each
// commit to the instance stream and at least once a second, and once more
// after a read that found events: the session kept seen (keepSeen), then the
// credential (the identifier's recheck, through the reader pool) and the
// workspace scope.
func (f *Feed) recheck(ctx context.Context, c *core.ReadCmd) func() error {
	seen := f.keepSeen(c)
	auth, scope := !feedAuth.Off(), !feedScope.Off()
	return func() error {
		seen()
		if auth {
			if err := c.Recheck(ctx); err != nil {
				return err
			}
		}
		if scope {
			return c.Read(ctx, func(ctx context.Context, db store.Queryer) error { return checkScope(ctx, db, c) })
		}
		return nil
	}
}

// parse checks the request's parameters. Over HTTP the schema refuses most
// of these first; a caller of core.Execute gets the same answers here.
func parse(c *core.ReadCmd, in *api.EventReadIn) (*query, error) {
	switch {
	case in.After < 0:
		return nil, problem.Validation("after", "after is a sequence number, 0 or more: send 0, or the previous page's next_after.")
	case in.Limit < 0 || in.Limit > MaxLimit:
		return nil, problem.Validation("limit", fmt.Sprintf("limit is 1 to %d; without it a page holds %d.", MaxLimit, DefaultLimit))
	case in.Wait < 0 || in.Wait > MaxWait:
		return nil, problem.Validation("wait", fmt.Sprintf("wait is 0 to %d seconds.", MaxWait))
	case in.Order != "" && in.Order != "oldest" && in.Order != OrderNewest:
		return nil, problem.Validation("order", "order is oldest or newest.")
	case in.Before < 0 || in.Before > 0 && in.Order != OrderNewest:
		return nil, problem.Validation("before", "before is a sequence number, sent with order=newest: the previous page's next_before.")
	case in.Order == OrderNewest && (in.After > 0 || in.Mark != "" || in.Wait > 0):
		return nil, problem.Validation("order", "order=newest reads back from the head: send it without after, mark and wait, then follow newer events from its next_after.")
	}
	q := &query{after: api.Place{Seq: in.After, Mark: in.Mark}, limit: in.Limit, wait: time.Duration(in.Wait) * time.Second, full: in.Full, newest: in.Order == OrderNewest && !feedNewest.Off(), before: in.Before}
	if q.limit == 0 {
		q.limit = DefaultLimit
	}
	if err := q.parseTypes(in.Types); err != nil {
		return nil, err
	}
	if err := q.parseNarrowing(c.Actor, in.AddressedTo, in.Decision, in.ActorKind, in.ExcludeSelf); err != nil {
		return nil, err
	}
	if q.decisionKey != "" && q.decisionWS != c.WSKey {
		return nil, problem.Validation("decision", fmt.Sprintf("Decision %s is not in workspace %s: read %s's events for it.", q.decisionKey, c.WSKey, q.decisionWS))
	}
	if in.Ticket != "" {
		ws, _, ok := core.SplitTicketKey(in.Ticket)
		switch {
		case !ok || !ticketPattern.MatchString(in.Ticket):
			return nil, problem.Validation("ticket", fmt.Sprintf("ticket %q is not a ticket key such as PA-7.", clip(in.Ticket)))
		case ws != c.WSKey:
			// A key naming another workspace is not found here, as an
			// unknown key is (R251).
			return nil, problem.NotFound("Ticket " + in.Ticket)
		}
		q.ticketKey = in.Ticket
	}
	return q, nil
}

// clip shortens a refused value for a message.
func clip(s string) string {
	if len(s) > MaxTypeLen {
		return s[:MaxTypeLen] + "…"
	}
	return s
}

// row is one event as the page reads it.
type row struct {
	seq, at, version                                   int64
	actor, typ, objectType, objectID, tickets, payload string
	// prevHash and hash are the chain's: the marks of the places before the
	// event and at it.
	prevHash, hash string
}

// page reads one page in one short transaction: on the first page, the
// caller's scope and the ticket the filter names; the workspace's committed
// head and the instance epoch; then up to limit matching events after the
// cursor and no later than that head, and the keys of the tickets they name.
//
// next_after is the last event's sequence when more follow (has_more), and
// otherwise the head read, so a filtered read never scans the same skipped
// events twice. head_seq is that same head, read with the events, so it is
// never behind next_after (the watermark moves only after COMMIT returns,
// and can lag an event the page already holds).
//
// The first page checks the cursor (findCut): one the workspace's history
// does not hold is answered at once, with restarted.
func (f *Feed) page(ctx context.Context, c *core.ReadCmd, q *query, after int64) (*api.EventReadOut, error) {
	out := &api.EventReadOut{Events: []api.Event{}}
	err := c.Read(ctx, func(ctx context.Context, db store.Queryer) error {
		first := !q.started
		if first {
			if err := q.start(ctx, db, c); err != nil {
				return err
			}
		}
		var head int64
		var headHash string
		err := db.QueryRowContext(ctx, "SELECT w.event_seq, w.head_hash, i.epoch FROM workspace w, instance i WHERE w.id = ? AND i.id = 1",
			c.WS).Scan(&head, &headHash, &out.Epoch)
		if err != nil {
			return err
		}
		if first {
			at := &stand{ws: c.WS, place: q.after, head: head, headHash: headHash}
			if err := findCut(ctx, db, []*stand{at}); err != nil {
				return err
			}
			if at.cut {
				out.Epoch, out.Restarted = restartedEpoch(), true
				out.NextAfter, out.NextMark, out.HeadSeq = head, api.MarkOf(headHash), head
				return nil
			}
		}
		var to addressees
		if q.addressed {
			if to, err = audience(ctx, db, c.Actor, c.WS); err != nil {
				return err
			}
		}
		text, args := q.sql(c.WS, after, head, actorID(c.Actor), to)
		rs, err := db.QueryContext(ctx, text, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		var rows []row
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.seq, &r.at, &r.actor, &r.typ, &r.objectType, &r.objectID, &r.version, &r.tickets, &r.payload, &r.prevHash, &r.hash); err != nil {
				return err
			}
			rows = append(rows, r)
		}
		if err := rs.Err(); err != nil {
			return err
		}
		rs.Close()
		if len(rows) > q.limit {
			rows, out.HasMore = rows[:q.limit], true
		}
		out.NextAfter, out.NextMark = head, api.MarkOf(headHash)
		if out.HasMore {
			last := rows[len(rows)-1]
			q.goOn(out, last)
		}
		out.HeadSeq = head
		if feedHead.Off() {
			out.HeadSeq = c.Engine().Hub().Head(c.WS)
		}
		if out.Events, err = f.events(ctx, db, c, q, rows); err != nil {
			return err
		}
		q.fitPage(out, rows)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if n := len(out.Events); n > 0 && c.Actor != nil && (q.whole() || seenSeq.Off()) {
		seen.Saw(c.Actor.SessionID, c.WS, out.Events[n-1].Seq)
	}
	return out, nil
}

// goOn says in p where the page after it starts, last being the last event
// p holds: after it, or before it in a read back from the head, whose
// next_after stays the head.
func (q *query) goOn(p *api.EventReadOut, last row) {
	p.HasMore = true
	if q.newest {
		p.NextBefore = last.seq
		return
	}
	p.NextAfter, p.NextMark = last.seq, api.MarkOf(last.hash)
}

// whole reports a page of every event after its cursor but the caller's
// own, which one read back from the head is not: only such a page raises the session's window (seen.Saw; ruling 6),
// since a page filtered by ticket, type, decision, actor kind or audience
// delivers some events up to its last and not the others, and a window
// moved past those would skip them.
func (q *query) whole() bool {
	return !q.newest && q.ticketKey == "" && len(q.types) == 0 && len(q.prefixes) == 0 && q.decisionKey == "" && q.actorKind == "" && !q.addressed
}

// fitPage stops a page at core.FeedPageBudget bytes as well as at its limit
// (appendix C2: 16 KB; slice 1 ruling R14), keeping at least one event, so
// that the cursor always moves: a page cut short says has_more, and its
// next_after is the last event it holds, from which the next page carries
// on.
func (q *query) fitPage(out *api.EventReadOut, rows []row) {
	all := out.Events
	cut := func(p *api.EventReadOut, k int) {
		p.Events = all[:k]
		if k < len(all) {
			q.goOn(p, rows[k-1])
		}
	}
	n := core.FitPage(len(all), core.FeedPageBudget, func(k int) int {
		p := *out
		cut(&p, k)
		return core.EncodedLen(&p)
	})
	cut(out, n)
}

// sql is the page's event query: the events of workspace ws after the
// cursor and no later than head that the filters keep, one more than the
// limit, the newest first when the read goes back from the head. to is the audience there of the caller, self, for addressed_to=me.
func (q *query) sql(ws, after, head int64, self string, to addressees) (string, []any) {
	order := " ORDER BY seq LIMIT ?"
	if q.newest {
		order = " ORDER BY seq DESC LIMIT ?"
		if q.before > 0 {
			head = min(head, q.before-1)
		}
	}
	if q.ticketID != "" {
		after = max(after, q.ticketFrom)
	}
	cond, cargs := q.where(ws, after, head, q.ticketID, q.ticketKey, self, to)
	from, args := q.from(ws, after, head, q.limit, order, q.ticketID != "")
	return from + cond + order, append(append(args, cargs...), int64(q.limit+1))
}

// from is the statement, without the filters' conditions and the order, and
// its arguments, that reads the events of workspace ws after seq after and no
// later than head: the found ones where found finds them. ticket says that
// the page is one ticket's.
func (fl *filter) from(ws, after, head int64, limit int, order string, ticket bool) (string, []any) {
	const all = eventColumns + " FROM event WHERE workspace_id = ?"
	if in, args := fl.found(ws, after, head, limit, order, ticket); in != "" {
		return all + " AND seq IN (" + in + ")", append([]any{ws}, args...)
	}
	return all + " AND seq > ? AND seq <= ?", []any{ws, after, head}
}

// found is a statement, and its arguments, that gives the seqs of the events
// after seq after and no later than head that the page takes its rows from,
// where an index holds them: a decision's events, by event_object, and, for
// a read that filters by whole types alone, the first of each type in order,
// as many as a page holds, by event_type. Without it SQLite walks every event
// between the two for the few that pass. It is "" for every other read.
func (fl *filter) found(ws, after, head int64, limit int, order string, ticket bool) (string, []any) {
	if feedFound.Off() {
		return "", nil
	}
	if fl.decisionKey != "" && !feedFilters.Off() {
		return "SELECT seq FROM event WHERE workspace_id = ? AND object_id = ? AND seq > ? AND seq <= ?", []any{ws, fl.decisionIDIn(ws), after, head}
	}
	if len(fl.types) == 0 || len(fl.types) > foundTypes || len(fl.prefixes) > 0 || ticket || fl.actorKind != "" || fl.self != "" || fl.addressed {
		return "", nil
	}
	var of []string
	var args []any
	for _, t := range fl.types {
		of = append(of, "SELECT seq FROM (SELECT seq FROM event WHERE workspace_id = ? AND type = ? AND seq > ? AND seq <= ?"+order+") x")
		args = append(args, ws, t, after, head, int64(limit+1))
	}
	return strings.Join(of, " UNION ALL "), args
}

// foundTypes is how many types found looks up one by one.
const foundTypes = 20

// eventColumns are the columns a page reads of each event, as row holds
// them.
const eventColumns = "SELECT seq, at, actor, type, object_type, object_id, version_after, ticket_ids, payload, prev_hash, hash"

// likeQuoted is a LIKE pattern, escaped with '\', that matches s as one
// quoted member of a JSON list.
func likeQuoted(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return `%"` + r.Replace(s) + `"%`
}

// answerEvents are the events whose payload is a decision's answer: an
// answer, a recorded decision and an applied default. A compact page
// carries their payload as data too, so an agent waiting on types=decision.*
// reads the answer's words, byte for byte, without full=true (appendix A9;
// slice 2b plan, section 2).
var answerEvents = map[string]bool{"decision.answered": true, "decision.recorded": true, "decision.defaulted": true}

// events turns rows into the page's events: compact by default (sequence,
// time, type, object, version, tickets and the short actor), with the
// payload as data and the whole actor as recorded when full is set. An
// answer's event carries its payload as data in either form. Tickets and
// decisions are named by their keys.
func (f *Feed) events(ctx context.Context, db store.Queryer, c *core.ReadCmd, q *query, rows []row) ([]api.Event, error) {
	out := make([]api.Event, 0, len(rows))
	lists := make([][]string, len(rows))
	var ids, decisions, proposals []string
	seen := map[string]bool{}
	want := func(id string) {
		if isTicketID(id) && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for i, r := range rows {
		switch r.objectType {
		case "ticket":
			want(r.objectID)
		case "decision":
			if !seen[r.objectID] {
				seen[r.objectID] = true
				decisions = append(decisions, r.objectID)
			}
		case proposalObject:
			if q.full && !seen[r.objectID] {
				seen[r.objectID] = true
				proposals = append(proposals, r.objectID)
			}
		}
		if err := json.Unmarshal([]byte(r.tickets), &lists[i]); err != nil {
			return nil, fmt.Errorf("event %d: ticket_ids: %w", r.seq, err)
		}
		for _, id := range lists[i] {
			want(id)
		}
	}
	keys, err := ticketKeys(ctx, db, c.WS, c.WSKey, ids)
	if err != nil {
		return nil, err
	}
	if !feedDecisionKey.Off() {
		if err := decisionKeys(ctx, db, c.WS, c.WSKey, decisions, keys); err != nil {
			return nil, err
		}
	}
	facts, err := proposalFacts(ctx, db, c.WS, c.WSKey, proposals)
	if err != nil {
		return nil, err
	}
	var to addressees
	if q.addressed {
		if to, err = audience(ctx, db, c.Actor, c.WS); err != nil {
			return nil, err
		}
	}
	key := func(id string) string {
		if k, ok := keys[id]; ok {
			return k
		}
		return id
	}
	for i, r := range rows {
		e := api.Event{Seq: r.seq, At: r.at, Type: r.typ, ObjectType: r.objectType, Object: r.objectID, Version: r.version, Before: api.PlaceAt(r.seq-1, r.prevHash)}
		if r.objectType == "ticket" || r.objectType == "decision" {
			e.Object = key(r.objectID)
		}
		for _, id := range lists[i] {
			e.Tickets = append(e.Tickets, key(id))
		}
		if err := json.Unmarshal([]byte(r.actor), &e.Actor); err != nil {
			return nil, fmt.Errorf("event %d: actor: %w", r.seq, err)
		}
		if q.full || answerEvents[r.typ] && !feedVerbatim.Off() {
			// The payload as recorded: canonical JSON, whose strings are
			// the words as sent (RFC 8785 escapes only what JSON must).
			e.Data = json.RawMessage(r.payload)
			// A proposal's event carries no body (R253): what it proposes,
			// and why, are read through proposal.get, which checks who may
			// read it.
			if r.objectType == proposalObject && !feedProposalBody.Off() {
				e.Data = nil
				if p, ok := facts[r.objectID]; ok {
					p.State = proposalStates[r.typ]
					e.Data = p
				}
			}
		}
		if !q.full {
			e.Actor = compact(e.Actor)
		}
		if q.addressed {
			if e.Why, err = why(ctx, db, c.WS, c.Actor, to, r); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// compact keeps what a compact event shows of its actor: handle, kind,
// credential, acting role, host label (and whether the client reported it)
// and session, enough for "impl-1 (implementer) on box-b, session s_…7K2F".
func compact(a api.Actor) api.Actor {
	return api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role,
		HostLabel: a.HostLabel, HostLabelReported: a.HostLabelReported, Session: a.Session}
}

func isTicketID(s string) bool { return clock.ValidID(clock.TicketPrefix, s) }

// decisionKeys adds to keys the keys (PA-D7) of the decisions with ids, in
// workspace ws. An id it does not find keeps its id.
func decisionKeys(ctx context.Context, db store.Queryer, ws int64, wsKey string, ids []string, keys map[string]string) error {
	const chunk = 100
	for len(ids) > 0 {
		n := min(len(ids), chunk)
		args := make([]any, 0, n+1)
		args = append(args, ws)
		for _, id := range ids[:n] {
			args = append(args, id)
		}
		ids = ids[n:]
		rows, err := db.QueryContext(ctx, "SELECT id, number FROM decision WHERE workspace_id = ? AND id IN (?"+strings.Repeat(", ?", n-1)+")", args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var number int64
			if err := rows.Scan(&id, &number); err != nil {
				rows.Close()
				return err
			}
			keys[id] = wsKey + "-D" + strconv.FormatInt(number, 10)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// ticketKeys returns the keys of the tickets with ids, in workspace ws.
func ticketKeys(ctx context.Context, db store.Queryer, ws int64, wsKey string, ids []string) (map[string]string, error) {
	keys := make(map[string]string, len(ids))
	const chunk = 100
	for len(ids) > 0 {
		n := min(len(ids), chunk)
		args := make([]any, 0, n+1)
		args = append(args, ws)
		for _, id := range ids[:n] {
			args = append(args, id)
		}
		ids = ids[n:]
		rows, err := db.QueryContext(ctx, "SELECT id, number FROM ticket WHERE workspace_id = ? AND id IN (?"+strings.Repeat(", ?", n-1)+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var number int64
			if err := rows.Scan(&id, &number); err != nil {
				rows.Close()
				return nil, err
			}
			keys[id] = wsKey + "-" + strconv.FormatInt(number, 10)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// proposalObject is the object type of a proposal's events.
const proposalObject = "proposal"

// proposalStates is the state each of a proposal's events leaves it in.
var proposalStates = map[string]string{"proposal.created": "pending", "proposal.approved": "approved", "proposal.collected": "approved",
	"proposal.denied": "denied", "proposal.withdrawn": "withdrawn"}

// proposalData is a proposal event's data (R253): the proposal's key,
// operation and state, and its proposer, whom a decision on it wakes.
// What it proposes, and why, are proposal.get's, which checks who may
// read it; the event as recorded keeps them, for audit verify's replay.
type proposalData struct {
	Key       string `json:"key"`
	Operation string `json:"operation"`
	State     string `json:"state"`
	Proposer  string `json:"proposer"`
}

// proposalFacts returns the key, operation and proposer of the proposals
// with ids, in workspace ws.
func proposalFacts(ctx context.Context, db store.Queryer, ws int64, wsKey string, ids []string) (map[string]proposalData, error) {
	facts := make(map[string]proposalData, len(ids))
	const chunk = 100
	for len(ids) > 0 {
		n := min(len(ids), chunk)
		args := make([]any, 0, n+1)
		args = append(args, ws)
		for _, id := range ids[:n] {
			args = append(args, id)
		}
		ids = ids[n:]
		rows, err := db.QueryContext(ctx, `SELECT p.id, p.number, p.operation, COALESCE(a.handle, '') FROM proposal p
			LEFT JOIN actor a ON a.id = p.proposed_by WHERE p.workspace_id = ? AND p.id IN (?`+strings.Repeat(", ?", n-1)+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var p proposalData
			var number int64
			if err := rows.Scan(&id, &number, &p.Operation, &p.Proposer); err != nil {
				rows.Close()
				return nil, err
			}
			p.Key = wsKey + "-P" + strconv.FormatInt(number, 10)
			facts[id] = p
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return facts, nil
}
