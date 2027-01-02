package wait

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
	"baton/internal/store"
)

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 0, 2 and 10; ruling R62): the approval waits it owes (Approve), and the
// ticket, actor, role and external waits it owes (Unblock); what is owed to
// it; and a person's FYI rows for waits satisfied on their tickets. A
// decision or question wait shows only in its own section, whose row names
// the waits it stands for. internal/needs reads these with every source's,
// so owed.list, needs.get and the board's owed_by_me agree. Owed gives
// every row, whatever after and limit say: internal/needs merges the
// sources' rows, sorts, filters, pages and fits them.
//
// Who owes a wait is the one rule owing.go keeps (ruling 29): resolve reads
// each kind's registered OwedFor, the function the refusals, wait.list, the
// view and ticket.list's waiting_on read, and owes and owedByRole say
// whether a member or a role owes what it names.

// owedWait is an open wait with what its row shows.
type owedWait struct {
	id, ticketID, ticketKey, title, kind, target string
	condition, reason, owedBy, owedTo, createdBy string
	dueAt, createdAt                             int64
	targetKey, targetTitle                       string
}

// Owed lists the waits party p owes here (dir by: approval waits in
// Approve, ticket, actor, role and external waits in Unblock), or those
// owed to it (dir to: the waits owed to an actor, and those its tickets
// hold).
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	var out []api.OwedRow
	for _, ws := range p.Workspaces {
		waits, err := openWaits(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		if len(waits) == 0 {
			continue
		}
		mems, err := loadMembers(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		var me *member
		handles := map[string]string{}
		for _, m := range mems {
			handles[m.ID] = m.Handle
			if p.Kind == "actor" && m.ID == p.Actor {
				me = m
			}
		}
		var mine []owedWait
		if dir == api.OwedDirTo {
			if p.Kind != "actor" {
				continue
			}
			assigned, err := assignedTo(ctx, q, ws, p.Actor)
			if err != nil {
				return nil, err
			}
			for _, w := range waits {
				if w.owedTo == p.Actor || assigned[w.ticketID] {
					mine = append(mine, w)
				}
			}
		} else {
			for _, w := range waits {
				if dir == api.OwedDirMay && w.kind != KindApproval {
					continue
				}
				if w.kind != KindDecision && w.kind != KindQuestion {
					mine = append(mine, w)
				}
			}
		}
		if len(mine) == 0 {
			continue
		}
		list := make([]Wait, len(mine))
		for i, w := range mine {
			list[i] = Wait{ID: w.id, Kind: w.kind, Target: w.target, Condition: w.condition, OwedBy: w.owedBy}
		}
		named, err := resolve(ctx, q, ws, list)
		if err != nil {
			return nil, err
		}
		kinds := map[string]string{}
		for _, m := range mems {
			kinds[m.ID] = m.Kind
		}
		for _, w := range mine {
			n := named[w.id]
			switch dir {
			case api.OwedDirBy:
				if p.Kind != "role" && w.kind == KindApproval && approvalWeighInOnly(n, me) {
					// Asked their view (R406 part 4): "lead asks your
					// view", until they lean.
					row, err := leanRow(ctx, q, ws, w, n, me, handles)
					if err != nil {
						return nil, err
					}
					if row != nil {
						out = append(out, *row)
					}
					continue
				}
				if p.Kind == "role" && !owedByRole(n, p.Role) || p.Kind != "role" && !owes(n, me) {
					continue
				}
			case api.OwedDirMay:
				// R406's quiet line: an approval a person may give though
				// whoever sent the ticket for approval, or asked for the
				// arc's plan, owes it.
				if me == nil || me.Kind != core.KindHuman || owes(n, me) || !mayGive(n.May, me) ||
					approvalWeighInOnly(n, me) {
					continue
				}
			}
			r := owedRow(w, n, handles, dir)
			if dir == api.OwedDirBy && w.kind == KindApproval && me != nil && me.Kind == core.KindHuman {
				var role string
				if r.For, role = approvalFor(n, me, kinds[w.owedTo]); role != "" {
					r.OwedBy = role
				}
				// Shared with them to approve: "for you, shared by lead".
				if s := sharedAt(n, levelApprove, me); s != nil {
					r.SharedBy = s.ByHandle
				}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// leanRow is the Approve row of an approval m is asked to weigh in on,
// until they lean: nil once they have.
func leanRow(ctx context.Context, q store.Queryer, ws int64, w owedWait, n Named, m *member, handles map[string]string) (*api.OwedRow, error) {
	if guardApprovalLeanRow.Off() {
		return nil, nil
	}
	list, err := approvalLeanings(ctx, q, ws, w.id)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(list, func(l apLeaning) bool { return l.Actor == m.ID }) {
		return nil, nil
	}
	s := sharedAt(n, levelWeighIn, m)
	r := owedRow(w, n, handles, api.OwedDirBy)
	r.For, r.Lean, r.SharedBy, r.OwedBy = "you", true, s.ByHandle, s.Party
	return &r, nil
}

// approvalFor says why an approval wait member m owes is theirs (R406):
// role when owed by a role m holds, with that role as role:<label>, which
// the row names; person when m is the responsible person of the agent
// that sent it, or that asked for an arc's plan; you otherwise.
func approvalFor(n Named, m *member, moverKind string) (string, string) {
	for _, p := range n.Parties {
		if label, ok := strings.CutPrefix(p, partyRole); ok && m.holds(label) {
			return "role", p
		}
	}
	if n.AskedBy != "" {
		// An arc's plan or outcome: whoever sent it wrote or built it, and
		// says nothing of whose it is.
		if n.By.Party == m.Handle && n.AskedBy != m.Handle {
			return "person", ""
		}
		return "you", ""
	}
	if n.May != "" && n.By.Party == m.Handle && moverKind != "" && moverKind != core.KindHuman {
		return "person", ""
	}
	return "you", ""
}

// owedRow is a wait's owed row: the ticket that waits and its title, what
// it waits on in words, who added it or moved the ticket there, whom it is
// owed to, since when and when it falls due; with dir to, or on an
// approval, who owes it.
func owedRow(w owedWait, n Named, handles map[string]string, dir api.OwedDir) api.OwedRow {
	section := api.SectionUnblock
	switch w.kind {
	case KindApproval:
		section = api.SectionApprove
	case KindDecision:
		section = api.SectionDecide
	case KindQuestion:
		section = api.SectionAnswer
	}
	r := api.OwedRow{Section: section, Kind: w.kind, Ticket: w.ticketKey, Waits: []string{w.id}, Since: w.createdAt, DueAt: w.dueAt,
		Read: "wait.get"}
	if i := strings.Index(w.ticketKey, "-"); i > 0 {
		r.Workspace = w.ticketKey[:i]
	}
	r.OwedTo = handles[w.owedTo]
	switch w.kind {
	case KindApproval:
		// Who moved it here, as the wait's owed_to names them: a wait the
		// upgrade wrote for a ticket already there names them when the
		// record does, and otherwise says only how long it has waited.
		r.By, r.OwedTo = r.OwedTo, ""
		r.What, r.State = w.title, w.target
		r.Read = "ticket.get"
		// The party it waits on, in either direction. A reader tells an
		// arc's plan or outcome by arcs_approvers there, or by who asked
		// for the plan, never by the state's name.
		r.OwedBy, r.AskedBy = n.By.Party, n.AskedBy
	case KindTicket:
		r.By = handles[w.createdBy]
		if len(n.Parties) == 0 {
			// No assignee of the target can act on it: the one who asked
			// owes it until someone is assigned (ruling 29).
			r.What = fmt.Sprintf("Assign %s: %s waits on it", w.targetKey, w.ticketKey)
		} else {
			r.What = fmt.Sprintf("%s waits on %s: %s", w.ticketKey, w.targetKey, w.targetTitle)
		}
		r.Cost = "blocks " + w.ticketKey
	default:
		r.By = handles[w.createdBy]
		r.What = w.reason
		if r.What == "" {
			r.What = w.title
		}
		if w.kind == KindExternal && w.condition != "" {
			var c struct{ Ref, Event, Status string }
			if json.Unmarshal([]byte(w.condition), &c) == nil && c.Ref != "" {
				r.What = strings.TrimSpace(fmt.Sprintf("%s %s %s: %s", c.Ref, c.Event, c.Status, r.What))
			}
		}
		r.Cost = "blocks " + w.ticketKey
	}
	if dir == api.OwedDirTo {
		r.OwedBy = n.By.Party
	}
	return r
}

var guardOpenUnmet = guard.Declare("open_waits_unmet",
	"on SQLite, the open waits are looked for among the workspace's every wait")

// openWaits lists a workspace's open waits, oldest first, with their
// tickets' keys and titles, and a ticket wait's target's.
func openWaits(ctx context.Context, q store.Queryer, ws int64) ([]owedWait, error) {
	// An open wait has no event that met it (close and reopen set the two
	// together): said here, it has SQLite read these by wait_satisfied_by,
	// and not every wait the workspace ever had.
	unmet := " AND x.satisfied_by_seq IS NULL"
	if guardOpenUnmet.Off() {
		unmet = ""
	}
	rows, err := q.QueryContext(ctx, `SELECT x.id, x.ticket_id, w.key, t.number, t.title, x.kind, x.target, COALESCE(x.condition, ''),
		COALESCE(x.reason, ''), COALESCE(x.owed_by, ''), COALESCE(x.owed_to, ''), x.created_by, x.due_at, x.created_at,
		g.number, COALESCE(g.title, '')
		FROM wait x JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id
		JOIN workspace w ON w.id = x.workspace_id
		LEFT JOIN ticket g ON x.kind = 'ticket' AND g.workspace_id = x.workspace_id AND g.id = x.target
		WHERE x.workspace_id = ? AND x.state = 'open'`+unmet+` ORDER BY x.created_at, x.id`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []owedWait
	for rows.Next() {
		var w owedWait
		var key string
		var n int64
		var due, target sql.NullInt64
		if err := rows.Scan(&w.id, &w.ticketID, &key, &n, &w.title, &w.kind, &w.target, &w.condition, &w.reason, &w.owedBy, &w.owedTo,
			&w.createdBy, &due, &w.createdAt, &target, &w.targetTitle); err != nil {
			return nil, err
		}
		w.ticketKey = fmt.Sprintf("%s-%d", key, n)
		if due.Valid {
			w.dueAt = due.Int64
		}
		if target.Valid {
			w.targetKey = fmt.Sprintf("%s-%d", key, target.Int64)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// assignedTo lists the tickets of a workspace actor is assigned, by id.
func assignedTo(ctx context.Context, q store.Queryer, ws int64, actor string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT ticket_id FROM ticket_assignee WHERE workspace_id = ? AND actor_id = ?", ws, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out[t] = true
	}
	return out, rows.Err()
}

var guardFyiClosed = guard.Declare("fyi_wait_closed",
	"FYI reads only wait.satisfied, so a wait its party closes by hand (wait.closed) never reaches the assignee's FYI")

// Check lists a person's FYI rows here (slice 2c plan, section 2): waits
// satisfied on the tickets they are assigned, from the workspaces named, at
// or after since. A wait ends satisfied in one event, either wait.satisfied
// (its condition met) or wait.closed (closed by hand), so each satisfied
// ending is one row. Each row's id is its event's, e<workspace>.<seq>.
// Without words, the rows leave out what each wait waited on: a read that
// only counts them.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since *store.Since, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	closed := EventClosed
	if guardFyiClosed.Off() {
		closed = EventSatisfied
	}
	for _, ws := range workspaces {
		from, err := since.Seq(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		// +e.seq keeps SQLite, which has no statistics, on event_type: ORDER BY e.seq would walk the workspace's every event by seq to skip a sort.
		rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, e.object_id, w.key, t.number, t.title, x.kind, x.target, COALESCE(x.condition, ''),
			e.payload
			FROM event e
			JOIN wait x ON x.workspace_id = e.workspace_id AND x.id = e.object_id
			JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id
			JOIN workspace w ON w.id = e.workspace_id
			JOIN ticket_assignee a ON a.workspace_id = x.workspace_id AND a.ticket_id = x.ticket_id AND a.actor_id = ?
			WHERE e.workspace_id = ? AND e.type IN (?, ?) AND e.seq > ? AND e.at >= ? ORDER BY +e.seq`, human, ws, EventSatisfied, closed, from, since.At)
		if err != nil {
			return nil, err
		}
		var found []api.CheckRow
		var waits []Wait
		for rows.Next() {
			var seq, at, n int64
			var id, key, title, payload string
			var x Wait
			if err := rows.Scan(&seq, &at, &id, &key, &n, &title, &x.Kind, &x.Target, &x.Condition, &payload); err != nil {
				rows.Close()
				return nil, err
			}
			// An approval by review is Finished's row, never FYI's too.
			if x.Kind == KindApproval && byReview(payload) != "" && !guardFinishedNotFYI.Off() {
				continue
			}
			x.ID = id
			found = append(found, api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, seq), At: at, Source: "wait_satisfied", Workspace: key,
				Ticket: fmt.Sprintf("%s-%d", key, n), Object: id, What: title, Read: "wait.get"})
			waits = append(waits, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if words {
			if err := nameTargets(ctx, q, ws, found, waits); err != nil {
				return nil, err
			}
		}
		out = append(out, found...)
	}
	return out, nil
}

var (
	guardFinishedNotFYI = guard.Declare("finished_not_fyi",
		"an approval wait satisfied by review shows as FYI's wait_satisfied row as well as Finished's")
	guardFinishedOwed = guard.Declare("finished_owed",
		"Finished lists an approval by review to every member, not only to whoever the approval was owed to")
)

// byReview is the review a wait.satisfied payload names, "" for none.
func byReview(payload string) string {
	var p closedPayload
	if json.Unmarshal([]byte(payload), &p) != nil {
		return ""
	}
	return p.SatisfiedByReview
}

// FinishedWait is an approval wait an approval by review satisfied, owed
// to the person Finished reads it for (BAT-249).
type FinishedWait struct {
	WS       int64
	Seq, At  int64
	TicketID string
	Review   string
}

// Finished lists the approval waits a review satisfied, at or after
// since, in the workspaces named, that were owed to person human, as owed
// rows read who owes a wait (resolve): by role, by whoever sent the ticket
// for approval, or shared with them to approve. Newest first.
func Finished(ctx context.Context, q store.Queryer, human string, workspaces []int64, since *store.Since) ([]FinishedWait, error) {
	var out []FinishedWait
	for _, ws := range workspaces {
		from, err := since.Seq(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, e.payload, x.id, x.ticket_id, x.target, COALESCE(x.owed_by, '')
			FROM event e JOIN wait x ON x.workspace_id = e.workspace_id AND x.id = e.object_id
			WHERE e.workspace_id = ? AND e.type = ? AND x.kind = ? AND e.seq > ? AND e.at >= ? ORDER BY +e.seq DESC`, ws, EventSatisfied, KindApproval, from, since.At)
		if err != nil {
			return nil, err
		}
		var found []FinishedWait
		var list []Wait
		for rows.Next() {
			var f FinishedWait
			var payload string
			w := Wait{Kind: KindApproval}
			if err := rows.Scan(&f.Seq, &f.At, &payload, &w.ID, &f.TicketID, &w.Target, &w.OwedBy); err != nil {
				rows.Close()
				return nil, err
			}
			if f.Review = byReview(payload); f.Review == "" {
				continue
			}
			f.WS = ws
			found = append(found, f)
			list = append(list, w)
		}
		err = rows.Err()
		rows.Close()
		if err != nil || len(found) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		mems, err := loadMembers(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		var me *member
		for _, m := range mems {
			if m.ID == human {
				me = m
			}
		}
		named, err := resolve(ctx, q, ws, list)
		if err != nil {
			return nil, err
		}
		for i, f := range found {
			if owes(named[list[i].ID], me) || guardFinishedOwed.Off() && me != nil {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// nameTargets gives each satisfied wait's FYI row what it waited on, as
// people name it, cut to api.WaitTargetCut characters: a ticket's or a
// decision's key, a handle, role:<label>, or an external wait's reference.
// An approval wait's row and a question wait's name none: the ticket's own
// key and words say it.
func nameTargets(ctx context.Context, q store.Queryer, ws int64, rows []api.CheckRow, waits []Wait) error {
	var named []Wait
	for _, w := range waits {
		if w.Kind != KindApproval && w.Kind != KindQuestion {
			named = append(named, w)
		}
	}
	if len(named) == 0 {
		return nil
	}
	names, err := resolve(ctx, q, ws, named)
	if err != nil {
		return err
	}
	for i, w := range waits {
		if w.Kind == KindApproval || w.Kind == KindQuestion {
			continue
		}
		rows[i].Target, _ = cutRunes(nameOf(w, names[w.ID]), api.WaitTargetCut)
	}
	return nil
}

// News is what the end of a wait says to the actor it is owed to
// (BAT-240): how it ended, as needs.get's news names it, what it waited
// on, as people name it, cut to api.WaitTargetCut characters, and that in
// words.
type News struct {
	Source, Target, What string
}

// NewsOf reads the news in event typ's payload, the end of a wait of kind
// on target with an external wait's condition; name is a ticket's or
// decision's key or an actor's handle, "" for another kind.
func NewsOf(typ, payload, kind, target, condition, name string) News {
	var pl closedPayload
	_ = json.Unmarshal([]byte(payload), &pl)
	if name == "" && kind == KindRole {
		name = partyRole + target
	}
	on, n := "", News{}
	switch kind {
	case KindQuestion:
		on = "a question"
	case KindApproval:
		on = "approval in " + target
	default:
		n.Target, _ = cutRunes(nameOf(Wait{Kind: kind, Target: target, Condition: condition}, Named{Name: name}), api.WaitTargetCut)
		on = n.Target
	}
	end := ""
	switch typ {
	case EventSatisfied:
		n.Source, end = "wait_satisfied", "met"
	case EventClosed:
		n.Source, end = api.NewsWaitClosed, "closed by hand"
		if pl.Entry != "" {
			end = "closed with entry " + pl.Entry
		}
	default:
		n.Source, end = api.NewsWaitCancelled, "cancelled"
	}
	n.What = "your wait on " + on + " was " + end
	if pl.Reason != "" {
		n.What += ": " + pl.Reason
	}
	return n
}
