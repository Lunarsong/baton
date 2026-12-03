package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"baton/internal/guard"
	"baton/internal/store"
)

// GroupArcs is the group of the arcs' integration check.
const GroupArcs = "arcs"

var guardArcOffBoard = guard.Declare("arc_off_board",
	"the arcs' integration check passes a board.get whose cards hold an arc")

// arcTypeDefault is the arc type's name when a config has no arc_type (R36;
// workflow.ArcTypeDefault, which check may not import).
const arcTypeDefault = "arc"

// Board reads one workspace's board.get, as a caller's client sends it,
// and returns its cards' keys.
type Board func(ctx context.Context, ws string) ([]string, error)

// ArcOffBoard is arc_off_board (arcs plan, section 3; R221, R258): no arc
// is among any workspace's board.get cards. A read leaves no row to audit,
// so the check reads the board through board, the caller's client, and
// runs where a server answers: the soak, the integration run and the
// tests' walks, not baton audit verify. An arc is a ticket of its
// workspace's arc type, which no write changes once filed (a type change
// into or out of it is refused, and arc_type_in_use keeps the name), so a
// board read after q's snapshot judges the snapshot's arcs.
func ArcOffBoard(board Board) Check {
	return Check{Name: "an arc among a workspace's board.get cards (arc_off_board)", Group: GroupArcs,
		Run: func(ctx context.Context, q store.Queryer) error { return arcOffBoard(ctx, q, board) }}
}

func arcOffBoard(ctx context.Context, q store.Queryer, board Board) error {
	if guardArcOffBoard.Off() {
		return nil
	}
	type space struct {
		id       int64
		key, typ string
	}
	rows, err := q.QueryContext(ctx, "SELECT id, key, config FROM workspace ORDER BY key")
	if err != nil {
		return err
	}
	var spaces []space
	for rows.Next() {
		var s space
		var raw string
		if err := rows.Scan(&s.id, &s.key, &raw); err != nil {
			rows.Close()
			return err
		}
		var cfg struct {
			ArcType string `json:"arc_type"`
		}
		if json.Unmarshal([]byte(raw), &cfg) != nil {
			continue // the config replay reports a config that does not decode
		}
		s.typ = cfg.ArcType
		if s.typ == "" {
			s.typ = arcTypeDefault
		}
		spaces = append(spaces, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var bad []error
	for _, s := range spaces {
		arcs, err := arcKeys(ctx, q, s.id, s.key, s.typ)
		if err != nil {
			return err
		}
		if len(arcs) == 0 {
			continue
		}
		cards, err := board(ctx, s.key)
		if err != nil {
			return fmt.Errorf("board.get %s: %w", s.key, err)
		}
		for _, k := range cards {
			if arcs[k] && len(bad) < 20 {
				bad = append(bad, fmt.Errorf("%s, an arc, is among %s's board.get cards", k, s.key))
			}
		}
	}
	return errors.Join(bad...)
}

// GroupDocs is the group of the documents' integration check.
const GroupDocs = "docs"

var guardDocOffBoard = guard.Declare("doc_off_board",
	"the documents' integration check passes a board.get or ready list that holds a document, or a claim on one")

// designTypeDefault is the design type's name when a config has no
// design_type (workflow.DesignTypeDefault, which check may not import).
const designTypeDefault = "design"

// DocOffBoard is doc_off_board (design-docs plan, section 3; R316 A): no
// document, a ticket of its workspace's design type, is among any
// workspace's board.get cards or the ready list ready reads, the caller's
// ticket.list ready_for=me, and no claim, of any state, names one. As
// arc_off_board does, it reads through the caller's client, so it runs
// where a server answers. A ready list is its caller's own: another
// caller's is judged by a check that caller's client runs.
func DocOffBoard(board, ready Board) Check {
	return Check{Name: "a document among a workspace's board.get cards or ready list, or claimed (doc_off_board)", Group: GroupDocs,
		Run: func(ctx context.Context, q store.Queryer) error { return docOffBoard(ctx, q, board, ready) }}
}

func docOffBoard(ctx context.Context, q store.Queryer, board, ready Board) error {
	if guardDocOffBoard.Off() {
		return nil
	}
	type space struct {
		id       int64
		key, typ string
	}
	rows, err := q.QueryContext(ctx, "SELECT id, key, config FROM workspace ORDER BY key")
	if err != nil {
		return err
	}
	var spaces []space
	for rows.Next() {
		var s space
		var raw string
		if err := rows.Scan(&s.id, &s.key, &raw); err != nil {
			rows.Close()
			return err
		}
		var cfg struct {
			DesignType string `json:"design_type"`
		}
		if json.Unmarshal([]byte(raw), &cfg) != nil {
			continue // the config replay reports a config that does not decode
		}
		s.typ = cfg.DesignType
		if s.typ == "" {
			s.typ = designTypeDefault
		}
		spaces = append(spaces, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var bad []error
	note := func(err error) {
		if len(bad) < 20 {
			bad = append(bad, err)
		}
	}
	for _, s := range spaces {
		docs, err := arcKeys(ctx, q, s.id, s.key, s.typ)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			continue
		}
		claimed, err := claimedKeys(ctx, q, s.id, s.key, s.typ)
		if err != nil {
			return err
		}
		for _, k := range claimed {
			note(fmt.Errorf("%s, a document, is claimed", k))
		}
		for _, read := range []struct {
			name string
			list Board
		}{{"board.get cards", board}, {"ready list", ready}} {
			keys, err := read.list(ctx, s.key)
			if err != nil {
				return fmt.Errorf("%s's %s: %w", s.key, read.name, err)
			}
			for _, k := range keys {
				if docs[k] {
					note(fmt.Errorf("%s, a document, is among %s's %s", k, s.key, read.name))
				}
			}
		}
	}
	return errors.Join(bad...)
}

// claimedKeys is the keys of a workspace's tickets of type typ that a
// claim, of any state, names.
func claimedKeys(ctx context.Context, q store.Queryer, ws int64, wsKey, typ string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT t.number FROM claim c JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		WHERE c.workspace_id = ? AND t.type = ? ORDER BY t.number`, ws, typ)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, wsKey+"-"+strconv.FormatInt(n, 10))
	}
	return out, rows.Err()
}

// arcKeys is the keys of a workspace's tickets of type typ: its arc type
// for arc_off_board, its design type for doc_off_board.
func arcKeys(ctx context.Context, q store.Queryer, ws int64, wsKey, typ string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND type = ?", ws, typ)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[wsKey+"-"+strconv.FormatInt(n, 10)] = true
	}
	return out, rows.Err()
}
