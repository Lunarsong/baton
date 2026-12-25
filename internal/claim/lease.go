package claim

import (
	"fmt"
	"net/http"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var guardLeaseWrites = guard.Declare("lease_writes",
	"an agent's summary, field, move or hand-off write on a claimed or active ticket passes without its session's live claim")

// Require is stage 8, the lease (design 4.1, I15): on a claimed or active
// ticket, an agent's summary, field, move and hand-off writes need its
// session's live claim. A person is never refused. Another session's live
// claim answers not_holder, or claim_lost when the caller's own newest
// claim was taken over, broken or revoked, each naming the holder and its
// health. An active ticket with no live claim answers claim_expired or
// claim_lost from the caller's own newest claim; with none, a move goes on
// to stage 10, where requires_claim reports claim_required beside the
// move's other refusals, and any other write answers claim_required here.
func Require(c *core.Cmd, t *ticket.Ref, write string) error {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent || guardLeaseWrites.Off() {
		return nil
	}
	rows, err := active(c.Ctx, c.Q, t.WS, t.ID)
	if err != nil {
		return err
	}
	live := liveOf(rows, c.Now)
	if live != nil && live.SessionID == c.Actor.SessionID {
		return nil
	}
	if live == nil && t.Category != workflow.CategoryActive {
		return nil
	}
	code, err := diagnose(c, renewItem{ws: t.WS, ticketID: t.ID, key: t.Key})
	if err != nil {
		return err
	}
	if live != nil {
		cfg, err := config(c, t.WS)
		if err != nil {
			return err
		}
		if code != problem.CodeClaimLost {
			code = problem.CodeNotHolder
		}
		return heldBy(code, t.Key, live, c.Now, cfg)
	}
	switch code {
	case problem.CodeClaimExpired, problem.CodeClaimLost:
		return problem.New(code, fmt.Sprintf("Your session's claim on %s has ended, so it cannot write %s.", t.Key, writeWords(write)), "")
	}
	if write == ticket.WriteMove {
		return nil
	}
	return ClaimRequired(t.Key, fmt.Sprintf("%s is %s; writing %s needs your session's claim on it.", t.Key, t.StateLabel(), writeWords(write)), nil)
}

// ClaimRequired is the 409 of an agent's write that needs the claim it
// does not hold, with claim.take as its fix_call: body is claim.take's
// body, nil for a plain claim.
func ClaimRequired(key, detail string, body map[string]any) *problem.Problem {
	if body == nil {
		body = map[string]any{}
	}
	p := problem.New(problem.CodeClaimRequired, detail, "")
	p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/claim", Body: body}
	return p
}

func writeWords(write string) string {
	switch write {
	case ticket.WriteSummary:
		return "its summary"
	case ticket.WriteFields:
		return "its fields"
	case ticket.WriteHandoff:
		return "a hand-off"
	}
	return "a move"
}
