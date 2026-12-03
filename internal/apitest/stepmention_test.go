package apitest_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestStepMentionTold (R390): a mention a step's detail adds is recorded
// with the change and tells the member, a person in FYI and an agent in
// its FYI and digest, naming who mentioned them and the step; a handle the
// detail already named tells no one again; the change's event is addressed
// to the mentioned; fyi.read clears it. A handle naming no member warns
// with unknown_mention, in a step's detail and a summary alike, whether
// summary.update, a create or a move writes it, and the write is kept.
func TestStepMentionTold(t *testing.T) {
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
		unknown := func(ws []problem.Violation, field, handle string) bool {
			for _, v := range ws {
				if v.Code == "unknown_mention" && v.Field == field && strings.HasPrefix(v.Detail, "@"+handle+" names no member of PA") {
					return true
				}
			}
			return false
		}

		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("ticket"), "type": "task",
			"title": "Receipts by email"}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		key := made.Ticket.Key

		// A new step's detail tells the member it mentions; a handle naming
		// no one warns, and the step is kept.
		var added api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": key}, docBody{"text": "The receipt reads well",
			"detail": "Wording first.\n\n@pat, the wording is yours. @nobody-here"}).WantStatus(t, http.StatusCreated).JSON(t, &added)
		if !unknown(added.Warnings, "detail", "nobody-here") {
			t.Errorf("item.add's warnings %+v; want unknown_mention on detail naming @nobody-here", added.Warnings)
		}
		step := added.Item.ID
		rows := fyiOf(pat)
		if len(rows) != 1 || rows[0].EntryType != "step" || rows[0].Object != step || rows[0].Read != "item.get" || rows[0].Actor != "lead" ||
			rows[0].Ticket != key || rows[0].What != "@pat, the wording is yours. @nobody-here" || rows[0].Step != "The receipt reads well" {
			t.Fatalf("pat's FYI mentions after lead's step %+v; want lead's step %s of %s", rows, step, key)
		}
		told := rows[0].ID

		// A change that keeps @pat and adds @build-agent tells build-agent
		// alone, addressed by the change's event; a handle naming no one
		// warns under fields.detail.
		var upd api.ItemUpdateOut
		w.lead.Call("item.update", apitest.P{"key": key, "id": step}, docBody{"expected_version": 1, "fields": docBody{
			"detail": "Wording first.\n\n@pat, the wording is yours.\n@build-agent, send it. @ghost"}}).WantSuccess(t).JSON(t, &upd)
		if !unknown(upd.Warnings, "fields.detail", "ghost") {
			t.Errorf("item.update's warnings %+v; want unknown_mention on fields.detail naming @ghost", upd.Warnings)
		}
		if rows = fyiOf(pat); len(rows) != 1 || rows[0].ID != told {
			t.Errorf("pat's FYI mentions after a change that keeps @pat %+v; want the first alone, %s", rows, told)
		}
		fyi, digested := w.heard(agent)
		if len(fyi) != 1 || fyi[0].EntryType != "step" || fyi[0].Object != step || fyi[0].Actor != "lead" || fyi[0].Ticket != key ||
			fyi[0].Read != "item.get" || fyi[0].Link != "/t/"+key+"#step-"+step || fyi[0].What != "@build-agent, send it. @ghost" ||
			fyi[0].Step != "The receipt reads well" {
			t.Fatalf("build-agent's FYI %+v; want lead's step %s of %s, with item.get and its link", fyi, step, key)
		}
		if m := digested; m.Count != 1 || len(m.Rows) != 1 || m.Rows[0].Ticket != key || m.Rows[0].Item != step || m.Rows[0].Read != "item.get" ||
			m.Rows[0].Text != "lead in “The receipt reads well”: @build-agent, send it. @ghost" {
			t.Errorf("build-agent's digest mentions %+v; want lead's step %s of %s", m, step, key)
		}
		var addressed int
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event_audience WHERE party = ?",
			"actor:"+w.ActorID("build-agent")).Scan(&addressed); err != nil || addressed != 1 {
			t.Errorf("%d events addressed to build-agent (%v), want 1: the change that mentions it", addressed, err)
		}

		// A summary's handle naming no one warns too, and the change is kept.
		var sum api.SummaryUpdateOut
		w.lead.Call("summary.update", apitest.P{"key": key}, docBody{"expected_version": 1,
			"notes": "@ghost will check the wording."}).WantSuccess(t).JSON(t, &sum)
		if !unknown(sum.Warnings, "notes", "ghost") || sum.Summary.Version != 2 {
			t.Errorf("summary.update's warnings %+v at version %d; want unknown_mention on notes naming @ghost, at 2", sum.Warnings, sum.Summary.Version)
		}

		// So does a summary a create or a move writes (BAT-168), under the
		// field as the body names it; a member's handle warns of nothing.
		var second api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("second"), "type": "task",
			"title": "Receipts by text", "summary": docBody{"goal": "Receipts by text for @pat.", "notes": "@ghost drafts the wording."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &second)
		if len(second.Warnings) != 1 || !unknown(second.Warnings, "summary.notes", "ghost") {
			t.Errorf("ticket.create's warnings %+v; want unknown_mention on summary.notes naming @ghost alone", second.Warnings)
		}
		var moved api.TicketTransitionOut
		w.lead.Call("ticket.transition", apitest.P{"key": second.Ticket.Key}, docBody{"expected_version": 1, "to": "ready",
			"summary": docBody{"expected_version": 1, "goal": "Receipts by text, which @nobody-here checks."}}).WantSuccess(t).JSON(t, &moved)
		if len(moved.Warnings) != 1 || !unknown(moved.Warnings, "summary.goal", "nobody-here") || moved.Summary == nil || moved.Summary.Version != 2 {
			t.Errorf("ticket.transition's warnings %+v, summary %+v; want unknown_mention on summary.goal naming @nobody-here alone, at 2",
				moved.Warnings, moved.Summary)
		}

		// So does a hand-off (R399): its body and its summary edit, and the
		// summary edit its move carries, each named as the body names it.
		var handed api.HandoffWriteOut
		w.lead.Call("handoff.write", apitest.P{"key": second.Ticket.Key}, docBody{"idempotency_key": w.key("handoff"),
			"stopped_at": "The wording is drafted.", "body": "@ghost has the draft.",
			"summary": docBody{"expected_version": 2, "notes": "@nobody-here reviews it."}}).WantStatus(t, http.StatusCreated).JSON(t, &handed)
		if len(handed.Warnings) != 2 || !unknown(handed.Warnings, "body", "ghost") || !unknown(handed.Warnings, "summary.notes", "nobody-here") {
			t.Errorf("handoff.write's warnings %+v; want unknown_mention on body naming @ghost and on summary.notes naming @nobody-here", handed.Warnings)
		}
		var handedOn api.HandoffWriteOut
		w.lead.Call("handoff.write", apitest.P{"key": second.Ticket.Key}, docBody{"idempotency_key": w.key("handoff-move"),
			"stopped_at": "Out of scope.", "summary": docBody{"expected_version": handed.Summary.Version, "goal": "Receipts by text, which @stranger signs off."},
			"transition": docBody{"expected_version": handed.Ticket.Version, "to": "wont-fix", "fields": docBody{"wont_fix_reason": "Text receipts wait."}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &handedOn)
		if len(handedOn.Warnings) != 1 || !unknown(handedOn.Warnings, "summary.goal", "stranger") {
			t.Errorf("handoff.write's warnings with a move %+v; want unknown_mention on summary.goal naming @stranger alone", handedOn.Warnings)
		}

		// fyi.read clears it.
		var seen api.NeedsGetOut
		agent.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &seen)
		agent.Call("fyi.read", apitest.P{"ws": apitest.PA}, docBody{"seq": seen.Heads[apitest.PA]}).WantSuccess(t)
		if fyi, digested = w.heard(agent); len(fyi) != 0 || digested.Count != 0 {
			t.Errorf("after build-agent reads its FYI, its FYI %+v and digest %+v; want neither", fyi, digested)
		}
	})
}
