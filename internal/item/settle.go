package item

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// item.settle (slice 2d, F3): up to 50 of a ticket's items settled in one
// command, so an agent reads its whole list once before it moves on. keep
// re-owns an item to the settler's acting role (slice 3 re-owns it to the
// holder); done and dropped close it; moved drops it here and adds it on
// another ticket of the workspace, naming it as its source, in the same
// command (settle_move).

var guardSettleMove = guard.Declare("settle_move",
	"a moved item is dropped here and never added on the ticket it moves to")

// settleTarget is what item.settle's phases share: the ticket, each
// entry's item in the body's order, the tickets moved items go to by key,
// and what is wrong with the entries.
type settleTarget struct {
	ref   *ticket.Ref
	items []*item
	to    map[string]*ticket.Ref
	open  map[string]int
	probs []*problem.Problem
}

func settleHandler() core.Write[api.ItemSettleIn, settleTarget, api.ItemSettleOut] {
	return core.Write[api.ItemSettleIn, settleTarget, api.ItemSettleOut]{
		Load: func(c *core.Cmd, in *api.ItemSettleIn) (*settleTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, ref.ID, ref.Key)
			t := &settleTarget{ref: ref, to: map[string]*ticket.Ref{}, open: map[string]int{}}
			seen := map[string]bool{}
			for i, e := range in.Body.Items {
				at := fmt.Sprintf("items[%d]", i)
				if seen[e.ID] {
					t.probs = append(t.probs, problem.Validation(at+".id", "Each item is settled once; "+e.ID+" is named twice."))
					continue
				}
				seen[e.ID] = true
				got, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE i.workspace_id = ? AND i.ticket_id = ? AND i.id = ?", c.WS, ref.ID, e.ID)
				if err != nil {
					return nil, err
				}
				if len(got) == 0 {
					return nil, problem.NotFound("Item " + e.ID + " of " + ref.Key)
				}
				it := got[0]
				t.items = append(t.items, it)
				if it.State != api.ItemOpen {
					t.probs = append(t.probs, problem.Validation(at+".id", fmt.Sprintf("Item %s is %s; only open items are settled.", it.ID, it.State)))
				}
				if (e.To == api.ItemDropped || e.To == settleMoved) && workflow.Blank(e.Reason) {
					p := problem.New(problem.CodeRequiredFieldsMissing, "Dropping or moving an item says why, in reason.", "Resend with a reason.")
					p.Field = at + ".reason"
					p.Violations = []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: p.Field, Detail: "Dropping or moving an item says why."}}
					t.probs = append(t.probs, p)
				}
				switch {
				case e.To == settleMoved:
					if p, err := t.target(c, at, e.Ticket); err != nil {
						return nil, err
					} else if p != nil {
						t.probs = append(t.probs, p)
					}
				case e.To == api.ItemDone:
					probs, err := ticket.CheckEvidence(c.Ctx, c.Q, c.WS, ref.ID, "", e.Evidence, at+".evidence", at+".confidence")
					if err != nil {
						return nil, err
					}
					t.probs = append(t.probs, probs...)
				}
			}
			return t, nil
		},
		// Stage 7: each item's owner, a holder of its role, or a human
		// (P-25), as item.update.
		Authorize: func(c *core.Cmd, in *api.ItemSettleIn, t *settleTarget) error {
			if guardItemOwner.Off() || c.Actor.Kind == core.KindHuman {
				return nil
			}
			for _, it := range t.items {
				mine, err := owns(c, it.Owner, t.ref.ID)
				if err != nil {
					return err
				}
				if !mine {
					who := problem.WhoCan{Actors: []string{}}
					if label, ok := strings.CutPrefix(it.Owner, "role:"); ok {
						who.Roles = []string{label}
					} else if it.Owner != "" && it.Owner != ticket.HolderOwner {
						who.Actors = append(who.Actors, it.Owner)
					}
					return c.Refuse(problem.NotItemOwner(fmt.Sprintf("Item %s is %s's; %s may not settle it. Its owner, a holder of its role, or a person may.",
						it.ID, ownerText(it.Owner), c.Actor.Handle), who))
				}
			}
			return nil
		},
		Rules: func(c *core.Cmd, in *api.ItemSettleIn, t *settleTarget, v *core.Violations) {
			for _, p := range t.probs {
				v.Add(p)
			}
			if t.ref.Category == workflow.CategoryDone || t.ref.Category == workflow.CategoryClosed {
				v.Add(problem.TicketClosed(fmt.Sprintf("%s is %s, a %s state: its items change only once it is reopened.", t.ref.Key, t.ref.State, t.ref.Category)))
			}
			for key, n := range t.open {
				if n > api.ItemsOpenMax && !guardTooManyItems.Off() {
					v.Add(problem.TooManyItems(fmt.Sprintf("%s would have %d open items; a ticket may have %d.", key, n, api.ItemsOpenMax)))
				}
			}
		},
		Apply: func(c *core.Cmd, in *api.ItemSettleIn, t *settleTarget) (*api.ItemSettleOut, error) {
			out := &api.ItemSettleOut{Ticket: api.TicketRef{Key: t.ref.Key, Version: t.ref.Version}}
			for i, e := range in.Body.Items {
				was := t.items[i].State
				seq, err := settle(c, t, t.items[i], &e)
				if err != nil {
					return nil, err
				}
				out.Settled++
				if e.To == settleMoved {
					out.Moved++
				}
				out.EventSeq = seq
				// A step dropped, moved or done that tickets still name
				// warns, as item.update's (R405).
				now := e.To
				if now == settleMoved {
					now = api.ItemDropped
				}
				if now != was && (now == api.ItemDropped || now == api.ItemDone) {
					w, err := madeFromWarning(c, t.ref, t.items[i].ID, now, fmt.Sprintf("items[%d].to", i))
					if err != nil {
						return nil, err
					}
					out.Warnings = append(out.Warnings, w...)
				}
			}
			return out, nil
		},
	}
}

// settleMoved is item.settle's moved, which drops an item here and adds it
// on another ticket.
const settleMoved = "moved"

// target loads the ticket a moved item goes to: another open ticket of the
// command's workspace, counting the open items it would have.
func (t *settleTarget) target(c *core.Cmd, at, key string) (*problem.Problem, error) {
	if key == "" {
		p := problem.New(problem.CodeRequiredFieldsMissing, "Moving an item names the ticket it moves to, in ticket.", "Resend with a ticket.")
		p.Field = at + ".ticket"
		p.Violations = []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: p.Field, Detail: "Moving an item names its ticket."}}
		return p, nil
	}
	if prefix, _, ok := core.SplitTicketKey(key); !ok || prefix != c.WSKey || key == t.ref.Key {
		p := problem.InvalidReference(fmt.Sprintf("%s is not another ticket of %s.", key, c.WSKey), "Name another ticket of this workspace.")
		p.Field = at + ".ticket"
		return p, nil
	}
	ref := t.to[key]
	if ref == nil {
		var err error
		ref, err = ticket.LoadRef(c, key)
		var p *problem.Problem
		if errors.As(err, &p) && p.Status == http.StatusNotFound {
			p := problem.InvalidReference(fmt.Sprintf("%s is no ticket of %s.", key, c.WSKey), "Name another ticket of this workspace.")
			p.Field = at + ".ticket"
			return p, nil
		}
		if err != nil {
			return nil, err
		}
		n, err := source{}.OpenCount(c.Ctx, c.Q, c.WS, ref.ID, false)
		if err != nil {
			return nil, err
		}
		t.to[key], t.open[key] = ref, n
	}
	t.open[key]++
	if ref.Category == workflow.CategoryDone || ref.Category == workflow.CategoryClosed {
		p := problem.TicketClosed(fmt.Sprintf("%s is %s, a %s state: an item moves only to an open ticket.", key, ref.State, ref.Category))
		p.Field = at + ".ticket"
		return p, nil
	}
	return nil, nil
}

// SettlePart is handoff.write's settle list (slice 2d plan, section 2):
// item.settle's phases on the items of the ticket key names, applied first
// in the hand-off's command. Its refusals name settle[i] for items[i].
func (source) SettlePart(c *core.Cmd, key string, entries []api.ItemSettleEntry) (*core.Part, error) {
	p, err := core.LoadPart(c, settleHandler(), &api.ItemSettleIn{Key: key, Body: api.ItemSettleBody{Items: entries}})
	if err != nil {
		return nil, err
	}
	p.Fields(func(f string) string {
		if rest, ok := strings.CutPrefix(f, "items["); ok {
			return "settle[" + rest
		}
		return f
	})
	return p, nil
}

// settle settles one item and returns its event's sequence number. Every
// settled item records an item.updated naming how it was settled, so its
// touched_seq rises even when keep changes nothing else.
func settle(c *core.Cmd, t *settleTarget, it *item, e *api.ItemSettleEntry) (int64, error) {
	switch e.To {
	case "keep":
		owner := it.Owner
		if r := c.Actor.Roles[c.WS]; r != "" && c.Actor.Kind == core.KindAgent {
			owner = "role:" + r
		}
		return changeAs(c, it, api.ItemOpen, e.Reason, &fields{Owner: &owner}, 0, e.To)
	case api.ItemDone:
		f := fields{}
		if len(e.Evidence) > 0 {
			ev := e.Evidence
			f.Evidence = &ev
		}
		// An agent's done without evidence is stored assumed (F2).
		if c.Actor.Kind != core.KindHuman && len(e.Evidence) == 0 && len(it.Evidence) == 0 && !guardItemAssumed.Off() {
			assumed := api.ConfidenceAssumed
			f.Confidence = &assumed
		}
		return changeAs(c, it, api.ItemDone, e.Reason, &f, 0, e.To)
	case api.ItemDropped:
		return changeAs(c, it, api.ItemDropped, e.Reason, nil, 0, e.To)
	}
	to := t.to[e.Ticket]
	seq, err := changeAs(c, it, api.ItemDropped, fmt.Sprintf("moved to %s: %s", to.Key, e.Reason), nil, 0, e.To)
	if err != nil || guardSettleMove.Off() {
		return seq, err
	}
	open, err := ofTicket(c.Ctx, c.Q, c.WS, to.ID, api.ItemOpen)
	if err != nil {
		return 0, err
	}
	var max int64
	for _, o := range open {
		max = maxInt(max, o.Position)
	}
	moved := &item{ID: clock.NewID(IDPrefix), TicketID: to.ID, TicketKey: to.Key, Text: it.Text, State: api.ItemOpen, Owner: it.Owner,
		DoneWhen: it.DoneWhen, Detail: it.Detail, Evidence: []api.EvidenceRef{}, Position: max + 1, SourceItem: it.ID, Version: 1, CreatedAt: c.Now, CreatedBy: c.Actor.ID}
	return insertItem(c, moved, "")
}

func maxInt(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// Unsettled lists the open items on a ticket that mine owns and whose
// touched_seq is before since, by position, at most limit, and counts them
// all: what settle_items refuses (slice 2d, F3).
func (source) Unsettled(ctx context.Context, q store.Queryer, ws int64, ticketID string, mine func(owner string) bool, since int64, limit int) ([]ticket.BlockingItem, int, error) {
	open, err := list(ctx, q, "SELECT "+columns+from+` WHERE i.workspace_id = ? AND i.ticket_id = ? AND i.state = 'open' AND i.touched_seq < ?
		ORDER BY i.position, i.id`, ws, ticketID, since)
	if err != nil {
		return nil, 0, err
	}
	var out []ticket.BlockingItem
	n := 0
	for _, it := range open {
		if !mine(it.Owner) {
			continue
		}
		n++
		if len(out) < limit {
			out = append(out, ticket.BlockingItem{ID: it.ID, Text: it.Text, Owner: it.Owner})
		}
	}
	return out, n, nil
}
