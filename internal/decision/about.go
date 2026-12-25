package decision

import (
	"context"
	"fmt"
	"net/url"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// A decision's about and looks (R105, R127; slice 2c plan, section 2 and
// ruling 33). about names up to 20 tickets of the workspace a decision
// concerns, with no wait: its answer writes the decision entry on each,
// byte for byte, as on the tickets it blocks. looks are up to 4 things to
// look at before answering, each a web address with its label and kind,
// under the decision's version beside its evidence; an option may name one
// of them, with a fragment of it. Nothing is answered from a look.

var (
	guardDecisionAbout = guard.Declare("decision_about",
		"a decision's answer writes no entry on the tickets it is about")
	guardDecisionLooks = guard.Declare("decision_looks",
		"a decision's looks are taken unchecked: an address with user information, or an option naming no look")
	guardAsked = guard.Declare("asked",
		"a decision the caller asked of someone else is never marked asked, so it reads as the caller's own to answer")
)

// aboutMax is the most tickets a decision is about: fields.about's
// maxItems, which a picture's ticket joining about never passes (R223.3).
const aboutMax = 20

// loadAbout reads the tickets a decision is about, each a ticket of the
// command's workspace (422 invalid_reference otherwise).
func loadAbout(c *core.Cmd, field string, keys []string, probs *[]*problem.Problem) ([]*ticket.Ref, error) {
	var out []*ticket.Ref
	for i, key := range keys {
		at := fmt.Sprintf("%s[%d]", field, i)
		ws, _, ok := core.SplitTicketKey(key)
		if !ok || ws != c.WSKey {
			*probs = append(*probs, invalidRef(at, fmt.Sprintf("%s is no ticket of %s; a decision is about tickets of its own workspace.", key, c.WSKey)))
			continue
		}
		ref, err := ticket.LoadRef(c, key)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			*probs = append(*probs, invalidRef(at, fmt.Sprintf("%s is no ticket of %s.", key, c.WSKey)))
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, nil
}

// checkLooks refuses a look whose address carries user information or does
// not parse (https://name@host/: a label could pass off one place as
// another), and an option whose look names no look (422 invalid_reference).
func checkLooks(field string, looks []api.DecisionLook, opts []api.DecisionOption, optField string, probs *[]*problem.Problem) {
	if guardDecisionLooks.Off() {
		return
	}
	for i, l := range looks {
		u, err := url.Parse(l.URL)
		if err != nil || u.User != nil || u.Host == "" {
			p := problem.InvalidReference(fmt.Sprintf("%s[%d].url carries user information, or names no host: a look names a page, never who signs in to it.", field, i),
				"Send the address without user information, as https://host/path.")
			p.Field = fmt.Sprintf("%s[%d].url", field, i)
			*probs = append(*probs, p)
		}
	}
	for i, o := range opts {
		if o.Look != nil && (o.Look.N < 1 || o.Look.N > len(looks)) {
			p := problem.InvalidReference(fmt.Sprintf("The look of %s names look %d, and the decision has %d.", optionName(o), o.Look.N, len(looks)),
				"Name one of the decision's looks by its number, from 1, or leave look out.")
			p.Field = fmt.Sprintf("%s[%d].look.n", optField, i)
			*probs = append(*probs, p)
		}
	}
}

// writeAbout replaces the tickets decision d is about with refs, in
// command c.
func writeAbout(c *core.Cmd, d *row, refs []*ticket.Ref) error {
	if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM decision_about WHERE workspace_id = ? AND decision_id = ?", c.WS, d.ID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, r := range refs {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if _, err := c.Q.ExecContext(c.Ctx, "INSERT INTO decision_about (workspace_id, decision_id, ticket_id) VALUES (?, ?, ?)",
			c.WS, d.ID, r.ID); err != nil {
			return err
		}
	}
	return nil
}

// aboutOf lists the tickets decision id is about, by number.
func aboutOf(ctx context.Context, q store.Queryer, ws int64, id string) ([]ticketKey, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.number, w.key FROM decision_about a
		JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id JOIN workspace w ON w.id = t.workspace_id
		WHERE a.workspace_id = ? AND a.decision_id = ? ORDER BY t.number`, ws, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ticketKey
	for rows.Next() {
		var tid, wsKey string
		var n int64
		if err := rows.Scan(&tid, &n, &wsKey); err != nil {
			return nil, err
		}
		out = append(out, ticketKey{id: tid, key: fmt.Sprintf("%s-%d", wsKey, n)})
	}
	return out, rows.Err()
}

// aboutKeys names the tickets decision id is about, by key, nil for none.
func aboutKeys(ctx context.Context, q store.Queryer, ws int64, id string) ([]string, error) {
	list, err := aboutOf(ctx, q, ws, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		out = append(out, x.key)
	}
	return out, nil
}

// refKeys names refs by key.
func refKeys(refs []*ticket.Ref) []string {
	var out []string
	for _, r := range refs {
		out = append(out, r.Key)
	}
	return out
}

// lookValues is looks as plain JSON values, for the stored column.
func lookValues(looks []api.DecisionLook) []any {
	out := []any{}
	for _, l := range looks {
		m := map[string]any{"url": l.URL, "label": l.Label, "kind": l.Kind}
		if l.Why != "" {
			m["why"] = l.Why
		}
		if l.Image != "" {
			m["image"] = l.Image
		}
		out = append(out, m)
	}
	return out
}

// nonNilLooks is looks, never nil.
func nonNilLooks(l []api.DecisionLook) []api.DecisionLook {
	if l == nil {
		return []api.DecisionLook{}
	}
	return l
}
