package ticket

import (
	"context"
	"time"

	"baton/internal/core"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/store"
)

// SignatureFix is the fix a redaction-lint match in an error's signature
// carries: the client computes the signature, so the way through is to
// send the error again from its file.
const SignatureFix = "Send the error with baton call --error-file F: the client computes its signature, with paths replaced, and sends only that."

// SignatureField is the signature's path in a ticket.create or
// ticket.update input, as stage 4 lints it.
const SignatureField = "signals.error.signature"

// The guard is read at each check, never here: a guard read during the
// package's initialisation runs before later packages declare theirs.
func init() {
	lint.UseFieldFix(SignatureField, func() string {
		if guardSignalsLint.Off() {
			return ""
		}
		return SignatureFix
	})
}

// RefusalRecorder is core's refusal recorder (find-step plan, section 4;
// R414): after a refused write rolls back, a possible_duplicate refusal is
// recorded as one agent_check row, object refusal, with the idempotency
// key as its object id and the top candidate as its ticket, so a false
// refusal an agent gives up on is counted on the Lint page and by
// similar.stats. Every other refusal records nothing. The row is written
// in its own short write after the command rolls back, holding the
// writer, at the engine's clock, which core passes on the context; like
// the security-event stream, a failure to record never changes the
// refusal.
func RefusalRecorder(st *store.Store) func(ctx context.Context, ws int64, actor *core.Actor, key string, p *problem.Problem) {
	return func(ctx context.Context, ws int64, actor *core.Actor, key string, p *problem.Problem) {
		if st == nil || p == nil || actor == nil || p.Code != problem.CodePossibleDuplicate || guardDupRefusalRecorded.Off() {
			return
		}
		cands, _ := p.Extra["candidates"].([]findCandidate)
		if len(cands) == 0 {
			return
		}
		now, ok := core.NowOf(ctx)
		if !ok {
			now = time.Now().UnixMilli()
		}
		release, err := st.AcquireWriter(ctx)
		if err != nil {
			return
		}
		defer release()
		ref, err := ReadRef(ctx, st.W, ws, cands[0].Key)
		if err != nil {
			return
		}
		_, _ = st.W.ExecContext(ctx, `INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, ws, actor.ID, p.Code, "refusal", key, ref.ID, now)
	}
}
