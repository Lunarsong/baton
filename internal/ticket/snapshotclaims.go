package ticket

import (
	"context"
	"database/sql"
	"encoding/json"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The snapshot's claims block (appendix C1's claims row; slice 3 plan,
// section 5), read by SQL as liveClaims reads the holders, since ticket
// cannot import claim.

var guardSnapshotClaims = guard.Declare("snapshot_claims",
	"snapshot.get's claims block holds the ticket's live and last claims, the newest progress notes, the work pointer and the checkpoint")

// The claims block's limits: the progress notes it shows, the end reason's
// characters, and how long a holder makes progress after its newest
// checkpoint before the claim is flagged checkpoint_behind (API reference,
// C1's marking).
const (
	claimNotes        = 3
	claimReasonChars  = 120
	checkpointBehindS = 30 * 60
)

// The live claim's flags (api.ClaimBrief.Flags).
const (
	claimFlagIdle             = "idle"
	claimFlagCheckpointBehind = "checkpoint_behind"
	claimFlagForced           = "forced"
	claimFlagResumed          = "resumed"
)

// claimRow is one claim of the ticket as the block reads it.
type claimRow struct {
	brief          api.ClaimBrief
	forced, resume bool
	idle           sql.NullString
	work           sql.NullString
	sessEnded      sql.NullInt64
	sessExpires    int64
}

// snapshotClaims reads ticket id's claims block at now: its live claim and
// the one before it, or with none live its newest claim; the 3 newest
// progress notes across both, newest first, each with the quiet_until its
// renewal set, and how many notes both reported; how many claims the
// ticket has had; the newest work pointer; and,
// under the live claim, the newest hand-off its session wrote since taking
// it, as the checkpoint. With none live, on a ticket in an active state of
// cfg whose newest claim is dead, one more statement reads whether it is
// quiet; for a project whose hours are over, one more whether its person is
// asked to look at it.
func snapshotClaims(ctx context.Context, q store.Queryer, ws, now int64, cfg *workflow.Config, r *row) (api.SnapshotClaim, error) {
	id := r.ID
	var out api.SnapshotClaim
	if guardSnapshotClaims.Off() {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT c.id, c.session_id, a.handle, COALESCE(n.host_label, ''), COALESCE(rh.handle, ''), c.acting_role, c.human, c.state,
		c.taken_at, COALESCE(c.progress_at, 0), c.expires_at, c.ttl_s, COALESCE(c.ended_at, 0), c.version, COALESCE(e.handle, c.ended_by, ''),
		COALESCE(c.end_reason, ''), c.forced, c.resumed, c.idle_stop, c.work, s.ended_at, s.expires_at
		FROM claim c JOIN session s ON s.id = c.session_id JOIN actor a ON a.id = c.actor_id
		LEFT JOIN connection n ON n.id = c.connection_id LEFT JOIN actor rh ON rh.id = n.responsible_human LEFT JOIN actor e ON e.id = c.ended_by
		WHERE c.workspace_id = ? AND c.ticket_id = ? ORDER BY c.taken_at DESC, c.id DESC LIMIT 2`, ws, id)
	if err != nil {
		return out, err
	}
	var list []claimRow
	for rows.Next() {
		var r claimRow
		b := &r.brief
		if err := rows.Scan(&b.ID, &b.Session, &b.Actor, &b.HostLabel, &b.Responsible, &b.Role, &b.Human, &b.State, &b.TakenAt, &b.ProgressAt,
			&b.ExpiresAt, &b.LeaseS, &b.EndedAt, &b.Version, &b.EndedBy, &b.EndReason, &r.forced, &r.resume, &r.idle, &r.work, &r.sessEnded,
			&r.sessExpires); err != nil {
			rows.Close()
			return out, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return out, err
	}
	var live *claimRow
	if r := &list[0]; r.live(now) {
		live, list = r, list[1:]
	} else {
		list = list[:1]
	}
	var ids []any
	if live != nil {
		b := live.brief
		b.EndedAt, b.EndedBy, b.EndReason = 0, "", ""
		if guardResponsible.Off() {
			b.Responsible = ""
		}
		out.Active, ids = &b, append(ids, b.ID)
	}
	if len(list) > 0 {
		b := list[0].ended(now)
		out.Last, ids = &b, append(ids, b.ID)
	}
	if out.Progress, out.ProgressCount, err = claimProgress(ctx, q, ws, ids); err != nil {
		return out, err
	}
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ?`, ws, id).Scan(&out.ClaimsCount); err != nil {
		return out, err
	}
	for _, r := range append([]*claimRow{live}, lastOf(list)...) {
		if r != nil && r.work.Valid {
			var w api.WorkPointer
			if json.Unmarshal([]byte(r.work.String), &w) == nil {
				out.Work = &w
			}
			break
		}
	}
	if live != nil {
		return out, checkpoint(ctx, q, ws, now, id, live, &out)
	}
	if (out.Last.State == "expired" || out.Last.State == "revoked") && categoryOf(cfg.ForType(r.Type), r.State) == workflow.CategoryActive && !guardQuietFlag.Off() {
		quiet, err := QuietOf(ctx, q, ws, []string{id}, now)
		if err != nil || quiet[id] == nil {
			return out, err
		}
		if out.Quiet, err = quiet[id].view(cfg, now); err == nil && out.Quiet == nil && r.Type == cfg.ArcType() {
			out.Quiet, err = quiet[id].asked(ctx, q, cfg, now)
		}
		return out, err
	}
	return out, nil
}

// live says whether the claim is live at now (LiveClaimCond).
func (r *claimRow) live(now int64) bool {
	return r.brief.State == "active" && r.brief.ExpiresAt > now && !r.sessEnded.Valid && r.sessExpires > now
}

// ended is the claim as the last claim: one still active but dead shows the
// state and time the reaper records for it (expired at its expiry, or
// revoked when its session closed first), and the end reason is cut to
// claimReasonChars characters. It names no responsible human: the claim
// line names the live claim's alone.
func (r *claimRow) ended(now int64) api.ClaimBrief {
	b := r.brief
	b.ExpiresAt, b.LeaseS, b.Responsible = 0, 0, ""
	if b.State == "active" {
		closed := r.sessExpires
		if r.sessEnded.Valid && r.sessEnded.Int64 < closed {
			closed = r.sessEnded.Int64
		}
		if closed > now || r.brief.ExpiresAt <= closed {
			b.State, b.EndedAt, b.EndReason = "expired", r.brief.ExpiresAt, "lease"
		} else {
			b.State, b.EndedAt, b.EndReason = "revoked", closed, "session_ended"
		}
		b.EndedBy = "system"
	}
	if v, cut := cutRunes(b.EndReason, claimReasonChars); cut {
		b.EndReason, b.Truncated = v+"…", true
	}
	return b
}

func lastOf(list []claimRow) []*claimRow {
	if len(list) == 0 {
		return nil
	}
	return []*claimRow{&list[0]}
}

// claimProgress is the newest claimNotes progress notes the claims ids
// reported, newest first, each with its renewal's quiet_until, and how many
// notes they reported in all; a renewal without a note is not one.
func claimProgress(ctx context.Context, q store.Queryer, ws int64, ids []any) ([]api.ClaimProgress, int, error) {
	if len(ids) == 0 {
		return nil, 0, nil
	}
	in := "?"
	if len(ids) == 2 {
		in = "?, ?"
	}
	notes := `FROM event WHERE workspace_id = ? AND object_id IN (` + in + `)
		AND type || '' = 'claim.renewed' AND redacted = 0 AND payload LIKE '%"note":%'`
	args := append([]any{ws}, ids...)
	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) `+notes, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	// With seq bare, SQLite walks the workspace's every event back from the
	// newest, to sort nothing; +seq reads the claims' own.
	by := "+seq"
	if guardNotesByClaim.Off() {
		by = "seq"
	}
	rows, err := q.QueryContext(ctx, `SELECT at, object_id, payload `+notes+` ORDER BY `+by+` DESC LIMIT ?`, append(args, claimNotes)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []api.ClaimProgress
	for rows.Next() {
		var p api.ClaimProgress
		var payload string
		if err := rows.Scan(&p.At, &p.Claim, &payload); err != nil {
			return nil, 0, err
		}
		var n struct {
			Note       string           `json:"note"`
			QuietUntil int64            `json:"quiet_until"`
			Work       *api.WorkPointer `json:"work"`
		}
		if json.Unmarshal([]byte(payload), &n) == nil && n.Note != "" {
			p.Note, p.QuietUntil, p.Work = n.Note, n.QuietUntil, n.Work
			out = append(out, p)
		}
	}
	return out, total, rows.Err()
}

// checkpoint fills the live claim's checkpoint: whether its session wrote
// a hand-off on the ticket since taking it (as claim's handoffUnder reads
// it), the seconds since the newest such hand-off or since it was taken,
// and its flags.
func checkpoint(ctx context.Context, q store.Queryer, ws, now int64, id string, live *claimRow, out *api.SnapshotClaim) error {
	var n int
	var newest int64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(created_at), 0) FROM entry WHERE workspace_id = ? AND ticket_id = ?
		AND type = 'handoff' AND author_session_id = ? AND created_at >= ?`, ws, id, live.brief.Session, live.brief.TakenAt).
		Scan(&n, &newest); err != nil {
		return err
	}
	at := live.brief.TakenAt
	if n > 0 {
		out.HandoffSinceClaim, at = true, newest
	}
	age := max(now-at, 0) / 1000
	out.CheckpointAgeS = &age
	a := out.Active
	if live.idle.Valid {
		a.Flags = append(a.Flags, claimFlagIdle)
	}
	if a.ProgressAt-at >= checkpointBehindS*1000 {
		a.Flags = append(a.Flags, claimFlagCheckpointBehind)
	}
	if live.forced {
		a.Flags = append(a.Flags, claimFlagForced)
	}
	if live.resume {
		a.Flags = append(a.Flags, claimFlagResumed)
	}
	return nil
}

// fitClaims cuts the claims block at the floor (slice 3 plan, section 5;
// R176 CB1-G1): its free text to the bytes its Latin value at the write
// limit takes, each progress note to 200, the end reasons to 120 and the
// work pointer to 200 in all, its last path first and its head last; then,
// while the block still passes ClaimsReserve, the live claim's responsible
// human (R367), the progress notes from 3 to 2 and the end reasons to 60
// characters. Each object cut is marked; 2c's
// and 2d's parts are never cut for it. It returns how many values it cut.
func fitClaims(b *api.SnapshotClaim) int {
	n := 0
	for i := range b.Progress {
		if cutInAll(200, &b.Progress[i].Note) {
			b.Progress[i].Truncated = true
			n++
		}
	}
	briefs := []*api.ClaimBrief{b.Active, b.Last}
	for _, c := range briefs {
		if c != nil && cutInAll(claimReasonChars, &c.EndReason) {
			c.Truncated = true
			n++
		}
	}
	if b.Work != nil {
		w := *b.Work
		w.Paths = append([]string(nil), w.Paths...)
		fields := make([]*string, 0, len(w.Paths)+2)
		for i := len(w.Paths) - 1; i >= 0; i-- {
			fields = append(fields, &w.Paths[i])
		}
		if cutInAll(200, append(fields, &w.Branch, &w.Head)...) {
			n++
		}
		b.Work = &w
	}
	if claimsSize(b) <= ClaimsReserve {
		return n
	}
	if a := b.Active; a != nil && a.Responsible != "" {
		a.Responsible, a.Truncated = "", true
		if n++; claimsSize(b) <= ClaimsReserve {
			return n
		}
	}
	if len(b.Progress) > 2 {
		b.Progress = b.Progress[:2]
		n++
	}
	for _, c := range briefs {
		if c != nil && cutInAll(60, &c.EndReason) {
			c.Truncated = true
			n++
		}
	}
	return n
}

// claimsSize is the block's bytes beyond an empty block's.
func claimsSize(b *api.SnapshotClaim) int {
	return encodedLen(b) - encodedLen(&api.SnapshotClaim{})
}
