package entry

import (
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// fields.sort_steps marks the question that asks an agent to put a
// project's tickets that are on no step of its plan where they belong
// (BAT-182, BAT-D125): the project's page finds the ask and its answer by
// it, never by their words. guardcases.txt names each guard's test.
var (
	guardSortStepsPlace = guard.Declare("sort_steps_place",
		"a question marked sort_steps is taken on a ticket that is no project, or addressed to no agent")
	guardSortStepsOnce = guard.Declare("sort_steps_once",
		"a project takes a second question marked sort_steps while one is open, so its planner is asked twice")
)

// sortAsk is what a question marked sort_steps is judged by.
type sortAsk struct {
	project, agent bool
	// open is the project's open question so marked, the newest, and to
	// whom it goes; "" when none stands.
	open, to string
}

// loadSortSteps reads what a question marked sort_steps is judged by. The
// command holds the workspace's lock, so of two sent at once the second
// reads the first.
func (t *appendTarget) loadSortSteps(c *core.Cmd) error {
	t.sort = &sortAsk{project: t.ref.Type == t.cfg.ArcType()}
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.handle = ? AND p.kind = ?`, c.WS, t.fields.Addressee, core.KindAgent).Scan(&n); err != nil {
		return err
	}
	t.sort.agent = n > 0
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT id, COALESCE(addressee, ''), fields FROM entry WHERE workspace_id = ? AND ticket_id = ?
		AND type = ? AND state = ? ORDER BY created_seq DESC`, c.WS, t.ref.ID, api.EntryQuestion, api.EntryOpen)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, to, raw string
		if err := rows.Scan(&id, &to, &raw); err != nil {
			return err
		}
		var f api.EntryFields
		if err := json.Unmarshal([]byte(raw), &f); err != nil {
			return fmt.Errorf("entry %s fields: %w", id, err)
		}
		if f.SortSteps {
			t.sort.open, t.sort.to = id, to
			break
		}
	}
	return rows.Err()
}

// sortStepsRules reports what is wrong with a question marked sort_steps:
// one on a ticket that is no project, one addressed to no agent, and, in
// its place, one the project already has open, which it names. An addressee
// who is no member has its own refusal.
func (t *appendTarget) sortStepsRules(v *core.Violations) {
	s := t.sort
	if s == nil {
		return
	}
	if !guardSortStepsPlace.Off() {
		switch {
		case !s.project:
			v.Add(problem.Validation("fields.sort_steps", fmt.Sprintf(
				"%s is no project, so it has no plan whose steps its tickets go on; ask on the project itself.", t.ref.Key)))
			return
		case !s.agent && t.member:
			v.Add(problem.Validation("fields.sort_steps",
				"A question marked sort_steps goes to an agent, by its handle in fields.addressee."))
			return
		}
	}
	if s.open != "" && !guardSortStepsOnce.Off() {
		p := problem.AlreadyAsked(fmt.Sprintf("%s was already asked to sort the tickets of %s that are on no step, and has not answered yet: question %s.",
			s.to, t.ref.Key, s.open), s.open)
		p.Field = "fields.sort_steps"
		v.Add(p)
	}
}
