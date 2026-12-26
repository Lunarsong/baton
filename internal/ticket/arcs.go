package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// agentShapes says agent a makes an arc's Shape this itself, past the
// move's human_only guard (BAT-D32, the owner's answer: "We want to allow
// agents make the moves"): the workspace's agents_may_shape is on, the
// ticket is an arc moving from idea to to-shape in the arc workflow in
// force, and a's connection holds the arcs permission at edit or
// edit and approve, as a person needs edit for it (arcMove). Every other
// human-only move stays a person's.
func agentShapes(a *core.Actor, cfg *workflow.Config, tk *row, to string) bool {
	if a.Kind != core.KindAgent || tk.Type != cfg.ArcType() {
		return false
	}
	if !cfg.AgentsShape() && !guardAgentsShapeSwitch.Off() {
		return false
	}
	if (tk.State != workflow.ShapeFrom || to != workflow.ShapeTo) && !guardAgentsShapeMoveOnly.Off() {
		return false
	}
	return guardAgentsShapeLevel.Off() || contains(a.Scopes, registry.Arcs.String()) || contains(a.Scopes, registry.ArcsApprove.String())
}

// arcMove refuses an arc's move that the caller's arcs permission does
// not reach (arcs plan, section 4; BAT-D41, BAT-D44): a human-only move
// needs a person at edit, and the move out of a state the arcs approvers
// approve, a plan's approval or an outcome's acceptance, a person at edit
// on the web or an agent at edit and approve (guard arcs_agent_approve).
// An agent's human-only move is refused human_only before this runs, and
// a person's from a CLI session here. Which moves these are comes from the
// arc workflow's shape, not its labels: for a person, workflow's
// ArcMoveNeedsEdit, the rule a proposal of the move is approved by; for
// an agent, humanOnly, false for a Shape this agentShapes lets it make.
func arcMove(c *core.Cmd, cfg *workflow.Config, tk *row, to string, humanOnly bool) error {
	if tk.Type != cfg.ArcType() || guardArcsAgentApprove.Off() {
		return nil
	}
	what := fmt.Sprintf("Moving %s to %s", tk.key(c.WSKey), cfg.StateLabel(to))
	if c.Actor.Kind != core.KindHuman {
		if arcMoveHeld(cfg, c.Actor, tk.State, humanOnly) {
			return nil
		}
		return arcsRefusal(c, what, "approve")
	}
	if !cfg.ArcMoveNeedsEdit(tk.Type, tk.State, to) {
		return nil
	}
	if err := c.RequireHuman(what); err != nil {
		return err
	}
	if ok, err := arcsAtEdit(c); ok || err != nil {
		return err
	}
	return arcsRefusal(c, what, core.ArcsEdit)
}

// arcMoveHeld is arcMove for an agent a and an arc in from: only a move
// out of a state the arcs approvers approve needs the arcs permission at
// approve, and one still human-only no level opens.
func arcMoveHeld(cfg *workflow.Config, a *core.Actor, from string, humanOnly bool) bool {
	s, _ := cfg.StateByName(from)
	return !humanOnly && (guardArcsAgentApprove.Off() || s.Approvers != workflow.ApproversArcs || contains(a.Scopes, registry.ArcsApprove.String()))
}

// arcsAtEdit says the caller, a person, may make an arc's human-only move:
// an admin, or a member whose arcs permission is edit.
func arcsAtEdit(c *core.Cmd) (bool, error) {
	p, err := personIn(c.Ctx, c.Q, c.WS, c.Actor.ID)
	return p.edit, err
}

// standing is what a person may move in a workspace: whether they are at
// arcs edit, and the role labels they hold.
type standing struct {
	edit  bool
	roles []string
}

// personIn is person's standing in workspace ws, none for one who left it.
func personIn(ctx context.Context, q store.Queryer, ws int64, person string) (standing, error) {
	var access, arcs, labels string
	err := q.QueryRowContext(ctx, "SELECT access, arcs, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, person).
		Scan(&access, &arcs, &labels)
	if err != nil {
		if store.IsNoRows(err) {
			err = nil
		}
		return standing{}, err
	}
	p := standing{edit: access == "admin" || arcs == core.ArcsEdit}
	return p, json.Unmarshal([]byte(labels), &p.roles)
}

// arcApproval reports a move out of an arc's approval state, a plan's
// approval or an outcome's acceptance, or a move back from it. It needs
// no claim, neither the lease nor requires_claim (R221; guard
// arc_approval_unclaimed): the arc's planner may be holding the arc, and
// approving is not doing its work. arcMove has let only a person at edit
// or an agent at edit and approve make it.
func arcApproval(cfg *workflow.Config, tk *row) bool {
	if tk.Type != cfg.ArcType() || guardArcApprovalUnclaimed.Off() {
		return false
	}
	from, _ := cfg.StateByName(tk.State)
	return from.Approvers == workflow.ApproversArcs
}

// openChildren lists, by key, the open direct children of an arc whose
// move to `to` needs them closed (arcs plan, section 3: the move into
// Checking needs no open child; guard children_open): a move into a state
// with an edge into a done state, or into a done state itself, found from
// the arc workflow's shape. A child is open while its state, in its own
// workflow, is neither done nor closed.
func openChildren(c *core.Cmd, sp *space, tk *row, to string) ([]string, error) {
	cfg := &sp.Config
	if tk.Type != cfg.ArcType() || guardChildrenOpen.Off() || !needsChildrenClosed(cfg, to) {
		return nil, nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT number, type, state FROM ticket WHERE workspace_id = ? AND parent_id = ? ORDER BY number",
		c.WS, tk.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n int64
		var typ, state string
		if err := rows.Scan(&n, &typ, &state); err != nil {
			return nil, err
		}
		if cat := categoryOf(sp.forType(typ), state); cat != workflow.CategoryDone && cat != workflow.CategoryClosed {
			out = append(out, c.WSKey+"-"+strconv.FormatInt(n, 10))
		}
	}
	return out, rows.Err()
}

// needsChildrenClosed reports a state of the arc workflow that is done,
// or has an edge into a done state.
func needsChildrenClosed(cfg *workflow.Config, to string) bool {
	if categoryOf(cfg, to) == workflow.CategoryDone {
		return true
	}
	for _, e := range cfg.Workflow.Transitions {
		if slices.Contains(e.From, to) && categoryOf(cfg, e.To) == workflow.CategoryDone {
			return true
		}
	}
	return false
}

// childrenOpenRefusal is 409 children_open, reported alone: the arc's
// open children, at most maxChildrenListed of them with their count, and
// a fix_call listing them all.
func childrenOpenRefusal(wsKey, key, to string, open []string) *problem.Problem {
	listed := open
	if len(listed) > maxChildrenListed {
		listed = listed[:maxChildrenListed]
	}
	verb := "are"
	if len(open) == 1 {
		verb = "is"
	}
	p := problem.New(problem.CodeChildrenOpen,
		fmt.Sprintf("Moving %s to %s needs its children closed; %d %s open: %s.", key, to, len(open), verb, strings.Join(listed, ", ")), "").
		With("children", listed).With("open", len(open))
	p.FixCall = &problem.FixCall{Method: http.MethodGet, Path: "/v1/workspaces/" + wsKey + "/tickets?parent=" + key}
	return p
}

// maxChildrenListed bounds the children a children_open refusal names.
const maxChildrenListed = 10

// arcsRefusal is 403 arcs_permission_required, naming the level the move
// needs, edit or approve (an agent's edit and approve), and the people at
// edit, who may make it.
func arcsRefusal(c *core.Cmd, what, need string) error {
	words := map[string]string{core.ArcsEdit: "edit", "approve": "edit and approve"}
	p := problem.New(problem.CodeArcsPermissionRequired,
		fmt.Sprintf("%s needs the arcs permission at %s; %s does not have it.", what, words[need], c.Actor.Handle), "").
		With("needed", need)
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit})
	p.WhoCan = &who
	return c.Refuse(p)
}

// NearestArc is the key of the nearest arc above a ticket, computed on
// read from its parent links (arcs plan, ruling 8), or "" when no arc is
// above it. An arc's own nearest arc is the one above it, so a smaller
// arc follows the arc it sits in. An arc is a ticket of the config's arc
// type, closed or not. A key of another workspace, or of no ticket, is
// 404 not_found.
func NearestArc(ctx context.Context, q store.Queryer, ws int64, key string) (string, error) {
	var wsKey, raw string
	if err := q.QueryRowContext(ctx, "SELECT key, config FROM workspace WHERE id = ?", ws).Scan(&wsKey, &raw); err != nil {
		return "", err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return "", fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(key, wsKey+"-"), 10, 64)
	if err != nil || !strings.HasPrefix(key, wsKey+"-") {
		return "", problem.NotFound(key)
	}
	var parent sql.NullString
	if err := q.QueryRowContext(ctx, "SELECT parent_id FROM ticket WHERE workspace_id = ? AND number = ?", ws, n).Scan(&parent); err != nil {
		if store.IsNoRows(err) {
			return "", problem.NotFound(key)
		}
		return "", err
	}
	// Parent links never cycle (2c refuses one); the walk is bounded all
	// the same, so a damaged link cannot hold the read.
	for steps := 0; parent.Valid && parent.String != "" && steps < maxArcWalk; steps++ {
		var typ string
		var number int64
		id := parent.String
		if err := q.QueryRowContext(ctx, "SELECT type, number, parent_id FROM ticket WHERE workspace_id = ? AND id = ?", ws, id).
			Scan(&typ, &number, &parent); err != nil {
			return "", err
		}
		if typ == cfg.ArcType() {
			return wsKey + "-" + strconv.FormatInt(number, 10), nil
		}
	}
	return "", nil
}

// checkArcType refuses a type change into or out of the arc type (422
// invalid_reference on type): an arc moves in the arc workflow and other
// tickets in the config's, so the change would leave the ticket in a
// state its new workflow may not have (arcs B1-G11).
func checkArcType(cfg *workflow.Config, from, to string) *problem.Problem {
	arc := cfg.ArcType()
	if (from == arc) == (to == arc) {
		return nil
	}
	p := problem.InvalidReference(fmt.Sprintf("A ticket's type does not change to or from %s: an arc moves in the arc workflow, and other tickets in the config's.", arc),
		"Create the ticket with the type you want, and close this one.")
	p.Field = "type"
	return p
}

// maxArcWalk bounds NearestArc's walk up the parent links.
const maxArcWalk = 100

// ArcTree is a workspace's parent links as one read takes them, so a read
// over many tickets walks NearestArc in memory (R232): every arc and every
// ticket with children, by id. A walk up from any ticket passes through
// tickets with children alone, so the tree answers for any ticket whose
// parent is known.
type ArcTree struct {
	wsKey   string
	arcType string
	byID    map[string]arcNode
	byKey   map[string]string // id, by key
}

// arcNode is what the tree keeps of a ticket.
type arcNode struct {
	key, typ, state, parent string
	number                  int64
}

// ReadArcTree reads ws's ArcTree once; arcType is the config's arc type.
func ReadArcTree(ctx context.Context, q store.Queryer, ws int64, arcType string) (*ArcTree, error) {
	return readArcTree(ctx, q, ws, arcType, "")
}

// readArcTree is ReadArcTree, with also, a further OR on which tickets the
// tree takes beside its own.
func readArcTree(ctx context.Context, q store.Queryer, ws int64, arcType, also string) (*ArcTree, error) {
	var wsKey string
	if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&wsKey); err != nil {
		return nil, err
	}
	return arcTreeOf(ctx, q, ws, wsKey, arcType, also)
}

// arcTreeOf is readArcTree of a workspace whose key the caller has read.
func arcTreeOf(ctx context.Context, q store.Queryer, ws int64, wsKey, arcType, also string) (*ArcTree, error) {
	t := &ArcTree{wsKey: wsKey, arcType: arcType, byID: map[string]arcNode{}, byKey: map[string]string{}}
	return t, t.read(ctx, q, `SELECT id, number, type, state, parent_id FROM ticket WHERE workspace_id = ? AND (type = ?
		OR id IN (SELECT parent_id FROM ticket WHERE workspace_id = ? AND parent_id IS NOT NULL)`+also+`)`, ws, arcType, ws)
}

// readArcsAbove reads the part of ws's ArcTree that Above needs for
// tickets with these parents, by id: the parents and the tickets above
// each, up to its nearest arc. It reads those rows alone, in one
// statement however many the parents and however high the walk; UNION
// takes a ticket once, so a damaged link that cycles ends the read.
func readArcsAbove(ctx context.Context, q store.Queryer, ws int64, wsKey, arcType string, parents []string) (*ArcTree, error) {
	t := &ArcTree{wsKey: wsKey, arcType: arcType, byID: map[string]arcNode{}, byKey: map[string]string{}}
	if len(parents) == 0 {
		return t, nil
	}
	return t, t.read(ctx, q, `WITH RECURSIVE up (id, number, type, state, parent_id) AS (
			SELECT id, number, type, state, parent_id FROM ticket WHERE workspace_id = ? AND id IN (`+placeholders(len(parents))+`)
			UNION SELECT t.id, t.number, t.type, t.state, t.parent_id FROM up JOIN ticket t ON t.workspace_id = ? AND t.id = up.parent_id WHERE up.type <> ?)
		SELECT id, number, type, state, parent_id FROM up`, append(append([]any{ws}, toAny(parents)...), ws, arcType)...)
}

// read adds query's tickets to the tree: id, number, type, state and
// parent_id.
func (t *ArcTree) read(ctx context.Context, q store.Queryer, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n arcNode
		var parent sql.NullString
		if err := rows.Scan(&id, &n.number, &n.typ, &n.state, &parent); err != nil {
			return err
		}
		n.key, n.parent = t.wsKey+"-"+strconv.FormatInt(n.number, 10), parent.String
		t.byID[id], t.byKey[n.key] = n, id
	}
	return rows.Err()
}

// Above is NearestArc of a ticket whose parent is the ticket with id
// parent ("" for none): the key of the first arc up from parent, itself
// included, or "".
func (t *ArcTree) Above(parent string) string {
	for steps := 0; parent != "" && steps < maxArcWalk; steps++ {
		n, ok := t.byID[parent]
		if !ok {
			return ""
		}
		if n.typ == t.arcType {
			return n.key
		}
		parent = n.parent
	}
	return ""
}

// Nearest is NearestArc of key, a ticket in the tree (an arc, or a ticket
// with children); ok is false for any other key.
func (t *ArcTree) Nearest(key string) (arc string, ok bool) {
	id, ok := t.byKey[key]
	if !ok {
		return "", false
	}
	return t.Above(t.byID[id].parent), true
}

// Arcs is the keys of the tree's arcs, in ticket number order.
func (t *ArcTree) Arcs() []string {
	var nodes []arcNode
	for _, n := range t.byID {
		if n.typ == t.arcType {
			nodes = append(nodes, n)
		}
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].number < nodes[j].number })
	keys := make([]string, len(nodes))
	for i, n := range nodes {
		keys[i] = n.key
	}
	return keys
}

// Holders is the ids of the tickets whose children have arc as their
// nearest arc, in id order: the arc itself and the tickets with children
// under it, short of another arc. A key that is no arc of the tree has
// none.
func (t *ArcTree) Holders(arc string) []string {
	var ids []string
	for id := range t.byID {
		if t.Above(id) == arc {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// Arc is the id and state of the arc with key; ok is false when key is no
// arc.
func (t *ArcTree) Arc(key string) (id, state string, ok bool) {
	id, ok = t.byKey[key]
	if !ok || t.byID[id].typ != t.arcType {
		return "", "", false
	}
	return id, t.byID[id].state, true
}

// parsePlace reads ticket.transition's place, which its pattern has
// checked as now:<one or two digits>, next or later (R218): the section,
// and Now's rank from 1. A rank outside 1 to api.ArcPlaceRankMax, or with
// a leading zero, gets the schema's refusal, 400 validation_failed on
// place.
func parsePlace(place string) (section string, rank int, err error) {
	digits, ok := strings.CutPrefix(place, "now:")
	if !ok {
		return place, 0, nil
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < 1 || n > api.ArcPlaceRankMax || strconv.Itoa(n) != digits {
		return "", 0, problem.Validation("place", fmt.Sprintf(
			"The request does not match the operation's schema: place: now:%s is not a rank in Now, which runs from now:1 to now:%d.", digits, api.ArcPlaceRankMax))
	}
	return "now", n, nil
}
