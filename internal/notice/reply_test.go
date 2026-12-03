package notice_test

import (
	"encoding/json"
	"testing"

	"baton/internal/apitest"
	"baton/internal/httpapi"
	"baton/internal/notice"
	"baton/internal/store"
	"baton/internal/testenv"
)

// noticesOf reads the notices member of a reply's body.
func noticesOf(t *testing.T, r *apitest.Response) ([]string, bool) {
	t.Helper()
	var out struct {
		Notices *[]string `json:"notices"`
	}
	if err := json.Unmarshal(r.Body, &out); err != nil {
		t.Fatalf("%s: %v", r.Op, err)
	}
	if out.Notices == nil {
		return nil, false
	}
	return *out.Notices, true
}

// TestNoticesInReply (A4, S2; guard notices_splice): the app wires the
// notices, and a session token's next reply after its claim is taken over
// carries the notice, once, as the body's last member; a person's reply
// carries none.
func TestNoticesInReply(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		notice.UseMarks(nil)
		httpapi.UseNotices(nil)
		aw := apitest.New(t, engine)
		w := &world{World: aw, t: t, agent: aw.Agent("impl-1", "host-1", "implementer"), coord: aw.Agent("coord-1", "host-3", "coordinator")}
		k := newTicket(t, w.World, 1)
		held := w.take(k)
		r := w.agent.Call("ticket.get", apitest.P{"key": k}, nil).WantSuccess(t)
		if got, ok := noticesOf(t, r); ok {
			t.Fatalf("while holding: notices %q; want no member", got)
		}
		w.takeOver(k, held)
		r = w.agent.Call("ticket.get", apitest.P{"key": k}, nil).WantSuccess(t)
		want := k + " taken over at " + w.at("claim.taken_over") + " by coord-1 on host-3: stop, and read its snapshot."
		if got, _ := noticesOf(t, r); len(got) != 1 || got[0] != want {
			t.Fatalf("after a takeover: notices %q; want [%q]", got, want)
		}
		if got, ok := noticesOf(t, w.agent.Call("ticket.get", apitest.P{"key": k}, nil).WantSuccess(t)); ok {
			t.Fatalf("the reply after: notices %q; want no member", got)
		}
		if got, ok := noticesOf(t, w.Lead().Call("ticket.get", apitest.P{"key": k}, nil).WantSuccess(t)); ok {
			t.Fatalf("a person's reply: notices %q; want no member", got)
		}
	})
}
