package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/store"
)

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 0, 2 and 10; ruling R62): the enrolment requests a person may approve
// (Approve), and their Check rows: uses of the grants they made, in the
// workspaces they still administer, and refused pickups of the requests
// they approved. internal/needs reads these with every source's, so
// owed.list, needs.get and the board's owed_by_me agree. Owed gives every
// row, whatever after and limit say: internal/needs merges the sources'
// rows, sorts, filters, pages and fits them, and leaves out a request
// whose time is up.

// Owed lists the pending enrolment requests person p may approve (dir by):
// an operator's every one, an admin's those naming a workspace it
// administers. A request is owed to no one (dir to).
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if dir == api.OwedDirTo || p.Kind != "actor" || !p.Human {
		return out, nil
	}
	var operator int64
	err := q.QueryRowContext(ctx, "SELECT operator FROM actor WHERE id = ? AND disabled_at IS NULL", p.Actor).Scan(&operator)
	if store.IsNoRows(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	ms, err := membershipsOf(ctx, q, p.Actor)
	if err != nil {
		return nil, err
	}
	cs := &callerScope{operator: operator == 1, admin: adminOf(ms), ms: ms}
	all, err := workspaces(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT "+requestCols+" FROM enrolment_request WHERE state = ? ORDER BY created_at, id", reqPending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		rq, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		if !requestVisible(cs, all, rq) {
			continue
		}
		out = append(out, requestOwedRow(rq, all, cs))
	}
	return out, rows.Err()
}

// requestOwedRow is a request's owed row: the workspace it names that the
// person administers, or its first, and what it asks in words.
func requestOwedRow(rq *enrolRequest, all map[int64]workspace, cs *callerScope) api.OwedRow {
	r := api.OwedRow{Section: api.SectionApprove, Kind: "enrolment_request", Object: rq.ID, Since: rq.CreatedAt, DueAt: rq.ExpiresAt,
		Read: "enrolment.get"}
	var asks []string
	for _, w := range rq.Requested.Workspaces {
		ids, _ := byKey(all, []string{w.Workspace})
		if r.Workspace == "" || len(ids) == 1 && cs.admin[ids[0]] && !administers(cs, all, r.Workspace) {
			r.Workspace = w.Workspace
		}
		asks = append(asks, w.Workspace+" as "+w.Role)
	}
	who := rq.Requested.Agent
	if rq.Requested.NewAgent {
		who += " (new)"
	}
	r.What = fmt.Sprintf("%s on %s asks to join %s", who, rq.HostLabel, strings.Join(asks, ", "))
	return r
}

// administers reports whether the person administers the workspace key
// names.
func administers(cs *callerScope, all map[int64]workspace, key string) bool {
	ids, _ := byKey(all, []string{key})
	return len(ids) == 1 && cs.admin[ids[0]]
}

// Check lists the person's Check rows here (slice 2c plan, section 2):
// each use of a grant they made, from the instance stream, when it names a
// workspace they still administer (grant_used); each workspace an agent
// made under their workspace grant (workspace_made); for an operator, each
// agent a workspace's admin made (agent_made); and each refused pickup of a
// request they approved, from the security events (pickup_refused).
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor) ([]api.CheckRow, error) {
	var out []api.CheckRow
	ms, err := membershipsOf(ctx, q, human)
	if err != nil {
		return nil, err
	}
	admin := adminOf(ms)
	keys := map[int64]string{}
	for _, m := range ms {
		keys[m.WS] = m.Key
	}
	rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, e.object_id, g.workspaces, COALESCE(a.handle, '') FROM event e
		JOIN provisioning_grant g ON g.id = e.object_id
		LEFT JOIN actor a ON a.id = g.grantee
		WHERE e.workspace_id = 0 AND e.type = 'grant.used' AND g.granted_by = ? AND e.at >= ? ORDER BY e.seq`, human, since.At)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var seq, at int64
		var id, wsList, grantee string
		if err := rows.Scan(&seq, &at, &id, &wsList, &grantee); err != nil {
			rows.Close()
			return nil, err
		}
		var ids []int64
		_ = json.Unmarshal([]byte(wsList), &ids)
		key := ""
		for _, ws := range ids {
			if admin[ws] {
				key = keys[ws]
				break
			}
		}
		if key == "" {
			continue
		}
		out = append(out, api.CheckRow{ID: fmt.Sprintf("e0.%d", seq), At: at, Source: "grant_used", Workspace: key, Object: id,
			Actor: grantee, What: grantee + " used a grant", Read: "grant.get"})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	made, err := workspacesMade(ctx, q, human, keys, since)
	if err != nil {
		return nil, err
	}
	out = append(out, made...)
	if made, err = agentsMade(ctx, q, human, keys, since); err != nil {
		return nil, err
	}
	out = append(out, made...)
	// The requests first (CROSS JOIN), and state || '' keeps SQLite, which has no statistics, off
	// enrolment_request_state, so it finds each request's security events in the window by
	// security_event_credential: by the state, it scanned security_event whole for each request the
	// person approved. PostgreSQL reads it as a join.
	sec, err := q.QueryContext(ctx, `SELECT s.id, s.code, s.count, s.last_at, r.id, r.host_label FROM enrolment_request r
		CROSS JOIN security_event s
		WHERE s.credential_id = r.credential_id AND r.decided_by = ? AND r.state || '' = ? AND s.last_at >= ? ORDER BY s.last_at, s.id`, human, reqApproved, since.At)
	if err != nil {
		return nil, err
	}
	defer sec.Close()
	for sec.Next() {
		var id, code, req, host string
		var count, at int64
		if err := sec.Scan(&id, &code, &count, &at, &req, &host); err != nil {
			return nil, err
		}
		out = append(out, api.CheckRow{ID: "s" + id, At: at, Source: "pickup_refused", Object: req, Code: code, Count: int(count),
			What: "a pickup of the request from " + host + " was refused", Read: "enrolment.get"})
	}
	return out, sec.Err()
}
