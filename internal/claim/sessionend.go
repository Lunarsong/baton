package claim

import (
	"fmt"
	"net/http"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/workflow"
)

var guardSessionEndHandoff = guard.Declare("session_end_handoff",
	"session.end ends a session that holds a claim on an active ticket with no hand-off under it, without abandon")

// Unhanded reads, for session.end, the live claims session holds on
// tickets in an active state with no hand-off written under them (appendix
// A2; slice 3 plan, section 2), each as the handoff_required violation that
// refuses the end unless the caller abandons them. Each names the hand-off
// that ends its claim: handoff.write with release. It reads only the
// workspaces the command locked; a claim elsewhere is dead with its
// session, and the reaper's (EndForSessions).
func Unhanded(c *core.Cmd, session string) ([]*problem.Problem, error) {
	if guardSessionEndHandoff.Off() {
		return nil, nil
	}
	rows, err := rowsWhere(c.Ctx, c.Q, `c.state = 'active' AND c.session_id = ? ORDER BY c.workspace_id, c.id`, session)
	if err != nil {
		return nil, err
	}
	var out []*problem.Problem
	cfgs := map[int64]*workflow.Config{}
	for i := range rows {
		r := &rows[i]
		if !c.Locked(r.WS) || !r.live(c.Now) {
			continue
		}
		cfg := cfgs[r.WS]
		if cfg == nil {
			if cfg, err = config(c, r.WS); err != nil {
				return nil, err
			}
			cfgs[r.WS] = cfg
		}
		var wsKey, typ, state string
		var number, entered int64
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT w.key, t.number, t.type, t.state, t.state_entered_seq FROM ticket t
			JOIN workspace w ON w.id = t.workspace_id WHERE t.workspace_id = ? AND t.id = ?`, r.WS, r.TicketID).
			Scan(&wsKey, &number, &typ, &state, &entered); err != nil {
			return nil, err
		}
		// An arc's state is judged by the arc workflow (R222).
		if st, ok := cfg.ForType(typ).StateByName(state); !ok || st.Category != workflow.CategoryActive {
			continue
		}
		handoff, err := handoffUnder(c, r.WS, r)
		if err != nil {
			return nil, err
		}
		if handoff {
			continue
		}
		key := fmt.Sprintf("%s-%d", wsKey, number)
		p := problem.New(problem.CodeHandoffRequired, fmt.Sprintf("Your session holds %s in %s, an active state, with no hand-off under its claim.",
			key, cfg.ForType(typ).StateLabel(state)), "Write a hand-off that releases the claim (handoff.write with release), or end the session with abandon, which leaves the ticket stranded.")
		p.Field = "abandon"
		p.FixCall = handoffFix(key, entered, false)
		out = append(out, p)
	}
	return out, nil
}

// handoffFix is the fix_call of a handoff_required that ending a claim
// meets (plan section 2): handoff.write on key, entered its state at
// sequence entered, with release, or park when the caller parks.
func handoffFix(key string, entered int64, park bool) *problem.FixCall {
	body := map[string]any{"idempotency_key": fmt.Sprintf("%s:handoff:%d", key, entered), "stopped_at": "…"}
	if park {
		body["park"] = true
	} else {
		body["release"] = true
	}
	return &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/handoff", Body: body}
}
