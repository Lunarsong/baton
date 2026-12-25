package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// space is a workspace as the ticket operations read it: its key, its config
// and the sequence number of its latest committed event.
type space struct {
	ID            int64
	Key           string
	Config        workflow.Config
	ConfigVersion int64
	EventSeq      int64
	// base is the config as stored, before withArc gave Config the arc
	// workflow; nil until then.
	base *workflow.Config
}

// loadSpace reads a workspace and parses its config.
func loadSpace(ctx context.Context, q store.Queryer, ws int64) (*space, error) {
	sp := &space{ID: ws}
	var cfg string
	err := q.QueryRowContext(ctx, "SELECT key, config, config_version, event_seq FROM workspace WHERE id = ?", ws).
		Scan(&sp.Key, &cfg, &sp.ConfigVersion, &sp.EventSeq)
	if err != nil {
		return nil, fmt.Errorf("workspace %d: %w", ws, err)
	}
	if err := json.Unmarshal([]byte(cfg), &sp.Config); err != nil {
		return nil, fmt.Errorf("workspace %s: config: %w", sp.Key, err)
	}
	return sp, nil
}

// withArc gives a ticket of the config's arc type the arc workflow, so
// every read of the space's workflow for it, its moves, states and
// categories, reads that one (arcs plan, section 3; ruling 9).
func (sp *space) withArc(typ string) {
	if sp.base == nil {
		base := sp.Config
		sp.base = &base
	}
	sp.Config = *sp.base.ForType(typ)
}

// forType is the config a ticket of type typ reads, the stored config's
// whatever withArc gave the space.
func (sp *space) forType(typ string) *workflow.Config {
	if sp.base != nil {
		return sp.base.ForType(typ)
	}
	return sp.Config.ForType(typ)
}

// InStates is the condition on ticket t that its state is of one of the
// categories given in its own workflow, the arc type's in the arc
// workflow and every other type's in the config's (R221), with its
// arguments; "" when neither workflow has such a state. A state name the
// two share is judged by the ticket's own workflow. A document, of the
// design type, never holds: it is off every list a category reads (R316
// A, R327).
func InStates(cfg *workflow.Config, cats ...string) (string, []any) {
	return inStates(cfg, statesIn(cfg, cats...), statesIn(cfg.ForType(cfg.ArcType()), cats...))
}

// inStates is InStates of the states named, own the ticket workflow's and
// arcs the arc workflow's.
func inStates(cfg *workflow.Config, own, arcs []string) (string, []any) {
	arc := cfg.ArcType()
	sides := []struct {
		cond   string
		types  []any
		states []string
	}{{"t.type <> ?", []any{arc}, own}, {"t.type = ?", []any{arc}, arcs}}
	if !guardStatesLeaveDocs.Off() {
		sides[0].cond, sides[0].types = "t.type NOT IN (?, ?)", []any{arc, cfg.DesignType()}
	}
	var conds []string
	var args []any
	for _, side := range sides {
		if len(side.states) == 0 {
			continue
		}
		conds = append(conds, "("+side.cond+" AND t.state IN ("+placeholders(len(side.states))+"))")
		args = append(args, side.types...)
		for _, s := range side.states {
			args = append(args, s)
		}
	}
	if len(conds) == 0 {
		return "", nil
	}
	return "(" + strings.Join(conds, " OR ") + ")", args
}

// category returns a state's category, or "" for a state the config no
// longer has.
func (sp *space) category(state string) string {
	s, ok := sp.Config.StateByName(state)
	if !ok {
		return ""
	}
	return s.Category
}

// assignee is an actor a ticket is assigned to.
type assignee struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
}

// row is one ticket with its labels and assignees.
type row struct {
	ID             string
	WS             int64
	Number         int64
	Type           string
	Title          string
	State          string
	Priority       string
	Fields         map[string]any
	StateEnteredAt int64
	UpdatedSeq     int64
	// StateEnteredSeq is the event that moved the ticket into its state;
	// UnsummarisedSince and UnsummarisedSeq the first change its summary
	// does not reflect (0 when none). All three are outside the version
	// (E3; slice 2a plan, section 3).
	StateEnteredSeq   int64
	UnsummarisedSince int64
	UnsummarisedSeq   int64
	// SelfReviewedSeq is the move a person confirmed past review_by_other,
	// until a later move passes it on a READY review (0 when none); outside
	// the version.
	SelfReviewedSeq int64
	Version         int64
	CreatedAt       int64
	UpdatedAt       int64
	// ParentID is the ticket's parent, of the same workspace, by its id;
	// "" for none. It is under the version (E3; slice 2c plan, section 3).
	ParentID string
	// Labels are sorted; Assignees are sorted by handle.
	Labels    []string
	Assignees []assignee
}

// Key returns the ticket's key: the workspace key, "-", the number.
func (r *row) key(wsKey string) string { return wsKey + "-" + strconv.FormatInt(r.Number, 10) }

func (r *row) assigneeHandles() []string {
	out := make([]string, 0, len(r.Assignees))
	for _, a := range r.Assignees {
		out = append(out, a.Handle)
	}
	return out
}

func (r *row) assigneeIDs() []string {
	out := make([]string, 0, len(r.Assignees))
	for _, a := range r.Assignees {
		out = append(out, a.ID)
	}
	return out
}

const rowColumns = `t.id, t.workspace_id, t.number, t.type, t.title, t.state, t.priority, t.fields, t.state_entered_at,
	t.updated_seq, t.version, t.created_at, t.updated_at, t.state_entered_seq, COALESCE(t.unsummarised_since, 0),
	COALESCE(t.unsummarised_seq, 0), COALESCE(t.parent_id, ''), t.self_reviewed_seq`

func scanRow(sc interface{ Scan(...any) error }, extra ...any) (*row, error) {
	r := &row{}
	var fields string
	dest := append([]any{&r.ID, &r.WS, &r.Number, &r.Type, &r.Title, &r.State, &r.Priority, &fields, &r.StateEnteredAt,
		&r.UpdatedSeq, &r.Version, &r.CreatedAt, &r.UpdatedAt, &r.StateEnteredSeq, &r.UnsummarisedSince, &r.UnsummarisedSeq, &r.ParentID, &r.SelfReviewedSeq}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(fields), &r.Fields); err != nil {
		return nil, fmt.Errorf("ticket %s: fields: %w", r.ID, err)
	}
	if r.Fields == nil {
		r.Fields = map[string]any{}
	}
	return r, nil
}

// loadByNumber reads a ticket by its number in a workspace whose key is
// prefix, with its labels and assignees. An unknown number, or a prefix
// that is not the workspace's key (R246), is 404 not_found, worded as the
// unknown key core's locate stage answers, so they cannot be told apart.
func loadByNumber(ctx context.Context, q store.Queryer, ws int64, prefix string, number int64, key string) (*row, error) {
	r, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+` FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND t.number = ? AND w.key = ?`, ws, number, prefix))
	if store.IsNoRows(err) {
		return nil, problem.NotFound("Ticket " + key)
	}
	if err != nil {
		return nil, err
	}
	if err := attach(ctx, q, ws, []*row{r}); err != nil {
		return nil, err
	}
	return r, nil
}

// loadByKey reads the ticket a key names in the workspace the command or
// read located; a key naming another workspace is not found there (R246).
func loadByKey(ctx context.Context, q store.Queryer, ws int64, key string) (*row, error) {
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok {
		return nil, problem.NotFound("Ticket " + key)
	}
	return loadByNumber(ctx, q, ws, prefix, number, key)
}

// attach reads the labels and assignees of rows, all in workspace ws.
func attach(ctx context.Context, q store.Queryer, ws int64, rows []*row) error {
	if len(rows) == 0 {
		return nil
	}
	byID := make(map[string]*row, len(rows))
	ids := make([]any, 0, len(rows)+1)
	ids = append(ids, ws)
	for _, r := range rows {
		byID[r.ID] = r
		ids = append(ids, r.ID)
	}
	in := placeholders(len(rows))
	lr, err := q.QueryContext(ctx, "SELECT ticket_id, label FROM ticket_label WHERE workspace_id = ? AND ticket_id IN ("+in+")", ids...)
	if err != nil {
		return err
	}
	for lr.Next() {
		var id, label string
		if err := lr.Scan(&id, &label); err != nil {
			lr.Close()
			return err
		}
		if r := byID[id]; r != nil {
			r.Labels = append(r.Labels, label)
		}
	}
	lr.Close()
	if err := lr.Err(); err != nil {
		return err
	}
	ar, err := q.QueryContext(ctx, `SELECT a.ticket_id, p.id, p.handle FROM ticket_assignee a JOIN actor p ON p.id = a.actor_id
		WHERE a.workspace_id = ? AND a.ticket_id IN (`+in+")", ids...)
	if err != nil {
		return err
	}
	for ar.Next() {
		var id string
		var a assignee
		if err := ar.Scan(&id, &a.ID, &a.Handle); err != nil {
			ar.Close()
			return err
		}
		if r := byID[id]; r != nil {
			r.Assignees = append(r.Assignees, a)
		}
	}
	ar.Close()
	if err := ar.Err(); err != nil {
		return err
	}
	for _, r := range rows {
		sortRow(r)
	}
	return nil
}

func sortRow(r *row) {
	sort.Strings(r.Labels)
	sort.Slice(r.Assignees, func(i, j int) bool { return r.Assignees[i].Handle < r.Assignees[j].Handle })
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// heldRoles returns the role labels an actor acts with in a workspace:
// an agent session's acting role, or every label of a human's membership.
func heldRoles(ctx context.Context, q store.Queryer, a *core.Actor, ws int64) ([]string, error) {
	if a == nil || a.IsSystem() {
		return nil, nil
	}
	if a.Kind != core.KindHuman {
		if r := a.Roles[ws]; r != "" {
			return []string{r}, nil
		}
		return nil, nil
	}
	var labels string
	err := q.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&labels)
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

// isWeb reports whether the actor passes the human-only floor: a human in a
// web session (I14).
func isWeb(a *core.Actor) bool {
	return a != nil && a.Kind == core.KindHuman && a.Cred == core.CredWebSession
}

// mover describes the actor to the workflow evaluator.
func mover(ctx context.Context, q store.Queryer, a *core.Actor, ws int64) (workflow.Mover, error) {
	roles, err := heldRoles(ctx, q, a, ws)
	if err != nil {
		return workflow.Mover{}, err
	}
	m := workflow.Mover{Roles: roles, Web: isWeb(a)}
	if a != nil {
		m.Handle, m.Kind = a.Handle, a.Kind
	}
	return m, nil
}

// evalTicket is what the evaluator needs of a ticket.
func evalTicket(wsKey string, r *row) workflow.Ticket {
	return workflow.Ticket{Key: r.key(wsKey), State: r.State, Type: r.Type, Fields: r.Fields}
}

// members resolves handles to the actors that are members of a
// workspace, by handle. Handles that name no member are left out.
func members(ctx context.Context, q store.Queryer, ws int64, handles []string) (map[string]assignee, error) {
	out := map[string]assignee{}
	if len(handles) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, h := range handles {
		args = append(args, h)
	}
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.handle FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.handle IN (`+placeholders(len(handles))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a assignee
		if err := rows.Scan(&a.ID, &a.Handle); err != nil {
			return nil, err
		}
		out[a.Handle] = a
	}
	return out, rows.Err()
}

// memberHandles lists every member's handle in a workspace, for a "did you
// mean".
func memberHandles(ctx context.Context, q store.Queryer, ws int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.handle FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? ORDER BY p.handle`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
