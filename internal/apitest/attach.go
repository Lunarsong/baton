package apitest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"baton/internal/clock"
)

// attachments counts the attachments a test inserted, so each has bytes
// of its own.
var attachments atomic.Int64

// InsertAttachment adds an attachment to a ticket as an upload's command
// leaves it, without an upload: a blob of bytes of its own, of mediaType
// and width by height pixels, its thumbnail ready, uploaded by handle. It
// returns the attachment's id. A test that stores references to files uses
// it, so it needs no upload, store or decoder; the attach module's
// resolver resolves its references.
func (w *World) InsertAttachment(t testing.TB, ticketKey, mediaType string, width, height int, handle string) string {
	t.Helper()
	ctx := context.Background()
	wsKey, number, ok := strings.Cut(ticketKey, "-")
	if !ok {
		t.Fatalf("apitest: %s is no ticket key", ticketKey)
	}
	ws := w.WS(wsKey)
	var ticketID string
	if err := w.store.R.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", ws, number).Scan(&ticketID); err != nil {
		t.Fatalf("apitest: ticket %s: %v", ticketKey, err)
	}
	n := attachments.Add(1)
	sum := sha256.Sum256([]byte(fmt.Sprintf("apitest attachment %d", n)))
	hash := hex.EncodeToString(sum[:])
	by := w.ActorID(handle)
	now := w.Clock.NowMs()
	kind := "file"
	if strings.HasPrefix(mediaType, "image/") {
		kind = "image"
	}
	w.exec(ctx, `INSERT INTO blob (workspace_id, sha256, size, media_type, storage_key, thumb_state, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, 1024, ?, ?, 'ready', ?, ?, ?, ?)`, ws, hash, mediaType, fmt.Sprintf("%d/%s", ws, hash), now, by, now, by)
	id := clock.NewID("at")
	var w0, h0 any
	if width > 0 {
		w0, h0 = width, height
	}
	w.exec(ctx, `INSERT INTO attachment (id, workspace_id, ticket_id, blob_sha256, filename, media_type, kind, size, linted, lint_ruleset_version,
		width, height, created_seq, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1024, 1, 2, ?, ?, 0, ?, ?, ?, ?)`, id, ws, ticketID, hash, fmt.Sprintf("file-%d", n), mediaType, kind, w0, h0,
		now, by, now, by)
	return id
}

// RedactAttachmentRow marks an attachment and its blob redacted, as a
// redaction's command leaves them, without the redaction.
func (w *World) RedactAttachmentRow(t testing.TB, id string) {
	t.Helper()
	ctx := context.Background()
	now := w.Clock.NowMs()
	w.exec(ctx, `UPDATE attachment SET redacted_seq = 1, redacted_at = ?, redacted_by = 'system' WHERE id = ?`, now, id)
	w.exec(ctx, `UPDATE blob SET redacted_seq = 1, redacted_at = ? WHERE sha256 = (SELECT blob_sha256 FROM attachment WHERE id = ?)`, now, id)
}
