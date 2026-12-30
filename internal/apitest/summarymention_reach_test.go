package apitest_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSummaryMentionReach (R376): a move's summary tells the member it
// mentions, and an agent's change tells a person; a handle taken out and
// put back tells again; a person outside the workspace and a handle naming
// no one are told nothing, their wait not woken; the person's fyi marker
// clears a summary's row; a redacted description's row quotes the
// redaction, and the world's checks and the audit pass.
func TestSummaryMentionReach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := newAcceptWorld(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		quinn := w.Human("quinn", apitest.Member, apitest.PB)
		agent := w.Agent("build-agent", "box-b", "implementer", apitest.WithScopes("read", "write"))
		mentions := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			var n api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &n)
			var out []api.CheckRow
			for _, s := range n.Sections {
				for _, r := range s.Checks {
					if r.Source == api.CheckMention {
						out = append(out, r)
					}
				}
			}
			return out
		}
		count := func(q, actor string) int {
			t.Helper()
			var n int
			if err := w.Store().W.QueryRowContext(ctx, q, actor).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}

		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("ticket"), "type": "task",
			"title": "Receipts by email"}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		key := made.Ticket.Key
		version := int64(1)
		update := func(c *apitest.Client, set docBody) {
			t.Helper()
			set["expected_version"] = version
			var out api.SummaryUpdateOut
			c.Call("summary.update", apitest.P{"key": key}, set).WantSuccess(t).JSON(t, &out)
			version = out.Summary.Version
		}

		// A move's summary tells.
		var moved api.TicketTransitionOut
		w.lead.Call("ticket.transition", apitest.P{"key": key}, docBody{"expected_version": made.Ticket.Version, "to": "ready",
			"summary": docBody{"expected_version": version, "goal": "@pat signs off the wording."}}).WantSuccess(t).JSON(t, &moved)
		if moved.Summary == nil {
			t.Fatalf("the move %+v edited no summary", moved)
		}
		version = moved.Summary.Version
		if rows := mentions(pat); len(rows) != 1 || rows[0].Section != "goal" || rows[0].Actor != "lead" || rows[0].Ticket != key {
			t.Fatalf("pat's FYI mentions after lead's move %+v; want lead's goal of %s", rows, key)
		}

		// A person outside the workspace, and a handle naming no one: no
		// row, no event addressed.
		update(w.lead, docBody{"notes": "@quinn and @nobody, see the wording."})
		if rows, got, heard := mentions(quinn), count("SELECT COUNT(*) FROM summary_mention WHERE actor_id = ?", w.ActorID("quinn")),
			count("SELECT COUNT(*) FROM event_audience WHERE party = ?", "actor:"+w.ActorID("quinn")); len(rows) != 0 || got != 0 || heard != 0 {
			t.Errorf("quinn, outside PA: FYI %+v, %d summary_mention rows, %d events addressed; want none", rows, got, heard)
		}

		// Taken out, then put back: the text before the change did not
		// name pat, so pat is told again.
		update(w.lead, docBody{"goal": "The wording is signed off."})
		update(w.lead, docBody{"goal": "@pat signs off the wording."})
		if rows := mentions(pat); len(rows) != 2 {
			t.Errorf("pat's FYI mentions after @pat put back %+v; want 2", rows)
		}

		// An agent's change tells a person.
		agent.Call("claim.take", apitest.P{"key": key}, docBody{}).WantSuccess(t)
		update(agent, docBody{"status": "@pat, the copy is ready."})
		byAgent := 0
		rows := mentions(pat)
		for _, r := range rows {
			if r.Actor == "build-agent" && r.Section == "status" {
				byAgent++
			}
		}
		if len(rows) != 3 || byAgent != 1 {
			t.Errorf("pat's FYI mentions after build-agent's status %+v; want build-agent's beside lead's two", rows)
		}

		// pat's fyi marker clears them.
		var seen api.NeedsGetOut
		pat.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &seen)
		pat.Call("read_marker.set", nil, docBody{"scope": "fyi", "workspace": apitest.PA, "seq": seen.Heads[apitest.PA]}).WantStatus(t, http.StatusOK)
		if rows := mentions(pat); len(rows) != 0 {
			t.Errorf("pat's FYI mentions after the fyi marker %+v; want none", rows)
		}

		// A redacted description's row quotes the redaction.
		agent.Call("claim.release", apitest.P{"key": key}, docBody{}).WantSuccess(t)
		update(w.lead, docBody{"notes": "@pat, Zebrasecret is the client."})
		target := []any{docBody{"object": "summary", "id": key, "field": "notes"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, docBody{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, docBody{"targets": target, "reason": "names a client",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": w.key("redact")}).WantStatus(t, http.StatusCreated)
		if rows := mentions(pat); len(rows) != 1 || strings.Contains(rows[0].What, "Zebrasecret") || rows[0].Section != "notes" {
			t.Errorf("pat's FYI mentions after the description's redaction %+v; want one, quoting the redaction", rows)
		}
		// The redacted summary is changed again (BAT-146's replays), by a
		// writer who says that they saw the redaction (BAT-318).
		update(w.lead, docBody{"notes": "@pat, the client is named in the contract.", "over_redacted": true})
		if rows := mentions(pat); len(rows) != 2 || strings.Contains(rows[0].What+rows[1].What, "Zebrasecret") {
			t.Errorf("pat's FYI mentions after the redacted description changed %+v; want two, neither quoting the secret", rows)
		}
		// A row quotes the line that mentions the member, past the field's
		// first 120 characters, not the field's start (29e review).
		update(w.lead, docBody{"next_step": strings.Repeat("Draft the receipt's wording. ", 6) + "\n\nThen @pat checks it."})
		quoted := false
		for _, r := range mentions(pat) {
			quoted = quoted || (r.Section == "next_step" && r.What == "Then @pat checks it.")
		}
		if !quoted {
			t.Errorf("pat's FYI mentions after a long next step %+v; want its row quoting the line with @pat", mentions(pat))
		}
		w.Check(t)
		w.Audit(t)
	})
}
