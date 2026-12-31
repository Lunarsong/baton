package entry

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Who a question that names no one goes to (ruling 29; BAT-310). One a
// person asks goes to the ticket's assigned people other than the asker,
// and with none, to any person other than the asker. One an agent asks
// goes to
//
//   - the members its text mentions who can answer: a person among them
//     alone, never for being assigned, and an agent that reads it (below);
//   - with none, the workspace's coordinators that read it: each agent the
//     coordinators setting names, or that acts in the role the board asks
//     when it is not sure of an assignee (assign.unsure_to, coordinator
//     when absent);
//   - with none, the ticket's assigned people, else the asking agent's
//     responsible person, else, when that one may no longer write there,
//     any person.
//
// An agent reads it while a session of its there is live. One with none
// has the time pick-up gives a question to an agent (pickup.question_s) to
// come back, when it started a session no more than ticket.RecentSessionMs
// ago; after that it reads only one it was there for since it was asked,
// until it has been gone for awayMs. So none waits long on an agent that is
// gone, and one that comes back has it again.
//
// It moves on by the clock alone, with no event: movesAt says when to look
// again, for an open page and a waiting session (needs.get's look_again_s;
// BAT-313).
//
// Never to its asker. unnamed works it out for every reader: the owed
// lists, needs.get, the board, the digest, the question's event and
// entry.append's reply. Whoever it goes to, anyone but its asker may answer
// it and mark it answered, another session of the agent that asked it too
// (mayAnswerUnnamed).

var (
	guardUnnamedMentioned = guard.Declare("unnamed_mentioned",
		"a question an agent asks that names no one waits on nobody it mentions, but on a coordinator or a person")
	guardUnnamedCoordinator = guard.Declare("unnamed_coordinator",
		"a question an agent asks that names and mentions no one waits on the ticket's assigned person, though a coordinator could answer it")
	guardUnnamedReach = guard.Declare("unnamed_reach",
		"a question that names no one waits pick-up's question time on an agent with no session in seven days, and nobody reads it meanwhile")
	guardUnnamedUnread = guard.Declare("unnamed_unread",
		"a question that names no one waits for days on an agent that has not been there since it was asked, so nobody reads it")
	guardUnnamedAway = guard.Declare("unnamed_away",
		"a question that names no one waits for a week on an agent that was there once since it was asked and is gone")
	guardUnnamedLook = guard.Declare("unnamed_look",
		"nothing says when a question that names no one may move on by time, so an open page and a waiting session do not have it until they are asked for again")
	guardUnnamedOtherRole = guard.Declare("unnamed_other_role",
		"a question that waits on a coordinator is on no list of its while its session acts in another role")
	guardUnnamedPerson = guard.Declare("unnamed_person",
		"a question whose asker's responsible person may no longer write there waits on that person, so nobody has it")
	guardOtherSession = guard.Declare("other_session",
		"a question that names no one stays open when another session of the agent that asked it answers it, so it waits on the coordinators for good")
	guardUnnamedMarked = guard.Declare("unnamed_marked",
		"a question that names no one is marked answered by its asker alone, so whoever it waits on cannot take it off their list")
	guardUnnamedAudience = guard.Declare("unnamed_audience",
		"a question that names no one wakes no coordinator it waits on")
)

// awayMs is how long after its last session an agent that was there since a
// question was asked still has it: a day, so that one asked in the evening
// has not gone to a person when its coordinator is back in the morning.
const awayMs = 24 * 60 * 60 * 1000

// A live session nobody uses is ended api.SessionUnseen after it was last
// there, by a sweep that runs once a minute (sweepMs); one that holds a
// claim is not, and is looked at again after heldMs.
const (
	sweepMs = 60 * 1000
	heldMs  = 5 * 60 * 1000
)

// recipient is a member a question that names no one goes to.
type recipient struct {
	id, handle string
	// role is the role it answers as a coordinator in, "" for one that
	// answers in any.
	role string
	// human says it is a person.
	human bool
}

// goesTo reports whether x, which names no one, goes to member me.
func (x *openQuestion) goesTo(me questionParty) bool {
	if x.why == api.AskedAnyHuman {
		return me.kind == core.KindHuman && me.id != x.author
	}
	return slices.ContainsFunc(x.to, func(r recipient) bool { return r.id == me.id && (r.role == "" || slices.Contains(me.roles, r.role)) })
}

// unnamed sets, on each of list that names no one, whom it goes to and why.
// It reads at most five statements, however many there are: four when an
// agent asked any (toAgents), and one for the assigned people of the rest.
func unnamed(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	list = slices.DeleteFunc(slices.Clone(list), func(x *openQuestion) bool { return x.addressee != "" })
	var asked []*openQuestion
	for _, x := range list {
		if x.authorKind == core.KindAgent {
			asked = append(asked, x)
		}
	}
	if err := toAgents(ctx, q, asked); err != nil {
		return err
	}
	return toAssigned(ctx, q, slices.DeleteFunc(list, func(x *openQuestion) bool { return x.why != "" }))
}

// toPerson reports whether x, which names no one, goes to a person.
func (x *openQuestion) toPerson() bool {
	return x.why == api.AskedAnyHuman || slices.ContainsFunc(x.to, func(r recipient) bool { return r.human })
}

// send sends x to rs, but its asker, for why; nowhere when none are left.
func (x *openQuestion) send(why string, rs ...recipient) {
	for _, r := range rs {
		if r.id != x.author && !slices.Contains(x.to, r) {
			x.to, x.why = append(x.to, r), why
		}
	}
}

// toAgents sends each of list, which agents asked, to those it mentions,
// else to the coordinators of its workspace: of either, each person and
// each agent that reads it.
func toAgents(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	if len(list) == 0 {
		return nil
	}
	if err := readMentioned(ctx, q, list); err != nil {
		return err
	}
	d, err := readDesk(ctx, q, list)
	if err != nil {
		return err
	}
	for _, x := range list {
		for _, r := range x.mentions {
			if !guardUnnamedMentioned.Off() && (r.human || d.reads(r.id, x)) {
				x.send(api.AskedMentioned, r)
			}
		}
		if x.why != "" || guardUnnamedCoordinator.Off() {
			continue
		}
		for _, r := range d.coordinators[x.ws] {
			if d.reads(r.id, x) {
				x.send(api.AskedCoordinator, r)
			}
		}
	}
	for _, x := range list {
		for _, r := range x.to {
			if at := d.until(r.id, x); !r.human && !guardUnnamedLook.Off() && (x.movesAt == 0 || at < x.movesAt) {
				x.movesAt = at
			}
		}
	}
	return nil
}

// readMentioned sets on each of list the members it mentions who can
// write. One that is being asked is not there yet, and has them already.
func readMentioned(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	byID := map[string]*openQuestion{}
	var ids []string
	for _, x := range list {
		byID[x.id], ids = x, append(ids, x.id)
	}
	return store.EachIn(ctx, q, `SELECT n.entry_id, p.id, p.handle, CASE WHEN p.kind = 'human' THEN 1 ELSE 0 END FROM entry e CROSS JOIN entry_mention n
		JOIN actor p ON p.id = n.actor_id JOIN membership m ON m.workspace_id = n.workspace_id AND m.actor_id = n.actor_id
		WHERE n.workspace_id = e.workspace_id AND n.entry_id = e.id AND p.disabled_at IS NULL AND m.access <> 'viewer'
		AND e.id IN (?...) ORDER BY p.handle`, nil, ids, func(rows *sql.Rows) error {
		var id string
		var r recipient
		if err := rows.Scan(&id, &r.id, &r.handle, &r.human); err != nil {
			return err
		}
		byID[id].mentions = append(byID[id].mentions, r)
		return nil
	})
}

// desk is which agents read the questions that name no one, by workspace.
type desk struct {
	now int64
	// back is how long a question waits for an agent to come back.
	back map[int64]int64
	// there is each agent asked after, by workspace.
	there        map[string]map[int64]*presence
	coordinators map[int64][]recipient
}

// presence is an agent's sessions in one workspace that are live or were
// started no more than ticket.RecentSessionMs ago.
type presence struct {
	live bool
	seen int64 // when one was last there
	// expires and spoke are, of its live sessions, the last to reach its
	// limit and when one was last there, and started when any last began.
	expires, spoke, started int64
	// acts are the roles its live sessions act in, acted those of any.
	acts, acted []string
}

// reads reports whether agent id reads question x: a session of its there
// is live, or was there since x was asked and in the last awayMs, or x is
// not older than the time the agent has to come back.
func (d *desk) reads(id string, x *openQuestion) bool {
	p := d.there[id][x.ws]
	if p == nil {
		return false
	}
	was := p.seen >= x.createdAt && (d.now-p.seen < awayMs || guardUnnamedAway.Off())
	return p.live || was || d.now-x.createdAt < d.back[x.ws] || guardUnnamedUnread.Off()
}

// until is when agent id, which reads question x now, stops, unless it is
// there again before: reads, worked out ahead. The end of a live session is
// the soonest it can be.
func (d *desk) until(id string, x *openQuestion) int64 {
	p := d.there[id][x.ws]
	if p == nil {
		return 0
	}
	at := min(x.createdAt+d.back[x.ws], p.started+ticket.RecentSessionMs)
	if p.seen >= x.createdAt {
		at = max(at, p.seen+awayMs)
	}
	if p.live {
		end := p.spoke + api.SessionUnseen.Milliseconds() + sweepMs
		if end <= d.now {
			end = d.now + heldMs
		}
		at = max(at, min(end, p.expires))
	}
	return at
}

// readDesk reads the workspaces of list, which agents asked: its
// coordinators, and the sessions of those and of the agents list mentions.
// The members who may coordinate are found first, so that only their
// sessions are read.
func readDesk(ctx context.Context, q store.Queryer, list []*openQuestion) (*desk, error) {
	now, _ := core.NowOf(ctx)
	d := &desk{now: now, back: map[int64]int64{}, there: map[string]map[int64]*presence{}, coordinators: map[int64][]recipient{}}
	var spaces []any
	var ids []string
	for _, x := range list {
		if !slices.Contains(spaces, any(x.ws)) {
			spaces = append(spaces, x.ws)
		}
		for _, r := range x.mentions {
			if !r.human && !slices.Contains(ids, r.id) {
				ids = append(ids, r.id)
			}
		}
	}
	in := store.Marks(len(spaces))
	cfgs := map[int64]*workflow.Config{}
	err := eachRow(ctx, q, "SELECT id, config FROM workspace WHERE id IN "+in, spaces, func(rows *sql.Rows) error {
		var ws int64
		var raw string
		if err := rows.Scan(&ws, &raw); err != nil {
			return err
		}
		cfgs[ws] = &workflow.Config{}
		if err := json.Unmarshal([]byte(raw), cfgs[ws]); err != nil {
			return fmt.Errorf("workspace %d: config: %w", ws, err)
		}
		s, _ := cfgs[ws].PickupSettings()
		d.back[ws] = s.QuestionS * 1000
		return nil
	})
	if err != nil {
		return nil, err
	}
	// may is each member that coordinates, with the roles it does so in, or
	// with none for one the setting names.
	type coordinator struct {
		recipient
		ws    int64
		roles []string
	}
	var may []coordinator
	err = eachRow(ctx, q, `SELECT m.workspace_id, p.id, p.handle, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id IN `+in+` AND p.kind = 'agent' AND p.disabled_at IS NULL AND m.access <> 'viewer' ORDER BY p.handle`, spaces,
		func(rows *sql.Rows) error {
			var c coordinator
			var labels string
			if err := rows.Scan(&c.ws, &c.id, &c.handle, &labels); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(labels), &c.roles); err != nil {
				return fmt.Errorf("membership role_labels: %w", err)
			}
			if named := cfgs[c.ws].Coordinator(c.handle, ""); named {
				c.roles = nil
			} else if c.roles = slices.DeleteFunc(c.roles, func(role string) bool {
				return !cfgs[c.ws].Coordinator(c.handle, role) && cfgs[c.ws].AssignSettings().UnsureTo != core.AudienceRole+role
			}); len(c.roles) == 0 {
				return nil
			}
			if may = append(may, c); !slices.Contains(ids, c.id) {
				ids = append(ids, c.id)
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	if err := d.readSessions(ctx, q, ids); err != nil {
		return nil, err
	}
	for _, c := range may {
		p := d.there[c.id][c.ws]
		if p == nil {
			continue
		}
		in := func(roles []string) (out []string) {
			for _, role := range c.roles {
				if slices.Contains(roles, role) {
					out = append(out, role)
				}
			}
			return out
		}
		// By its role, it is a coordinator in the sessions that act in it;
		// while none does, in whichever it has.
		acts := in(p.acts)
		for _, role := range acts {
			d.coordinators[c.ws] = append(d.coordinators[c.ws], recipient{id: c.id, handle: c.handle, role: role})
		}
		if acted := in(p.acted); len(acts) == 0 && (len(c.roles) == 0 || len(acted) > 0) {
			r := recipient{id: c.id, handle: c.handle}
			if len(acted) > 0 && guardUnnamedOtherRole.Off() {
				r.role = acted[0]
			}
			d.coordinators[c.ws] = append(d.coordinators[c.ws], r)
		}
	}
	return d, nil
}

// readSessions reads the sessions of the agents ids: those live, and those
// started no more than ticket.RecentSessionMs ago. A session ended before
// then started before then, which session_actor finds without its row.
func (d *desk) readSessions(ctx context.Context, q store.Queryer, ids []string) error {
	since := d.now - ticket.RecentSessionMs
	if guardUnnamedReach.Off() {
		since = 0
	}
	return store.EachIn(ctx, q, `SELECT s.actor_id, s.acting_roles, MAX(CASE WHEN s.ended_at IS NULL AND s.expires_at > ? THEN s.expires_at ELSE 0 END),
		MAX(CASE WHEN s.ended_at IS NULL AND s.expires_at > ? THEN COALESCE(v.last_seen_at, s.started_at) ELSE 0 END),
		MAX(COALESCE(v.last_seen_at, s.started_at)), MAX(s.started_at) FROM session s LEFT JOIN session_seen v ON v.session_id = s.id
		WHERE (s.ended_at IS NULL OR s.ended_at >= ?) AND (s.started_at >= ? OR (s.ended_at IS NULL AND s.expires_at > ?))
		AND s.actor_id IN (?...) GROUP BY s.actor_id, s.acting_roles ORDER BY s.actor_id, s.acting_roles`, []any{d.now, d.now, since, since, d.now}, ids, func(rows *sql.Rows) error {
		var id, text string
		var expires, spoke, seen, started int64
		if err := rows.Scan(&id, &text, &expires, &spoke, &seen, &started); err != nil {
			return err
		}
		var acting map[string]string
		if err := json.Unmarshal([]byte(text), &acting); err != nil {
			return fmt.Errorf("session acting_roles: %w", err)
		}
		if d.there[id] == nil {
			d.there[id] = map[int64]*presence{}
		}
		for key, role := range acting {
			ws, err := strconv.ParseInt(key, 10, 64)
			if err != nil {
				return fmt.Errorf("session acting_roles: %w", err)
			}
			p := d.there[id][ws]
			if p == nil {
				p = &presence{}
				d.there[id][ws] = p
			}
			p.live, p.seen, p.acted = p.live || expires > 0, max(p.seen, seen), append(p.acted, role)
			p.expires, p.spoke, p.started = max(p.expires, expires), max(p.spoke, spoke), max(p.started, started)
			if expires > 0 {
				p.acts = append(p.acts, role)
			}
		}
		return nil
	})
}

// toAssigned sends each of list to its ticket's assigned people, and one
// with none to the asking agent's responsible person, or to any person
// where that one may not write there or a person asked it.
func toAssigned(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	byTicket := map[string][]*openQuestion{}
	var tickets []string
	for _, x := range list {
		if byTicket[x.ticketID] == nil {
			tickets = append(tickets, x.ticketID)
		}
		byTicket[x.ticketID] = append(byTicket[x.ticketID], x)
	}
	err := store.EachIn(ctx, q, `SELECT x.ticket_id, x.actor_id, p.handle
		FROM ticket t CROSS JOIN ticket_assignee x JOIN actor p ON p.id = x.actor_id
		JOIN membership m ON m.workspace_id = x.workspace_id AND m.actor_id = x.actor_id
		WHERE x.workspace_id = t.workspace_id AND x.ticket_id = t.id AND p.kind = 'human' AND p.disabled_at IS NULL AND m.access <> 'viewer'
		AND t.id IN (?...) ORDER BY p.handle`, nil, tickets, func(rows *sql.Rows) error {
		var id string
		r := recipient{human: true}
		if err := rows.Scan(&id, &r.id, &r.handle); err != nil {
			return err
		}
		for _, x := range byTicket[id] {
			x.send(api.AskedAssigned, r)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		switch {
		case x.why != "":
		case x.authorKind == core.KindAgent && x.responsible != "":
			x.why, x.to = api.AskedResponsible, []recipient{{id: x.responsible, handle: x.responsibleHandle, human: true}}
		default:
			x.why = api.AskedAnyHuman
		}
	}
	return nil
}

// ableThere is the SQL condition that person p may write in workspace ws.
func ableThere(ws string) string {
	if guardUnnamedPerson.Off() {
		return "CAST(" + ws + " AS BIGINT) IS NOT NULL"
	}
	return "p.disabled_at IS NULL AND EXISTS (SELECT 1 FROM membership pm WHERE pm.workspace_id = " + ws + " AND pm.actor_id = p.id AND pm.access <> 'viewer')"
}

// asking is the question the command's actor is asking, id on ticket, to no
// one and mentioning the members named, as openIn would read it.
func asking(c *core.Cmd, id, ticket string, mentions []recipient) (*openQuestion, error) {
	x := &openQuestion{ws: c.WS, id: id, ticketID: ticket, author: c.Actor.ID, authorKind: c.Actor.Kind, createdAt: c.Now, mentions: mentions}
	if err := x.responsibleFor(c, "?", c.Actor.ConnectionID); err != nil {
		return nil, err
	}
	return x, unnamed(c.Ctx, c.Q, []*openQuestion{x})
}

// responsibleFor reads who is responsible for the agent that asked x: the
// person its connection, the one conn gives of arg, names, while that
// person may write in the workspace.
func (x *openQuestion) responsibleFor(c *core.Cmd, conn, arg string) error {
	err := c.Q.QueryRowContext(c.Ctx, `SELECT p.id, p.handle FROM connection k JOIN actor p ON p.id = k.responsible_human
		WHERE k.id = `+conn+` AND `+ableThere("?"), arg, c.WS).Scan(&x.responsible, &x.responsibleHandle)
	if store.IsNoRows(err) {
		return nil
	}
	return err
}

// eachRow runs query and scan for each row.
func eachRow(ctx context.Context, q store.Queryer, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// mayAnswerUnnamed says actor a may answer question q, which names no one,
// and so mark it answered: anyone but its asker, whoever it goes to. Of an
// agent the asker is the session that asked: another session of the agent
// works beside it, as another program on the same computer does.
func mayAnswerUnnamed(a *core.Actor, q *entry) bool {
	return a.ID != q.AuthorID || otherSession(q, a.SessionID)
}

// otherSession says session, one of the agent that asked question q, is not
// the one that asked it.
func otherSession(q *entry, session string) bool {
	return q.AuthorKind == core.KindAgent && q.Addressee == "" && session != "" && q.AuthorSession != "" && session != q.AuthorSession &&
		!guardOtherSession.Off()
}

// ToldSession is, in SQL, whether a session of the agent that asked
// question q, which names no one, is told that another of its sessions
// answered it: the one that asked, and once that one has ended or run out
// every other but the one whose entry is the answer. Its arguments are the
// session, the time and the session again.
func ToldSession(q string) string {
	return strings.ReplaceAll(`q.addressee IS NULL AND q.author_session_id <> '' AND (q.author_session_id = ?
		OR NOT EXISTS (SELECT 1 FROM session l WHERE l.id = q.author_session_id AND l.ended_at IS NULL AND l.expires_at > ?)
		AND NOT EXISTS (SELECT 1 FROM entry n WHERE n.workspace_id = q.workspace_id
			AND n.id = REPLACE(REPLACE(q.resolution, '{"entry":"', ''), '"}', '') AND n.author_session_id = ?))`, "q.", q+".")
}

// coordinators are the handles of the coordinators x, which names no one,
// goes to: its event's goes_to.
func (x *openQuestion) coordinators() []string {
	if x.why != api.AskedCoordinator || guardUnnamedAudience.Off() {
		return nil
	}
	var out []string
	for _, r := range x.to {
		if !slices.Contains(out, r.handle) {
			out = append(out, r.handle)
		}
	}
	return out
}

// unnamedAudience is whom the event of question x, asked or open again,
// wakes when it names no one: the coordinators it goes to. Those it
// mentions are its mentions' audience, and a person finds it in Answer.
func unnamedAudience(x *openQuestion) []string {
	if x.why != api.AskedCoordinator || guardUnnamedAudience.Off() {
		return nil
	}
	var out []string
	for _, r := range x.to {
		if p := core.AudienceActor + r.id; !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// wentToMax is how many handles wentTo names.
const wentToMax = 3

// wentTo says to its asker, an agent, whom question x that names no one
// went to, and how to ask a person.
func wentTo(x *openQuestion) string {
	var names []string
	for _, r := range x.to {
		if !slices.Contains(names, r.handle) {
			names = append(names, r.handle)
		}
	}
	who := strings.Join(names[:min(len(names), wentToMax)], ", ")
	if more := len(names) - wentToMax; more > 0 {
		who += fmt.Sprintf(" and %d more", more)
	}
	switch x.why {
	case api.AskedMentioned:
		who += ", whom it mentions"
	case api.AskedCoordinator:
		who += ", as coordinator"
	case api.AskedAssigned:
		who += ", assigned to the ticket"
	case api.AskedResponsible:
		who += ", the person responsible for you"
	default:
		who = "any person here"
	}
	return "It names no one in fields.addressee, so it went to " + who + ". To ask a person, name them there, or any_human."
}
