package digest_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestQuestionsByActingRole (BAT-53; guard question_acting_role): of the
// roles an agent holds, a question waits on the one its session acts in, as
// that is the role its answer closes one in: its digest, needs.get and
// owed.list name the questions to that role and to its handle, and none to
// another role it holds, which its answer leaves open. A session in the
// other role is told of that role's, and its answer closes it. A read with
// no session, by the connection or of the agent by someone else, lists the
// questions to every role it holds.
func TestQuestionsByActingRole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var members api.MemberListOut
		lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &members)
		for _, m := range members.Members {
			if m.Handle == "impl-1" {
				lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": m.Handle}, map[string]any{"expected_version": m.Version,
					"roles": []string{"implementer", "reviewer"}}).WantStatus(t, http.StatusOK)
			}
		}
		create := func(title string) string {
			t.Helper()
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": title,
				"summary": map[string]any{"goal": "The export runs each night."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		key, review := create("Export the orders"), create("Export the returns")
		ask := func(key, to, body string) string {
			t.Helper()
			var e api.EntryAppendOut
			lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"type": "question", "body": body,
				"fields": map[string]any{"addressee": to}}).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		mine, building := ask(key, "impl-1", "Which day do returns close?"), ask(key, "role:implementer", "Who has room for the export?")
		reviewing := ask(review, "role:reviewer", "Which fix is enough?")

		start := func(role string) (*apitest.Client, *api.Digest) {
			t.Helper()
			m := impl.Connection()
			var started api.SessionStartOut
			m.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: role},
				"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &started)
			if started.Digest == nil {
				t.Fatalf("a session acting as %s: no digest", role)
			}
			return m.WithToken(started.SessionToken), started.Digest
		}
		digested := func(d *api.Digest) (ids []string) {
			for _, r := range d.Owed.Rows {
				ids = append(ids, r.Entry)
			}
			return ids
		}
		needed := func(c *apitest.Client) (ids []string) {
			t.Helper()
			var n api.NeedsGetOut
			c.Call("needs.get", apitest.P{"section": api.SectionAnswer}, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			for _, s := range n.Sections {
				for _, r := range s.Rows {
					ids = append(ids, r.Object)
				}
			}
			return ids
		}
		owed := func(c *apitest.Client, party string) (ids []string) {
			t.Helper()
			var o api.OwedListOut
			c.Call("owed.list", apitest.P{"section": api.SectionAnswer, "party": party}, nil).WantStatus(t, http.StatusOK).JSON(t, &o)
			for _, r := range o.Rows {
				ids = append(ids, r.Object)
			}
			return ids
		}
		same := func(who string, got []string, want ...string) {
			t.Helper()
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s names %q, want %q", who, got, want)
			}
		}
		builder, first := start("implementer")
		reviewer, second := start("reviewer")
		same("the implementer session's digest", digested(first), mine, building)
		same("the implementer session's needs.get", needed(builder), mine, building)
		same("the implementer session's owed.list", owed(builder, "me"), mine, building)
		same("the reviewer session's digest", digested(second), mine, reviewing)
		same("the reviewer session's needs.get", needed(reviewer), mine, reviewing)
		same("the reviewer session's owed.list", owed(reviewer, "me"), mine, reviewing)
		same("the connection's needs.get", needed(impl.Connection()), mine, building, reviewing)
		same("the lead's owed.list of impl-1", owed(lead, "actor:impl-1"), mine, building, reviewing)

		// The list and the board mark a ticket as waiting on the caller by the
		// same rule.
		marked := func(c *apitest.Client) string {
			t.Helper()
			var l api.TicketListOut
			c.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
			for _, r := range l.Tickets {
				if r.Key == review {
					return r.OwedByMe
				}
			}
			t.Fatalf("ticket.list leaves out %s", review)
			return ""
		}
		if b, r := marked(builder), marked(reviewer); b != "" || r != api.SectionAnswer {
			t.Errorf("owed_by_me on the ticket with the reviewers' question: %q for the implementer session, %q for the reviewer's; want none and %q", b, r,
				api.SectionAnswer)
		}

		answer := func(c *apitest.Client, id, want string) {
			t.Helper()
			var e api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": review}, map[string]any{"idempotency_key": review + ":" + want, "type": "answer", "body": "The first.",
				"fields": map[string]any{"target": id}}).WantStatus(t, http.StatusCreated).JSON(t, &e)
			if e.Entry.QuestionState != want {
				t.Errorf("after the answer the question is %q, want %q", e.Entry.QuestionState, want)
			}
		}
		answer(builder, reviewing, api.EntryOpen)
		answer(reviewer, reviewing, api.EntryAnswered)
	})
}
