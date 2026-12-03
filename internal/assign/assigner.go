package assign

import (
	"context"
	"fmt"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Assigner is ticket's Assigner: ticket.create's assign auto and a
// question's fields.assign auto.
type Assigner struct{}

var _ ticket.Assigner = Assigner{}

// prepared is what a create's Prepare ranked outside the lock: the kept
// tickets, and the pick as it stood then.
type prepared struct {
	ks   []kept
	view api.AssignedView
}

// View is the pick as Prepare judged it, before the lock.
func (p *prepared) View() *api.AssignedView { v := p.view; return &v }

// Prepare ranks a create's assign auto on the reader pool, from the new
// ticket's title, goal, notes and signals, and judges it as it stands. A
// type the workspace does not have picks nothing: the create's rules
// refuse it.
func (Assigner) Prepare(p *core.Pre, in *api.TicketCreateIn) (any, error) {
	if in.Body.Assign != api.AssignAuto || p.WS == 0 {
		return nil, nil
	}
	b := createQuery(&in.Body)
	cfg, typ, err := typeOf(p.Ctx, p.Q, p.WS, b)
	if err != nil {
		return nil, nil
	}
	ks, _, err := ranked(p.Ctx, p.Q, p.WS, cfg, b)
	if err != nil {
		return nil, err
	}
	v, err := judge(p.Ctx, p.Q, p.WS, p.Now, cfg, typ, "", ks)
	if err != nil {
		return nil, err
	}
	return &prepared{ks: ks, view: v}, nil
}

// Pick judges the prepared ranking again under the lock, for a ticket of
// type typ filed in state: who worked on the kept tickets and whether each
// may be picked now. A pick that is no longer eligible takes the reason
// that now applies.
func (Assigner) Pick(c *core.Cmd, pre any, typ, state string) (*api.AssignedView, error) {
	p, _ := pre.(*prepared)
	if p == nil {
		return nil, nil
	}
	cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	v, err := judge(c.Ctx, c.Q, c.WS, c.Now, cfg, typ, state, p.ks)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// QuestionPrepare ranks a question's assign auto on the reader pool,
// outside the lock: the tickets like the one key names. A key that names
// no ticket ranks nothing, and entry.append refuses it under the lock.
func (Assigner) QuestionPrepare(p *core.Pre, key string) (any, error) {
	if p.WS == 0 {
		return nil, nil
	}
	b := api.AssigneeSuggestBody{For: key}
	cfg, _, err := typeOf(p.Ctx, p.Q, p.WS, b)
	if problem.As(err) != nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ks, _, err := ranked(p.Ctx, p.Q, p.WS, cfg, b)
	if err != nil {
		return nil, err
	}
	return &prepared{ks: ks}, nil
}

// Question resolves a question's assign auto on ref, asked by the
// command's actor, under the lock: the ticket's own people first
// (on_ticket), then the board's pick, judged now on the tickets like it
// that QuestionPrepare ranked. The board never picks the asker. With no
// fit, To is empty. When nothing was prepared (the key named no ticket
// before the lock), the ranking runs here.
func (Assigner) Question(c *core.Cmd, ref *ticket.Ref, pre any) (*api.AssignedView, error) {
	h, err := onTicket(c.Ctx, c.Q, c.WS, c.Now, ref.ID, c.Actor.ID)
	if err != nil {
		return nil, err
	}
	if h != "" {
		return &api.AssignedView{To: h, Sure: true, Reason: api.AssignOnTicket}, nil
	}
	b := api.AssigneeSuggestBody{For: ref.Key}
	cfg, typ, err := typeOf(c.Ctx, c.Q, c.WS, b)
	if err != nil {
		return nil, err
	}
	var ks []kept
	if p, _ := pre.(*prepared); p != nil {
		ks = p.ks
	} else if ks, _, err = ranked(c.Ctx, c.Q, c.WS, cfg, b); err != nil {
		return nil, err
	}
	v, err := judge(c.Ctx, c.Q, c.WS, c.Now, cfg, typ, "", ks)
	if err != nil {
		return nil, err
	}
	v = notAsker(v, c.Actor.Handle)
	return &v, nil
}

// notAsker is a question's pick when the board would pick its asker: not
// sure, naming it as best, since a question never goes to its asker.
func notAsker(v api.AssignedView, asker string) api.AssignedView {
	if v.Sure && v.To == asker {
		return api.AssignedView{Reason: api.AssignNotSure, Best: v.To, Tickets: v.Tickets, N: v.N}
	}
	return v
}

// createQuery is what a create's assign auto ranks: its title, goal and
// notes, its signals and its type.
func createQuery(b *api.TicketCreateBody) api.AssigneeSuggestBody {
	text := b.Title
	if s := b.Summary; s != nil {
		if s.Goal != nil && *s.Goal != "" {
			text += "\n" + *s.Goal
		}
		if s.Notes != nil && *s.Notes != "" {
			text += "\n" + *s.Notes
		}
	}
	if len(text) > 4096 {
		// At a rune's start, so a character across the cut goes whole.
		n := 4096
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n]
	}
	q := api.AssigneeSuggestBody{Text: text, Labels: b.Labels, Type: b.Type}
	if s := b.Signals; s != nil {
		q.Paths, q.Tests, q.Commits = s.Paths, s.Tests, s.Commits
		if e := s.Error; e != nil {
			q.Error = e.Signature
			if q.Error == "" {
				q.Error = e.Fingerprint
			}
		}
	}
	return q
}

// onTicket is a question's addressee from its ticket (R306, the Ask
// dialog's rule): the live claim's holder; else the agent that last edited
// its summary; else its assignee when it has exactly one. Each skips the
// asker and anyone who cannot answer (a viewer, or a disabled actor). ""
// when none applies.
func onTicket(ctx context.Context, q store.Queryer, ws, now int64, ticketID, asker string) (string, error) {
	const able = ` JOIN actor x ON x.id = %s JOIN membership m ON m.workspace_id = ? AND m.actor_id = x.id
		WHERE x.disabled_at IS NULL AND m.access <> 'viewer' AND x.id <> ? AND `
	for _, s := range []struct {
		query string
		args  []any
	}{
		{`SELECT x.handle FROM claim c` + fmt.Sprintf(able, "c.actor_id") +
			`c.workspace_id = ? AND c.ticket_id = ? AND c.state = 'active' AND c.expires_at > ? ORDER BY c.taken_at DESC, c.id LIMIT 1`,
			[]any{ws, asker, ws, ticketID, now}},
		{`SELECT x.handle FROM summary s` + fmt.Sprintf(able, "s.edited_by") +
			`x.kind = 'agent' AND s.workspace_id = ? AND s.ticket_id = ?`, []any{ws, asker, ws, ticketID}},
		{`SELECT x.handle FROM ticket_assignee a` + fmt.Sprintf(able, "a.actor_id") +
			`a.workspace_id = ? AND a.ticket_id = ? AND (SELECT COUNT(*) FROM ticket_assignee b
			WHERE b.workspace_id = a.workspace_id AND b.ticket_id = a.ticket_id) = 1`, []any{ws, asker, ws, ticketID}},
	} {
		var h string
		err := q.QueryRowContext(ctx, s.query, s.args...).Scan(&h)
		if store.IsNoRows(err) {
			continue
		}
		return h, err
	}
	return "", nil
}
