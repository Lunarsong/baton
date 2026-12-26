package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// A ticket goes quiet when its last claim ran out, or ended with its
// session, and nobody has taken it, handed it off (HandedOffFrom) or put it
// to a person since (BAT-D121). It stays where it is for the workspace's quiet hours;
// then a lapse's goes back to ready (claim.reap), and one that stays is
// stranded (BAT-238).

var guardQuietSigns = guard.Declare("quiet_signs",
	"a quiet ticket's hours run from its claim's end, though its last holder wrote on it or its wait closed since")

var (
	guardQuietAnswer = guard.Declare("quiet_answer",
		"with no quiet hours, a ticket goes back to ready in the moment a person answers its agent, who has no time to come back for it")
	guardQuietNote = guard.Declare("quiet_note",
		"a hand-off an agent wrote while it kept its claim leaves the ticket in its active state for good once the claim runs out, and nobody is told")
	guardLostStays = guard.Declare("lost_stays",
		"an agent is told that its quiet ticket goes back to ready, though its workflow has no way back or its session ended, and it stays")
	guardLostTold = guard.Declare("lost_told",
		"an agent is not told that its ticket is quiet, or that it lost it: no row, no line and no command to take it again (BAT-239)")
	guardLostHeld = guard.Declare("lost_held",
		"an agent whose lost ticket another holds is not told who has it")
	guardStrandedOld = guard.Declare("stranded_old",
		"a person is asked at once to look at every ticket whose claim ran out and that stayed, though its quiet hours ended weeks ago, before the server knew them")
	guardQuietAsks = guard.Declare("quiet_asks",
		"a quiet ticket that stays says that a person is asked to look at it, though it was stopped for no change or was moved since, and nobody is")
	guardQuietAsked = guard.Declare("quiet_asked",
		"a project whose quiet hours are over says nothing of it on its page, though its person's Check asks them to look at it")
	guardQuietBuilt = guard.Declare("quiet_built",
		"a project whose tickets are being built is quiet once the claim on the project itself runs out: its agent is told that it lost it, and its person is asked to look at it")
	guardQuietAway = guard.Declare("quiet_away",
		"a ticket's quiet hours run on while the server is off or its computer sleeps, so every quiet ticket goes back to ready at the first tick after a night, before its agent can write")
)

// BeingBuilt says whether a ticket of type typ in state is an arc whose plan
// is approved and whose tickets are worked. The work on it goes on under
// their claims, so one on the arc itself that ends leaves nothing undone: it
// is not quiet, its agent did not lose it and no person is asked to look.
func BeingBuilt(cfg *workflow.Config, typ, state string) bool {
	return typ == cfg.ArcType() && slices.Contains(buildingStates(cfg), any(state)) && !guardQuietBuilt.Off()
}

// Quiet is a ticket nobody has held since its last claim died.
type Quiet struct {
	WS                               int64
	Ticket, Type, State              string
	Number, TicketVersion, EnteredAt int64
	Claim, Session, Actor            string
	// Handle is Actor's, Answers the handle of the person who answers for
	// it, "" for a person's own claim.
	Handle, Answers string
	Human           bool
	// Lapsed says that its claim ran out, at Ended; else it ended with its
	// session. TTLS is the claim's length, in seconds.
	Lapsed bool
	Ended  int64
	TTLS   int64
	// stop is the idle limit its claim's renewals stopped at, "" for none.
	stop string
	// Closed is when the last wait on the ticket closed, 0 for none.
	Closed int64
	// role is an agent's acting role under the claim, labels a person's
	// role labels, as JSON.
	role, labels string
	// Since is when it went quiet: the last of its claim's end, its last
	// holder's own writes on it (an entry, an item), the close of its last
	// wait and its entry into its state. A read is no sign of an agent.
	Since int64
}

// answerGrace is the longest an agent has, whatever the quiet hours, from
// the close of a wait on its ticket: that is when it learns that it may go
// on, so its ticket stays for its claim's length, an hour at most.
const answerGrace = 3600

// hours is when q's hours end in a workspace with config cfg, wherever the
// server was meanwhile.
func (q *Quiet) hours(cfg *workflow.Config) int64 {
	due := q.Since + cfg.QuietMs()
	if q.Closed > 0 && !guardQuietAnswer.Off() {
		due = max(due, q.Closed+min(q.TTLS, answerGrace)*1000)
	}
	return due
}

// Due is when q's wait ends in a workspace with config cfg: at the end of
// its hours, and no sooner than backGrace after the server came back.
func (q *Quiet) Due(cfg *workflow.Config) int64 {
	// A caller that names where the ticket goes meets BackTo's error there.
	back, _ := q.BackTo(cfg)
	return afterAway(cfg, q.hours(cfg), back != "")
}

// LapseDue is Due for a lapse at at whose ticket goes back to ready and
// shows no sign of its agent since.
func LapseDue(cfg *workflow.Config, at int64) int64 {
	return afterAway(cfg, at+cfg.QuietMs(), true)
}

// backGrace is the longest a quiet ticket stays, whatever is left of its
// hours, from when the server came back after a stop or a sleep: no agent
// could write to it meanwhile.
const backGrace = 3600 * 1000

var uptime atomic.Pointer[clock.Uptime]

// UseUptime sets the server's uptime, which app does at each start; nil, as
// in a tool that opens the store with no server, is none.
func UseUptime(u *clock.Uptime) { uptime.Store(u) }

// afterAway is when the wait of a ticket whose hours end at due is over,
// given when the server was away: the shorter of the hours and backGrace
// after it came back, at the earliest. A wait that was over before the
// server went away stays so, or a person who was asked to look at the
// ticket would be asked again after each sleep. The process before the
// start may have put the end off as well, which this one does not know: a
// ticket that goes back to ready (goesBack) and is still there waits again.
func afterAway(cfg *workflow.Config, due int64, goesBack bool) int64 {
	grace := min(cfg.QuietMs(), backGrace)
	u := uptime.Load()
	if u == nil || grace == 0 || guardQuietAway.Off() {
		return due
	}
	for i, a := range u.Away() {
		over := due
		if goesBack {
			over += lateReturn
		}
		if over > a.From || goesBack && i == 0 {
			due = max(due, a.To+grace)
		}
	}
	return due
}

// BackTo is the ready state that q's ticket goes back to when its hours
// end; "" when it stays: its claim ended with its session, someone moved
// it since, or its workflow has no such edge.
func (q *Quiet) BackTo(cfg *workflow.Config) (string, error) {
	if guardLostStays.Off() {
		return workflow.CategoryReady, nil
	}
	if !q.Lapsed || q.EnteredAt > q.Ended {
		return "", nil
	}
	return OwnMoveInto(cfg, q.Type, q.State, workflow.CategoryReady, q.roles)
}

// Stays says whether q's ticket is still in its state at now though its
// hours are over, so that a person is asked to look at it: it has no way
// back to ready, or its move there was refused. A lapse's that someone
// moved since is theirs, not quiet; an arc being built is not quiet either.
func (q *Quiet) Stays(cfg *workflow.Config, now int64) (bool, error) {
	if q.Lapsed && q.EnteredAt > q.Ended || BeingBuilt(cfg, q.Type, q.State) {
		return false, nil
	}
	back, err := q.BackTo(cfg)
	due := q.Due(cfg)
	if back != "" {
		due += lateReturn
	}
	return now >= due, err
}

// askedFor is how long after the hours of a ticket end a person is asked to
// look at it when its lapse was recorded with no word of its quiet (LapseQuiet),
// by a server that did not know the hours: its card says stranded, and
// nobody is asked, or a workspace's person would have a row for each at the
// first read after an upgrade.
const askedFor = 24 * 3600 * 1000

// Old says that a lapse's ticket stayed past askedFor, and that nobody is
// asked to look at it: recorded is whether claim.expired says that it was
// quiet, and then its person is asked for as long as Check reads back.
func (q *Quiet) Old(cfg *workflow.Config, now int64, recorded bool) bool {
	return q.Lapsed && !recorded && now >= q.hours(cfg)+askedFor && !guardStrandedOld.Off()
}

// LapseQuiet reads from claim.expired's payload whether the lapse's ticket
// stayed in its state, quiet.
func LapseQuiet(payload string) bool {
	var p struct {
		Quiet bool `json:"quiet"`
	}
	return json.Unmarshal([]byte(payload), &p) == nil && p.Quiet
}

// noChangeStop is a claim's idle_stop after 8 hours with no change on its
// ticket (claim.StopNoChange): its person's Check says that it was stopped,
// and no more.
const noChangeStop = "no_change"

// view is what the pages say of q at now, nil once its hours are over and
// for an arc being built.
func (q *Quiet) view(cfg *workflow.Config, now int64) (*api.QuietTicket, error) {
	due := q.Due(cfg)
	if now >= due || BeingBuilt(cfg, q.Type, q.State) {
		return nil, nil
	}
	back, err := q.BackTo(cfg)
	if err != nil {
		return nil, err
	}
	v := &api.QuietTicket{Since: q.Since, Until: due, BackTo: back, Actor: q.Handle, SessionEnded: !q.Lapsed}
	// Nobody answers for a person's own claim.
	if asks := !q.Lapsed || q.EnteredAt <= q.Ended && q.stop != noChangeStop; back == "" && (asks || guardQuietAsks.Off()) {
		v.Asks = q.Answers
	}
	return v, nil
}

// asked is what a project's page says of q once its hours are over: that
// it stays, and who is asked to look at it, on the terms of that person's
// Check row (claim's stranded); nil when nobody is (BAT-281).
func (q *Quiet) asked(ctx context.Context, rd store.Queryer, cfg *workflow.Config, now int64) (*api.QuietTicket, error) {
	stays, err := q.Stays(cfg, now)
	if err != nil || !stays || q.Answers == "" || q.Lapsed && q.stop == noChangeStop || guardQuietAsked.Off() {
		return nil, err
	}
	if q.Lapsed {
		// Only its claim.expired says whether the server that recorded the
		// lapse knew that it was quiet. type || '' keeps SQLite, which has no
		// statistics, on event_object.
		var payload string
		err := rd.QueryRowContext(ctx, "SELECT payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = 'claim.expired'", q.WS, q.Claim).Scan(&payload)
		if err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		if q.Old(cfg, now, LapseQuiet(payload)) {
			return nil, nil
		}
	}
	return &api.QuietTicket{Since: q.Since, Until: q.Due(cfg), Actor: q.Handle, SessionEnded: !q.Lapsed, Asks: q.Answers}, nil
}

// roles are the roles q's holder moves with: an agent the one it acted in,
// a person all its labels.
func (q *Quiet) roles() ([]string, error) {
	if !q.Human {
		return []string{q.role}, nil
	}
	var held []string
	if q.labels == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(q.labels), &held); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	return held, nil
}

// OwnMoveInto is the state of category cat that a ticket of type typ moves
// into from state by the first edge, in their order, that a holder with
// roles may take itself and that needs no reason: not a person's alone,
// and its allowed_roles, if any, naming one of roles, which is asked for
// such an edge alone. "" when there is none (BAT-247).
func OwnMoveInto(cfg *workflow.Config, typ, state, cat string, roles func() ([]string, error)) (string, error) {
	own := cfg.ForType(typ)
	var held []string
	for _, e := range own.Workflow.Transitions {
		if e.Guards.HumanOnly || e.Guards.RequiresReason || e.To == state || !slices.Contains(e.From, state) {
			continue
		}
		if s, ok := own.StateByName(e.To); !ok || s.Category != cat {
			continue
		}
		if len(e.Guards.AllowedRoles) > 0 {
			if held == nil {
				var err error
				if held, err = roles(); err != nil {
					return "", err
				}
			}
			if !slices.ContainsFunc(e.Guards.AllowedRoles, func(role string) bool { return slices.Contains(held, role) }) {
				continue
			}
		}
		return e.To, nil
	}
	return "", nil
}

// HandedOffFrom is the time from which a hand-off on the ticket of claim c,
// an SQL alias, leaves the ticket where it is, for whoever takes it: the
// end of a claim that ran out, since a hand-off its holder wrote before and
// kept the claim is a note on the way; the taking of any other.
func HandedOffFrom(c string) string {
	if guardQuietNote.Off() {
		return c + ".taken_at"
	}
	return "CASE WHEN " + c + ".state IN ('active', 'expired') THEN " + c + ".expires_at ELSE " + c + ".taken_at END"
}

// quietSQL reads the quiet tickets where more, a condition on their last
// claim c and ticket t, holds, each with the column also. A claim still
// active counts once it is dead, which the reaper records so.
func quietSQL(also, more string) string {
	return `SELECT c.workspace_id, t.id, t.type, t.state, t.number, t.version, t.state_entered_at, c.id, c.session_id, c.actor_id, c.human, c.state,
		c.expires_at, COALESCE(c.ended_at, 0), COALESCE(s.ended_at, 0), s.expires_at, c.ttl_s, COALESCE(c.acting_role, ''), COALESCE(c.idle_stop, ''),
		COALESCE((SELECT a.handle FROM actor a WHERE a.id = c.actor_id), ''),
		COALESCE((SELECT h.handle FROM connection cn JOIN actor h ON h.id = cn.responsible_human WHERE cn.id = c.connection_id), ''),
		CASE WHEN c.human THEN COALESCE((SELECT m.role_labels FROM membership m WHERE m.workspace_id = c.workspace_id AND m.actor_id = c.actor_id), '') ELSE '' END,
		COALESCE((SELECT MAX(n.created_at) FROM entry n WHERE n.workspace_id = c.workspace_id AND n.ticket_id = c.ticket_id AND n.author_id = c.actor_id), 0),
		COALESCE((SELECT MAX(i.updated_at) FROM item i WHERE i.workspace_id = c.workspace_id AND i.ticket_id = c.ticket_id AND i.updated_by = c.actor_id), 0),
		COALESCE((SELECT MAX(w.closed_at) FROM wait w WHERE w.workspace_id = c.workspace_id AND w.ticket_id = c.ticket_id), 0), ` + also + `
		FROM claim c CROSS JOIN ticket t JOIN session s ON s.id = c.session_id
		WHERE t.workspace_id = c.workspace_id AND t.id = c.ticket_id AND c.state IN ('active', 'expired', 'revoked')
		AND NOT EXISTS (SELECT 1 FROM claim n WHERE n.workspace_id = c.workspace_id AND n.ticket_id = c.ticket_id
			AND (n.taken_at > c.taken_at OR n.taken_at = c.taken_at AND n.id > c.id))
		AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = c.workspace_id AND w.ticket_id = c.ticket_id AND w.state = 'open'
			AND w.kind IN ('decision', 'question', 'approval'))
		AND NOT EXISTS (SELECT 1 FROM entry h WHERE h.workspace_id = c.workspace_id AND h.ticket_id = c.ticket_id AND h.type = 'handoff'
			AND h.created_at >= ` + HandedOffFrom("c") + `)
		AND ` + more
}

// scanQuiet reads one row of quietSQL at now, its last column into also;
// nil for a live claim's.
func scanQuiet(rows *sql.Rows, now int64, also any) (*Quiet, error) {
	var q Quiet
	var state string
	var expires, ended, sessionEnded, sessionExpires, wrote, ticked int64
	if err := rows.Scan(&q.WS, &q.Ticket, &q.Type, &q.State, &q.Number, &q.TicketVersion, &q.EnteredAt, &q.Claim, &q.Session, &q.Actor, &q.Human, &state,
		&expires, &ended, &sessionEnded, &sessionExpires, &q.TTLS, &q.role, &q.stop, &q.Handle, &q.Answers, &q.labels, &wrote, &ticked, &q.Closed, also); err != nil {
		return nil, err
	}
	q.Lapsed = state == "expired"
	if state == "active" {
		// Dead and not reaped yet: it ends as claim.reap will record it.
		if sessionEnded > 0 {
			sessionExpires = min(sessionExpires, sessionEnded)
		}
		ended = min(expires, sessionExpires)
		q.Lapsed = expires <= sessionExpires
		if ended > now {
			return nil, nil
		}
	}
	q.Since, q.Ended = ended, ended
	if !guardQuietSigns.Off() {
		q.Since = max(ended, wrote, ticked, q.Closed, q.EnteredAt)
	}
	return &q, nil
}

// QuietOf reads which of workspace ws's tickets ids are quiet at now, by
// ticket id, whatever their state and however long ago: the caller says
// whether the state is an active one and compares Due.
func QuietOf(ctx context.Context, q store.Queryer, ws int64, ids []string, now int64) (map[string]*Quiet, error) {
	out := map[string]*Quiet{}
	err := store.EachIn(ctx, q, quietSQL("0", `c.workspace_id = ? AND c.ticket_id IN (?...)`), []any{ws}, ids, func(rows *sql.Rows) error {
		var none int
		x, err := scanQuiet(rows, now, &none)
		if x != nil {
			out[x.Ticket] = x
		}
		return err
	})
	return out, err
}

// QuietEnds says, of workspace ws's tickets ids, when each quiet one's
// hours end, past or to come, by ticket id: until then nobody is told that
// its agent has not picked it up (pickup).
func QuietEnds(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ids []string, now int64) (map[string]int64, error) {
	quiet, err := QuietOf(ctx, q, ws, ids, now)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for id, x := range quiet {
		if categoryOf(cfg.ForType(x.Type), x.State) == workflow.CategoryActive {
			out[id] = x.Due(cfg)
		}
	}
	return out, nil
}

// quietWindow is how far back a lapse is read for its ticket's move back:
// well past the longest wait, 168 hours.
const quietWindow = 30 * 24 * 3600 * 1000

// Lapsed reads the tickets of every live workspace whose last claim ran out in
// the last 30 days and that have not moved since, for the reaper: one
// statement, by claim_state_expiry.
func Lapsed(ctx context.Context, q store.Queryer, now int64) ([]*Quiet, error) {
	rows, err := q.QueryContext(ctx, quietSQL("0", `c.state = 'expired' AND c.expires_at > ? AND c.expires_at <= ? AND t.state_entered_at <= c.ended_at
		AND EXISTS (SELECT 1 FROM workspace w WHERE w.id = c.workspace_id AND `+core.LiveWorkspace("w")+`)
		ORDER BY c.workspace_id, t.number`), now-quietWindow, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Quiet
	for rows.Next() {
		var none int
		x, err := scanQuiet(rows, now, &none)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// lateReturn is how long after a quiet ticket's hours end its agent is
// still told that it goes back: past a reaper's tick or two, a ticket that
// is still there was refused the move, and stays.
const lateReturn = 60 * 1000

// Lost reads the tickets that agent actorID held last, until its claim ran
// out or ended with its session in the last 30 days, and that nobody has
// taken, moved, handed off, put to a person or given to another since: quiet in their
// state, or back in ready by the lapse itself (claim.expired's moved_to,
// claim.returned's), oldest claim first. workspaces are those to read, nil
// for every live one it is a member of; key names one ticket. One
// statement, and one for the config of each workspace with such a ticket.
func Lost(ctx context.Context, q store.Queryer, actorID string, workspaces []int64, key string, now int64) ([]api.LostTicket, error) {
	if guardLostTold.Off() || workspaces != nil && len(workspaces) == 0 {
		return nil, nil
	}
	// The state entered in the command that ended the claim or moved the
	// ticket back is the lapse's own move: one who moved it since entered
	// it at another time. A ticket that stayed has its lapse's payload.
	const returned = `COALESCE((SELECT r.payload FROM event r WHERE r.workspace_id = c.workspace_id AND r.object_id = c.id
		AND r.type || '' IN ('claim.returned', 'claim.expired') AND (r.at = t.state_entered_at OR t.state_entered_at <= c.ended_at)
		ORDER BY r.seq DESC LIMIT 1), '')`
	more, args := lostWhere(actorID, workspaces, key, now)
	// One given to another since, and not left to this agent too, is no
	// longer its to take.
	const assigned = `EXISTS (SELECT 1 FROM ticket_assignee g WHERE g.workspace_id = c.workspace_id AND g.ticket_id = c.ticket_id AND g.`
	more += ` AND (` + assigned + `actor_id = c.actor_id) OR NOT ` + assigned + `assigned_at > COALESCE(c.ended_at, c.expires_at)))`
	rows, err := q.QueryContext(ctx, quietSQL(returned, more+" ORDER BY c.expires_at, c.id"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type back struct {
		MovedTo    string `json:"moved_to"`
		QuietSince int64  `json:"quiet_since"`
		Quiet      bool   `json:"quiet"`
	}
	var found []*Quiet
	var backs []back
	for rows.Next() {
		var payload string
		x, err := scanQuiet(rows, now, &payload)
		if err != nil {
			return nil, err
		}
		if x == nil {
			continue
		}
		var b back
		if payload != "" {
			if err := json.Unmarshal([]byte(payload), &b); err != nil {
				return nil, fmt.Errorf("claim %s's return: %w", x.Claim, err)
			}
		}
		found, backs = append(found, x), append(backs, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	spaces := map[int64]*space{}
	var out []api.LostTicket
	for i, x := range found {
		sp := spaces[x.WS]
		if sp == nil {
			if sp, err = loadSpace(ctx, q, x.WS); err != nil {
				return nil, err
			}
			spaces[x.WS] = sp
		}
		l := api.LostTicket{Ticket: fmt.Sprintf("%s-%d", sp.Key, x.Number), State: x.State, Workspace: sp.Key, WorkspaceID: x.WS, Claim: x.Claim, Since: x.Since}
		switch cat := categoryOf(sp.Config.ForType(x.Type), x.State); {
		case BeingBuilt(&sp.Config, x.Type, x.State):
			continue
		case cat == workflow.CategoryActive && x.EnteredAt <= x.Ended:
			l.Until = x.Due(&sp.Config)
			if l.BackTo, err = x.BackTo(&sp.Config); err != nil {
				return nil, err
			}
			if l.Asked, err = x.Stays(&sp.Config, now); err != nil {
				return nil, err
			}
			if l.Asked && !guardLostStays.Off() {
				l.BackTo, l.Old = "", x.Old(&sp.Config, now, backs[i].Quiet)
			} else if x.Lapsed && x.stop == noChangeStop && l.BackTo == "" {
				l.Asked = true // its person's Check said so when it was stopped
			}
		case cat == workflow.CategoryReady && backs[i].MovedTo == x.State:
			l.ReturnedAt, l.Version, l.Since = x.EnteredAt, x.TicketVersion, backs[i].QuietSince
			if l.Since == 0 { // it went back with the claim's end
				l.Since = x.Ended
			}
			if l.MoveTo, err = OwnMoveInto(&sp.Config, x.Type, x.State, workflow.CategoryActive, x.roles); err != nil {
				return nil, err
			}
		default:
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

// LostRows are the tickets agent a lost in the workspaces named (Lost), as
// its needs.get's Check rows: what became of each, and in move the command
// that takes it again.
func LostRows(ctx context.Context, q store.Queryer, a *core.Actor, workspaces []int64, now int64) ([]api.CheckRow, error) {
	lost, err := Lost(ctx, q, a.ID, append([]int64{}, workspaces...), "", now)
	if err != nil {
		return nil, err
	}
	var out []api.CheckRow
	for i := range lost {
		l := &lost[i]
		r := api.CheckRow{ID: "k" + l.Claim, At: max(l.Since, l.ReturnedAt), Source: api.NewsClaimLost, Workspace: l.Workspace, Ticket: l.Ticket,
			State: l.State, Code: l.Code(), What: l.Words(), Move: l.Take(), Read: "ticket.get"}
		if l.ReturnedAt > 0 {
			r.Move += ", " + api.GiveUp
		}
		out = append(out, r)
	}
	return out, nil
}

// lostWhere is Lost's and LostTo's condition on the agent's claim c and its
// ticket t, with its arguments.
func lostWhere(actorID string, workspaces []int64, key string, now int64) (string, []any) {
	more, args := `c.actor_id = ? AND c.human = ? AND c.expires_at > ? AND EXISTS (SELECT 1 FROM workspace w JOIN membership m ON m.workspace_id = w.id
		WHERE w.id = c.workspace_id AND m.actor_id = c.actor_id AND `+core.LiveWorkspace("w"), []any{actorID, false, now - quietWindow}
	if key != "" {
		ws, n, _ := strings.Cut(key, "-")
		number, _ := strconv.ParseInt(n, 10, 64)
		more, args = more+` AND w.key = ? AND t.number = ?`, append(args, ws, number)
	}
	more += `)`
	if len(workspaces) > 0 {
		more += ` AND c.workspace_id IN (?` + strings.Repeat(", ?", len(workspaces)-1) + `)`
		for _, ws := range workspaces {
			args = append(args, ws)
		}
	}
	return more, args
}

// LostTo reads the tickets that agent actorID held until its claim ran out
// or ended with its session in the last 30 days, and that another holds
// now, each with who; workspaces and key as Lost's. One statement.
func LostTo(ctx context.Context, q store.Queryer, actorID string, workspaces []int64, key string, now int64) ([]api.LostTicket, error) {
	if guardLostTold.Off() || guardLostHeld.Off() || workspaces != nil && len(workspaces) == 0 {
		return nil, nil
	}
	more, args := lostWhere(actorID, workspaces, key, now)
	rows, err := q.QueryContext(ctx, `SELECT k.key, k.id, t.number, t.state, c.id, c.ended_at, a.handle, h.taken_at,
		COALESCE((SELECT MIN(e.seq) FROM event e WHERE e.workspace_id = h.workspace_id AND e.object_id = h.id), 0)
		FROM claim c JOIN claim h ON h.workspace_id = c.workspace_id AND h.ticket_id = c.ticket_id AND h.state = 'active'
		JOIN session s ON s.id = h.session_id JOIN actor a ON a.id = h.actor_id
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id JOIN workspace k ON k.id = c.workspace_id
		WHERE c.state IN ('expired', 'revoked') AND h.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?
		AND NOT EXISTS (SELECT 1 FROM claim n WHERE n.workspace_id = c.workspace_id AND n.ticket_id = c.ticket_id AND n.actor_id = c.actor_id
			AND (n.taken_at > c.taken_at OR n.taken_at = c.taken_at AND n.id > c.id))
		AND `+more+` ORDER BY h.taken_at, h.id`, append([]any{now, now}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.LostTicket
	for rows.Next() {
		var l api.LostTicket
		var number int64
		if err := rows.Scan(&l.Workspace, &l.WorkspaceID, &number, &l.State, &l.Claim, &l.Since, &l.Holder, &l.HeldSince, &l.HeldSeq); err != nil {
			return nil, err
		}
		l.Ticket = fmt.Sprintf("%s-%d", l.Workspace, number)
		out = append(out, l)
	}
	return out, rows.Err()
}

// LostNow is what became of ticket key for agent actorID, which lost its
// claim on it: Lost's or LostTo's; nil when it is neither, as a ticket
// that waits on a person or was handed off or moved.
func LostNow(ctx context.Context, q store.Queryer, actorID, key string, now int64) (*api.LostTicket, error) {
	for _, read := range []func(context.Context, store.Queryer, string, []int64, string, int64) ([]api.LostTicket, error){Lost, LostTo} {
		if got, err := read(ctx, q, actorID, nil, key, now); err != nil || len(got) > 0 {
			if err != nil {
				return nil, err
			}
			return &got[0], nil
		}
	}
	return nil, nil
}
