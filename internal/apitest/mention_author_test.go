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

// TestProposedMentionAuthor (R393): a mention an approved proposal adds to
// a step's detail (item.update) is the proposer's words: the mention is
// recorded with the proposer as its author, the FYI row names the
// proposer, the approver it names is told, and the proposer that names
// itself is not. No approved proposal writes a summary (a move's proposal
// carries none), so summary_mention's author, the same MentionAuthor, has
// no case here.
func TestProposedMentionAuthor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newAcceptWorld(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		prop := w.Agent("prop-1", "box-m", "coordinator", apitest.WithScopes("read", "write", "propose"))
		ctx := context.Background()
		fyiOf := func(c *apitest.Client, entryType string) []api.CheckRow {
			t.Helper()
			var n api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &n)
			var out []api.CheckRow
			for _, r := range n.Sections[0].Checks {
				if r.Source == api.CheckMention && r.EntryType == entryType {
					out = append(out, r)
				}
			}
			return out
		}
		authors := func(table string) map[string]int {
			t.Helper()
			rows, err := w.Store().W.QueryContext(ctx, "SELECT author_id FROM "+table)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			out := map[string]int{}
			for rows.Next() {
				var a string
				if err := rows.Scan(&a); err != nil {
					t.Fatal(err)
				}
				out[a]++
			}
			return out
		}
		propose := func(op string, params map[string]string, body docBody) string {
			t.Helper()
			var out api.ProposalCreateOut
			prop.Call("proposal.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("propose"), "operation": op,
				"params": params, "body": body, "reason": "The wording is settled."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Proposal.Key
		}
		plan := w.ActorID("prop-1")

		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, docBody{"idempotency_key": w.key("ticket"), "type": "task",
			"title": "Receipts by email"}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		key := made.Ticket.Key
		var added api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": key}, docBody{"text": "The receipt reads well", "detail": "Wording first."}).
			WantStatus(t, http.StatusCreated).JSON(t, &added)
		step := added.Item.ID

		// prop-1 proposes a step's detail that names pat, lead and itself;
		// lead approves it.
		body := docBody{"expected_version": 1, "fields": docBody{"detail": "@pat, the wording is yours.\n@lead approves it.\n@prop-1 sends it."}}
		pkey := propose("item.update", map[string]string{"key": key, "id": step}, body)
		body["proposal"] = pkey
		w.lead.Call("item.update", apitest.P{"key": key, "id": step}, body).WantSuccess(t)
		if rows := fyiOf(pat, "step"); len(rows) != 1 || rows[0].Actor != "prop-1" || rows[0].Object != step {
			t.Errorf("pat's FYI step mentions after lead approved prop-1's detail %+v; want one by prop-1", rows)
		}
		if rows := fyiOf(w.lead, "step"); len(rows) != 1 || rows[0].Actor != "prop-1" || rows[0].What != "@lead approves it." {
			t.Errorf("lead's FYI step mentions after approving prop-1's detail %+v; want prop-1's words naming lead", rows)
		}
		if fyi, _ := w.heard(prop); len(fyi) != 0 {
			t.Errorf("prop-1's FYI after its own detail was approved %+v; want none", fyi)
		}
		if got := authors("item_mention"); len(got) != 1 || got[plan] != 2 {
			t.Errorf("item_mention authors %v; want prop-1's 2 (pat, lead)", got)
		}
	})
}
