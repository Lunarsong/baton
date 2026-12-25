package claim

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"unicode"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardLapseMoves = guard.Declare("lapse_moves",
		"a claim that lapsed leaves its ticket in its active state, though the workflow has an edge back to its ready state")
	guardLapseWaits = guard.Declare("lapse_waits",
		"a claim that lapsed moves its ticket back to ready, and a stranded Check row is made, while the ticket waits on a person's decision, question or approval")
	guardLapseWaitsHours = guard.Declare("lapse_waits_hours",
		"a claim that lapsed moves its ticket back to ready at once, though the workspace's quiet hours are not over (BAT-D121)")
	guardLapseReturns = guard.Declare("lapse_returns",
		"a quiet ticket stays in its active state for good once its claim lapsed: no reaper's tick moves it back when its hours are over")
	guardLapseFrees = guard.Declare("lapse_frees",
		"an agent stopped at an idle limit is refused the ticket its claim lapsed on, while it waits quiet for that agent")
)

// personWaits are the wait kinds a person owes: a ticket with one open is
// waiting on that person, not stranded.
var personWaits = []any{"decision", "question", "approval"}

// waitsOnPerson says whether ticket ticketID has an open decision,
// question or approval wait.
func waitsOnPerson(c *core.Cmd, ws int64, ticketID string) (bool, error) {
	if guardLapseWaits.Off() {
		return false, nil
	}
	var n int
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'
		AND kind IN (?, ?, ?)`, append([]any{ws, ticketID}, personWaits...)...).Scan(&n)
	return n > 0, err
}

// lapseTo is the ready state a lapse of r moves r's ticket ref back to
// (BAT-D50 B, a release moves it back to Ready): by an edge r's holder may
// take itself (lapseInto); "" when the ticket is not active, waits on a
// person, or has no such edge.
func lapseTo(c *core.Cmd, cfg *workflow.Config, ref *ticket.Ref, r *row) (string, error) {
	if guardLapseMoves.Off() || ref.Category != workflow.CategoryActive {
		return "", nil
	}
	if waiting, err := waitsOnPerson(c, ref.WS, ref.ID); waiting || err != nil {
		return "", err
	}
	return lapseInto(c, cfg, ref, r)
}

// lapseBack is a lapsed claim's release: claim.reap, as the system, moves
// r's ticket back into lapseTo's state, keeping its assignees, with a note
// that says how long r's holder worked and, after a wait, how long it was
// quiet (BAT-D121). It moves nothing when the edge's rules refuse the
// move. It returns the state moved to, or "".
func lapseBack(c *core.Cmd, cfg *workflow.Config, ref *ticket.Ref, r *row, quiet string) (string, error) {
	to, err := lapseTo(c, cfg, ref, r)
	if to == "" || err != nil {
		return "", err
	}
	if _, err := ticket.Move(c, ref.Key, to, ref.Version, nil); err != nil {
		var p *problem.Problem
		if errors.As(err, &p) {
			return "", nil
		}
		return "", err
	}
	n, ok := ticket.Entries().(ticket.NoteAppending)
	if !ok {
		return to, nil
	}
	moved, err := ticket.LoadRef(c, ref.Key)
	if err != nil {
		return "", err
	}
	label := []rune(cfg.ForType(ref.Type).StateLabel(to))
	label[0] = unicode.ToUpper(label[0])
	_, err = n.AppendNote(c, moved, fmt.Sprintf(ticket.LapseNote+"%s of work%s; back in %s.", workTime(r), quiet, string(label)), api.EntryFields{})
	return to, err
}

// returnQuiet moves back to ready the ticket of a claim that lapsed before,
// once its quiet hours are over at the command's time (BAT-D121): judged
// under the lock, so an agent that took the ticket, wrote on it or handed
// it off first keeps it where it is. Its claim.returned is addressed to
// the claim's agent, who lost the ticket. It returns the state moved to,
// or "".
func returnQuiet(c *core.Cmd, cfg *workflow.Config, ref *ticket.Ref, r *row) (string, error) {
	quiet, err := ticket.QuietOf(c.Ctx, c.Q, ref.WS, []string{ref.ID}, c.Now)
	if err != nil {
		return "", err
	}
	q := quiet[ref.ID]
	if q == nil || q.Claim != r.ID || !q.Lapsed || c.Now < q.Due(cfg) {
		return "", nil
	}
	words := ""
	if d := (c.Now - q.Since) / 1000; d >= 60 {
		words = ", then quiet for " + spanWords(d)
	}
	to, err := lapseBack(c, cfg, ref, r, words)
	if to == "" || err != nil {
		return "", err
	}
	var audience []string
	if !r.Human {
		audience = []string{core.AudienceActor + r.ActorID}
	}
	_, err = c.Emit(core.EventIn{Stream: ref.WS, Type: EventReturned, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version,
		TicketIDs: []string{ref.ID}, Payload: returnedPayload{Claim: r.ID, Ticket: ref.Key, Session: r.SessionID, Actor: r.ActorID,
			MovedTo: to, QuietSince: q.Since}, Audience: audience})
	return to, err
}

// returnedPayload is claim.returned's payload: the ticket of a lapsed
// claim went back to MovedTo, quiet since QuietSince.
type returnedPayload struct {
	Claim      string `json:"claim"`
	Ticket     string `json:"ticket"`
	Session    string `json:"session"`
	Actor      string `json:"actor"`
	MovedTo    string `json:"moved_to"`
	QuietSince int64  `json:"quiet_since"`
}

// afterLapse is the run of a new claim by the caller on ticket ref, given
// the run rn that runOf found: a new one when an idle limit would refuse
// the claim and the caller's own last claim lapsed on a ticket that waits
// to go back to ready. The move back frees the agent as a change by
// someone else; while the ticket waits in its place, the claim that Baton
// tells its agent to take must not be refused (BAT-D121).
func afterLapse(c *core.Cmd, cfg *workflow.Config, ref *ticket.Ref, rn run) (run, error) {
	if rn.idle == "" || guardLapseFrees.Off() {
		return rn, nil
	}
	last, err := rowsWhere(c.Ctx, c.Q, `c.workspace_id = ? AND c.ticket_id = ? ORDER BY c.taken_at DESC, c.id DESC LIMIT 1`, ref.WS, ref.ID)
	if err != nil || len(last) == 0 || last[0].ActorID != c.Actor.ID {
		return rn, err
	}
	r := &last[0]
	lapsed := r.State == StateExpired
	if r.State == StateActive && !r.live(c.Now) {
		state, _ := deathOf(r, c.Now)
		lapsed = state == StateExpired
	}
	if !lapsed {
		return rn, nil
	}
	to, err := lapseTo(c, cfg, ref, r)
	if to == "" || err != nil {
		return rn, err
	}
	return run{started: c.Now, active: c.Now}, nil
}

// lapseInto is the ready state a lapse moves ref from its state into: by
// the first edge of its type's workflow, in their order, that is not a
// person's alone and that r's holder may take itself, the edge's
// allowed_roles naming one of its roles; "" when there is none (BAT-247).
// The system makes the move, and would pass any role.
func lapseInto(c *core.Cmd, cfg *workflow.Config, ref *ticket.Ref, r *row) (string, error) {
	own := cfg.ForType(ref.Type)
	var held []string
	for _, e := range own.Workflow.Transitions {
		if e.Guards.HumanOnly || e.To == ref.State || !slices.Contains(e.From, ref.State) {
			continue
		}
		if s, ok := own.StateByName(e.To); !ok || s.Category != workflow.CategoryReady {
			continue
		}
		if len(e.Guards.AllowedRoles) > 0 {
			if held == nil {
				var err error
				if held, err = holderRoles(c, r); err != nil {
					return "", err
				}
			}
			if !slices.ContainsFunc(e.Guards.AllowedRoles, func(role string) bool { return slices.Contains(held, role) }) {
				continue
			}
		}
		return e.To, nil
	}
	return "", nil
}

// holderRoles are the roles r's holder moves with: an agent its acting
// role when it took r, a person all its role labels.
func holderRoles(c *core.Cmd, r *row) ([]string, error) {
	if !r.Human {
		return []string{r.Role}, nil
	}
	var labels string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?`, r.WS, r.ActorID).Scan(&labels)
	if store.IsNoRows(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	held := []string{}
	if err := json.Unmarshal([]byte(labels), &held); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	return held, nil
}

// workTime is how long r's holder worked under it, from its taking to its
// last renewal, in words: "40 minutes", "2 h 5 min".
func workTime(r *row) string {
	ms := r.ExpiresAt - r.TTLS*1000 - r.TakenAt
	m := max(ms/60000, 0)
	switch {
	case m < 1:
		return "less than a minute"
	case m == 1:
		return "1 minute"
	case m < 60:
		return fmt.Sprintf("%d minutes", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}
