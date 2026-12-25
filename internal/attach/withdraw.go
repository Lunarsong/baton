package attach

import (
	"context"
	"fmt"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// The guards of withdrawing (ruling 32).
var (
	guardWithdrawUploader = guard.Declare("withdraw_uploader", "an actor withdraws another actor's upload")
	guardWithdrawUncited  = guard.Declare("withdraw_uncited", "an upload that text, a decision or an answer cites is withdrawn")
	guardWithdrawWindow   = guard.Declare("withdraw_window", "an upload is withdrawn more than 24 hours after it was uploaded")
	guardWithdrawShared   = guard.Declare("withdraw_shared_hash", "withdrawing an upload deletes bytes another live attachment of the workspace shares")
)

// withdrawnPayload is attachment.withdrawn: the ticket it was on, and
// whether its bytes go (no live attachment shares them).
type withdrawnPayload struct {
	Ticket     string `json:"ticket"`
	BytesKept  bool   `json:"bytes_kept,omitempty"`
	StoredDown int64  `json:"stored_bytes_freed,omitempty"`
}

// withdrawTarget is the attachment withdrawn, as its command loads it.
type withdrawTarget struct {
	r      *row
	ticket *ticket.Ref
	places []api.AttachmentPlace
}

// withdrawHandler is attachment.withdraw (ruling 32): the actor who
// uploaded it, within 24 hours, while nothing cites it. The row stays,
// marked withdrawn; its bytes and thumbnails go after commit, by a job,
// unless a live attachment shares them.
func withdrawHandler() core.Write[api.AttachmentWithdrawIn, withdrawTarget, api.AttachmentWithdrawOut] {
	return core.Write[api.AttachmentWithdrawIn, withdrawTarget, api.AttachmentWithdrawOut]{
		Load: func(c *core.Cmd, in *api.AttachmentWithdrawIn) (*withdrawTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			r, err := loadRow(c.Ctx, c.Q, c.WS, in.Key, in.ID)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ObjectType, r.ID, r.ID)
			places, err := cited(c.Ctx, c.Q, c.WS, r.ID)
			if err != nil {
				return nil, err
			}
			return &withdrawTarget{r: r, ticket: ref, places: places}, nil
		},
		Authorize: func(c *core.Cmd, in *api.AttachmentWithdrawIn, t *withdrawTarget) error {
			if t.r.CreatedBy == c.Actor.ID || guardWithdrawUploader.Off() {
				return nil
			}
			by := handleAt(c.Ctx, c.Q, c.WS, t.r.CreatedSeq)
			p := problem.New(problem.CodeNotRaiser, fmt.Sprintf("Only %s, who uploaded %s, may withdraw it.", by, t.r.ID),
				"Ask "+by+" to withdraw it, or an admin to redact it.")
			p.WhoCan = &problem.WhoCan{Actors: []string{by}}
			return c.Refuse(p)
		},
		Apply: func(c *core.Cmd, in *api.AttachmentWithdrawIn, t *withdrawTarget) (*api.AttachmentWithdrawOut, error) {
			r := t.r
			if !r.live() {
				return nil, gone(c.Ctx, c.Q, c.WS, r)
			}
			if c.Now-r.CreatedAt > api.AttachmentWithdrawMs && !guardWithdrawWindow.Off() {
				return nil, problem.WithdrawWindowClosed(fmt.Sprintf("%s was uploaded %s ago; an upload is withdrawn within 24 hours.", r.ID,
					time.Duration(c.Now-r.CreatedAt)*time.Millisecond/time.Hour*time.Hour))
			}
			if len(t.places) > 0 && !guardWithdrawUncited.Off() {
				var where []string
				for _, p := range t.places {
					where = append(where, p.Object+" "+p.ID+" "+p.Place)
				}
				p := problem.AttachmentInUse(fmt.Sprintf("%s is cited in %s, so withdrawing it would leave a gap.", r.ID, strings.Join(where, ", ")), where)
				p.Fix = "Remove it from what cites it first, or ask an admin to redact it."
				return nil, p
			}
			others, err := liveAttachments(c.Ctx, c.Q, c.WS, r.SHA256)
			if err != nil {
				return nil, err
			}
			kept := others > 1 && !guardWithdrawShared.Off()
			pl := withdrawnPayload{Ticket: t.ticket.Key, BytesKept: kept}
			if !kept {
				pl.StoredDown = r.Size
			}
			seq, err := c.Emit(core.EventIn{Type: EventWithdrawn, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version + 1,
				TicketIDs: []string{t.ticket.ID}, Payload: pl})
			if err != nil {
				return nil, err
			}
			if err := ticket.Touch(c, t.ticket.ID, seq, false); err != nil {
				return nil, err
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE attachment SET withdrawn_seq = ?, withdrawn_at = ?, withdrawn_by = ?, version = version + 1,
				updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND withdrawn_seq IS NULL AND version = ?`,
				seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID, c.WS, r.ID, r.Version)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return nil, fmt.Errorf("withdrawing %s changed %d rows", r.ID, n)
			}
			if !kept {
				if _, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET stored_bytes = stored_bytes - ? WHERE id = ?", r.Size, c.WS); err != nil {
					return nil, err
				}
				if err := queueJob(c.Ctx, c.Q, c.WS, jobDelete, r.SHA256, c.Now); err != nil {
					return nil, err
				}
			}
			ack := api.AttachmentAck{ID: r.ID, SHA256: r.SHA256[:12], Size: r.Size, State: api.AttachmentWithdrawn}
			return &api.AttachmentWithdrawOut{Attachment: ack, EventSeq: seq}, nil
		},
	}
}

// queueJob queues a bookkeeping job for a hash, due at once: a thumbnail
// or a delete. A job of the same kind and hash already queued stays, and a
// thumbnail's keeps its state, which counts the tries the server ended in.
func queueJob(ctx context.Context, q store.Queryer, ws int64, kind, sha string, now int64) error {
	_, err := q.ExecContext(ctx, `INSERT INTO blob_job (workspace_id, kind, key, state, attempts, next_at, created_at, updated_at)
		VALUES (?, ?, ?, 'pending', 0, ?, ?, ?) ON CONFLICT (workspace_id, kind, key) DO UPDATE SET
		state = CASE WHEN blob_job.kind = 'thumbnail' THEN blob_job.state ELSE 'pending' END, next_at = excluded.next_at, updated_at = excluded.updated_at`, ws, kind, sha, now, now, now)
	return err
}
