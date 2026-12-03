package identity_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestScopeMissingNamesTheWayOut (R223.4): an agent whose connection lacks
// a scope gets 403 scope_missing that names the connection by id and host
// label, says a scope added applies from its next session, names in
// who_can who may add it (an admin of every workspace the connection
// lists, on the web, the agent's person first), and gives the agent the
// sentence to ask its person (ask). With the longest host label and
// handles, and five admins to name, it fits the 1,536-byte refusal
// envelope. Guard scope_missing_way_out.
func TestScopeMissingNamesTheWayOut(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		for i := range 5 {
			w.Human(fmt.Sprintf("%s-%d", strings.Repeat("a", 37), i), apitest.Admin, apitest.PA)
		}
		host := "h" + strings.Repeat("o", 39)
		handle := strings.Repeat("i", 40)
		a := w.Agent(handle, host, "implementer")
		key := technical(t, lead, handle)
		r := answerAs(t, lead, a, key, "PA:answer:scope")
		p := r.WantProblem(t, http.StatusForbidden, "scope_missing")
		if len(r.Body) > refusalBudget {
			t.Errorf("the refusal is %d bytes, over the %d-byte envelope: %s", len(r.Body), refusalBudget, r.Body)
		}
		t.Logf("scope_missing: %d bytes", len(r.Body))
		short := clock.ShortID(a.ConnectionID)
		if p.Extra["connection"] != a.ConnectionID || p.Extra["host_label"] != host {
			t.Errorf("connection %v, host_label %v; want %s on %s", p.Extra["connection"], p.Extra["host_label"], a.ConnectionID, host)
		}
		if !strings.Contains(p.Detail, short) || !strings.Contains(p.Detail, host) || !strings.Contains(p.Detail, "decide") {
			t.Errorf("detail %q names neither the connection, its host nor the scope", p.Detail)
		}
		if !strings.Contains(p.Fix, "next session") || !strings.Contains(p.Fix, "on the web: Team, then "+handle+", then its connections") {
			t.Errorf("fix %q does not name the place (Team, the agent, its connections) or say a scope added applies from the next session", p.Fix)
		}
		if p.WhoCan == nil || p.WhoCan.Kind != core.KindHuman || p.WhoCan.Credential != core.CredWebSession ||
			len(p.WhoCan.Access) != 1 || p.WhoCan.Access[0] != "admin" || len(p.WhoCan.Actors) == 0 || p.WhoCan.Actors[0] != apitest.LeadHandle {
			t.Errorf("who_can %+v; want an admin on the web, lead first", p.WhoCan)
		}
		ask, _ := p.Extra["ask"].(string)
		for _, want := range []string{"decide", short, host, "next session"} {
			if !strings.Contains(ask, want) {
				t.Errorf("ask %q does not name %q", ask, want)
			}
		}
	})
}
