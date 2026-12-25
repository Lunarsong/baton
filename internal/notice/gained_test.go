package notice_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/httpapi"
	"baton/internal/notice"
	"baton/internal/seen"
	"baton/internal/store"
	"baton/internal/testenv"
)

// give saves scopes on the agent's connection, as an admin on the web.
func (w *world) give(scopes ...string) {
	w.t.Helper()
	var c api.ConnectionGetOut
	w.Lead().Call("connection.get", apitest.P{"id": w.agent.ConnectionID}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &c)
	w.Lead().Call("connection.update", apitest.P{"id": w.agent.ConnectionID}, body{"expected_version": c.Connection.Version, "scopes": scopes,
		"confirm": apitest.Powers(scopes)}).WantStatus(w.t, http.StatusOK)
}

// TestNoticeGained (BAT-D123; guard notice_gained): a session whose
// connection gains a permission is told what, when and by whom in its next
// reply, once, though it holds no claim, and it can use it then. A reply to
// a read that waits for events, which baton wait shows none of, neither
// carries the notice nor uses it up (guard notice_gained_waits). The mark
// is written with the others. A session on another connection of the
// agent's, or one started after the change, is told nothing of it.
func TestNoticeGained(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		notice.UseMarks(nil)
		httpapi.UseNotices(nil)
		aw := apitest.New(t, engine)
		w := &world{World: aw, t: t, agent: aw.Agent("impl-1", "host-1", "implementer"), coord: aw.Agent("impl-1", "host-2", "implementer")}
		told := func(c *apitest.Client, want string) {
			t.Helper()
			got, _ := noticesOf(t, c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t))
			if want == "" && len(got) == 0 || len(got) == 1 && got[0] == want {
				return
			}
			t.Errorf("notices %q; want %q", got, want)
		}
		told(w.agent, "")
		w.give("read", "write", "attach", "decide")
		at := w.at("connection.updated")
		if got, ok := noticesOf(t, w.agent.Call("event.list", apitest.P{"wait": "1", "limit": "1"}, nil).WantSuccess(t)); ok {
			t.Errorf("a waiting read carries %q; want no notice", got)
		}
		told(w.agent, "Your connection gained attach, decide at "+at+", from lead: use it now, in this session.")
		told(w.agent, "")
		if err := seen.Flush(context.Background(), w.Store(), 1); err != nil {
			t.Fatal(err)
		}
		var mark int64
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT notice_seq FROM session_seq WHERE session_id = ? AND workspace_id = 0",
			w.agent.SessionID).Scan(&mark); err != nil || mark == 0 {
			t.Errorf("the notice's mark, written: %d, %v", mark, err)
		}
		told(w.coord, "")
		// A session started after the change began with it; the next change
		// is told to both.
		var started api.SessionStartOut
		w.agent.Connection().Call("session.start", nil, body{"acting_roles": body{apitest.PA: "implementer"}, "install_id": w.agent.InstallID,
			"host_label": w.agent.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &started)
		second := w.agent.Connection().WithToken(started.SessionToken)
		told(second, "")
		w.give("read", "write", "attach", "decide", "propose")
		for _, c := range []*apitest.Client{w.agent, second} {
			told(c, "Your connection gained propose at "+w.at("connection.updated")+", from lead: use it now, in this session.")
		}
	})
}

// TestNoticeGainedPastBudget: of permissions given one press after another,
// each is told in words, though one reply has no room for them all: what a
// reply cuts to "+1" is in the next, and then no more is told.
func TestNoticeGainedPastBudget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		notice.UseMarks(nil)
		httpapi.UseNotices(nil)
		aw := apitest.New(t, engine)
		w := &world{World: aw, t: t, agent: aw.Agent("impl-1", "host-1", "implementer")}
		scopes := []string{"read", "write"}
		line := func(scope string) string {
			return "Your connection gained " + scope + " at " + w.at("connection.updated") + ", from lead: use it now, in this session."
		}
		for _, sc := range []string{"attach", "decide", "propose"} {
			scopes = append(scopes, sc)
			w.give(scopes...)
		}
		for i, want := range [][]string{{line("attach"), line("decide"), "+1"}, {line("propose")}, nil} {
			got, _ := noticesOf(t, w.agent.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t))
			if !slices.Equal(got, want) {
				t.Errorf("reply %d: notices %q; want %q", i+1, got, want)
			}
		}
	})
}
