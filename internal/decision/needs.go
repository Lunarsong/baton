package decision

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 0, 2 and 10; ruling R62): the decisions it answers or finalises (Decide),
// the answers it ratifies (Ratify), what it asked of someone else (You
// asked, never counted), and a person's Check and FYI rows. internal/needs
// reads these with every source's, so owed.list, needs.get and the board's
// owed_by_me agree. Each gives every row, whatever after and limit say:
// internal/needs merges the sources' rows, sorts them by owed.list's key,
// filters and pages them, and fits each to its budget.

// sourceParty is whom a waiting_on read asks about, from an owed party.
func sourceParty(p api.Party) *party {
	if p.Kind == "role" {
		return &party{role: p.Role}
	}
	kind := core.KindAgent
	if p.Human {
		kind = core.KindHuman
	}
	return &party{actor: p.Actor, handle: p.Handle, kind: kind}
}

// pendingIn lists a workspace's decisions that still ask something of
// someone: open or delegated, or with a ratification pending. The planners
// take the index decision_pending only for its own words, no value bound.
func pendingIn(ctx context.Context, q store.Queryer, ws int64) ([]*row, error) {
	return rowsIn(ctx, q, ws, "d.workspace_id = ? AND (d.state IN ('"+api.DecisionOpen+"', '"+api.DecisionDelegated+
		"') OR d.ratification = '"+api.RatificationPending+"')", ws)
}

// rowsIn lists workspace ws's decisions that where picks, by number, each
// with whom it is shared with and their leanings.
func rowsIn(ctx context.Context, q store.Queryer, ws int64, where string, args ...any) ([]*row, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+rowColumns+rowFrom+" WHERE "+where+" ORDER BY d.number", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*row
	for rows.Next() {
		d, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, withShares(ctx, q, ws, out...)
}

// askedOfAnother reports whether a decision is one the actor raised and addressed
// to another named person or agent, still pending (R2-24; slice 2c plan,
// ruling 30): it is not the actor's to decide, and not counted, unless it
// waits for the actor's ratification. needs.get's You asked and Decide read
// it, as decision.list's asked does.
func askedOfAnother(d *row, actorID, handle string) bool {
	if d.RaisedBy != actorID || !d.pending() {
		return false
	}
	to := d.to()
	if d.State == api.DecisionDelegated && d.DelegatedTo != "" {
		to = []string{d.DelegatedTo}
	}
	// Each one it asks is another named person or agent (R406).
	for _, a := range to {
		if a == "" || a == anyHuman || strings.HasPrefix(a, rolePrefix) || a == handle {
			return false
		}
	}
	return len(to) > 0
}

// owes is what a decision asks of party p under Decide and Ratify, in
// waitingFor's words: "" too for one p asked of another named person or
// agent, which is under You asked and never Decide, unless p ratifies it.
func owes(cfg *workflow.Config, d *row, p *party, mems []*member) string {
	w := waitingFor(cfg, d, p, mems)
	if w != "ratify" && p.actor != "" && askedOfAnother(d, p.actor, p.handle) {
		return ""
	}
	return w
}

// Owes gives how the workspace's decisions named, by id, are a's: to
// answer or finalise, those its Decide lists (owes), by name or as
// anyone's (forOf), or to ratify; one that asks only its view is absent.
// An agent's are judged by the role it acts in, as decision.list's
// waiting_on=me judges them. The decisions, whom they are shared with,
// their leanings and the members are each one read, however many are
// named.
func Owes(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, ids []string) (map[string]ticket.Owing, error) {
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	// + keeps SQLite on the ids: to have them by number it would walk the
	// workspace's every decision.
	list, err := rowsIn(ctx, q, ws, "+d.workspace_id = ? AND d.id IN ("+placeholders(len(ids))+")", args...)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	mems, err := members(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	who, out := &party{actor: a.ID, handle: a.Handle, kind: a.Kind, acting: a.Roles}, map[string]ticket.Owing{}
	for _, d := range list {
		switch owes(cfg, d, who, mems) {
		case "answer", "final":
			out[d.ID] = ticket.OwesByName
			// Not one an agent is asked: it is asked by name alone.
			if _, part := forOf(d, who, mems); a.Kind == core.KindHuman && (part == "" || part == anyHuman) {
				out[d.ID] = ticket.OwesAsAnyone
			}
		case "ratify":
			if !d.own() || guardOwnQuiet.Off() {
				out[d.ID] = ticket.OwesWait
			}
		}
	}
	return out, nil
}

// Owed lists the rows party p owes here (dir by: Decide and Ratify) or is
// owed (dir to: the decisions an actor raised that still wait on someone).
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	var out []api.OwedRow
	who := sourceParty(p)
	for _, ws := range p.Workspaces {
		list, err := pendingIn(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			continue
		}
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		mems, err := members(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		for _, d := range list {
			if dir == api.OwedDirTo {
				if p.Kind != "actor" || d.RaisedBy != p.Actor || !d.pending() {
					continue
				}
				r, err := decisionRow(ctx, q, d, api.SectionDecide)
				if err != nil {
					return nil, err
				}
				out = append(out, r)
				continue
			}
			w := owes(&sp.Config, d, who, mems)
			if w == "ratify" && d.own() && !guardOwnQuiet.Off() {
				continue // nothing waits on them: it stands by itself, and is found under Ratify
			}
			section := api.SectionDecide
			switch {
			case w == "" || (w == "may") != (dir == api.OwedDirMay):
				continue // dir may: what the party may answer, asked of another (R406)
			case w == "ratify":
				section = api.SectionRatify
			}
			r, err := decisionRow(ctx, q, d, section)
			if err != nil {
				return nil, err
			}
			switch {
			case w == "lean":
				// Asked their view (R406 part 4): "lead asks your view".
				if s := shareFor(d, levelWeighIn, who, mems); s != nil {
					r.Lean, r.SharedBy, r.OwedBy = true, s.ByHandle, s.Party
				}
			case dir == api.OwedDirBy && section == api.SectionDecide && p.Human:
				var by string
				r.For, by = forOf(d, who, mems)
				if len(r.Addressees) > 1 && by != "" {
					r.OwedBy = by // the one asked of the caller (R406)
				}
				// Shared with them to decide: "for you, shared by lead".
				if s := shareFor(d, levelDecide, who, mems); s != nil && r.For != "" {
					r.SharedBy = s.ByHandle
				}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// forOf says why a decision in a person's Decide is theirs (R406): "you"
// when it is asked of them, of any person, delegated to them, or of no
// person or role who could answer it; "role" when it is asked of a role
// they hold; "" when it is not asked of them (escalated to them). Of
// several asked (R406), it also names the one asked of them: their handle,
// then a role they hold, then any_human.
func forOf(d *row, p *party, mems []*member) (string, string) {
	to := d.to()
	if d.State == api.DecisionDelegated && d.DelegatedTo != "" {
		to = []string{d.DelegatedTo}
	}
	for _, a := range each(to) {
		if a == p.handle {
			return "you", a
		}
	}
	for _, a := range each(to) {
		if label, ok := strings.CutPrefix(a, rolePrefix); ok {
			for _, m := range mems {
				if m.ID == p.actor && m.holds(label) {
					return "role", a
				}
			}
		}
	}
	person := false
	for _, a := range to {
		if a == anyHuman {
			return "you", a
		}
		person = person || addressedToPerson(a, mems)
	}
	if !person && d.EscalatedAt == 0 {
		return "you", ""
	}
	return "", ""
}

// AskedOf lists what actor p raised and addressed to another named person
// or agent, still pending: needs.get's You asked, which is never counted.
// Every row is p's, so p's handle is read once, and each workspace's rows'
// open waits in one statement.
func AskedOf(ctx context.Context, q store.Queryer, p api.Party) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if p.Kind != "actor" {
		return out, nil
	}
	by, byRead := "", false
	for _, ws := range p.Workspaces {
		list, err := pendingIn(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		var kept []*row
		var ids []string
		for _, d := range list {
			if askedOfAnother(d, p.Actor, p.Handle) {
				kept = append(kept, d)
				ids = append(ids, d.ID)
			}
		}
		if len(kept) == 0 {
			continue
		}
		if !byRead {
			if by, err = handleOf(ctx, q, p.Actor); err != nil {
				return nil, err
			}
			byRead = true
		}
		opens, err := wait.OpenOnTargets(ctx, q, ws, wait.KindDecision, ids)
		if err != nil {
			return nil, err
		}
		on := map[string][]wait.Wait{}
		for _, w := range opens {
			on[w.Target] = append(on[w.Target], w)
		}
		for _, d := range kept {
			r := owedRowOf(d, api.SectionDecide)
			r.By = by
			withWaits(&r, on[d.ID])
			r.Looks = len(d.Looks)
			out = append(out, r)
		}
	}
	return out, nil
}

// owedRowOf is a decision's owed row in section from the decision alone: its
// key, the question, whom it asks, since when, and its deadline and
// urgency.
func owedRowOf(d *row, section string) api.OwedRow {
	r := api.OwedRow{Section: section, Kind: "decision", Workspace: d.WSKey, Object: d.Key(), What: d.Question, Since: d.CreatedAt,
		DueAt: d.Deadline, Urgency: d.Urgency, OwedBy: d.Addressee, DecisionKind: d.Kind, Read: "decision.get"}
	if d.State == api.DecisionDelegated && d.DelegatedTo != "" {
		r.OwedBy = d.DelegatedTo
	} else if to := d.to(); len(to) > 1 {
		r.Addressees = to // everyone it asks (R406)
	}
	return r
}

// withWaits sets the tickets a row's decision blocks from its open waits,
// in ticket order: the first ticket, the first five waits, and the cost.
func withWaits(r *api.OwedRow, opens []wait.Wait) {
	var keys []string
	for _, w := range opens {
		if len(r.Waits) < 5 {
			r.Waits = append(r.Waits, w.ID)
		}
		keys = append(keys, w.TicketKey)
	}
	if len(keys) > 0 {
		r.Ticket = keys[0]
		r.Cost = blocksLine(keys)
	}
}

// decisionRow is a decision's owed row in section: its key, the question,
// the tickets it blocks (the first, and its waits), who raised it and whom
// it asks, since when, its deadline and urgency, and how many looks it has.
// A Ratify row names the answer to ratify: who gave it and when, due at the
// ratification's deadline.
func decisionRow(ctx context.Context, q store.Queryer, d *row, section string) (api.OwedRow, error) {
	r := owedRowOf(d, section)
	by, err := handleOf(ctx, q, d.RaisedBy)
	if err != nil {
		return r, err
	}
	r.By = by
	opens, err := wait.OpenOn(ctx, q, d.WS, wait.KindDecision, d.ID)
	if err != nil {
		return r, err
	}
	withWaits(&r, opens)
	if section == api.SectionRatify {
		r.Kind, r.DueAt, r.OwedBy = "ratification", d.RatificationDue, d.RatifiedBy
		a, err := answerByID(ctx, q, d.WS, d.EffectiveAnswerID)
		if err != nil {
			return r, err
		}
		if a != nil {
			if r.By, err = handleOf(ctx, q, a.By); err != nil {
				return r, err
			}
			r.Since = a.At
		}
	}
	var looks string
	if err := q.QueryRowContext(ctx, "SELECT looks FROM decision WHERE workspace_id = ? AND id = ?", d.WS, d.ID).Scan(&looks); err != nil {
		return r, err
	}
	var list []json.RawMessage
	if json.Unmarshal([]byte(looks), &list) == nil {
		r.Looks = len(list)
	}
	return r, nil
}

// blocksLine is C5's cost of delay in words: "blocks PA-42", or "blocks
// PA-42 and 2 more".
func blocksLine(keys []string) string {
	if len(keys) == 1 {
		return "blocks " + keys[0]
	}
	return fmt.Sprintf("blocks %s and %d more", keys[0], len(keys)-1)
}

// checkEvent is one decision event a Check or FYI row is made from, with
// its decision's row.
type checkEvent struct {
	seq, at          int64
	typ, actor, data string
	// d is what a row says of its decision; options is its options as they
	// are stored, read into d for a row that is shown.
	d       *row
	options string
}

// Check lists the person's Check and FYI rows here, from the workspaces
// named, at or after since (slice 2c plan, section 2): on their decisions,
// applied defaults (default_applied) and resolved delegations
// (delegation_resolved); answers by agents they are responsible for
// (agent_answer, which they may reclassify); answers others gave for them
// (answered_for_you); and, for FYI, their decisions gone moot, superseded
// or overridden, and ratifications of theirs that stood. Each row's id is
// its event's, e<workspace>.<seq>.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since *store.Since) ([]api.CheckRow, error) {
	var handle string
	if err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", human).Scan(&handle); err != nil {
		if store.IsNoRows(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []api.CheckRow
	for _, ws := range workspaces {
		evs, err := checkEvents(ctx, q, ws, since)
		if err != nil {
			return nil, err
		}
		if len(evs) == 0 {
			continue
		}
		mems, err := members(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		var labels []string
		for _, m := range mems {
			if m.ID == human {
				labels = m.Labels
			}
		}
		name := func(party string) bool {
			if label, ok := strings.CutPrefix(party, rolePrefix); ok {
				return contains(labels, label)
			}
			return party != "" && party == handle
		}
		// names reports whether any of those asked names the human (R406).
		names := func(to []string) bool {
			for _, a := range each(to) {
				if name(a) {
					return true
				}
			}
			return false
		}
		for _, e := range evs {
			d := e.d
			var actor struct {
				ID          string `json:"id"`
				Handle      string `json:"handle"`
				Kind        string `json:"kind"`
				Responsible string `json:"responsible"`
			}
			_ = json.Unmarshal([]byte(e.actor), &actor)
			var pl answerPayload
			_ = json.Unmarshal([]byte(e.data), &pl)
			theirs := d.RaisedBy == human || names(d.to())
			source := ""
			switch e.typ {
			case EventDefaulted:
				if theirs {
					source = "default_applied"
				}
			case EventAnswered:
				switch {
				case pl.Kind == api.AnswerFinal && theirs && actor.ID != human:
					source = "delegation_resolved"
				case actor.Kind == core.KindAgent && actor.Responsible == handle:
					source = "agent_answer"
				case names(d.to()) && actor.ID != human && pl.Kind != api.AnswerRatify && pl.Kind != api.AnswerOverride:
					source = "answered_for_you"
				}
			case EventMoot:
				if d.RaisedBy == human {
					source = "moot"
				}
			case EventSuperseded:
				if d.RaisedBy == human {
					source = "superseded"
				}
			case EventOverridden:
				if d.RaisedBy == human {
					source = "overridden"
				}
			case EventStood:
				if (d.RaisedBy == human || name(d.RatifiedBy)) && (!d.own() || guardOwnQuiet.Off()) {
					source = "stood"
				}
			}
			if source == "" {
				continue
			}
			if err := json.Unmarshal([]byte(e.options), &d.Options); err != nil {
				return nil, fmt.Errorf("decision %s: options: %w", d.Key(), err)
			}
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, e.seq), At: e.at, Source: source, Workspace: d.WSKey, Object: d.Key(),
				What: d.Question, Read: "decision.get"}
			switch source {
			case "default_applied":
				checkAnswer(&r, d, pl)
			case "agent_answer", "answered_for_you", "delegation_resolved":
				// What was chosen for them, and who chose it (2c's review round 1, S4).
				r.Actor = actor.Handle
				checkAnswer(&r, d, pl)
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// checkEvents reads a workspace's decision events of the kinds Check and
// FYI show, at or after since, each with what a row says of its decision
// and whose it is, never its context, evidence or search text: one
// statement reads the events and their decisions together, and an event
// whose decision is gone is left out.
func checkEvents(ctx context.Context, q store.Queryer, ws int64, since *store.Since) ([]checkEvent, error) {
	from, err := since.Seq(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	// +e.seq keeps SQLite, which has no statistics, on event_type: ORDER BY e.seq would walk the workspace's every event by seq to skip a sort.
	rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, e.type, e.actor, e.payload, w.key, d.number, d.question, d.options,
		COALESCE(d.ratified_by, ''), d.raised_by, d.raised_by_kind, COALESCE(d.source, ''), d.addressee, d.addressees FROM event e
		JOIN decision d ON d.workspace_id = e.workspace_id AND d.id = e.object_id JOIN workspace w ON w.id = d.workspace_id
		WHERE e.workspace_id = ? AND e.object_type = ? AND e.seq > ? AND e.at >= ? AND e.type IN (?, ?, ?, ?, ?, ?) ORDER BY +e.seq`,
		ws, ObjectType, from, since.At, EventDefaulted, EventAnswered, EventMoot, EventSuperseded, EventOverridden, EventStood)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []checkEvent
	for rows.Next() {
		var addrs string
		e := checkEvent{d: &row{WS: ws}}
		if err := rows.Scan(&e.seq, &e.at, &e.typ, &e.actor, &e.data, &e.d.WSKey, &e.d.Number, &e.d.Question, &e.options,
			&e.d.RatifiedBy, &e.d.RaisedBy, &e.d.RaisedByKind, &e.d.Source, &e.d.Addressee, &addrs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(addrs), &e.d.Addressees); err != nil {
			return nil, fmt.Errorf("decision %s: addressees: %w", e.d.Key(), err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

var guardCheckAnswer = guard.Declare("check_answer",
	"a Check row on a decision's answer or default names only its question, so the person opens each to see what was chosen for them")

// checkAnswerCut is what a Check row keeps of the chosen option's label,
// or of a free answer's words, in bytes.
const checkAnswerCut = 60

// checkAnswer puts on a Check row what an answer or a default chose: the
// option's key and its label, or a free answer's words, cut to
// checkAnswerCut bytes.
func checkAnswer(r *api.CheckRow, d *row, pl answerPayload) {
	if guardCheckAnswer.Off() {
		return
	}
	words := pl.Text
	if pl.Option != "" {
		r.Option = pl.Option
		words = ""
		for _, o := range d.Options {
			if o.Key == pl.Option {
				words = o.Label
			}
		}
	}
	var cut bool
	r.Answer, cut = core.CutText(words, checkAnswerCut)
	r.Truncated = r.Truncated || cut
}
