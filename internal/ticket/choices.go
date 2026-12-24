package ticket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
)

// choices_as_question (BAT-227): an agent's question entry that offers a
// person choices is kept, with a choices_as_question warning on body
// whose fix is the decision.raise that asks it in Decide, where a person
// chooses, and the call that withdraws the question. It is an agent check
// as ask_as_question is: agent_checks: refuse refuses it, and a kept one
// is counted on the Lint page. A person's question is never checked, nor
// one to an agent or to a role no person holds.

var guardChoicesWarning = guard.Declare("choices_as_question_warning",
	"an agent's question that offers a person choices carries no choices_as_question warning")

// ChoicesAsQuestion is the choices_as_question warning of an agent's
// question entryID on a ticket, asked of addressee, whose body offers the
// person it goes to a choice (mdref.Choices).
func ChoicesAsQuestion(c *core.Cmd, ticketID, key, entryID, body, addressee string) ([]problem.Violation, error) {
	if c.Actor == nil || (c.Actor.Kind != core.KindAgent && !guardAskAgentsOnly.Off()) || guardChoicesWarning.Off() {
		return nil, nil
	}
	choices := mdref.Choices(body)
	if len(choices) == 0 {
		return nil, nil
	}
	person, err := goesToPerson(c, addressee)
	if err != nil || !person {
		return nil, err
	}
	refuse, err := AgentChecksRefuse(c)
	if err != nil {
		return nil, err
	}
	s, _ := core.CutText(choices[0], askSentenceMax)
	q, _ := core.CutText(choices[0], askQuoteMax)
	h := sha256.Sum256([]byte(choices[0]))
	to := addressee
	if to == "" {
		to = "the person it goes to"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "body offers %s choices in a question, %s: a person chooses in Decide. Raise a decision with an option for each instead: ", to, quoteJSON(q))
	b.WriteString(raiseCommand(key, s, addressee, map[string]any{"about": []string{key}}, key+":decision:"+hex.EncodeToString(h[:3])))
	if !refuse {
		// Kept: the question still waits in Answer until it is withdrawn.
		fmt.Fprintf(&b, " Then withdraw this question: baton call entry.set_state key=%s id=%s --body '%s'", key, entryID,
			api.QuotedJSON(map[string]any{"state": "withdrawn", "expected_version": 1}))
	}
	return []problem.Violation{{Code: problem.CodeChoicesAsQuestion, Field: "body", Detail: b.String()}}, nil
}

// goesToPerson says a question to addressee goes to a person: one with no
// addressee (the ticket's person assignees, else the asking agent's
// responsible human), any_human, or the handle of a person who may
// write, or a role one holds: never a viewer or a disabled person.
func goesToPerson(c *core.Cmd, addressee string) (bool, error) {
	switch {
	case addressee == "" || addressee == "any_human":
		return true, nil
	case strings.HasPrefix(addressee, core.AudienceRole):
		rows, err := c.Q.QueryContext(c.Ctx, `SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.kind = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, c.WS, core.KindHuman)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		for rows.Next() {
			var labels string
			if err := rows.Scan(&labels); err != nil {
				return false, err
			}
			var held []string
			_ = json.Unmarshal([]byte(labels), &held)
			if slices.Contains(held, strings.TrimPrefix(addressee, core.AudienceRole)) {
				return true, nil
			}
		}
		return false, rows.Err()
	}
	var n int
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.handle = ? AND p.kind = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, c.WS, addressee, core.KindHuman).Scan(&n)
	return n > 0, err
}
