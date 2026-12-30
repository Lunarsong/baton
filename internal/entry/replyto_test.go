package entry_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReplyTarget (BAT-78): a note may name the entry it replies to, any of
// its ticket: a finding, an answer, one's own. The entry it names stays as
// it was, an open question open. One of another ticket is refused, and so
// is a target on a status. An agent's reply to another's entry carries no
// working_unheld and no answer_as_note, though a question to it is open;
// one to that question does. Guards
// reply_target and reply_quiet.
func TestReplyTarget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key, other := w.ticket(w.lead, apitest.PA), w.ticket(w.lead, apitest.PA)
		reply := func(c *apitest.Client, typ, target string) *apitest.Response {
			t.Helper()
			return w.try(c, key, body{"type": typ, "body": "Order 1048 shows it.", "fields": body{"target": target}})
		}
		warned := func(r *apitest.Response) string {
			t.Helper()
			var out api.EntryAppendOut
			r.WantStatus(t, http.StatusCreated).JSON(t, &out)
			var codes []string
			for _, v := range out.Warnings {
				codes = append(codes, v.Code)
			}
			return strings.Join(codes, " ")
		}
		f := w.finding(w.lead, key, "major", "Only the last refund is in the export.")
		q := w.question(w.lead, key, "impl-1", "Which day does a refund count on?")
		if got := warned(reply(impl, "note", f.ID)); got != "" {
			t.Errorf("impl-1's reply to the finding warns %q; want nothing", got)
		}
		if got := warned(reply(impl, "note", q.ID)); got != "answer_as_note" {
			t.Errorf("impl-1's note that replies to the question to it warns %q; want answer_as_note", got)
		}
		for id, state := range map[string]string{f.ID: "open", q.ID: "open"} {
			if e := w.get(w.lead, key, id); e.State != state || e.Why != nil {
				t.Errorf("%s after a reply: state %s, why %+v; want %s, not collapsed", e.Type, e.State, e.Why, state)
			}
		}
		a := w.answer(impl, key, q.ID, "The day the money went back.")
		for _, id := range []string{a.ID, w.note(w.lead, key, "Thanks.").ID} {
			reply(w.lead, "note", id).WantStatus(t, http.StatusCreated)
		}
		away := w.note(w.lead, other, "Another ticket's.")
		if r := reply(w.lead, "note", away.ID); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "fields.target names "+away.ID) {
			t.Errorf("a reply to another ticket's entry: %d %s; want 422 naming it", r.Status, r.Body)
		}
		reply(w.lead, "status", f.ID).WantStatus(t, http.StatusUnprocessableEntity)
	})
}
