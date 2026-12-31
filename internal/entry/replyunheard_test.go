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

// TestReplyUnheard (BAT-317): a note or an answer that replies to someone
// who is not a member of the workspace now is kept, with a warning that it
// tells them nothing, once also when it mentions them; one to a member has
// none. Guard: reply_unheard.
func TestReplyUnheard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		n := w.note(pat, key, "The export runs on the first.")
		q := w.question(pat, key, "impl-1", "Which day does a refund count on?")
		warned := func(what, typ, target, text, want string) {
			t.Helper()
			var out api.EntryAppendOut
			w.try(impl, key, body{"type": typ, "body": text, "fields": body{"target": target}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			var codes []string
			for _, v := range out.Warnings {
				codes = append(codes, v.Code)
				if v.Code == "reply_unheard" && (v.Field != "fields.target" || !strings.HasPrefix(v.Detail, "pat, who wrote the entry this replies to, is not a member of PA,")) {
					t.Errorf("%s: it warns %+v", what, v)
				}
			}
			if got := strings.Join(codes, " "); got != want {
				t.Errorf("%s warns %q, want %q", what, got, want)
			}
		}
		warned("a reply to a member", "note", n.ID, "It ran at six.", "")
		w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "pat"}, body{"expected_version": 1}).WantSuccess(t)
		warned("a reply to someone who left", "note", n.ID, "It ran at seven.", "reply_unheard")
		warned("one that mentions them too", "note", n.ID, "@pat it ran at eight.", "unknown_mention")
		warned("an answer to someone who left", "answer", q.ID, "The day the money went back.", "reply_unheard")
		w.Check(t)
	})
}
