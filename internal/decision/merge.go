package decision

import (
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/ticket"
)

// A merge's decisions (find-step plan, section 5, step 5): each open or in
// force decision about the duplicate, or blocking it with a wait the merge
// did not move, becomes about the ticket it goes into, within about's 20,
// and one that also blocked the duplicate blocks it by the wait step 2
// moved (R437); one in force writes its decision entry there, byte for
// byte (I13). The
// unmerge leaves them about it, since their answers still hold.

// carried lists the decisions a merge of dup carries, oldest first.
func carried(c *core.Cmd, dup *ticket.Ref) ([]*row, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT id FROM decision WHERE workspace_id = ? AND (id IN (SELECT decision_id FROM decision_about
		WHERE workspace_id = ? AND ticket_id = ?) OR id IN (SELECT target FROM wait WHERE workspace_id = ? AND ticket_id = ? AND kind = 'decision'
		AND state <> 'cancelled')) ORDER BY number`, c.WS, c.WS, dup.ID, c.WS, dup.ID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []*row
	for _, id := range ids {
		d, err := byID(c.Ctx, c.Q, c.WS, id)
		if err != nil {
			return nil, err
		}
		if d != nil && (d.State == api.DecisionOpen || d.State == api.DecisionDelegated || inForce(d)) {
			out = append(out, d)
		}
	}
	return out, nil
}

// Carried lists, as keys, the decisions a merge of dup carries, for its
// ticket.merged.
func Carried(c *core.Cmd, dup *ticket.Ref) ([]string, error) {
	list, err := carried(c, dup)
	var keys []string
	for _, d := range list {
		keys = append(keys, d.Key())
	}
	return keys, err
}

// AboutOf splits keys, the decisions a merge's ticket.merged names, into
// those about t and the rest, which the merge did not make about it: one
// whose only wait on the duplicate step 2 cancelled as identical to t's,
// or one already about 20 tickets.
func AboutOf(c *core.Cmd, t *ticket.Ref, keys []string) (about, not []string, err error) {
	for _, k := range keys {
		d, err := byKey(c.Ctx, c.Q, c.WS, k)
		if err != nil {
			return nil, nil, err
		}
		var n int
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM decision_about WHERE workspace_id = ? AND decision_id = ? AND ticket_id = ?",
			c.WS, d.ID, t.ID).Scan(&n); err != nil {
			return nil, nil, err
		}
		if n > 0 {
			about = append(about, k)
		} else {
			not = append(not, k)
		}
	}
	return about, not, nil
}

// CarryAbout makes the decisions a merge of dup carries about of in place
// of dup, and writes each in force's decision entry on of where it has
// none. It returns, as keys, those already about 20 tickets, which stay
// as they were for of: the merge's note names them.
func CarryAbout(c *core.Cmd, dup, of *ticket.Ref) (past []string, err error) {
	list, err := carried(c, dup)
	if err != nil {
		return nil, err
	}
	for _, d := range list {
		if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM decision_about WHERE workspace_id = ? AND decision_id = ? AND ticket_id = ?",
			c.WS, d.ID, dup.ID); err != nil {
			return nil, err
		}
		var about, onOf int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT (SELECT COUNT(*) FROM decision_about WHERE workspace_id = ? AND decision_id = ?),
			(SELECT COUNT(*) FROM decision_about WHERE workspace_id = ? AND decision_id = ? AND ticket_id = ?)`,
			c.WS, d.ID, c.WS, d.ID, of.ID).Scan(&about, &onOf); err != nil {
			return nil, err
		}
		switch {
		case onOf > 0:
		case about >= aboutMax:
			past = append(past, d.Key())
			continue
		default:
			if _, err := c.Q.ExecContext(c.Ctx, "INSERT INTO decision_about (workspace_id, decision_id, ticket_id) VALUES (?, ?, ?)",
				c.WS, d.ID, of.ID); err != nil {
				return nil, err
			}
		}
		if !inForce(d) {
			continue
		}
		if err := copyEntry(c, d, dup, of); err != nil {
			return nil, err
		}
	}
	return past, nil
}

// copyEntry writes decision d's current entry on dup onto of, byte for
// byte (I13), where of has none of d's.
func copyEntry(c *core.Cmd, d *row, dup, of *ticket.Ref) error {
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'decision'
		AND decision_id = ? AND state = 'current'`, c.WS, of.ID, d.ID).Scan(&n); err != nil || n > 0 {
		return err
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT body, fields FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'decision'
		AND decision_id = ? AND state = 'current' ORDER BY created_seq DESC`, c.WS, dup.ID, d.ID)
	if err != nil {
		return err
	}
	var body, fields string
	found := rows.Next()
	if found {
		err = rows.Scan(&body, &fields)
	}
	rows.Close()
	if err != nil || !found {
		return err
	}
	var f api.DecisionEntryFields
	if err := json.Unmarshal([]byte(fields), &f); err != nil {
		return fmt.Errorf("decision %s's entry on %s: %w", d.Key(), dup.Key, err)
	}
	f.Text = body
	_, err = entry.AppendDecision(c, of, f)
	return err
}
