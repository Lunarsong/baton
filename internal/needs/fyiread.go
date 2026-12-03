package needs

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

var guardFyiReadForward = guard.Declare("fyi_read_forward",
	"fyi.read moves an agent's FYI marker back as readily as forward, so an older read brings back the mentions a newer one cleared")

// fyiRead is fyi.read (R366): an agent marks its own FYI read up to a
// sequence number of the workspace. It moves the agent's FYI marker there,
// the read_marker row read_marker.set moves for a person on the web,
// forward only, and records fyi.read; Mentions then leaves out its mention
// rows at or below it. It names no actor, so it never moves anyone else's
// marker. A seq the marker already stood at or past moves nothing and
// records nothing.
var fyiRead = core.Write[api.FyiReadIn, struct{}, api.FyiReadOut]{
	Rules: func(c *core.Cmd, in *api.FyiReadIn, _ *struct{}, v *core.Violations) {
		var head int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			v.Add(problem.Internal(err.Error()))
		} else if in.Body.Seq > head {
			v.Add(problem.Validation("seq", fmt.Sprintf("seq is %d, beyond %s's latest sequence number, %d.", in.Body.Seq, c.WSKey, head)))
		}
	},
	Apply: func(c *core.Cmd, in *api.FyiReadIn, _ *struct{}) (*api.FyiReadOut, error) {
		out := &api.FyiReadOut{Workspace: c.WSKey, Seq: in.Body.Seq}
		var prev int64
		found := true
		err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(seq, 0) FROM read_marker
			WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ''`, c.Actor.ID, c.WS, scopeFYI).Scan(&prev)
		if store.IsNoRows(err) {
			found = false
		} else if err != nil {
			return nil, err
		}
		if found && in.Body.Seq <= prev && !guardFyiReadForward.Off() {
			out.Seq = prev
			return out, nil
		}
		out.Moved = true
		var previous any
		if found {
			previous, out.PreviousSeq = prev, prev
		}
		if found {
			_, err = c.Q.ExecContext(c.Ctx, `UPDATE read_marker SET seq = ?, previous_seq = ?, updated_at = ?
				WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ''`, in.Body.Seq, previous, c.Now, c.Actor.ID, c.WS, scopeFYI)
		} else {
			_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO read_marker (actor_id, workspace_id, scope, object, seq, previous_seq, updated_at)
				VALUES (?, ?, ?, '', ?, ?, ?)`, c.Actor.ID, c.WS, scopeFYI, in.Body.Seq, previous, c.Now)
		}
		if err != nil {
			return nil, err
		}
		payload := map[string]any{"seq": in.Body.Seq}
		if found {
			payload["previous_seq"] = prev
		}
		if out.EventSeq, err = c.Emit(core.EventIn{Type: "fyi.read", ObjectType: "fyi", ObjectID: c.Actor.ID, Payload: payload}); err != nil {
			return nil, err
		}
		return out, nil
	},
}
