package needs

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/core"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/wait"
)

// The events an act a coordinator did for people marks as_coordinator
// (design section 2), by name, so needs imports none of their packages.
var coordinatorEvents = []any{"ticket.transitioned", "proposal.approved", "proposal.denied", "decision.answered",
	"entry.appended", "entry.state_set", "wait.cancelled", "wait.closed", evBroken}

// DoneForYouText is a Done for you row's words at most, in characters,
// before its undo (design section 10).
const DoneForYouText = 140

// CoordinatorsLine is the digest's coordinators line at most, in bytes.
const CoordinatorsLine = 200

// CoordinatorLine is the digest's line of the acts coordinators did for
// people today, since midnight UTC of now, in workspaces ids (keys by the
// same index), as "coordinators acted for people today: PA 3, PB 1"
// (design section 3); "" when they did none. Workspaces past what fits in
// CoordinatorsLine bytes are counted, as ", and 2 more".
func CoordinatorLine(ctx context.Context, q store.Queryer, ids []int64, keys []string, now int64) (string, error) {
	midnight := now - now%(24*time.Hour).Milliseconds()
	var parts []string
	for i, id := range ids {
		acts, err := coordinatorActs(ctx, q, space{id: id, key: keys[i]}, midnight)
		if err != nil {
			return "", err
		}
		if len(acts) > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", keys[i], len(acts)))
		}
	}
	const head = "coordinators acted for people today: "
	for n := len(parts); n > 0; n-- {
		line := head + strings.Join(parts[:n], ", ")
		if n < len(parts) {
			line += fmt.Sprintf(", and %d more", len(parts)-n)
		}
		if len(line) <= CoordinatorsLine {
			return line, nil
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return fmt.Sprintf("%sin %d workspaces", head, len(parts)), nil
}

// coordScan is how many marked events a read takes of a workspace.
const coordScan = 200

// coordAct is one act a coordinator did for people: its event, the
// coordinator by handle, its ticket by key, its words and its undo.
type coordAct struct {
	seq, at                         int64
	typ, actor, ticketIDs, objectID string
	ticket, key, what, undo         string
	// holder is a broken claim's holder; command names the command that
	// made the act, by the seq of its first event in the workspace's stream
	// (command_seq, or the act's own seq when it is that first event);
	// folded are the waits that command closed besides.
	holder  string
	command int64
	folded  []coordAct
	// act, to and reason are the act apart, as Finished's row gives them:
	// what it did (api.FinishedRow's act), the state a move went to, and
	// its reason or answer; option is the key of the option an answer chose.
	act, to, reason, option string
}

// actPayload holds what a marked event's payload says that a row needs.
type actPayload struct {
	AsCoordinator bool           `json:"as_coordinator"`
	Key           string         `json:"key"`
	To            string         `json:"to"`
	Reason        string         `json:"reason"`
	Option        string         `json:"option"`
	Text          string         `json:"text"`
	Fields        map[string]any `json:"fields"`
	ResultSeq     int64          `json:"result_seq"`
	// CommandSeq is the seq of the first event of the command that wrote
	// the event, on every marked event after that first.
	CommandSeq int64 `json:"command_seq"`
	// Holder is a broken claim's holder, by actor id.
	Holder struct {
		Actor string `json:"actor"`
	} `json:"holder"`
}

// coordinatorActs reads workspace s's acts done for people since since,
// newest first: the events marked as_coordinator, the mark filtered in SQL
// and confirmed on the decoded payload. An approved proposal is one act:
// its result event, the move it applied, is left out.
func coordinatorActs(ctx context.Context, q store.Queryer, s space, since int64) ([]coordAct, error) {
	args := append([]any{s.id}, coordinatorEvents...)
	args = append(args, since, core.KindAgent, `%"as_coordinator":true%`, coordScan)
	// +seq keeps SQLite on event_type, as notify's read does.
	rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, e.type, COALESCE(h.handle, ''), e.ticket_ids, e.object_id, e.payload FROM event e
		LEFT JOIN actor h ON h.id = e.actor_id
		WHERE e.workspace_id = ? AND e.type IN (?, ?, ?, ?, ?, ?, ?, ?, ?) AND e.at >= ? AND e.actor_kind = ? AND e.payload LIKE ?
		ORDER BY +e.seq DESC LIMIT ?`, args...)
	if err != nil {
		return nil, errorf("coordinator acts", err)
	}
	var acts []coordAct
	var pls []actPayload
	results := map[int64]bool{}
	for rows.Next() {
		var a coordAct
		var raw string
		if err := rows.Scan(&a.seq, &a.at, &a.typ, &a.actor, &a.ticketIDs, &a.objectID, &raw); err != nil {
			rows.Close()
			return nil, errorf("coordinator acts", err)
		}
		var p actPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			rows.Close()
			return nil, errorf("coordinator acts: "+a.typ, err)
		}
		if !p.AsCoordinator {
			continue
		}
		if a.typ == "proposal.approved" && p.ResultSeq > 0 {
			results[p.ResultSeq] = true
		}
		a.holder, a.command = p.Holder.Actor, cmp.Or(p.CommandSeq, a.seq)
		acts, pls = append(acts, a), append(pls, p)
	}
	if err := rows.Close(); err != nil {
		return nil, errorf("coordinator acts", err)
	}
	var out []coordAct
	for i, a := range acts {
		if results[a.seq] {
			continue
		}
		p := pls[i]
		if a.ticket, err = firstTicket(ctx, q, s, a.ticketIDs); err != nil {
			return nil, err
		}
		a.key, a.option = p.Key, p.Option
		if a.typ == "decision.answered" && p.Option != "" {
			if p.Option, err = optionWords(ctx, q, s.id, p.Key, p.Option); err != nil {
				return nil, err
			}
		}
		a.what, a.undo = actWords(a, p)
		a.act, a.to, a.reason = actOf(a, p)
		out = append(out, a)
	}
	return foldWaits(out), nil
}

// optionWords is option of decision key by its key and label, as
// "Option B, Gift card first", which an answer's words and reason say;
// the key alone when the decision or the option is gone.
func optionWords(ctx context.Context, q store.Queryer, ws int64, key, option string) (string, error) {
	_, num, _ := core.SplitDecisionKey(key)
	var opts string
	err := q.QueryRowContext(ctx, "SELECT options FROM decision WHERE workspace_id = ? AND number = ?", ws, num).Scan(&opts)
	if store.IsNoRows(err) {
		return option, nil
	}
	if err != nil {
		return "", errorf("coordinator acts: "+key, err)
	}
	var os []struct{ Key, Label string }
	if json.Unmarshal([]byte(opts), &os) == nil {
		if i := slices.IndexFunc(os, func(o struct{ Key, Label string }) bool { return o.Key == option }); i >= 0 {
			return "Option " + os[i].Key + ", " + strings.Join(strings.Fields(os[i].Label), " "), nil
		}
	}
	return option, nil
}

// foldWaits makes one command one act (the 02 Dec ruling): a wait a
// command closed beside its other act, as a drop cancels the approval
// wait, folds into that act, whose owers it adds.
func foldWaits(acts []coordAct) []coordAct {
	isWait := func(a coordAct) bool { return strings.HasPrefix(a.typ, "wait.") }
	host := map[int64]int{}
	var out []coordAct
	for _, a := range acts {
		if isWait(a) {
			continue
		}
		if _, ok := host[a.command]; !ok {
			host[a.command] = len(out)
		}
		out = append(out, a)
	}
	folded := false
	for _, a := range acts {
		if !isWait(a) {
			continue
		}
		if i, ok := host[a.command]; ok {
			out[i].folded = append(out[i].folded, a)
		} else {
			out, folded = append(out, a), true
		}
	}
	if folded {
		slices.SortFunc(out, func(x, y coordAct) int { return cmp.Compare(y.seq, x.seq) })
	}
	return out
}

// actWords is an act's words, at most DoneForYouText characters, and its
// undo (design section 3): Restore for a drop, Reopen for Won't fix,
// Override for an answer, and the ticket for the rest.
func actWords(a coordAct, p actPayload) (string, string) {
	on := a.ticket
	var what, undo string
	switch a.typ {
	case "ticket.transitioned":
		on, undo = p.Key, "ticket"
		what = fmt.Sprintf("%s moved %s to %s", a.actor, p.Key, p.To)
		switch {
		case p.Fields["wont_fix_reason"] != nil:
			undo = "reopen"
			if r, ok := p.Fields["wont_fix_reason"].(string); ok && p.Reason == "" {
				p.Reason = r
			}
		case p.To == "dropped":
			what, undo = fmt.Sprintf("%s dropped %s", a.actor, p.Key), "restore"
		}
	case "proposal.approved":
		what, undo = fmt.Sprintf("%s approved %s", a.actor, p.Key), "ticket"
	case "proposal.denied":
		what, undo = fmt.Sprintf("%s denied %s", a.actor, p.Key), "ticket"
	case "decision.answered":
		what, undo = fmt.Sprintf("%s answered %s", a.actor, p.Key), "override"
		if p.Reason = p.Option; p.Reason == "" {
			p.Reason = p.Text
		}
	case "entry.appended", "entry.state_set":
		what, undo = fmt.Sprintf("%s answered a question on %s", a.actor, on), "ticket"
	case "wait.cancelled":
		what, undo = fmt.Sprintf("%s cancelled a wait on %s", a.actor, on), "ticket"
	case "wait.closed":
		what, undo = fmt.Sprintf("%s closed a wait on %s", a.actor, on), "ticket"
	case evBroken:
		what, undo = fmt.Sprintf("%s broke the claim on %s", a.actor, on), "ticket"
	}
	if p.Reason != "" {
		what += ": " + strings.Join(strings.Fields(p.Reason), " ")
	}
	return cutChars(what, DoneForYouText), undo
}

// cutChars cuts s to at most n characters, ending it in "…" when it cuts.
func cutChars(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + core.Ellipsis
}

// owedTo reports whether act a, in workspace s, was owed by person me
// (design section 3; the 02 Dec ruling): a decision addressed to them or
// to a role they hold (parties); a proposal they could have approved; a
// wait the act, or its command, closed or satisfied that they owed; a
// claim they held; or a ticket they are an assignee of, or that sits in a
// project they are an assignee of.
func owedTo(ctx context.Context, q store.Queryer, a coordAct, s space, me *core.Actor, parties []string) (bool, error) {
	if a.typ == evBroken && a.holder != "" && a.holder == me.ID {
		return true, nil
	}
	for _, f := range a.folded {
		if ok, err := owedTo(ctx, q, f, s, me, parties); err != nil || ok {
			return ok, err
		}
	}
	switch {
	case a.typ == "decision.answered":
		// A decision addressed to any_human is no one person's: as for a
		// wait owed by any_human, the admins alone see the answer.
		return addressed(ctx, q, s.id, a.key, slices.DeleteFunc(slices.Clone(parties), func(p string) bool { return p == core.AudienceAnyHuman }))
	case strings.HasPrefix(a.typ, "proposal."):
		if ok, err := proposal.Approver(ctx, q, me, s.id, s.key, a.key); err != nil || ok {
			return ok, err
		}
	case a.typ == "ticket.transitioned" || strings.HasPrefix(a.typ, "wait."):
		if ok, err := wait.ClosedOwedBy(ctx, q, s.id, a.seq, a.objectID, parties); err != nil || ok {
			return ok, err
		}
	}
	var ids []string
	if err := json.Unmarshal([]byte(a.ticketIDs), &ids); err != nil {
		return false, errorf("coordinator acts", err)
	}
	for _, id := range ids {
		project, err := projectOf(ctx, q, s.id, id)
		if err != nil {
			return false, err
		}
		for _, t := range []string{id, project} {
			if t == "" {
				continue
			}
			var one int
			err := q.QueryRowContext(ctx, `SELECT 1 FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?`, s.id, t, me.ID).Scan(&one)
			if err == nil {
				return true, nil
			}
			if !store.IsNoRows(err) {
				return false, errorf("coordinator acts", err)
			}
		}
	}
	return false, nil
}

// projectOf is the project ticket id sits in, by id: the arc at the top of
// its parents, or "" when it has none.
func projectOf(ctx context.Context, q store.Queryer, ws int64, id string) (string, error) {
	top := ""
	for range 8 {
		var parent sql.NullString
		err := q.QueryRowContext(ctx, `SELECT parent_id FROM ticket WHERE workspace_id = ? AND id = ?`, ws, id).Scan(&parent)
		if store.IsNoRows(err) || err == nil && !parent.Valid {
			break
		}
		if err != nil {
			return "", errorf("coordinator acts: project", err)
		}
		id, top = parent.String, parent.String
	}
	return top, nil
}

// actOf is act a apart, as Finished's row gives it: what it did, the
// state a move went to, and its reason, or the option or text an answer
// gave, its spaces folded.
func actOf(a coordAct, p actPayload) (act, to, reason string) {
	reason = p.Reason
	switch a.typ {
	case "ticket.transitioned":
		to, act = p.To, "moved"
		switch {
		case p.Fields["wont_fix_reason"] != nil:
			act = "wont_fix"
			if r, ok := p.Fields["wont_fix_reason"].(string); ok && reason == "" {
				reason = r
			}
		case p.To == "dropped":
			act = "dropped"
		}
	case "proposal.approved":
		act = "proposal_approved"
	case "proposal.denied":
		act = "proposal_denied"
	case "decision.answered":
		act = "answered"
		if reason = p.Option; reason == "" {
			reason = p.Text
		}
	case "entry.appended", "entry.state_set":
		act = "question_answered"
	case "wait.cancelled":
		act = "wait_cancelled"
	case "wait.closed":
		act = "wait_closed"
	case evBroken:
		act = "claim_broken"
	}
	return act, to, strings.Join(strings.Fields(reason), " ")
}

// youAct is an act a coordinator did for a person, in workspace s.
type youAct struct {
	s space
	a coordAct
}

// actsFor are the acts coordinators did for person me since since (design
// section 3; the L2 rulings, parts 3 and 4), newest first in each
// workspace: in the workspaces where me is an admin, every act; elsewhere
// those owed by me. Finished lists them; FYI leaves out an agent's answer
// one of them is.
func actsFor(ctx context.Context, q store.Queryer, me *core.Actor, spaces []space, since int64) ([]youAct, error) {
	var out []youAct
	for _, s := range spaces {
		acts, err := coordinatorActs(ctx, q, s, since)
		if err != nil || len(acts) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		var access string
		if err := q.QueryRowContext(ctx, `SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?`, s.id, me.ID).Scan(&access); err != nil && !store.IsNoRows(err) {
			return nil, errorf("done for you", err)
		}
		var parties []string
		if access != "admin" {
			if parties, err = partiesOf(ctx, q, me, s.id); err != nil {
				return nil, err
			}
		}
		for _, a := range acts {
			if access != "admin" {
				owed, err := owedTo(ctx, q, a, s, me, parties)
				if err != nil {
					return nil, err
				}
				if !owed {
					continue
				}
			}
			out = append(out, youAct{s: s, a: a})
		}
	}
	return out, nil
}
