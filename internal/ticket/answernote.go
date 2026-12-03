package ticket

import (
	"fmt"
	"strings"
	"time"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// answer_as_note (R306): an agent's note on a ticket where a person's
// question is open is kept, with an answer_as_note warning on its type
// whose fix is the entry.append line that sends the note as the answer,
// the newest such question its target. Any agent's note warns, not only
// the question's addressee's: a note that answers nothing is sent as
// another type, a status, evidence or a finding, as the refusal's fix
// says. It replaces R209's question_open when both name the same question.
// It is an agent check (R297): a workspace whose agent_checks is refuse
// refuses it, and a kept one is recorded in agent_check for the Lint
// page's counts.

var guardAnswerAsNote = guard.Declare("answer_as_note_warning",
	"an agent's note on a ticket where a person's question is open carries no answer_as_note warning")

// answerCommand is the command that sends body as the answer to the
// question target on the ticket key; tag ends its idempotency key.
func answerCommand(key, target, body, tag string) string {
	return fmt.Sprintf("baton call entry.append key=%s --body '%s'", key, fixJSON(map[string]any{"type": "answer",
		"fields": map[string]any{"target": target}, "body": body, "idempotency_key": key + ":answer:" + target + tag}))
}

// AnswerAsNote is the answer_as_note warning of an agent's note on the
// ticket ticketID, key, whose text is body, and the id of the question it
// names: none when no person's question is open there.
func AnswerAsNote(c *core.Cmd, ticketID, key, body string) ([]problem.Violation, string, error) {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent || guardAnswerAsNote.Off() {
		return nil, "", nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT e.id, e.body, a.handle, e.created_at FROM entry e JOIN actor a ON a.id = e.author_id
		WHERE e.workspace_id = ? AND e.ticket_id = ? AND e.type = 'question' AND e.state = 'open' AND a.kind = ?
		ORDER BY e.created_seq DESC`, c.WS, ticketID, core.KindHuman)
	if err != nil {
		return nil, "", err
	}
	var id, words, asker string
	var at int64
	open := 0
	for rows.Next() {
		var qid, qbody, handle string
		var qat int64
		if err := rows.Scan(&qid, &qbody, &handle, &qat); err != nil {
			rows.Close()
			return nil, "", err
		}
		if open == 0 {
			id, words, asker, at = qid, qbody, handle, qat
		}
		open++
	}
	err = rows.Err()
	rows.Close()
	if err != nil || open == 0 {
		return nil, "", err
	}
	q, _ := core.CutText(strings.Join(strings.Fields(words), " "), askQuoteMax)
	s, cut := core.CutText(body, askSentenceMax)
	var b strings.Builder
	fmt.Fprintf(&b, "A note does not answer %s's open question %s of %s UTC, %s. If this note answers it, send it as the answer: %s",
		asker, id, time.UnixMilli(at).UTC().Format("15:04"), quoteJSON(q), answerCommand(key, id, s, ""))
	if cut {
		b.WriteString(" The body is cut here: send the whole note.")
	}
	switch n := open - 1; {
	case n == 1:
		b.WriteString(" 1 more question from a person is open on this ticket.")
	case n > 1:
		fmt.Fprintf(&b, " %d more questions from people are open on this ticket.", n)
	}
	return []problem.Violation{{Code: problem.CodeAnswerAsNote, Field: "type", Detail: b.String()}}, id, nil
}
