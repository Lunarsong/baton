package identity_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSessionEndedWayBack (R224): session_ended says how the session
// ended, at its 24-hour limit, unseen for 30 minutes or by an end, and its
// fix names baton session start with the roles the session acted in. A web
// session's says to sign in again. Guard session_ended_way_back.
func TestSessionEndedWayBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		start := func() (*apitest.Client, string) {
			var out api.SessionStartOut
			agent.Connection().Call("session.start", nil, body{"acting_roles": body{apitest.PA: "implementer", apitest.PB: "implementer"},
				"install_id": agent.InstallID, "host_label": agent.HostLabel, "client_version": apitest.ClientVersion}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return agent.WithToken(out.SessionToken), out.Session.ID
		}
		const back = "Start a session in the roles it acted in: baton session start --role PA=implementer --role PB=implementer."
		check := func(c *apitest.Client, id, how, reason string) {
			t.Helper()
			p := c.Call("workspace.list", nil, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")
			if want := "Session " + id + " has ended: " + how + " (" + reason + ")."; p.Detail != want {
				t.Errorf("%s: detail %q; want %q", reason, p.Detail, want)
			}
			if p.Fix != back {
				t.Errorf("%s: fix %q; want %q", reason, p.Fix, back)
			}
			if p.Extra["end_reason"] != reason {
				t.Errorf("%s: end_reason %v", reason, p.Extra["end_reason"])
			}
		}

		s, id := start()
		w.Clock.Advance(24*time.Hour + time.Minute)
		check(s, id, "it reached its 24-hour limit", "expired")

		s, id = start()
		w.Clock.Idle(31 * time.Minute)
		check(s, id, "it was unseen for 30 minutes", "unseen")

		s, id = start()
		s.Call("session.end", apitest.P{"id": id}, body{}).WantSuccess(t)
		check(s, id, "it was ended", "ended")

		pat := w.Human("pat", apitest.Member, apitest.PA)
		w.Clock.Idle(13 * time.Hour)
		p := pat.Call("workspace.list", nil, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")
		if p.Fix != "Sign in again." {
			t.Errorf("web session: fix %q; want Sign in again.", p.Fix)
		}
		if want := "has ended: it was unseen for 12 hours (unseen)."; len(p.Detail) < len(want) || p.Detail[len(p.Detail)-len(want):] != want {
			t.Errorf("web session: detail %q; want it to end %q", p.Detail, want)
		}
	})
}
