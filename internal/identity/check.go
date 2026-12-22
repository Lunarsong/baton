package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/check"
	"baton/internal/store"
)

// Group names the identity checks, which a world built by inserting rows
// skips (their rows have no events).
const Group = "identity"

// checks are the identity rows-against-events checks: every person, agent,
// connection and session has the event that made it, and every ended session,
// enrolled connection and revoked connection the event that changed it; a
// session's credential is live exactly while the session is.
func checks() []check.Check {
	return []check.Check{
		check.CountZero("a person without their person.created", Group, `SELECT COUNT(*) FROM actor p WHERE p.kind = 'human' AND NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'person.created' AND e.object_id = p.id)`),
		check.CountZero("an agent without its agent.created", Group, `SELECT COUNT(*) FROM actor p WHERE p.kind = 'agent' AND NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'agent.created' AND e.object_id = p.id)`),
		check.CountZero("a connection without its connection.added", Group, `SELECT COUNT(*) FROM connection m WHERE NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'connection.added' AND e.object_id = m.id)`),
		check.CountZero("an enrolled connection without its connection.enrolled", Group, `SELECT COUNT(*) FROM connection m WHERE m.enrolled_at IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'connection.enrolled' AND e.object_id = m.id)`),
		check.CountZero("a revoked connection without its connection.revoked", Group, `SELECT COUNT(*) FROM connection m WHERE m.revoked_at IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'connection.revoked' AND e.object_id = m.id)`),
		check.CountZero("a session without its session.started", Group, `SELECT COUNT(*) FROM session s WHERE NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'session.started' AND e.object_id = s.id)`),
		check.CountZero("an ended session without its session.ended", Group, `SELECT COUNT(*) FROM session s WHERE s.ended_at IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'session.ended' AND e.object_id = s.id)`),
		check.CountZero("a live credential of an ended session", Group, `SELECT COUNT(*) FROM credential c JOIN session s ON s.id = c.session_id
			WHERE c.revoked_at IS NULL AND s.ended_at IS NOT NULL`),
		// A credential's workspace and scopes lists are JSON lists: a null
		// or empty one reaches no workspace and holds no scope (BAT-250),
		// but none is ever written.
		check.CountZero("a credential whose workspaces are not a JSON list", Group, `SELECT COUNT(*) FROM credential
			WHERE workspaces NOT LIKE '[%'`),
		check.CountZero("a credential whose scopes are not a JSON list", Group, `SELECT COUNT(*) FROM credential
			WHERE scopes NOT LIKE '[%'`),
		check.CountZero("a live session of a disabled person or agent", Group, `SELECT COUNT(*) FROM session s JOIN actor p ON p.id = s.actor_id
			WHERE s.ended_at IS NULL AND p.disabled_at IS NOT NULL`),
		check.CountZero("a live session of a revoked connection", Group, `SELECT COUNT(*) FROM session s JOIN connection m ON m.id = s.connection_id
			WHERE s.ended_at IS NULL AND m.revoked_at IS NOT NULL`),
		// The slice 2b follow-up (follow-up plan, section 3): every
		// enrolment request has the event that made it and the one that
		// decided it, and an approved one's connection names it.
		check.CountZero("an enrolment request without its enrolment.requested", Group, `SELECT COUNT(*) FROM enrolment_request r WHERE NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'enrolment.requested' AND e.object_id = r.id)`),
		check.CountZero("an approved enrolment request without its enrolment.approved", Group, `SELECT COUNT(*) FROM enrolment_request r
			WHERE r.state = 'approved' AND NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'enrolment.approved' AND e.object_id = r.id)`),
		check.CountZero("a denied enrolment request without its enrolment.denied", Group, `SELECT COUNT(*) FROM enrolment_request r
			WHERE r.state = 'denied' AND NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'enrolment.denied' AND e.object_id = r.id)`),
		check.CountZero("an approved enrolment request whose connection does not name it", Group, `SELECT COUNT(*) FROM enrolment_request r
			LEFT JOIN connection m ON m.id = r.connection_id WHERE r.state = 'approved' AND (m.id IS NULL OR m.request_id IS NULL OR m.request_id <> r.id)`),
		// Provisioning grants (follow-up plan, section 3): every grant has
		// grant.created, a revoked one grant.revoked, and its used_count is
		// its grant.used events.
		check.CountZero("a grant without its grant.created", Group, `SELECT COUNT(*) FROM provisioning_grant g WHERE NOT EXISTS
			(SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'grant.created' AND e.object_id = g.id)`),
		check.CountZero("a revoked grant without its grant.revoked", Group, `SELECT COUNT(*) FROM provisioning_grant g WHERE g.revoked_at IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'grant.revoked' AND e.object_id = g.id)`),
		check.CountZero("a grant whose used_count is not its grant.used events", Group, `SELECT COUNT(*) FROM provisioning_grant g WHERE g.used_count <>
			(SELECT COUNT(*) FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'grant.used' AND e.object_id = g.id)`),
	}
}

// archiveAudit is audit verify's check of archiving (R364; guard
// archive_audit): a workspace is archived exactly when its last
// workspace.archived or workspace.restored, on the instance stream, is
// workspace.archived; one never archived has neither.
func archiveAudit() []check.Check {
	if guardArchiveAudit.Off() {
		return nil
	}
	return []check.Check{
		check.CountZero(ArchiveAuditCheck, Group, `SELECT COUNT(*) FROM workspace w
			WHERE CASE WHEN w.archived_at IS NULL THEN '`+EventWorkspaceRestored+`' ELSE '`+EventWorkspaceArchived+`' END <>
			COALESCE((SELECT e.type FROM event e WHERE e.workspace_id = 0 AND e.object_id = w.key
				AND e.type || '' IN ('`+EventWorkspaceArchived+`', '`+EventWorkspaceRestored+`') ORDER BY e.seq DESC LIMIT 1), '`+EventWorkspaceRestored+`')`),
	}
}

// ArchiveAuditCheck names archiveAudit's check.
const ArchiveAuditCheck = "a workspace whose archived_at disagrees with its last workspace.archived or workspace.restored"

// grantAudit are audit verify's checks of what grants made (follow-up
// plan, section 3; guard grant_audit): every connection, membership and agent
// made under a grant has the grant.used that made it. A
// payload is canonical JSON, so each fact it names is one substring.
func grantAudit() []check.Check {
	if guardGrantAudit.Off() {
		return nil
	}
	used := `SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'grant.used' AND e.object_id = %s AND e.payload LIKE %s`
	return []check.Check{
		check.CountZero("a connection made under a grant without its grant.used", Group, `SELECT COUNT(*) FROM connection m WHERE m.grant_id IS NOT NULL
			AND NOT EXISTS (`+fmt.Sprintf(used, "m.grant_id", `'%"connection":"' || m.id || '"%'`)+`)`),
		check.CountZero("a membership made under a grant without its grant.used", Group, `SELECT COUNT(*) FROM membership mb
			JOIN workspace w ON w.id = mb.workspace_id WHERE mb.grant_id IS NOT NULL
			AND NOT EXISTS (`+fmt.Sprintf(used, "mb.grant_id", `'%"agent":"' || mb.actor_id || '"%'`)+
			` AND e.payload LIKE '%"workspace":"' || w.key || '"%')`),
		check.CountZero("an agent made under a grant without its grant.used", Group, `SELECT COUNT(*) FROM actor p WHERE p.grant_id IS NOT NULL
			AND NOT EXISTS (`+fmt.Sprintf(used, "p.grant_id", `'%"agent":"' || p.id || '"%'`)+` AND e.payload LIKE '%"created":true%')`),
		{Name: "roles a grant's use added without the member.updated that added them", Group: Group, Run: grantRolesAudit},
	}
}

// grantRolesAudit checks each grant.used that names roles_added (finding
// r-07): its workspace's stream holds a member.updated, naming the grant,
// that gave the agent every one of them.
func grantRolesAudit(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT object_id, payload FROM event WHERE workspace_id = 0 AND type = 'grant.used'
		AND payload LIKE '%"roles_added":%' ORDER BY seq`)
	if err != nil {
		return err
	}
	type use struct {
		grant string
		p     usedPayload
	}
	var uses []use
	for rows.Next() {
		var u use
		var raw string
		if err := rows.Scan(&u.grant, &raw); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal([]byte(raw), &u.p); err != nil {
			rows.Close()
			return fmt.Errorf("grant %s: grant.used: %w", u.grant, err)
		}
		uses = append(uses, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(uses) == 0 {
		return nil
	}
	// Every member.updated a grant made, by the workspace's key and the
	// agent.
	type member struct{ workspace, agent string }
	updated := map[member][]string{}
	ups, err := q.QueryContext(ctx, `SELECT w.key, e.object_id, e.payload FROM event e JOIN workspace w ON w.id = e.workspace_id
		WHERE e.type = 'member.updated' AND e.payload LIKE '%"grant":"%' ORDER BY e.workspace_id, e.seq`)
	if err != nil {
		return err
	}
	defer ups.Close()
	for ups.Next() {
		var m member
		var raw string
		if err := ups.Scan(&m.workspace, &m.agent, &raw); err != nil {
			return err
		}
		updated[m] = append(updated[m], raw)
	}
	if err := ups.Err(); err != nil {
		return err
	}
	var bad []string
	for _, u := range uses {
		found := false
		for _, raw := range updated[member{u.p.Workspace, u.p.Agent}] {
			var m struct {
				Roles []string `json:"roles"`
			}
			if strings.Contains(raw, `"grant":"`+u.grant+`"`) && json.Unmarshal([]byte(raw), &m) == nil {
				all := true
				for _, r := range u.p.RolesAdded {
					all = all && contains(m.Roles, r)
				}
				found = found || all
			}
		}
		if !found {
			bad = append(bad, fmt.Sprintf("grant %s added %v to %s in %s with no member.updated naming it", u.grant, u.p.RolesAdded, u.p.Agent, u.p.Workspace))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("%v", bad)
	}
	return nil
}
