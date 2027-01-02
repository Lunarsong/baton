package ticket

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// R106's behind flag, shown as "Not moved" (slice 2d plan, ruling 13;
// R170): a ticket whose state has fallen behind its work. Each reason is
// read from facts the server holds, against the ticket's entry into its
// state (state_entered_seq), never its last change: a remap keeps
// state_entered_seq and writes no entry, item or summary edit, so it is
// neither work nor a move (ruling 7; R176).
const (
	// HandoffUnmovedAfter is how long a ticket may stay in an active state
	// after its newest hand-off, with nobody taking it, before it is
	// behind: until then it reads only handed off, waiting to be picked
	// up, which it reads until someone takes it (R384, R389).
	HandoffUnmovedAfter = BehindCheckAfter
	// ApprovedUnmovedAfter is how long an approved ticket may stand before
	// it is behind for not being closed (BAT-269): an agent that listens
	// for its approval closes it well within this.
	ApprovedUnmovedAfter = time.Hour
	// BehindCheckAfter is how long a ticket stays behind before the person
	// responsible for the agent that made it so gets a Check row (R106),
	// for every reason but claimed_unmoved, whose row falls due at half the
	// workspace's idle limit (R313; Check).
	BehindCheckAfter = 24 * time.Hour
)

// BehindMark is the change since a ticket entered its state that makes it
// behind for one reason: its event, when it was made, and by whom (an
// actor id).
type BehindMark struct {
	Seq, At int64
	Actor   string
	// ToDo is an approved ticket's open items (approved_unmoved).
	ToDo int
}

// A BehindReason is one of R106's reasons. In says whether a ticket of type
// typ in state can be behind for it at all: a read of named tickets asks it
// about those alone. Read gives each ticket of workspace ws it finds behind,
// by id, the newest change that makes it so; only, when not empty, names the
// tickets to read.
type BehindReason struct {
	Code string
	In   func(cfg *workflow.Config, typ, state string) bool
	Read func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, now int64) (map[string]BehindMark, error)
}

// behindReasons is R106's registry, in the order a flag lists its
// reasons: 2d's three. The find step, the GitHub step and slice 3 add
// theirs with AddBehindReason.
var behindReasons = []BehindReason{
	{Code: api.BehindWorking, In: InCategories(NotBegun...), Read: workingUnmoved},
	{Code: api.BehindItemsSettled, In: InCategories(notOver...), Read: itemsSettledUnmoved},
	{Code: api.BehindHandoff, In: InCategories(workflow.CategoryActive), Read: handoffUnmoved},
	{Code: api.BehindUnheld, In: InCategories(NotBegun...), Read: flowMarks(api.BehindUnheld, true, NotBegun...)},
	{Code: api.BehindDone, In: InCategories(NotReviewed...), Read: flowMarks(api.BehindDone, false, NotReviewed...)},
	{Code: api.BehindApproved, In: closes, Read: approvedUnmoved},
}

// The categories the reasons read in: a ticket nobody works on yet, one not
// in review yet, and one not over.
var (
	NotBegun    = []string{workflow.CategoryBacklog, workflow.CategoryReady}
	NotReviewed = append(slices.Clip(NotBegun), workflow.CategoryActive)
	notOver     = append(slices.Clip(NotReviewed), workflow.CategoryReview)
)

// InCategories is the In of a reason that reads tickets in the states of
// cats in their own workflow.
func InCategories(cats ...string) func(*workflow.Config, string, string) bool {
	return func(cfg *workflow.Config, typ, state string) bool {
		return slices.Contains(cats, categoryOf(cfg.ForType(typ), state))
	}
}

// AddBehindReason adds a reason to the registry. It is called before the
// server serves, as the hooks are wired.
func AddBehindReason(r BehindReason) { behindReasons = append(behindReasons, r) }

var guardSaidDoneDismissed = guard.Declare("said_done_dismissed",
	"a person's Check lists a said-done row they answered Not done")

// SaidDoneDismissed are the said-done notes person human answered Not
// done (said_done.dismiss), by the note's event, e<workspace>.<seq>.
func SaidDoneDismissed(ctx context.Context, q store.Queryer, human string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT workspace_id, event_seq FROM said_done_read WHERE actor_id = ?", human)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var ws, seq int64
		if err := rows.Scan(&ws, &seq); err != nil {
			return nil, err
		}
		out[fmt.Sprintf("e%d.%d", ws, seq)] = true
	}
	return out, rows.Err()
}

// SaidDone are the said-done notes (done_unmoved) standing now on the
// tickets of workspaces, by the agents person human is responsible for,
// by the note's event, e<workspace>.<seq>: what said_done.dismiss takes,
// due as a Check row yet or not.
func SaidDone(ctx context.Context, q store.Queryer, human string, workspaces []int64, now int64) (map[string]bool, error) {
	out := map[string]bool{}
	agents, err := responsibleAgents(ctx, q, human)
	if err != nil || len(agents) == 0 {
		return out, err
	}
	for _, ws := range workspaces {
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		flags, err := Behind(ctx, q, ws, &sp.Config, nil, now)
		if err != nil {
			return nil, err
		}
		for _, f := range flags {
			for i, x := range f.Marks {
				if _, ok := agents[x.Actor]; ok && f.Reasons[i] == api.BehindDone {
					out[fmt.Sprintf("e%d.%d", ws, x.Seq)] = true
				}
			}
		}
	}
	return out, nil
}

var guardBehindFlag = guard.Declare("behind_flag",
	"no ticket is ever flagged Not moved: the view, the snapshot, the card, ticket.list behind=me and the Check row never see one")

// BehindFlag is one ticket's flag: its reasons and the newest change's
// sequence number, as the API gives them; the newest reason, which a card
// carries; and each reason's change, in the order of the reasons.
type BehindFlag struct {
	api.Behind
	Newest string
	Marks  []BehindMark
}

// ToDo is what its newest reason counts as left to do: an approved ticket's
// open items (BAT-187).
func (f *BehindFlag) ToDo() int { return f.newestMark().ToDo }

// newestMark is the flag's newest change.
func (f *BehindFlag) newestMark() BehindMark {
	var m BehindMark
	for _, x := range f.Marks {
		if x.Seq > m.Seq {
			m = x
		}
	}
	return m
}

// Behind reads R106's flag for the tickets of workspace ws named in only,
// or for all of them when only is empty. A ticket that is not behind is
// absent from the map.
func Behind(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, now int64) (map[string]*BehindFlag, error) {
	var of map[string]numbered
	if len(only) > 0 {
		var err error
		if of, err = numbersOf(ctx, q, ws, only); err != nil {
			return nil, err
		}
	}
	out, err := behindFor(ctx, q, ws, cfg, only, of, now, "")
	if err != nil {
		return nil, err
	}
	return out, behindBy(ctx, q, out)
}

var guardBehindInStates = guard.Declare("behind_in_states",
	"a read of named tickets asks every Not moved reason about them, those of other states too: an agent holding a ticket pays for it on every request")

// behindFor is Behind without the reason skip and without the handles
// behindBy gives. of are the types and states of the tickets named in only:
// a reason is asked about those of them it can hold for, and not at all when
// there are none.
func behindFor(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, of map[string]numbered, now int64, skip string) (map[string]*BehindFlag, error) {
	out := map[string]*BehindFlag{}
	if guardBehindFlag.Off() {
		return out, nil
	}
	for _, r := range behindReasons {
		if r.Code == skip {
			continue
		}
		named := only
		if len(only) > 0 && !guardBehindInStates.Off() {
			named = slices.DeleteFunc(slices.Clone(only), func(id string) bool { return !r.In(cfg, of[id].typ, of[id].state) })
			if len(named) == 0 {
				continue // None named would read every ticket.
			}
		}
		marks, err := r.Read(ctx, q, ws, cfg, named, now)
		if err != nil {
			return nil, fmt.Errorf("behind %s: %w", r.Code, err)
		}
		for id, m := range marks {
			f := out[id]
			if f == nil {
				f = &BehindFlag{Behind: api.Behind{Reasons: []string{}}}
				out[id] = f
			}
			f.Reasons = append(f.Reasons, r.Code)
			f.Marks = append(f.Marks, m)
			if m.Seq > f.Since {
				f.Since, f.Newest = m.Seq, r.Code
			}
		}
	}
	return out, nil
}

// behindBy names each flag's newest change's actor by handle, the agent
// the ticket's notice and its card name (R386).
func behindBy(ctx context.Context, q store.Queryer, flags map[string]*BehindFlag) error {
	var ids []any
	seen := map[string]bool{}
	for _, f := range flags {
		if a := f.newestMark().Actor; a != "" && !seen[a] {
			seen[a] = true
			ids = append(ids, a)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id, handle FROM actor WHERE id IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	handles := map[string]string{}
	for rows.Next() {
		var id, handle string
		if err := rows.Scan(&id, &handle); err != nil {
			return err
		}
		handles[id] = handle
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range flags {
		f.By = handles[f.newestMark().Actor]
	}
	return nil
}

// Held is what the holder of some tickets of a workspace is told of them:
// those Not moved, by id, without the handles of who made them so, but for
// one that reads approved_unmoved: its holder is told that it still holds it,
// and its agent's own list says to close it (BAT-269); those in a review
// state, which it is told to release (R482); and the workspace's ClaimedWait.
type Held struct {
	Behind   map[string]*BehindFlag
	InReview map[string]bool
	Wait     int64
}

// HeldOf reads Held of the tickets ids of workspace ws, under its stored
// config. Every reply to an agent that holds a ticket pays for it: the config
// and the tickets' states are read once.
func HeldOf(ctx context.Context, q store.Queryer, ws int64, ids []string, now int64) (*Held, error) {
	out := &Held{InReview: map[string]bool{}}
	if len(ids) == 0 {
		return out, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	of, err := numbersOf(ctx, q, ws, ids)
	if err != nil {
		return nil, err
	}
	reviewed := InCategories(workflow.CategoryReview)
	for id, t := range of {
		if reviewed(&sp.Config, t.typ, t.state) {
			out.InReview[id] = true
		}
	}
	out.Wait = ClaimedWait(&sp.Config)
	if out.Behind, err = behindFor(ctx, q, ws, &sp.Config, ids, of, now, api.BehindApproved); err != nil {
		return nil, err
	}
	// An approval is read only where it can matter: beside another reason.
	var both []string
	for id := range out.Behind {
		if closes(&sp.Config, of[id].typ, of[id].state) {
			both = append(both, id)
		}
	}
	if len(both) == 0 {
		return out, nil
	}
	approved, err := approvedUnmoved(ctx, q, ws, &sp.Config, both, now)
	for id, m := range approved {
		if m.Seq >= out.Behind[id].Since {
			delete(out.Behind, id)
		}
	}
	return out, err
}

var guardBehindFor = guard.Declare("behind_for",
	"ticket.list behind=me and the digest's behind part list every ticket marked Not moved, whoever's it is")

// BehindMine lists, by id, the tickets of ws behind for a: those it is
// assigned, and those whose mark, for any reason, names it.
// This is ticket.list behind=me and the digest's behind part.
func BehindMine(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, now int64) ([]string, error) {
	ids, _, err := behindMine(ctx, q, ws, cfg, a, now)
	return ids, err
}

// behindMine is BehindMine with the flags it read, every ticket's.
func behindMine(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, now int64) ([]string, map[string]*BehindFlag, error) {
	flags, err := Behind(ctx, q, ws, cfg, nil, now)
	if err != nil || len(flags) == 0 {
		return nil, nil, err
	}
	assigned := map[string]bool{}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id FROM ticket_assignee WHERE workspace_id = ? AND actor_id = ?", ws, a.ID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, err
		}
		assigned[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var out []string
	for id, f := range flags {
		mine := assigned[id] || guardBehindFor.Off()
		for _, m := range f.Marks {
			mine = mine || m.Actor == a.ID
		}
		if mine {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, flags, nil
}

// statesIn lists the config's states of the categories given.
func statesIn(cfg *workflow.Config, cats ...string) []string {
	var out []string
	for _, s := range cfg.Workflow.States {
		for _, c := range cats {
			if s.Category == c {
				out = append(out, s.Name)
			}
		}
	}
	return out
}

// behindScope is the condition on ticket t that a reason reads within: the
// workspace, the states of the categories given in the ticket's own
// workflow (InStates), and the tickets named in only. It is "" when
// neither workflow has such a state.
func behindScope(ws int64, cfg *workflow.Config, only []string, cats ...string) (string, []any) {
	in, more := InStates(cfg, cats...)
	if in == "" {
		return "", nil
	}
	cond, args := "t.workspace_id = ? AND "+in, append([]any{ws}, more...)
	if len(only) > 0 {
		cond += " AND t.id IN (" + placeholders(len(only)) + ")"
		for _, id := range only {
			args = append(args, id)
		}
	}
	return cond, args
}

// ByState is a condition that InStates of the same categories implies: ticket
// t's state is a state of them in either workflow. InStates is an OR over
// the types, which SQLite reads every ticket of the workspace for; beside
// this it reads the states' own tickets, by ticket_state. For a category few
// of the tickets are in.
func ByState(cfg *workflow.Config, cats ...string) (string, []any) {
	return stateIn(append(statesIn(cfg, cats...), statesIn(cfg.ForType(cfg.ArcType()), cats...)...))
}

// stateIn is ByState's condition of the states named, each taken once.
func stateIn(states []string) (string, []any) {
	slices.Sort(states)
	states = slices.Compact(states)
	args := make([]any, len(states))
	for i, s := range states {
		args[i] = s
	}
	return "t.state IN (" + placeholders(len(states)) + ")", args
}

// ClaimedWait is how long, in milliseconds, an agent's hold outside the
// active states goes unremarked: half config cfg's idle limit. A
// claimed_unmoved Check row falls due then (R313), and a holder that keeps
// its claim in a review state is told again then (R482).
func ClaimedWait(cfg *workflow.Config) int64 {
	return int64(cfg.TimingSet().IdleLimitS) * 1000 / 2
}

// newest reads rows of (ticket id, seq, at, actor) into marks, keeping each
// ticket's newest.
func newest(ctx context.Context, q store.Queryer, marks map[string]BehindMark, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var m BehindMark
		if err := rows.Scan(&id, &m.Seq, &m.At, &m.Actor); err != nil {
			return err
		}
		if m.Seq > marks[id].Seq {
			marks[id] = m
		}
	}
	return rows.Err()
}

// workingUnmoved: an agent that has held the ticket's claim since the
// ticket entered its state wrote an entry or edited the summary of a
// ticket in a backlog or ready state since it entered that state (R381,
// R386). Work, not conversation: an agent's question, answer and decision
// entries do not count (R183), nor do the entries and edits of an agent
// that has not held the claim since then. A ticket that waits on a person
// or a role is not flagged: it shows what it waits on (R381, R386).
func workingUnmoved(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, _ int64) (map[string]BehindMark, error) {
	cond, args := behindScope(ws, cfg, only, NotBegun...)
	if cond == "" {
		return nil, nil
	}
	marks := map[string]BehindMark{}
	// The tickets first, each with its claims, read once (cl); then who held it since it entered its state (h), by
	// heldSince's two ways, a takeover's from the claim that took over; then those that wait on nobody (f); then each
	// holder's newest entry since, walked back from the newest by entry_ticket_seq, and its summary edit: a ticket has
	// few claims and many entries. CROSS JOIN keeps that order on SQLite, which has no statistics, and || keeps the
	// newest entry's row off entry_ticket_author, which holds all of the holder's; PostgreSQL reads it as a join.
	waits, more := waitsOnPersonIn(ws, "h.ws", "h.id", len(only) > 0)
	if len(only) == 0 { // Tickets named are read by id, which ByState would have SQLite pass over.
		by, states := ByState(cfg, NotBegun...)
		cond, args = cond+" AND "+by, append(args, states...)
	}
	err := newest(ctx, q, marks, `WITH cl AS MATERIALIZED (SELECT t.workspace_id AS ws, t.id AS id, t.state_entered_seq AS since, t.state_entered_at AS entered,
				c.id AS claim, c.actor_id AS holder, c.session_id AS sess, c.state AS state, c.expires_at AS expires_at, c.replaces AS replaces
			FROM ticket t CROSS JOIN claim c WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND `+cond+`),
		h AS MATERIALIZED (SELECT c.ws, c.id, c.since, c.holder FROM cl c LEFT JOIN session s ON s.id = c.sess WHERE `+heldSince+`
			UNION SELECT c.ws, c.id, c.since, c.holder FROM cl n CROSS JOIN cl c WHERE `+takenOverSince+`),
		f AS MATERIALIZED (SELECT h.ws, h.id, h.since, h.holder FROM h WHERE NOT `+waits+`)
		SELECT e.ticket_id, e.created_seq, e.created_at, e.author_id FROM f CROSS JOIN entry e
			WHERE e.workspace_id = f.ws AND e.ticket_id = f.id AND e.author_id || '' = f.holder AND e.created_seq = (SELECT x.created_seq FROM entry x
				WHERE x.workspace_id = f.ws AND x.ticket_id = f.id AND x.created_seq > f.since AND x.author_id = f.holder
				AND x.author_kind = 'agent' AND x.type NOT IN ('question', 'answer', 'decision') ORDER BY x.created_seq DESC LIMIT 1)
		UNION ALL SELECT m.ticket_id, m.edited_seq, m.edited_at, m.edited_by FROM f CROSS JOIN summary m CROSS JOIN actor a
			WHERE m.workspace_id = f.ws AND m.ticket_id = f.id AND m.edited_by = f.holder AND m.edited_seq > f.since
			AND a.id = m.edited_by AND a.kind = 'agent'`, append(args, more...)...)
	return marks, err
}

// waitsOnPerson is when ticket t waits on a person (R381): a decision about
// it is open or delegated, a decision wait on it is open, or an open
// question on it asks any_human, a person by handle or a role (R386).
const waitsOnPerson = `(EXISTS (SELECT 1 FROM decision_about da JOIN decision d ON d.workspace_id = da.workspace_id AND d.id = da.decision_id
		WHERE da.workspace_id = t.workspace_id AND da.ticket_id = t.id AND d.state IN ('open', 'delegated'))
	OR EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.kind = 'decision' AND w.state = 'open')
	OR ` + askedOfPerson + `)`

// askedOfPerson is waitsOnPerson's question: an open one on ticket t that
// asks any_human, a person by handle or a role.
const askedOfPerson = `EXISTS (SELECT 1 FROM entry qn LEFT JOIN actor qa ON qa.handle = qn.addressee
		WHERE qn.workspace_id = t.workspace_id AND qn.ticket_id = t.id AND qn.type = 'question' AND qn.state = 'open'
		AND (qn.addressee = 'any_human' OR qn.addressee LIKE 'role:%' OR qa.kind = 'human'))`

// waitsOnPersonIn is waitsOnPerson of the ticket that the columns wsCol
// and idCol name, in workspace ws, with its arguments. For every ticket of
// the workspace (few unset) the open decisions and waits are read once, as
// a set, not looked up for each ticket.
func waitsOnPersonIn(ws int64, wsCol, idCol string, few bool) (string, []any) {
	name := strings.NewReplacer("t.workspace_id", wsCol, "t.id", idCol)
	if few {
		return name.Replace(waitsOnPerson), nil
	}
	return `(` + idCol + ` IN (SELECT da.ticket_id FROM decision d CROSS JOIN decision_about da
			WHERE da.workspace_id = d.workspace_id AND da.decision_id = d.id AND d.workspace_id = ? AND d.state IN ('open', 'delegated')
			UNION ALL SELECT w.ticket_id FROM wait w WHERE w.workspace_id = ? AND w.kind = 'decision' AND w.state = 'open')
		OR ` + name.Replace(askedOfPerson) + `)`, []any{ws, ws}
}

// heldSince is when claim c of workingUnmoved's cl, of session s, was held
// at any moment since its ticket entered its state (R386): taken before the
// entry and held into it, or taken after it, live now or ended since. By
// the clock, its lease and its session outlived the entry and nothing but
// them ended it (active, expired or revoked; deathOf's ends). By the
// record, an act on it came after the entry: taken (claim.taken or
// claim.taken_over, whose object is the claim made), renewed, released or
// broken. takenOverSince is the act on another claim, n: the takeover that
// ended c, by the claim that replaced it. Acts go by sequence number, as
// the entry does, since an act and the entry can share a millisecond. The
// acts are read by their claim, on event_object: on SQLite, which has no
// statistics, one EXISTS over both kinds walked the workspace's every event
// since the entry, and the takeovers by their type would walk every
// takeover since it, so their type is compared joined to an empty string,
// which keeps it off event_type.
const heldSince = `((c.state IN ('active', 'expired', 'revoked') AND c.expires_at > c.entered
		AND s.expires_at > c.entered AND (s.ended_at IS NULL OR s.ended_at > c.entered))
	OR EXISTS (SELECT 1 FROM event v WHERE v.workspace_id = c.ws AND v.object_id = c.claim AND v.seq > c.since
		AND v.type || '' IN ('claim.taken', 'claim.taken_over', 'claim.renewed', 'claim.released', 'claim.broken')))`

const takenOverSince = `n.replaces IS NOT NULL AND c.claim = n.replaces AND c.id = n.id
	AND EXISTS (SELECT 1 FROM event v WHERE v.workspace_id = n.ws AND v.object_id = n.claim AND v.seq > n.since
		AND v.type || '' = 'claim.taken_over')`

// itemsSettledUnmoved: a ticket that is not done or closed has items, none
// of them open, and one was closed since it entered its state.
func itemsSettledUnmoved(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, _ int64) (map[string]BehindMark, error) {
	cond, args := behindScope(ws, cfg, only, notOver...)
	if cond == "" {
		return nil, nil
	}
	// A project being built moves on when its tickets are closed, which its
	// tickets_closed row says; until then the move is refused (BAT-283).
	if not, more := notBuilt(cfg, guardSettledBuilt); not != "" {
		cond, args = cond+" AND (NOT EXISTS (SELECT 1 FROM ticket k WHERE k.workspace_id = t.workspace_id AND k.parent_id = t.id) OR "+not+")", append(args, more...)
	}
	// The open tickets by their states, then each one's items: SQLite, which
	// has no statistics, would read the workspace's every item.
	from := "ticket t CROSS JOIN item i"
	if guardSettledByTicket.Off() {
		from = "item i CROSS JOIN ticket t"
	} else if len(only) == 0 {
		by, states := ByState(cfg, notOver...)
		cond, args = cond+" AND "+by, append(args, states...)
	}
	marks := map[string]BehindMark{}
	err := newest(ctx, q, marks, `SELECT i.ticket_id, i.closed_seq, COALESCE(i.closed_at, 0), COALESCE(i.closed_by, '') FROM `+from+`
		WHERE i.workspace_id = t.workspace_id AND i.ticket_id = t.id AND `+cond+` AND i.closed_seq > t.state_entered_seq
		AND NOT EXISTS (SELECT 1 FROM item o WHERE o.workspace_id = i.workspace_id AND o.ticket_id = i.ticket_id AND o.state = 'open')`, args...)
	return marks, err
}

var guardSettledByTicket = guard.Declare("settled_by_ticket",
	"on SQLite, the tickets whose items are all settled are looked for among the workspace's every item")

var guardHandoffUntaken = guard.Declare("handoff_unmoved_untaken",
	"a ticket someone claimed after its hand-off is still Not moved · handed off (R384)")

// handoffUnmoved: a ticket's newest hand-off since it entered its active
// state, with no claim taken on it since and not a note its holder wrote on
// the way (HandedOffFrom), is more than HandoffUnmovedAfter old (R384). A
// project being built waits for nobody to pick it up: its tickets are where
// the work is (BAT-283).
func handoffUnmoved(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, now int64) (map[string]BehindMark, error) {
	cond, args := behindScope(ws, cfg, only, workflow.CategoryActive)
	if cond == "" {
		return nil, nil
	}
	if len(only) == 0 {
		by, states := ByState(cfg, workflow.CategoryActive)
		cond, args = by+" AND "+cond, append(states, args...)
	}
	if not, more := notBuilt(cfg, guardHandoffBuilt); not != "" {
		cond, args = cond+" AND "+not, append(args, more...)
	}
	untaken := ` AND NOT EXISTS (SELECT 1 FROM claim c WHERE c.workspace_id = e.workspace_id AND c.ticket_id = e.ticket_id AND ` + HandedOffFrom("c") + ` > e.created_at)`
	if guardHandoffUntaken.Off() {
		untaken = ""
	}
	marks := map[string]BehindMark{}
	// Tickets first, as workingUnmoved reads them, then each one's
	// hand-offs by entry_ticket_type_state (CROSS JOIN and +, for SQLite).
	if err := newest(ctx, q, marks, `SELECT e.ticket_id, e.created_seq, e.created_at, e.author_id FROM ticket t CROSS JOIN entry e
		WHERE e.workspace_id = t.workspace_id AND e.ticket_id = t.id
		AND `+cond+` AND e.type = 'handoff' AND +e.created_seq > t.state_entered_seq`+untaken, args...); err != nil {
		return nil, err
	}
	for id, m := range marks {
		if now-m.At <= HandoffUnmovedAfter.Milliseconds() {
			delete(marks, id)
		}
	}
	return marks, nil
}

// numbered is a ticket's number, type and state.
type numbered struct {
	number     int64
	typ, state string
}

// numbersOf reads the numbers, types and states of workspace ws's tickets
// ids, by id, a few hundred to a statement.
func numbersOf(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]numbered, error) {
	out := make(map[string]numbered, len(ids))
	err := store.EachIn(ctx, q, "SELECT id, number, type, state FROM ticket WHERE workspace_id = ? AND id IN (?...)", []any{ws}, ids, func(rows *sql.Rows) error {
		var id string
		var t numbered
		err := rows.Scan(&id, &t.number, &t.typ, &t.state)
		out[id] = t
		return err
	})
	return out, err
}

// WorkedWords is working_unmoved in words, naming the agent and the state
// (R381): "plan-1 worked on this but hasn't moved it out of Backlog", as
// the Check row says it; the CLI's digest says the same.
func WorkedWords(agent, state string) string {
	return agent + " worked on this but hasn't moved it out of " + state
}

// HandoffWords is handoff_unmoved in words, naming the agent that handed
// it off: "impl-2 handed it off a day ago and nobody picked it up", as the
// board's list, the ticket's notice, the Check row and the digest say it
// (R389).
func HandoffWords(agent string) string {
	return agent + " handed it off a day ago and nobody picked it up"
}

// behindWords are the reasons as the Check row says them (R170), slice 3's
// two in 3.md's words (R207, B3-G14); working_unmoved's and
// handoff_unmoved's name their agent (WorkedWords, HandoffWords).
var behindWords = map[string]string{
	api.BehindItemsSettled:   "Not moved: items settled but not moved",
	api.BehindClaimed:        "Not moved: claimed, unmoved",
	api.BehindItemsUntouched: "Not moved: items untouched",
}

// Check lists a person's Check rows here (R106): the tickets, in the
// workspaces named, that an agent the person is responsible for made
// behind, once they have been behind for their newest reason's wait, at
// or after since. A claimed_unmoved reason's wait is half the workspace's
// idle limit, so its row shows while the claim is live, and a flag with it
// falls due at the earliest of its reasons' due times (R313); every other
// reason's wait is BehindCheckAfter. Each row's id is the event of the
// change it fell due by (the newest, but for a held flag), e<workspace>.<seq>,
// its code that change's reason, and its time when the row fell due. Without words, the rows leave out the
// ticket's key: a read that only counts them.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor, now int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	if guardBehindFlag.Off() {
		return out, nil
	}
	agents, err := responsibleAgents(ctx, q, human)
	if err != nil || len(agents) == 0 {
		return out, err
	}
	notDone, err := SaidDoneDismissed(ctx, q, human)
	if err != nil {
		return nil, err
	}
	for _, ws := range workspaces {
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		claimedDue := ClaimedWait(&sp.Config)
		flags, err := behindFor(ctx, q, ws, &sp.Config, nil, nil, now, api.BehindUnheld)
		if err != nil {
			return nil, err
		}
		var shown []string // the ticket of each row of ws, from out's first on
		first := len(out)
		for id, f := range flags {
			// working_unheld is the agent's own to fix by a claim: it
			// makes no row for its person (BAT-D50 B) and is not read
			// here. Nor does a said-done note while
			// behind_check_after_h.said_done is unset, or one the person
			// answered Not done (BAT-251), make a row; the ticket's other
			// reasons still fall due. A held flag, or one an agent said is
			// done, falls due at the earliest of its reasons' due times, and
			// its row names that reason (R313).
			left := func(i int) bool {
				return f.Reasons[i] != api.BehindDone || sp.Config.SaidDoneCheckOn() && (guardSaidDoneDismissed.Off() || !notDone[fmt.Sprintf("e%d.%d", ws, f.Marks[i].Seq)])
			}
			var m BehindMark
			code := ""
			for i, x := range f.Marks {
				if left(i) && x.Seq > m.Seq {
					m, code = x, f.Reasons[i]
				}
			}
			if code == "" {
				continue
			}
			due := func(reason string) int64 {
				if reason == api.BehindClaimed {
					return claimedDue
				}
				return sp.Config.BehindCheckAfterOf(reason == api.BehindDone)
			}
			at := m.At + due(code)
			if slices.Contains(f.Reasons, api.BehindClaimed) || slices.Contains(f.Reasons, api.BehindDone) {
				for i, x := range f.Marks {
					if r := f.Reasons[i]; left(i) && x.At+due(r) < at {
						m, code, at = x, r, x.At+due(r)
					}
				}
			}
			handle, ok := agents[m.Actor]
			if !ok || at > now || at < since.At {
				continue
			}
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, m.Seq), At: at, Source: api.CheckBehind, Workspace: sp.Key,
				Of: api.CheckOf{Ticket: id, Agent: m.Actor, Situation: code}}
			if words {
				// How long it has been behind, for the row's "in Ready for
				// 26 h while held" (needs-3.html).
				r.Actor, r.Code, r.Read, r.SpanS, r.ToDo = handle, code, "ticket.get", (now-m.At)/1000, m.ToDo
			}
			out, shown = append(out, r), append(shown, id)
		}
		if words {
			tickets, err := numbersOf(ctx, q, ws, shown)
			if err != nil {
				return nil, err
			}
			for i, id := range shown {
				r := &out[first+i]
				handle, code, state := r.Actor, r.Code, tickets[id].state
				what, ok := behindWords[code]
				if code == api.BehindWorking {
					what = WorkedWords(handle, sp.Config.StateLabel(state))
				} else if code == api.BehindHandoff {
					what = HandoffWords(handle)
				} else if code == api.BehindDone {
					what = DoneWords(handle, sp.Config.StateLabel(state))
				} else if code == api.BehindApproved {
					what = UnclosedWords(handle, r.ToDo)
				} else if !ok {
					what = "Not moved: " + code
				}
				r.Ticket, r.What, r.State = fmt.Sprintf("%s-%d", sp.Key, tickets[id].number), what, state
			}
		}
	}
	return out, nil
}
