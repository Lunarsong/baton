package entry_test

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// lookAgain is needs.get's look_again_s as the lead reads it, after how
// long to read again; 0 for never. The whole read, Answer alone and the
// counts say the same.
func (w *world) lookAgain() time.Duration {
	w.T.Helper()
	return w.lookAgainAs(w.lead)
}

// lookAgainAs is lookAgain as c reads it.
func (w *world) lookAgainAs(c *apitest.Client) time.Duration {
	w.T.Helper()
	read := func(q url.Values) time.Duration {
		w.T.Helper()
		var out api.NeedsGetOut
		c.CallQuery("needs.get", nil, q, nil).WantStatus(w.T, http.StatusOK).JSON(w.T, &out)
		return time.Duration(out.LookAgainS) * time.Second
	}
	whole := read(nil)
	for what, q := range map[string]url.Values{"Answer alone": {"section": {api.SectionAnswer}, "limit": {"50"}}, "counts": {"fields": {"counts"}}} {
		if got := read(q); got != whole {
			w.T.Errorf("needs.get says to look again in %v, and its %s in %v", whole, what, got)
		}
	}
	return whole
}

// TestUnnamedQuestionLook (BAT-313): needs.get says after how long a
// question that names no one may have moved on by the clock, to any
// reader, whoever has it: when the agent it mentions has not come back in
// pick-up's question time, when a coordinator's live session nobody uses
// is ended or reaches its limit, and when one that was there since it was
// asked has been gone for a day. No question moves by the clock before a
// read said to look. It says nothing while a person has them all. Guard:
// unnamed_look.
func TestUnnamedQuestionLook(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.Agent("rev-1", "box-b", "reviewer")
		coord := w.Agent("coord-1", "box-c", "coordinator")
		w.Human("pat", apitest.Member, apitest.PA)
		key := w.ticket(w.lead, apitest.PA)
		w.assign(key, "pat")
		var asked []string
		has := func() map[string]map[string]string {
			t.Helper()
			out := map[string]map[string]string{}
			for _, id := range asked {
				out[id] = w.waitsOn(id, "impl-1", "rev-1", "coord-1", "pat", "lead")
			}
			return out
		}
		there := func(c *apitest.Client) {
			t.Helper()
			w.sql("INSERT INTO session_seen (session_id, last_seen_at) VALUES (?, ?) ON CONFLICT (session_id) DO UPDATE SET last_seen_at = excluded.last_seen_at",
				c.SessionID, w.Clock.NowMs())
		}
		// pass moves the clock by d, in which only the clock acts and no
		// agent is there, and checks that a read before said to look by
		// then if any moved on.
		pass := func(d time.Duration) {
			t.Helper()
			before, look := has(), w.lookAgain()
			w.Clock.Idle(d)
			there(w.lead)
			if after := has(); !reflect.DeepEqual(before, after) && (look == 0 || look > d) {
				t.Errorf("in %v the questions went from %v to %v, and the read before said to look in %v", d, before, after, look)
			}
		}
		// moves checks that the read says to look in d, that id is with
		// from until a second before, and that it is with to then.
		moves := func(what, id string, d time.Duration, from, to string) {
			t.Helper()
			if got := w.lookAgain(); got != d {
				t.Errorf("%s: look again in %v, want %v", what, got, d)
			}
			pass(d - time.Second)
			if at := w.waitsOn(id, from); at[from] == "" {
				t.Errorf("%s: a second before it is not with %s", what, from)
			}
			pass(time.Second)
			if at := w.waitsOn(id, to); at[to] == "" {
				t.Errorf("%s: it is not with %s then", what, to)
			}
		}
		end := func(c *apitest.Client) {
			t.Helper()
			c.Call("session.end", apitest.P{"id": c.SessionID}, body{"abandon": true}).WantSuccess(t)
		}
		nothing := func(what string) {
			t.Helper()
			if got := w.lookAgain(); got != 0 {
				t.Errorf("%s: look again in %v, want never", what, got)
			}
		}
		ask := func(c *apitest.Client, text string) string {
			t.Helper()
			id := w.question(c, key, "", text).ID
			asked = append(asked, id)
			return id
		}

		nothing("with no question open")
		w.Clock.Advance(time.Minute)
		impl := w.Agent("impl-1", "box-a", "implementer")
		end(rev)
		pass(time.Minute)
		q := ask(impl, "@rev-1 could you check the rounding?")
		if got := w.lookAgainAs(impl); got != 30*time.Minute {
			t.Errorf("read by an agent, one that waits for rev-1 says to look again in %v, want 30m", got)
		}
		moves("one that waits for rev-1 to come back", q, 30*time.Minute, "rev-1", "coord-1")

		// The coordinator's session is live, and was there last before the
		// question: the sweep ends it, but for a claim it holds.
		if got := w.lookAgain(); got != 5*time.Minute {
			t.Errorf("with the coordinator's session past when the sweep ends it: look again in %v, want 5m", got)
		}
		pass(24*time.Hour - 34*time.Minute)
		moves("one with a coordinator whose live session reaches its limit", q, 2*time.Minute, "coord-1", "pat")
		nothing("with a person")

		// A session that was there a minute before is ended half an hour on.
		impl = impl.SecondSession(t, "implementer")
		back := coord.SecondSession(t, "coordinator")
		pass(20 * time.Minute)
		if got := w.lookAgain(); got != 24*time.Hour-20*time.Minute {
			t.Errorf("with the coordinator there since it was asked: look again in %v, want 23h40m", got)
		}
		late := ask(impl, "Which rounding does the export use?")
		if got := w.lookAgain(); got != 30*time.Minute {
			t.Errorf("one asked 20 minutes after the coordinator was there: look again in %v, want 30m", got)
		}
		pass(11 * time.Minute)
		there(back)
		end(back)
		moves("one it was there for", late, 24*time.Hour, "coord-1", "pat")

		// One asked half a minute after the coordinator was there is still
		// with it when pick-up's 30 minutes are over, as its session is
		// live: the sweep ends that within the next half minute.
		impl = impl.SecondSession(t, "implementer")
		coord.SecondSession(t, "coordinator")
		pass(30 * time.Second)
		last := ask(impl, "Is it rounded once a line?")
		if got := w.lookAgain(); got != 30*time.Minute+30*time.Second {
			t.Errorf("one asked half a minute after the coordinator was there: look again in %v, want 30m30s", got)
		}
		pass(30*time.Minute + 30*time.Second)
		w.RunJob(t, "identity.session_sweep")
		if at := w.waitsOn(last, "pat", "coord-1"); at["pat"] == "" || at["coord-1"] != "" {
			t.Errorf("with the coordinator's session ended it waits on %v, want pat", at)
		}
		w.Check(t)
	})
}
