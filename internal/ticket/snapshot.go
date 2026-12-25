package ticket

import (
	"context"
	"fmt"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// The hand-off snapshot's budgets (slice 2d plan, sections 2 and 5): 16 KB
// by default and at most 64 KB, the claims' reserve within it, and at
// least the never-cut set, R61's cap.
const SnapshotDefault, SnapshotMax, ClaimsReserve = 16 << 10, 64 << 10, 2350

// SnapshotMin is the smallest budget snapshot.get takes.
var SnapshotMin = NeverCutBudget

// Snapshot is the one builder of the hand-off snapshot (slice 2d plan,
// section 10; ruling 3): the ticket key names in workspace ws, within
// budget bytes, the caller's items first. It reads at the clock's time;
// snapshot.get reads at its command's.
func Snapshot(ctx context.Context, q store.Queryer, ws int64, key string, caller *core.Actor, budget int) (*api.Snapshot, error) {
	return snapshotAt(ctx, q, ws, time.Now().UnixMilli(), key, caller, budget, 0)
}

// getSnapshot is snapshot.get.
func getSnapshot(ctx context.Context, c *core.ReadCmd, in *api.SnapshotGetIn) (*api.Snapshot, error) {
	var out *api.Snapshot
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		var err error
		out, err = snapshotAt(ctx, q, c.WS, c.Now, in.Key, c.Actor, in.Budget, in.SinceSeq)
		return err
	})
	return out, err
}

// markOthers marks, in the live holder's snapshot (its actor, in any
// session), each open item someone else owns (F5; R207, B3-G15), as the
// owner's digest marks it held by the holder: "owned by rev-1", "owned by
// role reviewer". An unowned item, and one the holder's acting role owns,
// are its own. The mark is the row's why, so it is cut as the row is.
func markOthers(out *api.TicketGetOut, live *api.ClaimBrief, caller *core.Actor) {
	if live == nil || caller == nil || live.Actor != caller.Handle || out.Current == nil || out.Current.Items == nil {
		return
	}
	for i := range out.Current.Items.Items {
		it := &out.Current.Items.Items[i]
		if it.Owner == "" || it.Owner == live.Actor || (live.Role != "" && it.Owner == "role:"+live.Role) {
			continue
		}
		it.Why = "owned by " + strings.Replace(it.Owner, "role:", "role ", 1)
	}
}

// ChangedMax is how many ids snapshot.get's changed lists in all (CM3-G5).
const ChangedMax = 5

// snapshotChanged is snapshot.get's changed (F6): what changed on ticket id
// in (since, asOf], read from the events naming it, newest first: a
// summary.updated, and the items, waits and decisions whose events name
// it, each id once, ChangedMax in all, then a count of the rest.
func snapshotChanged(ctx context.Context, q store.Queryer, ws int64, id, key string, since, asOf int64) (*api.SnapshotChanged, error) {
	like := `%"` + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(id) + `"%`
	rows, err := q.QueryContext(ctx, `SELECT type, object_type, object_id FROM event WHERE workspace_id = ? AND seq > ? AND seq <= ?
		AND (object_id = ? OR ticket_ids LIKE ? ESCAPE '\')
		AND (type = 'summary.updated' OR object_type IN ('item', 'wait', 'decision')) ORDER BY seq DESC`, ws, since, asOf, id, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ch := &api.SnapshotChanged{}
	seen := map[string]bool{}
	var decisions []string
	for rows.Next() {
		var typ, objType, objID string
		if err := rows.Scan(&typ, &objType, &objID); err != nil {
			return nil, err
		}
		if typ == "summary.updated" {
			ch.Summary = true
			continue
		}
		if seen[objID] {
			continue
		}
		seen[objID] = true
		if len(ch.Items)+len(ch.Waits)+len(decisions) == ChangedMax {
			ch.Count++
			continue
		}
		switch objType {
		case "item":
			ch.Items = append(ch.Items, objID)
		case "wait":
			ch.Waits = append(ch.Waits, objID)
		case "decision":
			decisions = append(decisions, objID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	prefix, _, _ := strings.Cut(key, "-")
	for _, d := range decisions {
		var n int64
		if err := q.QueryRowContext(ctx, `SELECT number FROM decision WHERE id = ?`, d).Scan(&n); err != nil {
			return nil, err
		}
		ch.Decisions = append(ch.Decisions, fmt.Sprintf("%s-D%d", prefix, n))
	}
	return ch, nil
}

// buildCurrent is the builder ticket.get?view=current and snapshot.get
// share (ruling 3): the ticket, the moves a may make, and the current-state
// view's parts, a's items first, before any cut.
func buildCurrent(ctx context.Context, q store.Queryer, ws, now int64, a *core.Actor, in *api.TicketGetIn) (*api.TicketGetOut, *loaded, error) {
	out, l, err := readTicket(ctx, q, ws, a, in)
	if err != nil {
		return nil, nil, err
	}
	if out.Current, err = currentView(ctx, q, ws, now, l.sp, l.r, l.sum, a); err != nil {
		return nil, nil, err
	}
	if out.Arc, err = arcBlock(ctx, q, ws, l.sp, l.r); err != nil {
		return nil, nil, err
	}
	if out.Rollup, err = arcRollup(ctx, q, ws, now, a, l.sp, l.r); err != nil {
		return nil, nil, err
	}
	return out, l, nil
}

// snapshotAt builds the snapshot at now. The view's parts are cut by
// fitCurrent, as the view's are, measured in the snapshot's flat shape and
// against budget; then, still over, the links block and the items block
// with no rows left go whole, their counts under omitted (R174). With
// since > 0 it carries changed (F6), measured with the parts so they make
// room for it, and dropped whole, counted under omitted, only when the
// snapshot is still over budget after every cut.
func snapshotAt(ctx context.Context, q store.Queryer, ws, now int64, key string, caller *core.Actor, budget int, since int64) (*api.Snapshot, error) {
	switch {
	case budget == 0:
		budget = SnapshotDefault
	case budget < SnapshotMin, budget > SnapshotMax:
		return nil, problem.Validation("budget", "The budget is from 14,336 to 65,536 bytes.")
	}
	out, l, err := buildCurrent(ctx, q, ws, now, caller, &api.TicketGetIn{Key: key, View: "current"})
	if err != nil {
		return nil, err
	}
	r := l.r
	claims, err := snapshotClaims(ctx, q, ws, now, &l.sp.Config, r)
	if err != nil {
		return nil, err
	}
	s := &api.Snapshot{Budget: budget, Claim: claims}
	if !guardSnapshotOthers.Off() {
		markOthers(out, claims.Active, caller)
	}
	if since > 0 && !guardSnapshotSince.Off() {
		if s.Changed, err = snapshotChanged(ctx, q, ws, r.ID, out.Ticket.Key, since, out.AsOfSeq); err != nil {
			return nil, err
		}
	}
	changedCut := 0
	size := func() int {
		flatten(out, s)
		if changedCut > 0 {
			if s.Omitted == nil {
				s.Omitted = map[string]int{}
			}
			s.Omitted["changed"] = changedCut
		}
		n := core.EncodedLen(s)
		for i := 0; i < 3 && s.UsedBytes != n; i++ {
			s.UsedBytes = n
			n = core.EncodedLen(s)
		}
		return n
	}
	cut := budget
	if guardSnapshotBudget.Off() {
		cut = 1 << 30
	}
	reserveClaims(out, s, cut)
	fitCurrent(out, cut, size, dropBlocks(out))
	if err := fitRefs(ctx, q, ws, r.ID, out, cut, size); err != nil {
		return nil, err
	}
	if c := s.Changed; c != nil && size() > cut {
		changedCut = max(len(c.Items)+len(c.Waits)+len(c.Decisions)+c.Count, 1)
		s.Changed = nil
	}
	size()
	return s, nil
}

// reserveClaims keeps room for slice 3's claims beside the parts no cut
// reaches (R176, CB1-G1). A wait's condition and the work pointer are free
// text in the never-cut set, so in a multi-byte or escaped text they take
// several times the bytes they take in Latin. When the parts no cut
// reaches and the claims' reserve pass budget, each is cut to the bytes its
// Latin value at the write limit takes: a condition to WaitConditionCut in
// all, the reference first, and the work pointer to WorkBytes in all, its
// last path first and its head last. A cut value ends in "…", and each
// condition or pointer cut is counted under omitted. At the default budget
// the reserve fits, so nothing is cut. C1's overflow rule, which the fit
// applies first, is applied before the parts are measured. The claims
// block stands in the reserve, never beside it: the floor is measured with
// the reserve in the block's place, and the block is cut to fit the
// reserve (fitClaims) at the floor or whenever it passes it.
func reserveClaims(out *api.TicketGetOut, s *api.Snapshot, budget int) {
	if guardSnapshotLatin.Off() || guardViewFit.Off() {
		return
	}
	if NeverCutSize(out) > NeverCutBudget {
		overflowCut(out)
	}
	block := s.Claim
	s.Claim = api.SnapshotClaim{}
	floor := floorSize(out, s)+ClaimsReserve > budget
	s.Claim = block
	if floor || claimsSize(&s.Claim) > ClaimsReserve {
		fitClaims(&s.Claim)
	}
	if !floor {
		return
	}
	c := out.Current
	if c.Omitted == nil {
		c.Omitted = map[string]int{}
	}
	if w := c.Waits; w != nil {
		list := make([]api.WaitBrief, len(w.Waits))
		for i, x := range w.Waits {
			if x.Condition != nil {
				cond := *x.Condition
				if cutInAll(api.WaitConditionCut, &cond.Ref, &cond.Event, &cond.Status) {
					x.Truncated = true
					c.Omitted["waits.condition"]++
				}
				x.Condition = &cond
			}
			list[i] = x
		}
		ww := *w
		ww.Waits = list
		c.Waits = &ww
	}
	if h := c.LastHandoff; h != nil && h.Work != nil {
		w := *h.Work
		w.Paths = append([]string(nil), w.Paths...)
		fields := make([]*string, 0, len(w.Paths)+2)
		for i := len(w.Paths) - 1; i >= 0; i-- {
			fields = append(fields, &w.Paths[i])
		}
		if cutInAll(api.WorkBytes, append(fields, &w.Branch, &w.Head)...) {
			c.Omitted["handoff.work"]++
		}
		h.Work = &w
	}
}

// floorSize is the snapshot's size with every part a cut reaches left out:
// the parts no cut reaches, with omitted holding every count a cut can
// add, each at its largest (R179, CB1-G5). A cut only lowers a count or
// leaves it out, so no answer's parts no cut reaches pass this size.
func floorSize(out *api.TicketGetOut, s *api.Snapshot) int {
	flatten(out, s)
	f := *s
	f.Evidence, f.Questions, f.Findings, f.NextTransitions, f.Refs, f.Items, f.Links = nil, nil, nil, nil, nil, nil, nil
	f.Arc, f.Rollup = nil, nil
	f.Ticket.Fields, f.Ticket.Labels, f.Ticket.Assignees = map[string]any{}, []string{}, []string{}
	f.Omitted = largestOmitted(out, s.Omitted)
	return core.EncodedLen(&f)
}

// largestOmitted is omitted with each count a cut can add at its largest:
// every row of each part C2's order cuts, a block's whole counts once it
// goes, each ticket field, label and assignee, every ref the summary
// names, each wait's condition, the work pointer, and the arc block and
// the rollup.
func largestOmitted(out *api.TicketGetOut, omitted map[string]int) map[string]int {
	c := out.Current
	m := make(map[string]int, len(omitted)+16)
	for k, n := range omitted {
		m[k] = n
	}
	add := func(part string, n int) {
		if n > 0 {
			m[part] += n
		}
	}
	add("evidence", len(c.LatestEvidence))
	add("questions", len(c.OpenQuestions))
	add("findings", len(c.OpenFindings))
	add("next_transitions", len(out.NextTransitions))
	if l := c.Links; l != nil {
		add("links", max(l.Count, m["links"]+len(l.Links))-m["links"])
		add("links.children", l.Children)
		add("links.blocks", max(l.BlocksCount, len(l.Blocks)))
	}
	if it := c.Items; it != nil {
		add("items", max(it.Count, m["items"]+len(it.Items))-m["items"])
	}
	add("ticket.fields", len(out.Ticket.Fields))
	add("ticket.labels_assignees", len(out.Ticket.Labels)+len(out.Ticket.Assignees))
	sv := c.Summary
	add("refs", len(RefIDsOf([]string{sv.Goal, sv.Status, sv.NextStep, sv.Notes}, sv.StatusEvidence)))
	if w := c.Waits; w != nil {
		for _, x := range w.Waits {
			if x.Condition != nil {
				add("waits.condition", 1)
			}
		}
	}
	if h := c.LastHandoff; h != nil && h.Work != nil {
		add("handoff.work", 1)
	}
	if out.Arc != nil {
		add("arc", 1)
	}
	if out.Rollup != nil {
		add("rollup", 1)
	}
	return m
}

// cutInAll cuts fields, in order, until their encoded sizes less the
// quotes add up to at most n bytes, each cut field ending in "…". It
// reports whether it cut.
func cutInAll(n int, fields ...*string) bool {
	over := -n
	for _, f := range fields {
		over += strLen(*f) - 2
	}
	did := false
	for _, f := range fields {
		size := strLen(*f) - 2
		if over <= 0 {
			break
		}
		if size <= len("…") {
			continue
		}
		v, _ := cutBytes(*f, max(size-over-len("…"), 0))
		*f = v + "…"
		over -= size - (strLen(*f) - 2)
		did = true
	}
	return did
}

// dropBlocks are the snapshot's last cuts before the ticket's own fields:
// the links block, then the items block, each once C2's order has cut its
// rows, its counts kept under omitted.
func dropBlocks(out *api.TicketGetOut) []func() {
	c := out.Current
	return []func(){
		func() {
			if l := c.Links; l != nil && len(l.Links) == 0 {
				c.Links = nil
				omit(c.Omitted, "links", l.Count)
				omit(c.Omitted, "links.children", l.Children)
				omit(c.Omitted, "links.blocks", max(l.BlocksCount, len(l.Blocks)))
			}
		},
		func() {
			if it := c.Items; it != nil && len(it.Items) == 0 {
				c.Items = nil
				omit(c.Omitted, "items", it.Count)
			}
		},
	}
}

// omit sets part's count under omitted to n, the whole of what is not
// shown, when there is any.
func omit(omitted map[string]int, part string, n int) {
	if n > 0 {
		omitted[part] = n
	}
}

// flatten writes the view's parts into the snapshot's flat shape (F4): the
// ticket without who created it and when, and no empty block (R174).
func flatten(out *api.TicketGetOut, s *api.Snapshot) {
	t, c := &out.Ticket, out.Current
	s.AsOfSeq = out.AsOfSeq
	s.Ticket = api.SnapshotTicket{Key: t.Key, Title: t.Title, Type: t.Type, State: t.State, Category: t.Category, Priority: t.Priority,
		Labels: t.Labels, Assignees: t.Assignees, Fields: t.Fields, Version: t.Version, StateEnteredAt: t.StateEnteredAt,
		Changed: t.Changed, Parent: t.Parent, Truncated: t.Truncated}
	s.Summary, s.Handoff, s.Waits, s.Decisions = c.Summary, c.LastHandoff, c.Waits, c.Decisions
	s.Arc, s.Rollup = out.Arc, out.Rollup
	s.Items, s.Links = c.Items, c.Links
	if s.Items != nil && s.Items.Count == 0 && len(s.Items.Items) == 0 {
		s.Items = nil
	}
	if l := s.Links; l != nil && l.Count == 0 && len(l.Links) == 0 && l.Parent == "" && l.Children == 0 && len(l.Blocks) == 0 && l.BlocksCount == 0 {
		s.Links = nil
	}
	s.Questions, s.Findings, s.Evidence = c.OpenQuestions, c.OpenFindings, c.LatestEvidence
	s.NextTransitions, s.Flags, s.Activity, s.Refs = out.NextTransitions, c.Flags, c.Activity, c.Refs
	if guardSnapshotHandoff.Off() {
		s.Handoff = nil
	}
	if guardSnapshotVersions.Off() {
		s.Ticket.Version, s.Summary.Version = 0, 0
	}
	s.Omitted = nil
	if len(c.Omitted) > 0 {
		s.Omitted = make(map[string]int, len(c.Omitted))
		for k, n := range c.Omitted {
			s.Omitted[flatPart(k)] = n
		}
	}
}

// flatPart names a view's omitted part as the snapshot's flat members do.
func flatPart(part string) string {
	switch part {
	case "latest_evidence":
		return "evidence"
	case "open_questions":
		return "questions"
	case "open_findings":
		return "findings"
	}
	return part
}

// Mine reports whether an item's owner is a: its handle, or a role it acts
// with in workspace ws (a person's labels there, an agent's acting role),
// as item.list?owner=me reads it.
func Mine(ctx context.Context, q store.Queryer, ws int64, a *core.Actor) (func(owner string) bool, error) {
	roles, err := heldRoles(ctx, q, a, ws)
	if err != nil {
		return nil, err
	}
	return func(owner string) bool {
		if owner != "" && owner == a.Handle {
			return true
		}
		label, ok := strings.CutPrefix(owner, "role:")
		if !ok {
			return false
		}
		for _, r := range roles {
			if r == label {
				return true
			}
		}
		return false
	}, nil
}
