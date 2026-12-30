package decision

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// DigestAnswers reads the session-start digest's first part in workspace
// ws for a, whose window starts after since (slice 2d plan, section 5;
// R170), each list oldest first:
//   - answered: the decisions a raised whose answer in force was given in
//     the window;
//   - waiting: the decisions a is asked to make, as owed.list and needs.get
//     read them (Owed);
//   - superseded: the decisions raised in the window that supersede one
//     whose entry stands on a ticket a is assigned, and the decisions
//     someone else raised whose answer in force was given in the window
//     and that are about such a ticket (R105), once each.
func DigestAnswers(ctx context.Context, q store.Queryer, ws int64, wsKey string, a *core.Actor, since int64) (answered, waiting, superseded []api.DigestRow, err error) {
	rows, err := q.QueryContext(ctx, `SELECT d.number, COALESCE(x.option_key, ''), COALESCE(x.text, ''), x.seq,
		COALESCE(d.source, '') <> '' AND x.answered_by = d.raised_by AND x.answered_by_kind = 'agent' FROM decision d
		JOIN decision_answer x ON x.workspace_id = d.workspace_id AND x.id = d.effective_answer_id
		WHERE d.workspace_id = ? AND d.raised_by = ? AND x.seq > ? ORDER BY x.seq`, ws, a.ID, since)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var n, seq int64
		var option, text string
		var own bool // what the caller, an agent, recorded itself answers no request (BAT-185)
		if err := rows.Scan(&n, &option, &text, &seq, &own); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		if own && !guardOwnDigest.Off() {
			continue
		}
		answered = append(answered, api.DigestRow{Decision: keyOf(wsKey, n), Text: answerText(option, text), Seq: seq})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Workspaces: []int64{ws}}
	owed, err := Owed(ctx, q, p, api.OwedDirBy, api.OwedCursor{}, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, r := range owed {
		waiting = append(waiting, api.DigestRow{Decision: r.Object, Ticket: r.Ticket, Text: r.What, Why: r.Section})
	}

	rows, err = q.QueryContext(ctx, `SELECT d.number, o.number, d.question, d.created_seq FROM decision d
		JOIN decision o ON o.workspace_id = d.workspace_id AND o.id = d.supersedes_id
		WHERE d.workspace_id = ? AND d.created_seq > ? AND EXISTS (SELECT 1 FROM entry e JOIN ticket_assignee x
			ON x.workspace_id = e.workspace_id AND x.ticket_id = e.ticket_id
			WHERE e.workspace_id = o.workspace_id AND e.decision_id = o.id AND x.actor_id = ?)
		ORDER BY d.created_seq`, ws, since, a.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var n, old, seq int64
		var question string
		if err := rows.Scan(&n, &old, &question, &seq); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		superseded = append(superseded, api.DigestRow{Decision: keyOf(wsKey, n), Text: question,
			Why: "supersedes " + keyOf(wsKey, old), Seq: seq})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	about, err := digestAbout(ctx, q, ws, wsKey, a, since)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, r := range about {
		if !slices.ContainsFunc(superseded, func(s api.DigestRow) bool { return s.Decision == r.Decision }) {
			superseded = append(superseded, r)
		}
	}
	slices.SortStableFunc(superseded, func(x, y api.DigestRow) int { return cmp.Compare(x.Seq, y.Seq) })
	return answered, waiting, superseded, nil
}

// digestAbout lists the decisions raised by someone other than a whose
// answer in force was given in workspace ws after since and that are about
// a ticket a is assigned (R105), each naming the first such ticket.
func digestAbout(ctx context.Context, q store.Queryer, ws int64, wsKey string, a *core.Actor, since int64) ([]api.DigestRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT d.number, MIN(t.number), COALESCE(x.option_key, ''), COALESCE(x.text, ''), x.seq FROM decision d
		JOIN decision_answer x ON x.workspace_id = d.workspace_id AND x.id = d.effective_answer_id
		JOIN decision_about b ON b.workspace_id = d.workspace_id AND b.decision_id = d.id
		JOIN ticket t ON t.workspace_id = b.workspace_id AND t.id = b.ticket_id
		JOIN ticket_assignee y ON y.workspace_id = t.workspace_id AND y.ticket_id = t.id
		WHERE d.workspace_id = ? AND d.raised_by <> ? AND x.seq > ? AND y.actor_id = ?
		GROUP BY d.number, x.option_key, x.text, x.seq ORDER BY x.seq`, ws, a.ID, since, a.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.DigestRow
	for rows.Next() {
		var n, tn, seq int64
		var option, text string
		if err := rows.Scan(&n, &tn, &option, &text, &seq); err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%s-%d", wsKey, tn)
		out = append(out, api.DigestRow{Decision: keyOf(wsKey, n), Ticket: key, Text: answerText(option, text), Why: "about " + key, Seq: seq})
	}
	return out, rows.Err()
}

// answerText is an answer's row text: its option key, then its text.
func answerText(option, text string) string {
	switch {
	case option != "" && text != "":
		return option + ": " + text
	case option != "":
		return option
	}
	return text
}

// News is what a decision's event says to its raiser (BAT-240): what the
// event did, as needs.get's news names it, the option chosen and its
// label or the answer's words, cut; the decision that superseded it or took
// its place, and the kind it now has; and why it was withdrawn.
type News struct {
	Source, Option, Answer, By, Reason string
	Truncated                          bool
}

// NewsOf reads the news in event typ's payload, on a decision whose
// options are options, as stored. An event redacted since says only what
// it did.
func NewsOf(typ, payload, options string) News {
	var pl struct {
		Kind       string `json:"kind"`
		Option     string `json:"option"`
		Text       string `json:"text"`
		DelegateTo string `json:"delegate_to"`
		By         string `json:"by"`
		Reason     string `json:"reason"`
		To         string `json:"to"`
		Successor  string `json:"reclassified_to"`
	}
	_ = json.Unmarshal([]byte(payload), &pl)
	switch typ {
	case EventWithdrawn:
		return News{Source: api.NewsWithdrawn, Reason: pl.Reason}
	case EventReclassified:
		return News{Source: api.NewsReclassified, Answer: pl.To, By: pl.Successor}
	case EventDefaulted:
		return newsAnswer("default_applied", pl.Option, pl.Text, options)
	case EventMoot:
		return News{Source: "moot"}
	case EventStood:
		return News{Source: "stood"}
	case EventSuperseded:
		return News{Source: "superseded", By: pl.By}
	}
	switch pl.Kind {
	case api.AnswerDelegate:
		return News{Source: api.NewsDelegated, Answer: pl.DelegateTo}
	case api.AnswerRatify:
		return News{Source: api.NewsRatified}
	case api.AnswerOverride:
		// The answer it gives is the news; the decision.overridden recorded
		// after it names only the answers it replaced.
		return newsAnswer("overridden", pl.Option, pl.Text, options)
	}
	return newsAnswer(api.NewsAnswered, pl.Option, pl.Text, options)
}

func newsAnswer(source, option, text, options string) News {
	n := News{Source: source, Option: option}
	if option != "" {
		text = ""
		var opts []api.DecisionOption
		_ = json.Unmarshal([]byte(options), &opts)
		for _, o := range opts {
			if o.Key == option {
				text = o.Label
			}
		}
	}
	n.Answer, n.Truncated = core.CutText(text, checkAnswerCut)
	return n
}
