package digest_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDigestFlow (BAT-D50 B): an agent's digest always explains how
// tickets move, in one short paragraph built from the workspace's workflow
// and its claim_moves and release_moves_back, and its behind part lists
// the tickets it left behind: work with no claim, with the state it stands
// in. The test workflow's states have no labels, so their keys show.
func TestDigestFlow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		read := func(c *apitest.Client) api.Digest {
			t.Helper()
			var d api.Digest
			c.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			return d
		}
		d := read(impl)
		for _, want := range []string{"Claim a ticket before you work on it, and move it into in-progress", "never moves one on words alone",
			"When the work is done, move it into in-review.", "release the claim."} {
			if !strings.Contains(d.Flow, want) {
				t.Errorf("the flow paragraph with the moves off: %q; want it to hold %q", d.Flow, want)
			}
		}
		w.FlowMovesOn(t, apitest.PA)
		d = read(impl)
		for _, want := range []string{"claim.take moves it from backlog through ready into in-progress.", "the release moves it back to ready."} {
			if !strings.Contains(d.Flow, want) {
				t.Errorf("the flow paragraph with the moves on: %q; want it to hold %q", d.Flow, want)
			}
		}
		if n := len(d.Flow); n > 600 {
			t.Errorf("the flow paragraph is %d bytes; want a short one", n)
		}

		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:flow", "title": "Totals round per line",
			"summary": map[string]any{"goal": "Totals follow the decided rule."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		// Past the ticket's first hour, so the note is no triage.
		w.Clock.Advance(time.Hour + time.Minute)
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, map[string]any{"idempotency_key": "PA:flow:note", "type": "note",
			"body": "Reading the totals code: rounding happens per line."}).WantStatus(t, http.StatusCreated)
		d = read(impl)
		if len(d.Behind.Rows) != 1 || d.Behind.Rows[0].Ticket != tk.Ticket.Key || d.Behind.Rows[0].Why != api.BehindUnheld ||
			d.Behind.Rows[0].State != "backlog" {
			t.Errorf("the behind part: %+v; want %s, working_unheld, in backlog", d.Behind.Rows, tk.Ticket.Key)
		}
	})
}
