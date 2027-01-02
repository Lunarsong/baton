package redact

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/attach"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/textstore"
)

var guardPlanLint = guard.Declare("redact_plan_lint",
	"redaction.plan says nothing of the lint rules and allow entries that hold the words, so an admin reads of them only after the redaction")

var guardKeptOnce = guard.Declare("redact_kept_once",
	"redaction.plan offers a removed rule or allow entry, or a request for one, twice when it holds a target's whole text too")

// guardPlanSamePath is the plan's own: it lists every place the apply
// changes, read through the same lookups (TestRedactionPlanMatchesApply).
var guardPlanSamePath = guard.Declare("plan_same_path",
	"the plan reads the events carrying an answer's text from the answer alone, not from the decision entries the apply redacts too, so it lists fewer events than the apply changes")

// planRedaction is redaction.plan: every place each target is kept, the
// other places holding 16 or more of its characters, rows and event
// payloads, the events holding a target's earlier values, the observers
// that will be called, and the as_of_seq to apply with; a read that changes
// nothing (at most 8 KB). It reads the places through the lookups the
// apply runs, and counts an event or a stored response once, as the apply
// changes it once.
func planRedaction(ctx context.Context, c *core.ReadCmd, in *api.RedactionPlanIn) (*api.RedactionPlanOut, error) {
	var out *api.RedactionPlanOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		out = &api.RedactionPlanOut{Places: []api.RedactionPlace{}, Occurrences: []api.RedactionOccurrence{}, Observers: []string{},
			Earlier: []api.RedactionEarlier{}}
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&out.AsOfSeq); err != nil {
			return err
		}
		var places []api.RedactionPlace
		seen := map[string]bool{}
		add := func(p api.RedactionPlace) bool {
			k := fmt.Sprintf("%s|%s|%s|%s|%d", p.Kind, p.Object, p.ID, p.Field, p.Seq)
			if seen[k] {
				return false
			}
			seen[k] = true
			places = append(places, p)
			return true
		}
		// An event or a stored response is changed once, by the first
		// target whose text it holds, as the apply changes it.
		changed := map[string]bool{}
		responses := func(object, id, text string) error {
			keys, err := responsesHolding(ctx, q, c.WS, text)
			if err != nil {
				return err
			}
			n := 0
			for _, k := range keys {
				if !changed["response|"+k] {
					changed["response|"+k] = true
					n++
				}
			}
			if n > 0 {
				add(api.RedactionPlace{Kind: "response", Object: object, ID: id})
				out.Counts.Responses += n
			}
			return nil
		}
		event := func(e eventRef, ticket string) {
			if !changed[fmt.Sprintf("event|%d", e.Seq)] {
				changed[fmt.Sprintf("event|%d", e.Seq)] = true
				add(api.RedactionPlace{Kind: "event", Object: e.object, ID: e.objectID, Ticket: ticket, Seq: e.Seq})
				out.Counts.Events++
			}
		}
		var texts []*spot
		spots := make([]*spot, len(in.Body.Targets))
		for i, rt := range in.Body.Targets {
			t := target(rt)
			s, p, err := locate(ctx, q, c.WS, c.WSKey, t)
			if err != nil {
				return err
			}
			if p != nil {
				return p
			}
			spots[i] = s
			// A target that leaves its text now as it is: only its earlier
			// values, which the apply changes once ticked.
			if rt.EarlierOnly {
				if p := earlierOnlyProblem(i, rt, true); p != nil {
					return p
				}
				s.earlierOnly = true
				continue
			}
			objects := append([]string(nil), s.objects...)
			if t.Object == "attachment" {
				ids := []string{t.ID}
				if t.Field == "content" {
					if ids, err = sharing(ctx, q, c.WS, s.sha); err != nil {
						return err
					}
					add(api.RedactionPlace{Kind: "file", Object: "attachment", ID: t.ID, Ticket: s.ticketKey})
					add(api.RedactionPlace{Kind: "thumbnail", Object: "attachment", ID: t.ID, Ticket: s.ticketKey})
					out.Counts.Files++
					var pics int
					if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM attachment_ref r JOIN attachment a ON a.workspace_id = r.workspace_id
						AND a.id = r.attachment_id WHERE r.workspace_id = ? AND a.blob_sha256 = ? AND r.object IN ('decision', 'decision_answer')`,
						c.WS, s.sha).Scan(&pics); err != nil {
						return err
					}
					out.Counts.Pictures += pics
				}
				for _, id := range ids {
					add(api.RedactionPlace{Kind: "row", Object: "attachment", ID: id, Ticket: s.ticketKey, Field: t.Field})
					out.Counts.Rows++
					evs, err := objectEvents(ctx, q, c.WS, id)
					if err != nil {
						return err
					}
					for _, e := range evs {
						event(e, s.ticketKey)
					}
					var filename string
					if err := q.QueryRowContext(ctx, "SELECT filename FROM attachment WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&filename); err != nil {
						return err
					}
					if err := responses("attachment", id, filename); err != nil {
						return err
					}
				}
				continue
			}
			texts = append(texts, s)
			add(api.RedactionPlace{Kind: "row", Object: t.Object, ID: t.ID, Ticket: s.ticketKey, Field: t.Field})
			out.Counts.Rows++
			if s.col.Copies != nil {
				copies, err := s.col.Copies(ctx, q, c.WS, t)
				if err != nil {
					return err
				}
				for _, pl := range copies {
					add(api.RedactionPlace{Kind: "copy", Object: "entry", ID: pl.ID, Ticket: s.ticketKey})
					out.Counts.Copies++
					if !guardPlanSamePath.Off() {
						objects = append(objects, pl.ID)
					}
				}
			}
			evs, err := carriers(ctx, q, c.WS, objects, s.text)
			if err != nil {
				return err
			}
			for _, e := range evs {
				event(e, s.ticketKey)
			}
			if err := responses(t.Object, t.ID, s.text); err != nil {
				return err
			}
		}
		for i, p := range places {
			if i == api.RedactionPlacesMax {
				break
			}
			out.Places = append(out.Places, p)
		}
		// Other places holding 16 or more of the same characters, after the
		// items made of a target entry.
		occ, err := occurrences(ctx, q, c.WS, c.WSKey, texts)
		if err != nil {
			return err
		}
		// The lint rules and allow entries made of the targets' words: an
		// active one is named; a removed one, which no page lists, and then an
		// agent's request for one, is offered as another place before texts
		// that a page or a search finds.
		if !guardPlanLint.Off() {
			words := make([]string, len(texts))
			for i, s := range texts {
				words[i] = s.text
			}
			kept, err := keptByLint(ctx, q, c.WS, words, true)
			if err != nil {
				return err
			}
			out.LintRulesCount, out.LintAllowCount = len(kept.rules), len(kept.allow)
			out.LintRules = kept.rules[:min(len(kept.rules), api.RedactionRulesMax)]
			out.LintAllow = kept.allow[:min(len(kept.allow), api.RedactionRulesMax)]
			var removed []api.RedactionOccurrence
			for _, r := range kept.removed {
				if !slices.ContainsFunc(texts, func(s *spot) bool {
					return s.t.Object == r.Object && s.rowID == r.ID && canonicalField(s.t.Field) == r.Field
				}) {
					removed = append(removed, r)
				}
				occ = slices.DeleteFunc(occ, func(o api.RedactionOccurrence) bool {
					return o.Seq == 0 && o.Object == r.Object && o.ID == r.ID && o.Field == r.Field && !guardKeptOnce.Off()
				})
			}
			occ = append(removed, occ...)
		}
		if occ, err = withItemsMade(ctx, q, c.WS, c.WSKey, texts, occ); err != nil {
			return err
		}
		out.OccurrencesCount += len(occ)
		for _, o := range occ {
			if len(out.Occurrences) < api.RedactionPlacesMax {
				out.Occurrences = append(out.Occurrences, o)
			}
		}
		// The events holding a target's earlier values, and the events of
		// other objects holding its words, to tick (R160).
		earlierEvs, evOcc, err := tickable(ctx, q, c.WS, c.WSKey, spots)
		if err != nil {
			return err
		}
		out.EarlierCount = len(earlierEvs)
		for _, e := range earlierEvs {
			if len(out.Earlier) == api.RedactionPlacesMax {
				break
			}
			x, cut := excerpt(e.text)
			out.Earlier = append(out.Earlier, api.RedactionEarlier{Target: e.target, Seq: e.ref.Seq, Type: e.ref.typ, At: e.at, Place: e.place,
				Excerpt: x, Truncated: cut})
		}
		out.OccurrencesCount += len(evOcc)
		for _, o := range evOcc {
			if len(out.Occurrences) < api.RedactionPlacesMax {
				out.Occurrences = append(out.Occurrences, o.occ)
			}
		}
		if err := nameLint(ctx, q, c.WS, c.WSKey, c.Now, out.Occurrences); err != nil {
			return err
		}
		for _, name := range Observers() {
			if len(out.Observers) < api.RedactionObserversMax {
				out.Observers = append(out.Observers, name+": called in the redaction's command")
			}
		}
		if out.OldText, err = attach.OldText(ctx, c.Engine().Store(), q, c.WS); err != nil {
			return err
		}
		for core.EncodedLen(out) > api.RedactionPlanMax && len(out.Places) > 0 {
			out.Places = out.Places[:len(out.Places)-1]
		}
		for core.EncodedLen(out) > api.RedactionPlanMax && len(out.Occurrences) > 0 {
			out.Occurrences = out.Occurrences[:len(out.Occurrences)-1]
		}
		for core.EncodedLen(out) > api.RedactionPlanMax && len(out.Earlier) > 0 {
			out.Earlier = out.Earlier[:len(out.Earlier)-1]
		}
		return nil
	})
	return out, err
}

// withItemsMade puts before occ the text and detail of the items made of a
// target entry, or of an entry a target answer wrote: an approver's ask that
// named it (BAT-187). They hold the entry's words on fewer lines, its own
// before those it quotes, and cut at an item's length, so a search for the
// entry's text whole passes over them.
func withItemsMade(ctx context.Context, q store.Queryer, ws int64, wsKey string, texts []*spot, occ []api.RedactionOccurrence) ([]api.RedactionOccurrence, error) {
	if guardRedactItemsMade.Off() {
		return occ, nil
	}
	of := func(o api.RedactionOccurrence) string { return o.Object + " " + o.ID + " " + o.Field }
	has := map[string]bool{}
	for _, s := range texts {
		has[s.t.Object+" "+s.rowID+" "+canonicalField(s.t.Field)] = true
	}
	var made []api.RedactionOccurrence
	places := placeKeys{}
	for _, s := range texts {
		if s.t.Object != "entry" && s.t.Object != "decision_answer" {
			continue
		}
		type item struct{ id, text, detail string }
		var items []item
		rows, err := q.QueryContext(ctx, `SELECT id, text, COALESCE(detail, '') FROM item WHERE workspace_id = ? AND source_entry_id IN
			(SELECT id FROM entry WHERE workspace_id = ? AND (id = ? OR decision_answer_id = ?)) ORDER BY id`, ws, ws, s.rowID, s.rowID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.text, &it.detail); err != nil {
				rows.Close()
				return nil, err
			}
			items = append(items, it)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		for _, it := range items {
			for _, f := range []struct{ field, text string }{{"text", it.text}, {"detail", it.detail}} {
				o := api.RedactionOccurrence{Object: "item", ID: it.id, Field: f.field, Span: []int{0, utf8.RuneCountInString(f.text)}}
				if f.text == "" || has[of(o)] {
					continue
				}
				has[of(o)] = true
				if o.Ticket, err = places.of(ctx, q, ws, wsKey, "item", it.id); err != nil {
					return nil, err
				}
				made = append(made, o)
			}
		}
	}
	for _, o := range occ {
		if o.Object != "item" || !has[of(o)] {
			made = append(made, o)
		}
	}
	return made, nil
}

// occurrences finds, for each target of 16 or more characters, the
// registered places of the workspace other than the target's own whose
// text holds the target's, each as the field a target names, with its
// span in characters. It reads each column once for every target (FC-G2).
func occurrences(ctx context.Context, q store.Queryer, ws int64, wsKey string, texts []*spot) ([]api.RedactionOccurrence, error) {
	var looking []*spot
	var wanted []string
	seen := map[string]bool{}
	for _, s := range texts {
		if utf8.RuneCountInString(s.text) < api.RedactionOccurrenceMin {
			continue
		}
		looking = append(looking, s)
		for _, t := range []string{s.text, encoded(s.text)} {
			if !seen[t] {
				seen[t] = true
				wanted = append(wanted, t)
			}
		}
	}
	if len(looking) == 0 {
		return nil, nil
	}
	places := placeKeys{}
	byTarget := make([][]api.RedactionOccurrence, len(looking))
	done := map[string]bool{}
	for _, c := range textstore.Columns() {
		key := c.Table + "." + c.Column
		if done[key] {
			continue
		}
		done[key] = true
		tb := tables[c.Object]
		args := []any{ws}
		ors := make([]string, len(wanted))
		for i, t := range wanted {
			args = append(args, t)
			ors[i] = holding(c.Column)
		}
		rows, err := q.QueryContext(ctx, `SELECT `+tb.idCol+`, `+c.Column+` FROM `+c.Table+` WHERE workspace_id = ? AND (`+strings.Join(ors, " OR ")+`)`+
			onlyHeld(c.Object)+` ORDER BY `+tb.idCol, args...)
		if err != nil {
			return nil, err
		}
		type rowText struct{ id, text string }
		var found []rowText
		for rows.Next() {
			var id string
			var value any
			if err := rows.Scan(&id, &value); err != nil {
				rows.Close()
				return nil, err
			}
			found = append(found, rowText{id, asText(value)})
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		for _, r := range found {
			for j, s := range looking {
				for _, h := range placesIn(c, r.text, s.text) {
					if c.Object == s.t.Object && r.id == s.rowID && h.field == canonicalField(s.t.Field) {
						continue // the target's own place
					}
					key, err := places.of(ctx, q, ws, wsKey, c.Object, r.id)
					if err != nil {
						return nil, err
					}
					byTarget[j] = append(byTarget[j], api.RedactionOccurrence{Object: c.Object, ID: r.id, Ticket: key, Field: h.field,
						Span: []int{h.start, h.end}})
				}
			}
		}
	}
	var out []api.RedactionOccurrence
	for _, os := range byTarget {
		out = append(out, os...)
	}
	return out, nil
}
