package ticket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// Agent checks (R297). An agent's note, hand-off or summary that asks a
// person something is kept, with an ask_as_question warning under the
// field that asks, whose fix is the command that asks where people
// answer. A workspace whose config sets agent_checks to refuse refuses it
// instead, 422 with the same fix, and stores nothing. People are never
// checked. Each warning a write keeps is recorded in agent_check, which
// the Lint page counts per agent.

var (
	guardAskWarning = guard.Declare("ask_as_question_warning",
		"an agent's note, hand-off or summary that asks a person carries no ask_as_question warning")
	guardAskAgentsOnly = guard.Declare("agent_checks_agents_only",
		"a person's note that asks a person is warned as an agent's is")
	guardAgentRefuse = guard.Declare("agent_checks_refuse",
		"a workspace whose agent_checks is refuse keeps an agent's write the checks find, with a warning")
)

// askSentenceMax is the most characters of the asking sentence a warning
// quotes and its fix sends.
const askSentenceMax = 160

// AskWarning is the ask_as_question warnings of an agent's write on a
// ticket: one for each text that asks a person, under its field, giving
// the first ask's fix and how many more the text holds. They are every
// one found; AgentChecked refuses or fits them. answered is the open
// question whose answer command a warning before these already gives
// (answer_as_note's), or "": an ask that replies to it points there
// rather than send the note a second time.
func AskWarning(c *core.Cmd, ticketID, key string, texts []BareText, answered string) ([]problem.Violation, error) {
	if c.Actor == nil || (c.Actor.Kind != core.KindAgent && !guardAskAgentsOnly.Off()) || guardAskWarning.Off() {
		return nil, nil
	}
	var named []string
	asking := false
	for _, t := range texts {
		if mdref.MayAsk(t.Text) {
			asking = true
			if t.Plain {
				named = append(named, mdref.PlainMentions(t.Text)...)
			} else {
				named = append(named, mdref.Mentions(t.Text)...)
			}
		}
	}
	if !asking {
		return nil, nil
	}
	x := mdref.AskContext{People: map[string]bool{}, OpenBy: map[string]string{}}
	if len(named) > 0 {
		args := []any{c.WS, core.KindHuman}
		for _, h := range named {
			args = append(args, h)
		}
		rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.handle FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.kind = ? AND p.handle IN (?`+strings.Repeat(", ?", len(named)-1)+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return nil, err
			}
			x.People[h] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	// "You" speaks to a person the ticket is assigned to, else the person
	// who filed it.
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MIN(a.handle), '') FROM ticket_assignee ta JOIN actor a ON a.id = ta.actor_id
		WHERE ta.workspace_id = ? AND ta.ticket_id = ? AND a.kind = ?`, c.WS, ticketID, core.KindHuman).Scan(&x.TicketPerson)
	if err == nil && x.TicketPerson == "" {
		err = c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MIN(a.handle), '') FROM ticket t JOIN actor a ON a.id = t.created_by
			WHERE t.workspace_id = ? AND t.id = ? AND a.kind = ?`, c.WS, ticketID, core.KindHuman).Scan(&x.TicketPerson)
	}
	if err != nil {
		return nil, err
	}
	if x.TicketPerson != "" {
		x.People[x.TicketPerson] = true
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT a.handle, e.id, EXISTS (SELECT 1 FROM entry f WHERE f.workspace_id = e.workspace_id AND f.target_entry_id = e.id AND f.type = 'correction')
		FROM entry e JOIN actor a ON a.id = e.author_id
		WHERE e.workspace_id = ? AND e.ticket_id = ? AND e.type = 'question' AND e.state = 'open' AND a.kind = ?
		ORDER BY e.created_seq DESC`, c.WS, ticketID, core.KindHuman)
	if err != nil {
		return nil, err
	}
	corrected := map[string]bool{}
	for rows.Next() {
		var h, id string
		var fixed bool
		if err := rows.Scan(&h, &id, &fixed); err != nil {
			rows.Close()
			return nil, err
		}
		if x.OpenBy[h] == "" {
			x.OpenBy[h], corrected[id] = id, fixed
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var out []problem.Violation
	for _, t := range texts {
		x.Plain = t.Plain
		if asks := mdref.Asks(t.Text, x); len(asks) > 0 {
			asks[0].Corrected = corrected[asks[0].Target]
			out = append(out, problem.Violation{Code: problem.CodeAskAsQuestion, Field: t.Field,
				Detail: askDetail(c, key, t.Field, t.Text, asks[0], len(asks)-1, answered)})
		}
	}
	return out, nil
}

// askDetail is an ask's warning in the agent's text: the sentence, whom
// it asks, and the command that asks where that person answers.
func askDetail(c *core.Cmd, key, field, text string, a mdref.Ask, more int, answered string) string {
	s, _ := core.CutText(a.Sentence, askSentenceMax)
	q, _ := core.CutText(a.Sentence, askQuoteMax)
	// Each key ends in six hex characters of the sentence's hash (R310),
	// so another ask on the ticket sends another key.
	h := sha256.Sum256([]byte(a.Sentence))
	tag := ":" + hex.EncodeToString(h[:3])
	var b strings.Builder
	fmt.Fprintf(&b, "%s asks %s %s, where no one is asked to answer. ", field, a.Addressee, quoteJSON(q))
	switch a.Kind {
	case mdref.AskAnswer:
		if a.Target == answered {
			// answer_as_note's fix sends this note to this question: two
			// copies of the note would not fit the reply's 1 KB (R299).
			fmt.Fprintf(&b, "It replies to %s's open question %s: send it as the answer with the command the warning under type gives.", a.Addressee, a.Target)
			break
		}
		// The note is the answer, not the sentence that asks of it (R310).
		body, cut := core.CutText(text, askSentenceMax)
		// Once the question was corrected, which words the note answers is
		// not known here: its writer says so (BAT-326).
		read, which := a.Target, ""
		if a.Corrected {
			read, which = "", " The question has had a correction: read it, and name the entry whose words you answer in fields.as_read."
		}
		fmt.Fprintf(&b, "It replies to %s's open question %s: send it as the answer with %s%s", a.Addressee, a.Target, api.AnswerCommand(key, a.Target, read, body, tag), which)
		if cut {
			b.WriteString(" The body is cut here: send the whole note.")
		}
	case mdref.AskDecision, mdref.AskDefault:
		fields := map[string]any{"about": []string{key}}
		idem := key + ":decision" + tag
		if a.Kind == mdref.AskDefault {
			// The ticket's number and a short suffix (R307): the decision
			// is raised in the ticket's workspace.
			_, number, _ := strings.Cut(key, "-")
			idem = number + ":def" + tag
			fields["default"] = map[string]any{"option": "A", "deadline": c.Now + 24*3600*1000, "on_deadline": "apply_default"}
			b.WriteString("It goes ahead unless told otherwise: raise a decision with that default and a deadline, ")
		} else {
			b.WriteString("It offers choices: raise a decision with an option for each, ")
		}
		fmt.Fprintf(&b, "addressed to %s: ", a.Addressee)
		b.WriteString(raiseCommand(key, s, a.Addressee, fields, idem))
	default:
		fmt.Fprintf(&b, "Ask %s with a question: ", a.Addressee)
		fmt.Fprintf(&b, "baton call entry.append key=%s --body '%s'", key, api.QuotedJSON(map[string]any{"type": "question",
			"fields": map[string]any{"addressee": a.Addressee}, "body": s, "idempotency_key": key + ":question:" + a.Addressee + tag}))
	}
	switch {
	case more == 1:
		b.WriteString(" 1 more sentence there asks a person.")
	case more > 1:
		fmt.Fprintf(&b, " %d more sentences there ask a person.", more)
	}
	return b.String()
}

// raiseCommand is the decision.raise line that asks question s of
// addressee (whom the decision's kind sends it to, when ""), with an
// option for each choice to fill in and fields.
func raiseCommand(key, s, addressee string, fields map[string]any, idem string) string {
	ws, _, _ := strings.Cut(key, "-")
	body := map[string]any{"question": s, "options": []map[string]any{{"key": "A", "label": "OPTION-A"}, {"key": "B", "label": "OPTION-B"}},
		"recommendation": map[string]any{"option": "A"}, "fields": fields, "idempotency_key": idem}
	if addressee != "" {
		body["addressee"] = addressee
	}
	return fmt.Sprintf("baton call decision.raise ws=%s --body '%s'", ws, api.QuotedJSON(body))
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// AgentChecksRefuse says the command's workspace refuses what the agent
// checks find.
func AgentChecksRefuse(c *core.Cmd) (bool, error) {
	if guardAgentRefuse.Off() {
		return false, nil
	}
	var raw string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT config FROM workspace WHERE id = ?", c.WS).Scan(&raw); err != nil {
		return false, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return false, fmt.Errorf("workspace %d: config: %w", c.WS, err)
	}
	return cfg.AgentChecksRefuse(), nil
}

// AgentChecked keeps a write's agent-check warnings, vs every one the
// checks found: refused, 422 with each as a violation, counted in the
// headline and fitted to the refusal envelope, when the workspace refuses
// them; otherwise recorded against the object once for each code found,
// for the Lint page's counts, and returned fitted (FitAgentWarnings) for
// the reply.
func AgentChecked(c *core.Cmd, vs []problem.Violation, object, objectID, ticketID string) ([]problem.Violation, error) {
	if len(vs) == 0 {
		return nil, nil
	}
	refuse, err := AgentChecksRefuse(c)
	if err != nil {
		return nil, err
	}
	if refuse {
		p := problem.New(vs[0].Code, fmt.Sprintf("This workspace refuses an agent's write the agent checks find (agent_checks: refuse): %d found; nothing was stored.", len(vs)), "")
		p.Violations = append([]problem.Violation(nil), vs...)
		return nil, fitAgentRefusal(p)
	}
	if err := recordAgentChecks(c, vs, object, objectID, ticketID); err != nil {
		return nil, err
	}
	return FitAgentWarnings(vs, AskWarningsMax), nil
}

// AgentWarned records an agent's kept write that the arc checks warned on
// (R408), for the Lint page's counts, as AgentChecked records a kept
// warning: a step's step_measure, done_when_pull_request and
// outside_tracker (object item, the arc its ticket), a title's
// outside_tracker and a ticket's ticket_without_step (object ticket) and
// a plan's plan_long, steps_alike and steps_without_tickets on its move
// into plan review (object plan, the arc). A person's write records nothing, and a refused one never comes
// here (AgentRefused refuses first).
func AgentWarned(c *core.Cmd, vs []problem.Violation, object, objectID, ticketID string) error {
	if c.Actor.Kind != core.KindAgent || len(vs) == 0 {
		return nil
	}
	return recordAgentChecks(c, vs, object, objectID, ticketID)
}

// recordAgentChecks keeps one agent_check row against the object for each
// code vs holds, by c's actor.
func recordAgentChecks(c *core.Cmd, vs []problem.Violation, object, objectID, ticketID string) error {
	seen := map[string]bool{}
	for _, v := range vs {
		if seen[v.Code] {
			continue
		}
		seen[v.Code] = true
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, c.WS, c.Actor.ID, v.Code, object, objectID, ticketID, c.Now); err != nil {
			return err
		}
	}
	return nil
}

// fitAgentRefusal fits an agent-check refusal to the refusal envelope
// (appendix C2, 1,536 bytes): the violations after the first are left out
// from the last while it is over, counted under "omitted"; then, only if
// the first alone is still over, its detail is cut to what is left. Each
// violation kept carries its warning's whole fix.
func fitAgentRefusal(p *problem.Problem) *problem.Problem {
	all := len(p.Violations)
	for len(p.Violations) > 1 && core.RefusalSize(p) > core.RefusalBudget {
		p.Violations = p.Violations[:len(p.Violations)-1]
	}
	if left := all - len(p.Violations); left > 0 {
		p.Fix = fmt.Sprintf("Follow each listed fix, then send the write again: %d more are found once these are fixed.", left)
		p = p.With("omitted", map[string]int{"violations": left})
	}
	d := &p.Violations[0].Detail
	sent, _ := json.Marshal(*d) // as a problem document sends it: <, > and & escaped
	for n := len(sent) - 2; n > 0 && core.RefusalSize(p) > core.RefusalBudget; {
		n -= core.RefusalSize(p) - core.RefusalBudget
		*d = core.CutSent(*d, n)
	}
	return p
}

// ImageEntry is the entry for a decision option's images that shows the
// picture id, captioned with its file name.
func ImageEntry(id, name string) string { return imageEntry(id, name) }
