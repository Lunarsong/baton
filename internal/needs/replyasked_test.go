package needs_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReplyNotAlsoAnswer (BAT-212): a question that waits under the
// person's Answer, on a ticket they filed, is no reply in their FYI as
// well, whether it names them, any human or a role they hold; the
// newest other entry on the ticket is its reply, on the whole read and on
// FYI's own. A question to a role they do not hold, or an agent's to no one,
// which goes to the coordinator, is not theirs to
// answer, and is the ticket's reply. Guard reply_skips_asked.
func TestReplyNotAlsoAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, c := range []struct {
			to      string
			answers bool
		}{{apitest.LeadHandle, true}, {"", false}, {core.AudienceAnyHuman, true}, {"role:owner", true}, {"role:reviewer", false}} {
			t.Run("to="+c.to, func(t *testing.T) {
				w := newWorld(t, engine)
				key := w.ticket(apitest.PA, "Gift card totals")
				w.Advance(time.Minute)
				w.coord.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": "Totals are drawn."}).
					WantStatus(t, http.StatusCreated)
				w.Advance(time.Minute)
				if !c.answers {
					w.HumanWithRoles("omar", apitest.Member, []string{"reviewer"}, apitest.PA)
				}
				asked := w.ask(w.impl, key, c.to)
				answer, reply := []string{asked}, key+" coord-1 note"
				if !c.answers {
					answer, reply = nil, key+" impl-1 question"
				}
				for _, q := range []url.Values{nil, {"section": {api.SectionFYI}}} {
					out := needs(t, w.lead, q)
					var listed, replies []string
					if q == nil {
						for _, r := range section(t, out, api.SectionAnswer).Rows {
							listed = append(listed, r.Object)
						}
					}
					for _, r := range section(t, out, api.SectionFYI).Checks {
						if r.Source == api.CheckReply {
							replies = append(replies, r.Ticket+" "+r.Actor+" "+r.EntryType)
						}
					}
					if q == nil && !slices.Equal(listed, answer) || !slices.Equal(replies, []string{reply}) {
						t.Errorf("read %v: Answer lists %v and FYI's replies %v; want Answer %v and the replies [%s]", q, listed, replies, answer, reply)
					}
				}
			})
		}
	})
}

// TestAgentMentionNotAlsoAnswer (BAT-228): a question to a role an agent
// holds that mentions the agent waits under its Answer, and is no mention
// in its FYI as well, on the whole read and on FYI's own.
func TestAgentMentionNotAlsoAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Assign the export")
		var e api.EntryAppendOut
		w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":question"), "type": "question",
			"body": "Who takes this? @coord-1, assign it.", "fields": body{"addressee": "role:coordinator"}}).WantStatus(t, http.StatusCreated).JSON(t, &e)
		for _, q := range []url.Values{nil, {"section": {api.SectionFYI}}} {
			out := needs(t, w.coord, q)
			if q == nil && !slices.ContainsFunc(section(t, out, api.SectionAnswer).Rows, func(r api.OwedRow) bool { return r.Object == e.Entry.ID }) {
				t.Errorf("Answer lists no %s: %+v", e.Entry.ID, section(t, out, api.SectionAnswer).Rows)
			}
			if slices.ContainsFunc(section(t, out, api.SectionFYI).Checks, func(r api.CheckRow) bool { return r.Object == e.Entry.ID }) {
				t.Errorf("read %v: FYI lists %s, which Answer lists: %+v", q, e.Entry.ID, section(t, out, api.SectionFYI).Checks)
			}
		}
	})
}

// TestPersonMentionNotAlsoAnswer (BAT-228; guard fyi_mentions): a question to a role a person
// holds that mentions them waits under their Answer, and is no mention in
// their FYI as well, on the whole read and on FYI's own; one to a role
// they do not hold stays a mention.
func TestPersonMentionNotAlsoAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.HumanWithRoles("omar", apitest.Member, []string{"reviewer"}, apitest.PA)
		key := w.ticket(apitest.PA, "Assign the export")
		ask := func(to string) string {
			t.Helper()
			var e api.EntryAppendOut
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":" + to), "type": "question",
				"body": "Who takes this? @" + apitest.LeadHandle + ", assign it.", "fields": body{"addressee": to}}).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		owner, reviewer := ask("role:owner"), ask("role:reviewer")
		for _, q := range []url.Values{nil, {"section": {api.SectionFYI}}} {
			out := needs(t, w.lead, q)
			if q == nil && !slices.ContainsFunc(section(t, out, api.SectionAnswer).Rows, func(r api.OwedRow) bool { return r.Object == owner }) {
				t.Errorf("Answer lists no %s: %+v", owner, section(t, out, api.SectionAnswer).Rows)
			}
			var mentions []string
			for _, r := range section(t, out, api.SectionFYI).Checks {
				if r.Source == api.CheckMention {
					mentions = append(mentions, r.Object)
				}
			}
			if !slices.Equal(mentions, []string{reviewer}) {
				t.Errorf("read %v: FYI mentions %v; want only %s, not %s, which Answer lists", q, mentions, reviewer, owner)
			}
		}
	})
}
