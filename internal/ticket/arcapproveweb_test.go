package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPersonApprovesPlanOnWeb (arcs plan, section 4; R279, A-F2; guard
// arcs_agent_approve): a person approves a plan on the web. lead, an admin,
// is refused human_only moving an arc out of Plan review from a CLI session
// its personal token started, and the arc stays; on the web it moves.
func TestPersonApprovesPlanOnWeb(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Checkout redesign")
		var tok api.TokenCreateOut
		w.lead.Call("token.create", nil, body{"label": "laptop CLI", "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
			"expires_in_days": 30}).WantStatus(t, http.StatusCreated).JSON(t, &tok)
		var ss api.SessionStartOut
		w.Token(tok.PersonalToken).From("10.9.0.10").Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "owner"},
			"install_id": clock.Secret(16), "host_label": "laptop", "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &ss)
		v := w.get(w.lead, arc, nil).Ticket.Version
		w.Token(ss.SessionToken).From("10.9.0.10").Call("ticket.transition", apitest.P{"key": arc}, body{"to": "building", "expected_version": v}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.wantUnchanged(arc, v)
		w.lead.Call("ticket.transition", apitest.P{"key": arc}, body{"to": "building", "expected_version": v}).WantStatus(t, http.StatusOK)
	})
}
