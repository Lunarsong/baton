package merge

import (
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// Steps 6 and 7 of a merge (find-step plan, section 5), and what the
// unmerge returns of them and lists.

// listMax is how many ids a note lists of a kind before it counts the rest.
const listMax = 5

// ids reads one column of rows.
func ids(c *core.Cmd, q string, args ...any) ([]string, error) {
	rows, err := c.Q.QueryContext(c.Ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// refs loads the tickets of ws numbered as listed.
func refs(c *core.Cmd, numbers []string) ([]*ticket.Ref, error) {
	var out []*ticket.Ref
	for _, n := range numbers {
		r, err := ticket.LoadRef(c, c.WSKey+"-"+n)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// reparent makes of the parent of dup's children (step 6), each cycle
// checked with cycles. It returns how many.
func reparent(c *core.Cmd, dup, of *ticket.Ref, cycles bool) (int, error) {
	numbers, err := ids(c, "SELECT CAST(number AS TEXT) FROM ticket WHERE workspace_id = ? AND parent_id = ? ORDER BY number", c.WS, dup.ID)
	if err != nil {
		return 0, err
	}
	children, err := refs(c, numbers)
	if err != nil {
		return 0, err
	}
	for _, ch := range children {
		if _, err := ticket.Reparent(c, ch, of, cycles); err != nil {
			return 0, err
		}
	}
	return len(children), nil
}

// moved are the children a merge of dup into of re-parented, its
// ticket.updated between mergedSeq and leftSeq, by number: those still
// under of and those since moved elsewhere.
func moved(c *core.Cmd, of *ticket.Ref, mergedSeq, leftSeq int64) (under []string, elsewhere []string, err error) {
	q := `SELECT CAST(t.number AS TEXT) FROM ticket t WHERE t.workspace_id = ? AND %s AND EXISTS (SELECT 1 FROM event e
		WHERE e.workspace_id = t.workspace_id AND e.object_type = 'ticket' AND e.object_id = t.id AND e.type || '' = ? AND e.seq > ? AND e.seq < ?)
		ORDER BY t.number`
	if under, err = ids(c, fmt.Sprintf(q, "t.parent_id = ?"), c.WS, of.ID, ticket.EventUpdated, mergedSeq, leftSeq); err != nil {
		return nil, nil, err
	}
	elsewhere, err = ids(c, fmt.Sprintf(q, "COALESCE(t.parent_id, '') <> ?"), c.WS, of.ID, ticket.EventUpdated, mergedSeq, leftSeq)
	return under, elsewhere, err
}

// copySignals copies dup's signal rows onto of, sourced from dup.
func copySignals(c *core.Cmd, dup, of *ticket.Ref) error {
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
		SELECT workspace_id, ?, kind, value, ?, ? FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ?`,
		of.ID, api.SignalFromMerge, dup.ID, c.WS, dup.ID)
	return err
}

// dropSignals removes the signal rows a merge of dup copied onto of.
func dropSignals(c *core.Cmd, dup, of *ticket.Ref) error {
	_, err := c.Q.ExecContext(c.Ctx, "DELETE FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source = ? AND source_id = ?",
		c.WS, of.ID, api.SignalFromMerge, dup.ID)
	return err
}

// named lists up to listMax names, then counts the rest.
func named(list []string) string {
	if len(list) <= listMax {
		return strings.Join(list, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(list[:listMax], ", "), len(list)-listMax)
}

// mergeNote is step 7's note on of: the duplicate's summary and open
// findings, the questions step 3 closed with their addressees, and the
// decisions past about's 20.
func mergeNote(c *core.Cmd, dup, of *ticket.Ref, reason string, questions []entry.ClosedQuestion, past []string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s was merged into %s", dup.Key, of.Key)
	if reason != "" {
		fmt.Fprintf(&b, ": %s", reason)
	}
	b.WriteString(".")
	// A duplicate made from an arc's step: the note names the step, and of
	// keeps its own parent and step (find-step plan, section 5, Arcs).
	var fields string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(fields, '') FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, dup.ID).Scan(&fields); err != nil {
		return "", err
	}
	var f map[string]any
	_ = json.Unmarshal([]byte(fields), &f)
	if step, _ := f[ticket.FieldFromItem].(string); step != "" && !guardDupNoteStep.Off() {
		var arc int64
		var text string
		err := c.Q.QueryRowContext(c.Ctx, `SELECT t.number, i.text FROM item i JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
			WHERE i.workspace_id = ? AND i.id = ?`, c.WS, step).Scan(&arc, &text)
		if err != nil && !store.IsNoRows(err) {
			return "", err
		}
		if err == nil {
			words, _ := core.CutText(strings.Join(strings.Fields(text), " "), 200)
			fmt.Fprintf(&b, "\n\n%s was made from %s-%d's step “%s”.", dup.Key, c.WSKey, arc, words)
		}
	}
	var goal, status, next string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(goal, ''), COALESCE(status, ''), COALESCE(next_step, '') FROM summary WHERE workspace_id = ? AND ticket_id = ?",
		c.WS, dup.ID).Scan(&goal, &status, &next)
	if err != nil && !store.IsNoRows(err) {
		return "", err
	}
	for _, p := range [][2]string{{"Goal", goal}, {"Status", status}, {"Next step", next}} {
		if p[1] != "" {
			fmt.Fprintf(&b, "\n\n%s of %s: %s", p[0], dup.Key, p[1])
		}
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT COALESCE(finding_no, 0), body, COALESCE(fields, '') FROM entry WHERE workspace_id = ? AND ticket_id = ?
		AND type = ? AND state = ? ORDER BY created_seq`, c.WS, dup.ID, api.EntryFinding, api.EntryOpen)
	if err != nil {
		return "", err
	}
	var findings []string
	for rows.Next() {
		var no int64
		var body, fields string
		if err := rows.Scan(&no, &body, &fields); err != nil {
			rows.Close()
			return "", err
		}
		var f api.EntryFields
		_ = json.Unmarshal([]byte(fields), &f)
		line, _ := core.CutText(strings.Join(strings.Fields(body), " "), 200)
		head := fmt.Sprintf("F%d", no)
		if f.Severity != "" {
			head += " (" + f.Severity + ")"
		}
		if f.At != "" {
			head += " at " + f.At
		}
		findings = append(findings, fmt.Sprintf("- %s: %s", head, line))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(findings) > 0 {
		fmt.Fprintf(&b, "\n\nOpen findings of %s:\n%s", dup.Key, strings.Join(findings, "\n"))
	}
	if len(questions) > 0 && !guardDupQuestionsClose.Off() {
		fmt.Fprintf(&b, "\n\nOpen questions of %s, closed as %s:", dup.Key, wait.MergedInto(of.Key))
		for _, q := range questions {
			fmt.Fprintf(&b, "\n- [%s](/t/%s#entry-%s)", q.ID, dup.Key, q.ID)
			if q.Addressee != "" {
				fmt.Fprintf(&b, " to %s", q.Addressee)
			}
		}
	}
	if len(past) > 0 {
		fmt.Fprintf(&b, "\n\nDecisions already about 20 tickets, the most a decision may be about, so not made about %s: %s.", of.Key, named(past))
	}
	return b.String(), nil
}
