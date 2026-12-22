package attach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"baton/internal/blobstore"
	"baton/internal/check"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/thumb"
)

// CheckGroup is the group of the attachment checks.
const CheckGroup = "attachment"

// guardPresent is the check that the store holds what the rows say.
var guardPresent = guard.Declare("blob_present", "the check of the store passes whatever the store holds")

// The checks read only attachments an upload recorded: a row a test
// inserts directly (apitest.InsertAttachment) carries created_seq 0 and no
// event.

// Checks returns the attachment checks (slice 4 plan, section 3): every
// attachment event names an attachment of its workspace; each recorded
// attachment has exactly one attachment.uploaded; replaying the events
// rebuilds every row; each workspace's stored_bytes is the size of its
// live blobs, each hash once; and the store holds every live blob, and
// neither a redacted one's bytes nor, once its job has run, those of a
// hash left only by withdrawn attachments.
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("an attachment event naming no attachment of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'attachment' AND NOT EXISTS (SELECT 1 FROM attachment a
			 WHERE a.workspace_id = e.workspace_id AND a.id = e.object_id)`),
		check.CountZero("an attachment without exactly one attachment.uploaded", CheckGroup,
			`SELECT COUNT(*) FROM attachment a WHERE a.created_seq > 0 AND (SELECT COUNT(*) FROM event e WHERE e.workspace_id = a.workspace_id
			 AND e.object_id = a.id AND e.type || '' = 'attachment.uploaded') <> 1`),
		check.CountZero("an attachment whose blob is of another size", CheckGroup,
			`SELECT COUNT(*) FROM attachment a JOIN blob b ON b.workspace_id = a.workspace_id AND b.sha256 = a.blob_sha256
			 WHERE a.size <> b.size`),
		{Name: "an attachment row that its events do not rebuild", Group: CheckGroup, Run: Replay},
		{Name: "a workspace's stored_bytes other than its live blobs' sizes", Group: CheckGroup, Run: storedBytes},
		{Name: "a stored file the rows do not account for (blob_present)", Group: CheckGroup, Run: blobPresent},
	}
}

// wantRow is an attachment as its events rebuild it.
type wantRow struct {
	Ticket, Entry, SHA256, MediaType, Kind, Filename string
	Title                                            string
	Files                                            int
	Size                                             int64
	Meta                                             map[string]string
	Linted                                           bool
	Ruleset                                          int64
	Inside                                           string
	Lines, Width, Height, Frames                     int
	CreatedSeq, WithdrawnSeq, Version                int64
}

// Replay rebuilds every recorded attachment from its events and compares
// it with its row. An event a redaction replaced is not read for the
// text it carried: the row then holds the redaction's marker.
func Replay(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT e.workspace_id, e.object_id, e.seq, e.type, e.payload, e.redacted FROM event e
		WHERE e.object_type = 'attachment' ORDER BY e.workspace_id, e.seq`)
	if err != nil {
		return err
	}
	want := map[string]*wantRow{}
	redacted := map[string]bool{}
	for rows.Next() {
		var ws, seq, red int64
		var id, typ, payload string
		if err := rows.Scan(&ws, &id, &seq, &typ, &payload, &red); err != nil {
			rows.Close()
			return err
		}
		key := fmt.Sprintf("%d/%s", ws, id)
		switch typ {
		case EventUploaded:
			if red != 0 {
				redacted[key] = true
				want[key] = &wantRow{CreatedSeq: seq, Version: 1}
				continue
			}
			var p uploadedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				rows.Close()
				return fmt.Errorf("event %d/%d: %w", ws, seq, err)
			}
			want[key] = &wantRow{Ticket: p.Ticket, Entry: p.Entry, SHA256: p.SHA256, MediaType: p.MediaType, Kind: p.Kind, Filename: p.Filename,
				Size: p.Size, Meta: p.Meta, Linted: p.Linted, Ruleset: p.Ruleset, Inside: p.Inside, Lines: p.Lines, Width: p.Width,
				Height: p.Height, Frames: p.Frames, Title: p.Title, Files: p.Files, CreatedSeq: seq, Version: 1}
		case EventWithdrawn:
			if w := want[key]; w != nil {
				w.WithdrawnSeq = seq
				w.Version++
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ar, err := q.QueryContext(ctx, "SELECT a.workspace_id, "+rowColumns+rowFrom+" WHERE a.created_seq > 0")
	if err != nil {
		return err
	}
	defer ar.Close()
	var errs []error
	seen := 0
	for ar.Next() {
		var ws int64
		r := &row{}
		var linted int64
		if err := ar.Scan(&ws, &r.ID, &r.TicketID, &r.TicketKey, &r.Entry, &r.SHA256, &r.Filename, &r.MediaType, &r.Kind, &r.Size, &r.Meta,
			&linted, &r.Ruleset, &r.Inside, &r.Lines, &r.Width, &r.Height, &r.Frames, &r.CreatedSeq, &r.CreatedAt, &r.CreatedBy,
			&r.RedactedSeq, &r.RedactedAt, &r.WithdrawnSeq, &r.WithdrawnAt, &r.ThumbState, &r.Version, &r.Title, &r.Files); err != nil {
			return err
		}
		r.Linted = linted != 0
		seen++
		key := fmt.Sprintf("%d/%s", ws, r.ID)
		w := want[key]
		if w == nil {
			errs = append(errs, fmt.Errorf("attachment %s has no attachment.uploaded", key))
			continue
		}
		var meta map[string]string
		_ = json.Unmarshal([]byte(r.Meta), &meta)
		got := &wantRow{Ticket: r.TicketKey, Entry: r.Entry, SHA256: r.SHA256, MediaType: r.MediaType, Kind: r.Kind, Filename: r.Filename,
			Size: r.Size, Meta: meta, Linted: r.Linted, Ruleset: r.Ruleset, Inside: r.Inside, Lines: r.Lines, Width: r.Width, Height: r.Height,
			Frames: r.Frames, Title: r.Title, Files: r.Files, CreatedSeq: r.CreatedSeq, WithdrawnSeq: r.WithdrawnSeq, Version: r.Version}
		if redacted[key] || r.RedactedSeq > 0 {
			// The marker stands in the text the redaction removed; what
			// the chain keeps must still match.
			got.Filename, got.Meta, got.Title, w.Filename, w.Meta, w.Title = "", nil, "", "", nil, ""
			if redacted[key] {
				got = &wantRow{CreatedSeq: got.CreatedSeq, WithdrawnSeq: got.WithdrawnSeq, Version: got.Version}
			}
		}
		if len(got.Meta) == 0 {
			got.Meta = nil
		}
		if len(w.Meta) == 0 {
			w.Meta = nil
		}
		if !reflect.DeepEqual(got, w) {
			errs = append(errs, fmt.Errorf("attachment %s: row %+v, events give %+v", key, *got, *w))
		}
	}
	if err := ar.Err(); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// storedBytes checks each workspace's stored_bytes against the sizes of
// its live blobs, each hash once: a blob neither redacted nor left only by
// withdrawn attachments.
func storedBytes(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT w.id, w.stored_bytes, COALESCE((SELECT SUM(b.size) FROM blob b WHERE b.workspace_id = w.id
		AND b.redacted_seq IS NULL AND EXISTS (SELECT 1 FROM attachment a WHERE a.workspace_id = b.workspace_id AND a.blob_sha256 = b.sha256
		AND a.created_seq > 0 AND a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL)), 0) FROM workspace w`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var errs []error
	for rows.Next() {
		var ws, stored, live int64
		if err := rows.Scan(&ws, &stored, &live); err != nil {
			return err
		}
		if stored != live {
			errs = append(errs, fmt.Errorf("workspace %d: stored_bytes %d, its live blobs %d", ws, stored, live))
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// blobPresent checks the registered store against the blobs (slice 4
// plan, section 3): a live blob's bytes are there, and so are its
// thumbnails once ready; a redacted blob's bytes are gone once no delete
// job is pending, and so are those of a hash left only by withdrawn
// attachments. With no store registered (a check run outside a server)
// it checks nothing.
func blobPresent(ctx context.Context, q store.Queryer) error {
	st := Store()
	if st == nil {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT b.workspace_id, b.sha256, b.media_type, b.thumb_state, COALESCE(b.redacted_seq, 0),
		(SELECT COUNT(*) FROM attachment a WHERE a.workspace_id = b.workspace_id AND a.blob_sha256 = b.sha256 AND a.withdrawn_seq IS NULL
		 AND a.redacted_seq IS NULL),
		(SELECT COUNT(*) FROM blob_job j WHERE j.workspace_id = b.workspace_id AND j.kind = 'delete' AND j.key = b.sha256)
		FROM blob b WHERE EXISTS (SELECT 1 FROM attachment a WHERE a.workspace_id = b.workspace_id AND a.blob_sha256 = b.sha256
		AND a.created_seq > 0) ORDER BY b.workspace_id, b.sha256`)
	if err != nil {
		return err
	}
	type blobState struct {
		ws                  int64
		sha, media, thumb   string
		redacted            int64
		live, deletePending int
	}
	var all []blobState
	for rows.Next() {
		var b blobState
		if err := rows.Scan(&b.ws, &b.sha, &b.media, &b.thumb, &b.redacted, &b.live, &b.deletePending); err != nil {
			rows.Close()
			return err
		}
		all = append(all, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	has := func(key string) (bool, error) {
		rc, _, err := st.Open(ctx, key)
		if errors.Is(err, blobstore.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		rc.Close()
		return true, nil
	}
	var errs []error
	for _, b := range all {
		key := blobstore.Key(b.ws, b.sha)
		there, err := has(key)
		if err != nil {
			return err
		}
		live := b.redacted == 0 && b.live > 0
		switch {
		case live && !there:
			errs = append(errs, fmt.Errorf("%s: a live blob's bytes are missing", key))
		case live && b.thumb == "ready" && strings.HasPrefix(b.media, "image/"):
			for _, size := range []int{thumb.Small, thumb.Large} {
				ok, err := has(blobstore.ThumbKey(b.ws, b.sha, size))
				if err != nil {
					return err
				}
				if !ok {
					errs = append(errs, fmt.Errorf("%s: a ready thumbnail of %d is missing", key, size))
				}
			}
		case !live && there && b.deletePending == 0:
			what := "a redacted blob's"
			if b.redacted == 0 {
				what = "a withdrawn-only blob's"
			}
			errs = append(errs, fmt.Errorf("%s: %s bytes are still stored", key, what))
		}
	}
	if guardPresent.Off() {
		return nil
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errors.Join(errs...)
}
