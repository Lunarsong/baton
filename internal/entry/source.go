package entry

import (
	"context"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/ticket"
)

// source is the ticket package's way into the entries (slice 2a plan,
// section 10's fixed interfaces): what they tell the workflow's guards, and
// the current-state view's entry parts.
type source struct{}

// Facts reads what a ticket's entries tell the workflow's guards: its open
// findings, most severe first by the config's severities, then oldest
// first; its open questions, oldest first; and whether a current hand-off
// was appended after sinceSeq (requires_handoff, ruling 3). The types named
// are those that are open, and + 0 keeps SQLite, which has no statistics,
// off the index that gives the ticket's every entry in order.
func (source) Facts(ctx context.Context, q store.Queryer, ws int64, ticketID string, sinceSeq int64) (ticket.EntryFacts, error) {
	var f ticket.EntryFacts
	open := "en.state = 'open' AND en.type IN ('" + api.EntryFinding + "', '" + api.EntryQuestion + "') ORDER BY en.created_seq + 0"
	if guardFactsOpenTypes.Off() {
		open = "en.state = 'open' ORDER BY en.created_seq"
	}
	rows, err := q.QueryContext(ctx, "SELECT "+metaColumns+`, COALESCE(ev.actor, '{}') FROM entry en
		LEFT JOIN event ev ON ev.workspace_id = en.workspace_id AND ev.seq = en.created_seq
		WHERE en.workspace_id = ? AND en.ticket_id = ? AND `+open, ws, ticketID)
	if err != nil {
		return f, err
	}
	var findings []*entry
	authors := map[string]string{}
	for rows.Next() {
		var actor string
		e, err := scanMeta(rows, &actor)
		if err != nil {
			rows.Close()
			return f, err
		}
		authors[e.ID] = handleOf(actor)
		switch e.Type {
		case "finding":
			findings = append(findings, e)
		case "question":
			f.Questions = append(f.Questions, ticket.OpenEntry{ID: e.ID, Addressee: e.Addressee, AuthorID: e.AuthorID,
				Author: authors[e.ID], AuthorKind: e.AuthorKind, Seq: e.CreatedSeq})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return f, err
	}
	if len(findings) > 0 {
		cfg, err := loadConfig(ctx, q, ws)
		if err != nil {
			return f, err
		}
		sortFindings(findings, severityRank(cfg))
		for _, e := range findings {
			f.Findings = append(f.Findings, ticket.OpenEntry{ID: e.ID, Number: e.number(), Severity: e.Fields.Severity,
				AuthorID: e.AuthorID, Author: authors[e.ID], AuthorKind: e.AuthorKind, Seq: e.CreatedSeq})
		}
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'handoff'
		AND state = 'current' AND created_seq > ?`, ws, ticketID, sinceSeq).Scan(&n); err != nil {
		return f, err
	}
	f.HandoffSince = n > 0
	return f, nil
}

// Current reads the current-state view's entry parts as of now: the last
// hand-off through its own bounded fields only (ruling R35); every open
// finding, most severe first; every open question, oldest first; the
// current evidence of each key, newest first; and the activity counts. The
// ticket package cuts the lists to the view's budget.
func (source) Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, now int64) (api.CurrentEntries, error) {
	out := api.CurrentEntries{OpenFindings: []api.EntryRow{}, OpenQuestions: []api.EntryRow{}, LatestEvidence: []api.EntryRow{},
		Activity: api.ActivityCounts{Collapsed: map[string]int{}}, EntryCounts: api.EntryCounts{ByType: map[string]int{}}}
	all, _, err := outlines(ctx, q, ws, ticketID)
	if err != nil {
		return out, err
	}
	v := newView(all, now)
	var findings, questions, evidence []*outline
	whys := map[string]*api.CollapseWhy{}
	for _, e := range all {
		out.Activity.Total++
		out.EntryCounts.ByType[e.Type]++
		if e.Type == "question" && e.State == "answered" {
			out.EntryCounts.Answered++
		}
		w := v.why(e)
		whys[e.ID] = w
		if w != nil {
			out.Activity.Collapsed[w.Reason]++
			continue
		}
		out.Activity.Current++
		switch {
		case e.Type == "finding" && e.State == "open":
			findings = append(findings, e)
		case e.Type == "question" && e.State == "open":
			questions = append(questions, e)
		case e.Type == "evidence":
			evidence = append(evidence, e)
		}
	}
	// all is newest first; questions are shown oldest first.
	for i, j := 0, len(questions)-1; i < j; i, j = i+1, j-1 {
		questions[i], questions[j] = questions[j], questions[i]
	}
	var ids []string
	for _, list := range [][]*outline{findings, questions, evidence} {
		for _, e := range list {
			ids = append(ids, e.ID)
		}
	}
	for _, e := range questions {
		if x := v.correction(e); x != nil {
			ids = append(ids, x.ID)
		}
	}
	if h := v.lastHandoff; h != nil {
		ids = append(ids, h.ID)
	}
	ds, err := loadDetails(ctx, q, ws, ids, false)
	if err != nil {
		return out, err
	}
	if len(findings) > 0 {
		cfg, err := loadConfig(ctx, q, ws)
		if err != nil {
			return out, err
		}
		whole := make([]*entry, 0, len(findings))
		for _, e := range findings {
			whole = append(whole, ds[e.ID].entry)
		}
		sortFindings(whole, severityRank(cfg))
		for _, e := range whole {
			out.OpenFindings = append(out.OpenFindings, makeRow(e, ds[e.ID], nil))
		}
	}
	for _, e := range questions {
		r := makeRow(ds[e.ID].entry, ds[e.ID], nil)
		if x := v.correction(e); x != nil {
			r.Correction = correctionOf(x, ds[x.ID])
		}
		out.OpenQuestions = append(out.OpenQuestions, r)
	}
	for _, e := range evidence {
		out.LatestEvidence = append(out.LatestEvidence, makeRow(ds[e.ID].entry, ds[e.ID], nil))
	}
	if h := v.lastHandoff; h != nil {
		d := ds[h.ID]
		out.LastHandoff = &api.HandoffBrief{ID: h.ID, By: actorOf(d.actor), CreatedAt: h.CreatedAt, HandoffFields: d.entry.Fields.HandoffFields}
	}
	return out, nil
}
