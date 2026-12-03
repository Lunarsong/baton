package identity_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// R364 (BAT-133): an archived workspace leaves the lists across workspaces
// that read its history: event.list and event.stream, which a member's web
// session and an agent's connection follow, and decision.list. lint.check
// naming it in its body is refused, as any read of it is for all but an
// operator. Restoring brings it back.
func TestArchivedWorkspaceLeavesFeedAndDecisions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		member := w.Human("dev", apitest.Member, apitest.PA)
		conn := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB)).Connection()
		technical(t, lead, "dev")
		member.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Member's work", "idempotency_key": "PA:t:m"}).
			WantStatus(t, http.StatusCreated)
		reads := func(when string, want bool) {
			t.Helper()
			for who, c := range map[string]*apitest.Client{"a member": member, "a connection holding it": conn} {
				r := c.CallQuery("event.list", nil, url.Values{"after": {"PA:0"}, "wait": {"1"}}, nil)
				if got := r.Status == http.StatusOK && strings.Contains(string(r.Body), `"workspace":"PA"`); got != want {
					t.Errorf("%s: event.list after=PA:0 for %s reads PA's events %v, want %v (%d)", when, who, got, want, r.Status)
				}
				r = c.Call("decision.list", nil, nil).WantStatus(t, http.StatusOK)
				if got := strings.Contains(string(r.Body), `"PA-D1"`); got != want {
					t.Errorf("%s: decision.list for %s lists PA-D1 %v, want %v", when, who, got, want)
				}
			}
			// lint.check names the workspace in its body: 409 while archived.
			wantLint := map[bool]int{true: http.StatusOK, false: http.StatusConflict}[want]
			if r := member.Call("lint.check", nil, body{"workspace": apitest.PA, "text": "Totals follow the decided order."}); r.Status != wantLint {
				t.Errorf("%s: lint.check naming PA for a member is %d, want %d", when, r.Status, wantLint)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.URL+"/v1/events/stream?after=PA:0", nil)
			if err != nil {
				t.Fatal(err)
			}
			// The member's web session: the cookie under either of its names.
			for _, name := range []string{"baton_session", "__Host-baton_session"} {
				req.AddCookie(&http.Cookie{Name: name, Value: member.Secret()})
			}
			req.Header.Set("Baton-Client", "cli/apitest")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			snip := make([]byte, 300)
			n, _ := res.Body.Read(snip)
			res.Body.Close()
			if got := res.StatusCode == http.StatusOK; got != want {
				t.Errorf("%s: event.stream after=PA:0 for a member's web session opens %v, want %v (%d %s)", when, got, want, res.StatusCode, snip[:n])
			}
		}
		reads("before the archive", true)
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		reads("after the archive", false)
		lead.Call("lint.check", nil, body{"workspace": apitest.PA, "text": "An operator reads it."}).WantStatus(t, http.StatusOK)
		lead.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		reads("after the restore", true)
	})
}
