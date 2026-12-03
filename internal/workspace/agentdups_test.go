package workspace_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAgentCheckDuplicates (R414): agent_check.counts counts the find
// check's warnings and refusals under duplicates, a warning's place on the
// ticket filed (object ticket) and a refusal's on the candidate it was
// refused for (object refusal); an agent's duplicates rank it as its other
// counts do; and every place's code and object are among
// AgentCheckPlace's enums.
func TestAgentCheckDuplicates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		var ack struct {
			Ticket struct {
				Key string `json:"key"`
			} `json:"ticket"`
		}
		w.Agent("impl-1", "box-a", "implementer").Call("ticket.create", apitest.P{"ws": apitest.PA},
			body{"idempotency_key": "dups:1", "title": "Round the voucher total to the cent"}).WantSuccess(t).JSON(t, &ack)
		w.Agent("impl-2", "box-a", "implementer")
		var ticketID string
		if err := w.Store().R.QueryRowContext(ctx, `SELECT id FROM ticket WHERE workspace_id = ? ORDER BY number DESC LIMIT 1`, w.WS(apitest.PA)).Scan(&ticketID); err != nil {
			t.Fatal(err)
		}
		now := w.Clock.NowMs()
		insert := func(handle, code, object, id string, at int64) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, `INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, w.WS(apitest.PA), w.ActorID(handle), code, object, id, ticketID, at); err != nil {
				t.Fatal(err)
			}
		}
		insert("impl-1", "ask_as_question", "entry", "en_01JA6Z3E4M7Q8R2S5T6V7WDUP1", now-1000)
		insert("impl-1", "ask_as_question", "entry", "en_01JA6Z3E4M7Q8R2S5T6V7WDUP2", now-2000)
		insert("impl-2", "possible_duplicate", "ticket", ticketID, now-3000)
		insert("impl-2", "possible_duplicate", "refusal", "dups:refused", now-4000)
		insert("impl-2", "possible_duplicate", "refusal", "dups:refused-again", now-5000)

		var out api.AgentCheckCountsOut
		w.Lead().Call("agent_check.counts", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &out)
		if len(out.Agents) != 2 || out.Agents[0].Agent != "impl-2" || out.Agents[0].Duplicates != 3 || out.Agents[1].Agent != "impl-1" || out.Agents[1].Asks != 2 {
			t.Fatalf("agents %+v; want impl-2 first, its 3 duplicates outranking impl-1's 2 asks", out.Agents)
		}
		dups := out.Agents[0].Places
		if len(dups) != 3 || dups[0].Object != "ticket" || dups[1].Object != "refusal" || dups[2].Object != "refusal" {
			t.Fatalf("impl-2's places %+v; want the warning on the ticket filed, then the two refusals", dups)
		}
		for _, p := range dups {
			if p.Code != "possible_duplicate" || p.Ticket != ack.Ticket.Key || p.Entry != "" || p.Item != "" || p.Decision != "" {
				t.Errorf("impl-2's place %+v; want possible_duplicate on %s, no entry, item or decision", p, ack.Ticket.Key)
			}
		}
		place := reflect.TypeOf(api.AgentCheckPlace{})
		enum := func(field string) []string {
			f, _ := place.FieldByName(field)
			return strings.Split(f.Tag.Get("enum"), ",")
		}
		codes, objects := enum("Code"), enum("Object")
		for _, a := range out.Agents {
			for _, p := range a.Places {
				if !slices.Contains(codes, p.Code) || !slices.Contains(objects, p.Object) {
					t.Errorf("%s's place %+v: code or object outside AgentCheckPlace's enums %v, %v", a.Agent, p, codes, objects)
				}
			}
		}
	})
}
