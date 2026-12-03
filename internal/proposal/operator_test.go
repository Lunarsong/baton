package proposal_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestOperatorReadsAndDeniesAnyProposal (ruling R88): an operator in a web
// session lists, reads and denies any proposal in any workspace, a member
// there or not, since operators act at instance level. ops, an operator
// who is a member of no workspace, lists PA's config proposal and
// coord-1's agent.create proposal, reads the first whole, and denies
// it; the denial names ops, and audit verify passes. Approving is the
// operation itself, whose access is unchanged: ops's approval of PA's
// config change is the 404 of a workspace it is no member of, and changes
// nothing. A human who is neither an operator nor a member of PA, and ops
// once its operator flag is taken away, list none and get the 404 of an
// unknown proposal from proposal.get and proposal.deny. Guard
// operator_proposals (core's).
func TestOperatorReadsAndDeniesAnyProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ops := w.Human("ops", apitest.Member) // a member of no workspace
		setOperator := func(on bool) {
			t.Helper()
			var p api.PersonGetOut
			w.lead.Call("person.get", apitest.P{"handle": "ops"}, nil).WantStatus(t, http.StatusOK).JSON(t, &p)
			w.lead.Call("person.update", apitest.P{"handle": "ops"}, body{"expected_version": p.Person.Version, "operator": on}).
				WantStatus(t, http.StatusOK)
		}
		setOperator(true)
		outsider := w.Human("pat", apitest.Admin, apitest.PB) // PB's admin, no operator

		cfg, v := w.labelsConfig(apitest.PA, "design")
		k1 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		k2 := w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "coord-2"})
		keys := func(c *apitest.Client) []string {
			t.Helper()
			var list api.ProposalListOut
			c.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			var out []string
			for _, r := range list.Proposals {
				out = append(out, r.Key)
			}
			if list.Total != len(out) {
				t.Fatalf("%s's list: total %d, %d rows", c.Handle, list.Total, len(out))
			}
			return out
		}
		shut := func(c *apitest.Client) {
			t.Helper()
			if got := keys(c); len(got) != 0 {
				t.Fatalf("%s lists %v", c.Handle, got)
			}
			c.Call("proposal.get", apitest.P{"key": k1}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			c.Call("proposal.deny", apitest.P{"key": k1}, body{"reason": "No"}).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		}

		// ops lists and reads both, though a member of neither's workspace.
		if got := keys(ops); !slices.Equal(got, []string{k1, k2}) {
			t.Fatalf("ops lists %v, want %s and %s", got, k1, k2)
		}
		if p := w.get(ops, k1); p.Operation != "config.change" || p.State != "pending" || p.Proposed.By.Handle != "coord-1" || len(p.Diff) == 0 {
			t.Fatalf("ops reads %s: %+v", k1, p)
		}
		w.get(ops, k2)
		shut(outsider)

		// Reading and denying are not approving: config.change keeps its own
		// access, so ops's approval is refused and changes nothing.
		ops.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(k1)).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		if _, now := w.config(apitest.PA); now != v {
			t.Fatalf("PA's config moved to version %d", now)
		}

		ops.Call("proposal.deny", apitest.P{"key": k1}, body{"reason": "Not before the release"}).WantStatus(t, http.StatusOK)
		if p := w.get(w.coord, k1); p.State != "denied" || p.DenyReason != "Not before the release" || p.Decided == nil || p.Decided.By.Handle != "ops" {
			t.Fatalf("%s after ops's denial: %+v", k1, p)
		}
		if p := w.get(w.lead, k2); p.State != "pending" {
			t.Fatalf("%s is %s", k2, p.State)
		}

		// Without the operator flag, ops is shut out again.
		setOperator(false)
		shut(ops)
		w.Check(t)
	})
}

// TestArchivedWorkspaceProposals (R367, BAT-134): an archived workspace's
// proposals leave proposal.list, as they leave needs.get; an operator in a
// web session reads them with archived=true, and anyone else's archived
// list is empty; restoring the workspace brings them back. Guard
// workspace_archived_hidden.
func TestArchivedWorkspaceProposals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coordB := w.Agent("coord-b", "box-b", "coordinator", apitest.OnWorkspaces(apitest.PB), apitest.WithScopes("read", "write", "propose"))
		ada := w.Human("ada", apitest.Admin, apitest.PA, apitest.PB)
		cfgA, vA := w.labelsConfig(apitest.PA, "design")
		inPA := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": vA, "config": cfgA})
		cfgB, vB := w.labelsConfig(apitest.PB, "design")
		inPB := w.proposed(coordB, apitest.PB, "config.change", nil, body{"expected_version": vB, "config": cfgB})
		keys := func(c *apitest.Client, archived bool) []string {
			t.Helper()
			q := apitest.P{}
			if archived {
				q["archived"] = "true"
			}
			var list api.ProposalListOut
			c.Call("proposal.list", q, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			out := []string{}
			for _, p := range list.Proposals {
				out = append(out, p.Key)
			}
			if list.Total != len(out) {
				t.Errorf("total %d for %v", list.Total, out)
			}
			return out
		}
		want := func(name string, got []string, keys ...string) {
			t.Helper()
			if !slices.Equal(got, append([]string{}, keys...)) {
				t.Errorf("%s: %v, want %v", name, got, keys)
			}
		}
		want("lead's list before the archive", keys(w.lead, false), inPA, inPB)
		want("ada's list before the archive", keys(ada, false), inPA, inPB)
		want("lead's archived list before the archive", keys(w.lead, true))

		w.lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		want("lead's list", keys(w.lead, false), inPB)
		want("ada's list", keys(ada, false), inPB)
		want("lead's archived list", keys(w.lead, true), inPA)
		want("ada's archived list", keys(ada, true))
		want("coord-b's archived list", keys(coordB, true))

		w.lead.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		want("lead's list after the restore", keys(w.lead, false), inPA, inPB)
		want("ada's list after the restore", keys(ada, false), inPA, inPB)
		want("lead's archived list after the restore", keys(w.lead, true))
		w.Check(t)
	})
}
