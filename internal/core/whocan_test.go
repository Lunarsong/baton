package core_test

import (
	"slices"
	"testing"

	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWhoCanOperatorNamesAdmins (R276; guard whocan_operator_admins): a
// refusal's who_can names a workspace's members only to a member of it,
// and to an operator outside it the workspace's admins alone, by handle,
// whatever the operator's credential: an operator administers the whole
// server, and is told whom to ask. lead, an operator, leaves PB, whose
// admin is adm and whose agent is impl.
func TestWhoCanOperatorNamesAdmins(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newSfx(t, eng)
		f.exec("DELETE FROM membership WHERE workspace_id = 2 AND actor_id = 'p_lead'")
		human := func(handle, cred string, operator bool) *core.Actor {
			return &core.Actor{ID: "p_" + handle, Handle: handle, Kind: core.KindHuman, Cred: cred, Operator: operator}
		}
		lead, adm, dev := human("lead", core.CredWebSession, true), human("adm", core.CredWebSession, false), human("dev", core.CredWebSession, false)
		arcsAdmin := core.WhoCanQuery{Workspace: 2, Kind: core.KindHuman, Access: []string{"admin"}, Credential: core.CredWebSession}
		for _, c := range []struct {
			name   string
			caller *core.Actor
			q      core.WhoCanQuery
			want   []string
		}{
			{"an operator outside PB: its admins alone", lead, core.WhoCanQuery{Workspace: 2}, []string{"adm"}},
			{"an operator outside PB, as arcsAdmin asks", lead, arcsAdmin, []string{"adm"}},
			{"an operator's session token outside PB", human("lead", core.CredSessionToken, true), arcsAdmin, []string{"adm"}},
			{"an operator outside PB, a rule no admin passes", lead, core.WhoCanQuery{Workspace: 2, Kind: core.KindAgent}, []string{}},
			{"a member of PB: everyone who passes", adm, core.WhoCanQuery{Workspace: 2}, []string{"adm", "impl"}},
			{"a person outside PB: nobody", dev, core.WhoCanQuery{Workspace: 2}, []string{}},
		} {
			if who := f.e.WhoCan(ctx, f.st.R, c.caller, c.q); !slices.Equal(who.Actors, c.want) {
				t.Errorf("%s: who_can.actors %v, want %v", c.name, who.Actors, c.want)
			}
		}
	})
}
