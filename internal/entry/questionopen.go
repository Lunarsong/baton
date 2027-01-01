package entry

import (
	"fmt"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// The question_open warning (R209): an agent's note on a ticket where a
// question to it is open is kept, and the reply names the question and how
// to answer it. A person's composer starts as the answer instead.

var guardQuestionOpenWarning = guard.Declare("question_open_warning",
	"an agent's note on a ticket with a question open to it is kept with no warning")

// QuestionOpenCode is the warning's code.
const QuestionOpenCode = "question_open"

// questionWordsCut bounds the question's words the warning quotes, in bytes.
const questionWordsCut = 120

// questionOpen is the warning for an agent's note on ticketID, and the id
// of the question it names: the newest open question there that asks the
// agent, by its handle or a role it acts as, and how many more do; none
// when no question asks it.
func questionOpen(c *core.Cmd, ticketID string) ([]problem.Violation, string, error) {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent || guardQuestionOpenWarning.Off() {
		return nil, "", nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT e.id, e.body, COALESCE(e.addressee, ''), COALESCE(a.handle, ''), e.created_at
		FROM entry e LEFT JOIN actor a ON a.id = e.author_id
		WHERE e.workspace_id = ? AND e.ticket_id = ? AND e.type = ? AND e.state = ? AND e.author_id <> ?
		ORDER BY e.created_seq DESC`, c.WS, ticketID, api.EntryQuestion, api.EntryOpen, c.Actor.ID)
	if err != nil {
		return nil, "", err
	}
	type open struct {
		id, body, addressee, asker string
		at                         int64
	}
	var all []open
	for rows.Next() {
		var x open
		if err := rows.Scan(&x.id, &x.body, &x.addressee, &x.asker, &x.at); err != nil {
			rows.Close()
			return nil, "", err
		}
		all = append(all, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(all) == 0 {
		return nil, "", err
	}
	held, err := heldRoles(c.Ctx, c.Q, c.Actor, c.WS)
	if err != nil {
		return nil, "", err
	}
	var mine []open
	for _, x := range all {
		role, isRole := strings.CutPrefix(x.addressee, core.AudienceRole)
		if x.addressee == c.Actor.Handle || (isRole && contains(held, role)) {
			mine = append(mine, x)
		}
	}
	if len(mine) == 0 {
		return nil, "", nil
	}
	x := mine[0]
	asks := "you"
	if role, ok := strings.CutPrefix(x.addressee, core.AudienceRole); ok {
		asks = "role " + role + ", which you act as"
	}
	asker := x.asker
	if asker == "" {
		asker = "A"
	} else {
		asker += "'s"
	}
	read, body, err := wordsOf(c, x.id, x.body)
	if err != nil {
		return nil, "", err
	}
	words, _ := core.CutText(strings.Join(strings.Fields(body), " "), questionWordsCut)
	detail := fmt.Sprintf("%s question %s of %s UTC asks %s and is still open: \"%s\" A note does not answer it. Answer with type answer, fields.target %s and fields.as_read %s.",
		asker, x.id, time.UnixMilli(x.at).UTC().Format("15:04"), asks, words, x.id, read)
	switch n := len(mine) - 1; {
	case n == 1:
		detail += " 1 more question to you is open on this ticket."
	case n > 1:
		detail += fmt.Sprintf(" %d more questions to you are open on this ticket.", n)
	}
	return []problem.Violation{{Code: QuestionOpenCode, Field: "type", Detail: detail}}, x.id, nil
}
