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

// TestStepMentionReach (R390): a member of another workspace only is told
// nothing by a step's detail, its handle warned as naming no member; an
// agent's step tells a person; a settle that moves a step keeps its detail
// and tells no one; a person's fyi marker clears a step's rows; a change
// that keeps a handle naming no member warns again, in a step's detail and
// a summary alike, as an entry's would; a redacted detail's row quotes the
// redaction; the world's checks and the audit pass.
func TestStepMentionReach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := newAcceptWorld(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		quinn := w.Human("quinn", apitest.Member, apitest.PB)
		agent := w.Agent("build-agent", "box-b", "implementer", apitest.WithScopes("read", "write"))
		steps := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			var n api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &n)
			var out []api.CheckRow
			for _, s := range n.Sections {
				for _, r := range s.Checks {
					if r.Source == api.CheckMention && r.EntryType == "step" {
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
		recorded := func(handle string) int {
			return count("SELECT COUNT(*) FROM item_mention WHERE actor_id = ?", w.ActorID(handle))
		}
		addressed := func(handle string) int {
			return count("SELECT COUNT(*) FROM event_audience WHERE party = ?", "actor:"+w.ActorID(handle))
		}
		warned := func(ws []problem.Violation, field, handle string) bool {
			for _, v := range ws {
				if v.Code == "unknown_mention" && v.Field == field && strings.HasPrefix(v.Detail, "@"+handle+" names no member of PA") {
					return true
				}
			}
			return false
		}
		ticket := func(title string) string {
			var made api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("ticket"), "type": "task",
				"title": title}).WantStatus(t, http.StatusCreated).JSON(t, &made)
			return made.Ticket.Key
		}
		key, other := ticket("Receipts by email"), ticket("Receipt copy")

		// quinn, outside PA: no row, no event addressed, a warning.
		var added api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": key}, docBody{"text": "The receipt reads well",
			"detail": "@quinn reviews the wording."}).WantStatus(t, http.StatusCreated).JSON(t, &added)
		step := added.Item.ID
		if !warned(added.Warnings, "detail", "quinn") || len(steps(quinn)) != 0 || recorded("quinn") != 0 || addressed("quinn") != 0 {
			t.Errorf("quinn, outside PA: warnings %+v, FYI %+v, %d item_mention rows, %d events addressed; want a warning and nothing else",
				added.Warnings, steps(quinn), recorded("quinn"), addressed("quinn"))
		}

		// A change that keeps @quinn and adds @pat tells pat and warns of
		// @quinn again, as an entry naming it would.
		var upd api.ItemUpdateOut
		w.lead.Call("item.update", apitest.P{"key": key, "id": step}, docBody{"expected_version": 1, "fields": docBody{
			"detail": "@quinn reviews the wording.\n\n@pat signs it off."}}).WantSuccess(t).JSON(t, &upd)
		if !warned(upd.Warnings, "fields.detail", "quinn") {
			t.Errorf("item.update's warnings %+v; want unknown_mention on fields.detail naming @quinn, still in the detail", upd.Warnings)
		}
		if rows := steps(pat); len(rows) != 1 || rows[0].Actor != "lead" || recorded("quinn") != 0 {
			t.Fatalf("pat's step rows after lead's change %+v (quinn's rows %d); want lead's", rows, recorded("quinn"))
		}

		// An agent's step tells a person.
		agent.Call("claim.take", apitest.P{"key": key}, docBody{}).WantSuccess(t)
		var byAgent api.ItemAddOut
		agent.Call("item.add", apitest.P{"key": key}, docBody{"idempotency_key": w.key("step"), "text": "The copy is ready",
			"detail": "@pat, the copy is ready."}).WantStatus(t, http.StatusCreated).JSON(t, &byAgent)
		agent.Call("claim.release", apitest.P{"key": key}, docBody{}).WantSuccess(t)
		rows, mine := steps(pat), 0
		for _, r := range rows {
			if r.Actor == "build-agent" && r.Object == byAgent.Item.ID {
				mine++
			}
		}
		if len(rows) != 2 || mine != 1 {
			t.Fatalf("pat's step rows after build-agent's step %+v; want build-agent's beside lead's", rows)
		}

		// A settle that moves the step keeps its detail and tells no one.
		was, heard := recorded("pat"), addressed("pat")
		w.lead.Call("item.settle", apitest.P{"key": key}, docBody{"idempotency_key": w.key("settle"), "items": []any{
			docBody{"id": byAgent.Item.ID, "to": "moved", "reason": "Belongs with the copy work", "ticket": other}}}).WantSuccess(t)
		if got := steps(pat); len(got) != 2 || recorded("pat") != was || addressed("pat") != heard {
			t.Errorf("after the move, pat's step rows %+v, %d item_mention rows (was %d), %d events addressed (was %d); want them unchanged",
				got, recorded("pat"), was, addressed("pat"), heard)
		}

		// pat's fyi marker clears them.
		var seen api.NeedsGetOut
		pat.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &seen)
		pat.Call("read_marker.set", nil, docBody{"scope": "fyi", "workspace": apitest.PA, "seq": seen.Heads[apitest.PA]}).WantStatus(t, http.StatusOK)
		if rows := steps(pat); len(rows) != 0 {
			t.Errorf("pat's step rows after the fyi marker %+v; want none", rows)
		}

		// A summary that keeps a handle naming no member warns again.
		version := int64(1)
		for _, notes := range []string{"@ghost will check the wording.", "@ghost will check the wording twice."} {
			var sum api.SummaryUpdateOut
			w.lead.Call("summary.update", apitest.P{"key": key}, docBody{"expected_version": version, "notes": notes}).WantSuccess(t).JSON(t, &sum)
			if version = sum.Summary.Version; !warned(sum.Warnings, "notes", "ghost") {
				t.Errorf("summary.update of notes %q: warnings %+v; want unknown_mention naming @ghost", notes, sum.Warnings)
			}
		}

		// A redacted detail's row quotes the redaction.
		w.lead.Call("item.update", apitest.P{"key": key, "id": step}, docBody{"expected_version": 2, "fields": docBody{
			"detail": "@quinn reviews the wording.\n\n@pat signs it off.\n\n@build-agent, Zebrasecret is the client."}}).WantSuccess(t)
		target := []any{docBody{"object": "item", "id": step, "field": "detail"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, docBody{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, docBody{"targets": target, "reason": "names a client",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": w.key("redact")}).WantStatus(t, http.StatusCreated)
		if rows := steps(agent); len(rows) != 1 || rows[0].Object != step || strings.Contains(rows[0].What, "Zebrasecret") {
			t.Errorf("build-agent's step rows after the detail's redaction %+v; want one, quoting the redaction", rows)
		}
		w.Check(t)
		w.Audit(t)
	})
}
