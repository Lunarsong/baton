package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Ready is one ticket ready for an actor (slice 2d plan, ruling 5): its id,
// why it is ready in digest.html's words (R75), and whether it is work in
// hand, in an active state. Held marks a ticket a's session holds. Order
// is its place's order in the workspace's focus, lower first, from 0 and
// below ReadyOrders, which the focus's ready filter sets (arcs plan,
// section 2's ticket.list row): 0 for every ticket before a focus is set.
// Review marks a ticket in review that waits on the actor (ReviewsMine).
type Ready struct {
	ID     string
	Why    string
	Active bool
	Held   bool
	Review bool
	Order  int
}

// ReadyOrders bounds Ready.Order: ticket.list ranks the work in hand, then
// the reviews, then the new work, each in focus order, as one number, the
// group times ReadyOrders plus the order (readyRank).
const ReadyOrders = 1 << 16

// readyRank is r's rank in ticket.list ready_for=me, lower first: the
// work in hand, then the reviews that wait on the caller, then the new
// work, each in focus order.
func readyRank(r Ready) int {
	switch {
	case r.Active:
		return r.Order
	case r.Review:
		return ReadyOrders + r.Order
	}
	return 2*ReadyOrders + r.Order
}

// rankCase is the SQL of ranks, a ready list's rank by ticket id, and its
// arguments: a CASE naming each rank's tickets but the highest's, which
// is its ELSE, so each id is bound at most once; the number alone when
// every ticket has one rank. The ranks are the server's own numbers,
// written into the SQL as they are.
func rankCase(ranks map[string]int) (string, []any) {
	by := map[int][]any{}
	for id, k := range ranks {
		by[k] = append(by[k], id)
	}
	keys := slices.Sorted(maps.Keys(by))
	last := strconv.Itoa(keys[len(keys)-1])
	if len(keys) == 1 {
		return last, nil
	}
	var b strings.Builder
	var args []any
	b.WriteString("(CASE")
	for _, k := range keys[:len(keys)-1] {
		b.WriteString(" WHEN t.id IN (" + placeholders(len(by[k])) + ") THEN " + strconv.Itoa(k))
		args = append(args, by[k]...)
	}
	b.WriteString(" ELSE " + last + " END)")
	return b.String(), args
}

// ReadyFilter is the focus's rule on a ready list (arcs plan, section 2's
// ticket.list row; R222; B1-G18): of list, ReadyMine's tickets for a in
// its order, the ones the focus offers a, in that order.
type ReadyFilter func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, list []Ready) ([]Ready, error)

var readyFilter atomic.Pointer[ReadyFilter]

// UseReadyFilter registers the focus's ready filter; internal/app wires
// it and refuses to start without it (arc_hook), and a ready list is
// refused rather than read without it (errNoReadyFilter). A nil filter
// removes it.
func UseReadyFilter(f ReadyFilter) {
	if f == nil {
		readyFilter.Store(nil)
		return
	}
	readyFilter.Store(&f)
}

// ArcReadyFilter returns the registered ready filter, or nil when there is
// none.
func ArcReadyFilter() ReadyFilter {
	f := readyFilter.Load()
	if f == nil {
		return nil
	}
	return *f
}

// errNoReadyFilter answers a ready list read when no ready filter is
// registered: it is refused, never offered with the work the focus holds
// (ruling R33).
var errNoReadyFilter = errors.New("ticket: no focus ready filter is registered, so a ready list cannot leave out the work the focus holds")

// whyHandoffRole is the longest why's fixed text; a list row cuts the role
// after it as C1 cuts a name (WhyBytes).
const whyHandoffRole = "active, no open wait, last hand-off's role "

// WhyPlaceBytes is the most the place a ready row's why names after its
// text takes (arcs plan, section 2's ticket.list row; R206's CMA-G4):
// "; Next #50, " (a focus holds at most 50 arcs, CMA-G5) and an arc's key
// at its pattern's 29 characters, a ten-character workspace key, "-" and
// 18 digits.
const WhyPlaceBytes = len("; Next #50, ") + 29

// WhyBytes is the most a list row's why takes once the row must be cut:
// the longest fixed text, in Latin, a role cut to NameBytes where the
// why is written (whyRole), and the place.
const WhyBytes = len(whyHandoffRole) + NameBytes + WhyPlaceBytes

var (
	guardReadyFor = guard.Declare("ready_for",
		"ticket.list ready_for=me lists every ready and active ticket, whoever it is for")
	guardReadyUnheld = guard.Declare("ready_unheld",
		"ticket.list ready_for=me lists a ticket another session holds as any other")
	guardReadyGroups = guard.Declare("ready_groups",
		"ticket.list ready_for=me puts the tickets the caller's session holds in no group of their own")
	guardListsLeaveDocs = guard.Declare("lists_leave_docs",
		"board.get and ticket.list ready_for=me list a ticket of the design type, a document")
)

// ReadyMine lists the tickets of ws ready for a in slice 3 plan ruling
// 20's three groups, so an agent finishes what it has before it takes new
// work (R170, R179), each in key order:
//   - the tickets a's session holds a live claim on;
//   - a ticket in an active state that nobody holds, with no open wait,
//     that a is assigned (ruling 7: an unheld ticket keeps its assignees),
//     whose newest current hand-off was written in a role a acts with, or
//     whose last claim was parked in such a role, its wait now closed;
//   - a ticket in a ready state that nobody holds, with no open wait, that
//     a is assigned, or that has no assignee and a move into an active
//     state that a's role may make.
//
// A ticket another session holds is never ready for a, and one with an
// open wait is in no group: no agent can start work that waits on an
// event, a person or a decision (R180, B1R-G2). ticket.list ready_for=me
// lists them, and the digest's ready part reads them, in this order,
// through the focus's ready filter (UseReadyFilter).
func ReadyMine(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor) ([]Ready, error) {
	if a == nil || a.IsSystem() {
		return nil, nil
	}
	filter := ArcReadyFilter()
	if filter == nil {
		return nil, errNoReadyFilter
	}
	list, err := readyAll(ctx, q, ws, cfg, a)
	if err != nil || len(list) == 0 {
		return list, err
	}
	return filter(ctx, q, ws, cfg, a, list)
}

// guardReadyReview is R353's rule that the readers agents read hold the
// reviews that wait on them.
var guardReadyReview = guard.Declare("ready_review",
	"the digest and ticket.list ready_for=me read no Review row: a review that falls to an agent shows only on the web's Dashboard")

// What a review's row says to do (R353): an agent reviews its own work
// through a second session (R305), anyone else with review.submit.
const (
	whyReviewOwn   = "review it through a second session"
	whyReviewOther = "review it with review.submit"
)

// ReviewsMine lists the tickets of ws in review that wait on a at now, as
// needs.get's Review lists them (Review), each saying what to do, so the
// readers agents read agree with needs.get (R353): the digest reads them
// here once a workspace, for its owed and ready parts, and ReadyForMe. It
// reads no row's cost.
func ReviewsMine(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, now int64) ([]Ready, error) {
	if a == nil || a.ID == "" || a.IsSystem() || guardReadyReview.Off() {
		return nil, nil
	}
	_, of, err := reviewSpace(ctx, q, a, ws, now, false)
	if err != nil {
		return nil, err
	}
	out := make([]Ready, 0, len(of))
	for _, r := range of {
		why := whyReviewOther
		if r.own {
			why = whyReviewOwn
		}
		out = append(out, Ready{ID: r.id, Why: why, Review: true})
	}
	return out, nil
}

// ReadyForMe is ticket.list ready_for=me: ReadyMine's tickets with the
// reviews that wait on a (ReviewsMine), as WithReviews places them. A
// review is never a ticket to claim: a claim's fix offers ReadyMine's
// tickets alone.
func ReadyForMe(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor) ([]Ready, error) {
	// Nothing in an archived workspace is ready for anyone (R364).
	if hidden, err := core.HidesArchived(ctx, q, ws); err != nil || hidden {
		return nil, err
	}
	list, err := ReadyMine(ctx, q, ws, cfg, a)
	if err != nil || a == nil {
		return list, err
	}
	now, ok := core.NowOf(ctx)
	if !ok {
		return nil, fmt.Errorf("ready_for=me judges reviews at the engine's time, and its context carries no clock")
	}
	reviews, err := ReviewsMine(ctx, q, ws, a, now)
	if err != nil {
		return list, err
	}
	return WithReviews(list, reviews), nil
}

// WithReviews places reviews, ReviewsMine's, in list, ReadyMine's for the
// same actor: after the work in hand and before the new work, so an agent
// finds a review where it looks for work (R353). A ticket list holds is
// listed once, as list holds it. The digest's ready part places the
// reviews its owed part read, so it reads them once a workspace.
func WithReviews(list, reviews []Ready) []Ready {
	if len(reviews) == 0 {
		return list
	}
	listed := make(map[string]bool, len(list))
	for _, r := range list {
		listed[r.ID] = true
	}
	at := slices.IndexFunc(list, func(r Ready) bool { return !r.Active })
	if at < 0 {
		at = len(list)
	}
	out := append(make([]Ready, 0, len(list)+len(reviews)), list[:at]...)
	for _, r := range reviews {
		if !listed[r.ID] {
			out = append(out, r)
		}
	}
	return append(out, list[at:]...)
}

// readyAll is ReadyMine's list before the focus's ready filter.
func readyAll(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor) ([]Ready, error) {
	roles, err := heldRoles(ctx, q, a, ws)
	if err != nil {
		return nil, err
	}
	off := guardReadyFor.Off()
	mine, held, err := heldTickets(ctx, q, ws, a)
	if err != nil {
		return nil, err
	}
	if guardReadyGroups.Off() {
		for _, r := range mine {
			delete(held, r.ID)
		}
		mine = nil
	}
	skipHeld := !off && !guardReadyUnheld.Off()
	// A document is never ready for anyone (R316 A): it is never claimed,
	// even in a state whose name the ticket workflow shares.
	docs, docArgs := "", []any{}
	if !guardListsLeaveDocs.Off() {
		docs, docArgs = " AND t.type <> ?", []any{cfg.DesignType()}
	}
	var ready, active []Ready
	if cond, more := InStates(cfg, workflow.CategoryReady); cond != "" {
		rows, err := q.QueryContext(ctx, `SELECT t.id, t.type, t.state,
			(SELECT COUNT(*) FROM ticket_assignee x WHERE x.workspace_id = t.workspace_id AND x.ticket_id = t.id),
			(SELECT COUNT(*) FROM ticket_assignee x WHERE x.workspace_id = t.workspace_id AND x.ticket_id = t.id AND x.actor_id = ?),
			(SELECT COUNT(*) FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
			FROM ticket t WHERE t.workspace_id = ? AND `+cond+docs+` ORDER BY t.number`, append(append([]any{a.ID, ws}, more...), docArgs...)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, typ, state string
			var assignees, assigned, waits int64
			if err := rows.Scan(&id, &typ, &state, &assignees, &assigned, &waits); err != nil {
				rows.Close()
				return nil, err
			}
			switch role, takes := takerRole(cfg.ForType(typ), state, a, roles); {
			case held[id] && skipHeld:
			case waits == 0 && assigned > 0:
				ready = append(ready, Ready{ID: id, Why: "ready, assigned to me"})
			case waits == 0 && assignees == 0 && takes:
				ready = append(ready, Ready{ID: id, Why: "ready, unassigned" + roleText(role)})
			case off:
				ready = append(ready, Ready{ID: id})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	cond, more := InStates(cfg, workflow.CategoryActive)
	if cond == "" {
		return append(mine, ready...), nil
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id,
		(SELECT COUNT(*) FROM ticket_assignee x WHERE x.workspace_id = t.workspace_id AND x.ticket_id = t.id AND x.actor_id = ?),
		COALESCE((SELECT ev.actor FROM entry en JOIN event ev ON ev.workspace_id = en.workspace_id AND ev.seq = en.created_seq
			WHERE en.workspace_id = t.workspace_id AND en.ticket_id = t.id AND en.type = '`+api.EntryHandoff+`' AND en.state = '`+api.EntryCurrent+`'
			ORDER BY en.created_seq DESC LIMIT 1), ''),
		(SELECT COUNT(*) FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open'),
		COALESCE((SELECT CASE WHEN c.end_reason = 'parked' THEN c.acting_role ELSE '' END FROM claim c
			WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND c.ended_at IS NOT NULL
			ORDER BY c.ended_at DESC, c.id DESC LIMIT 1), '')
		FROM ticket t WHERE t.workspace_id = ? AND `+cond+docs+` ORDER BY t.number`, append(append([]any{a.ID, ws}, more...), docArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, actor, parked string
		var assigned, waits int64
		if err := rows.Scan(&id, &assigned, &actor, &waits, &parked); err != nil {
			return nil, err
		}
		var by api.Actor
		if actor != "" {
			if err := json.Unmarshal([]byte(actor), &by); err != nil {
				return nil, err
			}
		}
		switch {
		case held[id] && skipHeld:
		case waits == 0 && assigned > 0:
			active = append(active, Ready{ID: id, Why: "active, no open wait, assigned to me", Active: true})
		case waits == 0 && parked != "" && slices.Contains(roles, parked):
			active = append(active, Ready{ID: id, Why: whyParkedRole + whyRole(parked), Active: true})
		case waits == 0 && by.Role != "" && slices.Contains(roles, by.Role):
			active = append(active, Ready{ID: id, Why: whyHandoffRole + whyRole(by.Role), Active: true})
		case off:
			active = append(active, Ready{ID: id, Active: true})
		}
	}
	return append(append(mine, active...), ready...), rows.Err()
}

// The why of ruling 20's claim groups, as the contract measured them.
const (
	whyHeld       = "held by this session; resume it first"
	whyParkedRole = "wait closed, parked by role "
)

// heldTickets reads ws's live claims (I7, as claim.Live judges one: active,
// its lease running, its session open, at the context's clock): mine, the
// tickets a's session holds with no open wait, in key order, and held,
// every ticket with a live claim.
func heldTickets(ctx context.Context, q store.Queryer, ws int64, a *core.Actor) ([]Ready, map[string]bool, error) {
	now, ok := core.NowOf(ctx)
	if !ok {
		return nil, nil, fmt.Errorf("ready_for=me judges claims at the engine's time, and its context carries no clock")
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, c.session_id,
		(SELECT COUNT(*) FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
		FROM claim c JOIN session s ON s.id = c.session_id JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		WHERE c.workspace_id = ? AND `+LiveClaimCond+`
		ORDER BY t.number`, ws, now, now)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var mine []Ready
	held := map[string]bool{}
	for rows.Next() {
		var id, session string
		var waits int64
		if err := rows.Scan(&id, &session, &waits); err != nil {
			return nil, nil, err
		}
		held[id] = true
		if session == a.SessionID && a.SessionID != "" && waits == 0 {
			mine = append(mine, Ready{ID: id, Why: whyHeld, Active: true, Held: true})
		}
	}
	return mine, held, rows.Err()
}

// takerRole reports whether a may make a move out of state into an active
// state, and the role it makes it in: an edge's allowed roles name one a
// holds, or the edge names none (and is not human-only, for an agent).
func takerRole(cfg *workflow.Config, state string, a *core.Actor, roles []string) (string, bool) {
	for _, e := range cfg.Workflow.Transitions {
		if !slices.Contains(e.From, state) || categoryOf(cfg, e.To) != workflow.CategoryActive ||
			e.Guards.HumanOnly && a.Kind != core.KindHuman {
			continue
		}
		if len(e.Guards.AllowedRoles) == 0 {
			if a.Kind != core.KindHuman && len(roles) > 0 {
				return roles[0], true
			}
			return "", true
		}
		for _, r := range roles {
			if slices.Contains(e.Guards.AllowedRoles, r) {
				return r, true
			}
		}
	}
	return "", false
}

// categoryOf is the category of the config's state name, or "".
func categoryOf(cfg *workflow.Config, name string) string {
	for _, s := range cfg.Workflow.States {
		if s.Name == name {
			return s.Category
		}
	}
	return ""
}

func roleText(role string) string {
	if role == "" {
		return ""
	}
	return ", role " + whyRole(role)
}

// whyRole is a role as a why names it, cut to NameBytes as C1 cuts a
// name, so the place the focus's ready filter adds after the why is never
// what a row's cut drops (WhyBytes).
func whyRole(role string) string {
	role, _ = cutBytes(role, NameBytes)
	return role
}
