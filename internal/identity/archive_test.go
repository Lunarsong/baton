package identity_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
)

// sessionKeys is the workspace keys of auth.session's memberships, which
// the web's switcher lists.
func sessionKeys(t *testing.T, c *apitest.Client) []string {
	t.Helper()
	var out api.AuthSessionOut
	c.Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	keys := []string{}
	for _, m := range out.Memberships {
		keys = append(keys, m.Workspace)
	}
	return keys
}

// listKeys is workspace.list's keys for a caller, with archived=true when
// archived is set.
func listKeys(t *testing.T, c *apitest.Client, archived bool) []string {
	t.Helper()
	var q apitest.P
	if archived {
		q = apitest.P{"archived": "true"}
	}
	var out api.WorkspaceListOut
	c.Call("workspace.list", q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	keys := []string{}
	for _, w := range out.Workspaces {
		if archived && w.ArchivedAt == 0 {
			t.Errorf("archived list: %s has no archived_at", w.Key)
		}
		keys = append(keys, w.Key)
	}
	return keys
}

// needsHeads is the workspace heads a caller's needs.get read: one per
// workspace in its Waiting on you.
func needsHeads(t *testing.T, c *apitest.Client) map[string]int64 {
	t.Helper()
	var out api.NeedsGetOut
	c.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Heads
}

// readyForMe counts ticket.list ready_for=me's rows in PA for a caller.
func readyForMe(t *testing.T, c *apitest.Client) int {
	t.Helper()
	var out api.TicketListOut
	c.Call("ticket.list", apitest.P{"ws": apitest.PA, "ready_for": "me"}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return len(out.Tickets)
}

// listsSession reports whether session.list, for a caller, names session id.
func listsSession(t *testing.T, c *apitest.Client, id string) bool {
	t.Helper()
	return strings.Contains(string(c.Call("session.list", nil, nil).WantStatus(t, http.StatusOK).Body), `"`+id+`"`)
}

func has(keys []string, k string) bool {
	for _, x := range keys {
		if x == k {
			return true
		}
	}
	return false
}

// R364 (BAT-133): an operator archives a workspace; it leaves the lists,
// its sessions end, writes and sessions naming it are refused, an operator
// still reads it, and restoring brings it back whole; the audit verifies.
func TestWorkspaceArchiveAndRestore(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		agent := w.Agent("impl-1", "box-a", "implementer")
		member := w.Human("dev", apitest.Member, apitest.PA)
		var made api.TicketCreateOut
		agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Before the archive", "idempotency_key": "PA:t:before",
			"summary": body{"goal": "Ready work in the workspace."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		agent.Call("ticket.transition", apitest.P{"key": made.Ticket.Key}, body{"expected_version": made.Ticket.Version, "to": "ready"}).
			WantStatus(t, http.StatusOK)
		// The operator holds the role the ready work is for.
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": apitest.LeadHandle},
			body{"expected_version": 1, "roles": []string{"owner", "implementer"}}).WantStatus(t, http.StatusOK)
		if readyForMe(t, lead) == 0 {
			t.Fatalf("ready_for=me lists nothing in %s before the archive", apitest.PA)
		}
		if heads := needsHeads(t, lead); heads[apitest.PA] == 0 {
			t.Fatalf("needs.get reads no %s before the archive: %v", apitest.PA, heads)
		}
		adm := w.Human("adm", apitest.Admin, apitest.PA)
		if !listsSession(t, adm, agent.SessionID) {
			t.Fatalf("session.list: an admin of %s does not see its agent's session before the archive", apitest.PA)
		}

		// The agent's session holds a claim there, which the archive ends
		// as every session ender ends its sessions' claims. The claim is on
		// another ticket, so the ready work stays unassigned and offered to
		// the role; the claim makes the agent that ticket's assignee (R367).
		var held api.ClaimOut
		var claimed api.TicketCreateOut
		agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Held", "idempotency_key": "PA:t:held"}).
			WantStatus(t, http.StatusCreated).JSON(t, &claimed)
		agent.Call("claim.take", apitest.P{"key": claimed.Ticket.Key}, body{}).WantSuccess(t).JSON(t, &held)

		// Only an operator archives.
		member.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantProblem(t, http.StatusForbidden, "access_required")

		var out api.WorkspaceArchiveOut
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.SessionsEnded < 1 || out.ArchivedAt == 0 {
			t.Fatalf("workspace.archive: %+v, want the agent's session ended", out)
		}
		var state, reason string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT state, end_reason FROM claim WHERE id = ?", held.Claim).
			Scan(&state, &reason); err != nil || state != "revoked" || reason != "workspace_archived" {
			t.Errorf("the session's claim after the archive: %s %s (%v), want revoked for workspace_archived", state, reason, err)
		}
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantProblem(t, http.StatusConflict, "workspace_archived")

		// It leaves the lists: the switcher's, the Dashboard and the digest.
		if keys := listKeys(t, lead, false); has(keys, apitest.PA) {
			t.Errorf("workspace.list after the archive: %v still names %s", keys, apitest.PA)
		}
		if keys := listKeys(t, lead, true); !has(keys, apitest.PA) {
			t.Errorf("workspace.list archived=true: %v, want %s", keys, apitest.PA)
		}
		if keys := listKeys(t, member, true); len(keys) != 0 {
			t.Errorf("a non-operator's archived list: %v, want none", keys)
		}
		for _, c := range []*apitest.Client{lead, member} {
			if keys := sessionKeys(t, c); has(keys, apitest.PA) {
				t.Errorf("auth.session's memberships after the archive: %v still name %s", keys, apitest.PA)
			}
		}
		if heads := needsHeads(t, lead); heads[apitest.PA] != 0 {
			t.Errorf("needs.get still reads %s after the archive: %v", apitest.PA, heads)
		}
		if listsSession(t, adm, agent.SessionID) {
			t.Errorf("session.list: an admin of archived %s still sees its agent's session", apitest.PA)
		}
		// The operator reads the workspace, and its ready work is offered to
		// nobody.
		if n := readyForMe(t, lead); n != 0 {
			t.Errorf("ready_for=me in archived %s lists %d tickets, want none", apitest.PA, n)
		}

		// Its agent's session ended; a new session can't name it.
		agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "After", "idempotency_key": "PA:t:after"}).
			WantProblem(t, http.StatusUnauthorized, "session_ended")

		// Writes are refused; an operator reads it, a member doesn't.
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Archived", "idempotency_key": "PA:t:archived"}).
			WantProblem(t, http.StatusConflict, "workspace_archived")
		lead.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		member.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusConflict, "workspace_archived")
		w.Audit(t)

		// Restore brings it back whole.
		member.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantProblem(t, http.StatusForbidden, "access_required")
		lead.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		lead.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantProblem(t, http.StatusBadRequest, "validation_failed")
		if keys := listKeys(t, lead, false); !has(keys, apitest.PA) {
			t.Errorf("workspace.list after the restore: %v, want %s", keys, apitest.PA)
		}
		if keys := listKeys(t, lead, true); has(keys, apitest.PA) {
			t.Errorf("workspace.list archived=true after the restore: %v", keys)
		}
		member.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		if keys := sessionKeys(t, member); !has(keys, apitest.PA) {
			t.Errorf("auth.session's memberships after the restore: %v, want %s", keys, apitest.PA)
		}
		var got api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": claimed.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if !slices.Equal(got.Ticket.Assignees, []string{"impl-1"}) {
			t.Errorf("%s's assignees after the restore: %v, want impl-1, whose claim the archive ended", claimed.Ticket.Key, got.Ticket.Assignees)
		}
		if readyForMe(t, lead) == 0 {
			t.Errorf("ready_for=me lists nothing in %s after the restore", apitest.PA)
		}
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Restored", "idempotency_key": "PA:t:restored"}).
			WantStatus(t, http.StatusCreated)
		w.Agent("impl-2", "box-c", "implementer").Call("ticket.create", apitest.P{"ws": apitest.PA},
			body{"title": "A new session", "idempotency_key": "PA:t:new"}).WantStatus(t, http.StatusCreated)
		w.Audit(t)
	})
}

// R364 (BAT-133): a write that names an archived workspace in its body is
// refused as one in its path is: a member, a connection, a workspace for a
// connection, a grant, a provisioning.
func TestArchivedWorkspaceBodyWrites(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		setGrants(t, lead, apitest.PA, true)
		coord := w.Agent("coord-1", "box-c", "coordinator", apitest.WithScopes("read", "write", "provision"), apitest.OnWorkspaces(apitest.PB))
		g := newGrant(t, lead, grantBody(body{"new_agents": true}))
		other := w.Agent("impl-3", "box-d", "implementer", apitest.OnWorkspaces(apitest.PB))
		// provision.connection_add has a grant of its own, for impl-4, an
		// agent member of PA, so nothing but the archive refuses it.
		w.Agent("impl-4", "box-g", "implementer")
		g4 := newGrant(t, lead, grantBody(body{"agents": []string{"impl-4"}}))
		w.Human("dev", apitest.Member, apitest.PB)
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)

		for what, r := range map[string]*apitest.Response{
			"member.add": lead.Call("member.add", apitest.P{"ws": apitest.PA}, body{"handle": "dev", "access": "member", "roles": []string{"implementer"}}),
			"connection.add": lead.Call("connection.add", apitest.P{"handle": "impl-3"}, body{"idempotency_key": "PA:c:archived", "host_label": "box-e",
				"workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle}),
			"connection.add_workspace": lead.Call("connection.add_workspace", apitest.P{"handle": "impl-3", "id": other.ConnectionID},
				body{"expected_version": 1, "workspace": apitest.PA, "roles": []string{"implementer"}}),
			"grant.create":             lead.Call("grant.create", nil, grantBody(nil)),
			"provision.member_add":     provMember(coord, g, "impl-9", true, nil),
			"provision.connection_add": provConnection(coord, g4, "impl-4", "box-f", nil),
		} {
			t.Run(what, func(t *testing.T) { r.WantProblem(t, http.StatusConflict, "workspace_archived") })
		}
		w.Audit(t)
	})
}

// R364 (BAT-133): audit verify finds a workspace whose archived_at
// disagrees with its last workspace.archived or workspace.restored.
func TestAuditVerifyArchivedAt(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PB}, body{}).WantStatus(t, http.StatusOK)
		lead.Call("workspace.restore", apitest.P{"ws": apitest.PB}, body{}).WantStatus(t, http.StatusOK)
		var run func(context.Context, store.Queryer) error
		for _, m := range w.App.Modules {
			for _, c := range m.Checks {
				if c.Name == identity.ArchiveAuditCheck {
					run = c.Run
				}
			}
		}
		if run == nil {
			t.Fatalf("no check %q", identity.ArchiveAuditCheck)
		}
		if err := run(context.Background(), w.Store().R); err != nil {
			t.Fatalf("the check fails on what archive and restore made: %v", err)
		}
		for _, q := range []string{"UPDATE workspace SET archived_at = NULL WHERE key = 'PA'", "UPDATE workspace SET archived_at = 1 WHERE key = 'PB'"} {
			exec(t, w, q)
			if run(context.Background(), w.Store().R) == nil {
				t.Errorf("after %s, the check passes", q)
			}
			exec(t, w, "UPDATE workspace SET archived_at = CASE WHEN key = 'PA' THEN 1 ELSE NULL END WHERE key IN ('PA', 'PB')")
		}
	})
}
