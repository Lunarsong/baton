package migrations

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"baton/internal/guard"
)

var approvalBackfill = guard.Declare("approval_backfill",
	"the upgrade gives no ticket already in a state that awaits a human its approval wait, so it waits unseen")

// The approval backfill (slice 2c plan, sections 0 and 3; ruling 17):
// every ticket already in a state that awaits a human gets one open
// approval wait, owed as a new one is, so it is in Needs me's Approve and
// counted from the day 2c is installed. Each row is written by the system
// at sequence 0, its target the state's name, its created_at the ticket's
// state_entered_at, and its owed_to the actor of the event that put the
// ticket there (its last ticket.transitioned, or its ticket.created if it
// was created there), else its first assignee by handle, else none. The
// rows are derived state: no event is written and no other row is
// rewritten (I1), and the wait checks replay from them as a baseline open
// at version 1 (P-05). The down removes only such rows still untouched.
func init() { registerWithDown(8006, approvalBackfillUp, approvalBackfillDown) }

// backfillConfig is the one part of a workspace's config 08006 reads: each
// state's name and whether it awaits a human, in a struct of its own, so a
// later config field never changes what it does (P-04).
type backfillConfig struct {
	Workflow struct {
		States []struct {
			Name        string `json:"name"`
			AwaitsHuman bool   `json:"awaits_human"`
		} `json:"states"`
	} `json:"workflow"`
}

func approvalBackfillUp(ctx context.Context, tx *sql.Tx, engine Engine) error {
	if approvalBackfill.Off() {
		return nil
	}
	type space struct {
		id     int64
		states []string
	}
	var spaces []space
	rows, err := tx.QueryContext(ctx, "SELECT id, config FROM workspace ORDER BY id")
	if err != nil {
		return fmt.Errorf("approval backfill: %w", err)
	}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return fmt.Errorf("approval backfill: %w", err)
		}
		var cfg backfillConfig
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			rows.Close()
			return fmt.Errorf("approval backfill: workspace %d's config: %w", id, err)
		}
		sp := space{id: id}
		for _, s := range cfg.Workflow.States {
			if s.AwaitsHuman && s.Name != "" {
				sp.states = append(sp.states, s.Name)
			}
		}
		if len(sp.states) > 0 {
			spaces = append(spaces, sp)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("approval backfill: %w", err)
	}
	for _, sp := range spaces {
		if err := backfillWorkspace(ctx, tx, engine, sp.id, sp.states); err != nil {
			return fmt.Errorf("approval backfill: workspace %d: %w", sp.id, err)
		}
	}
	return nil
}

// backfillWorkspace gives each of a workspace's tickets in one of states,
// and with no open approval wait, its approval wait.
func backfillWorkspace(ctx context.Context, tx *sql.Tx, engine Engine, ws int64, states []string) error {
	type waiting struct {
		ticket, state, owedTo string
		since                 int64
	}
	args := []any{ws}
	for _, s := range states {
		args = append(args, s)
	}
	q := `SELECT t.id, t.state, t.state_entered_at,
		COALESCE((SELECT e.actor_id FROM event e JOIN actor a ON a.id = e.actor_id
			WHERE e.workspace_id = t.workspace_id AND e.seq = t.state_entered_seq
			AND e.type IN ('ticket.created', 'ticket.transitioned')), ''),
		COALESCE((SELECT ta.actor_id FROM ticket_assignee ta JOIN actor a ON a.id = ta.actor_id
			WHERE ta.workspace_id = t.workspace_id AND ta.ticket_id = t.id ORDER BY a.handle LIMIT 1), '')
		FROM ticket t WHERE t.workspace_id = ? AND t.state IN (` + strings.TrimSuffix(strings.Repeat("?, ", len(states)), ", ") + `)
		AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id
			AND w.kind = 'approval' AND w.state = 'open')
		ORDER BY t.number`
	rows, err := tx.QueryContext(ctx, numbered(engine, q), args...)
	if err != nil {
		return err
	}
	var list []waiting
	for rows.Next() {
		var w waiting
		var mover, assignee string
		if err := rows.Scan(&w.ticket, &w.state, &w.since, &mover, &assignee); err != nil {
			rows.Close()
			return err
		}
		w.owedTo = mover
		if w.owedTo == "" {
			w.owedTo = assignee
		}
		list = append(list, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	insert := numbered(engine, `INSERT INTO wait (id, workspace_id, ticket_id, kind, target, owed_to, state, created_seq, version,
		created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, 'approval', ?, ?, 'open', 0, 1, ?, 'system', ?, 'system')`)
	for _, w := range list {
		id, err := waitID(w.since)
		if err != nil {
			return err
		}
		var owedTo any
		if w.owedTo != "" {
			owedTo = w.owedTo
		}
		if _, err := tx.ExecContext(ctx, insert, id, ws, w.ticket, w.state, owedTo, w.since, w.since); err != nil {
			return err
		}
	}
	return nil
}

func approvalBackfillDown(ctx context.Context, tx *sql.Tx, _ Engine) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM wait WHERE kind = 'approval' AND state = 'open' AND version = 1
		AND created_by = 'system' AND created_seq = 0`)
	return err
}

// numbered turns each ? of a query that holds none in a literal into
// PostgreSQL's numbered parameters; on SQLite it changes nothing.
func numbered(engine Engine, q string) string {
	if engine != "postgres" {
		return q
	}
	var b strings.Builder
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// idAlphabet is Crockford's base32, as internal/clock's ids use it.
const idAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// waitID makes a wait's id as internal/clock does, w_ and 26 characters:
// 48 bits of milliseconds, here the ticket's state_entered_at, and 80
// random bits.
func waitID(ms int64) (string, error) {
	var b [16]byte
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		return "", err
	}
	out := make([]byte, 26)
	var acc uint64
	bits := 2 // 26 characters hold 130 bits: two leading zero bits
	j := 0
	for _, c := range b {
		acc = acc<<8 | uint64(c)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out[j] = idAlphabet[(acc>>uint(bits))&31]
			j++
		}
	}
	return "w_" + string(out), nil
}
