// Package seed creates the first-start Basic workspace and, with --demo,
// Project A (plan sections 5 and 7).
//
// The seed writes only on an empty instance, one with no workspace yet, and
// only through the operations every other write uses (I1): workspace.create,
// config.change, ticket.create, review.submit and ticket.transition, run as
// the system actor with credential "seed", which the events record. The seeded
// workspaces have no admin; setup.complete makes the first operator admin,
// with role owner, of every workspace without one.
package seed

import (
	"context"
	"fmt"
	"reflect"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardSeedEmpty = guard.Declare("seed_empty",
	"the first-start seed runs on every start, not only on an empty instance")

// Module returns the package's plug-in for internal/app.
func Module() deps.Module {
	return deps.Module{Name: "seed", Start: func(ctx context.Context, d deps.Deps) error {
		return Seed(ctx, d.Core, d.Config.Demo)
	}}
}

// guardSeedNoBasic is R364's: setup names the first workspace, so a first
// start makes none of its own.
var guardSeedNoBasic = guard.Declare("seed_no_basic",
	"an empty instance's first start makes the Basic workspace, as if setup did not name the first one")

// Seed writes Project A with demo when the instance has no workspace yet;
// otherwise, and without demo, it does nothing. setup.complete makes the
// first workspace (R364).
func Seed(ctx context.Context, e *core.Engine, demo bool) error {
	empty, err := isEmpty(ctx, e.Store().R)
	if err != nil {
		return err
	}
	if !empty && !guardSeedEmpty.Off() {
		return nil
	}
	if guardSeedNoBasic.Off() {
		if err := create(ctx, e, basic()); err != nil {
			return err
		}
	}
	if demo {
		return create(ctx, e, Dump().Demo[0])
	}
	return nil
}

func isEmpty(ctx context.Context, q store.Queryer) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspace").Scan(&n)
	return n == 0, err
}

// actor is who the seed writes as.
func actor() *core.Actor { return core.System(core.CredSeed) }

// create writes one seeded workspace: the workspace with the Basic config,
// its own config when it differs, and its tickets, each moved to its state.
func create(ctx context.Context, e *core.Engine, ws Workspace) error {
	if _, err := e.ExecuteAs(ctx, "workspace.create", actor(), &api.WorkspaceCreateIn{
		Body: api.WorkspaceCreateBody{Key: ws.Key, Name: ws.Name}}); err != nil {
		return fmt.Errorf("seed: workspace %s: %w", ws.Key, err)
	}
	if !sameConfig(ws.Config, workflow.Basic()) {
		v := int64(1)
		if _, err := e.ExecuteAs(ctx, "config.change", actor(), &api.ConfigChangeIn{WS: ws.Key,
			Body: api.ConfigChangeBody{ExpectedVersion: &v, Config: ws.Config}}); err != nil {
			return fmt.Errorf("seed: workspace %s: config: %w", ws.Key, err)
		}
	}
	for i, t := range ws.Tickets {
		if err := ticket(ctx, e, ws, t); err != nil {
			return fmt.Errorf("seed: workspace %s: ticket %d: %w", ws.Key, i+1, err)
		}
	}
	return nil
}

// ticket creates one ticket, with its summary's goal, and moves it, edge
// by edge, to its state, sending the fields each state it enters requires.
func ticket(ctx context.Context, e *core.Engine, ws Workspace, t Ticket) error {
	body := api.TicketCreateBody{Title: t.Title, Type: t.Type, Priority: t.Priority, Labels: t.Labels}
	if t.Goal != "" {
		goal := t.Goal
		body.Summary = &api.SummaryFields{Goal: &goal}
	}
	r, err := e.ExecuteAs(ctx, "ticket.create", actor(), &api.TicketCreateIn{WS: ws.Key, Body: body})
	if err != nil {
		return err
	}
	out, ok := r.Value.(*api.TicketCreateOut)
	if !ok {
		return fmt.Errorf("ticket.create answered %T", r.Value)
	}
	key, version := out.Ticket.Key, out.Ticket.Version
	path, err := route(ws.Config, ws.Config.Workflow.Initial, t.State)
	if err != nil {
		return err
	}
	from := ws.Config.Workflow.Initial
	for _, to := range path {
		if err := reviewFirst(ctx, e, ws.Config, key, from, to); err != nil {
			return err
		}
		from = to
		var fields map[string]any
		if s, ok := ws.Config.StateByName(to); ok {
			names := append([]string(nil), s.RequiredFields...)
			for _, set := range s.RequiredOneOf {
				names = append(names, set...)
			}
			for _, name := range names {
				if v, ok := t.Fields[name]; ok {
					if fields == nil {
						fields = map[string]any{}
					}
					fields[name] = v
				}
			}
		}
		v := version
		r, err := e.ExecuteAs(ctx, "ticket.transition", actor(), &api.TicketTransitionIn{Key: key, Body: api.TicketTransitionBody{
			ExpectedVersion: &v, To: to, Fields: fields}})
		if err != nil {
			return fmt.Errorf("%s to %s: %w", key, to, err)
		}
		moved, ok := r.Value.(*api.TicketTransitionOut)
		if !ok {
			return fmt.Errorf("ticket.transition answered %T", r.Value)
		}
		version = moved.Ticket.Version
	}
	return nil
}

// reviewFirst submits a READY review of key before its move from one state
// to the next when that edge requires review_by_other, as a team reviews
// before an approval: the seed holds no claim, so its review counts.
func reviewFirst(ctx context.Context, e *core.Engine, cfg workflow.Config, key, from, to string) error {
	for _, edge := range cfg.Workflow.Transitions {
		if edge.To != to || !contains(edge.From, from) || edge.Guards.ReviewKind() == "" {
			continue
		}
		if _, err := e.ExecuteAs(ctx, "review.submit", actor(), &api.ReviewSubmitIn{Key: key, Body: api.ReviewSubmitBody{
			Verdict: "READY", Body: "Reviewed before the move."}}); err != nil {
			return fmt.Errorf("%s: review before %s: %w", key, to, err)
		}
		return nil
	}
	return nil
}

// route returns the states a ticket passes through, after from, to reach
// to: the shortest path along edges that are not human-only, since the seed
// is not a human in a web session.
func route(cfg workflow.Config, from, to string) ([]string, error) {
	prev := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 && from != to {
		s := queue[0]
		queue = queue[1:]
		if s == to {
			break
		}
		for _, e := range cfg.Workflow.Transitions {
			if e.Guards.HumanOnly || !contains(e.From, s) {
				continue
			}
			if _, seen := prev[e.To]; !seen {
				prev[e.To] = s
				queue = append(queue, e.To)
			}
		}
	}
	if _, ok := prev[to]; !ok {
		return nil, fmt.Errorf("no path from %s to %s without a human-only edge", from, to)
	}
	var path []string
	for s := to; s != from; s = prev[s] {
		path = append([]string{s}, path...)
	}
	return path, nil
}

func sameConfig(a, b workflow.Config) bool {
	return reflect.DeepEqual(workflow.Normalise(a), workflow.Normalise(b))
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
