package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSaidDoneDismiss (BAT-251): with behind_check_after_h.said_done set,
// Not done on a said-done Check row takes
// the row from its person and changes nothing on the ticket: its version,
// its state and the workspace's events stay as they were, and the agent's
// own Check keeps its row. Dismissing it again counts 0; a person who is
// not responsible for the agent, though responsible for an agent of their
// own, gets 404, as does an id that is no said-done note. A later note
// saying the work is done makes a row again.
func TestSaidDoneDismiss(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("build-1", "box-b", "implementer", apitest.RunBy("pat"))
		notes := 0
		said := func(key, text string) {
			t.Helper()
			notes++
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(fmt.Sprintf("%s:note-%d", key, notes)), "type": "note", "body": text}).
				WantStatus(t, http.StatusCreated)
		}
		saidDone := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			var out []api.CheckRow
			for _, r := range section(t, needs(t, c, nil), api.SectionCheck).Checks {
				if r.Source == api.CheckBehind && r.Code == api.BehindDone {
					out = append(out, r)
				}
			}
			return out
		}
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["behind_check_after_h"] = map[string]any{"said_done": 4} })
		key := w.ticket(apitest.PA, "Refunds total negative")
		w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		said(key, "Fixed in 9c41e7a and installed on the server.")
		w.Clock.Advance(4*time.Hour + time.Minute)
		rows := saidDone(w.lead)
		if len(rows) != 1 || rows[0].Ticket != key {
			t.Fatalf("the lead's said-done rows: %+v, want one on %s", rows, key)
		}
		ticketNow := func() [3]any {
			var tk api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &tk)
			var events int64
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event").Scan(&events); err != nil {
				t.Fatal(err)
			}
			return [3]any{tk.Ticket.Version, tk.Ticket.State, events}
		}
		before := ticketNow()
		w.pat.Call("said_done.dismiss", nil, body{"id": rows[0].ID}).WantStatus(t, http.StatusNotFound)
		var d api.SaidDoneDismissOut
		w.lead.Call("said_done.dismiss", nil, body{"id": rows[0].ID}).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Dismissed != 1 {
			t.Errorf("dismissed %d, want 1", d.Dismissed)
		}
		if after := ticketNow(); after != before {
			t.Fatalf("Not done changed the ticket: version, state and events %v, then %v", before, after)
		}
		if got := saidDone(w.lead); len(got) != 0 {
			t.Fatalf("after Not done, the lead's said-done rows: %+v, want none", got)
		}
		w.lead.Call("said_done.dismiss", nil, body{"id": rows[0].ID}).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Dismissed != 0 {
			t.Errorf("Not done again: dismissed %d, want 0", d.Dismissed)
		}
		w.lead.Call("said_done.dismiss", nil, body{"id": "e1.1"}).WantStatus(t, http.StatusNotFound)
		said(key, "Merged and deployed to the server.")
		w.Clock.Advance(4*time.Hour + time.Minute)
		if got := saidDone(w.lead); len(got) != 1 || got[0].ID == rows[0].ID {
			t.Fatalf("a later said-done note: %+v, want a new row", got)
		}
		w.Check(t)
	})
}

// TestSaidDoneDismissOtherWorkspace (BAT-251): Not done reaches only the
// workspaces its person is a member of. quin, responsible for ext-1 and,
// after leaving PB, a member of PA alone, dismisses ext-1's said-done row
// in PA, and gets 404 for ext-1's said-done note in PB, built the same way.
func TestSaidDoneDismissOtherWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// connection.add takes as responsible only a member of every
		// workspace the agent is on, so quin leaves PB after ext-1 is added.
		quin := w.Human("quin", apitest.Member, apitest.PA, apitest.PB)
		ext := w.Agent("ext-1", "box-e", "implementer", apitest.RunBy("quin"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
		var ml api.MemberListOut
		w.lead.Call("member.list", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		for _, m := range ml.Members {
			if m.Handle == "quin" {
				w.lead.Call("member.remove", apitest.P{"ws": apitest.PB, "handle": "quin"}, body{"expected_version": m.Version}).WantStatus(t, http.StatusOK)
			}
		}
		ids := map[string]string{}
		for _, ws := range []string{apitest.PA, apitest.PB} {
			w.EditConfig(t, ws, func(cfg map[string]any) { cfg["behind_check_after_h"] = map[string]any{"said_done": 4} })
			key := w.ticket(ws, "Refunds total negative")
			w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
			ext.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
			var out api.EntryAppendOut
			ext.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(ws + ":note"), "type": "note", "body": "Fixed in 9c41e7a and installed on the server."}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			ids[ws] = fmt.Sprintf("e%d.%d", w.WS(ws), out.EventSeq)
		}
		w.Clock.Advance(4*time.Hour + time.Minute)
		var rows []string
		for _, r := range section(t, needs(t, quin, nil), api.SectionCheck).Checks {
			if r.Source == api.CheckBehind && r.Code == api.BehindDone {
				rows = append(rows, r.ID)
			}
		}
		if len(rows) != 1 || rows[0] != ids[apitest.PA] {
			t.Fatalf("quin's said-done rows: %v, want PA's %s alone", rows, ids[apitest.PA])
		}
		quin.Call("said_done.dismiss", nil, body{"id": ids[apitest.PB]}).WantStatus(t, http.StatusNotFound)
		var d api.SaidDoneDismissOut
		quin.Call("said_done.dismiss", nil, body{"id": ids[apitest.PA]}).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Dismissed != 1 {
			t.Errorf("dismissed %d in PA, want 1", d.Dismissed)
		}
		w.Check(t)
	})
}
