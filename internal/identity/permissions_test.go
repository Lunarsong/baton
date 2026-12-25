package identity_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSessionGetAnswersPermissions (ruling R178; BAT-37): session.get on an
// agent's own session answers its connection's permissions as the
// connection holds them now (scopes), and the session's own
// (session_scopes) only while the two differ: after connection.update adds
// decide, the live session still holds read and write, and the next one
// all three. An agent reading another session of its own gets the session
// without them. A person reads them on any session it may read; a
// person's CLI session answers its personal token's, and a web session
// neither. Guards session_get_scopes and session_get_sibling_scopes.
func TestSessionGetAnswersPermissions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		check := func(who string, c *apitest.Client, id, scopes, held string) {
			t.Helper()
			var out api.SessionGetOut
			r := c.Call("session.get", apitest.P{"id": id}, nil)
			r.WantStatus(t, http.StatusOK).JSON(t, &out)
			if d := out.Session; d.ID != id || strings.Join(d.Scopes, ",") != scopes || strings.Join(d.SessionScopes, ",") != held {
				t.Errorf("%s: session.get answered %s; want scopes %q and session_scopes %q", who, r.Body, scopes, held)
			}
		}

		check("the agent's own session", a, a.SessionID, "read,write", "")
		v, _ := connectionVersion(t, lead, a.ConnectionID)
		lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": []string{"read", "write", "decide"},
			"confirm": []string{"decide"}}).WantStatus(t, http.StatusOK)
		check("the agent's own session, decide added", a, a.SessionID, "decide,read,write", "")
		next := startSession(t, w, a, implementerInPA)
		check("the agent's next session", next, next.SessionID, "decide,read,write", "")

		// Another session of the agent's own: the session, never its
		// permissions.
		check("the agent's next session, read by its first", a, next.SessionID, "", "")
		check("the agent's first session, read by its next", next, a.SessionID, "", "")

		// A person reads them on any session it may read.
		check("the lead reading the agent's first session", lead, a.SessionID, "decide,read,write", "")
		check("the lead reading the agent's next session", lead, next.SessionID, "decide,read,write", "")

		// A session holding less than its connection: both are told.
		exec(t, w, `UPDATE credential SET scopes = '["read"]' WHERE session_id = ? AND kind = 'session_token'`, next.SessionID)
		check("a session holding less, read by itself", next, next.SessionID, "decide,read,write", "read")
		check("a session holding less, read by the lead", lead, next.SessionID, "decide,read,write", "read")

		// A person's CLI session holds its personal token's; a web session,
		// which no permission limits, holds none.
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, _ := personalToken(t, dev, []string{apitest.PA}, "read")
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", implementerInPA)
		check("a person's CLI session", cli, cli.SessionID, "read", "")
		check("a person's CLI session, read on the web", dev, cli.SessionID, "read", "")
		var list api.SessionListOut
		dev.Call("session.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		web := 0
		for _, row := range list.Sessions {
			if row.Kind == "web" {
				web++
				check("a web session", dev, row.ID, "", "")
			}
		}
		if web == 0 {
			t.Errorf("session.list listed no web session of dev-1's: %+v", list.Sessions)
		}
		w.Check(t)
	})
}
