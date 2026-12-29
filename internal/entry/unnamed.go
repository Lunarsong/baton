package entry

import (
	"cmp"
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
//     alone, never for being assigned;
//   - with none, the workspace's coordinators that can be reached: each
//     agent the coordinators setting names, or that acts in the role the
//     board asks when it is not sure of an assignee (assign.unsure_to,
//     coordinator when absent), with a session there that is live, or
//     started no more than ticket.RecentSessionMs ago;
//   - with none, the ticket's assigned people, else the asking agent's
//     responsible person.
//
// Never to its asker. unnamed works it out for every reader: the owed
// lists, needs.get, the board, the digest, the question's event and
// entry.append's reply. Whoever it goes to, anyone but its asker may answer
// it and mark it answered (mayAnswerUnnamed).

var (
	guardUnnamedMentioned = guard.Declare("unnamed_mentioned",
		"a question an agent asks that names no one waits on nobody it mentions, but on a coordinator or a person")
	guardUnnamedCoordinator = guard.Declare("unnamed_coordinator",
		"a question an agent asks that names and mentions no one waits on the ticket's assigned person, though a coordinator could answer it")
	guardUnnamedReach = guard.Declare("unnamed_reach",
		"a question that names no one waits on a coordinator that is away, so nobody reads it")
	guardUnnamedMarked = guard.Declare("unnamed_marked",
		"a question that names no one is marked answered by its asker alone, so whoever it waits on cannot take it off their list")
	guardUnnamedAudience = guard.Declare("unnamed_audience",
		"a question that names no one wakes no coordinator it waits on")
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

// unnamed sets, on each of list that names no one and has no one yet, whom
// it goes to and why.
// It reads at most five statements, however many there are: one for the
// members the agents' own mention; two or three for the coordinators of the
// workspaces of those that mention nobody; and one for the assigned people
// of the rest.
func unnamed(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	left := func(x *openQuestion) bool { return x.why != "" }
	list = slices.DeleteFunc(slices.Clone(list), func(x *openQuestion) bool { return x.addressee != "" || left(x) })
	var asked []*openQuestion
	for _, x := range list {
		if x.authorKind == core.KindAgent {
			asked = append(asked, x)
		}
	}
	if err := toMentioned(ctx, q, asked); err != nil {
		return err
	}
	if err := toCoordinators(ctx, q, slices.DeleteFunc(asked, left)); err != nil {
		return err
	}
	return toAssigned(ctx, q, slices.DeleteFunc(list, left))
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

// toMentioned sends each of list to the members it mentions who can write.
func toMentioned(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	if len(list) == 0 || guardUnnamedMentioned.Off() {
		return nil
	}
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
		byID[id].send(api.AskedMentioned, r)
		return nil
	})
}

// toCoordinators sends each of list to its workspace's coordinators.
func toCoordinators(ctx context.Context, q store.Queryer, list []*openQuestion) error {
	if len(list) == 0 || guardUnnamedCoordinator.Off() {
		return nil
	}
	var spaces []int64
	for _, x := range list {
		if !slices.Contains(spaces, x.ws) {
			spaces = append(spaces, x.ws)
		}
	}
	there, err := coordinators(ctx, q, spaces)
	if err != nil {
		return err
	}
	for _, x := range list {
		x.send(api.AskedCoordinator, there[x.ws]...)
	}
	return nil
}

// coordinators are the coordinators of each of the workspaces that can be
// reached, by handle. The members who may coordinate are found first, so
// that only their sessions are read.
func coordinators(ctx context.Context, q store.Queryer, spaces []int64) (map[int64][]recipient, error) {
	args := make([]any, len(spaces))
	for i, ws := range spaces {
		args[i] = ws
	}
	in := store.Marks(len(spaces))
	cfgs := map[int64]*workflow.Config{}
	err := eachRow(ctx, q, "SELECT id, config FROM workspace WHERE id IN "+in, args, func(rows *sql.Rows) error {
		var ws int64
		var raw string
		if err := rows.Scan(&ws, &raw); err != nil {
			return err
		}
		cfgs[ws] = &workflow.Config{}
		if err := json.Unmarshal([]byte(raw), cfgs[ws]); err != nil {
			return fmt.Errorf("workspace %d: config: %w", ws, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// may is each member that coordinates, by workspace, once for each role
	// it does so in, or once with no role for one the setting names.
	may := map[string]map[int64][]recipient{}
	var ids []string
	err = eachRow(ctx, q, `SELECT m.workspace_id, p.id, p.handle, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id IN `+in+` AND p.kind = 'agent' AND p.disabled_at IS NULL AND m.access <> 'viewer' ORDER BY p.handle`, args,
		func(rows *sql.Rows) error {
			var ws int64
			var r recipient
			var labels string
			if err := rows.Scan(&ws, &r.id, &r.handle, &labels); err != nil {
				return err
			}
			var held []string
			if err := json.Unmarshal([]byte(labels), &held); err != nil {
				return fmt.Errorf("membership role_labels: %w", err)
			}
			var as []recipient
			if cfgs[ws].Coordinator(r.handle, "") {
				as = append(as, r)
			} else {
				for _, role := range held {
					if cfgs[ws].Coordinator(r.handle, role) || cfgs[ws].AssignSettings().UnsureTo == core.AudienceRole+role {
						as = append(as, recipient{id: r.id, handle: r.handle, role: role})
					}
				}
			}
			if len(as) == 0 {
				return nil
			}
			if may[r.id] == nil {
				may[r.id], ids = map[int64][]recipient{}, append(ids, r.id)
			}
			may[r.id][ws] = as
			return nil
		})
	if err != nil {
		return nil, err
	}
	now, _ := core.NowOf(ctx)
	since := now - ticket.RecentSessionMs
	if guardUnnamedReach.Off() {
		since = 0
	}
	out := map[int64][]recipient{}
	err = store.EachIn(ctx, q, `SELECT DISTINCT s.actor_id, s.acting_roles FROM session s
		WHERE (s.started_at >= ? OR (s.ended_at IS NULL AND s.expires_at > ?)) AND s.actor_id IN (?...)`, []any{since, now}, ids, func(rows *sql.Rows) error {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return err
		}
		var acting map[string]string
		if err := json.Unmarshal([]byte(text), &acting); err != nil {
			return fmt.Errorf("session acting_roles: %w", err)
		}
		for ws, as := range may[id] {
			role, in := acting[strconv.FormatInt(ws, 10)]
			for _, r := range as {
				if in && (r.role == "" || r.role == role) && !slices.Contains(out[ws], r) {
					out[ws] = append(out[ws], r)
				}
			}
		}
		return nil
	})
	for _, rs := range out {
		slices.SortFunc(rs, func(a, b recipient) int { return cmp.Or(cmp.Compare(a.handle, b.handle), cmp.Compare(a.role, b.role)) })
	}
	return out, err
}

// toAssigned sends each of list to its ticket's assigned people, and one
// with none to the asking agent's responsible person, or to any person
// where a person asked it.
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

// mayAnswerUnnamed says actor a may answer a question by author that names
// no one, and so mark it answered: anyone but its asker, whoever it goes to.
func mayAnswerUnnamed(a *core.Actor, author string) bool { return a.ID != author }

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
