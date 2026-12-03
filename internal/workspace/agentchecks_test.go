package workspace_test

import (
	"context"
	"fmt"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAgentCheckCounts reads agent_check.counts (R297, R306) at its limits:
// the 7-day window's first millisecond counted and the one before it not;
// an agent's three counts exact while its places stop at the 10 newest of
// each code, newest first, each with its link, so a count whose writes are
// older than 10 of another code's still has one; and, with nine agents of
// eleven warnings each, the reply within 8 KB (the page_bytes guard) with
// every agent and its counts, by keeping fewer places of each code, the
// newest, the same number for every agent (R310).
func TestAgentCheckCounts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ctx := context.Background()
		var ack struct {
			Ticket struct {
				Key string `json:"key"`
			} `json:"ticket"`
		}
		w.Agent("impl-1", "box-a", "implementer").Call("ticket.create", apitest.P{"ws": apitest.PA},
			body{"idempotency_key": "counts:1", "title": "Round the voucher total to the cent"}).WantSuccess(t).JSON(t, &ack)
		var ticketID string
		if err := w.Store().R.QueryRowContext(ctx, `SELECT id FROM ticket WHERE workspace_id = ? ORDER BY number DESC LIMIT 1`, w.WS(apitest.PA)).Scan(&ticketID); err != nil {
			t.Fatal(err)
		}
		now := w.Clock.NowMs()
		since := now - 7*24*60*60*1000
		insert := func(handle, code, object, id, ticket string, at int64) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, `INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, w.WS(apitest.PA), w.ActorID(handle), code, object, id, ticket, at); err != nil {
				t.Fatal(err)
			}
		}
		const agents = 9
		for i := 1; i <= agents; i++ {
			h := fmt.Sprintf("impl-%d", i)
			if i > 1 {
				w.Agent(h, "box-a", "implementer")
			}
			for j := 1; j <= 11; j++ {
				insert(h, "ask_as_question", "entry", fmt.Sprintf("en_01JA6Z3E4M7Q8R2S5T6V7W%02d%02d", i, j), ticketID, now-int64(j*1000))
			}
		}
		insert("impl-1", "ask_as_question", "summary", ticketID, ticketID, since)
		insert("impl-1", "ask_as_question", "entry", "en_01JA6Z3E4M7Q8R2S5T6V7WOLD0", ticketID, since-1)
		// The decision place is a real decision, so its key is read through
		// the join (PA-D<n>).
		var raised struct {
			Decision struct {
				Key string `json:"key"`
			} `json:"decision"`
		}
		w.Agent("impl-1", "box-a", "implementer").Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "counts:decision", "kind": "technical",
			"addressee": "lead", "question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}}).WantSuccess(t).JSON(t, &raised)
		var decisionID string
		if err := w.Store().R.QueryRowContext(ctx, `SELECT id FROM decision WHERE workspace_id = ? ORDER BY number DESC LIMIT 1`, w.WS(apitest.PA)).Scan(&decisionID); err != nil {
			t.Fatal(err)
		}
		// The decision is older than impl-1's 11 newest asks, and an answer
		// sent as a note the newest: each code keeps its own 10 places.
		insert("impl-1", "pictures_not_in_decision", "decision", decisionID, "", now-60000)
		insert("impl-1", "answer_as_note", "entry", "en_01JA6Z3E4M7Q8R2S5T6V7WANS0", ticketID, now)

		var out api.AgentCheckCountsOut
		lead.Call("agent_check.counts", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &out)
		if out.Since != since {
			t.Fatalf("since is %d; want %d, 7 days before the read", out.Since, since)
		}
		if n := core.EncodedLen(&out); n > core.PageBudget {
			t.Fatalf("the reply is %d bytes; want at most %d", n, core.PageBudget)
		}
		if out.Cut != 0 || len(out.Agents) != agents {
			t.Fatalf("%d agents listed and %d cut; want all %d listed, none cut", len(out.Agents), out.Cut, agents)
		}
		first := out.Agents[0]
		if first.Agent != "impl-1" || first.Asks != 12 || first.Pictures != 1 || first.Answers != 1 {
			t.Fatalf("impl-1's row is %s: %d asks, %d pictures, %d answers; want 12 (the window's first millisecond counted, the one before not), 1, 1",
				first.Agent, first.Asks, first.Pictures, first.Answers)
		}
		per := map[string]int{}
		for i, p := range first.Places {
			per[p.Code]++
			if i > 0 && p.At > first.Places[i-1].At {
				t.Fatalf("impl-1's places out of order at %d: %+v after %+v; want newest first", i, p, first.Places[i-1])
			}
		}
		kept := per["ask_as_question"]
		if kept < 1 || kept >= 10 || per["pictures_not_in_decision"] != 1 || per["answer_as_note"] != 1 {
			t.Fatalf("impl-1's places by code: %v; want fewer than 10 asks so the reply fits, at least 1, and 1 decision, 1 answer, so every count above 0 has a link", per)
		}
		if p := first.Places[0]; p.Object != "entry" || p.Code != "answer_as_note" || p.At != now || p.Ticket != ack.Ticket.Key || p.Entry != "en_01JA6Z3E4M7Q8R2S5T6V7WANS0" {
			t.Fatalf("impl-1's newest place is %+v; want the answer sent as a note now on %s", p, ack.Ticket.Key)
		}
		if p := first.Places[1]; p.Object != "entry" || p.Ticket != ack.Ticket.Key || p.Entry != "en_01JA6Z3E4M7Q8R2S5T6V7W0101" || p.At != now-1000 {
			t.Fatalf("impl-1's second place is %+v; want its newest ask on %s", p, ack.Ticket.Key)
		}
		if p := first.Places[len(first.Places)-1]; p.Object != "decision" || p.Code != "pictures_not_in_decision" || p.At != now-60000 || p.Decision == "" || p.Decision != raised.Decision.Key {
			t.Fatalf("impl-1's oldest place is %+v; want the decision %q", p, raised.Decision.Key)
		}
		for _, a := range out.Agents[1:] {
			if a.Asks != 11 || a.Pictures != 0 || a.Answers != 0 || len(a.Places) != kept {
				t.Fatalf("%s's row: %d asks, %d pictures, %d answers, %d places; want 11, 0, 0, %d as impl-1 keeps", a.Agent, a.Asks, a.Pictures, a.Answers, len(a.Places), kept)
			}
			for j, p := range a.Places {
				if p.At != now-int64((j+1)*1000) {
					t.Fatalf("%s's place %d is %+v; want its newest asks kept, at %d", a.Agent, j, p, now-int64((j+1)*1000))
				}
			}
		}
	})
}
