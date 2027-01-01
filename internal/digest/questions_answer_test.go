package digest_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestDigestAnswerCommand (BAT-53): the command the CLI prints under a
// question in the digest (api.AnswerCommand, with no words) is refused as
// it stands, for want of a body, and with the agent's words in it answers
// the question and closes it: one to its handle, one to its role, and one
// to any person that it answers for people. Its next digest lists none. One
// opened again is listed again, and that digest's command answers it.
func TestDigestAnswerCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("lead-coord", "box-c", "coordinator")
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantStatus(t, http.StatusOK)
		var out api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Export the orders",
			"summary": map[string]any{"goal": "The export runs each night."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		for _, to := range []string{"lead-coord", "role:coordinator", "any_human"} {
			lead.Call("entry.append", apitest.P{"key": out.Ticket.Key}, map[string]any{"type": "question", "body": "Does the export include refunds?",
				"fields": map[string]any{"addressee": to}}).WantStatus(t, http.StatusCreated)
		}
		var d api.Digest
		coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if len(d.Owed.Rows) != 2 || d.ForPeople == nil || len(d.ForPeople.Rows) != 1 {
			t.Fatalf("owed lists %+v, for people %+v; want its 2 questions and the 1 to any person", d.Owed.Rows, d.ForPeople)
		}
		answer := func(d api.Digest, r api.DigestRow) {
			t.Helper()
			tag := fmt.Sprintf(":%d", d.Header.Workspaces[0].AsOfSeq)
			call, quoted, ok := strings.Cut(api.AnswerCommand(r.Ticket, r.Entry, "", "", tag), " --body ")
			if want := "baton call entry.append key=" + r.Ticket; !ok || call != want {
				t.Fatalf("the command calls %q, want %q", call, want)
			}
			var body map[string]any
			if err := json.Unmarshal([]byte(strings.Trim(quoted, "'")), &body); err != nil {
				t.Fatal(err)
			}
			send := func() *apitest.Response { return coord.Call("entry.append", apitest.P{"key": r.Ticket}, body) }
			send().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			body["body"] = "Yes, since the November close."
			var e api.EntryAppendOut
			send().WantStatus(t, http.StatusCreated).JSON(t, &e)
			if e.Entry.QuestionState != api.EntryAnswered {
				t.Errorf("%s (%s) after its answer: %q, want answered", r.Entry, r.Why, e.Entry.QuestionState)
			}
		}
		for _, r := range slices.Concat(d.Owed.Rows, d.ForPeople.Rows) {
			answer(d, r)
		}
		var after api.Digest
		coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		if after.Owed.Count != 0 || after.ForPeople != nil || after.AnswerWith != "" {
			t.Errorf("after the answers owed counts %d, answered with %q; want none", after.Owed.Count, after.AnswerWith)
		}

		// The asker opens the first again: the next digest names it, and its
		// command answers it again.
		first := d.Owed.Rows[0]
		var g api.EntryGetOut
		lead.Call("entry.get", apitest.P{"key": first.Ticket, "id": first.Entry}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		lead.Call("entry.set_state", apitest.P{"key": first.Ticket, "id": first.Entry}, map[string]any{"expected_version": g.Entry.Version, "state": "open"}).
			WantStatus(t, http.StatusOK)
		var again api.Digest
		coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &again)
		if len(again.Owed.Rows) != 1 || again.Owed.Rows[0].Entry != first.Entry {
			t.Fatalf("after %s is opened again owed lists %+v; want it alone", first.Entry, again.Owed.Rows)
		}
		answer(again, again.Owed.Rows[0])
	})
}
