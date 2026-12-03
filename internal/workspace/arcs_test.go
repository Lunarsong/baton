package workspace_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcsPermissionAdminOnly (arcs plan, sections 2 and 4; BAT-D40;
// AC-G7): an admin gives or removes a person's arcs permission through
// member.update, none, propose or edit; anyone else is refused, the edit
// level included. Member rows carry the level a person holds, an admin's
// as edit. An agent's level is its connection's, so member.update's arcs
// is refused on an agent's membership.
func TestArcsPermissionAdminOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.Human("bob", apitest.Member, apitest.PA)
		w.Agent("impl-1", "box-a", "implementer")
		update := func(c *apitest.Client, handle string, version int64, level string) *apitest.Response {
			return c.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, map[string]any{"expected_version": version, "arcs": level})
		}
		level := func(handle string) string {
			var g api.MemberGetOut
			lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return g.Member.Arcs
		}
		update(ann, "bob", 1, "edit").WantStatus(t, http.StatusForbidden)
		if got := level("lead"); got != "edit" {
			t.Errorf("an admin's level: %q, want edit", got)
		}
		update(lead, "ann", 1, "edit").WantStatus(t, http.StatusOK)
		if got := level("ann"); got != "edit" {
			t.Errorf("ann after edit: %q", got)
		}
		update(ann, "bob", 1, "propose").WantStatus(t, http.StatusForbidden)
		update(lead, "bob", 1, "propose").WantStatus(t, http.StatusOK)
		var ml api.MemberListOut
		lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		rows := map[string]string{}
		for _, m := range ml.Members {
			rows[m.Handle] = m.Arcs
		}
		if rows["ann"] != "edit" || rows["bob"] != "propose" || rows["lead"] != "edit" || rows["impl-1"] != "" {
			t.Errorf("member.list's levels: %v", rows)
		}
		// The same level again records nothing; none removes it.
		var same api.MemberUpdateOut
		update(lead, "bob", 2, "propose").WantStatus(t, http.StatusOK).JSON(t, &same)
		if same.Member.Version != 2 {
			t.Errorf("the same level: %+v", same)
		}
		// An admin's row shows edit: that "edit" resent over the stored ""
		// records nothing.
		var admin api.MemberUpdateOut
		update(lead, "lead", 1, "edit").WantStatus(t, http.StatusOK).JSON(t, &admin)
		if admin.Member.Version != 1 {
			t.Errorf("an admin's resent edit: %+v", admin)
		}
		update(lead, "bob", 2, "none").WantStatus(t, http.StatusOK)
		if got := level("bob"); got != "" {
			t.Errorf("bob after none: %q", got)
		}
		p := update(lead, "impl-1", 1, "edit").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "arcs" {
			t.Errorf("an agent's membership: refused on %q, want arcs", p.Field)
		}
	})
}

// TestViewerHoldsNoArcs (R279's A-F5, R282; guard viewer_arcs): a viewer
// holds no arcs permission. member.update refuses a level for vic, a
// viewer, and for bob, at propose, made a viewer with a level; each
// refusal is on arcs and changes nothing. Making bob a viewer clears his
// level, and member.updated records access viewer and arcs none, with
// member and propose as they were.
func TestViewerHoldsNoArcs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		w.Human("vic", apitest.Viewer, apitest.PA)
		w.Human("bob", apitest.Member, apitest.PA)
		update := func(handle string, b map[string]any) *apitest.Response {
			return lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, b)
		}
		member := func(handle string) api.MemberView {
			var g api.MemberGetOut
			lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return g.Member
		}
		for _, level := range []string{"propose", "edit"} {
			p := update("vic", map[string]any{"expected_version": 1, "arcs": level}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "arcs" {
				t.Errorf("a viewer given %s: refused on %q, want arcs", level, p.Field)
			}
		}
		update("bob", map[string]any{"expected_version": 1, "arcs": "propose"}).WantStatus(t, http.StatusOK)
		p := update("bob", map[string]any{"expected_version": 2, "access": "viewer", "arcs": "propose"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "arcs" {
			t.Errorf("bob made a viewer with arcs propose: refused on %q, want arcs", p.Field)
		}
		if m := member("bob"); m.Access != "member" || m.Arcs != "propose" || member("vic").Arcs != "" {
			t.Errorf("a refusal changed bob (%s, arcs %q) or vic (arcs %q)", m.Access, m.Arcs, member("vic").Arcs)
		}
		var up api.MemberUpdateOut
		update("bob", map[string]any{"expected_version": 2, "access": "viewer"}).WantStatus(t, http.StatusOK).JSON(t, &up)
		if m := member("bob"); m.Access != "viewer" || m.Arcs != "" {
			t.Errorf("bob made a viewer: %s, arcs %q, want viewer and none", m.Access, m.Arcs)
		}
		evs := events(t, w, wsID(t, w, apitest.PA), up.EventSeq-1)
		if len(evs) != 1 || evs[0].Type != "member.updated" {
			t.Fatalf("bob made a viewer: events %+v, want one member.updated", evs)
		}
		was, _ := evs[0].Payload["was"].(map[string]any)
		if _, held := evs[0].Payload["arcs"]; held || evs[0].Payload["access"] != "viewer" || was["access"] != "member" || was["arcs"] != "propose" {
			t.Errorf("member.updated records %+v, want access viewer, arcs none, was member at propose", evs[0].Payload)
		}
	})
}
