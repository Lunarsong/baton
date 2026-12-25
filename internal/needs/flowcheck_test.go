package needs_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFlowChecks (BAT-D50 B): an agent's note on a ticket it has not
// claimed, in backlog, is kept with working_unheld, which tells it to claim
// the ticket if it is working on it, as its edit of such a ticket's summary
// is; a note that mentions someone passes quietly. The flag is the agent's own (its Check), never its person's.
// An agent's note saying the work is done on a ticket in progress is kept
// with done_unmoved and moves nothing; bare "live" is no done word. Its
// person gets no Check row while behind_check_after_h.said_done is unset,
// and the agent is not told they will; set, one row once its hours have
// passed, not before. flow_checks off warns of neither.
func TestFlowChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var doneDetail string
		codes := func(key, text string) []string {
			t.Helper()
			var out struct {
				Warnings []problem.Violation `json:"warnings"`
			}
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": text}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			var cs []string
			for _, v := range out.Warnings {
				if v.Code == api.BehindUnheld || v.Code == api.BehindDone {
					cs = append(cs, v.Code)
					if v.Code == api.BehindDone {
						doneDetail = v.Detail
					}
					if v.Code == api.BehindUnheld && !strings.Contains(v.Detail, "If you are working on it, claim it") {
						t.Errorf("working_unheld's words: %s", v.Detail)
					}
				}
			}
			return cs
		}
		checks := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			return section(t, needs(t, c, nil), api.SectionCheck).Checks
		}

		unheld := w.ticket(apitest.PA, "Totals round per line")
		// Past the ticket's first hour, so the note is no triage.
		w.Clock.Advance(time.Hour + time.Minute)
		if got := codes(unheld, "Reading the totals code: rounding happens per line."); len(got) != 1 || got[0] != api.BehindUnheld {
			t.Fatalf("an agent's note on a backlog ticket it has not claimed: %v, want working_unheld", got)
		}
		if got := codes(unheld, "@"+apitest.LeadHandle+" rounding is per line, as you asked."); len(got) != 0 {
			t.Fatalf("a note that mentions someone: %v, want none", got)
		}
		mine := checks(w.impl)
		if len(mine) != 1 || mine[0].Code != api.BehindUnheld {
			t.Fatalf("the agent's own Check: %+v, want its working_unheld row", mine)
		}
		// In words, with what to do, never by the reason's code.
		if m := mine[0]; !strings.HasPrefix(m.What, "impl-1 worked on this without claiming it; it's still in ") || m.Move != "claim it if you are working on it" {
			t.Errorf("the agent's own working_unheld row says %q and %q", m.What, m.Move)
		}
		edited := w.ticket(apitest.PA, "Refund rows")
		w.Clock.Advance(time.Hour + time.Minute)
		w.impl.Call("summary.update", apitest.P{"key": edited}, body{"expected_version": 1, "status": "Rounding traced to the refund rows."}).WantSuccess(t)
		if mine = checks(w.impl); len(mine) != 2 || mine[1].Ticket != edited || mine[1].Code != api.BehindUnheld {
			t.Fatalf("after its summary edit on a backlog ticket it has not claimed, the agent's Check: %+v, want a second working_unheld row", mine)
		}

		done := w.ticket(apitest.PA, "Refunds total negative")
		w.lead.Call("ticket.transition", apitest.P{"key": done}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.impl.Call("claim.take", apitest.P{"key": done}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		if got := codes(done, "Fixed in 9c41e7a and installed on the server."); len(got) != 1 || got[0] != api.BehindDone {
			t.Fatalf("an agent's done note on a ticket in progress: %v, want done_unmoved", got)
		}
		mine = checks(w.impl)
		if i := slices.IndexFunc(mine, func(r api.CheckRow) bool { return r.Ticket == done }); i < 0 ||
			!strings.HasPrefix(mine[i].What, "impl-1 said it's done, but it's still in ") || mine[i].Move != "move it to in-review, or say what is left" {
			t.Errorf("the agent's Check after its done note: %+v; want done_unmoved in words", mine)
		}
		if strings.Contains(doneDetail, "asked about it") {
			t.Fatalf("said_done unset, the agent is told its person is asked: %s", doneDetail)
		}
		live := w.ticket(apitest.PA, "Exports page")
		w.lead.Call("ticket.transition", apitest.P{"key": live}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.impl.Call("claim.take", apitest.P{"key": live}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		if got := codes(live, "Watching the live export logs while I trace the header."); len(got) != 0 {
			t.Fatalf(`a note with bare "live": %v, want none`, got)
		}
		var tk api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": done}, nil).WantSuccess(t).JSON(t, &tk)
		if tk.Ticket.State != "in-progress" {
			t.Fatalf("a done note moved the ticket to %s", tk.Ticket.State)
		}
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["flow_checks"] = "off" })
		off := w.ticket(apitest.PA, "Exports drop the header")
		if got := codes(off, "Merged and deployed."); len(got) != 0 {
			t.Fatalf("flow_checks off: %v, want none", got)
		}
		w.Clock.Advance(4*time.Hour - time.Minute)
		if got := checks(w.lead); len(got) != 0 {
			t.Fatalf("the person's Check before 4 h: %+v, want none", got)
		}
		w.Clock.Advance(2 * time.Minute)
		if got := checks(w.lead); len(got) != 0 {
			t.Fatalf("said_done unset, the person's Check after 4 h: %+v, want none", got)
		}
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["behind_check_after_h"] = map[string]any{"said_done": 5} })
		if got := checks(w.lead); len(got) != 0 {
			t.Fatalf("said_done 5, the person's Check before 5 h: %+v, want none", got)
		}
		w.Clock.Advance(time.Hour)
		got := checks(w.lead)
		if len(got) != 1 || got[0].Code != api.BehindDone || !strings.Contains(got[0].What, "said it's done") {
			t.Fatalf("said_done 5, the person's Check after 5 h: %+v, want one done_unmoved row", got)
		}
		w.Clock.Advance(21 * time.Hour)
		for _, r := range checks(w.lead) {
			if r.Code == api.BehindUnheld {
				t.Fatalf("working_unheld made its person a row: %+v", r)
			}
		}

	})
}
