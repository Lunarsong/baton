package ticket

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The compact view's cuts (ticket.get without full=true): each text value
// to CompactChars characters and each table to CompactRows rows.
const (
	CompactChars = 280
	CompactRows  = 10
	// DefaultLimit and MaxLimit bound a ticket.list page.
	DefaultLimit = 20
	MaxLimit     = 200
)

// listRow is a ticket's list row, cut to RowBudget.
func listRow(wsKey string, r *row) api.TicketRow {
	out := wholeRow(wsKey, r)
	fitRow(&out)
	return out
}

// wholeRow is listRow uncut.
func wholeRow(wsKey string, r *row) api.TicketRow {
	out := api.TicketRow{Key: r.key(wsKey), Title: r.Title, Type: r.Type, State: r.State, Priority: r.Priority,
		Labels: r.Labels, Assignees: r.assigneeHandles(), Version: r.Version, UpdatedSeq: r.UpdatedSeq}
	if len(out.Assignees) == 0 {
		out.Assignees = nil
	}
	return out
}

// rowCreators reads who filed each ticket among list, by handle and kind,
// from its ticket.created event, as ticket.get's created_by reads it: the
// Arcs page lists an agent's ideas apart (BAT-D14; R224), and a person's
// tickets say "Filed" (BAT-244). With hosts it gives the host label too. With
// guard row_creator off, only arcs carry one.
func rowCreators(ctx context.Context, q store.Queryer, ws int64, arcType string, list []*row, hosts bool) (map[string]*api.Actor, error) {
	var ids []any
	for _, r := range list {
		if r.Type == arcType || !guardRowCreator.Off() {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	// By its type, which is one event a ticket: a board's hundreds of tickets
	// have many events each.
	rows, err := q.QueryContext(ctx, "SELECT object_id, actor FROM event WHERE workspace_id = ? AND type = ? AND object_id IN ("+
		placeholders(len(ids))+")", append([]any{ws, EventCreated}, ids...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*api.Actor{}
	for rows.Next() {
		var id, actor string
		if err := rows.Scan(&id, &actor); err != nil {
			return nil, err
		}
		a := eventActor(actor, true)
		out[id] = &api.Actor{Handle: a.Handle, Kind: a.Kind}
		if hosts {
			out[id].HostLabel, out[id].HostLabelReported = a.HostLabel, a.HostLabelReported
		}
	}
	return out, rows.Err()
}

// finishers reads who moved each arc among list that is in a done or
// closed state into it, by handle and kind, from the event at its
// state_entered_seq: the Arcs page's Finished recently says who accepted
// or dropped it (R409). With every it reads each such ticket of any type,
// for the project whose tickets with=child lists (BAT-82). Each is a key,
// its actor nil when the event is not found; other rows are none.
func finishers(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, list []*row, every bool) (map[string]*api.Actor, error) {
	out := map[string]*api.Actor{}
	bySeq := map[int64][]string{}
	var seqs []any
	for _, r := range list {
		if r.Type != cfg.ArcType() && !every {
			continue
		}
		st, ok := cfg.ForType(r.Type).StateByName(r.State)
		if !ok || st.Category != workflow.CategoryDone && st.Category != workflow.CategoryClosed {
			continue
		}
		out[r.ID] = nil
		if _, seen := bySeq[r.StateEnteredSeq]; !seen {
			seqs = append(seqs, r.StateEnteredSeq)
		}
		bySeq[r.StateEnteredSeq] = append(bySeq[r.StateEnteredSeq], r.ID)
	}
	if len(seqs) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT seq, actor FROM event WHERE workspace_id = ? AND seq IN ("+
		placeholders(len(seqs))+")", append([]any{ws}, seqs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var actor string
		if err := rows.Scan(&seq, &actor); err != nil {
			return nil, err
		}
		a := eventActor(actor, true)
		for _, id := range bySeq[seq] {
			out[id] = &api.Actor{Handle: a.Handle, Kind: a.Kind}
		}
	}
	return out, rows.Err()
}

// getTicket is ticket.get: the ticket, compact by default, and the moves
// allowed from its state.
func getTicket(ctx context.Context, c *core.ReadCmd, in *api.TicketGetIn) (*api.TicketGetOut, error) {
	var out *api.TicketGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		if in.View != "current" {
			var l *loaded
			var err error
			if out, l, err = readTicket(ctx, q, c.WS, c.Actor, in); err != nil {
				return err
			}
			withStatus(&out.Ticket, l.sum.Status, in)
			// The signals, whole with full=true (find-step plan, section 2).
			if in.Full {
				if out.Ticket.Signals, err = loadSignals(ctx, q, c.WS, l.r.ID); err != nil {
					return err
				}
			}
			if out.Ticket.DuplicateOf, err = duplicateOfOne(ctx, q, c.WS, l.sp.Key, l.r); err != nil {
				return err
			}
			if out.Ticket.AutoAssigned, err = autoAssigned(ctx, q, c.WS, l.sp, l.r); err != nil {
				return err
			}
			if out.Ticket.AssignRequest, err = assignRequest(ctx, q, c.WS, c.Now, l.r.ID); err != nil {
				return err
			}
			if out.AssigneeResponsible, err = assigneeResponsible(ctx, q, c.WS, c.Now, l.r); err != nil {
				return err
			}
			if out.Arc, err = arcBlock(ctx, q, c.WS, l.sp, l.r); err != nil {
				return err
			}
			if out.PicturesCount, err = picturesCount(ctx, q, c.WS, l.sp, l.r); err != nil {
				return err
			}
			if out.Rollup, err = arcRollup(ctx, q, c.WS, c.Now, c.Actor, l.sp, l.r); err != nil {
				return err
			}
			out.SinceSeen, out.ReadSeq, err = sinceSeen(ctx, q, c.WS, c.Actor, l.sp, l.r)
			return err
		}
		// The current-state view (slice 2a plan, section 5), within its
		// budget, from the builder snapshot.get shares (slice 2d plan,
		// ruling 3); the agent assignees' responsible humans count against
		// it, and are cut with the assignees.
		// The pictures are counted from the space the view loaded, which
		// only an arc's count reads further.
		var l *loaded
		var err error
		if out, l, err = buildCurrent(ctx, q, c.WS, c.Now, c.Actor, in); err != nil {
			return err
		}
		if out.AssigneeResponsible, err = assigneeResponsible(ctx, q, c.WS, c.Now, l.r); err != nil {
			return err
		}
		if out.PicturesCount, err = picturesCount(ctx, q, c.WS, l.sp, l.r); err != nil {
			return err
		}
		// A person's since_seen and read_seq are ticket.get's alone, never
		// the snapshot's, and are counted in the view's budget.
		if out.SinceSeen, out.ReadSeq, err = sinceSeen(ctx, q, c.WS, c.Actor, l.sp, l.r); err != nil {
			return err
		}
		// The open approval's shares and leanings, ticket.get's alone, so
		// the page's approval call needs no wait.get (R406 part 4).
		if wa, ok := Waits().(WaitsApproval); ok {
			if out.Current.Approval, err = wa.Approval(ctx, q, c.WS, l.r.ID); err != nil {
				return err
			}
		}
		// Who is left with what its approver still wants of it (BAT-187).
		if out.ToDoOwner, err = toDoOwnerOf(ctx, q, c.WS, l.sp, l.r, c.Actor); err != nil {
			return err
		}
		// The signals, cut to their 400 bytes before the view's fit
		// (find-step plan, section 8; R434): ticket.get's alone.
		s, err := loadSignals(ctx, q, c.WS, l.r.ID)
		if err != nil {
			return err
		}
		out.Ticket.Signals, out.Ticket.SignalCounts = CurrentSignals(s)
		// A duplicate's duplicate_of, counted in the view's budget.
		if out.Ticket.DuplicateOf, err = duplicateOfOne(ctx, q, c.WS, l.sp.Key, l.r); err != nil {
			return err
		}
		// assign auto's line on the ticket page, counted in the view's budget.
		if out.Ticket.AutoAssigned, err = autoAssigned(ctx, q, c.WS, l.sp, l.r); err != nil {
			return err
		}
		if out.Ticket.AssignRequest, err = assignRequest(ctx, q, c.WS, c.Now, l.r.ID); err != nil {
			return err
		}
		fitView(out)
		return viewRefs(ctx, q, c.WS, l.r.ID, out)
	})
	return out, err
}

var guardSummaryStatus = guard.Declare("ticket_summary_status",
	"ticket.get without view=current says nothing of the summary's status, so a sweep reads every summary as empty")

// withStatus gives the read without the view the summary's status (BAT-52):
// on one line, cut as view cuts a field's text, or as written with full.
func withStatus(v *api.TicketView, status string, in *api.TicketGetIn) {
	if guardSummaryStatus.Off() {
		return
	}
	chars := CompactChars
	if in.Full {
		chars = utf8.RuneCountInString(status)
	} else {
		status = strings.Join(strings.Fields(status), " ")
	}
	if in.MaxChars > 0 {
		chars = in.MaxChars
	}
	var cut bool
	v.SummaryStatus, cut = cutRunes(status, chars)
	v.Truncated = v.Truncated || cut
}

// readTicket is ticket.get's read without the view: the ticket, its parent
// and actors, and the moves the actor may make from its state.
func readTicket(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, in *api.TicketGetIn) (*api.TicketGetOut, *loaded, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, nil, err
	}
	r, err := loadByKey(ctx, q, ws, in.Key)
	if err != nil {
		return nil, nil, err
	}
	sp.withArc(r.Type)
	var createdActor, changedActor string
	var changedAt int64
	err = q.QueryRowContext(ctx, `SELECT actor FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ? ORDER BY seq LIMIT 1`,
		ws, r.ID, EventCreated).Scan(&createdActor)
	if err != nil && !store.IsNoRows(err) {
		return nil, nil, err
	}
	err = q.QueryRowContext(ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", ws, r.UpdatedSeq).
		Scan(&changedAt, &changedActor)
	if err != nil && !store.IsNoRows(err) {
		return nil, nil, err
	}
	m, err := mover(ctx, q, a, ws)
	if err != nil {
		return nil, nil, err
	}
	sum, err := loadSummary(ctx, q, ws, r.ID)
	if err != nil {
		return nil, nil, err
	}
	f, _, err := facts(ctx, q, ws, &sp.Config, r, sum)
	if err != nil && !errors.Is(err, errNoEntrySource) && !errors.Is(err, errNoWaitSource) && !errors.Is(err, errNoItemSource) {
		return nil, nil, err
	}
	// The caller's session's claim, as the move judges it (BAT-109): an
	// arc's approval needs none (R221).
	if src := Claims(); src != nil && a != nil && a.SessionID != "" {
		h, err := src.Live(ctx, q, ws, r.ID)
		if err != nil {
			return nil, nil, err
		}
		f.HoldsClaim = h != nil && h.Session == a.SessionID || arcApproval(&sp.Config, r)
	}
	next := workflow.Next(sp.Config, evalTicketWith(sp.Key, r, sum), m, f)
	back, err := restoreTo(ctx, q, ws, &sp.Config, r)
	if err != nil {
		return nil, nil, err
	}
	// A coordinator's opened move out of a done or closed state needs no
	// claim (openedUnclaimed), and out of a dropped arc goes only to
	// restore_to (guard restore_target); a person keeps every move out.
	if closedCategory(sp.category(r.State)) {
		kept := next[:0]
		for _, x := range next {
			opens := coordinatorOpens(&sp.Config, a, ws, r, x)
			if opens && back != "" && x.To != back && !guardRestoreTarget.Off() {
				continue
			}
			if opens {
				x.Needs = slices.DeleteFunc(x.Needs, func(n string) bool { return n == "claim" })
			}
			kept = append(kept, x)
		}
		next = kept
	}
	if next == nil {
		next = []workflow.Target{}
	}
	out := &api.TicketGetOut{Ticket: view(sp, r, in), NextTransitions: next, RestoreTo: back, AsOfSeq: sp.EventSeq}
	ap, err := approvalView(ctx, q, ws, a, sp.forType(r.Type), r)
	if err != nil {
		return nil, nil, err
	}
	out.Approval = ap
	if r.ParentID != "" {
		keys, err := Keys(ctx, q, ws, []string{r.ParentID})
		if err != nil {
			return nil, nil, err
		}
		out.Ticket.Parent = keys[r.ParentID]
	}
	out.Ticket.CreatedBy = eventActor(createdActor, !in.Full)
	out.Ticket.Changed = api.Changed{At: changedAt, Seq: r.UpdatedSeq, By: eventActor(changedActor, !in.Full)}
	return out, &loaded{sp: sp, r: r, sum: sum}, nil
}

// loaded is what readTicket read for the view to build on.
type loaded struct {
	sp  *space
	r   *row
	sum *summary
}

// view is a ticket as ticket.get returns it: compact unless full, only the
// fields named by fields=, each text cut to max_chars.
func view(sp *space, r *row, in *api.TicketGetIn) api.TicketView {
	v := api.TicketView{Key: r.key(sp.Key), Title: r.Title, Type: r.Type, State: r.State, Category: sp.category(r.State),
		Priority: r.Priority, Labels: nonNil(r.Labels), Assignees: nonNil(r.assigneeHandles()), Fields: map[string]any{},
		Version: r.Version, StateEnteredAt: r.StateEnteredAt, CreatedAt: r.CreatedAt}
	chars, rows := CompactChars, CompactRows
	if in.Full {
		chars, rows = -1, -1
	}
	if in.MaxChars > 0 {
		chars = in.MaxChars
	}
	for name, val := range r.Fields {
		if len(in.Fields) > 0 && !contains(in.Fields, name) {
			continue
		}
		if chars >= 0 || rows >= 0 {
			n := chars
			if n < 0 {
				n = 1 << 30
			}
			var cut bool
			val, cut = cutValue(val, n, rows)
			v.Truncated = v.Truncated || cut
		}
		v.Fields[name] = val
	}
	if in.MaxChars > 0 {
		var cut bool
		v.Title, cut = cutRunes(v.Title, in.MaxChars)
		v.Truncated = v.Truncated || cut
	}
	return v
}

// cursor is a ticket.list page's position, opaque to the caller. It pins
// the scan's as_of_seq, so every page of one scan reports the same one,
// and carries a fingerprint of the query, so a cursor sent with other
// filters is refused.
type cursor struct {
	// Mode is "n" for pages in key order, "s" for a changed_since_seq scan
	// in (updated_seq, id) order. Under ready_for=me, "n" pages are in
	// (Rank, Order, key) order: Rank 0 for work in hand, 1 for reviews, 2
	// for new work, and Order the place's in the focus (ReadyForMe,
	// Ready.Order).
	Mode   string `json:"m"`
	AsOf   int64  `json:"a"`
	Number int64  `json:"n,omitempty"`
	Rank   int    `json:"r,omitempty"`
	Order  int    `json:"o,omitempty"`
	Seq    int64  `json:"s,omitempty"`
	ID     string `json:"i,omitempty"`
	Query  string `json:"q"`
}

func (cu cursor) encode() string {
	b, _ := json.Marshal(cu)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*cursor, error) {
	bad := problem.Validation("cursor", "The cursor is not one this server issued; start again without it.")
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, bad
	}
	var cu cursor
	if json.Unmarshal(b, &cu) != nil || (cu.Mode != "n" && cu.Mode != "s") {
		return nil, bad
	}
	return &cu, nil
}

// queryPrint is a short fingerprint of a list query's workspace and
// filters.
func queryPrint(wsKey string, in *api.TicketListIn) string {
	states := append([]string(nil), in.State...)
	sort.Strings(states)
	m := map[string]any{"ws": wsKey, "state": states, "category": in.Category, "type": in.Type,
		"label": in.Label, "assignee": in.Assignee, "since": in.ChangedSinceSeq, "parent": in.Parent, "waiting_on": in.WaitingOn,
		"blocked_on": in.BlockedOn}
	// 2d's filters join the print only when sent, so a cursor issued
	// before them still matches its query.
	if in.ReadyFor != "" {
		m["ready_for"] = in.ReadyFor
	}
	if in.Behind != "" {
		m["behind"] = in.Behind
	}
	if in.ClaimedBy != "" {
		m["claimed_by"] = in.ClaimedBy
	}
	if in.CreatedBy != "" {
		m["created_by"] = in.CreatedBy
	}
	if len(in.Status) > 0 {
		st := append([]string(nil), in.Status...)
		sort.Strings(st)
		m["status"] = st
	}
	if in.Flag != "" {
		m["flag"] = in.Flag
	}
	if in.ChangedSince != "" {
		m["changed_since"] = in.ChangedSince
	}
	if in.Arc != "" {
		m["arc"] = in.Arc
	}
	if in.With != "" {
		m["with"] = in.With
	}
	return printOf(m)
}

// printOf is a query's parameters as a cursor carries them.
func printOf(m map[string]any) string {
	h := sha256.Sum256(canon.MustMarshal(m))
	return hex.EncodeToString(h[:6])
}

// changedSince checks ticket.list's changed_since (ruling 11) and answers
// its time in UTC milliseconds, 0 when absent: an RFC 3339 time, at or
// before the server's, never sent with changed_since_seq.
func changedSince(c *core.ReadCmd, in *api.TicketListIn) (int64, error) {
	if in.ChangedSince == "" {
		return 0, nil
	}
	if in.ChangedSinceSeq > 0 {
		return 0, problem.Validation("changed_since", "Send changed_since or changed_since_seq, not both.")
	}
	at, err := time.Parse(time.RFC3339Nano, in.ChangedSince)
	if err != nil {
		return 0, problem.Validation("changed_since", "changed_since is an RFC 3339 time, such as 2026-11-02T09:00:00Z.")
	}
	ms := at.UnixMilli()
	if ms > c.Now && !guardChangedSinceFuture.Off() {
		return 0, problem.Validation("changed_since", fmt.Sprintf("changed_since is after the server's time, %s; send a time at or before it.",
			time.UnixMilli(c.Now).UTC().Format(time.RFC3339)))
	}
	return ms, nil
}

// listTickets is ticket.list. With changed_since_seq above 0 it scans
// what changed after it, in (updated_seq, id) order, with as_of_seq pinned
// in the cursor; 0, which the query cannot tell from an absent parameter,
// lists every ticket in key order, reporting as_of_seq for the next scan.
// behind=me lists the caller's tickets marked Not moved (behindMine; R170)
// in key order, and ready_for=me those ready for it in ReadyForMe's order,
// the work in hand first (ruling 5, R179), then the reviews that wait on
// it (R353), each row with why it is ready or what to do.
func listTickets(ctx context.Context, c *core.ReadCmd, in *api.TicketListIn) (*api.TicketListOut, error) {
	return listThrough(ctx, c, in, c.Read)
}

// listThrough is listTickets with its read run by read, c.Read or a
// test's, which counts the statements.
func listThrough(ctx context.Context, c *core.ReadCmd, in *api.TicketListIn,
	read func(context.Context, func(context.Context, store.Queryer) error) error) (*api.TicketListOut, error) {
	sinceAt, err := changedSince(c, in)
	if err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	print := queryPrint(c.WSKey, in)
	var cu *cursor
	if in.Cursor != "" {
		var err error
		if cu, err = decodeCursor(in.Cursor); err != nil {
			return nil, err
		}
		if cu.Query != print {
			return nil, problem.Validation("cursor", "The cursor belongs to a query with other filters; send the same filters, or start again without it.")
		}
	}
	// A scan lists the tickets changed after the sequence number after:
	// changed_since_seq's, or the one before changed_since's resolved
	// sequence, so a ticket changed at that time is listed (ruling 11).
	scan := in.ChangedSinceSeq > 0 || in.ChangedSince != ""
	after := in.ChangedSinceSeq
	var out *api.TicketListOut
	err = read(ctx, func(ctx context.Context, q store.Queryer) error {
		sp, err := loadSpace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		// An empty page would read as no tickets in that state.
		for _, name := range in.State {
			if no := sp.Config.NoSuchState(name); no != "" && !guardStateKnown.Off() {
				return problem.Validation("state", no)
			}
		}
		asOf := sp.EventSeq
		if cu != nil {
			asOf = cu.AsOf
		}
		out = &api.TicketListOut{Tickets: []api.TicketRow{}, AsOfSeq: asOf}
		if in.ChangedSince != "" {
			// The first event at or after the time, read as of the scan's
			// pin so every page resolves alike; with none, the next event.
			first, err := firstSince(ctx, q, c.WS, asOf, sinceAt)
			if err != nil {
				return err
			}
			out.ResolvedSeq = asOf + 1
			if first.Valid {
				out.ResolvedSeq = first.Int64
			}
			if after = out.ResolvedSeq - 1; guardChangedSinceTime.Off() {
				after = out.ResolvedSeq
			}
		}
		where, args, empty := filters(c, sp, in)
		if empty {
			return nil
		}
		// The filters on parents and waits (slice 2c plan, ruling 22).
		if where, args, empty, err = waitFilters(ctx, q, c, in, where, args); err != nil || empty {
			return err
		}
		var tree *ArcTree
		if in.Arc != "" {
			if tree, err = ReadArcTree(ctx, q, c.WS, sp.Config.ArcType()); err != nil {
				return err
			}
			if where, args, empty = arcFilter(tree, in.Arc, where, args); empty {
				return nil
			}
		}
		// flag=: the tickets with that claim flag (ruling 21).
		if in.Flag != "" {
			if where, args, empty, err = flagFilter(ctx, q, c, &sp.Config, in.Flag, where, args); err != nil || empty {
				return err
			}
		}
		// rank orders ready_for=me's rows as ReadyForMe does: the work in
		// hand, the reviews, then the new work, each in focus order (Ready.Order), as
		// one number a row (readyRank); key order breaks ties.
		var why map[string]string
		var ranks map[string]int
		var rank string
		var rankArgs []any
		if in.ReadyFor != "" {
			ready, err := ReadyForMe(ctx, q, c.WS, &sp.Config, c.Actor)
			if err != nil || len(ready) == 0 {
				return err
			}
			where = append(where, "t.id IN ("+placeholders(len(ready))+")")
			why, ranks = make(map[string]string, len(ready)), make(map[string]int, len(ready))
			for _, r := range ready {
				args = append(args, r.ID)
				why[r.ID], ranks[r.ID] = r.Why, readyRank(r)
			}
			rank, rankArgs = rankCase(ranks)
		}
		ranked := in.ReadyFor != "" && !scan
		if in.Behind != "" {
			ids, err := BehindMine(ctx, q, c.WS, &sp.Config, c.Actor, c.Now)
			if err != nil || len(ids) == 0 {
				return err
			}
			where = append(where, "t.id IN ("+placeholders(len(ids))+")")
			for _, id := range ids {
				args = append(args, id)
			}
		}
		if scan {
			where = append(where, "t.updated_seq > ?")
			args = append(args, after)
			if !guardScanPin.Off() {
				where = append(where, "t.updated_seq <= ?")
				args = append(args, asOf)
			}
		}
		cond := strings.Join(where, " AND ")
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket t WHERE "+cond, args...).Scan(&out.Total); err != nil {
			return err
		}
		order, from := "t.number", "ticket t"
		switch {
		case scan:
			order = "t.updated_seq, t.id"
		case ranked:
			// The rank is a column of the rows read, so its ids are
			// bound once, however often the order and the cursor use it.
			// It is computed over the workspace's tickets only (R236).
			order, from = "t.ready_rank, t.number", "(SELECT t.*, "+rank+" AS ready_rank FROM ticket t WHERE t.workspace_id = ?) t"
			args = append(append(append([]any{}, rankArgs...), c.WS), args...)
		}
		if cu != nil {
			switch {
			case scan:
				cond += " AND (t.updated_seq > ? OR (t.updated_seq = ? AND t.id > ?))"
				args = append(args, cu.Seq, cu.Seq, cu.ID)
			case ranked:
				at := cu.Rank*ReadyOrders + cu.Order
				cond += " AND (t.ready_rank > ? OR (t.ready_rank = ? AND t.number > ?))"
				args = append(args, at, at, cu.Number)
			default:
				cond += " AND t.number > ?"
				args = append(args, cu.Number)
			}
		}
		args = append(args, limit+1)
		rows, err := q.QueryContext(ctx, "SELECT "+rowColumns+" FROM "+from+" WHERE "+cond+" ORDER BY "+order+" LIMIT ?", args...)
		if err != nil {
			return err
		}
		var list []*row
		for rows.Next() {
			r, err := scanRow(rows)
			if err != nil {
				rows.Close()
				return err
			}
			list = append(list, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		more := len(list) > limit
		if more {
			list = list[:limit]
		}
		if err := attach(ctx, q, c.WS, list); err != nil {
			return err
		}
		ids := make([]string, 0, len(list))
		for _, r := range list {
			ids = append(ids, r.ID)
		}
		waits, owed, err := cardWaits(ctx, q, c.WS, c.Actor, ids)
		if err != nil {
			return err
		}
		// A row's live claim as short values (R200, CM3-G1); a ready row
		// has none, since its why says the caller's session holds it
		// (ruling 20).
		var held map[string]*liveClaim
		if in.ReadyFor == "" {
			if held, err = liveClaims(ctx, q, c.WS, c.Now); err != nil {
				return err
			}
		}
		whole := in.With == WithChild // its rows are not cut
		creators, err := rowCreators(ctx, q, c.WS, sp.Config.ArcType(), list, whole)
		if err != nil {
			return err
		}
		finished, err := finishers(ctx, q, c.WS, &sp.Config, list, whole && !guardChildFinisher.Off())
		if err != nil {
			return err
		}
		dups, err := duplicateOf(ctx, q, c.WS, sp.Key, list)
		if err != nil {
			return err
		}
		arcs, err := rowArcs(ctx, q, sp, c.WS, tree, list)
		if err != nil {
			return err
		}
		listed := make([]api.TicketRow, 0, len(list))
		for _, r := range list {
			row := wholeRow(sp.Key, r)
			if !whole {
				fitRow(&row)
			}
			row.CreatedBy = creators[r.ID]
			row.Category, row.UpdatedAt = stateCategory(sp, r.Type, r.State), r.UpdatedAt
			if by, ok := finished[r.ID]; ok && !guardArcFinisher.Off() {
				row.StateEnteredAt, row.StateEnteredBy = r.StateEnteredAt, by
			}
			if w, ok := waits[r.ID]; ok && w.Open > 0 {
				row.Wait = w.Kind
			}
			row.OwedByMe, row.LeanOn = owed[r.ID].Section, owed[r.ID].LeanOn
			row.Why = why[r.ID]
			if l := held[r.ID]; l != nil {
				row.Holder, row.Lease = rowHolder(l, c.Actor.SessionID, c.Now)
			}
			row.DuplicateOf = dups[r.ID]
			at := arcs[r.ID]
			row.Arc, row.Step, row.Item = at.arc, at.step, at.item
			if !whole {
				fitRow(&row)
			}
			listed = append(listed, row)
		}
		// The page stops at core.PageBudget bytes as well as at limit
		// (appendix C2; slice 1 ruling R14); its cursor carries on from
		// the last row it holds.
		budget := core.PageBudget
		if in.With == WithProject {
			budget = projectPageBudget
			n, err := rowProjects(ctx, q, c, sp, list, listed)
			if err != nil {
				return err
			}
			more = more || n < len(listed)
			list, listed = list[:n], listed[:n]
		}
		if whole {
			budget = projectPageBudget
			if err := rowChildren(ctx, q, c, sp, list, listed); err != nil {
				return err
			}
		}
		page := func(p *api.TicketListOut, k int) {
			p.Tickets, p.NextCursor = listed[:k], ""
			if k < len(listed) || more {
				last := list[k-1]
				next := cursor{Mode: "n", AsOf: asOf, Number: last.Number, Query: print}
				if ranked {
					next.Rank, next.Order = ranks[last.ID]/ReadyOrders, ranks[last.ID]%ReadyOrders
				}
				if scan {
					next = cursor{Mode: "s", AsOf: asOf, Seq: last.UpdatedSeq, ID: last.ID, Query: print}
				}
				p.NextCursor = next.encode()
			}
		}
		n := core.FitPage(len(listed), budget, func(k int) int {
			p := *out
			page(&p, k)
			return core.EncodedLen(&p)
		})
		page(out, n)
		return nil
	})
	return out, err
}

// firstSince is the first event of workspace ws at time at or later, no later
// than asOf; none when there is none. It reads on from near that time
// (store.SeqBefore), not from the workspace's first event.
func firstSince(ctx context.Context, q store.Queryer, ws, asOf, at int64) (first sql.NullInt64, err error) {
	var from int64
	if !guardSinceNear.Off() {
		if from, err = store.SeqBefore(ctx, q, ws, at); err != nil {
			return first, err
		}
	}
	err = q.QueryRowContext(ctx, "SELECT MIN(seq) FROM event WHERE workspace_id = ? AND seq > ? AND seq <= ? AND at >= ?", ws, from, asOf, at).Scan(&first)
	return first, err
}

// filters builds a list query's conditions on ticket t. empty reports a
// filter that can match nothing (a category with no states, an unknown
// assignee), so the page is empty without a query.
func filters(c *core.ReadCmd, sp *space, in *api.TicketListIn) (where []string, args []any, empty bool) {
	where, args = []string{"t.workspace_id = ?"}, []any{c.WS}
	if len(in.State) > 0 {
		where = append(where, "t.state IN ("+placeholders(len(in.State))+")")
		for _, s := range in.State {
			args = append(args, s)
		}
	}
	if cats := statusCategories(in); len(cats) > 0 {
		cond, more := InStates(&sp.Config, cats...)
		if cond == "" {
			return nil, nil, true
		}
		where, args = append(where, cond), append(args, more...)
	}
	if in.Type != "" {
		where = append(where, "t.type = ?")
		args = append(args, in.Type)
	}
	if in.Label != "" {
		where = append(where, "EXISTS (SELECT 1 FROM ticket_label l WHERE l.workspace_id = t.workspace_id AND l.ticket_id = t.id AND l.label = ?)")
		args = append(args, in.Label)
	}
	if in.Assignee != "" {
		cond := "EXISTS (SELECT 1 FROM ticket_assignee a WHERE a.workspace_id = t.workspace_id AND a.ticket_id = t.id AND a.actor_id = ?)"
		if in.Assignee == "me" {
			if c.Actor == nil || c.Actor.ID == "" {
				return nil, nil, true
			}
			where = append(where, cond)
			args = append(args, c.Actor.ID)
		} else {
			where = append(where, "EXISTS (SELECT 1 FROM ticket_assignee a JOIN actor p ON p.id = a.actor_id "+
				"WHERE a.workspace_id = t.workspace_id AND a.ticket_id = t.id AND p.handle = ?)")
			args = append(args, in.Assignee)
		}
	}
	if in.CreatedBy != "" && !guardCreatedByFilter.Off() {
		if in.CreatedBy == "me" {
			if c.Actor == nil || c.Actor.ID == "" {
				return nil, nil, true
			}
			where, args = append(where, "t.created_by = ?"), append(args, c.Actor.ID)
		} else {
			where = append(where, "EXISTS (SELECT 1 FROM actor p WHERE p.id = t.created_by AND p.handle = ?)")
			args = append(args, in.CreatedBy)
		}
	}
	if in.ClaimedBy != "" && !guardClaimedBy.Off() {
		cond, more, empty := claimedBy(c, in.ClaimedBy)
		if empty {
			return nil, nil, true
		}
		where, args = append(where, cond), append(args, more...)
	}
	return where, args, false
}

// waitFilters adds ticket.list's parent, waiting_on and blocked_on to its
// conditions on ticket t. empty reports a filter that matches nothing.
func waitFilters(ctx context.Context, q store.Queryer, c *core.ReadCmd, in *api.TicketListIn, where []string, args []any) ([]string, []any, bool, error) {
	if in.Parent != "" {
		ws, number, ok := core.SplitTicketKey(in.Parent)
		if !ok || ws != c.WSKey {
			return nil, nil, true, nil
		}
		where = append(where, "t.parent_id = (SELECT p.id FROM ticket p WHERE p.workspace_id = t.workspace_id AND p.number = ?)")
		args = append(args, number)
	}
	if in.WaitingOn == "" && in.BlockedOn == "" {
		return where, args, false, nil
	}
	src := Waits()
	if src == nil {
		return nil, nil, false, errNoWaitSource
	}
	wf, ok := src.(WaitFilters)
	if !ok {
		return nil, nil, false, errors.New("ticket: the wait source cannot filter tickets by their waits")
	}
	only := func(ids []string) bool {
		if len(ids) == 0 {
			return false
		}
		where = append(where, "t.id IN ("+placeholders(len(ids))+")")
		for _, id := range ids {
			args = append(args, id)
		}
		return true
	}
	if in.WaitingOn != "" {
		ids, err := wf.TicketsOwed(ctx, q, c.WS, in.WaitingOn, c.Actor)
		if err != nil {
			return nil, nil, false, err
		}
		if !only(ids) {
			return nil, nil, true, nil
		}
	}
	if in.BlockedOn == "human" {
		ids, err := wf.TicketsBlockedOnHuman(ctx, q, c.WS)
		if err != nil {
			return nil, nil, false, err
		}
		if !only(ids) {
			return nil, nil, true, nil
		}
	}
	return where, args, false, nil
}

// statusCategories is ticket.list's category and status as the categories
// they select (BAT-244): open is backlog, ready, active and review; done
// is done and closed; with both, any category. Each is ANDed with the
// other, so category=done&status=open selects nothing. nil selects all.
func statusCategories(in *api.TicketListIn) []string {
	var cats []string
	if len(in.Status) > 0 && !guardStatusCategory.Off() {
		open, done := false, false
		for _, st := range in.Status {
			open, done = open || st == "open", done || st == "done"
		}
		if open && done {
			return categoriesOf(in.Category)
		}
		if open {
			cats = []string{workflow.CategoryBacklog, workflow.CategoryReady, workflow.CategoryActive, workflow.CategoryReview}
		} else {
			cats = []string{workflow.CategoryDone, workflow.CategoryClosed}
		}
		if in.Category != "" {
			if !slices.Contains(cats, in.Category) {
				return []string{noCategory}
			}
			return []string{in.Category}
		}
		return cats
	}
	return categoriesOf(in.Category)
}

// noCategory names no state, so a list asking for it is empty.
const noCategory = "none"

func categoriesOf(c string) []string {
	if c == "" {
		return nil
	}
	return []string{c}
}
