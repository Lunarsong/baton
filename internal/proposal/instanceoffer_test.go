package proposal_test

import (
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestInstanceProposalNotOffered (guard coord_instance_offer): an agent
// holding Admin is offered no approval that its own approval refuses. For
// each operation of the instance an agent may propose, proposal.get and
// proposal.list say no may_approve and needs.get lists no Approve row,
// whoever proposed it and whether or not the Admin agent holds the arcs
// permission's approve; the approval is human_only, and the deny, which it
// may still make of an operation it may call itself, denies it. An
// operation of its workspace stays offered, and its approval passes.
func TestInstanceProposalNotOffered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		arcs := w.Agent("ops-bot", "box-o", "coordinator", apitest.WithScopes("read", "write", "propose", "arcs_approve"))
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)
		w.giveAdmin(w.lead, "ops-bot").WantSuccess(t)
		impl := map[string]string{"handle": "impl-1", "id": w.impl.ConnectionID}
		created := 0
		cases := map[string]func(by *apitest.Client) (map[string]string, body){
			"agent.create": func(*apitest.Client) (map[string]string, body) {
				created++
				return nil, body{"handle": fmt.Sprintf("helper-%d", created)}
			},
			"workspace.create": func(*apitest.Client) (map[string]string, body) {
				created++
				return nil, newSpace(fmt.Sprintf("NEW%d", created), "New port", apitest.LeadHandle)
			},
			"connection.add": func(by *apitest.Client) (map[string]string, body) {
				return map[string]string{"handle": by.Handle}, body{"host_label": "box-new", "workspaces": []string{apitest.PA},
					"scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle}
			},
			"connection.update": func(*apitest.Client) (map[string]string, body) {
				return impl, body{"expected_version": w.connVersion(w.impl.ConnectionID), "scopes": []string{"read"}}
			},
			"connection.revoke": func(*apitest.Client) (map[string]string, body) {
				return impl, body{"reason": "Its box is retired."}
			},
		}
		seen := 0
		for _, spec := range api.Specs() {
			if !spec.Proposable || spec.Stream.Named() {
				continue
			}
			propose := cases[spec.Name]
			if propose == nil {
				t.Errorf("no case for %s, an instance operation an agent may propose", spec.Name)
				continue
			}
			seen++
			for _, adm := range []*apitest.Client{w.lc, arcs} {
				for _, by := range []*apitest.Client{w.coord, adm} {
					params, b := propose(by)
					key := w.proposed(by, apitest.PA, spec.Name, params, b)
					what := adm.Handle + " on " + by.Handle + "'s " + spec.Name
					// An Operator's operation is no Admin agent's to read or
					// deny, but for its own.
					reads := spec.AdminAgentOpens()
					if (reads || by == adm) && w.get(adm, key).MayApprove {
						t.Errorf("%s: proposal.get says may_approve", what)
					}
					var l api.ProposalListOut
					adm.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
					for _, r := range l.Proposals {
						if r.Key == key && r.MayApprove {
							t.Errorf("%s: proposal.list says may_approve", what)
						}
					}
					if w.approves(adm, key) {
						t.Errorf("%s: needs.get lists it in Approve", what)
					}
					adm.Call(spec.Name, w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
					if !reads {
						continue
					}
					adm.Call("proposal.deny", apitest.P{"key": key}, body{"idempotency_key": w.key("deny"), "reason": "Not this quarter."}).
						WantStatus(t, http.StatusOK)
					if s := w.state(key); s != "denied" || !w.marked("proposal.denied") {
						t.Errorf("%s: %s after the deny, or the deny carries no mark; want denied and marked", what, s)
					}
				}
			}
		}
		if seen != len(cases) {
			t.Errorf("%d of the %d cases ran", seen, len(cases))
		}

		var m api.MemberGetOut
		w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &m)
		role := w.proposed(w.coord, apitest.PA, "member.update", map[string]string{"handle": "impl-1"},
			body{"expected_version": m.Member.Version, "roles": []string{"implementer", "tester"}})
		if !w.get(w.lc, role).MayApprove || !w.approves(w.lc, role) {
			t.Fatalf("an operation of its workspace, %s: may_approve %v, an Approve row %v; want both", role, w.get(w.lc, role).MayApprove, w.approves(w.lc, role))
		}
		p := w.params(role)
		p["ws"] = apitest.PA
		w.lc.Call("member.update", p, w.approval(role)).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}
