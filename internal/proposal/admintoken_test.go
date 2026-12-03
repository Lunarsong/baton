package proposal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// adminInPB gives lead-coord, already a member of PB, Admin there.
func (w *coordWorld) adminInPB() {
	w.t.Helper()
	var m api.MemberGetOut
	w.lead.Call("member.get", apitest.P{"ws": apitest.PB, "handle": "lead-coord"}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &m)
	w.lead.Call("member.update", apitest.P{"ws": apitest.PB, "handle": "lead-coord"},
		body{"expected_version": m.Member.Version, "access": "admin"}).WantSuccess(w.t)
}

// refused fails unless r is a 403 or a 404.
func refused(t *testing.T, what string, r *apitest.Response) {
	t.Helper()
	if r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
		t.Errorf("%s: %d %s, want 403 or 404", what, r.Status, r.Body)
	}
}

// TestAdminAgentTokenLimit (admin agents review, ruling 1): an agent that
// holds Admin in PA and PB, by a session and a connection token that list
// PA alone, administers nothing of PB's: it neither changes a PB-only
// connection's scopes, nor reissues its code or revokes it, nor makes a
// grant for PB; each refusal leaves the rows as they were. Its token's PA
// work still passes.
func TestAdminAgentTokenLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		pb := w.Agent("lead-coord", "box-d", "coordinator", apitest.OnWorkspaces(apitest.PB))
		var fresh api.ConnectionAddOut
		w.lead.Call("connection.add", apitest.P{"handle": "lead-coord"}, body{"host_label": "box-e", "workspaces": []string{apitest.PB},
			"scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &fresh)
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)
		w.adminInPB()
		grants := w.count("SELECT COUNT(*) FROM provisioning_grant")
		pbEvents := func() int64 {
			return w.count("SELECT COUNT(*) FROM event WHERE type IN ('connection.updated', 'connection.revoked', 'credential.issued') AND object_id IN (?, ?)", pb.ConnectionID, fresh.Connection.ID)
		}
		events := pbEvents()
		for i, c := range []*apitest.Client{w.lc, w.lc.Connection()} {
			refused(t, "connection.update", c.Call("connection.update", apitest.P{"id": pb.ConnectionID},
				body{"expected_version": 1, "scopes": []string{"read", "write", "claim"}}))
			refused(t, "grant.create", c.Call("grant.create", nil, body{"idempotency_key": w.key("grant-pb"), "grantee": "coord-1",
				"workspaces": []string{apitest.PB}, "scopes": []string{"read"}, "max_count": 1, "expires_in_days": 1}))
			refused(t, "connection.reissue_code", c.Call("connection.reissue_code", apitest.P{"handle": "lead-coord", "id": fresh.Connection.ID}, body{}))
			refused(t, "connection.revoke", c.Call("connection.revoke", apitest.P{"handle": "lead-coord", "id": fresh.Connection.ID},
				body{"reason": "Moved to another box."}))
			c.Call("connection.update", apitest.P{"id": w.impl.ConnectionID},
				body{"expected_version": w.connVersion(w.impl.ConnectionID), "scopes": [][]string{{"read", "write", "claim"}, {"read", "write"}}[i]}).WantStatus(t, http.StatusOK)
		}
		if n := w.count("SELECT COUNT(*) FROM provisioning_grant"); n != grants {
			t.Fatalf("%d grants after the refusals, want %d", n, grants)
		}
		if n := pbEvents(); n != events {
			t.Fatalf("%d events on the PB-only connections after the refusals, want %d", n, events)
		}
		w.lead.Call("connection.update", apitest.P{"id": pb.ConnectionID}, body{"expected_version": w.connVersion(pb.ConnectionID), "scopes": []string{"read", "write", "claim"}}).
			WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAdminAgentNullWorkspaces (admin agents review, ruling 1): an agent
// whose credentials store their workspace list as null reaches no
// workspace's Admin: config.change in PA, where it holds Admin, is 403
// human_only by its session and its connection token.
func TestAdminAgentNullWorkspaces(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)
		ctx, db := context.Background(), w.Store().W
		set := func(ws, kind string) {
			if _, err := db.ExecContext(ctx, "UPDATE credential SET workspaces = ? WHERE connection_id = ? AND kind = ?", ws, w.lc.ConnectionID, kind); err != nil {
				t.Fatal(err)
			}
		}
		was := map[string]string{}
		for _, kind := range []string{"session_token", "connection_token"} {
			var ws string
			if err := db.QueryRowContext(ctx, "SELECT workspaces FROM credential WHERE connection_id = ? AND kind = ?", w.lc.ConnectionID, kind).Scan(&ws); err != nil {
				t.Fatal(err)
			}
			was[kind] = ws
			set("null", kind)
		}
		cfg, v := w.config(apitest.PA)
		for _, c := range []*apitest.Client{w.lc, w.lc.Connection()} {
			c.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).
				WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		for kind, ws := range was {
			set(ws, kind)
		}
		w.Check(t)
	})
}

// TestAdminAgentNeedsWriteScope (admin agents review, ruling 3): an agent
// holding Admin whose connection holds read alone makes no admin write, by
// its session or its connection token: each is 403 scope_missing naming
// write. With write it makes them.
func TestAdminAgentNeedsWriteScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		ro := w.Agent("ro-1", "box-r", "implementer", apitest.WithScopes("read"))
		w.giveAdmin(w.lead, "ro-1").WantSuccess(t)
		for _, c := range []*apitest.Client{ro, ro.Connection()} {
			cfg, v := w.config(apitest.PA)
			for _, r := range []*apitest.Response{
				c.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}),
				c.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": 1, "access": "admin"}),
				c.Call("grant.create", nil, body{"grantee": "coord-1", "workspaces": []string{apitest.PA}, "scopes": []string{"read"},
					"max_count": 1, "expires_in_days": 1}),
				c.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "chore"}, body{"target_kind": "ticket", "target": "task",
					"fields": []any{}, "sections": []any{}}),
			} {
				if p := r.WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing); !strings.Contains(p.Detail, "write") {
					t.Fatalf("scope_missing %q does not name write", p.Detail)
				}
			}
		}
		cfg, v := w.config(apitest.PA)
		w.lc.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)
		w.lc.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAdminAgentSpanningProposal (admin agents review, ruling 4): an agent
// holding Admin in PA alone neither reads, denies nor approves a proposal that spans
// PB, a connection.update of a connection listing PA and PB, as a person
// admin of PA alone may not approve it; one of a PA-only connection it
// reads and denies. proposal.get takes a session, not a connection token.
func TestAdminAgentSpanningProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		both := w.Agent("span-1", "box-s", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)
		upd := func(handle, id string) string {
			return w.proposed(w.coord, apitest.PA, "connection.update", map[string]string{"handle": handle, "id": id},
				body{"expected_version": 1, "scopes": []string{"read", "write", "decide"}})
		}
		span, own := upd("span-1", both.ConnectionID), upd("impl-1", w.impl.ConnectionID)
		refused(t, "proposal.get "+span, w.lc.Call("proposal.get", apitest.P{"key": span}, nil))
		w.lc.Call("proposal.get", apitest.P{"key": own}, nil).WantStatus(t, http.StatusOK)
		refused(t, "proposal.deny "+span, w.lc.Call("proposal.deny", apitest.P{"key": span}, body{"reason": "Not now."}))
		refused(t, "approving "+span, w.lc.Call("connection.update", apitest.P{"id": both.ConnectionID}, w.approval(span)))
		if s := w.state(span); s != "pending" {
			t.Fatalf("%s is %s after the refused deny, want pending", span, s)
		}
		w.lc.Call("proposal.deny", apitest.P{"key": own}, body{"reason": "Not now."}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAdminAgentCredentialReachesPB (admin agents review, ruling 5): an
// agent holding Admin in PA, by a session and a connection token that
// list PA and PB, is a member of PB without Admin: an admin operation
// there is 403 human_only naming PB, not the 404 of an unknown workspace.
func TestAdminAgentCredentialReachesPB(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		adm := w.Agent("wide-1", "box-w", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		w.giveAdmin(w.lead, "wide-1").WantSuccess(t)
		for _, c := range []*apitest.Client{adm, adm.Connection()} {
			cfg, v := w.config(apitest.PB)
			for _, r := range []*apitest.Response{
				c.Call("config.change", apitest.P{"ws": apitest.PB}, body{"expected_version": v, "config": cfg}),
				c.Call("member.update", apitest.P{"ws": apitest.PB, "handle": "wide-1"}, body{"expected_version": 1, "access": "admin"}),
			} {
				if p := r.WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly); !strings.Contains(p.Detail, "in "+apitest.PB) {
					t.Fatalf("human_only %q does not name %s", p.Detail, apitest.PB)
				}
			}
		}
		w.Check(t)
	})
}

// TestAdminFirstGrant (guard admin_first_grant): no proposal gives an agent
// Admin, by member.update or member.add; a person gives it on the web.
func TestAdminFirstGrant(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.propose(w.coord, apitest.PA, "member.update", map[string]string{"handle": "impl-1"}, body{"expected_version": 1, "access": "admin"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		w.propose(w.coord, apitest.PA, "member.add", nil, body{"handle": "lead-coord", "access": "admin"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
			t.Fatalf("%d proposals stored", n)
		}
		w.giveAdmin(w.lead, "impl-1").WantSuccess(t)
		w.Check(t)
	})
}

// floorBatchIn approves config.change proposals of one workspace as a
// batch. No operation offers one (TestFloorLoweringNeverBatched), so the
// test declares it once the server is up, unrouted, and runs it through
// core, to reach the rule in proposal's Consume.
type floorBatchIn struct {
	Body floorBatchBody
}

type floorBatchBody struct {
	IdempotencyKey string                 `json:"idempotency_key" lint:"identifier" maxLength:"125"`
	Workspace      string                 `json:"workspace" lint:"identifier"`
	Items          []api.ConfigChangeBody `json:"items" minItems:"1" maxItems:"50"`
}

func (in *floorBatchIn) BatchItems() []registry.BatchItem {
	out := make([]registry.BatchItem, len(in.Body.Items))
	for i, b := range in.Body.Items {
		out[i] = registry.BatchItem{Key: b.Proposal, In: &api.ConfigChangeIn{WS: in.Body.Workspace, Body: b}}
	}
	return out
}

// TestFloorLoweringBatchRefused (R444, BAT-D48 B; guard admin_floor_batch):
// a proposal that lowers the floor, approved by an agent holding Admin as
// a batch's item, is refused, 400 naming the batch, and stays pending;
// approved alone, it passes.
func TestFloorLoweringBatchRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, _ := newAdminWorld(t, engine)
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)
		cfg, v := w.config(apitest.PA)
		for _, tr := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			if tr := tr.(map[string]any); tr["to"] == "awaiting-approval" {
				delete(tr["guards"].(map[string]any), "human_only")
			}
		}
		var out api.ProposalCreateOut
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "config.change",
			"body": body{"expected_version": v, "config": cfg}, "reason": "Agents triage the backlog now."}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		key := out.Proposal.Key
		approval := w.approval(key)
		raw, err := json.Marshal(approval)
		if err != nil {
			t.Fatal(err)
		}
		var item api.ConfigChangeBody
		if err := json.Unmarshal(raw, &item); err != nil {
			t.Fatal(err)
		}
		item.IdempotencyKey = ""

		w.App.Registry.Declare(registry.Spec{Name: "test.config_change_batch", Method: http.MethodPost, Path: "/v1/test-config-changes",
			Summary: "Approve config.change proposals in a batch",
			Creds:   registry.AgentSession | registry.Connection, Access: registry.Writer, Scope: registry.Write,
			Batch: "config.change", Key: registry.KeyRequired, In: floorBatchIn{}, Out: registry.BatchReply{},
			Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeValidationFailed, problem.CodeScopeMissing,
				problem.CodeAccessRequired}})
		rep, err := w.App.Deps.Core.Execute(context.Background(), "test.config_change_batch",
			core.CredentialInput{Method: http.MethodPost, Bearer: w.lc.Secret(), Addr: netip.MustParseAddr(w.lc.Addr)},
			&floorBatchIn{Body: floorBatchBody{IdempotencyKey: w.key("batch"), Workspace: apitest.PA, Items: []api.ConfigChangeBody{item}}})
		if err != nil {
			t.Fatalf("the batch: %v", err)
		}
		var res registry.BatchReply
		if err := json.Unmarshal(rep.Body, &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Results) != 1 || res.Results[0].Status != http.StatusBadRequest || res.Results[0].Problem == nil ||
			!strings.Contains(res.Results[0].Problem.Detail, "never in a batch") {
			t.Fatalf("the batch's results %s, want 400 naming the batch", rep.Body)
		}
		if s := w.state(key); s != "pending" {
			t.Fatalf("%s is %s after the batch, want pending", key, s)
		}
		w.lc.Call("config.change", apitest.P{"ws": apitest.PA}, approval).WantStatus(t, http.StatusOK)
		if _, now := w.config(apitest.PA); now != v+1 {
			t.Fatalf("the config is at version %d after the approval alone, want %d", now, v+1)
		}
		w.Check(t)
	})
}
