// Package notice is slice 3's notices: what rides on every reply to a
// session token, at most one behind notice among them (slice 3 plan,
// section 2; R106, R109g #19). httpapi reads For for each such reply.
//
// Notices derive on read (plan ruling 9): from each workspace's events
// after the session's notice mark (notice_seq, ruling 16), which For moves
// to the workspace's head as it reads. A lost flush repeats a notice, never
// drops one.
package notice

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/identity"
	"baton/internal/problem"
	"baton/internal/store"
)

var (
	guardFit = guard.Declare("notices_fit",
		"notice.For returns every notice due, past its budget, with no \"+n\"")
	guardOwnResume = guard.Declare("notice_own_resume",
		"the last reply of a session that its agent replaced says that its claims were taken over, by the agent itself: stop")
	guardClaimLost = guard.Declare("notice_claim_lost",
		"a session is not told that someone else took over, broke, revoked or expired its claim")
	guardClaimMoved = guard.Declare("notice_claim_moved",
		"a session is not told that a person's move or close of its ticket ended its claim (R210, B1-G32)")
	guardUnblocked = guard.Declare("notice_unblocked",
		"the actor whose claim parked a ticket is not told of its ticket.unblocked (R210, B1-G37)")
	guardSuperseded = guard.Declare("notice_superseded",
		"a session is not told that a decision on a ticket it holds was superseded")
	guardBehind = guard.Declare("behind_notice",
		"no reply carries a behind notice: a held ticket marked Not moved is never told to its holder")
	guardItemsChanged = guard.Declare("notice_items_changed",
		"a holder is never told that someone else changed the items or summary of a ticket it holds")
	guardRemapClaim = guard.Declare("remap_claim",
		"a holder is never told that a workflow change remapped the state of a ticket it still holds (ruling 12)")
	guardReviewHold = guard.Declare("review_hold_notice",
		"a holder that keeps its claim on a ticket in a review state is never told to release it (R482)")
	guardBehindLapsed = guard.Declare("behind_lapsed",
		"a holder whose lease ran out, its claim not yet reaped, is still told to move or release a ticket marked Not moved, and release refuses it")
	guardReviewHoldCap = guard.Declare("review_hold_cap",
		"each ticket held in a review state adds its own hold line to every reply")
	guardGained = guard.Declare("notice_gained",
		"a session is not told that its connection gained a permission, which it may use at once")
	guardGainedWaits = guard.Declare("notice_gained_waits",
		"a read that waits for events carries and uses up the notice of a permission gained, which baton wait shows to nobody")
	guardLost = guard.Declare("notice_lost",
		"an agent's reply says nothing of the tickets it lost once the reply that told of the lapse is gone, so its next session hears nothing (BAT-239)")
	guardBehindOwnMove = guard.Declare("behind_own_move",
		"the reply to a holder's own move tells it the ticket is not moved, when the move into its state is what makes it so")
)

// Tickets is what notice reads of tickets through app, which may import
// ticket and item where notice may not (R217, B3-G20).
type Tickets struct {
	// Held reads what the holder of the tickets of workspace ws named in
	// ids is told of them while they stay as they are (HeldMarks). For asks
	// it once a workspace and reply, and only when ids names one.
	Held func(ctx context.Context, q store.Queryer, ws int64, ids []string) (*HeldMarks, error)
	// Lost reads the tickets actorID held last and nobody has taken since
	// its claim ran out or ended with its session; LostNow what became of
	// one of them, nil when it is not lost (BAT-D121).
	Lost    func(ctx context.Context, q store.Queryer, actorID string) ([]api.LostTicket, error)
	LostNow func(ctx context.Context, q store.Queryer, actorID, key string) (*api.LostTicket, error)
	// ItemEvents are the event types that change a ticket's items or its
	// summary.
	ItemEvents []string
	// Related reads the notice of the related open ticket its replies
	// listed to actor longest ago and it has left unanswered for a day
	// (find-step plan, section 6; R447): "PA-12 may also be fixed by your
	// PA-7"; "" when none.
	Related func(ctx context.Context, q store.Queryer, actorID string) (string, error)
}

// HeldMarks are the marks of some held tickets of a workspace: Behind is
// R106's flag, by id the newest change that makes each behind, a ticket not
// behind being absent; InReview names, by id, those in a review state, and
// Again is how long after a hold there began its holder is told again (R482).
// Now is the engine's time. Times are in Unix milliseconds.
type HeldMarks struct {
	Behind     map[string]BehindMark
	InReview   map[string]bool
	Again, Now int64
}

// BehindMark is the newest change that makes a ticket behind: when it was
// made, in Unix milliseconds, and its event's sequence number.
type BehindMark struct{ At, Seq int64 }

var tickets atomic.Pointer[Tickets]

// UseTickets sets what notice reads of tickets; nil removes it.
func UseTickets(t *Tickets) { tickets.Store(t) }

// TicketsSet reports whether UseTickets set the held, related and lost
// readers and the item events, which app checks before it starts.
func TicketsSet() bool {
	t := tickets.Load()
	return t != nil && t.Held != nil && t.Related != nil && t.Lost != nil && t.LostNow != nil && len(t.ItemEvents) > 0
}

// Marks reads and records a session's notice mark in a workspace: seen's
// NoticeSince and SawNotice, which app sets (notice may not import seen).
type Marks struct {
	Since func(ctx context.Context, q store.Queryer, sessionID string, ws int64) (int64, error)
	Saw   func(sessionID string, ws, seq int64)
}

var marks atomic.Pointer[Marks]

// UseMarks sets the notice marks For reads and moves; nil removes them.
func UseMarks(m *Marks) { marks.Store(m) }

// MarksSet reports whether UseMarks set both of the marks' readers, which
// app checks before it starts.
func MarksSet() bool {
	m := marks.Load()
	return m != nil && m.Since != nil && m.Saw != nil
}

// DocsLine reads the docs line of an actor, which doc computes and app
// sets (notice may not import doc): the sections it is asked to update,
// "" when none (design-docs plan, section 5; R316 G).
type DocsLine func(ctx context.Context, q store.Queryer, actorID string) (string, error)

var docsLine atomic.Pointer[DocsLine]

var guardDocNotice = guard.Declare("doc_notice",
	"a document's agent that holds no claim is never told that sections of its documents need an update")

// UseDocs sets the docs line For reads; nil removes it.
func UseDocs(f DocsLine) {
	if f == nil {
		docsLine.Store(nil)
		return
	}
	docsLine.Store(&f)
}

// DocsSet reports whether UseDocs set the docs line, which app checks
// before it starts.
func DocsSet() bool { return docsLine.Load() != nil }

// The events a notice is read from.
const (
	evTakenOver  = "claim.taken_over"
	evBroken     = "claim.broken"
	evRevoked    = "claim.revoked"
	evExpired    = "claim.expired"
	evReturned   = "claim.returned"
	evReleased   = "claim.released"
	evUnblocked  = "ticket.unblocked"
	evSuperseded = "decision.superseded"
	evAnswered   = "decision.answered"
	evRemapped   = "ticket.state_remapped"
	// evFocus is focus.changed: its told lists the agents' sessions holding
	// work under each arc it pauses (focus.ChangedPayload; the arcs plan's
	// Hold). A person holding such work hears it in the bell instead.
	evFocus = "focus.changed"
	// evSentBack is ticket.sent_back: its told lists, in focus.changed's
	// shape, the agents' sessions holding work under an arc whose plan was
	// sent back to shaping (R245). A person hears it in the bell instead.
	evSentBack = "ticket.sent_back"
	// evConnection is connection.updated, in the instance's stream: its
	// gained lists what each of the connection's live sessions gained.
	evConnection = "connection.updated"
)

// notice is one notice and where it sorts: section 5's order by kind, then
// by when its event happened.
type notice struct {
	rank int
	at   int64
	ws   int64
	seq  int64
	text string
}

// For reads the notices due to session s, within budget bytes: the member
// `,"notices":[...]` as it sits in a reply, the last kept notices giving way
// to "+n" for the n left out. Its claims that someone else took over,
// broke, revoked or let expire come first, then decisions superseded on, or
// answered about, a ticket it holds, and a workflow change that remapped a
// held ticket's state, which leaves its claim as it was (ruling 12). It
// reads only the workspaces where s
// held a claim, and moves s's mark in each to the head it read; and the
// instance's events for what s's connection gained (gainedScopes).
func For(ctx context.Context, q store.Queryer, s identity.SessionRef, budget int) ([]string, error) {
	m := marks.Load()
	if m == nil {
		return nil, problem.Internal("notice.For has no notice marks: app sets them with notice.UseMarks.")
	}
	var started int64
	var connection string
	var ended bool
	if err := q.QueryRowContext(ctx, "SELECT started_at, COALESCE(connection_id, ''), ended_at IS NOT NULL FROM session WHERE id = ?", s.SessionID).
		Scan(&started, &connection, &ended); err != nil {
		return nil, err
	}
	// Every reply to an agent asks this: by claim_session_state and
	// claim_parked, never the claims of a whole workspace.
	rows, err := q.QueryContext(ctx, `SELECT w.id, w.key, COALESCE((SELECT MAX(e.seq) FROM event e WHERE e.workspace_id = w.id), 0) FROM workspace w
		WHERE (EXISTS (SELECT 1 FROM claim c WHERE c.workspace_id = w.id AND c.session_id = ?)
			OR EXISTS (SELECT 1 FROM claim c WHERE c.workspace_id = w.id AND c.actor_id = ? AND c.end_reason = 'parked'))
		AND `+core.LiveWorkspace("w")+` ORDER BY w.id`, s.SessionID, s.ActorID)
	if err != nil {
		return nil, err
	}
	type space struct {
		id   int64
		key  string
		head int64
	}
	var spaces []space
	var ids []int64
	for rows.Next() {
		var sp space
		if err := rows.Scan(&sp.id, &sp.key, &sp.head); err != nil {
			rows.Close()
			return nil, err
		}
		spaces, ids = append(spaces, sp), append(ids, sp.id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// What it holds is read after the heads: an event up to a head tells it of
	// what it held by then.
	holds, err := heldTickets(ctx, q, s.SessionID, ids)
	if err != nil {
		return nil, err
	}
	var due []notice
	var behind *notice // the one behind notice: the held ticket longest behind
	var allHolds []notice
	for _, sp := range spaces {
		since, err := m.Since(ctx, q, s.SessionID, sp.id)
		if err != nil {
			return nil, err
		}
		held := heldIn{tickets: holds[sp.id]}
		if err := held.read(ctx, q, sp.id, sp.key); err != nil {
			return nil, err
		}
		b, err := mostBehind(ctx, q, s, sp.id, held, since)
		if err != nil {
			return nil, err
		}
		if b != nil && (behind == nil || b.at < behind.at) {
			behind = b
		}
		kept, err := reviewHolds(ctx, q, s, sp.id, held, since)
		if err != nil {
			return nil, err
		}
		allHolds = append(allHolds, kept...)
		if sp.head <= since {
			continue
		}
		got, err := inWorkspace(ctx, q, s, started, ended, sp.id, held.keys, since, sp.head, budget)
		if err != nil {
			return nil, err
		}
		due = append(due, got...)
		m.Saw(s.SessionID, sp.id, sp.head)
	}
	due = append(due, capHolds(allHolds)...)
	if tk := tickets.Load(); tk != nil && tk.Lost != nil && !guardLost.Off() {
		// The tickets it lost stand on every reply, whether or not this
		// session held them, until someone holds them or they move on, in
		// one line, the newest loss first. One that a person was asked to
		// look at is left to its lists.
		lost, err := tk.Lost(ctx, q, s.ActorID)
		if err != nil {
			return nil, err
		}
		lost = slices.DeleteFunc(lost, func(l api.LostTicket) bool {
			return l.Asked || slices.ContainsFunc(due, func(n notice) bool { return n.text == lostText([]api.LostTicket{l}, budget) })
		})
		if len(lost) > 0 {
			slices.Reverse(lost)
			due = append(due, notice{rank: rankLost, text: lostText(lost, budget)})
		}
	}
	if connection != "" && !guardGained.Off() && (!waiting(ctx) || guardGainedWaits.Off()) {
		got, err := gainedScopes(ctx, q, m, s.SessionID, connection, started)
		if err != nil {
			return nil, err
		}
		due = append(due, got...)
	}
	if behind != nil {
		due = append(due, *behind)
	} else if tk := tickets.Load(); tk != nil && tk.Related != nil {
		// Within the one behind notice's cap (R106): the related open
		// ticket left unanswered longest, while no held ticket is behind,
		// on every reply until it is answered, from a day to seven days
		// after the listing (R448).
		line, err := tk.Related(ctx, q, s.ActorID)
		if err != nil {
			return nil, err
		}
		if line != "" {
			due = append(due, notice{rank: rankBehind, text: line})
		}
	}
	// The docs notice (R316 G): every reply carries it while sections are
	// asked of the actor, as the behind notice is carried, whether or not
	// it holds a claim, so it moves no mark.
	if f := docsLine.Load(); f != nil && !guardDocNotice.Off() {
		line, err := (*f)(ctx, q, s.ActorID)
		if err != nil {
			return nil, err
		}
		if line != "" {
			due = append(due, notice{rank: rankDocs, text: line})
		}
	}
	slices.SortStableFunc(due, func(a, b notice) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if a.at != b.at {
			return cmpInt(a.at, b.at)
		}
		if a.ws != b.ws {
			return cmpInt(a.ws, b.ws)
		}
		return cmpInt(a.seq, b.seq)
	})
	texts := make([]string, len(due))
	for i, n := range due {
		texts[i] = n.text
	}
	fit := Fit(texts, budget)
	for i, n := range due {
		// A permission gained is marked only once its own words are in a
		// reply: one cut to "+n" is told in the next.
		if n.ws == store.InstanceStream && i < len(fit) && fit[i] == n.text {
			m.Saw(s.SessionID, n.ws, n.seq)
		}
	}
	return fit, nil
}

type waitingKey struct{}

// Waiting marks ctx as reading the notices of a reply to a read that waits
// for events: baton wait takes such a reply and shows its caller none of
// its notices, so For leaves the permissions gained for the next reply.
func Waiting(ctx context.Context) context.Context { return context.WithValue(ctx, waitingKey{}, true) }

func waiting(ctx context.Context) bool { return ctx.Value(waitingKey{}) != nil }

// gainedScopes tells session sessionID what its connection gained while it
// ran (BAT-D123): connection.updated's gained names each live session a
// permission was added to, which holds from then on. It is told once, by
// its notice mark in the instance's stream, which For moves once it is told.
func gainedScopes(ctx context.Context, q store.Queryer, m *Marks, sessionID, connection string, started int64) ([]notice, error) {
	rows, err := q.QueryContext(ctx, `SELECT seq, at, actor, payload FROM event
		WHERE workspace_id = ? AND object_id = ? AND type || '' = ? AND at >= ? ORDER BY seq`, store.InstanceStream, connection, evConnection, started)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notice
	for rows.Next() {
		n := notice{rank: 1, ws: store.InstanceStream}
		var actor, payload string
		if err := rows.Scan(&n.seq, &n.at, &actor, &payload); err != nil {
			return nil, err
		}
		var by struct {
			Handle string `json:"handle"`
		}
		var p struct {
			Gained map[string][]string `json:"gained"`
		}
		_ = json.Unmarshal([]byte(actor), &by)
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return nil, fmt.Errorf("notice: event %d's payload: %w", n.seq, err)
		}
		if got := p.Gained[sessionID]; len(got) > 0 {
			n.text = "Your connection gained " + strings.Join(got, ", ") + " at " + clock(n.at) + ", from " + by.Handle + ": use it now, in this session."
			out = append(out, n)
		}
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return nil, err
	}
	rows.Close()
	since, err := m.Since(ctx, q, sessionID, store.InstanceStream)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(out, func(n notice) bool { return n.seq <= since }), nil
}

// Where a behind notice and an items-changed notice sort: after lost
// claims (0), and after unblocked tickets and decisions (1).
const (
	rankBehind       = 2
	rankItemsChanged = 3
	// rankLost is the lost tickets' line, after all that a reply tells
	// once; the reply that tells of the loss itself has it first.
	rankLost = 4
	// rankDocs is the docs notice's: last.
	rankDocs = 5
)

// mostBehind is the behind notice for the held ticket of ws longest behind
// (R106): every reply carries it while the ticket stays behind, so it never
// moves a mark. nil when no held ticket is behind. The reply to session
// s's own move skips a ticket that move made behind (its entry into its
// state is the newest change, made by s's actor after s's notice mark
// since): the move just happened, so it is not "not moved since". The
// next reply carries it, as an event s made tells it nothing new; when the
// mark that reply moved is lost before its flush, the reply after that.
func mostBehind(ctx context.Context, q store.Queryer, s identity.SessionRef, ws int64, in heldIn, since int64) (*notice, error) {
	if in.marks == nil || len(in.marks.Behind) == 0 || guardBehind.Off() {
		return nil, nil
	}
	ids, held, now := in.ids, in.keys, in.marks.Now
	flags := maps.Clone(in.marks.Behind)
	// A claim whose lease has run out, not yet reaped, is told nothing:
	// claim.release would refuse it, and its lapse notice tells of it.
	if !guardBehindLapsed.Off() {
		lapsed, err := lapsedClaims(ctx, q, s.SessionID, ws, now)
		if err != nil {
			return nil, err
		}
		for id := range lapsed {
			delete(flags, id)
		}
	}
	var flagged []any
	for _, x := range ids {
		if _, ok := flags[x]; ok {
			flagged = append(flagged, x)
		}
	}
	moves, err := stateMoves(ctx, q, flagged)
	if err != nil {
		return nil, err
	}
	var id, state string
	var at int64
	for _, x := range ids {
		f, ok := flags[x]
		if !ok || id != "" && f.At >= at {
			continue
		}
		st, entered, mover := moves[x].state, moves[x].entered, moves[x].mover
		if f.Seq == entered && entered > since && mover == s.ActorID && !guardBehindOwnMove.Off() {
			continue
		}
		id, state, at = x, st, f.At
	}
	if id == "" {
		return nil, nil
	}
	return &notice{rank: rankBehind, at: at, ws: ws, text: held[id] + ": not moved since you worked on it in " + state + ": move it, or release it."}, nil
}

// reviewHolds are the notices for the tickets session s holds in a review
// state of ws (R482): a hold there is the agent's to end, so the agent is
// told, and no person reads the ticket as Not moved. It is told on the
// reply to its own move there while holding the claim (the move is after
// its notice mark since), and on each reply once the workspace's wait has
// passed since the newer of the claim's taking and the ticket's entry into
// its state; between the two it is left to finish. A claim whose lease has
// run out is not told: claim.release would refuse it, and the reaper's
// lapse notice tells of it.
func reviewHolds(ctx context.Context, q store.Queryer, s identity.SessionRef, ws int64, held heldIn, since int64) ([]notice, error) {
	if held.marks == nil || len(held.marks.InReview) == 0 || guardReviewHold.Off() {
		return nil, nil
	}
	now, again := held.marks.Now, held.marks.Again
	var args []any
	for _, id := range held.ids {
		if held.marks.InReview[id] {
			args = append(args, id)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.state, t.state_entered_seq, COALESCE(m.at, 0), COALESCE(m.actor_id, ''), COALESCE(e.seq, 0), COALESCE(e.at, 0)
		FROM claim c JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		LEFT JOIN event m ON m.workspace_id = t.workspace_id AND m.seq = t.state_entered_seq
		LEFT JOIN event e ON e.workspace_id = c.workspace_id AND e.object_id = c.id AND e.type || '' IN ('claim.taken', 'claim.taken_over')
		WHERE c.workspace_id = ? AND c.session_id = ? AND c.state = 'active' AND c.expires_at > ? AND t.id IN (`+marksFor(len(args))+`) ORDER BY t.id`,
		append([]any{ws, s.SessionID, now}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notice
	for rows.Next() {
		var id, state, mover string
		var entered, enteredAt, taken, takenAt int64
		if err := rows.Scan(&id, &state, &entered, &enteredAt, &mover, &taken, &takenAt); err != nil {
			return nil, err
		}
		at := max(enteredAt, takenAt)
		moved := entered > since && entered > taken && mover == s.ActorID
		if !moved && now-at < again {
			continue
		}
		key := held.keys[id]
		out = append(out, notice{rank: rankBehind, at: at, ws: ws, seq: entered,
			text: "You still hold " + key + " in " + state + ": release it (baton call claim.release key=" + key + ")."})
	}
	return out, rows.Err()
}

// capHolds keeps the review-hold notices to one line per reply, as the
// behind notice is kept (R106): the oldest hold's, by when it began, then
// workspace and move, naming how many more of the holds told now (past
// the wait, or just moved) the session is to release: a hold not yet
// told is not counted. One hold reads as reviewHolds wrote it.
func capHolds(holds []notice) []notice {
	if len(holds) < 2 || guardReviewHoldCap.Off() {
		return holds
	}
	oldest := slices.MinFunc(holds, func(a, b notice) int {
		if a.at != b.at {
			return cmpInt(a.at, b.at)
		}
		if a.ws != b.ws {
			return cmpInt(a.ws, b.ws)
		}
		return cmpInt(a.seq, b.seq)
	})
	more := " Then release 1 more ticket you hold in a review state."
	if n := len(holds) - 1; n > 1 {
		more = " Then release " + strconv.Itoa(n) + " more tickets you hold in review states."
	}
	oldest.text += more
	return []notice{oldest}
}

// stateMove is a ticket's state, the seq of its move into it and who made
// that move ("" when its event is gone).
type stateMove struct {
	state, mover string
	entered      int64
}

// stateMoves reads each of the tickets ids' stateMove, in one read
// however many there are. A ticket the read does not find is an error
// (sql.ErrNoRows), never a ticket in no state.
func stateMoves(ctx context.Context, q store.Queryer, ids []any) (map[string]stateMove, error) {
	out := map[string]stateMove{}
	if len(ids) == 0 {
		return out, nil
	}
	in := make([]byte, 0, 3*len(ids))
	for i := range ids {
		if i > 0 {
			in = append(in, ", "...)
		}
		in = append(in, '?')
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.state, t.state_entered_seq, COALESCE(e.actor_id, '') FROM ticket t
		LEFT JOIN event e ON e.workspace_id = t.workspace_id AND e.seq = t.state_entered_seq WHERE t.id IN (`+string(in)+`)`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var m stateMove
		if err := rows.Scan(&id, &m.state, &m.entered, &m.mover); err != nil {
			return nil, err
		}
		out[id] = m
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, x := range ids {
		if _, ok := out[x.(string)]; !ok {
			return nil, fmt.Errorf("ticket %s: its state: %w", x, sql.ErrNoRows)
		}
	}
	return out, nil
}

// inWorkspace reads workspace ws's notices for session s in (since, head].
// An event the session made itself tells it nothing, and a ticket.unblocked
// from before the session started is not told to it.
func inWorkspace(ctx context.Context, q store.Queryer, s identity.SessionRef, started int64, ended bool, ws int64, held map[string]string, since, head int64, budget int) ([]notice, error) {
	sessionID := s.SessionID
	kinds := []any{evTakenOver, evBroken, evRevoked, evExpired, evReturned, evReleased, evUnblocked, evFocus, evSentBack}
	itemEvents := map[string]bool{}
	if len(held) > 0 {
		kinds = append(kinds, evSuperseded, evAnswered, evRemapped)
		if tk := tickets.Load(); tk != nil && !guardItemsChanged.Off() {
			for _, typ := range tk.ItemEvents {
				itemEvents[typ] = true
				kinds = append(kinds, typ)
			}
		}
	}
	changed := map[string]bool{} // the held tickets told of a change, once a read
	args := append([]any{ws, since, head, sessionID}, kinds...)
	rows, err := q.QueryContext(ctx, `SELECT seq, at, type, object_id, actor, ticket_ids, payload FROM event
		WHERE workspace_id = ? AND seq > ? AND seq <= ? AND actor_session_id <> ? AND type IN (`+marksFor(len(kinds))+`) ORDER BY seq`, args...)
	if err != nil {
		return nil, err
	}
	type ev struct {
		seq, at                  int64
		typ, object, actor, tids string
		payload                  string
	}
	var evs []ev
	for rows.Next() {
		var e ev
		if err := rows.Scan(&e.seq, &e.at, &e.typ, &e.object, &e.actor, &e.tids, &e.payload); err != nil {
			rows.Close()
			return nil, err
		}
		evs = append(evs, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []notice
	told := map[string]int{} // a ticket whose claim ran out, to its line in out
	for _, e := range evs {
		var by struct {
			Handle    string `json:"handle"`
			HostLabel string `json:"host_label"`
		}
		_ = json.Unmarshal([]byte(e.actor), &by)
		if itemEvents[e.typ] {
			// Someone else changed the items or summary of a held ticket
			// (F6): told once a read, at its first such change.
			var tids []string
			_ = json.Unmarshal([]byte(e.tids), &tids)
			for _, id := range tids {
				if key, ok := held[id]; ok && !changed[id] {
					changed[id] = true
					out = append(out, notice{rank: rankItemsChanged, at: e.at, ws: ws, seq: e.seq,
						text: key + ": its items or summary changed at " + clock(e.at) + " by " + by.Handle + ": read its snapshot."})
				}
			}
			continue
		}
		if e.typ == evRemapped {
			// A workflow change moved a held ticket out of a state it
			// removed; the claim stands, unmoved (ruling 12). Its payload's
			// from and to are state names, so it is read on its own.
			var r struct {
				From string `json:"from"`
				To   string `json:"to"`
			}
			var tids []string
			_ = json.Unmarshal([]byte(e.payload), &r)
			_ = json.Unmarshal([]byte(e.tids), &tids)
			for _, id := range tids {
				if key, ok := held[id]; ok && !guardRemapClaim.Off() {
					out = append(out, notice{rank: 1, at: e.at, ws: ws, seq: e.seq,
						text: key + " moved from " + r.From + " to " + r.To + " at " + clock(e.at) + " by a workflow change " + by.Handle + " made; you still hold it."})
				}
			}
			continue
		}
		var p struct {
			Ticket   string `json:"ticket"`
			Session  string `json:"session"`
			Key      string `json:"key"`
			By       string `json:"by"`
			MovedTo  string `json:"moved_to"`
			Resumed  bool   `json:"resumed"`
			Closed   bool   `json:"ticket_closed"`
			ParkedBy string `json:"parked_by"`
			From     struct {
				Session string `json:"session"`
			} `json:"from"`
			Holder struct {
				Session string `json:"session"`
			} `json:"holder"`
			Told map[string][]string `json:"told"`
		}
		if err := json.Unmarshal([]byte(e.payload), &p); err != nil {
			return nil, fmt.Errorf("notice: event %d's payload: %w", e.seq, err)
		}
		at := clock(e.at)
		add := func(rank int, text string) {
			out = append(out, notice{rank: rank, at: e.at, ws: ws, seq: e.seq, text: text})
		}
		// lost tells what became of a ticket whose claim ran out, once for
		// its lapse and its return; other when it is not lost, as while it
		// waits on a person.
		lost := func(key, other string) error {
			text := other
			if tk := tickets.Load(); tk != nil && tk.LostNow != nil {
				l, err := tk.LostNow(ctx, q, s.ActorID, key)
				if err != nil {
					return err
				}
				if l != nil {
					text = lostText([]api.LostTicket{*l}, budget)
				}
			}
			// The words of its return stand in place of its lapse's: one line
			// a ticket.
			if i, ok := told[key]; ok {
				out[i].text, out[i].at, out[i].seq = text, e.at, e.seq
			} else {
				told[key] = len(out)
				add(0, text)
			}
			return nil
		}
		switch e.typ {
		case evTakenOver:
			// A resume is the agent's own, in a newer session of its
			// connection: one that has ended since has nothing to stop.
			if ended && p.Resumed && !guardOwnResume.Off() {
				break
			}
			if p.From.Session == sessionID && !guardClaimLost.Off() {
				who := by.Handle
				if by.HostLabel != "" { // a person has no host
					who += " on " + by.HostLabel
				}
				add(0, p.Ticket+" taken over at "+at+" by "+who+": stop, and read its snapshot.")
			}
		case evBroken:
			if p.Holder.Session == sessionID && !guardClaimLost.Off() {
				add(0, p.Ticket+": your claim was broken at "+at+" by "+by.Handle+": stop, and read its snapshot.")
			}
		case evRevoked:
			if p.Session == sessionID && !guardClaimLost.Off() {
				add(0, p.Ticket+": your claim was revoked at "+at+": stop, and read its snapshot.")
			}
		case evExpired:
			if p.Session == sessionID && !guardClaimLost.Off() {
				if err := lost(p.Ticket, LapseWords(p.Ticket, p.MovedTo, at)); err != nil {
					return nil, err
				}
			}
		case evReturned:
			if p.Session == sessionID && !guardClaimLost.Off() {
				if err := lost(p.Ticket, p.Ticket+" went back to "+p.MovedTo+" at "+at+": read its snapshot."); err != nil {
					return nil, err
				}
			}
		case evReleased:
			if p.Session != sessionID || guardClaimMoved.Off() {
				break
			}
			if p.MovedTo != "" {
				add(0, p.Ticket+" moved to "+p.MovedTo+" at "+at+" by "+by.Handle+", ending your claim: read its snapshot.")
			} else if p.Closed {
				add(0, p.Ticket+" closed at "+at+" by "+by.Handle+", ending your claim: read its snapshot.")
			}
		case evUnblocked:
			if p.ParkedBy == s.ActorID && e.at >= started && !guardUnblocked.Off() {
				add(1, p.Ticket+", which you parked, is unblocked at "+at+": claim it to resume.")
			}
		case evSuperseded:
			if guardSuperseded.Off() {
				break
			}
			var tids []string
			_ = json.Unmarshal([]byte(e.tids), &tids)
			for _, id := range tids {
				if key, ok := held[id]; ok {
					add(1, p.Key+" on "+key+" was superseded by "+p.By+": read it.")
					break
				}
			}
		case evFocus, evSentBack:
			what := " paused"
			if e.typ == evSentBack {
				what = " went back to shaping"
			}
			for _, arc := range slices.Sorted(maps.Keys(p.Told)) {
				if slices.Contains(p.Told[arc], sessionID) {
					add(1, arc+what+": finish this step, then hand off.")
				}
			}
		case evAnswered:
			key, err := heldAbout(ctx, q, ws, e.object, held)
			if err != nil {
				return nil, err
			}
			if key != "" {
				add(1, p.Key+" about "+key+" was answered: read it.")
			}
		}
	}
	return out, nil
}

// heldIn is what a session holds in one workspace: the tickets, by id with
// their keys, and their marks (HeldMarks), nil when it holds none.
type heldIn struct {
	tickets []heldTicket
	ids     []string
	keys    map[string]string
	marks   *HeldMarks
}

// heldTicket is a held ticket's id and number.
type heldTicket struct {
	id     string
	number int64
}

// read gives the tickets of workspace ws their keys and reads their marks.
func (h *heldIn) read(ctx context.Context, q store.Queryer, ws int64, wsKey string) error {
	h.keys = make(map[string]string, len(h.tickets))
	for _, t := range h.tickets {
		h.keys[t.id] = wsKey + "-" + strconv.FormatInt(t.number, 10)
	}
	h.ids = slices.Sorted(maps.Keys(h.keys))
	tk := tickets.Load()
	if len(h.ids) == 0 || tk == nil || tk.Held == nil {
		return nil
	}
	var err error
	h.marks, err = tk.Held(ctx, q, ws, h.ids)
	return err
}

// heldTickets lists the tickets session sessionID holds in each of the
// workspaces: its active claims, as the claim table records them.
func heldTickets(ctx context.Context, q store.Queryer, sessionID string, workspaces []int64) (map[int64][]heldTicket, error) {
	held := map[int64][]heldTicket{}
	if len(workspaces) == 0 {
		return held, nil
	}
	args := []any{sessionID}
	for _, ws := range workspaces {
		args = append(args, ws)
	}
	rows, err := q.QueryContext(ctx, `SELECT c.workspace_id, t.id, t.number FROM claim c JOIN ticket t ON t.id = c.ticket_id
		WHERE c.session_id = ? AND c.state = 'active' AND c.workspace_id IN (`+marksFor(len(workspaces))+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ws int64
		var t heldTicket
		if err := rows.Scan(&ws, &t.id, &t.number); err != nil {
			return nil, err
		}
		held[ws] = append(held[ws], t)
	}
	return held, rows.Err()
}

// lapsedClaims are the tickets session sessionID holds in ws by an active
// claim whose lease ran out at or before now.
func lapsedClaims(ctx context.Context, q store.Queryer, sessionID string, ws, now int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.ticket_id FROM claim c
		WHERE c.workspace_id = ? AND c.session_id = ? AND c.state = 'active' AND c.expires_at <= ?`, ws, sessionID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// heldAbout returns the key of the first held ticket decision is about
// (R105), "" when none is.
func heldAbout(ctx context.Context, q store.Queryer, ws int64, decision string, held map[string]string) (string, error) {
	rows, err := q.QueryContext(ctx, "SELECT ticket_id FROM decision_about WHERE workspace_id = ? AND decision_id = ? ORDER BY ticket_id", ws, decision)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		if key, ok := held[id]; ok {
			return key, nil
		}
	}
	return "", rows.Err()
}

// LapseWords tell an agent its claim on ticket lapsed at at, with no
// renewal, and where the ticket is: back in movedTo, or where it was.
func LapseWords(ticket, movedTo, at string) string {
	where := ""
	if movedTo != "" {
		where = ", and it is back in " + movedTo
	}
	return ticket + ": your claim lapsed at " + at + " with no renewal" + where + ": claim it again if you are still on it, or leave it."
}

// lostText is the line of the lost tickets in lost: the first's, and how
// many more. One that has no room for its command within budget says where
// to read it.
func lostText(lost []api.LostTicket, budget int) string {
	l, more := &lost[0], ""
	if n := len(lost) - 1; n > 0 {
		more = ". " + strconv.Itoa(n) + " more: baton needs"
	}
	for _, text := range []string{l.Line() + more, l.Line()} {
		if Member([]string{text}) <= budget {
			return text
		}
	}
	return l.Ticket + ": " + l.Words() + ". See baton needs"
}

// Fit keeps the first notices whose member fits budget bytes, with "+n"
// for the n it leaves out; nil when even "+n" alone does not fit.
func Fit(texts []string, budget int) []string {
	if len(texts) == 0 || guardFit.Off() || Member(texts) <= budget {
		return texts
	}
	for k := len(texts) - 1; k >= 0; k-- {
		cut := append(slices.Clone(texts[:k]), "+"+strconv.Itoa(len(texts)-k))
		if Member(cut) <= budget {
			return cut
		}
	}
	return nil
}

// Member is the bytes texts take in a reply: `,"notices":` and the list.
func Member(texts []string) int {
	b, _ := json.Marshal(texts)
	return len(`,"notices":`) + len(b)
}

// clock is an event's time as notices say it: hours and minutes, UTC.
func clock(ms int64) string { return time.UnixMilli(ms).UTC().Format("15:04") }

func marksFor(n int) string {
	s := "?"
	for i := 1; i < n; i++ {
		s += ", ?"
	}
	return s
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
