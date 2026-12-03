package apitest_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSummaryMentionTold (R376): a mention in a ticket's summary is
// recorded with the change that added it and tells the member, a person in
// FYI and an agent in its FYI and digest, naming who mentioned them and
// where; a handle the field already named tells no one again; the change's
// event is addressed to the mentioned. An agent hears an entry's mention
// too, and fyi.read clears both.
func TestSummaryMentionTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newAcceptWorld(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		agent := w.Agent("build-agent", "box-b", "implementer", apitest.WithScopes("read", "write"))
		fyiOf := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			var n api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &n)
			var out []api.CheckRow
			for _, r := range n.Sections[0].Checks {
				if r.Source == api.CheckMention {
					out = append(out, r)
				}
			}
			return out
		}

		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("ticket"), "type": "task",
			"title": "Receipts by email", "summary": docBody{"notes": "@pat, the receipt's wording is yours."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		key := made.Ticket.Key
		rows := fyiOf(pat)
		if len(rows) != 1 || rows[0].EntryType != "summary" || rows[0].Section != "notes" || rows[0].Actor != "lead" ||
			rows[0].Ticket != key || rows[0].What != "@pat, the receipt's wording is yours." {
			t.Fatalf("pat's FYI mentions after lead's new ticket %+v; want lead's description of %s", rows, key)
		}
		told := rows[0].ID

		// A change that keeps @pat and adds @build-agent tells build-agent
		// alone, addressed by the change's event.
		var upd api.SummaryUpdateOut
		w.lead.Call("summary.update", apitest.P{"key": key}, docBody{"expected_version": 1,
			"notes": "@pat, the receipt's wording is yours. @build-agent, send it."}).WantSuccess(t).JSON(t, &upd)
		if rows = fyiOf(pat); len(rows) != 1 || rows[0].ID != told {
			t.Errorf("pat's FYI mentions after a change that keeps @pat %+v; want the first alone, %s", rows, told)
		}
		fyi, digested := w.heard(agent)
		if len(fyi) != 1 || fyi[0].EntryType != "summary" || fyi[0].Section != "notes" || fyi[0].Actor != "lead" || fyi[0].Ticket != key ||
			fyi[0].Read != "summary.get" || fyi[0].Link != "/t/"+key {
			t.Fatalf("build-agent's FYI %+v; want lead's description of %s, with summary.get and its link", fyi, key)
		}
		if m := digested; m.Count != 1 || len(m.Rows) != 1 || m.Rows[0].Ticket != key || m.Rows[0].Section != "notes" || m.Rows[0].Read != "summary.get" {
			t.Errorf("build-agent's digest mentions %+v; want lead's description of %s", m, key)
		}
		var addressed int
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event_audience WHERE party = ?",
			"actor:"+w.ActorID("build-agent")).Scan(&addressed); err != nil || addressed != 1 {
			t.Errorf("%d events addressed to build-agent (%v), want 1: the change that mentions it", addressed, err)
		}

		// An entry that mentions build-agent reaches its FYI and digest.
		var note api.EntryAppendOut
		pat.Call("entry.append", apitest.P{"key": key}, docBody{"idempotency_key": w.key("note"), "type": "note",
			"body": "@build-agent, the wording is in the description."}).WantStatus(t, http.StatusCreated).JSON(t, &note)
		fyi, digested = w.heard(agent)
		var heardNote bool
		for _, r := range fyi {
			heardNote = heardNote || r.Object == note.Entry.ID && r.EntryType == "note" && r.Actor == "pat" && r.Read == "entry.get" &&
				r.Link == "/t/"+key+"#entry-"+note.Entry.ID
		}
		if len(fyi) != 2 || !heardNote || digested.Count != 2 || digested.Rows[0].Entry != note.Entry.ID {
			t.Fatalf("build-agent's FYI %+v and digest %+v after pat's note; want the note beside the description", fyi, digested)
		}

		// fyi.read clears both.
		var seen api.NeedsGetOut
		agent.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &seen)
		agent.Call("fyi.read", apitest.P{"ws": apitest.PA}, docBody{"seq": seen.Heads[apitest.PA]}).WantSuccess(t)
		if fyi, digested = w.heard(agent); len(fyi) != 0 || digested.Count != 0 {
			t.Errorf("after build-agent reads its FYI, its FYI %+v and digest %+v; want neither", fyi, digested)
		}
	})
}
