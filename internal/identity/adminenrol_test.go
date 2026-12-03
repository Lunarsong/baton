package identity_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAdminAgentEnrolmentReach (admin agents review, ruling 1): an agent
// that holds Admin in PA and PB, by a session and a connection token that
// list PA alone, neither approves nor denies a request to enrol in PB
// alone, which stays pending; a request in PA it denies.
func TestAdminAgentEnrolmentReach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		adm := w.Agent("adm-1", "box-a", "implementer")
		w.Agent("adm-1", "box-b", "implementer", apitest.OnWorkspaces(apitest.PB))
		for _, ws := range []string{apitest.PA, apitest.PB} {
			lead.Call("member.update", apitest.P{"ws": ws, "handle": "adm-1"}, body{"expected_version": 1, "access": "admin"}).WantSuccess(t)
		}
		d := newDevice(41, "box-n")
		ask(t, w, d, askBody(d, "new-1", true, map[string]string{apitest.PB: "implementer"}))
		v := card(t, lead, d.out.Request.ID)
		for i, c := range []*apitest.Client{adm, adm.Connection()} {
			for op, r := range map[string]*apitest.Response{
				"enrolment.approve": c.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID},
					body{"expected_version": v.Version, "user_code": d.out.UserCode, "confirm": allTicks}),
				"enrolment.deny": c.Call("enrolment.deny", apitest.P{"id": d.out.Request.ID}, body{"reason": "Not one of ours"}),
			} {
				if r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
					t.Errorf("credential %d, %s: %d %s, want 403 or 404", i, op, r.Status, r.Body)
				}
			}
		}
		if v := card(t, lead, d.out.Request.ID); v.State != "pending" {
			t.Fatalf("the PB request is %s after the refusals, want pending", v.State)
		}
		pa := newDevice(42, "box-m")
		ask(t, w, pa, askBody(pa, "new-2", true, map[string]string{apitest.PA: "implementer"}))
		adm.Call("enrolment.deny", apitest.P{"id": pa.out.Request.ID}, body{"reason": "Not one of ours"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}
