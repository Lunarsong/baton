package entry_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestCoordinatorQuestions (the questions key of TestCoordinatorPowers): a
// question asked of any_human is a coordinator's to answer only while the
// questions power is on. Off, its answer leaves the question open and its
// marking it answered is refused, as any agent's; on, both close the
// question, marked as_coordinator.
func TestCoordinatorQuestions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write"))
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		name := func(powers map[string]bool) {
			t.Helper()
			var got api.ConfigGetOut
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			got.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: powers}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).WantStatus(t, http.StatusOK)
		}
		marked := func(typ string) bool {
			t.Helper()
			var p string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC LIMIT 1",
				w.WS(apitest.PA), typ).Scan(&p); err != nil {
				t.Fatal(err)
			}
			var pl struct {
				AsCoordinator bool `json:"as_coordinator"`
			}
			if err := json.Unmarshal([]byte(p), &pl); err != nil {
				t.Fatal(err)
			}
			return pl.AsCoordinator
		}
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "any_human", "May I merge?")
		q2 := w.question(impl, key, "any_human", "May I ship?")

		name(map[string]bool{workflow.PowerQuestions: false})
		a2 := w.answer(coord, key, q2.ID, "Ship it.")
		if a := w.answer(coord, key, q.ID, "Yes."); a.QuestionState != "open" {
			t.Fatalf("a coordinator's answer to any_human with questions off: %q, want open", a.QuestionState)
		}
		w.set(coord, key, q2.ID, body{"state": "answered", "answer": a2.ID}).WantProblem(t, http.StatusForbidden, problem.CodeNotAuthor)

		name(nil)
		if a := w.answer(coord, key, q.ID, "Yes, merge."); a.QuestionState != "answered" || !marked("entry.appended") {
			t.Fatalf("a coordinator's answer to any_human with questions on: %q, or unmarked", a.QuestionState)
		}
		w.set(coord, key, q2.ID, body{"state": "answered", "answer": a2.ID}).WantStatus(t, http.StatusOK)
		if !marked("entry.state_set") {
			t.Fatalf("a coordinator's marking %s answered carries no as_coordinator mark", q2.ID)
		}
	})
}

// TestCoordinatorNeedsAnswer: a coordinator's needs.get lists, under
// Answer, the open questions asked of any_human while the questions power
// is on, and never one it asked itself; with the power off, or a
// workspace naming no coordinator, it lists none.
func TestCoordinatorNeedsAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write"))
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		name := func(powers map[string]bool) {
			t.Helper()
			var got api.ConfigGetOut
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			got.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: powers}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).WantStatus(t, http.StatusOK)
		}
		answers := func() map[string]bool {
			t.Helper()
			var out api.NeedsGetOut
			coord.Call("needs.get", apitest.P{"section": api.SectionAnswer}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			got := map[string]bool{}
			for _, s := range out.Sections {
				for _, r := range s.Rows {
					if s.Section == api.SectionAnswer {
						got[r.Object] = true
					}
				}
			}
			if len(got) != out.Counts.Answer {
				t.Fatalf("Answer lists %d rows, counts %d", len(got), out.Counts.Answer)
			}
			return got
		}
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(impl, key, "any_human", "May I merge?")
		own := w.question(coord, key, "any_human", "May I plan the next step?")
		if got := answers(); len(got) != 0 {
			t.Fatalf("a workspace naming no coordinator: lead-coord's Answer lists %v", got)
		}
		name(map[string]bool{workflow.PowerQuestions: false})
		if got := answers(); len(got) != 0 {
			t.Fatalf("questions off: lead-coord's Answer lists %v", got)
		}
		name(nil)
		if got := answers(); !got[q.ID] || got[own.ID] || len(got) != 1 {
			t.Fatalf("questions on: lead-coord's Answer lists %v, want %s alone (not its own %s)", got, q.ID, own.ID)
		}
	})
}
