package proposal_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMayApprove (R281): proposal.get and proposal.list say whether their
// caller may approve each proposal, by the rule the approval runs. coord-1
// proposes in PA impl-1's connection at arcs, and its own without write.
// ops, an operator who is a member of no workspace, reads may_approve
// false on the first, which changes an arcs level that only an admin of
// PA gives (arcsAdmin), and true on the second, which an operator's reach
// approves; lead, PA's admin, reads true on both. Each approval then
// agrees: ops's of the first is refused access_required, lead's applies,
// and ops's of the second applies.
func TestMayApprove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ops := w.Human("ops", apitest.Member) // a member of no workspace
		var p api.PersonGetOut
		w.lead.Call("person.get", apitest.P{"handle": "ops"}, nil).WantStatus(t, http.StatusOK).JSON(t, &p)
		w.lead.Call("person.update", apitest.P{"handle": "ops"}, body{"expected_version": p.Person.Version, "operator": true}).
			WantStatus(t, http.StatusOK)
		conn := func(handle string) api.ConnectionGetOut {
			t.Helper()
			id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = ?", handle)
			var mg api.ConnectionGetOut
			w.lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
			return mg
		}
		impl, coord := conn("impl-1"), conn("coord-1")
		arcs := w.proposed(w.coord, apitest.PA, "connection.update", map[string]string{"handle": "impl-1", "id": impl.Connection.ID},
			body{"expected_version": impl.Connection.Version, "scopes": append(append([]string{}, impl.Connection.Scopes...), "arcs")})
		narrow := w.proposed(w.coord, apitest.PA, "connection.update", map[string]string{"handle": "coord-1", "id": coord.Connection.ID},
			body{"expected_version": coord.Connection.Version, "scopes": []string{"read", "propose"}})

		// may reads may_approve as c sees it on proposal.get and on its
		// proposal.list row, which must agree.
		may := func(c *apitest.Client, key string) bool {
			t.Helper()
			var g struct {
				Proposal struct {
					MayApprove bool `json:"may_approve"`
				} `json:"proposal"`
			}
			c.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			var l struct {
				Proposals []struct {
					Key        string `json:"key"`
					MayApprove bool   `json:"may_approve"`
				} `json:"proposals"`
			}
			c.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
			for _, r := range l.Proposals {
				if r.Key == key {
					if r.MayApprove != g.Proposal.MayApprove {
						t.Errorf("%s's %s: proposal.get says may_approve %v, its proposal.list row %v", c.Handle, key, g.Proposal.MayApprove, r.MayApprove)
					}
					return g.Proposal.MayApprove
				}
			}
			t.Fatalf("%s's proposal.list has no %s", c.Handle, key)
			return false
		}
		for _, c := range []struct {
			who  *apitest.Client
			key  string
			want bool
		}{{ops, arcs, false}, {ops, narrow, true}, {w.lead, arcs, true}, {w.lead, narrow, true}} {
			if got := may(c.who, c.key); got != c.want {
				t.Errorf("%s reads may_approve %v on %s, want %v", c.who.Handle, got, c.key, c.want)
			}
		}

		approve := func(c *apitest.Client, key string) *apitest.Response {
			t.Helper()
			b := w.approval(key)
			if key == arcs {
				b["confirm"] = []string{"arcs"}
			}
			return c.Call("connection.update", w.params(key), b)
		}
		approve(ops, arcs).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		approve(w.lead, arcs).WantStatus(t, http.StatusOK)
		approve(ops, narrow).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestWhoCanApproveArcs (R281): a refused deny's who_can names nobody the
// approval would refuse. coord-1 proposes in PA impl-2's connection, on PA
// and PB, at arcs. lead, an operator and PA's admin but not PB's, may not
// approve it (arcsAdmin), and ann, the admin of both, may. pat, a member
// of PA, may not read it, so its deny answers the 404 of an unknown key
// (R251, for every kind of proposal), with no who_can; five admins of PA
// alone, whose handles come before ann's, stand beside lead.
func TestWhoCanApproveArcs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ann := w.Human("ann", apitest.Admin, apitest.PA, apitest.PB)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		for _, h := range []string{"adm-1", "adm-2", "adm-3", "adm-4", "adm-5"} {
			w.Human(h, apitest.Admin, apitest.PA)
		}
		w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		ann.Call("member.update", apitest.P{"ws": apitest.PB, "handle": apitest.LeadHandle},
			body{"expected_version": 1, "access": "member"}).WantStatus(t, http.StatusOK)
		id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = ?", "impl-2")
		var mg api.ConnectionGetOut
		ann.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
		key := w.proposed(w.coord, apitest.PA, "connection.update", map[string]string{"handle": "impl-2", "id": id},
			body{"expected_version": mg.Connection.Version, "scopes": append(append([]string{}, mg.Connection.Scopes...), "arcs")})

		if p := pat.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "No"}).WantProblem(t, http.StatusNotFound, problem.CodeNotFound); p.WhoCan != nil {
			t.Errorf("pat's deny of a proposal pat may not read names who_can %+v; want none (R251)", p.WhoCan)
		}
		b := w.approval(key)
		b["confirm"] = []string{"arcs"}
		w.lead.Call("connection.update", w.params(key), b).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
	})
}

// TestOwedProposalsMayApprove (R281): needs.get's Approve rows agree with
// may_approve, so its counts, the digest and owed_by_me never count a
// proposal its reader may not approve. coord-1 proposes in PA impl-2's
// connection, on PA and PB, at arcs. dan, PA's admin only, and lead, PA's
// admin and an operator, may not approve it (arcsAdmin): neither has an
// Approve row or count for it. ann, the admin of both, has both.
func TestOwedProposalsMayApprove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ann := w.Human("ann", apitest.Admin, apitest.PA, apitest.PB)
		dan := w.Human("dan", apitest.Admin, apitest.PA)
		w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		ann.Call("member.update", apitest.P{"ws": apitest.PB, "handle": apitest.LeadHandle},
			body{"expected_version": 1, "access": "member"}).WantStatus(t, http.StatusOK)
		id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = ?", "impl-2")
		var mg api.ConnectionGetOut
		ann.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
		key := w.proposed(w.coord, apitest.PA, "connection.update", map[string]string{"handle": "impl-2", "id": id},
			body{"expected_version": mg.Connection.Version, "scopes": append(append([]string{}, mg.Connection.Scopes...), "arcs")})

		for _, c := range []struct {
			who  *apitest.Client
			want bool
		}{{ann, true}, {dan, false}, {w.lead, false}} {
			r := c.who.CallQuery("needs.get", nil, url.Values{}, nil).WantStatus(t, http.StatusOK)
			var out api.NeedsGetOut
			r.JSON(t, &out)
			if got := strings.Contains(string(r.Body), key); got != c.want || (out.Counts.Approve > 0) != c.want {
				t.Errorf("%s's needs.get: row for %s %v and approve count %d, want the row and a count %v", c.who.Handle, key, got, out.Counts.Approve, c.want)
			}
		}

		// An agent.create is an operator's to approve: lead, an operator, has its row; dan, an admin, does not.
		k2 := w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "coord-2"})
		for who, want := range map[*apitest.Client]bool{w.lead: true, dan: false} {
			if got := strings.Contains(string(who.CallQuery("needs.get", nil, url.Values{}, nil).WantStatus(t, http.StatusOK).Body), k2); got != want {
				t.Errorf("%s's needs.get: row for %s, an agent.create, %v, want %v", who.Handle, k2, got, want)
			}
		}
		// Nor does dan approve it, though an admin makes an agent for their own workspace (BAT-D140 A).
		if r := dan.Call("agent.create", nil, w.approval(k2)); r.Status < 400 || w.count("SELECT COUNT(*) FROM actor WHERE handle = 'coord-2'") != 0 {
			t.Errorf("dan's approval of %s: %d %s", k2, r.Status, r.Body)
		}
	})
}
