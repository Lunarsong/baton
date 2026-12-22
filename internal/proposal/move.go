package proposal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// A ticket.transition proposal (BAT-42, R244): an agent refused a move
// along a human-only edge proposes it, for a person to approve. ticket's
// proposed check (internal/ticket) judges the move when it is proposed;
// these read what its line, its staleness and its place need, by SQL, as
// itemVersion reads an item: the proposal package does not import the
// ticket package.

// ticketFacts are what a move's proposal reads of its ticket.
type ticketFacts struct {
	State, Title, Type string
	Version            int64
}

// ticketAt reads the ticket key in the workspace ws (key wsKey). A ticket
// the workspace does not hold is no rows.
func ticketAt(ctx context.Context, q store.Queryer, ws int64, wsKey, key string) (ticketFacts, error) {
	var f ticketFacts
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok || prefix != wsKey {
		return f, sql.ErrNoRows
	}
	err := q.QueryRowContext(ctx, "SELECT state, title, type, version FROM ticket WHERE workspace_id = ? AND number = ?", ws, number).
		Scan(&f.State, &f.Title, &f.Type, &f.Version)
	return f, err
}

// configOf reads the workspace's config.
func configOf(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d config: %w", ws, err)
	}
	return &cfg, nil
}

// moveEdge is the edge a move of the ticket key to the state to is made
// along now, as proposal.create stores it for the move's proposal (R251):
// the state the ticket stands in, and the roles its edge to the target
// names. A ticket the workspace does not hold, or a move along no edge,
// names none; proposal.create refuses both before it stores anything.
// The edge is the ticket's own type's workflow's (R221): an arc's is the
// arc workflow's (BAT-137).
func moveEdge(ctx context.Context, q store.Queryer, ws int64, wsKey, key, to string) (string, []string, error) {
	f, err := ticketAt(ctx, q, ws, wsKey, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	cfg, err := configOf(ctx, q, ws)
	if err != nil {
		return "", nil, err
	}
	if e := cfg.ForType(f.Type).Edge(f.State, to); e != nil {
		return f.State, e.Guards.AllowedRoles, nil
	}
	return f.State, nil, nil
}

// mayMakeMove reports whether person actor may make the move a
// ticket.transition proposal r proposes, as far as its edge's roles go
// (R246): when the edge it was made along named roles, only a holder of
// one. The edge is the one the proposal stored, never the ticket's state
// now (R251), so an approved move stays shut to a member without the
// role.
func mayMakeMove(ctx context.Context, q store.Queryer, r *row, actor string) (bool, error) {
	if len(r.MoveRoles) == 0 {
		return true, nil
	}
	held, err := roleLabels(ctx, q, r.WS, actor)
	return holdsMoveRole(r, held), err
}

// holdsMoveRole says held names one of the roles r's stored edge does.
func holdsMoveRole(r *row, held []string) bool {
	return slices.ContainsFunc(held, func(h string) bool { return slices.Contains(r.MoveRoles, h) })
}

// roleLabels are the roles actor holds in workspace ws, none when it is no
// member.
func roleLabels(ctx context.Context, q store.Queryer, ws int64, actor string) ([]string, error) {
	var labels string
	err := q.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actor).Scan(&labels)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var held []string
	if err := json.Unmarshal([]byte(labels), &held); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	return held, nil
}

var guardProposalArcEdit = guard.Declare("proposal_arc_edit",
	"a person below the arcs permission's edit level may approve an arc's move that needs edit, so an agent's Shape this is owed by someone who may not make it")

// mayMakeArcMove reports whether person actor may make the arc's move a
// ticket.transition proposal r proposes, as far as the arcs permission
// goes (BAT-141): a move that needs edit (workflow's ArcMoveNeedsEdit),
// from the state the proposal stored, needs an admin or a member at edit,
// as the approval's own move refuses anyone else. So an agent's Shape
// this is owed, counted and shown only to a person who may shape it.
func mayMakeArcMove(ctx context.Context, q store.Queryer, r *row, actor string) (bool, error) {
	if guardProposalArcEdit.Off() {
		return true, nil
	}
	f, err := ticketAt(ctx, q, r.WS, r.WSKey, r.Params["key"])
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil || d.move == nil {
		return false, err
	}
	cfg, err := configOf(ctx, q, r.WS)
	if err != nil {
		return false, err
	}
	from := r.MoveFrom
	if from == "" {
		from = f.State
	}
	if !cfg.ArcMoveNeedsEdit(f.Type, from, d.move.To) {
		return true, nil
	}
	return arcsEditor(ctx, q, r.WS, actor)
}

// moveLine says what a move's proposal does: "Move PA-19 from backlog to
// Won't fix", each state by its display name in the ticket's own type's
// workflow (its label, else its key; R31, BAT-137), read when the
// proposal is read; "Move PA-19 to Won't fix" when the workspace holds the
// ticket no longer, or the ticket has changed since the version expected
// (approved, say), so its state is no longer the one the move leaves.
func moveLine(ctx context.Context, q store.Queryer, ws int64, wsKey, key, to string, expected *int64) (string, error) {
	cfg, err := configOf(ctx, q, ws)
	if err != nil {
		return "", err
	}
	f, err := ticketAt(ctx, q, ws, wsKey, key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	name := cfg.ForType(f.Type).StateLabel
	if err != nil || expected == nil || f.Version != *expected {
		return fmt.Sprintf("Move %s to %s", key, name(to)), nil
	}
	return fmt.Sprintf("Move %s from %s to %s", key, name(f.State), name(to)), nil
}

// moveTitle is the title of the ticket a move's proposal moves; "" for any
// other proposal, or a ticket the workspace holds no longer.
func moveTitle(ctx context.Context, q store.Queryer, r *row) (string, error) {
	if r.Operation != "ticket.transition" {
		return "", nil
	}
	f, err := ticketAt(ctx, q, r.WS, r.WSKey, r.Params["key"])
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return f.Title, err
}

// owedMove is a move's proposal among needs.get's rows, by its number,
// filled in words once the rows' query is closed.
type owedMove struct {
	number                                   int64
	wsKey, reason, params, body, from, roles string
}

// row is the proposal as its line and its stored edge read it.
func (m owedMove) row(ws int64) (*row, error) {
	r := &row{WS: ws, WSKey: m.wsKey, Number: m.number, Operation: "ticket.transition", Body: m.body, MoveFrom: m.from}
	if err := json.Unmarshal([]byte(m.params), &r.Params); err != nil {
		return nil, fmt.Errorf("proposal %s params: %w", r.Key(), err)
	}
	if err := json.Unmarshal([]byte(m.roles), &r.MoveRoles); err != nil {
		return nil, fmt.Errorf("proposal %s move_roles: %w", r.Key(), err)
	}
	return r, nil
}

// fill says the move on its row as the proposal's line does, then its
// reason ("Move PA-19 from backlog to Won't fix: Duplicate of PA-12"), and
// gives the row its ticket's title. The row carries no separate reason,
// since its what says it (R304), so the row fits its 360 bytes whole.
func (m owedMove) fill(ctx context.Context, q store.Queryer, r *row, out *api.OwedRow) error {
	line, err := whatLine(ctx, q, r)
	if err != nil {
		return err
	}
	out.What, out.Reason = line+": "+m.reason, ""
	out.Title, err = moveTitle(ctx, q, r)
	return err
}

// arcsMove is many arcs' moves in one command (BAT-231): a person at the
// arcs permission's edit level reads and approves its proposal, as an
// arc's human-only move needs one (ticket arcMove), and unticks moves by
// naming them in skip.
const arcsMove = "arcs.move"

// arcsLine says what an arcs.move proposal does in the web's words, an
// arc being a project there: "Move 3 projects: PA-4 to To shape, PA-5 to
// To shape, PA-9 to Dropped", each state by its label in the arc
// workflow. It names the first arcsNamed moves and counts the rest ("and
// 19 more"), so the line heads a page and a Waiting on you row in a few lines
// whatever the batch; the page's list names every move.
func arcsLine(ctx context.Context, q store.Queryer, ws int64, b *api.ArcsMoveBody) (string, error) {
	cfg, err := configOf(ctx, q, ws)
	if err != nil {
		return "", err
	}
	name := cfg.ForType(cfg.ArcType()).StateLabel
	shown := b.Moves[:min(len(b.Moves), arcsNamed)]
	parts := make([]string, len(shown))
	for i, m := range shown {
		parts[i] = m.Key + " to " + name(m.To)
	}
	n := fmt.Sprintf("%d projects", len(b.Moves))
	if len(b.Moves) == 1 {
		n = "1 project"
	}
	line := "Move " + n + ": " + strings.Join(parts, ", ")
	if more := len(b.Moves) - len(shown); more > 0 {
		line += fmt.Sprintf(" and %d more", more)
	}
	return line, nil
}

// arcsNamed is how many moves an arcs.move proposal's line names.
const arcsNamed = 3

// arcsStale reports an arcs.move proposal whose every arc has moved since
// the version its move expects, or left the workspace: approving it would
// apply nothing.
func arcsStale(ctx context.Context, q store.Queryer, ws int64, wsKey string, b *api.ArcsMoveBody) (bool, error) {
	for _, m := range b.Moves {
		f, err := ticketAt(ctx, q, ws, wsKey, m.Key)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, err
		}
		if f.Version == m.ExpectedVersion {
			return false, nil
		}
	}
	return true, nil
}

// arcsOf is an arcs.move proposal's moves as its approver reads them;
// none for any other proposal.
func arcsOf(ctx context.Context, q store.Queryer, r *row) ([]api.ProposalArc, error) {
	if r.Operation != arcsMove {
		return nil, nil
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return nil, err
	}
	cfg, err := configOf(ctx, q, r.WS)
	if err != nil {
		return nil, err
	}
	name := cfg.ForType(cfg.ArcType()).StateLabel
	kept := map[string]api.ArcMoveOutcome{}
	if r.Outcome != "" {
		var os []api.ArcMoveOutcome
		if err := json.Unmarshal([]byte(r.Outcome), &os); err != nil {
			return nil, fmt.Errorf("proposal %s outcome: %w", r.Key(), err)
		}
		for _, o := range os {
			kept[o.Key] = o
		}
	}
	out := make([]api.ProposalArc, len(d.arcs.Moves))
	for i, m := range d.arcs.Moves {
		f, err := ticketAt(ctx, q, r.WS, r.WSKey, m.Key)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		a := api.ProposalArc{Key: m.Key, Title: cutRunes(f.Title, 120), To: name(m.To)}
		switch o, ok := kept[m.Key]; {
		case ok:
			// Approved: what the approval did, from the state it found.
			a.Outcome, a.Code, a.Detail = o.Outcome, o.Code, o.Detail
			if o.From != "" {
				a.From = name(o.From)
			}
		case r.State != StatePending:
			a.From = name(f.State)
		default:
			a.Moved = f.Version != m.ExpectedVersion
			if !a.Moved {
				a.From = name(f.State)
			}
		}
		out[i] = a
	}
	return out, nil
}

// cutRunes cuts s to n characters, the last an ellipsis.
func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
