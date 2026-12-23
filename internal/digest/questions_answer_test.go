package digest_test

import (
	"encoding/json"
	"net/http"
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
// to any person that it answers for people. Its next digest lists none.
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
		if len(d.Owed.Rows) != 3 {
			t.Fatalf("owed lists %d rows, want the 3 questions: %+v", len(d.Owed.Rows), d.Owed.Rows)
		}
		for _, r := range d.Owed.Rows {
			call, quoted, ok := strings.Cut(api.AnswerCommand(r.Ticket, r.Entry, "", ""), " --body ")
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
		var after api.Digest
		coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		if after.Owed.Count != 0 || after.AnswerWith != "" {
			t.Errorf("after the answers owed counts %d, answered with %q; want none", after.Owed.Count, after.AnswerWith)
		}
	})
}
