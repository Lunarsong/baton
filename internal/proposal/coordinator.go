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
	cfg, err := configInForce(ctx, q, r.WS, "")
	if err != nil {
		return false, err
	}
	if !cfg.Coordinators.Named() {
		return false, nil
	}
	if guardCoordProposalPower.Off() {
		return core.MayActFor(a, r.WS, poweredOn{cfg}, workflow.PowerProposals), nil
	}
	return core.MayActFor(a, r.WS, cfg, workflow.PowerProposals), nil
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

// coordinatorMayApprove is coordinatorDecides for an operation whose
// approval an agent may give (offersNoApproval), through a credential
// that may give it (connectionApproves): what mayApprove says of a
// coordinator, and what its Approve rows list.
func coordinatorMayApprove(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if offersNoApproval(r.Operation) || !connectionApproves(a, r) {
		return false, nil
	}
	return coordinatorDecides(ctx, q, a, r)
}

// connectionApproves says a's credential lets it approve r, as the
// approval asks it: it reaches r's workspace with the scope the proposed
// operation needs, and where its level approves the operation as itself
// (agentApproves) r is not its own (refusesOwn).
func connectionApproves(a *core.Actor, r *row) bool {
	return core.Reaches(a, r.WS, api.ScopeOf(r.Operation)) && !(agentReads(a, r) && refusesOwn(r, a.ID))
}

// coordinatorDecides is coordinatorReads less a coordinator's own proposal
// while own_work is off: what its approval and its deny both need. A
// move's proposal also needs a role its stored edge names, or pass_roles
// (coordinatorPassesRoles).
func coordinatorDecides(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	ok, err := coordinatorReads(ctx, q, a, r)
	if err != nil || !ok {
		return ok, err
	}
	if r.Operation == "ticket.transition" {
		if ok, err = mayMakeMove(ctx, q, r, a.ID); err == nil && !ok {
			ok, err = coordinatorPassesRoles(ctx, q, a, r, nil)
		}
		if err != nil || !ok {
			return ok, err
		}
	}
	if r.ProposedBy != a.ID || guardCoordOwnWork.Off() {
		return true, nil
	}
	cfg, err := configInForce(ctx, q, r.WS, "")
	if err != nil {
		return false, err
	}
	return core.MayActFor(a, r.WS, cfg, workflow.PowerOwnWork), nil
}

// coordinatorPassesRoles says coordinator a approves r's move though it
// holds none of the roles the stored edge names: pass_roles is on. At an
// approval (c set) the act is marked for it.
func coordinatorPassesRoles(ctx context.Context, q store.Queryer, a *core.Actor, r *row, c *core.Cmd) (bool, error) {
	cfg, err := configInForce(ctx, q, r.WS, "")
	if err != nil {
		return false, err
	}
	if c != nil {
		return c.ActsForPeople(cfg, workflow.PowerPassRoles), nil
	}
	return core.MayActFor(a, r.WS, cfg, workflow.PowerPassRoles), nil
}

// WorkedOn is ticket.WorkedOn, which needs passes in: proposal imports no
// ticket.
type WorkedOn func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID, actor string) (bool, error)

// ArcLevel is ticket.CoordinatorArcLevel, which needs passes in as it does
// WorkedOn.
type ArcLevel func(cfg *workflow.Config, a *core.Actor, typ, from, to string, peopleOnly bool) bool

// CoordinatorOwed is Approve's part of coordinator a's needs.get (design
// section 5): the open proposals of the workspaces ws that it approves for
// people while proposals is on (coordinatorMayApprove). A move's proposal
// whose approval would approve or send back a ticket a worked on is left
// out while own_work is off, as the move's own Authorize refuses it
// (coordinatorOwnWork, through worked), and so is an arc's whose level of
// the arcs permission a's connection lacks (level). A workspace naming no
// coordinator adds none.
func CoordinatorOwed(ctx context.Context, q store.Queryer, a *core.Actor, ws []int64, now int64, worked WorkedOn, level ArcLevel) ([]api.OwedRow, error) {
	var out []api.OwedRow
	err := coordinatorOwed(ctx, q, []*core.Actor{a}, ws, now, worked, level, func(r *row) error {
		by, err := handleOf(ctx, q, r.ProposedBy)
		out = append(out, api.OwedRow{Section: api.SectionApprove, Kind: "proposal", Workspace: r.WSKey, Object: r.Key(),
			What: r.Operation + ": " + r.Reason, By: by, Operation: r.Operation, Reason: r.Reason, Since: r.CreatedAt,
			DueAt: r.ExpiresAt, Read: "proposal.get"})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CoordinatorTakes are the keys of the proposals CoordinatorOwed lists in
// workspace ws for one agent acting with one role through any of its
// connections, as, read once and without the rows' own words.
func CoordinatorTakes(ctx context.Context, q store.Queryer, as []*core.Actor, ws, now int64, worked WorkedOn, level ArcLevel) ([]string, error) {
	var out []string
	err := coordinatorOwed(ctx, q, as, []int64{ws}, now, worked, level, func(r *row) error {
		out = append(out, r.Key())
		return nil
	})
	return out, err
}

// coordinatorOwed calls take with each proposal CoordinatorOwed lists for
// the agent whose connections are as: each is judged whole, and what is
// the agent's own is read once for them all.
func coordinatorOwed(ctx context.Context, q store.Queryer, as []*core.Actor, ws []int64, now int64, worked WorkedOn, level ArcLevel, take func(*row) error) error {
	if len(as) == 0 || as[0] == nil || as[0].Kind != core.KindAgent {
		return nil
	}
	for _, w := range ws {
		cfg, err := configInForce(ctx, q, w, "")
		if err != nil {
			return err
		}
		if !core.MayActFor(as[0], w, cfg, workflow.PowerProposals) && !guardCoordProposalPower.Off() {
			continue
		}
		rows, err := q.QueryContext(ctx, "SELECT "+rowCols+rowFrom+` WHERE p.workspace_id = ? AND p.state = 'pending' ORDER BY p.number`, w)
		if err != nil {
			return err
		}
		var found []*row
		for rows.Next() {
			r, err := scanRow(rows)
			if err != nil {
				rows.Close()
				return err
			}
			if r.open(now) {
				found = append(found, r)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, r := range found {
			able := slices.DeleteFunc(slices.Clone(as), func(a *core.Actor) bool { return !connectionApproves(a, r) })
			if len(able) == 0 {
				continue
			}
			ok, err := coordinatorMayApprove(ctx, q, able[0], r)
			if err == nil && ok && (r.Operation == "ticket.transition" || r.Operation == arcsMove) && worked != nil {
				ok, err = coordinatorMayMove(ctx, q, able[0], &cfg, r, worked, func(typ, from, to string, peopleOnly bool) bool {
					return level == nil || slices.ContainsFunc(able, func(a *core.Actor) bool { return level(&cfg, a, typ, from, to, peopleOnly) })
				})
			}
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

// workedOn is ticket.WorkedOn, which app wires (UseWorkedOn): a deny's own
// work check. Unwired, a coordinator denies no move of review.
var workedOn WorkedOn

// UseWorkedOn registers ticket.WorkedOn for proposal.deny.
func UseWorkedOn(f WorkedOn) { workedOn = f }

// coordinatorMayDeny is coordinatorDecides at a deny, which needs what the
// approval needs (the L2 review rulings): a move's proposal also needs the
// move's own power and own_work (coordinatorMayMove). An agent holding
// Admin denies an instance operation's proposal too, which it may not
// approve.
func coordinatorMayDeny(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	ok, err := coordinatorDecides(ctx, q, a, r)
	if err != nil || !ok || r.Operation != "ticket.transition" {
		return ok, err
	}
	cfg, err := configInForce(ctx, q, r.WS, "")
	if err != nil {
		return false, err
	}
	return coordinatorMayMove(ctx, q, a, &cfg, r, workedOn, nil)
}

// coordinatorMayMove says the move r proposes is one coordinator a may
// approve or deny as the move's own checks allow (the L2 review rulings):
// a people-only move needs the power workflow.EdgePower names for its edge
// (close for a Won't fix or a drop), and a move out of review
// (review_moves) of a ticket it worked on needs own_work. held, at an
// approval, says a connection of a's holds the arcs permission the move
// needs. One of arcs' moves (arcs.move) applies those it may, so one it may
// make is enough. A proposal of no move, or of a ticket no longer there,
// passes.
func coordinatorMayMove(ctx context.Context, q store.Queryer, a *core.Actor, cfg *workflow.Config, r *row, worked WorkedOn,
	held func(typ, from, to string, peopleOnly bool) bool) (bool, error) {
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return false, err
	}
	if d.arcs != nil {
		for _, m := range d.arcs.Moves {
			if ok, err := coordinatorMakesMove(ctx, q, a, cfg, r, m.Key, m.To, worked, held); err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
	if d.move == nil {
		return true, nil
	}
	return coordinatorMakesMove(ctx, q, a, cfg, r, r.Params["key"], d.move.To, worked, held)
}

// coordinatorMakesMove is coordinatorMayMove for the move of ticket key to
// to, one of r's.
func coordinatorMakesMove(ctx context.Context, q store.Queryer, a *core.Actor, cfg *workflow.Config, r *row, key, to string, worked WorkedOn,
	held func(typ, from, to string, peopleOnly bool) bool) (bool, error) {
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok || prefix != r.WSKey {
		return true, nil
	}
	var id, state, typ string
	err := q.QueryRowContext(ctx, "SELECT id, state, type FROM ticket WHERE workspace_id = ? AND number = ?", r.WS, number).Scan(&id, &state, &typ)
	if store.IsNoRows(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	wf := cfg.ForType(typ).Workflow
	power := workflow.EdgePower(wf, state, to)
	people := peopleOnly(wf, state, to)
	if people && !core.MayActFor(a, r.WS, cfg, power) || held != nil && !held(typ, state, to, people) {
		return false, nil
	}
	if power != workflow.PowerReviewMoves || core.MayActFor(a, r.WS, cfg, workflow.PowerOwnWork) {
		return true, nil
	}
	if worked == nil {
		return false, nil
	}
	w, err := worked(ctx, q, r.WS, cfg, id, a.ID)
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
