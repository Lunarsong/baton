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

// lapseBack is a lapsed claim's release (BAT-D50 B, a release moves it
// back to Ready): claim.reap, as the system, moves r's ticket from its
// active state back to its workflow's ready state by an edge r's holder
// may take itself (lapseInto), keeping its assignees, before it ends r. It
// moves nothing when the ticket is not active, waits on a person, or has
// no such edge, or when the edge's rules refuse the move. It returns the
// state moved to, or "".
func lapseBack(c *core.Cmd, ref *ticket.Ref, r *row) (string, error) {
	if guardLapseMoves.Off() || ref.Category != workflow.CategoryActive {
		return "", nil
	}
	if waiting, err := waitsOnPerson(c, ref.WS, ref.ID); waiting || err != nil {
		return "", err
	}
	cfg, err := config(c, ref.WS)
	if err != nil {
		return "", err
	}
	to, err := lapseInto(c, cfg, ref, r)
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
	_, err = n.AppendNote(c, moved, fmt.Sprintf(ticket.LapseNote+"%s of work; back in %s.", workTime(r), string(label)), api.EntryFields{})
	return to, err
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
