// Package assign is automatic assignment (BAT-225): assignee.suggest, the
// rule that says when the board is sure, and ticket's Assigner, which
// ticket.create's assign auto and a question's fields.assign auto call.
// It ranks with the find step's ranker and joins the ranked tickets to the
// agents who worked on them: their claims, hand-offs and assignees.
package assign

import (
	"context"
	"log/slog"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Module returns the package's plug-in for internal/app: assignee.suggest.
func Module() deps.Module {
	return deps.Module{Name: "assign", Bind: bind}
}

func bind(r *registry.Registry, d deps.Deps) {
	core.BindRead(r, "assignee.suggest", suggestRead(d.Logger))
}

// suggestRead is assignee.suggest: for an existing ticket, its own people
// (onTicket), else the board's pick (Suggest), at the
// ranking's as_of_seq, within AssignSuggestMax. Its body is never stored
// or logged.
func suggestRead(log *slog.Logger) func(ctx context.Context, c *core.ReadCmd, in *api.AssigneeSuggestIn) (*api.AssigneeSuggestOut, error) {
	return func(ctx context.Context, c *core.ReadCmd, in *api.AssigneeSuggestIn) (*api.AssigneeSuggestOut, error) {
		if guardAssignNotLogged.Off() && log != nil {
			log.Info("assignee.suggest", "text", in.Body.Text, "paths", in.Body.Paths)
		}
		out := &api.AssigneeSuggestOut{}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			v, asOf, err := Suggest(ctx, q, c.WS, c.Now, in.Body)
			if err != nil {
				return err
			}
			// For a question on a ticket, its own people come first
			// (on_ticket), as a question's assign auto resolves.
			if in.Body.For != "" && c.Actor != nil {
				ref, err := ticket.ReadRef(ctx, q, c.WS, in.Body.For)
				if err != nil {
					return err
				}
				h, err := onTicket(ctx, q, c.WS, c.Now, ref.ID, c.Actor.ID)
				if err != nil {
					return err
				} else if h != "" {
					v = api.AssignedView{To: h, Sure: true, Reason: api.AssignOnTicket}
				} else {
					v = notAsker(v, c.Actor.Handle)
				}
			}
			out.AssignedView, out.AsOfSeq = v, asOf
			// A new ticket's draft: where the create's assign auto files it.
			if in.Body.For == "" {
				out.FilesIn, err = ticket.AutoFilesIn(ctx, q, c.Actor, c.WS, c.WSKey, in.Body)
			}
			return err
		})
		fitSuggest(out, api.AssignSuggestMax)
		return out, err
	}
}
