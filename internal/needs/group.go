package needs

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/claim"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
)

var (
	guardCheckGroup = guard.Declare("check_group",
		"a person's Check shows a row per ticket an agent left Not moved or stale, however many of one agent and situation")
	guardCheckGroupMark = guard.Declare("check_group_mark",
		"acknowledging one Check group's line leaves it, since Check reads only its one cursor")
	guardCheckGroupCursor = guard.Declare("check_group_cursor",
		"Check's cursor passes each ticket of a line by its own time, so Acknowledge these n passes an older ticket of a line not shown")
	guardCheckCursorMarks = guard.Declare("check_cursor_marks_lines",
		"moving Check's cursor marks no line it passes, so a ticket joining an acknowledged line brings back the tickets acknowledged with it")
	guardCheckArcLine = guard.Declare("check_steps_own_line",
		"Check's one cursor hides an arc's steps_without_tickets line, whose time is when the arc entered its state, so a cursor moved past that time hides it and a rise in its count never brings it back")
)

// arcLine says a Check row is of an arc being built: its
// steps_without_tickets row (R408) or its tickets_closed row (BAT-283).
func arcLine(r api.CheckRow) bool {
	return r.Source == api.CheckStepsWithoutTickets || r.Source == api.CheckTicketsClosed
}

// ownLine says a person's Check row is an arc's line (arcLine), which its
// own marker alone acknowledges: its time, when the arc entered its state
// or its last ticket closed, is often before Check's cursor, and its id
// rises with its count or that close. "Acknowledge these n" marks it as it
// passes.
func ownLine(r api.CheckRow, ws map[string]int64) bool {
	return arcLine(r) && groupOf(r, ws) != "" && !guardCheckArcLine.Off()
}

// spaceIDs are a person's workspaces' ids by key.
func spaceIDs(spaces []space) map[string]int64 {
	ws := map[string]int64{}
	for _, s := range spaces {
		ws[s.key] = s.id
	}
	return ws
}

// lineEnds are each group's newest row (R403), where its line sits: Check's
// cursor passes a line by it, all its tickets at once, so Acknowledge these
// n never passes an older ticket of a line not shown (P-15). None with
// grouping off, where each row is its own line.
func lineEnds(rows []api.CheckRow, ws map[string]int64) map[string]api.CheckRow {
	ends := map[string]api.CheckRow{}
	if guardCheckGroup.Off() || guardCheckGroupCursor.Off() {
		return ends
	}
	for _, r := range rows {
		g := groupOf(r, ws)
		if e, ok := ends[g]; g != "" && (!ok || afterCheck(r, api.CheckCursor{At: e.At, ID: e.ID})) {
			ends[g] = r
		}
	}
	return ends
}

// groupDid says what an agent did to n tickets, by the Not moved reason,
// in a person's Check line for them (R403).
var groupDid = map[string]string{
	api.BehindHandoff:        "handed off %d tickets that nobody picked up",
	api.BehindWorking:        "worked on %d tickets but hasn't moved them",
	api.BehindItemsSettled:   "settled the items of %d tickets but did not move them",
	api.BehindClaimed:        "holds %d tickets but has not moved them",
	api.BehindItemsUntouched: "has not touched the items of %d tickets",
	api.BehindApproved:       "has not closed %d tickets since they were approved",
}

// groupOf is a Check row's group id in a person's Check (R403): a Not
// moved or stale row of one of the person's workspaces, by workspace,
// situation and agent, g<workspace>.<situation>.<agent>, which holds no
// name anyone chose; an arc's own line, by its arc (arcLine); "" for any
// other row.
func groupOf(r api.CheckRow, ws map[string]int64) string {
	id, ok := ws[r.Workspace]
	if ok && arcLine(r) && r.Of.Ticket != "" {
		return fmt.Sprintf("g%d.%s.%s", id, r.Source, r.Of.Ticket)
	}
	// The find step's rows (find-step plan, section 6): an agent's merges
	// and unmerges by the agent, g<workspace>.merged.<agent>, and the
	// tickets a done fixer may have fixed by the fixer,
	// g<workspace>.fixed_by.<fixer>, both by id.
	if by := findGroupBy(r); ok && by != "" && !guardCheckFindGrouped.Off() {
		return fmt.Sprintf("g%d.%s.%s", id, r.Source, by)
	}
	if !ok || r.Of.Agent == "" || r.Of.Situation == "" || r.Source != api.CheckBehind && r.Source != api.CheckStale {
		return ""
	}
	return fmt.Sprintf("g%d.%s.%s", id, r.Of.Situation, r.Of.Agent)
}

// groupChecks makes a person's Check rows of one agent and situation one
// line (R403), after both markers: Check's cursor passed a line by its
// newest row (checkRows), and a row not after its group's own marker,
// which read_marker.set moves, is acknowledged. A group of one stays its
// row. A line takes its newest row's id and time, so Check's cursor moved
// to it passes them all, and counts once. With
// group, members are that group's rows, oldest first, each with its
// ticket's title when read with words.
func groupChecks(ctx context.Context, q store.Queryer, actor string, spaces []space, rows []api.CheckRow, group string, words bool) (lines, members []api.CheckRow, err error) {
	ws := spaceIDs(spaces)
	marks := map[string]api.CheckCursor{}
	if !guardCheckGroupMark.Off() {
		if marks, err = groupMarks(ctx, q, actor); err != nil {
			return nil, nil, err
		}
	}
	by := map[string][]api.CheckRow{}
	kept := make([]api.CheckRow, 0, len(rows))
	for _, r := range rows {
		g := groupOf(r, ws)
		if m, ok := marks[g]; g != "" && ok && !afterCheck(r, m) {
			continue
		}
		// An arc's line names its group, which its Acknowledge sends.
		if g != "" && arcLine(r) {
			r.Group = g
		}
		if g != "" {
			by[g] = append(by[g], r)
		}
		kept = append(kept, r)
	}
	if group != "" {
		members = by[group]
		if words {
			for i, m := range members {
				if err := q.QueryRowContext(ctx, "SELECT title FROM ticket WHERE workspace_id = ? AND id = ?", ws[m.Workspace], m.Of.Ticket).Scan(&members[i].Title); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	if guardCheckGroup.Off() {
		return kept, members, nil
	}
	done := map[string]bool{}
	for _, r := range kept {
		g := groupOf(r, ws)
		switch {
		case g == "" || len(by[g]) < 2:
			lines = append(lines, r)
		case !done[g]:
			done[g] = true
			lines = append(lines, groupLine(g, by[g]))
		}
	}
	sortChecks(lines)
	return lines, members, nil
}

// groupLine is the one line of a group's rows, oldest first: its newest
// row's id and time, the agent and situation, how many, its tickets' keys
// and, when every one is stale too, the newest stale moment.
func groupLine(g string, rows []api.CheckRow) api.CheckRow {
	last := rows[0]
	stale := true
	var staleAt int64
	var keys []string
	for _, r := range rows {
		if afterCheck(r, api.CheckCursor{At: last.At, ID: last.ID}) {
			last = r
		}
		stale = stale && (r.Source == api.CheckStale || r.StaleAt != 0)
		staleAt = max(staleAt, r.StaleAt)
		if r.Ticket != "" {
			keys = append(keys, r.Ticket)
		}
	}
	line := api.CheckRow{ID: last.ID, At: last.At, Source: last.Source, Workspace: last.Workspace, Actor: last.Actor, Code: last.Code,
		SpanS: last.SpanS, Count: len(rows), Group: g, Tickets: keys, Of: api.CheckOf{Agent: last.Of.Agent, Situation: last.Of.Situation}}
	if last.Source == api.CheckBehind && stale {
		line.StaleAt = staleAt
	}
	// A behind group says no span: each of its tickets has its own. A
	// stale group's is the workspace's stale_active_s, the same for all.
	if last.Source == api.CheckBehind {
		line.SpanS = 0
	}
	switch last.Source {
	case ticket.CheckFixedBy:
		line.Target, line.What = last.Target, fmt.Sprintf("%s is done and may have fixed %d tickets", last.Target, len(rows))
		return line
	case sourceMerged:
		// The line stands for the agent's merges and unmerges: no code.
		line.Code, line.What = "", mergedWords(last.Actor, rows)
		return line
	}
	if last.Actor == "" {
		return line
	}
	switch {
	case last.Source == api.CheckStale:
		line.What = claim.StaleGroupWords(len(rows), last.Actor, last.SpanS)
	case groupDid[last.Code] != "":
		line.What = last.Actor + " " + fmt.Sprintf(groupDid[last.Code], len(rows))
	default:
		line.What = fmt.Sprintf("%s left %d tickets Not moved: %s", last.Actor, len(rows), last.Code)
	}
	return line
}

// sourceMerged is merge's Check source: an agent's merge or unmerge.
const sourceMerged = "merged"

// findGroupBy is what a find step's Check row groups by: a merged row's
// agent, a fixed_by row's fixer, both by id; "" for any other row.
func findGroupBy(r api.CheckRow) string {
	switch r.Source {
	case sourceMerged:
		return r.Of.Agent
	case ticket.CheckFixedBy:
		return r.Of.Situation
	}
	return ""
}

// mergedWords are a merged line's words: "impl-1 merged 2 tickets and
// unmerged 1", from merge's rows' codes.
func mergedWords(agent string, rows []api.CheckRow) string {
	unmerged := 0
	for _, r := range rows {
		if r.Code == api.CheckCodeUnmerged {
			unmerged++
		}
	}
	merged := len(rows) - unmerged
	switch {
	case unmerged == 0:
		return fmt.Sprintf("%s merged %d tickets", agent, merged)
	case merged == 0:
		return fmt.Sprintf("%s unmerged %d tickets", agent, unmerged)
	}
	return fmt.Sprintf("%s merged %d %s and unmerged %d", agent, merged, plural(merged, "ticket", "tickets"), unmerged)
}

// plural is one or many's word.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// groupMarks are a person's Check group markers (R403): by group, the
// last acknowledged row's time and id.
func groupMarks(ctx context.Context, q store.Queryer, actor string) (map[string]api.CheckCursor, error) {
	rows, err := q.QueryContext(ctx, `SELECT object, COALESCE(check_at, 0), COALESCE(check_id, '') FROM read_marker
		WHERE actor_id = ? AND workspace_id = 0 AND scope = ? AND object <> ''`, actor, scopeCheck)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]api.CheckCursor{}
	for rows.Next() {
		var g string
		var m api.CheckCursor
		if err := rows.Scan(&g, &m.At, &m.ID); err != nil {
			return nil, err
		}
		out[g] = m
	}
	return out, rows.Err()
}
