package merge_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// merged lists c's Check rows of source merged, each line of one agent's
// rows read as its rows.
func (w *world) merged(c *apitest.Client) []api.CheckRow {
	w.t.Helper()
	var rows []api.CheckRow
	for _, r := range w.checks(c, "") {
		switch {
		case r.Source != "merged":
		case r.Group != "":
			rows = append(rows, w.checks(c, r.Group)...)
		default:
			rows = append(rows, r)
		}
	}
	return rows
}

// checks lists c's Check rows, or one group's.
func (w *world) checks(c *apitest.Client, group string) []api.CheckRow {
	w.t.Helper()
	q := url.Values{"section": {api.SectionCheck}}
	if group != "" {
		q.Set("group", group)
	}
	var out api.NeedsGetOut
	c.CallQuery("needs.get", nil, q, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var rows []api.CheckRow
	for _, s := range out.Sections {
		if s.Section == api.SectionCheck {
			rows = append(rows, s.Checks...)
		}
	}
	return rows
}

// TestMergeCheck (find-step plan, section 5): an agent's merge and its
// unmerge are each a Check row of source merged for the person
// responsible for that agent, naming the agent, the duplicate and the
// ticket it went into, and opening the duplicate; nobody else sees them,
// and a person's own merge makes none.
func TestMergeCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		of, dup := w.ticket(w.impl), w.ticket(w.impl)
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, dup).WantStatus(t, http.StatusOK)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		rows := w.merged(w.lead)
		want := []string{"impl-1 merged " + dup + " into " + of, "impl-1 unmerged " + dup + " from " + of}
		if len(rows) != len(want) {
			t.Fatalf("the lead's merged rows: %+v; want %d, the agent's merge and unmerge, none for the lead's own merge", rows, len(want))
		}
		// Check orders rows by time, then id: one fake clock's rows come by id.
		got := map[string]api.CheckRow{}
		for _, r := range rows {
			got[r.What] = r
		}
		codes := []string{"merged", "unmerged"}
		for i, what := range want {
			if r, ok := got[what]; !ok || r.Code != codes[i] || r.Ticket != dup || r.Target != of || r.Actor != "impl-1" || r.Workspace != apitest.PA ||
				r.Read != "ticket.get" || !strings.HasPrefix(r.ID, "e") {
				t.Errorf("merged rows: %+v; want %q, code %s, on %s, target %s, by impl-1, read ticket.get, an event's id", rows, what, codes[i], dup, of)
			}
		}
		// The two are one line of impl-1's, which counts each and carries
		// no code, standing for both.
		var lines []api.CheckRow
		for _, l := range w.checks(w.lead, "") {
			if l.Source == "merged" {
				lines = append(lines, l)
			}
		}
		if words := "impl-1 merged 1 ticket and unmerged 1"; len(lines) != 1 || lines[0].Group == "" || lines[0].Code != "" || lines[0].What != words {
			t.Errorf("the lead's merged lines: %+v; want one group, no code, %q", lines, words)
		}
		if got := w.merged(w.pat); len(got) != 0 {
			t.Errorf("pat's merged rows: %+v; want none, pat answers for no agent", got)
		}
		w.Check(t)
	})
}

// TestMergeNoteStep (find-step plan, section 5, Arcs): the merge note
// names the arc's step the duplicate was made from, and the ticket it
// goes into keeps its own parent and step.
func TestMergeNoteStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var arc api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": workflow.ArcTypeDefault,
			"title": apitest.NextTitle(t), "summary": body{"goal": "Checkout totals are right end to end."}}).WantStatus(t, http.StatusCreated).JSON(t, &arc)
		var step api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": arc.Ticket.Key}, body{"text": "Totals round per line", "done_when": "Every line rounds before the sum"}).
			WantStatus(t, http.StatusCreated).JSON(t, &step)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'plan-review' WHERE id = ?", w.ticketID(arc.Ticket.Key)); err != nil {
			t.Fatal(err)
		}
		w.lead.Call("ticket.transition", apitest.P{"key": arc.Ticket.Key}, body{"to": "building", "expected_version": w.get(arc.Ticket.Key).Ticket.Version}).
			WantStatus(t, http.StatusOK)
		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("step"), "title": apitest.NextTitle(t), "parent": arc.Ticket.Key,
			"fields": body{"from_item": step.Item.ID}, "summary": body{"goal": "Each line rounds before the sum."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		dup, of := made.Ticket.Key, w.ticket(w.lead)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		line := fmt.Sprintf("%s was made from %s's step “Totals round per line”.", dup, arc.Ticket.Key)
		notes := w.notes(of)
		if len(notes) != 1 || !strings.Contains(notes[0], line) {
			t.Errorf("%s's notes: %q; want the merge note naming the step: %q", of, notes, line)
		}
		var parent, fields string
		w.query("SELECT COALESCE(parent_id, ''), COALESCE(fields, '') FROM ticket WHERE id = ?", []any{w.ticketID(of)}, &parent, &fields)
		if parent != "" || strings.Contains(fields, "from_item") {
			t.Errorf("%s after the merge: parent %q, fields %s; want its own, no parent and no step", of, parent, fields)
		}
	})
}

// TestMergeLinkLimit (R435): a merge whose copied links would take the
// ticket it goes into past 50 live links is refused too_many_links,
// naming the limit, and changes nothing.
func TestMergeLinkLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup := w.ticket(w.lead), w.ticket(w.lead)
		for i := 0; i < api.LinksLiveMax; i++ {
			w.link(of, body{"kind": "external", "url": fmt.Sprintf("https://ci.example.org/runs/%d", i)})
		}
		w.link(dup, body{"kind": "external", "url": "https://ci.example.org/runs/dup"})
		p := w.merge(w.lead, dup, of).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTooManyLinks)
		if !strings.Contains(p.Detail, fmt.Sprint(api.LinksLiveMax)) {
			t.Errorf("too_many_links: %q; want the limit, %d, named", p.Detail, api.LinksLiveMax)
		}
		if got := w.get(dup).Ticket.State; got == workflow.DuplicateState {
			t.Errorf("%s is %s after the refused merge", dup, got)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.merged' AND object_id = ?", w.ticketID(dup)); n != 0 {
			t.Errorf("%d ticket.merged events after the refused merge; want none", n)
		}
		w.Check(t)
	})
}

// TestRetargetOwers (R435): who owes a wait retargeted onto the ticket a
// duplicate went into is read from that ticket, as every ticket wait's
// is: its assignee, not the duplicate's.
func TestRetargetOwers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, other := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		for key, who := range map[string]string{of: "pat", dup: "impl-1"} {
			w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": w.get(key).Ticket.Version, "assignees": []string{who}}).
				WantStatus(t, http.StatusOK)
		}
		w.waitOn(other, dup)
		if open := w.waits(other, "open"); len(open) != 1 || open[0].OwedBy != "impl-1" {
			t.Fatalf("%s's wait on %s before the merge: %+v; want it owed by impl-1, %s's assignee", other, dup, open, dup)
		}
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		if open := w.waits(other, "open"); len(open) != 1 || open[0].Target != of || open[0].OwedBy != "pat" {
			t.Errorf("%s's wait after the merge: %+v; want it on %s, owed by pat, %s's assignee", other, open, of, of)
		}
		w.Check(t)
	})
}

// TestUnmergeWindow: the unmerge finds the links and children a merge
// added by the window between its ticket.merged and its move into
// duplicate. Event numbers count per workspace (the event table's key is
// workspace and seq), and a command appends to the stream it has locked
// (core/events.go, appendEvent), so the window holds that command's events
// alone in its own workspace. Another workspace's events share its
// numbers: its links and its re-parented tickets numbered inside the
// window are never touched, nor are another ticket's own links and
// children in the same workspace.
func TestUnmergeWindow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		in := func(ws string) string {
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key("create"), "title": apitest.NextTitle(t),
				"summary": body{"goal": "Order totals follow the decided rule."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		parent := func(key, to string) {
			w.link(key, body{"kind": "child-of", "target": to})
		}
		head := func(ws string) (n int64) {
			w.query("SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", []any{w.WS(ws)}, &n)
			return n
		}
		pbParent := in(apitest.PB)
		var pbKids []string
		for i := 0; i < 6; i++ {
			pbKids = append(pbKids, in(apitest.PB))
		}
		of, dup, third := in(apitest.PA), in(apitest.PA), in(apitest.PA)
		ofKid, dupKids := in(apitest.PA), []string{in(apitest.PA), in(apitest.PA)}
		parent(ofKid, of)
		for _, k := range dupKids {
			parent(k, dup)
		}
		for i := 0; i < 3; i++ {
			w.link(dup, body{"kind": "external", "url": fmt.Sprintf("https://ci.example.org/dup/%d", i)})
		}
		w.link(third, body{"kind": "relates-to", "target": dup})
		w.link(third, body{"kind": "external", "url": "https://ci.example.org/third"})
		for head(apitest.PA) <= head(apitest.PB)+2 {
			in(apitest.PA)
		}
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		var mergedSeq, leftSeq int64
		w.query("SELECT seq FROM event WHERE type = 'ticket.merged' AND object_id = ?", []any{w.ticketID(dup)}, &mergedSeq)
		w.query("SELECT state_entered_seq FROM ticket WHERE id = ?", []any{w.ticketID(dup)}, &leftSeq)
		for head(apitest.PB) < mergedSeq-5 {
			in(apitest.PB)
		}
		links := 0
		for head(apitest.PB) < mergedSeq {
			w.link(pbParent, body{"kind": "external", "url": fmt.Sprintf("https://ci.example.org/pb/%d", links)})
			links++
		}
		for i := 0; head(apitest.PB) < leftSeq-1 && i < len(pbKids); i++ {
			parent(pbKids[i], pbParent)
			w.link(pbParent, body{"kind": "external", "url": fmt.Sprintf("https://ci.example.org/pb/%d", links)})
			links++
		}
		pb := w.WS(apitest.PB)
		if n := w.count("SELECT COUNT(*) FROM link WHERE workspace_id = ? AND created_seq > ? AND created_seq < ?", pb, mergedSeq, leftSeq); n == 0 {
			t.Fatalf("no link of %s numbered inside the merge's window %d to %d: the test proves nothing", apitest.PB, mergedSeq, leftSeq)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE workspace_id = ? AND type = 'ticket.updated' AND seq > ? AND seq < ?", pb, mergedSeq, leftSeq); n == 0 {
			t.Fatalf("no ticket.updated of %s numbered inside the merge's window %d to %d: the test proves nothing", apitest.PB, mergedSeq, leftSeq)
		}
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		if n := w.count("SELECT COUNT(*) FROM link WHERE workspace_id = ? AND removed_at IS NULL", pb); n != links {
			t.Errorf("%s's live links after the unmerge in %s: %d; want all %d", apitest.PB, apitest.PA, n, links)
		}
		var pbParentID string
		w.query("SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", []any{pb, number(pbParent)}, &pbParentID)
		if n := w.count("SELECT COUNT(*) FROM ticket WHERE workspace_id = ? AND parent_id = ?", pb, pbParentID); n == 0 {
			t.Errorf("%s's re-parented tickets left %s after the unmerge in %s", apitest.PB, pbParent, apitest.PA)
		}
		if n := w.count("SELECT COUNT(*) FROM ticket WHERE parent_id = ?", w.ticketID(of)); n != 1 {
			t.Errorf("%s's children after the unmerge: %d; want its own child %s alone", of, n, ofKid)
		}
		if n := w.count("SELECT COUNT(*) FROM ticket WHERE parent_id = ?", w.ticketID(dup)); n != len(dupKids) {
			t.Errorf("%s's children after the unmerge: %d; want its %d back", dup, n, len(dupKids))
		}
		if n := w.count("SELECT COUNT(*) FROM link WHERE ticket_id = ? AND removed_at IS NULL", w.ticketID(third)); n != 2 {
			t.Errorf("%s's live links after the unmerge: %d; want its own two, the copy onto %s gone", third, n, of)
		}
		w.Check(t)
	})
}
