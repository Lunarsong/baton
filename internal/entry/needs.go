package entry

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/store"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var guardAskedReply = guard.Declare("asked_reply",
	"an answer to the asker's question stays in You asked after the asker replied on its ticket")

var guardQuestionActingRole = guard.Declare("question_acting_role",
	"an agent is told that a question to a role it holds waits on its session, which acts in another and whose answer leaves it open (BAT-53)")

var guardOwnQuestion = guard.Declare("own_question",
	"an agent is told that it owes the answer to a question it asked its own role itself (BAT-53)")

var guardAskedOpenReply = guard.Declare("asked_open_reply",
	"an open You asked question shows no reply, so its asker cannot accept one")

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 0, 2 and 10; ruling R62): the open questions it answers (Answer).
// internal/needs reads these with every source's, so owed.list, needs.get
// and the board's owed_by_me agree. Owed gives every row, whatever after
// and limit say: internal/needs merges the sources' rows, sorts, filters,
// pages and fits them.

// openQuestion is an open question with what decides who answers it.
type openQuestion struct {
	ws                                       int64
	id, ticketID, ticketKey, body, addressee string
	author, authorKind, authorHandle         string
	responsible                              string // the asking agent's connection's responsible human, by id
	passedTo                                 string // the person a question to an agent was sent on to, by id (R481)
	passedAt                                 int64
	createdAt, createdSeq                    int64
	// to and why are, of one that names no one alone, whom it goes to and
	// why, an api.Asked* reason (unnamed), and mentions the members it
	// mentions who can write; responsible, whom responsibleHandle names, is
	// "" when that person may no longer write in the workspace.
	to, mentions      []recipient
	why               string
	responsibleHandle string
	// fixed is its newest correction, once correctedQuestions looked.
	fixed *Correction
	// movesAt is, of one that names no one and is with an agent, when the
	// first agent that has it may stop reading it, by the clock alone
	// (until): whom it goes to then is worked out then. 0 for any other.
	movesAt int64
}

// questionParty is the member an owed read asks about, in one workspace.
type questionParty struct {
	id, handle, kind, access string
	roles                    []string
	member, disabled         bool
}

// ActingRoles is Party.Acting for actor a: the roles its session acts in
// when it is an agent's session. It is nil for a person and for an agent's
// connection, which has no session: with nil, every role the actor holds
// counts.
func ActingRoles(a *core.Actor) map[int64]string {
	if a.Kind == core.KindHuman || a.SessionID == "" || guardQuestionActingRole.Off() {
		return nil
	}
	if a.Roles == nil {
		return map[int64]string{}
	}
	return a.Roles
}

// Owed lists the open questions party p answers here (dir by), or the open
// questions an actor asked (dir to). A question goes to its addressee, a
// holder of its role, or any human other than the asker; of the roles an
// agent holds, its session answers for the one it acts in, as answerCloses
// has it: authority goes by the acting role, so the role shown is the role
// used (docs/phase-1/design.md, section 6); and none an agent asked waits
// on itself. One with no addressee goes to whom unnamed finds. It sets
// p.MovesAt, when given, to when the first of the workspaces' questions that
// name no one may move on by time, whoever has it: it may come to p then.
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	list, err := openIn(ctx, q, p.Workspaces, nil)
	if err != nil {
		return nil, err
	}
	if p.MovesAt != nil {
		*p.MovesAt = 0
		for _, x := range list {
			if x.movesAt > 0 && (*p.MovesAt == 0 || x.movesAt < *p.MovesAt) {
				*p.MovesAt = x.movesAt
			}
		}
	}
	if dir == api.OwedDirTo {
		list = slices.DeleteFunc(list, func(x openQuestion) bool { return p.Kind != "actor" || x.author != p.Actor })
	} else if list, err = answeredBy(ctx, q, p, list); err != nil {
		return nil, err
	}
	out, err := questionRows(ctx, q, list, p.Actor)
	if err != nil {
		return nil, err
	}
	if dir != api.OwedDirTo && p.Kind == "actor" {
		if err := latestSince(ctx, q, list, p.Actor, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Answering lists, by entry id, the open questions party p answers, as
// Owed's dir by finds them, without their rows: the questions needs.get's
// Answer lists, which its FYI leaves out of the replies (BAT-212).
func Answering(ctx context.Context, q store.Queryer, p api.Party) (map[string]bool, error) {
	list, err := openIn(ctx, q, p.Workspaces, nil)
	if err == nil {
		list, err = answeredBy(ctx, q, p, list)
	}
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(list))
	for _, x := range list {
		ids[x.id] = true
	}
	return ids, nil
}

// answeredBy keeps of list the questions party p answers.
func answeredBy(ctx context.Context, q store.Queryer, p api.Party, list []openQuestion) ([]openQuestion, error) {
	var me map[int64]questionParty
	if p.Kind == "actor" && len(list) > 0 {
		var err error
		if me, err = partyIn(ctx, q, p.Workspaces, p); err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(list, func(x openQuestion) bool { return !answers(x, p, me[x.ws]) }), nil
}

// Waiting is an open question that waits on an actor, as its digest names
// it.
type Waiting struct {
	ID, Ticket string
	By         string // the asker's handle
	Addressee  string
	Why        string // whom one that names no one goes to, an api.Asked* reason
	Body       string // the words that hold
	Read       string // the entry Body is from: the question, or its correction
	At         int64
	ForPeople  bool // asked of any_human, which it answers for people
}

// WaitingOn lists, oldest first, workspace ws's open questions that wait on
// actor a: those Owed's dir by gives it, and for an agent those
// CoordinatorOwed does (ForPeople), under cfg, ws's config in force. It
// reads four statements however many questions are open, and unnamed's when
// some name no one: no question's waits and no newest entry, which Owed's
// rows show and the digest does not.
func WaitingOn(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, cfg *workflow.Config) ([]Waiting, error) {
	list, err := openIn(ctx, q, []int64{ws}, nil)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Acting: ActingRoles(a)}
	in, err := partyIn(ctx, q, []int64{ws}, p)
	if err != nil {
		return nil, err
	}
	me := in[ws]
	coordinates := false
	if a.Kind == core.KindAgent && me.member && !me.disabled {
		// A digest's actor is read from its session, which does not say
		// where the agent holds Admin; its membership does.
		as := *a
		as.Admin = map[int64]bool{ws: me.access == "admin"}
		coordinates = answersForPeople(&as, ws, cfg)
	}
	if err := correctedQuestions(ctx, q, list); err != nil {
		return nil, err
	}
	var out []Waiting
	for _, x := range list {
		mine := answers(x, p, me)
		if !mine && !(coordinates && forPeople(x, a)) {
			continue
		}
		out = append(out, Waiting{ID: x.id, Ticket: x.ticketKey, By: x.authorHandle, Addressee: x.addressee, Why: x.why, Body: x.body, Read: x.read(),
			At: x.createdAt, ForPeople: !mine})
	}
	return out, nil
}

// answers reports whether party p (me, in this workspace) answers x.
func answers(x openQuestion, p api.Party, me questionParty) bool {
	if p.Kind == "role" {
		return x.addressee == core.AudienceRole+p.Role
	}
	if !me.member || me.disabled || me.access == "viewer" {
		return false
	}
	if x.passedTo != "" && x.passedTo == me.id && !guardPickupPersonAnswers.Off() {
		return true
	}
	human := me.kind == core.KindHuman
	// What an agent asked waits on whoever else holds the role it asked,
	// never on itself, by the digest, needs.get, owed.list and the board
	// alike.
	if !human && x.author == me.id && !guardOwnQuestion.Off() {
		return false
	}
	switch {
	case x.addressee == "":
		return x.goesTo(me)
	case x.addressee == core.AudienceAnyHuman:
		return human && me.id != x.author
	case strings.HasPrefix(x.addressee, core.AudienceRole):
		label := strings.TrimPrefix(x.addressee, core.AudienceRole)
		for _, r := range me.roles {
			if r == label {
				return true
			}
		}
		return false
	}
	return x.addressee == me.handle
}

// partyIn reads actor p's membership of each of the workspaces, by
// workspace, with the roles it answers for there: those it holds, or of them
// the one its session acts in.
func partyIn(ctx context.Context, q store.Queryer, spaces []int64, p api.Party) (map[int64]questionParty, error) {
	kind := core.KindAgent
	if p.Human {
		kind = core.KindHuman
	}
	out := make(map[int64]questionParty, len(spaces))
	args := []any{p.Actor}
	for _, ws := range spaces {
		out[ws] = questionParty{id: p.Actor, handle: p.Handle, kind: kind}
		args = append(args, ws)
	}
	if len(spaces) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT m.workspace_id, m.access, m.role_labels, CASE WHEN a.disabled_at IS NULL THEN 0 ELSE 1 END
		FROM membership m JOIN actor a ON a.id = m.actor_id WHERE m.actor_id = ? AND m.workspace_id IN `+store.Marks(len(spaces)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ws int64
		var access, labels string
		var disabled bool
		if err := rows.Scan(&ws, &access, &labels, &disabled); err != nil {
			return nil, err
		}
		me := out[ws]
		me.access, me.disabled, me.member = access, disabled, true
		if labels != "" {
			if err := json.Unmarshal([]byte(labels), &me.roles); err != nil {
				return nil, fmt.Errorf("membership role_labels: %w", err)
			}
		}
		if p.Acting != nil {
			me.roles = slices.DeleteFunc(me.roles, func(r string) bool { return r != p.Acting[ws] })
		}
		out[ws] = me
	}
	return out, rows.Err()
}

// AnswersOf lists, by entry id, which of the open questions named viewer a
// answers, by the rule Owed lists them by.
func AnswersOf(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, entries []string) (map[string]bool, error) {
	return AnswersIn(ctx, q, a, []int64{ws}, entries)
}

// AnswersIn is AnswersOf in any of the workspaces spaces.
func AnswersIn(ctx context.Context, q store.Queryer, a *core.Actor, spaces []int64, entries []string) (map[string]bool, error) {
	list, err := openIn(ctx, q, spaces, entries)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Acting: ActingRoles(a),
		Workspaces: spaces}
	if list, err = answeredBy(ctx, q, p, list); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, x := range list {
		ids[x.id] = true
	}
	return ids, nil
}

// openIn lists the open questions of the workspaces, or of those the ones
// named by id when any are, each with its ticket's key, its asker and, when
// it names no one, whom it goes to, a workspace's oldest first: needs orders
// them over workspaces. One
// statement reads them for every workspace: entry_type_state, which finds
// them, has no workspace, so one a workspace would walk them all each time.
func openIn(ctx context.Context, q store.Queryer, spaces []int64, only []string) ([]openQuestion, error) {
	if len(spaces) == 0 {
		return nil, nil
	}
	args := []any{api.EntryQuestion, api.EntryOpen}
	for _, ws := range spaces {
		args = append(args, ws)
	}
	// + keeps SQLite on entry_type_state, the questions, where a plain
	// workspace_id may have it read a workspace's every entry.
	which := "+e.workspace_id IN " + store.Marks(len(spaces))
	if len(only) > 0 {
		which = "e.workspace_id IN " + store.Marks(len(spaces)) + " AND e.id IN " + store.Marks(len(only))
		for _, id := range only {
			args = append(args, id)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT e.workspace_id, e.id, e.ticket_id, w.key, t.number, e.body, COALESCE(e.addressee, ''), e.author_id, e.author_kind,
		COALESCE(a.handle, ''), COALESCE(p.id, ''), COALESCE(p.handle, ''), e.created_at, e.created_seq, COALESCE(pk.person_id, ''),
		COALESCE(pk.passed_at, 0)
		FROM entry e JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
		JOIN workspace w ON w.id = e.workspace_id
		LEFT JOIN actor a ON a.id = e.author_id
		LEFT JOIN connection c ON c.id = e.author_connection_id
		LEFT JOIN actor p ON p.id = c.responsible_human AND `+ableThere("e.workspace_id")+`
		LEFT JOIN pickup pk ON pk.workspace_id = e.workspace_id AND pk.item_kind = 'question' AND pk.object_id = e.id AND pk.state = 'passed'
		WHERE e.type = ? AND e.state = ? AND `+which+` ORDER BY e.created_seq`, args...)
	if err != nil {
		return nil, err
	}
	var out []openQuestion
	for rows.Next() {
		var x openQuestion
		var key string
		var n int64
		if err := rows.Scan(&x.ws, &x.id, &x.ticketID, &key, &n, &x.body, &x.addressee, &x.author, &x.authorKind, &x.authorHandle,
			&x.responsible, &x.responsibleHandle, &x.createdAt, &x.createdSeq, &x.passedTo, &x.passedAt); err != nil {
			rows.Close()
			return nil, err
		}
		x.ticketKey = fmt.Sprintf("%s-%d", key, n)
		out = append(out, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	each := make([]*openQuestion, len(out))
	for i := range out {
		each[i] = &out[i]
	}
	return out, unnamed(ctx, q, each)
}

// askedQuestion is one of an actor's questions to others, open or
// answered, with what its You asked row shows.
type askedQuestion struct {
	openQuestion
	state, resolution, closedBy string
	closedAt                    int64
	labelled                    bool
	// bySession says another session of the agent that asked answered it.
	bySession bool
}

// Asked lists the questions actor p asked here (You asked, D66 B; R241):
// each open one, and each answered by someone else since since, with its
// answer, unless the asker wrote on its ticket after the answer, which
// acts on it as a reply. To a session of an agent (p.Session) another
// session of the agent is someone else when the question names no one and
// ToldSession has it told. A row's State is open or answered. An open
// row's answer is its newest reply by someone else (replyOf, R306),
// which its asker may mark as the answer. Whether the asker accepted an
// answer, or set a reply aside, is its question read marker, which
// internal/needs reads against the row's answer.at.
func Asked(ctx context.Context, q store.Queryer, p api.Party, since int64) ([]api.OwedRow, error) {
	if p.Kind != "actor" {
		return nil, nil
	}
	list, err := askedIn(ctx, q, p.Workspaces, p.Actor, p.Session, since)
	if err != nil {
		return nil, err
	}
	if !guardAskedReply.Off() {
		if list, err = unreplied(ctx, q, list, p.Session); err != nil {
			return nil, err
		}
	}
	open := make([]openQuestion, len(list))
	for i, x := range list {
		open[i] = x.openQuestion
	}
	out, err := questionRows(ctx, q, open, p.Actor)
	if err != nil {
		return nil, err
	}
	for i, x := range list {
		out[i].State, out[i].QuestionTicket = x.state, x.labelled
	}
	if err := answersTo(ctx, q, list, out); err != nil {
		return nil, err
	}
	if err := answersGiven(ctx, q, list, out); err != nil {
		return nil, err
	}
	if !guardAskedOpenReply.Off() {
		if err := repliesTo(ctx, q, list, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// askedIn reads actor's questions in the workspaces, in openIn's order and
// in one statement as it does: the open ones, and those someone else
// answered since since, for session, one of actor's, another session of
// actor too (ToldSession). closed_by is the same for both, so an answer
// that session or the one that asked marked itself is told by the event of
// its marking.
func askedIn(ctx context.Context, q store.Queryer, spaces []int64, actor, session string, since int64) ([]askedQuestion, error) {
	if len(spaces) == 0 {
		return nil, nil
	}
	now, _ := core.NowOf(ctx)
	args := []any{api.LabelQuestion, actor, api.EntryOpen, api.EntryAnswered, since, session, session, session, now, session}
	for _, ws := range spaces {
		args = append(args, ws)
	}
	// By entry_question_author, which the planners take only for its own
	// words, the type not bound. + keeps SQLite on it, where a plain
	// workspace_id has it read a workspace's every entry.
	rows, err := q.QueryContext(ctx, `SELECT e.workspace_id, e.id, e.ticket_id, w.key, t.number, e.body, COALESCE(e.addressee, ''), COALESCE(a.handle, ''),
		e.created_at, e.created_seq, e.state, COALESCE(e.resolution, ''), COALESCE(e.closed_at, 0),
		COALESCE((SELECT h.handle FROM actor h WHERE h.id = e.closed_by), ''),
		CASE WHEN EXISTS (SELECT 1 FROM ticket_label l WHERE l.workspace_id = e.workspace_id AND l.ticket_id = e.ticket_id AND l.label = ?)
		THEN 1 ELSE 0 END,
		CASE WHEN e.closed_by = e.author_id THEN 1 ELSE 0 END
		FROM entry e JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
		JOIN workspace w ON w.id = e.workspace_id
		LEFT JOIN actor a ON a.id = e.author_id
		WHERE e.type = '`+api.EntryQuestion+`' AND e.author_id = ?
		AND (e.state = ? OR e.state = ? AND e.closed_at >= ? AND (e.closed_by <> e.author_id
			OR ? <> '' AND NOT EXISTS (SELECT 1 FROM event v WHERE v.workspace_id = e.workspace_id AND v.object_id = e.id
				AND v.type || '' = '`+EventStateSet+`' AND v.at = e.closed_at AND v.actor_session_id IN (e.author_session_id, ?)) AND `+ToldSession("e")+`))
		AND +e.workspace_id IN `+store.Marks(len(spaces))+` ORDER BY e.created_seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []askedQuestion
	for rows.Next() {
		var x askedQuestion
		var key string
		var n int64
		if err := rows.Scan(&x.ws, &x.id, &x.ticketID, &key, &n, &x.body, &x.addressee, &x.authorHandle, &x.createdAt, &x.createdSeq,
			&x.state, &x.resolution, &x.closedAt, &x.closedBy, &x.labelled, &x.bySession); err != nil {
			return nil, err
		}
		x.author, x.ticketKey = actor, fmt.Sprintf("%s-%d", key, n)
		out = append(out, x)
	}
	return out, rows.Err()
}

// unreplied leaves out of list the answered questions whose asker wrote on
// their ticket after the answer (R241's Reply): session, when another
// session of its agent answered. It reads each ticket once, for when its
// asker last wrote there, by entry_ticket_author, never the ticket's every
// entry.
func unreplied(ctx context.Context, q store.Queryer, list []askedQuestion, session string) ([]askedQuestion, error) {
	var tickets []string
	asker, wrote := "", map[string][2]int64{}
	siblings := false
	for _, x := range list {
		if x.state != api.EntryAnswered {
			continue
		}
		siblings = siblings || x.bySession
		if _, ok := wrote[x.ticketID]; !ok {
			asker, wrote[x.ticketID] = x.author, [2]int64{}
			tickets = append(tickets, x.ticketID)
		}
	}
	// The asker's last, and with an answer by another session its session's
	// last.
	const last = `COALESCE((SELECT e.created_at FROM entry e
		WHERE e.workspace_id = t.workspace_id AND e.ticket_id = t.id AND e.author_id = ? AND e.state <> ?`
	const newest = ` ORDER BY e.created_at DESC LIMIT 1), 0)`
	own, args := "0", []any{asker, api.EntryWithdrawn}
	if siblings {
		own, args = last+" AND e.author_session_id = ?"+newest, append(args, asker, api.EntryWithdrawn, session)
	}
	err := store.EachIn(ctx, q, "SELECT t.id, "+last+newest+", "+own+" FROM ticket t WHERE t.id IN (?...)", args, tickets, func(rows *sql.Rows) error {
		var id string
		var at [2]int64
		if err := rows.Scan(&id, &at[0], &at[1]); err != nil {
			return err
		}
		wrote[id] = at
		return nil
	})
	return slices.DeleteFunc(list, func(x askedQuestion) bool {
		at := wrote[x.ticketID]
		return x.state == api.EntryAnswered && (x.bySession && at[1] > x.closedAt || !x.bySession && at[0] > x.closedAt)
	}), err
}

// answersTo gives each answered question of list its row's answer, the one
// that closed it: who closed it and when, with the id, the time written and
// the words of the entry its resolution names, none when it names none or
// that entry is gone. One that was corrected has the words of its newest
// correction, and when that was written.
func answersTo(ctx context.Context, q store.Queryer, list []askedQuestion, out []api.OwedRow) error {
	named := map[string][]int{}
	var ids []string
	for i, x := range list {
		if x.state != api.EntryAnswered {
			continue
		}
		out[i].Answer = &api.OwedAnswer{By: x.closedBy, At: x.closedAt}
		var res struct {
			Entry string `json:"entry"`
		}
		if json.Unmarshal([]byte(x.resolution), &res) != nil || res.Entry == "" {
			continue
		}
		if named[res.Entry] == nil {
			ids = append(ids, res.Entry)
		}
		named[res.Entry] = append(named[res.Entry], i)
	}
	newer, err := Corrections(ctx, q, ids)
	if err != nil {
		return err
	}
	return store.EachIn(ctx, q, "SELECT workspace_id, id, body, created_at FROM entry WHERE id IN (?...)", nil, ids, func(rows *sql.Rows) error {
		var ws, written int64
		var id, body string
		if err := rows.Scan(&ws, &id, &body, &written); err != nil {
			return err
		}
		for _, i := range named[id] {
			if list[i].ws != ws {
				continue
			}
			a := out[i].Answer
			a.Entry, a.Written = id, written
			var cut bool
			if c, ok := newer[id]; ok {
				body, a.Correction, a.Corrected = c.Body, c.ID, c.At
			}
			if a.Text, cut = core.CutText(body, api.AskedAnswerMax); cut {
				out[i].Truncated = true
			}
		}
		return nil
	})
}

// replyKinds are the entry types that answer a question (R306): another
// question, a decision, a correction, a review or a system's entry does
// not.
var replyKinds = []any{api.EntryNote, api.EntryAnswer, api.EntryStatus, api.EntryEvidence, api.EntryFinding, api.EntryHandoff}

// repliesTo gives each open question of list its row's reply for You asked
// (R306): the newest entry that answers on its ticket since it (replyKinds,
// not the system's), not withdrawn, when it is by anyone but the asker, as
// marking it answered may name it (setRules); none when the asker wrote
// last, which acts on the reply as theirs. An answer to another question is
// passed over, and so is a note that replies to another entry. Its at and written are when it was written: the time a
// question read marker sets it aside at (Reopen).
func repliesTo(ctx context.Context, q store.Queryer, list []askedQuestion, out []api.OwedRow) error {
	at := map[string]int{}
	var ids []string
	for i, x := range list {
		if x.state != api.EntryAnswered {
			at[x.id] = i
			ids = append(ids, x.id)
		}
	}
	// Which entry is each one's reply, then each such entry once: a
	// ticket's newest is the reply to many of its questions.
	args := append([]any{api.EntryWithdrawn, core.KindSystem}, replyKinds...)
	aimed := api.EntryNote
	if guardReplyAimed.Off() {
		aimed = api.EntryAnswer
	}
	of := map[string][]int{}
	var replies []string
	if err := store.EachIn(ctx, q, `SELECT x.id, (SELECT e.id FROM entry e
			WHERE e.workspace_id = x.workspace_id AND e.ticket_id = x.ticket_id AND e.created_seq > x.created_seq AND e.state <> ? AND e.author_kind <> ?
			AND e.type IN (?, ?, ?, ?, ?, ?) AND (e.type NOT IN (?, ?) OR e.target_entry_id IS NULL OR e.target_entry_id = x.id)
			ORDER BY e.created_seq DESC LIMIT 1) FROM entry x WHERE x.id IN (?...)`, append(args, api.EntryAnswer, aimed), ids, func(rows *sql.Rows) error {
		var question string
		var reply sql.NullString
		if err := rows.Scan(&question, &reply); err != nil || !reply.Valid {
			return err
		}
		if of[reply.String] == nil {
			replies = append(replies, reply.String)
		}
		of[reply.String] = append(of[reply.String], at[question])
		return nil
	}); err != nil {
		return err
	}
	newer, err := Corrections(ctx, q, replies)
	if err != nil || len(replies) == 0 {
		return err
	}
	held, err := wordsAt(ctx, q, ids)
	if err != nil {
		return err
	}
	return store.EachIn(ctx, q, `SELECT e.id, e.author_id, COALESCE(h.handle, ''), e.created_at, e.created_seq, e.body FROM entry e
		LEFT JOIN actor h ON h.id = e.author_id WHERE e.id IN (?...)`, nil, replies, func(rows *sql.Rows) error {
		var author, body string
		var a api.OwedAnswer
		var seq int64
		if err := rows.Scan(&a.Entry, &author, &a.By, &a.At, &seq, &body); err != nil {
			return err
		}
		a.Written = a.At
		if c, ok := newer[a.Entry]; ok {
			body, a.Correction, a.Corrected = c.Body, c.ID, c.At
			seq = c.seq
		}
		written := max(a.Written, a.Corrected)
		var cut bool
		a.Text, cut = core.CutText(body, api.AskedAnswerMax)
		for _, i := range of[a.Entry] {
			if author == list[i].author {
				continue // the asker wrote last
			}
			one := a
			one.GivenTo = givenAnswer(held, list[i], seq, written)
			out[i].Answer = &one
			out[i].Truncated = out[i].Truncated || cut
		}
		return nil
	})
}

// latestLen is how much of the newest entry's words a question row keeps
// before it is fitted.
const latestLen = 80

// latestSince gives each question of list its row's newest entry by actor on
// its ticket since it, as marking it answered may name it (setRules): newer
// than the question, not the asker's, not withdrawn, and no note that
// replies to another entry; none when there is none
// (replies-needs.html B: "Your status, 14:20: Done.").
func latestSince(ctx context.Context, q store.Queryer, list []openQuestion, actor string, out []api.OwedRow) error {
	at := map[string]int{}
	var ids []string
	for i, x := range list {
		if actor != "" && actor != x.author {
			at[x.id] = i
			ids = append(ids, x.id)
		}
	}
	aimed := api.EntryNote
	if guardLatestAimed.Off() {
		aimed = ""
	}
	return store.EachIn(ctx, q, `WITH n AS MATERIALIZED (SELECT x.id AS question, (SELECT e.id FROM entry e
			WHERE e.workspace_id = x.workspace_id AND e.ticket_id = x.ticket_id AND e.author_id = ? AND e.created_seq > x.created_seq AND e.state <> ?
			AND (e.type <> ? OR e.target_entry_id IS NULL OR e.target_entry_id = x.id)
			ORDER BY e.created_seq DESC LIMIT 1) AS latest FROM entry x WHERE x.id IN (?...))
		SELECT n.question, e.id, e.type, e.created_at, e.body FROM n CROSS JOIN entry e WHERE e.id = n.latest`,
		[]any{actor, api.EntryWithdrawn, aimed}, ids, func(rows *sql.Rows) error {
			var question, body string
			var l api.OwedLatest
			if err := rows.Scan(&question, &l.Entry, &l.Type, &l.At, &body); err != nil {
				return err
			}
			r := &out[at[question]]
			var cut bool
			if l.Text, cut = core.CutText(body, latestLen); cut {
				r.Truncated = true
			}
			r.Latest = &l
			return nil
		})
}

// questionRows is each question's owed row, in list's order: its ticket, its
// words with its own first (R288), so the row's cut keeps the asker's words,
// who asked and when, whom it asks, and the question waits it stands for,
// which it reads a workspace at a time. One that was corrected has the words
// that hold now (correctedQuestions), and Told when reader, by actor id, was
// told of the change, which is not their own.
func questionRows(ctx context.Context, q store.Queryer, list []openQuestion, reader string) ([]api.OwedRow, error) {
	if err := correctedQuestions(ctx, q, list); err != nil {
		return nil, err
	}
	ids := map[int64][]string{}
	var spaces []int64
	for _, x := range list {
		if ids[x.ws] == nil {
			spaces = append(spaces, x.ws)
		}
		ids[x.ws] = append(ids[x.ws], x.id)
	}
	waits := map[string][]wait.Wait{}
	for _, ws := range spaces {
		on, err := wait.OpenOnTargets(ctx, q, ws, wait.KindQuestion, ids[ws])
		if err != nil {
			return nil, err
		}
		for _, w := range on {
			waits[w.Target] = append(waits[w.Target], w)
		}
	}
	var out []api.OwedRow
	for _, x := range list {
		r := questionRow(x, waits[x.id])
		if c := x.fixed; c != nil {
			r.Correction, r.Corrected, r.TakenBack = c.ID, c.At, c.TakenBack
			if c.author != reader {
				r.Told = c.At
			}
			if c.TakenBack > 0 && c.backBy != reader {
				r.Told = c.TakenBack
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// questionRow is x's owed row, with the open waits on it.
func questionRow(x openQuestion, waits []wait.Wait) api.OwedRow {
	r := api.OwedRow{Section: api.SectionAnswer, Kind: "question", Ticket: x.ticketKey, Object: x.id, What: mdref.OwnWordsFirst(x.body), By: x.authorHandle,
		OwedBy: x.addressee, Since: x.createdAt, Read: "entry.get"}
	r.Why = x.why
	if x.passedTo != "" {
		r.PassedFrom, r.PassedAt = x.addressee, x.passedAt
	}
	if i := strings.Index(x.ticketKey, "-"); i > 0 {
		r.Workspace = x.ticketKey[:i]
	}
	var blocked []string
	for _, w := range waits {
		if len(r.Waits) < 5 {
			r.Waits = append(r.Waits, w.ID)
		}
		blocked = append(blocked, w.TicketKey)
	}
	switch len(blocked) {
	case 0:
	case 1:
		r.Cost = "blocks " + blocked[0]
	default:
		r.Cost = fmt.Sprintf("blocks %s and %d more", blocked[0], len(blocked)-1)
	}
	return r
}
