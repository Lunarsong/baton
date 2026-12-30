// Package item holds a ticket's items (design 2 and 7.5; appendix C1, E2;
// slice 2c plan, sections 2, 3 and 10): the checklist its owner ticks,
// each with what done means and evidence for done. It is the item table's
// only writer: item.add, item.update, item.get and item.list.
//
// It imports internal/ticket and internal/decision, never the reverse: its
// Module's Provide registers the ItemSource through which the ticket
// package counts a ticket's open items for no_open items, reads the
// current-state view's items block, and drops the open items in the
// command of a move that closes the ticket and restores them in its reopen
// (F1). internal/app registers this module after decision's, and refuses
// to start without the source.
package item

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// IDPrefix starts an item's id.
const IDPrefix = "i"

// The events and object type of items (appendix A10).
const (
	EventAdded   = "item.added"
	EventUpdated = "item.updated"
	ObjectType   = "item"
)

// The drop reasons a ticket's close writes (F1), and the reason its reopen
// restores them with.
const (
	ReasonTicketDone     = "ticket done"
	ReasonTicketClosed   = "ticket closed"
	ReasonTicketReopened = "ticket reopened"
)

var (
	guardCloseDropsItems = guard.Declare("close_drops_items",
		"a ticket's close leaves its open items open, and its reopen restores none (F1)")
	guardItemsCount = guard.Declare("items_count",
		"no_open items counts no item, so open items never stop a move")
)

// Module returns the package's plug-in for internal/app. Its Provide
// registers the ticket package's item source and item seeder (F7), and
// slice 3's two behind reasons; its Bind
// binds the item operations.
func Module() deps.Module {
	return deps.Module{Name: "item", Provide: func(*deps.Deps) {
		ticket.UseItems(source{})
		ticket.UseItemSeeder(source{})
		addBehindReasons()
	}, Bind: bind, Checks: Checks()}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "item.add", addHandler())
	core.BindWrite(r, "item.update", updateHandler())
	core.UseProposedCheck("item.update", checkProposed)
	core.BindRead(r, "item.get", getItem)
	core.BindRead(r, "item.list", listItems)
	core.BindWrite(r, "item.settle", settleHandler())
	core.BindRead(r, "item.cues", cues)
}

// item is one item, as its row holds it.
type item struct {
	ID, TicketID, TicketKey string
	Text, State, Owner      string
	DoneWhen, Confidence    string
	Detail                  string
	Evidence                []api.EvidenceRef
	SourceDecisionID        string
	SourceEntryID           string
	SourceItem              string
	Position                int64
	DropReason              string
	TouchedSeq, CreatedSeq  int64
	ClosedSeq, ClosedAt     int64
	ClosedBy                string
	Version                 int64
	CreatedAt               int64
	CreatedBy               string
}

// unverified reports whether a done item lacks evidence, or is assumed:
// "done · no evidence" (F2).
func (i *item) unverified() bool {
	return i.State == api.ItemDone && (len(i.Evidence) == 0 || i.Confidence == api.ConfidenceAssumed)
}

const columns = `i.id, i.ticket_id, i.text, i.state, COALESCE(i.owner, ''), COALESCE(i.done_when, ''), COALESCE(i.confidence, ''),
	i.evidence, COALESCE(i.source_decision_id, ''), COALESCE(i.source_entry_id, ''), i.position, COALESCE(i.drop_reason, ''),
	i.touched_seq, i.created_seq, COALESCE(i.closed_seq, 0), COALESCE(i.closed_at, 0), COALESCE(i.closed_by, ''), i.version,
	i.created_at, i.created_by, t.number, ws.key, COALESCE(i.source_item, ''), COALESCE(i.detail, '')`

const from = ` FROM item i JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
	JOIN workspace ws ON ws.id = i.workspace_id`

func scan(sc interface{ Scan(...any) error }) (*item, error) {
	it := &item{}
	var ev, wsKey string
	var number int64
	if err := sc.Scan(&it.ID, &it.TicketID, &it.Text, &it.State, &it.Owner, &it.DoneWhen, &it.Confidence, &ev, &it.SourceDecisionID,
		&it.SourceEntryID, &it.Position, &it.DropReason, &it.TouchedSeq, &it.CreatedSeq, &it.ClosedSeq, &it.ClosedAt, &it.ClosedBy,
		&it.Version, &it.CreatedAt, &it.CreatedBy, &number, &wsKey, &it.SourceItem, &it.Detail); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(ev), &it.Evidence); err != nil {
		return nil, fmt.Errorf("item %s: evidence: %w", it.ID, err)
	}
	if it.Evidence == nil {
		it.Evidence = []api.EvidenceRef{}
	}
	it.TicketKey = fmt.Sprintf("%s-%d", wsKey, number)
	return it, nil
}

func list(ctx context.Context, q store.Queryer, query string, args ...any) ([]*item, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*item
	for rows.Next() {
		it, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ofTicket lists a ticket's items in state ("" for every one), by
// position: an item placed at a position goes before those already there,
// so of items at one position the one placed or changed last comes first.
func ofTicket(ctx context.Context, q store.Queryer, ws int64, ticketID, state string) ([]*item, error) {
	query := "SELECT " + columns + from + " WHERE i.workspace_id = ? AND i.ticket_id = ?"
	args := []any{ws, ticketID}
	if state != "" {
		query += " AND i.state = ?"
		args = append(args, state)
	}
	return list(ctx, q, query+" ORDER BY i.position, i.touched_seq DESC, i.id", args...)
}

// source is the ticket package's way into the items.
type source struct{}

// OpenCount counts the ticket's open items; with unverified, a done item
// without evidence, or assumed, counts as open (F2).
func (source) OpenCount(ctx context.Context, q store.Queryer, ws int64, ticketID string, unverified bool) (int, error) {
	if guardItemsCount.Off() {
		return 0, nil
	}
	var n int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM item WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'", ws, ticketID).
		Scan(&n); err != nil {
		return 0, err
	}
	if !unverified {
		return n, nil
	}
	done, err := ofTicket(ctx, q, ws, ticketID, api.ItemDone)
	if err != nil {
		return 0, err
	}
	for _, it := range done {
		if it.unverified() {
			n++
		}
	}
	return n, nil
}

// askedWith keeps the open items that the command of event ?, the ticket's
// approval, added or asked for again: it has an event of each, of its own
// time and actor. One added or worked on since, that no approval asked for,
// is not among them.
const askedWith = ` WHERE i.workspace_id = ? AND i.ticket_id = ? AND i.state = 'open' AND EXISTS (SELECT 1 FROM event a
	JOIN event e ON e.workspace_id = a.workspace_id AND e.seq > a.seq AND e.at = a.at AND e.actor_id = a.actor_id
	WHERE a.workspace_id = i.workspace_id AND a.seq = ? AND e.object_id = i.id)`

// OpenAsked counts the ticket's open items its approval, event approval,
// asked for (ticket.ItemsBlocking).
func (source) OpenAsked(ctx context.Context, q store.Queryer, ws int64, ticketID string, approval int64) (n int, err error) {
	err = q.QueryRowContext(ctx, "SELECT COUNT(*) FROM item i"+askedWith, ws, ticketID, approval).Scan(&n)
	return n, err
}

// Blocking lists the items a no_open guard counts, open ones first and
// then, with unverified, those done without evidence, at most limit; with
// approval, the open ones that event asked for alone (ticket.ItemsBlocking).
func (source) Blocking(ctx context.Context, q store.Queryer, ws int64, ticketID string, approval int64, unverified bool, limit int) ([]ticket.BlockingItem, error) {
	open, err := ofTicket(ctx, q, ws, ticketID, api.ItemOpen)
	if approval > 0 {
		open, err = list(ctx, q, "SELECT "+columns+from+askedWith+" ORDER BY i.position, i.touched_seq DESC, i.id", ws, ticketID, approval)
	}
	if err != nil {
		return nil, err
	}
	all := append([]*item(nil), open...)
	if unverified {
		done, err := ofTicket(ctx, q, ws, ticketID, api.ItemDone)
		if err != nil {
			return nil, err
		}
		for _, it := range done {
			if it.unverified() {
				all = append(all, it)
			}
		}
	}
	var out []ticket.BlockingItem
	for _, it := range all {
		if len(out) == limit {
			break
		}
		text, _ := core.CutText(it.Text, blockingText)
		out = append(out, ticket.BlockingItem{ID: it.ID, Text: text, Owner: it.Owner, Unverified: it.unverified()})
	}
	return out, nil
}

// blockingText is what a blocked refusal keeps of an item's text, in
// bytes.
const blockingText = 60

// Current is the current-state view's items block: the open items by
// position, at most api.ItemViewRows, and the count of them all.
func (s source) Current(ctx context.Context, q store.Queryer, ws int64, ticketID string) (api.CurrentItems, error) {
	return s.CurrentMine(ctx, q, ws, ticketID, nil)
}

// CurrentMine is the items block with the reader's open items first, those
// mine reports, each group by position (F4); a nil mine keeps position
// alone.
func (source) CurrentMine(ctx context.Context, q store.Queryer, ws int64, ticketID string, mine func(owner string) bool) (api.CurrentItems, error) {
	open, err := ofTicket(ctx, q, ws, ticketID, api.ItemOpen)
	if err != nil {
		return api.CurrentItems{}, err
	}
	if mine != nil {
		sort.SliceStable(open, func(i, j int) bool { return mine(open[i].Owner) && !mine(open[j].Owner) })
	}
	out := api.CurrentItems{Items: []api.ItemBrief{}, Count: len(open)}
	for _, it := range open {
		if len(out.Items) == api.ItemViewRows {
			break
		}
		b := api.ItemBrief{ID: it.ID, Text: it.Text, Owner: it.Owner, DoneWhen: it.DoneWhen}
		if it.SourceDecisionID != "" {
			if b.SourceDecision, err = decisionKey(ctx, q, ws, it.SourceDecisionID); err != nil {
				return api.CurrentItems{}, err
			}
		}
		var cut1, cut2 bool
		b.Text, cut1 = core.CutText(b.Text, ViewText)
		b.DoneWhen, cut2 = core.CutText(b.DoneWhen, ViewText)
		b.Truncated = cut1 || cut2
		out.Items = append(out.Items, b)
	}
	return out, nil
}

// ViewText is what the current-state view keeps of an item's text and
// done_when, in bytes (appendix C1; slice 2c plan, section 5).
const ViewText = 120

// CloseItems drops the ticket's open items in a move that closes it
// ("ticket done" or "ticket closed"), each recorded as item.updated, with
// the move as its closed_seq; and with reopen restores those that close
// dropped (F1).
func (source) CloseItems(c *core.Cmd, t *ticket.Ref, reopen bool) error {
	if guardCloseDropsItems.Off() {
		return nil
	}
	if reopen {
		dropped, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE i.workspace_id = ? AND i.ticket_id = ? AND i.state = 'dropped'
			AND i.closed_seq = ? AND i.drop_reason IN (?, ?) ORDER BY i.position, i.touched_seq DESC, i.id`,
			c.WS, t.ID, t.LeftSeq, ReasonTicketDone, ReasonTicketClosed)
		if err != nil {
			return err
		}
		for _, it := range dropped {
			if _, err := change(c, it, api.ItemOpen, ReasonTicketReopened, nil, 0); err != nil {
				return err
			}
		}
		return nil
	}
	reason := ReasonTicketClosed
	if t.Category == workflow.CategoryDone {
		reason = ReasonTicketDone
	}
	open, err := ofTicket(c.Ctx, c.Q, c.WS, t.ID, api.ItemOpen)
	if err != nil {
		return err
	}
	for _, it := range open {
		if _, err := change(c, it, api.ItemDropped, reason, nil, t.StateEnteredSeq); err != nil {
			return err
		}
	}
	return nil
}

// decisionKey names a decision by its key.
func decisionKey(ctx context.Context, q store.Queryer, ws int64, id string) (string, error) {
	var key string
	var number int64
	err := q.QueryRowContext(ctx, `SELECT w.key, d.number FROM decision d JOIN workspace w ON w.id = d.workspace_id
		WHERE d.workspace_id = ? AND d.id = ?`, ws, id).Scan(&key, &number)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-D%d", key, number), nil
}

// addedPayload is item.added: the whole item as added. The object is the
// item; ticket_ids names its ticket.
type addedPayload struct {
	Ticket         string            `json:"ticket"`
	Text           string            `json:"text"`
	Owner          string            `json:"owner,omitempty"`
	DoneWhen       string            `json:"done_when,omitempty"`
	Confidence     string            `json:"confidence,omitempty"`
	Evidence       []api.EvidenceRef `json:"evidence"`
	SourceDecision string            `json:"source_decision,omitempty"`
	SourceEntry    string            `json:"source_entry,omitempty"`
	// SourceItem is the item item.settle moved here from (slice 2d, F3).
	SourceItem string `json:"source_item,omitempty"`
	Position   int64  `json:"position"`
	// Detail is a step's technical notes (BAT-143).
	Detail string `json:"detail,omitempty"`
}

// updatedPayload is item.updated: the new value of each attribute that
// changed under set, its old value under was, and why, for a drop or a
// close's drop and its reopen's restore. set.state moves it.
type updatedPayload struct {
	Ticket string         `json:"ticket"`
	Set    map[string]any `json:"set"`
	Was    map[string]any `json:"was"`
	Reason string         `json:"reason,omitempty"`
	// Settled names how item.settle settled the item: keep, done, dropped
	// or moved (slice 2d, F3).
	Settled string `json:"settled,omitempty"`
}

// fields is what item.update changes besides the state, each nil when it
// stays.
type fields struct {
	Text, Owner, DoneWhen *string
	Detail                *string
	Position              int64
	Confidence            *string
	Evidence              *[]api.EvidenceRef
	// Mentioned is the parties the new detail's mentions address
	// (R390), its event's audience besides the owner's.
	Mentioned []string
}

// change records one item.updated: to its new state (or the same), with
// the fields given, and why. closeSeq is the event a close's drop counts
// as its closed_seq (the move); 0 makes it the item.updated's own.
// Moving to done or dropped sets closed_seq, closed_at and closed_by;
// moving to open clears them. Any change raises touched_seq. A change of
// nothing records nothing and returns 0.
func change(c *core.Cmd, it *item, state, reason string, f *fields, closeSeq int64) (int64, error) {
	return changeAs(c, it, state, reason, f, closeSeq, "")
}

// changeAs is change for item.settle, whose event names how the item was
// settled. A settled item always records its event, even when nothing else
// changes, so its touched_seq rises (settle_items).
func changeAs(c *core.Cmd, it *item, state, reason string, f *fields, closeSeq int64, settled string) (int64, error) {
	set, was := map[string]any{}, map[string]any{}
	next := *it
	if state != it.State {
		set["state"], was["state"] = state, it.State
		next.State = state
	}
	if f != nil {
		str := func(name string, p *string, cur *string) {
			if p != nil && *p != *cur {
				set[name], was[name] = nullString(*p), nullString(*cur)
				*cur = *p
			}
		}
		str("text", f.Text, &next.Text)
		str("owner", f.Owner, &next.Owner)
		str("done_when", f.DoneWhen, &next.DoneWhen)
		str("detail", f.Detail, &next.Detail)
		str("confidence", f.Confidence, &next.Confidence)
		if f.Position > 0 && f.Position != it.Position {
			set["position"], was["position"] = f.Position, it.Position
			next.Position = f.Position
		}
		if f.Evidence != nil && !sameEvidence(*f.Evidence, it.Evidence) {
			set["evidence"], was["evidence"] = nonNil(*f.Evidence), it.Evidence
			next.Evidence = nonNil(*f.Evidence)
		}
	}
	switch {
	case state == api.ItemDropped && state != it.State:
		set["drop_reason"], was["drop_reason"] = reason, nullString(it.DropReason)
		next.DropReason = reason
	case state != api.ItemDropped && it.DropReason != "":
		set["drop_reason"], was["drop_reason"] = nil, it.DropReason
		next.DropReason = ""
	}
	if len(set) == 0 && settled == "" {
		return 0, nil
	}
	aud, err := audience(c, next.Owner, it.TicketID)
	if err != nil {
		return 0, err
	}
	if f != nil {
		aud = append(aud, f.Mentioned...)
	}
	seq, err := c.Emit(core.EventIn{Type: EventUpdated, ObjectType: ObjectType, ObjectID: it.ID, VersionAfter: it.Version + 1,
		TicketIDs: []string{it.TicketID}, Payload: updatedPayload{Ticket: it.TicketKey, Set: set, Was: was, Reason: reason, Settled: settled}, Audience: aud})
	if err != nil {
		return 0, err
	}
	if next.State == api.ItemOpen {
		next.ClosedSeq, next.ClosedAt, next.ClosedBy = 0, 0, ""
	} else if state != it.State {
		next.ClosedSeq, next.ClosedAt, next.ClosedBy = seq, c.Now, c.Actor.ID
		if closeSeq > 0 {
			next.ClosedSeq = closeSeq
		}
	}
	ev, err := canon.Marshal(evidenceValues(next.Evidence))
	if err != nil {
		return 0, fmt.Errorf("item evidence: %w", err)
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE item SET text = ?, state = ?, owner = ?, done_when = ?, detail = ?, confidence = ?, evidence = ?,
		position = ?, drop_reason = ?, touched_seq = ?, closed_seq = ?, closed_at = ?, closed_by = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
		next.Text, next.State, nullString(next.Owner), nullString(next.DoneWhen), nullString(next.Detail), nullString(next.Confidence), string(ev), next.Position,
		nullString(next.DropReason), seq, nullInt(next.ClosedSeq), nullInt(next.ClosedAt), nullString(next.ClosedBy), c.Now, c.Actor.ID,
		c.WS, it.ID, it.Version)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n != 1 {
		return 0, fmt.Errorf("item %s: the conditional update changed %d rows under the lock", it.ID, n)
	}
	if err := ticket.CopyText(c, ticket.TextItem, it.TicketID, it.ID); err != nil {
		return 0, err
	}
	if _, changed := set["evidence"]; changed {
		if err := ticket.ResolveRefs(c, core.RefPlace{Object: RefObject, ID: it.ID, Ticket: it.TicketKey}, "fields.", nil, next.Evidence, true,
			len(it.Evidence)); err != nil {
			return 0, err
		}
	}
	next.Version, next.TouchedSeq = it.Version+1, seq
	*it = next
	return seq, ticket.Touch(c, it.TicketID, seq, false)
}

// audience addresses an item's event to its owner (a member by id, or its
// role) and its ticket's assignees (A9; ruling 31).
func audience(c *core.Cmd, owner, ticketID string) ([]string, error) {
	var out []string
	switch {
	case strings.HasPrefix(owner, "role:"):
		out = append(out, owner)
	case owner != "":
		var id string
		err := c.Q.QueryRowContext(c.Ctx, `SELECT p.id FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`,
			c.WS, owner).Scan(&id)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if id != "" {
			out = append(out, core.AudienceActor+id)
		}
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT actor_id FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ?", c.WS, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, core.AudienceActor+id)
	}
	return out, rows.Err()
}

func sameEvidence(a, b []api.EvidenceRef) bool {
	x, _ := json.Marshal(nonNil(a))
	y, _ := json.Marshal(nonNil(b))
	return string(x) == string(y)
}

func nonNil(r []api.EvidenceRef) []api.EvidenceRef {
	if r == nil {
		return []api.EvidenceRef{}
	}
	return r
}

// evidenceValues is evidence as plain JSON values, for the stored column,
// as an entry's.
func evidenceValues(refs []api.EvidenceRef) []any {
	out := []any{}
	for _, r := range refs {
		m := map[string]any{}
		if r.URL != "" {
			m["url"] = r.URL
		}
		if r.URLKind != "" {
			m["url_kind"] = r.URLKind
		}
		if r.Entry != "" {
			m["entry"] = r.Entry
		}
		if r.Attachment != "" {
			m["attachment"] = r.Attachment
		}
		out = append(out, m)
	}
	return out
}

// RefObject is the object attachment_ref names an item's places under:
// evidence[i].
const RefObject = "item"

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}
