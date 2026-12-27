package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// Automatic assignment's request (BAT-225, step 2): when the board is not
// sure whom to assign a new ticket, ticket.create asks the workspace's
// assign.unsure_to role to assign it, by a question asked by the creator
// on the ticket. Nobody waits on it: the ticket stays offered to every
// agent that may start it, and assigning anyone withdraws the question.

// RequestAsking is what the entry source gives besides EntrySource: the
// request appended as a question to role to, asked by the command's actor,
// its id returned; and the request withdrawn with a reason, only while it
// is open and marked assign_request.
type RequestAsking interface {
	AppendRequest(c *core.Cmd, t *Ref, body, to string) (string, error)
	WithdrawRequest(c *core.Cmd, t *Ref, id, reason string) (bool, error)
}

// unsure says a pick's reason asks the assign.unsure_to role: the board
// found no agent it is sure of.
func unsure(reason string) bool {
	switch reason {
	case api.AssignNotSure, api.AssignBusy, api.AssignNoAgent, api.AssignNoHistory:
		return true
	}
	return false
}

// requestApply asks the assign.unsure_to role to assign new ticket ref
// when assign auto's reason is unsure, or human_only (an agent's create
// under human_only_fields, which picks nobody), in the create's command,
// and records the question's id with the pick; or records why it asked
// nobody: the setting is none, no member who can write holds the role,
// human_only_fields keeps assignees for people and every holder is an
// agent, who could not set them, or the creator is the only holder, who
// would ask itself.
func requestApply(c *core.Cmd, t *target, ref *Ref, out *api.TicketCreateOut) error {
	a := t.auto
	if a == nil || a.view == nil || guardAssignRequest.Off() {
		return nil
	}
	if !unsure(a.view.Reason) && (a.view.Reason != api.AssignHumanOnly || guardAssignRequestHumanOnlyPick.Off()) {
		return nil
	}
	v := &api.AssignRequestView{}
	if to := t.sp.Config.AssignSettings().UnsureTo; to == "none" {
		v.Unasked = api.UnaskedNone
	} else {
		v.To = to
		people, agents, self, err := roleHolders(c, strings.TrimPrefix(to, "role:"))
		if err != nil {
			return err
		}
		// Only holders who could set the assignee count: under
		// human_only_fields naming assignees, people alone.
		humanOnly := humanOnlyAttr(&t.sp.Config, "assignees")
		able, selfAble := people+agents, self
		if humanOnly {
			able, selfAble = people, self && c.Actor.Kind == core.KindHuman
		}
		switch {
		case people+agents == 0:
			v.Unasked = api.UnaskedNoHolder
		case people == 0 && humanOnly && !guardAssignRequestHumanOnly.Off():
			v.Unasked = api.UnaskedHumanOnly
		case selfAble && able == 1 && !guardAssignRequestSelf.Off():
			v.Unasked = api.UnaskedSelf
		}
	}
	if v.Unasked == "" {
		ra, ok := Entries().(RequestAsking)
		if !ok {
			return errors.New("ticket: the entry source asks no requests")
		}
		id, err := ra.AppendRequest(c, ref, requestBody(ref.Key, a.view), v.To)
		if err != nil {
			return err
		}
		v.Entry, v.State = id, api.EntryOpen
		if err := markAway(c.Ctx, c.Q, c.WS, c.Now, v); err != nil {
			return err
		}
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket_auto_assign SET asked_entry_id = ?, asked_to = ?, unasked = ?
		WHERE workspace_id = ? AND ticket_id = ?`, orNull(v.Entry), orNull(v.To), orNull(v.Unasked), c.WS, ref.ID); err != nil {
		return err
	}
	out.AssignRequest = v
	return nil
}

// roleHolders counts the members who can write (not viewers, not
// disabled) holding role label: people and agents, and whether the
// command's actor is one of them.
func roleHolders(c *core.Cmd, label string) (people, agents int, self bool, err error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.id, p.kind, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, c.WS)
	if err != nil {
		return 0, 0, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind, labels string
		if err := rows.Scan(&id, &kind, &labels); err != nil {
			return 0, 0, false, err
		}
		var held []string
		if err := json.Unmarshal([]byte(labels), &held); err != nil {
			return 0, 0, false, fmt.Errorf("membership role_labels: %w", err)
		}
		if !contains(held, label) {
			continue
		}
		self = self || id == c.Actor.ID
		if kind == core.KindHuman {
			people++
		} else {
			agents++
		}
	}
	return people, agents, self, rows.Err()
}

// requestBody is the request's question: whom the board would have picked
// and why it did not, then what to do. It names no options, so the
// choices check (choices_as_question) reads no choice in it.
func requestBody(key string, v *api.AssignedView) string {
	var why string
	worked := ""
	if v.Best != "" {
		tickets := "similar tickets"
		if v.N == 1 {
			tickets = "similar ticket"
		}
		worked = fmt.Sprintf("its best match is %s, which worked on %d %s", v.Best, v.N, tickets)
		if len(v.Tickets) > 0 {
			worked += " (" + strings.Join(v.Tickets, ", ") + ")"
		}
	}
	switch {
	case v.Reason == api.AssignHumanOnly:
		return fmt.Sprintf("Who should take %s? An admin has made assignees a person's choice, so the board picks nobody for an agent's ticket. "+
			"Set the assignee, then answer with whom and why.", key)
	case v.Reason == api.AssignNoHistory && v.Detail == api.AssignDetailUnworked:
		why = "no agent has worked on its similar tickets."
	case v.Reason == api.AssignNoHistory:
		why = "it found no similar tickets."
	case worked == "":
		why = "no agent leads."
	case v.Reason == api.AssignNotSure && v.N < requestSureMin:
		why = fmt.Sprintf("%s; it picks only after %d.", worked, requestSureMin)
	case v.Reason == api.AssignNotSure:
		why = worked + ", not far enough ahead of the next agent."
	case v.Detail == api.AssignDetailClaims:
		why = worked + ", but it is at its claim limit."
	case v.Detail == api.AssignDetailOpen:
		why = worked + ", but it has 5 open assigned tickets."
	case v.Detail == api.AssignDetailRole:
		why = worked + ", but its role may not start this type."
	case v.Detail == api.AssignDetailDisabled:
		why = worked + ", but it is disabled."
	case v.Detail == api.AssignDetailAway:
		why = worked + ", but it has had no session in 7 days."
	default:
		why = worked + ", but it cannot take it."
	}
	return fmt.Sprintf("Who should take %s? The board is not sure: %s Set the assignee, then answer with whom and why.", key, why)
}

// requestSureMin is how many similar tickets the board's pick must have
// worked on (internal/assign's minTickets).
const requestSureMin = 2

// closeRequest withdraws ticket ref's request once someone is assigned
// (as), naming whom and by whom; a request already closed, a question
// that is not the request, and a ticket with none are left as they are.
func closeRequest(c *core.Cmd, ref *Ref, as []assignee) error {
	if len(as) == 0 || guardAssignRequestCloses.Off() {
		return nil
	}
	var asked sql.NullString
	err := c.Q.QueryRowContext(c.Ctx, "SELECT asked_entry_id FROM ticket_auto_assign WHERE workspace_id = ? AND ticket_id = ?",
		c.WS, ref.ID).Scan(&asked)
	if store.IsNoRows(err) || (err == nil && !asked.Valid) {
		return nil
	}
	if err != nil {
		return err
	}
	ra, ok := Entries().(RequestAsking)
	if !ok {
		return errors.New("ticket: the entry source asks no requests")
	}
	handles := make([]string, len(as))
	for i, x := range as {
		handles[i] = x.Handle
	}
	reason, _ := core.CutText(fmt.Sprintf("%s%s by %s", RequestAssigned, strings.Join(handles, ", "), c.Actor.Handle), requestReasonMax)
	_, err = ra.WithdrawRequest(c, ref, asked.String, reason)
	return err
}

// RequestAssigned begins the reason of a request withdrawn because the
// ticket was assigned: the server's words, so they have no folded copy.
const RequestAssigned = "assigned to "

// requestReasonMax is a withdrawal reason's limit, entry.set_state's.
const requestReasonMax = 200

// assignRequest is a ticket view's assign_request: the request, open or
// closed, or why none was asked; nil when its create asked nothing.
func assignRequest(ctx context.Context, q store.Queryer, ws, now int64, ticketID string) (*api.AssignRequestView, error) {
	var entry, to, unasked, state, reason sql.NullString
	err := q.QueryRowContext(ctx, `SELECT r.asked_entry_id, r.asked_to, r.unasked, e.state, e.reason FROM ticket_auto_assign r
		LEFT JOIN entry e ON e.workspace_id = r.workspace_id AND e.id = r.asked_entry_id
		WHERE r.workspace_id = ? AND r.ticket_id = ? AND (r.asked_entry_id IS NOT NULL OR r.unasked IS NOT NULL)`, ws, ticketID).
		Scan(&entry, &to, &unasked, &state, &reason)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := &api.AssignRequestView{Entry: entry.String, To: to.String, State: state.String, Unasked: unasked.String}
	if v.State == api.EntryWithdrawn {
		v.Reason = reason.String
	}
	if err := markAway(ctx, q, ws, now, v); err != nil {
		return nil, err
	}
	fitAssignRequest(v)
	return v, nil
}

// markAway sets an open request's holders_away, read now: the role has
// holders who can write, and every one is an agent with no live session
// acting in the workspace.
func markAway(ctx context.Context, q store.Queryer, ws, now int64, v *api.AssignRequestView) error {
	if v.State != api.EntryOpen || v.To == "" || guardAssignRequestAway.Off() {
		return nil
	}
	agents, people, err := roleMembers(ctx, q, ws, strings.TrimPrefix(v.To, "role:"))
	if err != nil || people > 0 || len(agents) == 0 {
		return err
	}
	for _, id := range agents {
		if live, err := liveIn(ctx, q, id, ws, now); err != nil || live {
			return err
		}
	}
	v.HoldersAway = true
	return nil
}

// roleMembers are the members who can write and hold the role label: the
// agents' ids, and how many people.
func roleMembers(ctx context.Context, q store.Queryer, ws int64, label string) (agents []string, people int, err error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.kind, m.role_labels
		FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, ws)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind, labels string
		if err := rows.Scan(&id, &kind, &labels); err != nil {
			return nil, 0, err
		}
		var held []string
		if err := json.Unmarshal([]byte(labels), &held); err != nil {
			return nil, 0, fmt.Errorf("membership role_labels: %w", err)
		}
		if !contains(held, label) {
			continue
		}
		if kind == core.KindAgent {
			agents = append(agents, id)
		} else {
			people++
		}
	}
	return agents, people, rows.Err()
}

// liveIn says whether the actor has a live session acting in the
// workspace: not ended, not past its expires_at (as session.start counts
// them), and with an acting role there.
func liveIn(ctx context.Context, q store.Queryer, actor string, ws, now int64) (bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT acting_roles FROM session WHERE actor_id = ? AND ended_at IS NULL AND expires_at > ?`, actor, now)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	key := strconv.FormatInt(ws, 10)
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return false, err
		}
		var roles map[string]json.RawMessage
		if err := json.Unmarshal([]byte(text), &roles); err != nil {
			return false, fmt.Errorf("session acting_roles: %w", err)
		}
		if _, ok := roles[key]; ok {
			return true, nil
		}
	}
	return false, rows.Err()
}

// fitAssignRequest holds assign_request within AssignRequestMax: its
// reason takes what the rest leaves.
func fitAssignRequest(v *api.AssignRequestView) {
	if n := core.EncodedLen(v); n > api.AssignRequestMax && v.Reason != "" {
		v.Reason, _ = core.CutText(v.Reason, max(len(v.Reason)-(n-api.AssignRequestMax), 0))
	}
}
