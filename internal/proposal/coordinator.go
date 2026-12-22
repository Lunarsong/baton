package proposal

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardCoordProposalPower = guard.Declare("coord_proposal_power",
		"a coordinator approves or denies a proposal while the workspace's proposals power is off")
	guardCoordAdminOps = guard.Declare("coord_admin_ops",
		"a coordinator approves or denies a proposal of an operation beyond the five the proposals power opens, an admin operation among them")
	guardCoordOwnWork = guard.Declare("coord_own_work",
		"a coordinator approves its own proposal while the workspace's own_work power is off")
	guardCoordInstanceOffer = guard.Declare("coord_instance_offer",
		"an agent holding Admin is offered the approval of an instance operation's proposal (may_approve, an Approve row), which its approval is then refused")
)

// opensApproval says a coordinator, or an agent holding Admin, may approve
// a proposal of operation spec at all: one of a workspace's, never one of
// the instance's (a connection's, agent.create), which only a person
// approves. The approval asks it (coordinatorApproves), and so does each
// offer of one: coordinatorMayApprove and an agent's rows (approverRows).
func opensApproval(spec *registry.Spec) bool { return spec.Stream.Named() }

// unopened is the proposable operations opensApproval refuses, by name.
var unopened = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, s := range api.Specs() {
		if s.Proposable && !opensApproval(&s) {
			out[s.Name] = true
		}
	}
	return out
})

// offersNoApproval says no agent is offered the approval of a proposal of
// op, though it may read and deny it.
func offersNoApproval(op string) bool { return unopened()[op] && !guardCoordInstanceOffer.Off() }

// adminSpans reports whether agent a holds Admin in every workspace
// proposal r spans, as canApprove asks of a person admin: a connection's
// proposal spans the workspaces the connection lists, any other its own.
// A proposal of a connection that is gone spans none.
func adminSpans(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	ids := []int64{r.WS}
	switch {
	case r.Operation == "connection.add" && r.Body != "":
		d, err := decodeStored(r.Operation, r.Body)
		if err != nil {
			return false, err
		}
		if ids, err = workspaceIDs(ctx, q, d.connAdd.Workspaces); err != nil {
			return false, err
		}
	case r.Operation == "connection.update" && r.Params["id"] != "":
		m, err := connectionByID(ctx, q, r.Params["id"])
		if err != nil || m == nil {
			return false, err
		}
		ids = m.Workspaces
	}
	for _, id := range ids {
		if !a.HoldsAdmin(id) {
			return false, nil
		}
	}
	return len(ids) > 0, nil
}

// coordOps are the operations whose proposals the proposals power opens
// to a coordinator (design section 5). An admin operation's proposal is
// never among them: it needs Admin, which being a coordinator never gives.
var coordOps = []string{"ticket.transition", arcsMove, "item.update", docSave, focusChange}

// coordinatorReads reports, refusing and recording nothing, whether agent
// a is a coordinator of r's workspace that may read and deny r, and
// approve it where opensApproval passes: its operation is one of coordOps
// and the proposals power is on there. A
// move's proposal is then approved as the move itself: its own power
// (workflow.EdgePower), approvalForward and role are the move's own checks.
func coordinatorReads(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	return (&known{}).reads(ctx, q, a, r)
}

func (k *known) reads(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	// An agent holding Admin there reads and denies what an admin may
	// (BAT-D48 B), whatever the setting says: the five operations, and
	// every operation it may call itself, never an Operator one. It
	// approves those of them that opensApproval passes.
	if core.MayActFor(a, r.WS, nil, "") && (slices.Contains(coordOps, r.Operation) || adminOpened()[r.Operation]) {
		return adminSpans(ctx, q, a, r)
	}
	if a.Kind != core.KindAgent || (!slices.Contains(coordOps, r.Operation) && !guardCoordAdminOps.Off()) {
		return false, nil
	}
	cfg, err := k.config(ctx, q, r.WS)
	if err != nil {
		return false, err
	}
	if !cfg.Coordinators.Named() {
		return false, nil
	}
	if guardCoordProposalPower.Off() {
		return core.MayActFor(a, r.WS, poweredOn{*cfg}, workflow.PowerProposals), nil
	}
	return core.MayActFor(a, r.WS, *cfg, workflow.PowerProposals), nil
}

// adminOpened is the operations an agent holding Admin calls
// (core.AdminAgentOpens), by name.
var adminOpened = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, s := range api.Specs() {
		if core.AdminAgentOpens(&s) {
			out[s.Name] = true
		}
	}
	return out
})

// poweredOn is a config read with every power on: the guard case of
// coord_proposal_power.
type poweredOn struct{ workflow.Config }

func (poweredOn) PowerOn(string) bool { return true }

// coordinatorApproves is coordinatorReads at an approval, for the
// command's operation spec: a coordinator approves the five operations'
// proposals of its workspace while proposals is on. It opens nothing for
// an instance operation (opensApproval).
func coordinatorApproves(c *core.Cmd, spec *registry.Spec) (bool, error) {
	if !opensApproval(spec) || c.Actor.Kind != core.KindAgent {
		return false, nil
	}
	return coordinatorReads(c.Ctx, c.Q, c.Actor, &row{WS: c.WS, Operation: spec.Name})
}

// coordinatorActs opens the approval or deny of r for the coordinator,
// marking the act as_coordinator. Its own proposal needs own_work too
// (D44 B); with own_work off it is 403 own_work, naming who may approve.
func coordinatorActs(c *core.Cmd, r *row) error {
	cfg, err := configInForce(c.Ctx, c.Q, c.WS, c.WSKey)
	if err != nil {
		return err
	}
	if r.ProposedBy == c.Actor.ID && !guardCoordOwnWork.Off() && !c.ActsForPeople(cfg, workflow.PowerOwnWork) {
		p := problem.New(problem.CodeOwnWork, fmt.Sprintf("%s is %s's own proposal, and the workspace's own_work power is off, so a coordinator does not approve its own work.", r.Key(), c.Actor.Handle), "")
		who := whoCanApprove(c, r)
		p.WhoCan = &who
		return c.Refuse(p)
	}
	if !c.ActsForPeople(cfg, workflow.PowerProposals) && guardCoordProposalPower.Off() {
		c.ActsForPeople(poweredOn{cfg}, workflow.PowerProposals)
	}
	return nil
}

// coordinatorMayApprove is takes for the connection a acts through: what
// mayApprove says of a coordinator, and what its Approve rows list.
func coordinatorMayApprove(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	return (&known{}).takes(ctx, q, []*core.Actor{a}, r)
}

// known is what judging proposals reads, each read once: the config in
// force, a ticket a move is of, whether a restore goes elsewhere, who may
// make a move, who may change a step, and the roles an agent holds. So one
// more coordinator costs the same statements however many proposals are
// open, but for workedOn, which own_work off asks of each move of review.
type known struct {
	cfgs     map[int64]*workflow.Config
	tickets  map[string]*moved
	restores map[string]bool
	moves    map[string]func(*core.Actor) bool
	steps    map[string]func(*core.Actor) bool
	labels   map[string][]string
}

// mayMakeMove is mayMakeMove, with the roles agent actor holds read once.
func (k *known) mayMakeMove(ctx context.Context, q store.Queryer, r *row, actor string) (bool, error) {
	if len(r.MoveRoles) == 0 {
		return true, nil
	}
	held, err := once(&k.labels, fmt.Sprint(r.WS, "/", actor), func() ([]string, error) { return roleLabels(ctx, q, r.WS, actor) })
	return holdsMoveRole(r, held), err
}

// moved is the ticket a proposed move is of, as it stands.
type moved struct {
	id, state, typ string
	entered        int64
}

// once is m[k], read by read the first time.
func once[K comparable, V any](m *map[K]V, k K, read func() (V, error)) (V, error) {
	if v, ok := (*m)[k]; ok {
		return v, nil
	}
	v, err := read()
	if err != nil {
		return v, err
	}
	if *m == nil {
		*m = map[K]V{}
	}
	(*m)[k] = v
	return v, nil
}

func (k *known) config(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	return once(&k.cfgs, ws, func() (*workflow.Config, error) {
		cfg, err := configInForce(ctx, q, ws, "")
		return &cfg, err
	})
}

// ticket is ticket number of workspace ws, nil when it is not there.
func (k *known) ticket(ctx context.Context, q store.Queryer, ws, number int64) (*moved, error) {
	return once(&k.tickets, fmt.Sprint(ws, "/", number), func() (*moved, error) {
		t := &moved{}
		err := q.QueryRowContext(ctx, "SELECT id, state, type, state_entered_seq FROM ticket WHERE workspace_id = ? AND number = ?", ws, number).
			Scan(&t.id, &t.state, &t.typ, &t.entered)
		if store.IsNoRows(err) {
			return nil, nil
		}
		return t, err
	})
}

// takes is decides for an operation whose approval an agent may give
// (offersNoApproval), for one agent acting with one role through any of
// its connections, as, that may give it (connectionApproves). A move is
// also one that one of them may make (mayMove), and a step's change one of
// a step it owns (changers).
func (k *known) takes(ctx context.Context, q store.Queryer, as []*core.Actor, r *row) (bool, error) {
	able := slices.DeleteFunc(slices.Clone(as), func(a *core.Actor) bool { return !connectionApproves(a, r) })
	if len(able) == 0 || offersNoApproval(r.Operation) {
		return false, nil
	}
	ok, err := k.decides(ctx, q, able[0], r)
	if err != nil || !ok {
		return false, err
	}
	switch r.Operation {
	case "ticket.transition", arcsMove:
		return k.mayMove(ctx, q, able[0], r, able)
	case "item.update":
		_, number, ok := core.SplitTicketKey(r.Params["key"])
		if !ok || changers == nil {
			return false, nil
		}
		id := r.Params["id"]
		may, err := once(&k.steps, fmt.Sprint(r.WS, "/", number, "/", id), func() (func(*core.Actor) bool, error) {
			return changers(ctx, q, r.WS, number, id)
		})
		return err == nil && may(able[0]), err
	}
	return true, nil
}

// connectionApproves says a's credential lets it approve r, as the
// approval asks it: it reaches r's workspace with the scope the proposed
// operation needs, and where its level approves the operation as itself
// (agentApproves) r is not its own (refusesOwn).
func connectionApproves(a *core.Actor, r *row) bool {
	return core.Reaches(a, r.WS, api.ScopeOf(r.Operation)) && !(agentReads(a, r) && refusesOwn(r, a.ID))
}

// decides is coordinatorReads less a coordinator's own proposal
// while own_work is off: what its approval and its deny both need. A
// move's proposal also needs a role its stored edge names, or pass_roles
// (coordinatorPassesRoles).
func (k *known) decides(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	ok, err := k.reads(ctx, q, a, r)
	if err != nil || !ok {
		return ok, err
	}
	if r.Operation == "ticket.transition" {
		if ok, err = k.mayMakeMove(ctx, q, r, a.ID); err == nil && !ok {
			var cfg *workflow.Config
			if cfg, err = k.config(ctx, q, r.WS); err == nil {
				ok = core.MayActFor(a, r.WS, *cfg, workflow.PowerPassRoles)
			}
		}
		if err != nil || !ok {
			return ok, err
		}
	}
	if r.ProposedBy != a.ID || guardCoordOwnWork.Off() {
		return true, nil
	}
	cfg, err := k.config(ctx, q, r.WS)
	if err != nil {
		return false, err
	}
	return core.MayActFor(a, r.WS, *cfg, workflow.PowerOwnWork), nil
}

// coordinatorPassesRoles says the coordinator approving r's move passes
// though it holds none of the roles the stored edge names: pass_roles is
// on. The act is marked for it.
func coordinatorPassesRoles(c *core.Cmd, r *row) (bool, error) {
	cfg, err := configInForce(c.Ctx, c.Q, r.WS, "")
	if err != nil {
		return false, err
	}
	return c.ActsForPeople(cfg, workflow.PowerPassRoles), nil
}

// WorkedOn is ticket.WorkedOn: proposal imports no ticket.
type WorkedOn func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID, actor string) (bool, error)

// ArcLevel is ticket.CoordinatorArcLevel.
type ArcLevel func(cfg *workflow.Config, a *core.Actor, typ, from, to string, peopleOnly bool) (held, own bool)

// CoordinatorOwed is Approve's part of coordinator a's needs.get (design
// section 5): the open proposals of the workspaces ws that it approves for
// people while proposals is on (coordinatorMayApprove). A workspace naming
// no coordinator adds none.
func CoordinatorOwed(ctx context.Context, q store.Queryer, a *core.Actor, ws []int64, now int64) ([]api.OwedRow, error) {
	var out []api.OwedRow
	for _, w := range ws {
		err := CoordinatorPending(w, now).each(ctx, q, []*core.Actor{a}, func(r *row) error {
			by, err := handleOf(ctx, q, r.ProposedBy)
			out = append(out, api.OwedRow{Section: api.SectionApprove, Kind: "proposal", Workspace: r.WSKey, Object: r.Key(),
				What: r.Operation + ": " + r.Reason, By: by, Operation: r.Operation, Reason: r.Reason, Since: r.CreatedAt,
				DueAt: r.ExpiresAt, Read: "proposal.get"})
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Pending is workspace ws's open proposals, read once for however many
// coordinators are asked about them (CoordinatorTakes).
type Pending struct {
	ws    int64
	known known
	rows  []*row // nil until a coordinator is asked about them
	read  bool
	now   int64
}

// CoordinatorPending is workspace ws's open proposals at now.
func CoordinatorPending(ws, now int64) *Pending { return &Pending{ws: ws, now: now} }

// CoordinatorTakes are the keys of the proposals CoordinatorOwed lists for
// one agent acting with one role through any of its connections, as.
func (p *Pending) CoordinatorTakes(ctx context.Context, q store.Queryer, as []*core.Actor) ([]string, error) {
	var out []string
	err := p.each(ctx, q, as, func(r *row) error {
		out = append(out, r.Key())
		return nil
	})
	return out, err
}

// each calls take with each proposal CoordinatorOwed lists for the agent
// whose connections are as.
func (p *Pending) each(ctx context.Context, q store.Queryer, as []*core.Actor, take func(*row) error) error {
	if len(as) == 0 || as[0] == nil || as[0].Kind != core.KindAgent {
		return nil
	}
	cfg, err := p.known.config(ctx, q, p.ws)
	if err != nil {
		return err
	}
	if !core.MayActFor(as[0], p.ws, *cfg, workflow.PowerProposals) && !guardCoordProposalPower.Off() {
		return nil
	}
	if !p.read {
		if err := p.load(ctx, q); err != nil {
			return err
		}
	}
	for _, r := range p.rows {
		ok, err := p.known.takes(ctx, q, as, r)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := take(r); err != nil {
			return err
		}
	}
	return nil
}

// load reads the open proposals.
func (p *Pending) load(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, "SELECT "+rowCols+rowFrom+` WHERE p.workspace_id = ? AND p.state = 'pending' ORDER BY p.number`, p.ws)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return err
		}
		if r.open(p.now) {
			p.rows = append(p.rows, r)
		}
	}
	p.read = true
	return rows.Err()
}

// edgeRoles is the allowed_roles of wf's edge from from to to.
func edgeRoles(wf workflow.Workflow, from, to string) []string {
	for _, t := range wf.Transitions {
		if t.To == to && slices.Contains(t.From, from) {
			return t.Guards.AllowedRoles
		}
	}
	return nil
}

// peopleOnly says wf's edge from from to to is human-only: a coordinator
// makes it only with the edge's power.
func peopleOnly(wf workflow.Workflow, from, to string) bool {
	for _, t := range wf.Transitions {
		if t.To == to && t.Guards.HumanOnly && slices.Contains(t.From, from) {
			return true
		}
	}
	return false
}

// RestoreRefused is ticket.RestoreRefused.
type RestoreRefused func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, typ, state, to string, entered int64) (bool, error)

// MoveCheck is ticket.CoordinatorMoveCheck.
type MoveCheck func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID, to string, fields map[string]any) (func(*core.Actor) bool, error)

// Changers is item.Changers: item.update's own owner rule.
type Changers func(ctx context.Context, q store.Queryer, ws, number int64, id string) (func(*core.Actor) bool, error)

// The other packages' own rules, which app wires (UseCoordinatorRules).
// Unwired, a coordinator denies no move of review and is offered no move
// or step's change.
var (
	workedOn       WorkedOn
	arcLevel       ArcLevel
	restoreRefused RestoreRefused
	moveCheck      MoveCheck
	changers       Changers
)

// UseCoordinatorRules registers ticket.WorkedOn, for proposal.deny and
// what a coordinator is offered, and ticket.CoordinatorArcLevel,
// ticket.RestoreRefused, ticket.CoordinatorMoveCheck and item.Changers for
// the latter.
func UseCoordinatorRules(w WorkedOn, l ArcLevel, e RestoreRefused, m MoveCheck, s Changers) {
	workedOn, arcLevel, restoreRefused, moveCheck, changers = w, l, e, m, s
}

// coordinatorMayDeny is decides at a deny, which needs what the
// approval needs (the L2 review rulings): a move's proposal also needs the
// move's own power and own_work (mayMove). An agent holding
// Admin denies an instance operation's proposal too, which it may not
// approve.
func coordinatorMayDeny(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	k := &known{}
	ok, err := k.decides(ctx, q, a, r)
	if err != nil || !ok || r.Operation != "ticket.transition" {
		return ok, err
	}
	return k.mayMove(ctx, q, a, r, nil)
}

// mayMove says the move r proposes is one coordinator a may approve or
// deny as the move's own checks allow (the L2 review rulings):
// a people-only move needs the power workflow.EdgePower names for its edge
// (close for a Won't fix or a drop), and a move out of review
// (review_moves) of a ticket it worked on needs own_work. able, at an
// approval, are a's connections, nil at a deny: one of them holds the arcs
// permission the move needs, has the move's power or makes it as its own
// (arcLevel), and passes the move's own checks (moveCheck: the claim rule,
// people-only fields, a weigh-in and confirmations). An approval's move
// also needs a role its edge names, or pass_roles, and one out of a
// dropped arc goes only where it was dropped from (restoreRefused). One of
// arcs' moves (arcs.move) applies those it may, so one it may make is
// enough. A proposal of no move passes; so does a deny of a move of a
// ticket no longer there, which no approval makes.
func (k *known) mayMove(ctx context.Context, q store.Queryer, a *core.Actor, r *row, able []*core.Actor) (bool, error) {
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return false, err
	}
	if d.arcs != nil {
		for _, m := range d.arcs.Moves {
			if ok, err := k.makesMove(ctx, q, a, r, m.Key, m.To, nil, able); err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
	if d.move == nil {
		return true, nil
	}
	return k.makesMove(ctx, q, a, r, r.Params["key"], d.move.To, d.move.Fields, able)
}

// makesMove is mayMove for the move of ticket key to to, setting fields,
// one of r's.
func (k *known) makesMove(ctx context.Context, q store.Queryer, a *core.Actor, r *row, key, to string, fields map[string]any, able []*core.Actor) (bool, error) {
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok || prefix != r.WSKey {
		return true, nil
	}
	t, err := k.ticket(ctx, q, r.WS, number)
	if err != nil {
		return false, err
	}
	if t == nil {
		return able == nil, nil
	}
	cfg, err := k.config(ctx, q, r.WS)
	if err != nil {
		return false, err
	}
	state, typ := t.state, t.typ
	wf := cfg.ForType(typ).Workflow
	power := workflow.EdgePower(wf, state, to)
	people := peopleOnly(wf, state, to)
	powered := !people || core.MayActFor(a, r.WS, *cfg, power)
	if able == nil && !powered {
		return false, nil
	}
	if able != nil {
		able = slices.DeleteFunc(slices.Clone(able), func(c *core.Actor) bool {
			if arcLevel == nil {
				return true
			}
			held, own := arcLevel(cfg, c, typ, state, to, people)
			return !held || !powered && !own
		})
		if len(able) == 0 {
			return false, nil
		}
	}
	if roles := edgeRoles(wf, state, to); able != nil && len(roles) > 0 && !slices.Contains(roles, a.Roles[r.WS]) && !core.MayActFor(a, r.WS, *cfg, workflow.PowerPassRoles) {
		return false, nil
	}
	if people && able != nil {
		if restoreRefused == nil {
			return false, nil
		}
		elsewhere, err := once(&k.restores, fmt.Sprint(r.WS, "/", number, "/", to), func() (bool, error) {
			return restoreRefused(ctx, q, r.WS, cfg, typ, state, to, t.entered)
		})
		if err != nil || elsewhere {
			return false, err
		}
	}
	if able != nil {
		if moveCheck == nil {
			return false, nil
		}
		makes, err := once(&k.moves, fmt.Sprint(r.ID, "/", key), func() (func(*core.Actor) bool, error) {
			return moveCheck(ctx, q, r.WS, cfg, t.id, to, fields)
		})
		if err != nil || !slices.ContainsFunc(able, makes) {
			return false, err
		}
	}
	if power != workflow.PowerReviewMoves || core.MayActFor(a, r.WS, *cfg, workflow.PowerOwnWork) {
		return true, nil
	}
	if workedOn == nil {
		return false, nil
	}
	w, err := workedOn(ctx, q, r.WS, cfg, t.id, a.ID)
	return !w, err
}

// Approver reports whether person a is among the approvers of proposal
// key in workspace ws, whatever its state: one whom canApprove passes on
// the web, as Finished shows a coordinator's approval or denial to
// everyone who could have given it (design section 3).
func Approver(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, wsKey, key string) (bool, error) {
	if a.Kind != core.KindHuman {
		return false, nil
	}
	r, err := byKey(ctx, q, ws, wsKey, key)
	if err != nil || r == nil {
		return false, err
	}
	// A stored body that no longer decodes names no approver: the row
	// fails closed alone, not the read it is part of.
	if _, err := decodeStored(r.Operation, r.Body); err != nil {
		return false, nil
	}
	web := *a
	web.Cred = core.CredWebSession
	return canApprove(ctx, q, &web, r)
}
