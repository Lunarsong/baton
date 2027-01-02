package ticket

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardFlowChecks = guard.Declare("flow_checks",
	"an agent's work on a ticket it holds no claim on, and its note saying the work is done on a ticket not yet in review, pass with no working_unheld or done_unmoved warning")

// FlowWrite is an agent's write the flow checks read (BAT-D50 B): its
// kind (FlowNote, FlowHandoff, FlowSummary), its text, and whether it is
// only a reply to others: an answer, a correction, a note that mentions
// or asks someone, or a note under another's open question.
type FlowWrite struct {
	Kind  string
	Text  string
	Reply bool
}

// The kinds of write the flow checks read.
const (
	FlowNote    = "note"
	FlowHandoff = "handoff"
	FlowSummary = "summary"
)

// FlowChecked is BAT-D50 B's two checks on an agent's write to ticket ref,
// while the workspace's flow_checks is warn: working_unheld, work on a
// ticket in a backlog or ready state that the agent holds no live claim on
// (not a reply to others, and not one unheldSkipped skips), and
// done_unmoved, a note or hand-off that says
// the work is done (DoneWordsOf) on a ticket still in a backlog, ready or
// active state. Each is kept, recorded against the object as an agent
// check, and returned as a warning; neither moves the ticket. A refusal
// never comes of them, whatever agent_checks says.
func FlowChecked(c *core.Cmd, ref *Ref, w FlowWrite, object, objectID string) ([]problem.Violation, error) {
	if guardFlowChecks.Off() || c.Actor.Kind != core.KindAgent {
		return nil, nil
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil || !sp.Config.FlowChecksOn() {
		return nil, err
	}
	own := sp.Config.ForType(ref.Type)
	label := own.StateLabel(ref.State)
	var vs []problem.Violation
	if !w.Reply && (ref.Category == workflow.CategoryBacklog || ref.Category == workflow.CategoryReady) {
		var n int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?
			AND state = 'active' AND expires_at > ?`, c.WS, ref.ID, c.Actor.ID, c.Now).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			skip, err := unheldSkipped(c, ref.ID, object, objectID)
			if err != nil {
				return nil, err
			}
			if skip {
				n = 1
			}
		}
		if n == 0 {
			into := "into work"
			if m := MovesToWork(&sp.Config, ref.Type, ref.State); len(m) > 0 {
				into = "into " + own.StateLabel(m[len(m)-1])
			}
			vs = append(vs, problem.Violation{Code: api.BehindUnheld, Detail: fmt.Sprintf(
				"%s is in %s and you hold no claim on it. If you are working on it, claim it: claim.take %s moves it %s. If you are only answering or replying to others, carry on.",
				ref.Key, label, ref.Key, into)})
		}
	}
	if (w.Kind == FlowNote || w.Kind == FlowHandoff) && (ref.Category == workflow.CategoryBacklog ||
		ref.Category == workflow.CategoryReady || ref.Category == workflow.CategoryActive) {
		if word := DoneWord(sp.Config.DoneWordsOf(), w.Text); word != "" {
			next := "its review state"
			if to := MoveInto(&sp.Config, ref.Type, ref.State, workflow.CategoryReview); to != "" {
				next = fmt.Sprintf("%s (ticket.transition to %q)", own.StateLabel(to), to)
			}
			asked := "."
			if sp.Config.SaidDoneCheckOn() {
				asked = fmt.Sprintf(", and your person is asked about it after %d h.", sp.Config.BehindCheckAfterOf(true)/3600000)
			}
			vs = append(vs, problem.Violation{Code: api.BehindDone, Detail: fmt.Sprintf(
				"This says the work is done (%q), but %s is still in %s. If it is done, move it to %s; Baton never moves a ticket on words alone. Until it moves it reads Not moved%s",
				word, ref.Key, label, next, asked)})
		}
	}
	if len(vs) == 0 {
		return nil, nil
	}
	return vs, recordAgentChecks(c, vs, object, objectID, ref.ID)
}

// triageMs is the first hour of a ticket, in milliseconds: an agent's lone
// first write in it is triage, not work.
const triageMs = 3600000

// unheldSkipped is working_unheld's two skips for the agent's write
// (object, objectID) on ticket ticketID: a ticket the agent filed itself
// that no one has claimed yet, and, in the ticket's first hour, the
// agent's lone first write there (triage), when it has no other entry and
// no other summary edit on the ticket.
func unheldSkipped(c *core.Cmd, ticketID, object, objectID string) (bool, error) {
	var createdAt int64
	var createdBy string
	var claims int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT t.created_at, t.created_by,
		(SELECT COUNT(*) FROM claim k WHERE k.workspace_id = t.workspace_id AND k.ticket_id = t.id)
		FROM ticket t WHERE t.workspace_id = ? AND t.id = ?`, c.WS, ticketID).Scan(&createdAt, &createdBy, &claims); err != nil {
		return false, err
	}
	if createdBy == c.Actor.ID && claims == 0 {
		return true, nil
	}
	if c.Now-createdAt >= triageMs {
		return false, nil
	}
	var earlier int
	err := c.Q.QueryRowContext(c.Ctx, `SELECT
		(SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ? AND author_id = ? AND id <> ?)
		+ (SELECT COUNT(*) FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ? AND actor_id = ?)`,
		c.WS, ticketID, c.Actor.ID, objectID, c.WS, SummaryObjectID(ticketID), EventSummaryUpdated, c.Actor.ID).Scan(&earlier)
	if object == "summary" {
		earlier-- // this edit's own summary.updated
	}
	return earlier == 0, err
}

// DoneWord is the first of words found in text as a whole word or phrase,
// in any case, or "".
func DoneWord(words []string, text string) string {
	if len(words) == 0 || text == "" {
		return ""
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = strings.ReplaceAll(regexp.QuoteMeta(w), " ", `\s+`)
	}
	m := regexp.MustCompile(`(?i)\b(` + strings.Join(quoted, "|") + `)\b`).FindString(text)
	return strings.ToLower(m)
}

var guardChecksSinceState = guard.Declare("checks_since_state",
	"on SQLite, what an agent was warned of on the tickets it holds is looked for among the workspace's every warning, on each of its requests")

// flowMarks reads a flow check's Not moved reason: the newest write since
// ticket t entered its state that the check warned on, recorded as an
// agent check of code, in the categories given. An entry's change is its
// sequence number; a summary edit's is the summary's newest edit by the
// same agent. unclaimed is working_unheld's: it leaves out a write its agent
// claimed the ticket after, and a ticket waiting on a person (as
// working_unmoved does), and it alone is kept of a summary edit.
func flowMarks(code string, unclaimed bool, cats ...string) func(context.Context, store.Queryer, int64, *workflow.Config, []string, int64) (map[string]BehindMark, error) {
	return func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, _ int64) (map[string]BehindMark, error) {
		cond, args := behindScope(ws, cfg, only, cats...)
		if cond == "" {
			return nil, nil
		}
		if unclaimed {
			cond += " AND NOT " + waitsOnPerson + ` AND NOT EXISTS (SELECT 1 FROM claim c WHERE c.workspace_id = t.workspace_id
				AND c.ticket_id = t.id AND c.actor_id = k.actor_id AND c.taken_at >= k.created_at)`
		}
		// The few tickets named come first on SQLite (CROSS JOIN), each with
		// the checks kept since it entered its state, which a later write's
		// is: an event's time never runs back in a workspace.
		by, entries := ", ", cond
		if len(only) > 0 && !guardChecksSinceState.Off() {
			by, entries = " CROSS JOIN ", cond+" AND k.created_at >= t.state_entered_at"
		}
		query := `SELECT t.id, e.created_seq, e.created_at, e.author_id FROM ticket t` + by + `agent_check k` + by + `entry e
			WHERE k.workspace_id = t.workspace_id AND k.ticket_id = t.id AND e.workspace_id = k.workspace_id AND e.id = k.object_id
			AND ` + entries + ` AND k.code = '` + code + `' AND k.object = 'entry' AND e.created_seq > t.state_entered_seq`
		if unclaimed {
			query += ` UNION ALL SELECT t.id, m.edited_seq, m.edited_at, m.edited_by FROM ticket t
			JOIN agent_check k ON k.workspace_id = t.workspace_id AND k.ticket_id = t.id
			JOIN summary m ON m.workspace_id = t.workspace_id AND m.ticket_id = t.id AND m.edited_by = k.actor_id
			WHERE ` + cond + ` AND k.code = '` + code + `' AND k.object = 'summary' AND m.edited_seq > t.state_entered_seq`
			args = slices.Concat(args, args)
		}
		marks := map[string]BehindMark{}
		err := newest(ctx, q, marks, query, args...)
		return marks, err
	}
}

// DoneWords is done_unmoved in words: "impl-1 said it's done, but it's
// still in In progress", as the Check row says it.
func DoneWords(agent, state string) string {
	return agent + " said it's done, but it's still in " + state
}

// UnheldWords is working_unheld in words: "impl-1 worked on this without
// claiming it; it's still in Backlog", as its agent's own row says it.
func UnheldWords(agent, state string) string {
	return agent + " worked on this without claiming it; it's still in " + state
}

// FlowGuide is how tickets move in a workspace, in one short paragraph
// built from its workflow and its claim_moves and release_moves_back: an
// agent's digest carries it always (BAT-D50 B). Empty when the workflow
// has no move into work from its initial state.
func FlowGuide(cfg *workflow.Config) string {
	start := cfg.Workflow.Initial
	work := MovesToWork(cfg, "", start)
	if len(work) == 0 {
		return ""
	}
	active := work[len(work)-1]
	var b strings.Builder
	b.WriteString("Claim a ticket before you work on it")
	if cfg.ClaimMovesOn() {
		from := []string{cfg.StateLabel(start)}
		for _, s := range work[:len(work)-1] {
			from = append(from, cfg.StateLabel(s))
		}
		fmt.Fprintf(&b, ": claim.take moves it from %s into %s.", strings.Join(from, " through "), cfg.StateLabel(active))
	} else {
		fmt.Fprintf(&b, ", and move it into %s (ticket.transition, or claim.take's move_to).", cfg.StateLabel(active))
	}
	b.WriteString(" Notes and hand-offs never move a ticket; Baton never moves one on words alone.")
	if review := MoveInto(cfg, "", active, workflow.CategoryReview); review != "" {
		fmt.Fprintf(&b, " When the work is done, move it into %s.", cfg.StateLabel(review))
	}
	b.WriteString(" When you stop, write a hand-off and release the claim")
	if back := MoveInto(cfg, "", active, workflow.CategoryReady); back != "" && cfg.ReleaseMovesBackOn() {
		fmt.Fprintf(&b, "; the release moves it back to %s", cfg.StateLabel(back))
	}
	b.WriteString(". Work without a claim, and work said done but not moved, read Not moved: your tickets left behind are listed under behind.")
	return b.String()
}
