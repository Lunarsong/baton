package proposal_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// joining is a workspace's body whose proposer joins it with roles.
func joining(key, admin string, roles ...string) body {
	b := newSpace(key, "Space "+key, admin)
	b["join"] = body{"roles": roles}
	return b
}

// joined is an agent's membership of the workspace key and what its
// connection holds: "agent [implementer] true", or "" for no member.
func (w *wsWorld) joined(who *apitest.Client, key string) string {
	w.t.Helper()
	ws := w.count("SELECT COALESCE(MAX(id), -1) FROM workspace WHERE key = ?", key)
	id := w.ActorID(who.Handle)
	if w.count("SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, id) == 0 {
		return ""
	}
	held := w.text("SELECT workspaces FROM connection WHERE id = ?", who.ConnectionID)
	return w.text("SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, id) + " " +
		w.text("SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, id) + " " +
		fmt.Sprint(slices.Contains(strings.Split(strings.Trim(held, "[]"), ","), fmt.Sprint(ws)))
}

// scopes gives who's connection other scopes, on the web.
func (w *wsWorld) scopes(who *apitest.Client, scopes ...string) {
	w.t.Helper()
	v := w.count("SELECT version FROM connection WHERE id = ?", who.ConnectionID)
	w.lead.Call("connection.update", apitest.P{"handle": who.Handle, "id": who.ConnectionID},
		body{"expected_version": v, "scopes": scopes, "confirm": slices.DeleteFunc(slices.Clone(scopes), func(s string) bool {
			return s == "read" || s == "write"
		})}).WantStatus(w.t, http.StatusOK)
}

// TestWorkspaceJoin (BAT-4, BAT-D133 B): a proposal that says so lets its
// proposer into the workspace with the one approval: as an agent member
// under the roles proposed, over the connection it was proposed from, which
// then starts sessions there. The body its approver reads and sends names
// everything that connection holds, filled in by the server. The events
// name the proposal and its proposer, and the approval's own event is still
// workspace.created. A second such proposal, filed before the first was
// approved, is approved too, though the connection's version has moved.
func TestWorkspaceJoin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		all := []string{"arcs_approve", "decide", "propose", "provision", "read", "write"} // in the order a connection keeps them
		bot := w.Agent("bot-1", "box-r", "implementer", apitest.WithScopes(all...))
		key := w.proposed(bot, apitest.PA, "workspace.create", nil, joining("NEW", "ops", "implementer", "reviewer"))
		later := w.proposed(bot, apitest.PA, "workspace.create", nil, joining("NEXT", "ops", "implementer"))
		if w.joined(bot, "NEW") != "" || w.count("SELECT COUNT(*) FROM workspace WHERE key = 'NEW'") != 0 {
			t.Fatal("the proposal made the workspace")
		}
		v := w.get(w.ops, key)
		sent, _ := w.approval(key)["join"].(map[string]any)
		if fmt.Sprint(sent["roles"]) != "[implementer reviewer]" || fmt.Sprint(sent["scopes"]) != fmt.Sprint(all) || len(sent) != 2 {
			t.Errorf("the body names %v, want the roles and %v", sent, all)
		}
		// Its line says it wherever only the line is shown.
		if want := "Create the workspace NEW, Space NEW; bot-1 joins it with " + strings.Join(all, ", ") + " as implementer, reviewer"; v.What != want {
			t.Errorf("the line is %q, want %q", v.What, want)
		}
		if v.WorkspaceFacts == nil || v.WorkspaceFacts.JoinChanged {
			t.Errorf("ops's card: %+v, want the join unchanged", v.WorkspaceFacts)
		}
		// Nothing about the join may differ from what was read.
		for field, val := range map[string][]string{"roles": {"implementer"}, "scopes": {"read"}} {
			other := w.approval(key)
			other["join"].(map[string]any)[field] = val
			w.ops.Call("workspace.create", nil, other).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		}
		none := w.approval(key)
		delete(none, "join")
		w.ops.Call("workspace.create", nil, none).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)

		w.ops.Call("workspace.create", nil, w.approval(key)).WantStatus(t, http.StatusCreated)
		if got := w.joined(bot, "NEW"); got != `agent ["implementer","reviewer"] true` {
			t.Errorf("bot-1 in NEW: %q", got)
		}
		ws, id := w.count("SELECT id FROM workspace WHERE key = 'NEW'"), w.ActorID("bot-1")
		for _, e := range []struct {
			stream int64
			typ    string
		}{{0, "connection.updated"}, {ws, "member.added"}} {
			var got struct {
				Proposal   string   `json:"proposal"`
				ProposedBy string   `json:"proposed_by"`
				Handle     string   `json:"handle"`
				Added      []string `json:"added"`
				Roles      any      `json:"roles"`
			}
			w.payload(e.stream, e.typ, &got)
			if got.Proposal != key || got.ProposedBy != id || (got.Handle != "bot-1" && fmt.Sprint(got.Added, got.Roles) != "[NEW] map[NEW:[implementer reviewer]]") {
				t.Errorf("%s names %+v", e.typ, got)
			}
		}
		var done struct {
			ResultType string `json:"result_type"`
		}
		w.payload(w.WS(apitest.PA), "proposal.approved", &done)
		if done.ResultType != "workspace.created" {
			t.Errorf("the approval's own event is %s", done.ResultType)
		}
		var out api.SessionStartOut
		bot.Connection().Call("session.start", nil, body{"acting_roles": body{"NEW": "implementer"}, "install_id": bot.InstallID,
			"host_label": bot.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		there := bot.WithToken(out.SessionToken)
		there.Call("ticket.create", apitest.P{"ws": "NEW"}, body{"idempotency_key": "first", "title": "First ticket", "type": "task"}).WantSuccess(t)
		there.Call("member.add", apitest.P{"ws": "NEW"}, body{"handle": "coord-1", "access": "agent", "roles": []string{"implementer"}}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		w.ops.Call("workspace.create", nil, w.approval(later)).WantStatus(t, http.StatusCreated)
		if got := w.joined(bot, "NEXT"); got != `agent ["implementer"] true` {
			t.Errorf("bot-1 in NEXT: %q", got)
		}
		w.Audit(t)
	})
}

// TestWorkspaceJoinRoles: an agent joins under no role that is more than a
// label in the new workspace, or reads as one, and says nothing else of
// what it may do there.
func TestWorkspaceJoinRoles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		for _, r := range []string{"coordinator", "Coordinator", "owner", "admin", "ADMIN", "co-ordinator", "Admin-you", "0wner", "adm1n", "workspace.owner", "operator"} {
			p := w.propose(w.coord, apitest.PA, "workspace.create", nil, joining("NEW", "ops", "implementer", r)).
				WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "body.join.roles" || !strings.Contains(p.Detail, " as "+r+":") {
				t.Errorf("%s: field %q, %s", r, p.Field, p.Detail)
			}
		}
		// A label's pattern takes no letter but A to Z, nor what no one sees.
		for _, r := range []string{"Admin (you)", "\u0430dmin", "admin\u200b", "\u202enimda", "co ordinator"} {
			w.propose(w.coord, apitest.PA, "workspace.create", nil, joining("NEW", "ops", r)).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		}
		more := joining("NEW", "ops", "implementer")
		more["join"].(body)["scopes"] = []string{"read", "write", "propose", "decide"}
		if p := w.propose(w.coord, apitest.PA, "workspace.create", nil, more).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "body.join.scopes" {
			t.Errorf("scopes it does not hold: field %q", p.Field)
		}
		other := joining("NEW", "ops", "implementer")
		other["join"].(body)["agent"] = "impl-1"
		w.propose(w.coord, apitest.PA, "workspace.create", nil, other).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
			t.Errorf("%d proposals were filed", n)
		}
		w.proposed(w.coord, apitest.PA, "workspace.create", nil, joining("NEW", "ops", "implementer", "reviewer", "build-lead", "deploy.bot"))
	})
}

// TestWorkspaceJoinDirect: join is for approving an agent's proposal, so a
// person who makes a workspace themselves is told how to add the agent.
func TestWorkspaceJoinDirect(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		b := joining("NEW", "ops", "implementer")
		b["idempotency_key"] = "join-direct"
		if p := w.ops.Call("workspace.create", nil, b).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "join" {
			t.Errorf("field %q", p.Field)
		}
	})
}

// TestWorkspaceJoinChanged: an approval gives what its card said or
// nothing. Once the connection holds more, or fewer, scopes, has expired, is
// taken out of the workspace it proposed in by an admin of it, or is revoked,
// no one can approve the proposal, though its agent has another connection
// that may propose; the approver's card says so first, no workspace is
// made, and the proposal stays open to be denied. With the scopes as they
// were it can be approved again.
func TestWorkspaceJoinChanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		again := w.Agent("coord-1", "box-m", "coordinator", apitest.WithScopes("read", "write", "propose"))
		key := w.proposed(w.coord, apitest.PA, "workspace.create", nil, joining("NEW", "ops", "implementer"))
		refused := func(what string) {
			t.Helper()
			if f := w.get(w.ops, key).WorkspaceFacts; f == nil || !f.JoinChanged {
				t.Errorf("%s: ops's card says %+v", what, f)
			}
			p := w.ops.Call("workspace.create", nil, w.approval(key)).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
			if !strings.Contains(p.Detail, "coord-1 into the new workspace with propose, read, write") {
				t.Errorf("%s: %s", what, p.Detail)
			}
			if n := w.count("SELECT COUNT(*) FROM workspace WHERE key = 'NEW'"); n != 0 {
				t.Errorf("%s: the workspace was made", what)
			}
		}
		w.scopes(w.coord, "read", "write", "propose", "decide")
		refused("a scope gained")
		w.scopes(w.coord, "read", "propose")
		refused("a scope lost")
		w.scopes(w.coord, "read", "write", "propose")
		if f := w.get(w.ops, key).WorkspaceFacts; f == nil || f.JoinChanged {
			t.Errorf("the scopes as they were: ops's card says %+v", f)
		}
		if f := w.get(again, key).WorkspaceFacts; f != nil {
			t.Errorf("coord-1 reads %+v", f)
		}
		expires := func(at any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE connection SET expires_at = ? WHERE id = ?", at, w.coord.ConnectionID); err != nil {
				t.Fatal(err)
			}
		}
		expires(w.Clock.NowMs())
		refused("the connection expired")
		expires(nil)
		// It holds PB too, so that an admin of PA alone takes it out of PA.
		at := apitest.P{"handle": "coord-1", "id": w.coord.ConnectionID}
		add := func(ws string) {
			t.Helper()
			w.lead.Call("connection.add_workspace", at, body{"expected_version": w.count("SELECT version FROM connection WHERE id = ?", w.coord.ConnectionID),
				"workspace": ws, "roles": []string{"implementer"}, "confirm": []string{"propose"}}).WantSuccess(t)
		}
		add(apitest.PB)
		dan := w.Human("dan", apitest.Admin, apitest.PA)
		dan.Call("connection.revoke", at, body{"reason": "Out of PA"}).WantStatus(t, http.StatusOK)
		refused("the connection taken out of PA")
		add(apitest.PA)
		if f := w.get(w.ops, key).WorkspaceFacts; f == nil || f.JoinChanged {
			t.Errorf("the connection as it was: ops's card says %+v", f)
		}
		w.lead.Call("connection.revoke", at, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		refused("the connection revoked")
		w.ops.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "Propose it again."}).WantStatus(t, http.StatusOK)
	})
}

// TestWorkspaceJoinGivesNoMore: an approval lets in only what was proposed.
// One sent with a join its proposal does not hold makes nothing, whatever
// has become of that connection. A repeat of the approval answers as the
// first did and does nothing more; another is refused. Only the connection
// it was proposed from gains the workspace: neither the agent's running
// session, nor its other connection, reaches it. Once its admin takes the
// agent out again, it is out.
func TestWorkspaceJoinGivesNoMore(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		bot := w.Agent("bot-1", "box-r", "implementer", apitest.WithScopes("read", "write", "propose"))
		other := w.Agent("bot-1", "box-s", "implementer", apitest.WithScopes("read", "write", "propose"))
		third := w.Agent("bot-1", "box-t", "implementer", apitest.WithScopes("read", "write", "propose"))
		plain := w.proposed(third, apitest.PA, "workspace.create", nil, newSpace("PLAIN", "Plain", "ops"))
		key := w.proposed(bot, apitest.PA, "workspace.create", nil, joining("NEW", "ops", "implementer"))
		more := func(what string) {
			t.Helper()
			sent := w.approval(plain)
			sent["join"] = body{"roles": []string{"implementer"}, "scopes": []string{"read", "write", "propose"}}
			w.ops.Call("workspace.create", nil, sent).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
			if n := w.count("SELECT COUNT(*) FROM workspace WHERE key = 'PLAIN'"); n != 0 {
				t.Errorf("%s: the workspace was made", what)
			}
		}
		more("a join added")
		w.lead.Call("connection.revoke", apitest.P{"handle": "bot-1", "id": third.ConnectionID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		more("a join added, the connection revoked")

		approve := w.approval(key)
		approve["idempotency_key"] = "approve-once"
		first := w.ops.Call("workspace.create", nil, approve).WantStatus(t, http.StatusCreated)
		events := w.count("SELECT COUNT(*) FROM event")
		if again := string(w.ops.Call("workspace.create", nil, approve).WantStatus(t, http.StatusOK).Body); again != strings.Replace(string(first.Body), `,"workspace"`, `,"replayed":true,"workspace"`, 1) {
			t.Errorf("a repeat answers %s, the first %s", again, first.Body)
		}
		w.ops.Call("workspace.create", nil, w.approval(key)).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if n := w.count("SELECT COUNT(*) FROM event"); n != events {
			t.Errorf("%d events after the repeats, want %d", n, events)
		}
		ticket := body{"idempotency_key": "early", "title": "First ticket", "type": "task"}
		bot.Call("ticket.create", apitest.P{"ws": "NEW"}, ticket).WantProblem(t, http.StatusForbidden, problem.CodeWorkspaceNotInSession)
		start := func(who *apitest.Client) *apitest.Response {
			return who.Connection().Call("session.start", nil, body{"acting_roles": body{"NEW": "implementer"}, "install_id": who.InstallID,
				"host_label": who.HostLabel, "client_version": apitest.ClientVersion})
		}
		if r := start(other); r.Status < 400 {
			t.Errorf("bot-1's other connection starts in NEW: %s", r.Body)
		}
		if got := w.joined(other, "NEW"); got != `agent ["implementer"] false` {
			t.Errorf("bot-1 in NEW on box-s: %q", got)
		}
		var out api.SessionStartOut
		start(bot).WantStatus(t, http.StatusCreated).JSON(t, &out)
		there := bot.WithToken(out.SessionToken)
		there.Call("ticket.create", apitest.P{"ws": "NEW"}, ticket).WantSuccess(t)
		w.ops.Call("member.remove", apitest.P{"ws": "NEW", "handle": "bot-1"}, body{"expected_version": 1}).WantSuccess(t)
		there.Call("ticket.create", apitest.P{"ws": "NEW"}, body{"idempotency_key": "late", "title": "Second ticket", "type": "task"}).
			WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		w.Audit(t)
	})
}

// failingJoiner lets the agent in as the real one does, then fails as that
// one does when the connection has changed meanwhile.
type failingJoiner struct{ core.WorkspaceJoiner }

func (f failingJoiner) Join(c *core.Cmd, key, agent, connection string, roles []string) error {
	if err := f.WorkspaceJoiner.Join(c, key, agent, connection, roles); err != nil {
		return err
	}
	return problem.RequestClosed("The connection changed meanwhile.", "join_changed")
}

// TestWorkspaceJoinWhole: the workspace, its proposer in it and the approval
// are one: when the last of them fails, none of it stands, and the same
// approval is taken once it no longer fails.
func TestWorkspaceJoinWhole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		key := w.proposed(w.coord, apitest.PA, "workspace.create", nil, joining("NEW", "ops", "implementer"))
		held := w.text("SELECT workspaces FROM connection WHERE id = ?", w.coord.ConnectionID)
		events := w.count("SELECT COUNT(*) FROM event")
		real := core.Joiner()
		t.Cleanup(func() { core.UseWorkspaceJoiner(real) })
		core.UseWorkspaceJoiner(failingJoiner{real})
		w.ops.Call("workspace.create", nil, w.approval(key)).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		core.UseWorkspaceJoiner(real)
		if n := w.count("SELECT COUNT(*) FROM workspace WHERE key = 'NEW'"); n != 0 {
			t.Error("the workspace was made")
		}
		if now := w.text("SELECT workspaces FROM connection WHERE id = ?", w.coord.ConnectionID); now != held {
			t.Errorf("the connection holds %s, was %s", now, held)
		}
		if n := w.count("SELECT COUNT(*) FROM event"); n != events {
			t.Errorf("%d events, want %d", n, events)
		}
		if v := w.get(w.ops, key); v.State != "pending" {
			t.Errorf("%s is %s", key, v.State)
		}
		w.ops.Call("workspace.create", nil, w.approval(key)).WantStatus(t, http.StatusCreated)
		w.Audit(t)
	})
}
