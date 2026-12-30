package needs

import (
	"context"
	"maps"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/ticket"
)

// owedTicketKinds are the owed rows whose subject is a ticket (R465): an
// approval, a review, a ticket's items, and a wait the ticket holds. A
// decision's, a proposal's and a question's subject is its own.
var owedTicketKinds = map[string]bool{"approval": true, "review": true, "items": true, "ticket": true, "actor": true, "role": true, "external": true}

// checkTicketSources are the Check and FYI rows whose subject is a ticket
// (R465): a reply's or a mention's ticket, the find step's rows, and the
// tickets an agent left Not moved, stale or stranded, or an arc being built.
var checkTicketSources = map[string]bool{api.CheckReply: true, api.CheckMention: true, api.CheckReplied: true, sourceMerged: true, ticket.CheckFixedBy: true,
	similar.CheckNotDuplicate: true, api.CheckBehind: true, api.CheckStale: true, api.CheckClaimStranded: true, api.CheckClaimForced: true,
	api.CheckClaimStopped: true, api.CheckStepsWithoutTickets: true, api.CheckTicketsClosed: true}

// rowArcs fills each row's arc, the project or effort it belongs to, by
// key: its ticket's nearest arc, or the arc itself on an arc's own row; a
// decision that blocks no ticket takes the first it is about (R472). A row
// whose subject is a ticket gets the ticket's type, and its state where
// the row sets none (an approval or review row keeps the state it waits
// in). It reads ArcBriefs once per workspace the rows name, and returns
// the briefs by key, which the read lists for the rows it shows; nil with
// guard needs_row_arc off.
func rowArcs(ctx context.Context, q store.Queryer, spaces []space, owed [][]api.OwedRow, checks [][]api.CheckRow) (ticket.ArcIndex, error) {
	arcOff, typeOff := guardRowArc.Off(), guardRowTypeState.Off()
	if arcOff && typeOff {
		return nil, nil
	}
	ids := map[string]int64{}
	for _, s := range spaces {
		ids[s.key] = s.id
	}
	about, err := decisionsAbout(ctx, q, ids, owed)
	if err != nil {
		return nil, err
	}
	subject := func(r api.OwedRow) string {
		if r.Ticket != "" {
			return r.Ticket
		}
		return about[r.Object]
	}
	keys := map[string][]string{}
	name := func(key string) {
		if ws, _, ok := strings.Cut(key, "-"); ok && ids[ws] != 0 {
			keys[ws] = append(keys[ws], key)
		}
	}
	for _, list := range owed {
		for _, r := range list {
			name(subject(r))
		}
	}
	for _, list := range checks {
		for _, r := range list {
			name(r.Ticket)
		}
	}
	arcOf, typeOf, stateOf := map[string]string{}, map[string]string{}, map[string]string{}
	index := ticket.ArcIndex{}
	for ws, list := range keys {
		a, err := ticket.ArcBriefs(ctx, q, ids[ws], list)
		if err != nil {
			return nil, err
		}
		maps.Copy(arcOf, a.Of)
		maps.Copy(typeOf, a.Types)
		maps.Copy(stateOf, a.States)
		index.Add(a)
	}
	fill := func(arc, typ, state *string, key string, isTicket bool) {
		if !arcOff {
			*arc = arcOf[key]
		}
		if typeOff || !isTicket || key == "" {
			return
		}
		*typ = typeOf[key]
		if *state == "" {
			*state = stateOf[key]
		}
	}
	for _, list := range owed {
		for i := range list {
			r := &list[i]
			fill(&r.Arc, &r.TicketType, &r.State, subject(*r), owedTicketKinds[r.Kind] && r.Ticket != "")
		}
	}
	for _, list := range checks {
		for i := range list {
			r := &list[i]
			fill(&r.Arc, &r.TicketType, &r.State, r.Ticket, checkTicketSources[r.Source])
		}
	}
	if arcOff {
		return nil, nil
	}
	return index, nil
}

// decisionsAbout names, by decision key, the first ticket each decision
// row that blocks none is about, in ticket order (R472): one read per
// workspace with such rows.
func decisionsAbout(ctx context.Context, q store.Queryer, ids map[string]int64, owed [][]api.OwedRow) (map[string]string, error) {
	numbers := map[string][]any{}
	for _, list := range owed {
		for _, r := range list {
			if r.Ticket != "" || r.Kind != "decision" && r.Kind != "ratification" {
				continue
			}
			ws, n, ok := strings.Cut(r.Object, "-D")
			if num, err := strconv.ParseInt(n, 10, 64); ok && err == nil && ids[ws] != 0 {
				numbers[ws] = append(numbers[ws], num)
			}
		}
	}
	out := map[string]string{}
	for ws, list := range numbers {
		rows, err := q.QueryContext(ctx, `SELECT d.number, MIN(t.number) FROM decision_about a
			JOIN decision d ON d.workspace_id = a.workspace_id AND d.id = a.decision_id
			JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
			WHERE a.workspace_id = ? AND d.number IN (`+strings.TrimSuffix(strings.Repeat("?, ", len(list)), ", ")+`) GROUP BY d.number`,
			append([]any{ids[ws]}, list...)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var d, t int64
			if err := rows.Scan(&d, &t); err != nil {
				rows.Close()
				return nil, err
			}
			out[ws+"-D"+strconv.FormatInt(d, 10)] = ws + "-" + strconv.FormatInt(t, 10)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// listArcs sets the read's arcs from the rows it shows, Start here's
// first, each once with each effort's parent (R465, R472).
func listArcs(out *api.NeedsGetOut, arcs ticket.ArcIndex) {
	if arcs == nil {
		return
	}
	out.Arcs = arcs.List(shownArcs(out))
}

// fitArcTitles cuts the read's arcs' titles, to 40 bytes and then 12,
// marked truncated, when its rows are cut as far as they go and it is
// still past its budget: only rows at their write limits, each in an arc
// of its own, come to it.
func fitArcTitles(out *api.NeedsGetOut) {
	for _, n := range []int{40, 12} {
		if encodedPage(out) <= api.NeedsMax {
			return
		}
		for i := range out.Arcs {
			b := &out.Arcs[i]
			var cut bool
			b.Title, cut = core.CutText(b.Title, n)
			b.Truncated = b.Truncated || cut
		}
	}
}

// arcsSize is what the arcs out's rows name add to a read, in bytes.
func arcsSize(arcs ticket.ArcIndex, out *api.NeedsGetOut) int {
	if arcs == nil {
		return 0
	}
	list := arcs.List(shownArcs(out))
	if len(list) == 0 {
		return 0
	}
	return encodedPage(list) + len(`,"arcs":`)
}

// shownArcs are the arcs out's rows name, in the order shown.
func shownArcs(out *api.NeedsGetOut) []string {
	var keys []string
	if out.Start != nil {
		keys = append(keys, out.Start.Row.Arc)
	}
	for _, s := range out.Sections {
		for _, r := range s.Rows {
			keys = append(keys, r.Arc)
		}
		for _, r := range s.Asked {
			keys = append(keys, r.Arc)
		}
		for _, r := range s.Checks {
			keys = append(keys, r.Arc)
		}
	}
	return keys
}
