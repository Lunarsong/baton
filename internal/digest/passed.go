package digest

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// The passed-on part's whys (R481).
const (
	// WhyNotPickedUp is an item of mine, an agent's, that I did not pick
	// up in time: sent on to my person, or my person told.
	WhyNotPickedUp = "not picked up"
	// WhyPassedToMe is an item an agent did not pick up in time, sent on
	// to me, its person.
	WhyPassedToMe = "passed to you"
)

// passedWords name a pick-up item's kind in a passed-on row.
var passedWords = map[string]string{api.PickupQuestion: "question", api.PickupAssigned: "ticket", api.PickupDecision: "decision"}

// passedOf reads workspace sp's passed-on rows for actor a in (from,
// sp.head], newest first: each pickup.passed or pickup.told about an item
// of a's (a, an agent, did not pick it up in time), and each pickup.passed
// that sent an item on to a.
func passedOf(ctx context.Context, q store.Queryer, sp space, a *core.Actor, from int64) ([]api.DigestRow, error) {
	// +seq keeps SQLite on event_type, as claimsOf's read does.
	rows, err := q.QueryContext(ctx, `SELECT seq, type, payload FROM event WHERE workspace_id = ? AND seq > ? AND seq <= ?
		AND type IN (?, ?) ORDER BY +seq DESC`, sp.id, from, sp.head, "pickup.passed", "pickup.told")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.DigestRow
	for rows.Next() {
		var seq int64
		var typ, payload string
		if err := rows.Scan(&seq, &typ, &payload); err != nil {
			return nil, err
		}
		var p struct {
			Kind   string `json:"kind"`
			Object string `json:"object"`
			Ticket string `json:"ticket"`
			Agent  string `json:"agent"`
			Person string `json:"person"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return nil, fmt.Errorf("event %d: payload: %w", seq, err)
		}
		r := api.DigestRow{Ticket: p.Ticket, Seq: seq}
		if p.Kind == api.PickupQuestion {
			r.Entry, r.Read = p.Object, "entry.get"
		}
		switch {
		case p.Agent == a.Handle && typ == "pickup.passed":
			r.Text, r.Why = passedWords[p.Kind]+": sent on to "+p.Person, WhyNotPickedUp
		case p.Agent == a.Handle:
			r.Text, r.Why = passedWords[p.Kind]+": "+p.Person+" told", WhyNotPickedUp
		case typ == "pickup.passed" && p.Person == a.Handle:
			r.Text, r.Why = passedWords[p.Kind]+": "+p.Agent+" did not pick it up", WhyPassedToMe
		default:
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
