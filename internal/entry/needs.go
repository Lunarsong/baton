package entry

import (
	"context"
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
	id, ticketID, ticketKey, body, addressee string
	author, authorKind, authorHandle         string
	responsible                              string // the asking agent's connection's responsible human, by id
	passedTo                                 string // the person a question to an agent was sent on to, by id (R481)
	passedAt                                 int64
	createdAt, createdSeq                    int64
	assignees                                []questionMember
}

// questionMember is one of a ticket's assignees, as who answers reads it.
type questionMember struct {
	id, kind, access string
	disabled         bool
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
// on itself. One with no
// addressee goes to the ticket's person assignees other than the asker,
// and with none, to the asking agent's responsible human, or, when a person
// asked, to any human other than the asker (ruling 29).
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	var out []api.OwedRow
	for _, ws := range p.Workspaces {
		list, err := openQuestions(ctx, q, ws, nil)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			continue
		}
		var me questionParty
		if p.Kind == "actor" {
			if me, err = partyIn(ctx, q, ws, p); err != nil {
				return nil, err
			}
		}
		for _, x := range list {
			if dir == api.OwedDirTo {
				if p.Kind != "actor" || x.author != p.Actor {
					continue
				}
			} else if !answers(x, p, me) {
				continue
			}
			r, err := questionRow(ctx, q, ws, x)
			if err != nil {
				return nil, err
			}
			if dir != api.OwedDirTo && p.Kind == "actor" {
				if r.Latest, err = latestSince(ctx, q, ws, x, p.Actor, &r); err != nil {
					return nil, err
				}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// Answering lists, by entry id, the open questions party p answers, as
// Owed's dir by finds them, without their rows: the questions needs.get's
// Answer lists, which its FYI leaves out of the replies (BAT-212).
func Answering(ctx context.Context, q store.Queryer, p api.Party) (map[string]bool, error) {
	ids := map[string]bool{}
	for _, ws := range p.Workspaces {
		list, err := openQuestions(ctx, q, ws, nil)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			continue
		}
		var me questionParty
		if p.Kind == "actor" {
			if me, err = partyIn(ctx, q, ws, p); err != nil {
				return nil, err
			}
		}
		for _, x := range list {
			if answers(x, p, me) {
				ids[x.id] = true
			}
		}
	}
	return ids, nil
}

// Waiting is an open question that waits on an actor, as its digest names
// it.
type Waiting struct {
	ID, Ticket string
	By         string // the asker's handle
	Addressee  string
	Body       string
	At         int64
	ForPeople  bool // asked of any_human, which it answers for people
}

// WaitingOn lists, oldest first, workspace ws's open questions that wait on
// actor a: those Owed's dir by gives it, and for an agent those
// CoordinatorOwed does (ForPeople), under cfg, ws's config in force. It
// reads three statements however many questions are open: no question's
// waits and no newest entry, which Owed's rows show and the digest does not.
func WaitingOn(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, cfg *workflow.Config) ([]Waiting, error) {
	list, err := openQuestions(ctx, q, ws, nil)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Acting: ActingRoles(a)}
	me, err := partyIn(ctx, q, ws, p)
	if err != nil {
		return nil, err
	}
	coordinates := false
	if a.Kind == core.KindAgent && me.member && !me.disabled {
		// A digest's actor is read from its session, which does not say
		// where the agent holds Admin; its membership does.
		as := *a
		as.Admin = map[int64]bool{ws: me.access == "admin"}
		coordinates = answersForPeople(&as, ws, cfg)
	}
	var out []Waiting
	for _, x := range list {
		mine := answers(x, p, me)
		if !mine && !(coordinates && forPeople(x, a)) {
			continue
		}
		out = append(out, Waiting{ID: x.id, Ticket: x.ticketKey, By: x.authorHandle, Addressee: x.addressee, Body: x.body,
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
		var people []string
		for _, a := range x.assignees {
			if a.kind == core.KindHuman && !a.disabled && a.access != "viewer" && a.id != x.author {
				people = append(people, a.id)
			}
		}
		switch {
		case len(people) > 0:
			for _, id := range people {
				if id == me.id {
					return true
				}
			}
			return false
		case x.authorKind == core.KindAgent && x.responsible != "":
			return me.id == x.responsible
		}
		return human && me.id != x.author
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

// partyIn reads actor p's membership of workspace ws, with the roles it
// answers for there: those it holds, or of them the one its session acts in.
func partyIn(ctx context.Context, q store.Queryer, ws int64, p api.Party) (questionParty, error) {
	me := questionParty{id: p.Actor, handle: p.Handle, kind: core.KindAgent}
	if p.Human {
		me.kind = core.KindHuman
	}
	var labels string
	err := q.QueryRowContext(ctx, `SELECT m.access, m.role_labels, CASE WHEN a.disabled_at IS NULL THEN 0 ELSE 1 END
		FROM membership m JOIN actor a ON a.id = m.actor_id WHERE m.workspace_id = ? AND m.actor_id = ?`, ws, p.Actor).
		Scan(&me.access, &labels, &me.disabled)
	if store.IsNoRows(err) {
		return me, nil
	}
	if err != nil {
		return me, err
	}
	me.member = true
	if labels != "" {
		if err := json.Unmarshal([]byte(labels), &me.roles); err != nil {
			return me, fmt.Errorf("membership role_labels: %w", err)
		}
	}
	if p.Acting != nil {
		me.roles = slices.DeleteFunc(me.roles, func(r string) bool { return r != p.Acting[ws] })
	}
	return me, nil
}

// AnswersOf lists, by entry id, which of the open questions named viewer a
// answers, by the rule Owed lists them by.
func AnswersOf(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, entries []string) (map[string]bool, error) {
	list, err := openQuestions(ctx, q, ws, entries)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Acting: ActingRoles(a)}
	me, err := partyIn(ctx, q, ws, p)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, x := range list {
		if answers(x, p, me) {
			ids[x.id] = true
		}
	}
	return ids, nil
}

// openQuestions lists a workspace's open questions, or of those the ones
// named by id when any are, oldest first, each with its ticket's key and
// assignees and its asker.
func openQuestions(ctx context.Context, q store.Queryer, ws int64, only []string) ([]openQuestion, error) {
	which, args := "", []any{ws, api.EntryQuestion, api.EntryOpen}
	if len(only) > 0 {
		which = " AND e.id IN (" + placeholders(len(only)) + ")"
		for _, id := range only {
			args = append(args, id)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT e.id, e.ticket_id, w.key, t.number, e.body, COALESCE(e.addressee, ''), e.author_id, e.author_kind,
		COALESCE(a.handle, ''), COALESCE(c.responsible_human, ''), e.created_at, e.created_seq, COALESCE(pk.person_id, ''),
		COALESCE(pk.passed_at, 0)
		FROM entry e JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
		JOIN workspace w ON w.id = e.workspace_id
		LEFT JOIN actor a ON a.id = e.author_id
		LEFT JOIN connection c ON c.id = e.author_connection_id
		LEFT JOIN pickup pk ON pk.workspace_id = e.workspace_id AND pk.item_kind = 'question' AND pk.object_id = e.id AND pk.state = 'passed'
		WHERE e.workspace_id = ? AND e.type = ? AND e.state = ?`+which+` ORDER BY e.created_seq`, args...)
	if err != nil {
		return nil, err
	}
	var out []openQuestion
	byTicket := map[string][]int{}
	for rows.Next() {
		var x openQuestion
		var key string
		var n int64
		if err := rows.Scan(&x.id, &x.ticketID, &key, &n, &x.body, &x.addressee, &x.author, &x.authorKind, &x.authorHandle,
			&x.responsible, &x.createdAt, &x.createdSeq, &x.passedTo, &x.passedAt); err != nil {
			rows.Close()
			return nil, err
		}
		x.ticketKey = fmt.Sprintf("%s-%d", key, n)
		byTicket[x.ticketID] = append(byTicket[x.ticketID], len(out))
		out = append(out, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(out) == 0 {
		return out, err
	}
	which, args = "", []any{ws}
	if len(only) > 0 {
		which = " AND x.ticket_id IN (" + placeholders(len(byTicket)) + ")"
		for id := range byTicket {
			args = append(args, id)
		}
	}
	as, err := q.QueryContext(ctx, `SELECT x.ticket_id, x.actor_id, p.kind, COALESCE(m.access, 'viewer'),
		CASE WHEN p.disabled_at IS NULL THEN 0 ELSE 1 END
		FROM ticket_assignee x JOIN actor p ON p.id = x.actor_id
		LEFT JOIN membership m ON m.workspace_id = x.workspace_id AND m.actor_id = x.actor_id
		WHERE x.workspace_id = ?`+which, args...)
	if err != nil {
		return nil, err
	}
	defer as.Close()
	for as.Next() {
		var ticket string
		var a questionMember
		if err := as.Scan(&ticket, &a.id, &a.kind, &a.access, &a.disabled); err != nil {
			return nil, err
		}
		for _, i := range byTicket[ticket] {
			out[i].assignees = append(out[i].assignees, a)
		}
	}
	return out, as.Err()
}

// askedQuestion is one of an actor's questions to others, open or
// answered, with what its You asked row shows.
type askedQuestion struct {
	openQuestion
	state, resolution, closedBy string
	closedAt                    int64
	labelled                    bool
}

// Asked lists the questions actor p asked here (You asked, D66 B; R241):
// each open one, and each answered by someone else since since, with its
// answer, unless the asker wrote on its ticket after the answer, which
// acts on it as a reply. A row's State is open or answered. An open
// row's answer is its newest reply by someone else (replyOf, R306),
// which its asker may mark as the answer. Whether the asker accepted an
// answer, or set a reply aside, is its question read marker, which
// internal/needs reads against the row's answer.at.
func Asked(ctx context.Context, q store.Queryer, p api.Party, since int64) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if p.Kind != "actor" {
		return out, nil
	}
	for _, ws := range p.Workspaces {
		list, err := askedIn(ctx, q, ws, p.Actor, since)
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			r, err := questionRow(ctx, q, ws, x.openQuestion)
			if err != nil {
				return nil, err
			}
			r.State, r.QuestionTicket = x.state, x.labelled
			if x.state == api.EntryAnswered {
				replied, err := repliedSince(ctx, q, ws, x)
				if err != nil {
					return nil, err
				}
				if replied && !guardAskedReply.Off() {
					continue
				}
				if r.Answer, err = answerOf(ctx, q, ws, x, &r); err != nil {
					return nil, err
				}
			} else if !guardAskedOpenReply.Off() {
				if r.Answer, err = replyOf(ctx, q, ws, x, &r); err != nil {
					return nil, err
				}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// askedIn reads actor's questions in workspace ws, oldest first: the open
// ones, and those someone else answered since since.
func askedIn(ctx context.Context, q store.Queryer, ws int64, actor string, since int64) ([]askedQuestion, error) {
	// + keeps SQLite on entry_type_state, the questions, where a plain
	// workspace_id has it read the workspace's every entry.
	rows, err := q.QueryContext(ctx, `SELECT e.id, e.ticket_id, w.key, t.number, e.body, COALESCE(e.addressee, ''), COALESCE(a.handle, ''),
		e.created_at, e.created_seq, e.state, COALESCE(e.resolution, ''), COALESCE(e.closed_at, 0),
		COALESCE((SELECT h.handle FROM actor h WHERE h.id = e.closed_by), ''),
		CASE WHEN EXISTS (SELECT 1 FROM ticket_label l WHERE l.workspace_id = e.workspace_id AND l.ticket_id = e.ticket_id AND l.label = ?)
		THEN 1 ELSE 0 END
		FROM entry e JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
		JOIN workspace w ON w.id = e.workspace_id
		LEFT JOIN actor a ON a.id = e.author_id
		WHERE +e.workspace_id = ? AND e.type = ? AND e.author_id = ?
		AND (e.state = ? OR e.state = ? AND e.closed_at >= ? AND e.closed_by <> e.author_id)
		ORDER BY e.created_seq`, api.LabelQuestion, ws, api.EntryQuestion, actor, api.EntryOpen, api.EntryAnswered, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []askedQuestion
	for rows.Next() {
		var x askedQuestion
		var key string
		var n int64
		if err := rows.Scan(&x.id, &x.ticketID, &key, &n, &x.body, &x.addressee, &x.authorHandle, &x.createdAt, &x.createdSeq,
			&x.state, &x.resolution, &x.closedAt, &x.closedBy, &x.labelled); err != nil {
			return nil, err
		}
		x.author, x.ticketKey = actor, fmt.Sprintf("%s-%d", key, n)
		out = append(out, x)
	}
	return out, rows.Err()
}

// repliedSince reports whether the asker wrote on x's ticket after x was
// answered (R241's Reply).
func repliedSince(ctx context.Context, q store.Queryer, ws int64, x askedQuestion) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM entry WHERE workspace_id = ? AND ticket_id = ? AND author_id = ? AND created_at > ?
		AND state <> ? LIMIT 1`, ws, x.ticketID, x.author, x.closedAt, api.EntryWithdrawn).Scan(&one)
	if store.IsNoRows(err) {
		return false, nil
	}
	return err == nil, err
}

// answerOf is the answer that closed x: who closed it and when, with the
// id, the time written and the words of the entry its resolution names,
// none when it names none or that entry is gone.
func answerOf(ctx context.Context, q store.Queryer, ws int64, x askedQuestion, r *api.OwedRow) (*api.OwedAnswer, error) {
	a := &api.OwedAnswer{By: x.closedBy, At: x.closedAt}
	var res struct {
		Entry string `json:"entry"`
	}
	if json.Unmarshal([]byte(x.resolution), &res) != nil || res.Entry == "" {
		return a, nil
	}
	var body string
	var written int64
	err := q.QueryRowContext(ctx, `SELECT body, created_at FROM entry WHERE workspace_id = ? AND id = ?`, ws, res.Entry).Scan(&body, &written)
	if store.IsNoRows(err) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	a.Entry, a.Written = res.Entry, written
	var cut bool
	if a.Text, cut = core.CutText(body, api.AskedAnswerMax); cut {
		r.Truncated = true
	}
	return a, nil
}

// replyKinds are the entry types that answer a question (R306): another
// question, a decision, a correction, a review or a system's entry does
// not.
var replyKinds = []any{api.EntryNote, api.EntryAnswer, api.EntryStatus, api.EntryEvidence, api.EntryFinding, api.EntryHandoff}

// replyOf is an open question's reply for You asked (R306): the newest
// entry that answers on x's ticket since x (replyKinds, not the system's),
// not withdrawn, when it is by anyone but the asker, as marking x answered
// may name it (setRules); none when the asker wrote last, which acts on
// the reply as theirs. An answer to another question is passed over. Its
// at and written are when it was written: the time a question read
// marker sets it aside at (Reopen).
func replyOf(ctx context.Context, q store.Queryer, ws int64, x askedQuestion, r *api.OwedRow) (*api.OwedAnswer, error) {
	var a api.OwedAnswer
	var author, body string
	args := append([]any{ws, x.ticketID, x.createdSeq, api.EntryWithdrawn, core.KindSystem}, replyKinds...)
	args = append(args, api.EntryAnswer, x.id)
	err := q.QueryRowContext(ctx, `SELECT e.id, COALESCE(e.author_id, ''), COALESCE(h.handle, ''), e.created_at, e.body FROM entry e
		LEFT JOIN actor h ON h.id = e.author_id
		WHERE e.workspace_id = ? AND e.ticket_id = ? AND e.created_seq > ? AND e.state <> ? AND e.author_kind <> ?
		AND e.type IN (?, ?, ?, ?, ?, ?) AND (e.type <> ? OR e.target_entry_id IS NULL OR e.target_entry_id = ?)
		ORDER BY e.created_seq DESC LIMIT 1`,
		args...).Scan(&a.Entry, &author, &a.By, &a.At, &body)
	if store.IsNoRows(err) || err == nil && author == x.author {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.Written = a.At
	var cut bool
	if a.Text, cut = core.CutText(body, api.AskedAnswerMax); cut {
		r.Truncated = true
	}
	return &a, nil
}

// latestLen is how much of the newest entry's words a question row keeps
// before it is fitted.
const latestLen = 80

// latestSince is the newest entry actor wrote on x's ticket since x, as
// marking x answered may name it (setRules): newer than the question, not
// the asker's, not withdrawn; nil when there is none (replies-needs.html
// B: "Your status, 14:20: Done.").
func latestSince(ctx context.Context, q store.Queryer, ws int64, x openQuestion, actor string, r *api.OwedRow) (*api.OwedLatest, error) {
	if actor == "" || actor == x.author {
		return nil, nil
	}
	var l api.OwedLatest
	var body string
	err := q.QueryRowContext(ctx, `SELECT id, type, created_at, body FROM entry WHERE workspace_id = ? AND ticket_id = ? AND author_id = ?
		AND created_seq > ? AND state <> ? ORDER BY created_seq DESC LIMIT 1`, ws, x.ticketID, actor, x.createdSeq, api.EntryWithdrawn).
		Scan(&l.Entry, &l.Type, &l.At, &body)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cut bool
	l.Text, cut = core.CutText(body, latestLen)
	if cut {
		r.Truncated = true
	}
	return &l, nil
}

// questionRow is a question's owed row: its ticket, its words with its own
// first (R288), so the row's cut keeps the asker's words, who asked and
// when, whom it asks, and the question waits it stands for.
func questionRow(ctx context.Context, q store.Queryer, ws int64, x openQuestion) (api.OwedRow, error) {
	r := api.OwedRow{Section: api.SectionAnswer, Kind: "question", Ticket: x.ticketKey, Object: x.id, What: mdref.OwnWordsFirst(x.body), By: x.authorHandle,
		OwedBy: x.addressee, Since: x.createdAt, Read: "entry.get"}
	if x.passedTo != "" {
		r.PassedFrom, r.PassedAt = x.addressee, x.passedAt
	}
	if i := strings.Index(x.ticketKey, "-"); i > 0 {
		r.Workspace = x.ticketKey[:i]
	}
	waits, err := wait.OpenOn(ctx, q, ws, wait.KindQuestion, x.id)
	if err != nil {
		return r, err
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
	return r, nil
}
