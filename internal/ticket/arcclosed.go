package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// A project in Building tells its people when there is something to do:
// once its every ticket is closed, it can move to Checking (BAT-283). Its
// line follows steps_without_tickets' (arcsteps.go), whose reads it shares.

var (
	guardTicketsClosed = guard.Declare("check_tickets_closed",
		"nobody is told that every ticket of a project being built is closed, so it stands in Building until someone looks")
	guardTicketsClosedOther = guard.Declare("check_tickets_closed_other",
		"a project being built with steps without tickets, or whose every ticket is closed, tells nobody once its planner's connection is revoked and nobody holds it")
	guardArcLineViewer = guard.Declare("check_arc_line_viewer",
		"a person who may only view the workspace is told to make a project's tickets or to move it, which is refused, and nobody who may is told")
	guardTicketsClosedEdit = guard.Declare("check_tickets_closed_edit",
		"a person below the projects permission's edit level, or without the role it takes, is told to make a finished project's move, which is refused, and not who makes it")
	guardTicketsClosedAgain = guard.Declare("check_tickets_closed_again",
		"a project's tickets_closed line, once acknowledged, stays away though a ticket opened and closed since")
	guardSettledBuilt = guard.Declare("items_settled_built",
		"a project being built whose steps are settled is Not moved: its agent is told to move it to Checking while its tickets are open, which is refused, and twice once they are closed")
	guardHandoffBuilt = guard.Declare("handoff_built",
		"a day after a hand-off, a project whose tickets are being built is Not moved, and its person hears that nobody picked it up")
)

// The parts a person has in an arc's row when its planner can no longer
// act and nobody holds it: it is assigned to them, or they asked for its
// plan.
const (
	ArcAssignee = "assignee"
	ArcAsker    = "asker"
)

// closedTickets is the condition, with its arguments, that arc t has
// tickets and that each is in a done or closed state of its own workflow,
// as the move into Checking needs them (openChildren).
func closedTickets(cfg *workflow.Config) (string, []any) {
	in, args := InStates(cfg, workflow.CategoryDone, workflow.CategoryClosed)
	if in == "" || guardTicketsClosed.Off() {
		return "1 = 0", nil
	}
	const kids = "EXISTS (SELECT 1 FROM ticket k WHERE k.workspace_id = t.workspace_id AND k.parent_id = t.id"
	return "(" + kids + ") AND NOT " + kids + " AND NOT " + strings.ReplaceAll(in, "t.", "k.") + "))", args
}

// notBuilt is the condition, with its arguments, that ticket t is no arc
// being built (BeingBuilt); "" when no ticket is one, or with g off.
func notBuilt(cfg *workflow.Config, g guard.Guard) (string, []any) {
	states := buildingStates(cfg)
	if len(states) == 0 || g.Off() {
		return "", nil
	}
	return "NOT (t.type = ? AND t.state IN (" + placeholders(len(states)) + "))", append([]any{cfg.ArcType()}, states...)
}

// closedMove is the state that an arc in state moves into once its every
// ticket is closed, a review state (Checking in the seed), else a done one;
// "" when its workflow has no such move, or none but a person's and human
// is unset.
func closedMove(sp *space, state string, human bool) string {
	cfg := sp.forType("")
	for _, cat := range []string{workflow.CategoryReview, workflow.CategoryDone} {
		if to := MoveInto(cfg, cfg.ArcType(), state, cat); to != "" {
			return to
		}
		own := cfg.ForType(cfg.ArcType())
		for _, e := range own.Workflow.Transitions {
			if s, ok := own.StateByName(e.To); human && ok && s.Category == cat && slices.Contains(e.From, state) {
				return e.To
			}
		}
	}
	return ""
}

// whoMost is the most bytes that who makes an arc's move and the state's
// name take of its row: over it, who is only "another person", for the row
// cuts the title before its words but, past that, their end, the state.
const whoMost = 63

// closedRow is the arc's tickets_closed row for agent, whose part it
// names; to is the state it moves into, "" for none, and who makes that
// move, "" for the reader. Its time and its id are
// its last ticket's close, so an acknowledged line comes back once another
// has closed. Without words the
// row leaves out the arc's key, as Check's do.
func (a ticketless) closedRow(sp *space, agent, handle, part, to, who string, words bool) api.CheckRow {
	r := api.CheckRow{ID: fmt.Sprintf("a%d.%d.t%012d", sp.ID, a.number, a.closedSeq), At: a.closedAt, Source: api.CheckTicketsClosed, Workspace: sp.Key,
		Of: api.CheckOf{Ticket: a.id, Agent: agent, Situation: api.CheckTicketsClosed}}
	if guardTicketsClosedAgain.Off() {
		r.ID, r.At = fmt.Sprintf("a%d.%d.t", sp.ID, a.number), a.at
	}
	if words {
		r.Ticket = fmt.Sprintf("%s-%d", sp.Key, a.number)
		r.Title, r.Truncated = core.CutText(a.title, 80)
		r.State, r.Actor, r.Code = a.state, handle, part
		r.What, r.Read = "every ticket is closed", "ticket.get"
		if to != "" {
			does, label := "move it to ", sp.forType(sp.Config.ArcType()).StateLabel(to)
			if who != "" && len(who)+len(label) > whoMost {
				who = "another person"
			}
			if who != "" {
				does = who + " moves it to "
			}
			r.What += " · " + does + label
		}
	}
	return r
}

// writer is the condition that membership m may write in its workspace.
func writer(m string) string {
	if guardArcLineViewer.Off() {
		return "1 = 1"
	}
	return m + ".access <> 'viewer'"
}

// personsHere are the workspace's people who can still sign in and act on an
// arc's line: one who left it or is disabled reads none there, and one who
// may only view can do nothing about it.
func personsHere() string {
	return "SELECT p.actor_id FROM membership p JOIN actor h ON h.id = p.actor_id WHERE p.workspace_id = ? AND h.disabled_at IS NULL AND " + writer("p")
}

// arcOthers are those of arcs that person is to be told of though neither
// they nor an agent of theirs planned or holds it, with their part: nobody
// holds the arc and its planner can no longer act, its connection revoked or
// answering to nobody of the workspace who may write, or it has no planner,
// and the arc is assigned to the person, or to nobody but agents and people
// gone and the person asked for its plan (arcAskers in internal/wait).
func arcOthers(ctx context.Context, q store.Queryer, sp *space, arcs []ticketless, person string) ([]ticketless, []string, error) {
	arcs = slices.DeleteFunc(slices.Clone(arcs), func(a ticketless) bool { return a.holder != "" })
	if len(arcs) == 0 || guardTicketsClosedOther.Off() {
		return nil, nil, nil
	}
	args := []any{core.KindHuman, sp.ID, sp.ID, sp.ID}
	for _, a := range arcs {
		args = append(args, a.planner)
	}
	// A planner is there to be told as a person of the workspace, or as an
	// agent with a live connection that answers to one.
	there, err := textPairs(ctx, q, `SELECT a.id, a.id FROM actor a WHERE CASE WHEN a.kind = ?
		THEN a.id IN (`+personsHere()+`)
		ELSE EXISTS (SELECT 1 FROM connection c JOIN membership m ON m.workspace_id = ? AND m.actor_id = a.id WHERE c.agent_id = a.id AND c.revoked_at IS NULL
			AND c.responsible_human IN (`+personsHere()+`)) END
		AND a.id IN (`+placeholders(len(arcs))+")", args)
	if err != nil {
		return nil, nil, err
	}
	arcs = slices.DeleteFunc(arcs, func(a ticketless) bool { return len(there[a.planner]) > 0 })
	if len(arcs) == 0 {
		return nil, nil, nil
	}
	people, moves := []any{sp.ID, core.KindHuman, sp.ID}, []any{core.KindHuman, sp.ID, EventTransitioned}
	for _, a := range arcs {
		people, moves = append(people, a.id), append(moves, a.id)
	}
	in := " IN (" + placeholders(len(arcs)) + ")"
	assigned, err := textPairs(ctx, q, `SELECT ta.ticket_id, ta.actor_id FROM ticket_assignee ta JOIN actor a ON a.id = ta.actor_id
		WHERE ta.workspace_id = ? AND a.kind = ? AND a.id IN (`+personsHere()+`) AND ta.ticket_id`+in, people)
	if err != nil {
		return nil, nil, err
	}
	askers, err := arcsAskers(ctx, q, sp, in, moves)
	if err != nil {
		return nil, nil, err
	}
	var out []ticketless
	var parts []string
	for _, a := range arcs {
		switch who := assigned[a.id]; {
		case who[person]:
			out, parts = append(out, a), append(parts, ArcAssignee)
		case len(who) == 0 && askers[a.id] == person:
			out, parts = append(out, a), append(parts, ArcAsker)
		}
	}
	return out, parts, nil
}

// textPairs reads rows of two texts into a set of the second by the first.
func textPairs(ctx context.Context, q store.Queryer, query string, args []any) (map[string]map[string]bool, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]bool{}
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		if out[a] == nil {
			out[a] = map[string]bool{}
		}
		out[a][b] = true
	}
	return out, rows.Err()
}

// arcsAskers names, by arc, the person who asked for its plan: who last
// moved it out of its workflow's first state into one that closes nothing,
// or, for an agent, the person its connection answered to.
func arcsAskers(ctx context.Context, q store.Queryer, sp *space, in string, args []any) (map[string]string, error) {
	arcs := sp.forType("").ArcWorkflowOf()
	rows, err := q.QueryContext(ctx, `SELECT e.object_id, e.payload, CASE WHEN e.actor_kind = ? THEN e.actor_id ELSE COALESCE(c.responsible_human, '') END
		FROM event e LEFT JOIN connection c ON c.id = e.actor_connection_id
		WHERE e.workspace_id = ? AND e.type || '' = ? AND e.object_id`+in+` ORDER BY +e.seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, payload, person string
		if err := rows.Scan(&id, &payload, &person); err != nil {
			return nil, err
		}
		var p struct{ From, To string }
		if json.Unmarshal([]byte(payload), &p) == nil && p.From == arcs.Initial && categoryOf(sp.forType(sp.Config.ArcType()), p.To) != workflow.CategoryClosed {
			out[id] = person // the last one read
		}
	}
	return out, rows.Err()
}
