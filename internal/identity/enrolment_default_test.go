package identity_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestEnrolDefaultRole: a request that names no role in a workspace asks
// for the workspace's default role. Its card shows the approver that
// default (guard enrol_card_default_role), an approval leaving the role
// out gives it (guard enrol_default_role), and the approver may pick
// another.
func TestEnrolDefaultRole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		noRole := func(d *device, agent string) body {
			b := askBody(d, agent, true, nil)
			b["workspaces"] = []map[string]string{{"workspace": apitest.PA}}
			return b
		}

		d := newDevice(91, "box-d")
		d = ask(t, w, d, noRole(d, "coord-d"))
		c := card(t, lead, d.out.Request.ID)
		if len(c.Workspaces) != 1 || c.Workspaces[0] != (api.EnrolmentWorkspaceAsked{Workspace: apitest.PA, DefaultRole: "implementer"}) {
			t.Fatalf("the card's workspaces are %+v; want PA with no role asked and the default role implementer", c.Workspaces)
		}
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		if got := one[string](t, w, "SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id WHERE p.handle = 'coord-d'"); got != `["implementer"]` {
			t.Errorf("an approval leaving the role out gave coord-d the roles %s; want [\"implementer\"], PA's default", got)
		}

		e := newDevice(92, "box-e")
		e = ask(t, w, e, noRole(e, "coord-e"))
		approve(t, lead, e, body{"confirm": newTicks, "workspaces": []map[string]string{{"workspace": apitest.PA, "role": "reviewer"}}}).WantStatus(t, http.StatusOK)
		if got := one[string](t, w, "SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id WHERE p.handle = 'coord-e'"); got != `["reviewer"]` {
			t.Errorf("an approval picking reviewer gave coord-e the roles %s", got)
		}

		// An approval naming an empty role is refused, not given the default.
		f := newDevice(93, "box-f")
		f = ask(t, w, f, noRole(f, "coord-f"))
		approve(t, lead, f, body{"confirm": newTicks, "workspaces": []map[string]string{{"workspace": apitest.PA, "role": ""}}}).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
		if got := one[int](t, w, "SELECT COUNT(*) FROM actor WHERE handle = 'coord-f'"); got != 0 {
			t.Errorf("an approval naming an empty role made coord-f")
		}
		w.Check(t)
	})
}
