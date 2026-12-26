package secevent

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 2 and 10; ruling R62): nothing it owes; a person's Check rows for the
// agents they are responsible for, from the security events.

// Owed lists nothing: the security events add only Check's rows.
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	return []api.OwedRow{}, nil
}

// checkCodes are the refusals Check shows a person of the agents they are
// responsible for: human-only attempts, and connection_mismatch. They are in
// the words of the index security_event_refused, which the planners take
// only for a statement that holds them, not bound.
const checkCodes = `('human_only', 'connection_mismatch')`

// Check lists the person's Check rows here: refused human-only attempts and
// connection_mismatch by agents the person is responsible for, joined from
// each security event's credential to its connection's responsible human,
// one row per agent, code, operation, object and day (UTC), with the
// agent's handle, the code, the operation and a count, never an address,
// credential or connection id. The object is named only when its workspace
// is one of the person's: a ticket as the row's ticket, a decision as its
// object (read decision.get), a workspace as its workspace. A row's time is
// the day's last; its id names the day and the agent, then the code, or a
// digest of the code, the operation and the object the row names.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor) ([]api.CheckRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.actor_id, COALESCE(a.handle, ''), s.code, s.operation, s.object, s.count, s.first_at, s.last_at FROM security_event s
		JOIN credential c ON c.id = s.credential_id
		JOIN connection m ON m.id = c.connection_id
		LEFT JOIN actor a ON a.id = s.actor_id
		WHERE m.responsible_human = ? AND s.code IN `+checkCodes+` AND s.last_at >= ? ORDER BY s.first_at, s.id`, human, since.At)
	if err != nil {
		return nil, err
	}
	type event struct {
		agent, handle, code, op, object string
		count, first, last              int64
	}
	var evs []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.agent, &e.handle, &e.code, &e.op, &e.object, &e.count, &e.first, &e.last); err != nil {
			rows.Close()
			return nil, err
		}
		evs = append(evs, e)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	mine := map[int64]bool{}
	for _, id := range workspaces {
		mine[id] = true
	}
	// Whether a workspace, by key, is one of the person's.
	theirs := map[string]bool{}
	visible := func(ws string) (bool, error) {
		if v, ok := theirs[ws]; ok {
			return v, nil
		}
		id, err := core.WorkspaceID(ctx, q, ws)
		if err != nil && !store.IsNoRows(err) {
			return false, err
		}
		theirs[ws] = err == nil && mine[id]
		return theirs[ws], nil
	}
	byKey := map[string]int{}
	var out []api.CheckRow
	for _, e := range evs {
		day := time.UnixMilli(e.first).UTC().Format("2006-01-02")
		source := "human_only_refused"
		if e.code == "connection_mismatch" {
			source = "connection_mismatch"
		}
		r := api.CheckRow{Source: source, Actor: e.handle, Code: e.code, Operation: e.op}
		if err := nameObject(&r, e.object, visible); err != nil {
			return nil, err
		}
		// A row naming an operation ends in a digest of its code, operation
		// and the object the row names, so its id fits read_marker.set's 64
		// characters and says nothing of an object the row leaves out.
		key := fmt.Sprintf("s%s.%s.%s", day, e.agent, e.code)
		if e.op != "" {
			on := r.Ticket
			if on == "" {
				on = r.Object
			}
			if on == "" {
				on = r.Workspace
			}
			sum := sha256.Sum256([]byte(e.code + "|" + e.op + "|" + on))
			key = fmt.Sprintf("s%s.%s.%x", day, e.agent, sum[:6])
		}
		i, ok := byKey[key]
		if !ok {
			i = len(out)
			byKey[key] = i
			r.ID, r.What = key, refusedWhat(r, day)
			out = append(out, r)
		}
		out[i].Count += int(e.count)
		out[i].At = max(out[i].At, e.last)
	}
	return out, nil
}

// nameObject puts a refusal's object on its row when the object's
// workspace is one of the person's (visible): a decision's key as the row's
// object, read with decision.get; a ticket's key as its ticket; a
// workspace's key as its workspace. Any other object is left off the row.
func nameObject(r *api.CheckRow, object string, visible func(ws string) (bool, error)) error {
	if object == "" {
		return nil
	}
	ws, kind := object, "workspace"
	if w, _, ok := core.SplitDecisionKey(object); ok {
		ws, kind = w, "decision"
	} else if w, _, ok := core.SplitTicketKey(object); ok {
		ws, kind = w, "ticket"
	}
	if ok, err := visible(ws); err != nil || !ok {
		return err
	}
	r.Workspace = ws
	switch kind {
	case "decision":
		r.Object, r.Read = object, "decision.get"
	case "ticket":
		r.Ticket = object
	}
	return nil
}

// refusedWhat is a refusal's row in words, for a reader of the API: who was
// refused what, calling which operation, on what and on which day.
func refusedWhat(r api.CheckRow, day string) string {
	w := r.Actor + " was refused " + r.Code
	if r.Operation != "" {
		w += " calling " + r.Operation
	}
	if on := r.Object + r.Ticket; on != "" {
		w += " on " + on
	} else if r.Workspace != "" {
		w += " in " + r.Workspace
	}
	return w + " on " + day
}
