package attach

import (
	"fmt"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// HashOf returns the SHA-256 of an attachment's bytes, read under the
// command's lock: what a redaction of the file covers (ruling 10).
func HashOf(c *core.Cmd, id string) (string, error) {
	var sha string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT blob_sha256 FROM attachment WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&sha)
	if store.IsNoRows(err) {
		return "", problem.NotFound("Attachment " + id)
	}
	return sha, err
}

// RedactBytes records, in a redaction's command, that a file's bytes are
// redacted (appendix D6; ruling 10): the blob of hash sha in the command's
// workspace, and every attachment sharing it, are marked redacted by the
// redaction's event, seq; the workspace's stored bytes lose the blob's
// size if a live attachment held it; and a delete job is queued for its
// bytes and thumbnails, which runs after commit and is retried until done.
// A re-upload of the hash is then refused (content_redacted), reads of
// each attachment answer 410, and its references show it redacted in
// place. It returns the ids of the attachments sharing the hash, in the
// order they were uploaded.
//
// Each attachment's filename and meta, in its row and in the
// attachment.uploaded event that carries them, are the redaction's to
// replace with its marker; the hash and size stay, so the chain verifies.
func RedactBytes(c *core.Cmd, sha string, seq int64) ([]string, error) {
	b, err := loadBlob(c.Ctx, c.Q, c.WS, sha)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, fmt.Errorf("no blob %s in workspace %d", sha, c.WS)
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT id FROM attachment WHERE workspace_id = ? AND blob_sha256 = ? ORDER BY created_seq", c.WS, sha)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if b.redactedSeq > 0 {
		return ids, nil
	}
	live, err := liveAttachments(c.Ctx, c.Q, c.WS, sha)
	if err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE blob SET redacted_at = ?, redacted_seq = ?, thumb_key = NULL, version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND sha256 = ?`, c.Now, seq, c.Now, c.Actor.ID, c.WS, sha); err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE attachment SET redacted_seq = ?, redacted_at = ?, redacted_by = ?,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND blob_sha256 = ? AND redacted_seq IS NULL`,
		seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID, c.WS, sha); err != nil {
		return nil, err
	}
	if live > 0 {
		if _, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET stored_bytes = stored_bytes - ? WHERE id = ?", b.size, c.WS); err != nil {
			return nil, err
		}
	}
	if err := queueJob(c.Ctx, c.Q, c.WS, jobDelete, sha, c.Now); err != nil {
		return nil, err
	}
	_, err = c.Q.ExecContext(c.Ctx, "DELETE FROM blob_job WHERE workspace_id = ? AND kind = 'thumbnail' AND key = ?", c.WS, sha)
	return ids, err
}
