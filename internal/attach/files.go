package attach

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/core"
	"baton/internal/decode"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// The guards of serving (slice 4 plan, section 4; S4R-22).
var (
	guardSandbox     = guard.Declare("content_sandbox", "a file is served without nosniff and the sandboxing policy, so a browser may run it")
	guardTypeSniffed = guard.Declare("type_sniffed", "a file is served as the type its name or sender claims rather than the one sniffed from its bytes, an image inline whatever its bytes")
	guardNoFrame     = guard.Declare("content_no_frame", "a file is served without frame-ancestors 'none', so another site may frame it")
	guardDisposition = guard.Declare("content_disposition", "a file's name is joined into Content-Disposition as a string rather than encoded")
	guardRevalidate  = guard.Declare("content_revalidate", "a file's answer may be cached without revalidation, so a redacted file still shows from a cache")
	guardGone        = guard.Declare("content_gone", "a redacted or withdrawn file's bytes are served")
)

// pageMax is a page of rows' most bytes (appendix C2).
const pageMax = 8 << 10

// row is an attachment as its row holds it, with its ticket's key and its
// blob's thumbnail state.
type row struct {
	ID, TicketID, TicketKey, Entry string
	SHA256, Filename, MediaType    string
	Kind                           string
	Size                           int64
	Meta                           string
	Linted                         bool
	Ruleset                        int64
	Inside                         string
	Lines, Width, Height, Frames   int
	Title                          string
	Files                          int
	CreatedSeq, CreatedAt          int64
	CreatedBy                      string
	RedactedSeq, RedactedAt        int64
	WithdrawnSeq, WithdrawnAt      int64
	ThumbState                     string
	Version                        int64
}

const rowColumns = `a.id, a.ticket_id, w.key || '-' || CAST(t.number AS TEXT), COALESCE(a.entry_id, ''), a.blob_sha256, a.filename,
	a.media_type, a.kind, a.size, a.meta, a.linted, a.lint_ruleset_version, COALESCE(a.linted_inside, ''), COALESCE(a.lines, 0),
	COALESCE(a.width, 0), COALESCE(a.height, 0), COALESCE(a.frames, 0), a.created_seq, a.created_at, a.created_by,
	COALESCE(a.redacted_seq, b.redacted_seq, 0), COALESCE(a.redacted_at, b.redacted_at, 0), COALESCE(a.withdrawn_seq, 0),
	COALESCE(a.withdrawn_at, 0), b.thumb_state, a.version, COALESCE(a.title, ''), COALESCE(a.files, 0)`

const rowFrom = ` FROM attachment a JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
	JOIN workspace w ON w.id = a.workspace_id
	JOIN blob b ON b.workspace_id = a.workspace_id AND b.sha256 = a.blob_sha256`

func scanRow(sc interface{ Scan(...any) error }) (*row, error) {
	r := &row{}
	var linted int64
	err := sc.Scan(&r.ID, &r.TicketID, &r.TicketKey, &r.Entry, &r.SHA256, &r.Filename, &r.MediaType, &r.Kind, &r.Size, &r.Meta, &linted,
		&r.Ruleset, &r.Inside, &r.Lines, &r.Width, &r.Height, &r.Frames, &r.CreatedSeq, &r.CreatedAt, &r.CreatedBy, &r.RedactedSeq,
		&r.RedactedAt, &r.WithdrawnSeq, &r.WithdrawnAt, &r.ThumbState, &r.Version, &r.Title, &r.Files)
	r.Linted = linted != 0
	return r, err
}

// state is the attachment's state as reads give it.
func (r *row) state() string {
	switch {
	case r.RedactedSeq > 0:
		return api.AttachmentRedacted
	case r.WithdrawnSeq > 0:
		return api.AttachmentWithdrawn
	case r.ThumbState == api.AttachmentPending, r.ThumbState == api.AttachmentNoPreview:
		return r.ThumbState
	}
	return api.AttachmentReady
}

func (r *row) live() bool { return r.RedactedSeq == 0 && r.WithdrawnSeq == 0 }

// loadRow reads one attachment of a ticket: an id of another ticket is the
// 404 of an unknown id.
func loadRow(ctx context.Context, q store.Queryer, ws int64, ticketKey, id string) (*row, error) {
	r, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+rowFrom+" WHERE a.workspace_id = ? AND a.id = ?", ws, id))
	if store.IsNoRows(err) || (err == nil && r.TicketKey != ticketKey) {
		return nil, problem.NotFound("Attachment " + id + " on " + ticketKey)
	}
	return r, err
}

// gone is 410 for a redacted or withdrawn attachment, saying who and
// when.
func gone(ctx context.Context, q store.Queryer, ws int64, r *row) error {
	seq, at, what := r.RedactedSeq, r.RedactedAt, "redacted"
	if r.RedactedSeq == 0 {
		seq, at, what = r.WithdrawnSeq, r.WithdrawnAt, "withdrawn"
	}
	by := handleAt(ctx, q, ws, seq)
	p := problem.Gone(fmt.Sprintf("Attachment %s was %s by %s on %s.", r.ID, what, by, time.UnixMilli(at).UTC().Format("2 Jan 2006 15:04 UTC")))
	if what == "redacted" {
		p.Fix = "Its bytes are gone; ask an admin why it was redacted."
	} else {
		p.Fix = "Its uploader took it back; ask them to attach the right file."
	}
	return p.With("state", what)
}

// handleAt is the handle of the actor of a workspace's event.
func handleAt(ctx context.Context, q store.Queryer, ws, seq int64) string {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = ? AND seq = ?", ws, seq).Scan(&raw); err != nil {
		return "an admin"
	}
	var a api.Actor
	if json.Unmarshal([]byte(raw), &a) != nil || a.Handle == "" {
		return "an admin"
	}
	return a.Handle
}

// handles maps actor ids to handles.
func handles(ctx context.Context, q store.Queryer, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if _, ok := out[id]; ok {
			continue
		}
		var h string
		err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h)
		if store.IsNoRows(err) {
			h = "system"
		} else if err != nil {
			return nil, err
		}
		out[id] = h
	}
	return out, nil
}

// cited lists the places that cite an attachment, from attachment_ref.
func cited(ctx context.Context, q store.Queryer, ws int64, id string) ([]api.AttachmentPlace, error) {
	rows, err := q.QueryContext(ctx, `SELECT object, object_id, place FROM attachment_ref WHERE workspace_id = ? AND attachment_id = ?
		ORDER BY seq, object, object_id, place`, ws, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.AttachmentPlace
	for rows.Next() {
		var p api.AttachmentPlace
		if err := rows.Scan(&p.Object, &p.ID, &p.Place); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// placeText names a place that cites an attachment, as attachment.list's
// used_in shows it: an arc's pictures in words (R378), any other place by
// its object and id.
func placeText(p api.AttachmentPlace) string {
	if p.Object == ticket.PicturesRefObject {
		return "the arc's pictures"
	}
	return p.Object + " " + p.ID
}

// listAttachments is attachment.list: a ticket's attachments, newest
// first, filtered, each row at most 360 bytes with its filename cut first,
// a page at most 8 KB keeping one row, continued with next_cursor.
func listAttachments(ctx context.Context, c *core.ReadCmd, in *api.AttachmentListIn) (*api.AttachmentListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	state := in.State
	if state == "" {
		state = "live"
	}
	filter := in.Key + "|" + state + "|" + in.Kind + "|" + in.Entry
	var after int64 = -1
	if in.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		head, seq, ok := strings.Cut(string(raw), "#")
		n, perr := strconv.ParseInt(seq, 10, 64)
		if err != nil || !ok || head != filter || perr != nil {
			return nil, problem.Validation("cursor", "The cursor is not one this server issued for these filters; start again without it.")
		}
		after = n
	}
	var out *api.AttachmentListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		where := " WHERE a.workspace_id = ? AND a.ticket_id = ?"
		args := []any{c.WS, ref.ID}
		switch state {
		case "live":
			where += " AND a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL AND b.redacted_seq IS NULL"
		case "withdrawn":
			where += " AND a.withdrawn_seq IS NOT NULL"
		case "redacted":
			where += " AND (a.redacted_seq IS NOT NULL OR b.redacted_seq IS NOT NULL)"
		}
		if in.Kind != "" {
			where += " AND a.kind = ?"
			args = append(args, in.Kind)
		}
		if in.Entry != "" {
			where += " AND a.entry_id = ?"
			args = append(args, in.Entry)
		}
		var total int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*)"+rowFrom+where, args...).Scan(&total); err != nil {
			return err
		}
		if after >= 0 {
			where += " AND a.created_seq < ?"
			args = append(args, after)
		}
		rs, err := q.QueryContext(ctx, "SELECT "+rowColumns+rowFrom+where+" ORDER BY a.created_seq DESC LIMIT ?", append(args, limit+1)...)
		if err != nil {
			return err
		}
		var page []*row
		for rs.Next() {
			r, err := scanRow(rs)
			if err != nil {
				rs.Close()
				return err
			}
			page = append(page, r)
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		ids := make([]string, 0, len(page))
		for _, r := range page {
			ids = append(ids, r.CreatedBy)
		}
		names, err := handles(ctx, q, ids)
		if err != nil {
			return err
		}
		out = &api.AttachmentListOut{Ticket: ref.Key, Attachments: []api.AttachmentRow{}, Total: total, AsOfSeq: head}
		budget := pageMax
		for i, r := range page {
			places, err := cited(ctx, q, c.WS, r.ID)
			if err != nil {
				return err
			}
			var redactedBy string
			if r.RedactedSeq > 0 {
				redactedBy = handleAt(ctx, q, c.WS, r.RedactedSeq)
			}
			row := listRow(r, names[r.CreatedBy], redactedBy, places, c.Actor.ID, c.Now)
			if in.Meta && r.live() {
				withMeta(&row, r)
			}
			b, err := json.Marshal(row)
			if err != nil {
				return err
			}
			if i > 0 && budget-len(b) < 200 {
				more = true
				page = page[:i]
				break
			}
			budget -= len(b) + 1
			out.Attachments = append(out.Attachments, row)
		}
		if more && len(out.Attachments) > 0 {
			last := page[len(out.Attachments)-1]
			out.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(filter + "#" + strconv.FormatInt(last.CreatedSeq, 10)))
		}
		return nil
	})
	return out, err
}

// listRow is one row, cut to 360 bytes: its filename first. A redacted
// row names who redacted it (redactedBy) and when.
func listRow(r *row, by, redactedBy string, places []api.AttachmentPlace, caller string, now int64) api.AttachmentRow {
	out := api.AttachmentRow{ID: r.ID, Filename: r.Filename, Kind: r.Kind, MediaType: r.MediaType, Size: r.Size, State: r.state(),
		Linted: r.Linted, Width: r.Width, Height: r.Height, Lines: r.Lines, Entry: r.Entry, By: by, At: r.CreatedAt, Used: len(places),
		Title: r.Title, Files: r.Files}
	if r.RedactedSeq > 0 {
		out.RedactedBy, out.RedactedAt = redactedBy, r.RedactedAt
	}
	if len(places) > 0 {
		out.UsedIn = placeText(places[0])
	}
	out.Withdrawable = r.live() && r.CreatedBy == caller && now-r.CreatedAt <= api.AttachmentWithdrawMs && len(places) == 0
	if r.live() {
		out.SHA256 = api.HashPrefix(r.SHA256)
	}
	for {
		b, _ := json.Marshal(out)
		over := len(b) - api.AttachmentRowMax
		if over <= 0 {
			return out
		}
		switch {
		case utf8.RuneCountInString(out.Title) > 8:
			out.Title = cutChars(out.Title, max(8, utf8.RuneCountInString(out.Title)-over-1))
			out.Truncated = true
		case utf8.RuneCountInString(out.Filename) > 8:
			out.Filename = cutChars(out.Filename, max(8, utf8.RuneCountInString(out.Filename)-over-1))
			out.Truncated = true
		case out.UsedIn != "":
			out.UsedIn = ""
			out.Truncated = true
		case out.By != "" && len(out.By) > 8:
			out.By = cutChars(out.By, 8)
			out.Truncated = true
		default:
			return out
		}
	}
}

// cutChars cuts s to n characters, the last of them "…".
func cutChars(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:max(n-1, 0)]) + "…"
}

// getAttachment is attachment.get: the attachment whole, at most 10 places
// that cite it and their count, and with max_chars a text file's start.
func (s *service) getAttachment(ctx context.Context, c *core.ReadCmd, in *api.AttachmentGetIn) (*api.AttachmentGetOut, error) {
	var out *api.AttachmentGetOut
	var r *row
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		if _, err := ticket.ReadRef(ctx, q, c.WS, in.Key); err != nil {
			return err
		}
		var err error
		r, err = loadRow(ctx, q, c.WS, in.Key, in.ID)
		if err != nil {
			return err
		}
		if !r.live() && !guardGone.Off() {
			return gone(ctx, q, c.WS, r)
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		places, err := cited(ctx, q, c.WS, r.ID)
		if err != nil {
			return err
		}
		names, err := handles(ctx, q, []string{r.CreatedBy})
		if err != nil {
			return err
		}
		v := api.AttachmentView{ID: r.ID, Ticket: r.TicketKey, Entry: r.Entry, Filename: r.Filename, Kind: r.Kind, MediaType: r.MediaType,
			Size: r.Size, SHA256: r.SHA256, State: r.state(), Linted: r.Linted, Ruleset: int(r.Ruleset), LintedInside: r.Inside, Lines: r.Lines,
			Width: r.Width, Height: r.Height, Frames: r.Frames, Title: r.Title, Files: r.Files, CitedCount: len(places), Cited: []api.AttachmentPlace{}}
		v.Uploaded = api.Changed{At: r.CreatedAt, Seq: r.CreatedSeq, By: api.Actor{Handle: names[r.CreatedBy]}}
		_ = json.Unmarshal([]byte(r.Meta), &v.Meta)
		for i, p := range places {
			if i == 10 {
				break
			}
			p.Ticket = r.TicketKey
			v.Cited = append(v.Cited, p)
		}
		out = &api.AttachmentGetOut{Attachment: v, AsOfSeq: head}
		return nil
	})
	if err != nil {
		return nil, err
	}
	fitView(&out.Attachment)
	if in.MaxChars > 0 && r.Kind == api.AttachmentText {
		text, more, err := s.textStart(ctx, c.WS, r, in.MaxChars)
		if err != nil {
			return nil, err
		}
		out.Attachment.Text, out.Attachment.TextTruncated = text, more
	}
	return out, nil
}

// withMeta adds a live row's metadata and what an archive's lint read, as
// attachment.get's view carries them (fitView), for a list read with meta.
func withMeta(out *api.AttachmentRow, r *row) {
	v := api.AttachmentView{LintedInside: r.Inside}
	_ = json.Unmarshal([]byte(r.Meta), &v.Meta)
	fitView(&v)
	out.Meta, out.LintedInside = v.Meta, v.LintedInside
}

// fitView cuts a view to 2 KB as attachment.get sends it without its
// text: the meta values, then the places that cite it, then the filename;
// then each value to a character and, as a last step, the names.
func fitView(v *api.AttachmentView) {
	size := func() int {
		b, _ := json.Marshal(api.AttachmentGetOut{Attachment: *v, AsOfSeq: 999_999_999_999})
		return len(b)
	}
	// longest is the metadata name whose value, or the name itself, is
	// longest, the first by name of equals.
	longest := func(names bool) string {
		best, n := "", 0
		for k, val := range v.Meta {
			l := utf8.RuneCountInString(val)
			if names {
				l = utf8.RuneCountInString(k)
			}
			if l > n || l == n && k < best {
				best, n = k, l
			}
		}
		return best
	}
	// cutValues halves the longest value while the view is over and some
	// value is longer than floor.
	cutValues := func(floor int) {
		for size() > api.AttachmentGetMax {
			k := longest(false)
			n := utf8.RuneCountInString(v.Meta[k])
			if k == "" || n <= floor {
				return
			}
			v.Meta[k] = cutChars(v.Meta[k], max(n/2, floor))
		}
	}
	for size() > api.AttachmentGetMax && len(v.Cited) > 3 {
		v.Cited = v.Cited[:len(v.Cited)-1]
	}
	cutValues(16)
	for size() > api.AttachmentGetMax && len(v.Cited) > 0 {
		v.Cited = v.Cited[:len(v.Cited)-1]
	}
	if over := size() - api.AttachmentGetMax; over > 0 {
		v.Filename = cutChars(v.Filename, max(16, utf8.RuneCountInString(v.Filename)-over-1))
	}
	// Then each value to a character, and as a last step the names.
	cutValues(1)
	for size() > api.AttachmentGetMax {
		k := longest(true)
		n := utf8.RuneCountInString(k)
		short := cutChars(k, max(n/2, 8))
		if _, taken := v.Meta[short]; k == "" || n <= 8 || taken {
			break
		}
		v.Meta[short] = v.Meta[k]
		delete(v.Meta, k)
	}
}

// textStart reads a text attachment's first n characters as UTF-8.
func (s *service) textStart(ctx context.Context, ws int64, r *row, n int) (string, bool, error) {
	st := Store()
	if st == nil {
		return "", false, problem.StorageUnavailable("No attachment store is open.")
	}
	rc, size, err := st.Open(ctx, blobstore.Key(ws, r.SHA256))
	if err != nil {
		return "", false, storageProblem(err)
	}
	defer rc.Close()
	var meta map[string]string
	_ = json.Unmarshal([]byte(r.Meta), &meta)
	return decode.TextStart(rc, size, meta["charset"], n)
}

// fileOut fills the headers every file answer carries. An answer at an
// address whose v names the current content may be kept without
// revalidation: a redacted or withdrawn file answers 410 before this, and
// the refs and rows carry the hash only while the file is live.
func fileOut(contentType, disposition, etag string, current bool) *api.AttachmentFileOut {
	o := &api.AttachmentFileOut{ContentType: contentType, ContentDisposition: disposition, ETag: etag, CacheControl: "private, no-cache",
		ContentSecurity: "sandbox; default-src 'none'; frame-ancestors 'none'", NoSniff: "nosniff", ResourcePolicy: "same-origin"}
	if current {
		o.CacheControl = "private, max-age=31536000, immutable"
	}
	if guardNoFrame.Off() {
		o.ContentSecurity = "sandbox; default-src 'none'"
	}
	if guardSandbox.Off() {
		o.ContentSecurity, o.NoSniff = "", ""
	}
	if guardRevalidate.Off() {
		o.CacheControl = "public, max-age=31536000, immutable"
	}
	return o
}

// namesContent reports whether an address's v names a live file's current
// content: the first 12 hexadecimal digits of its SHA-256.
func namesContent(v string, r *row) bool {
	return r.live() && len(r.SHA256) >= 12 && v == api.HashPrefix(r.SHA256)
}

// matches reports whether an If-None-Match names the ETag.
func matches(ifNoneMatch, etag string) bool {
	for _, t := range strings.Split(ifNoneMatch, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == etag || t == "*" {
			return true
		}
	}
	return false
}

// disposition is Content-Disposition with the filename encoded as RFC
// 6266 gives it, never joined as a string; a name it cannot encode falls
// back to its printable ASCII.
func disposition(kind, filename string) string {
	if guardDisposition.Off() {
		return kind + `; filename="` + filename + `"`
	}
	if v := mime.FormatMediaType(kind, map[string]string{"filename": filename}); v != "" {
		return v
	}
	var b strings.Builder
	for _, r := range filename {
		if r >= 0x20 && r < 0x7F && r != '"' && r != '\\' {
			b.WriteRune(r)
		}
	}
	name := b.String()
	if name == "" {
		name = "attachment"
	}
	if v := mime.FormatMediaType(kind, map[string]string{"filename": name}); v != "" {
		return v
	}
	return kind
}

// rasterTypes are the types served inline.
var rasterTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// content is attachment.content: the bytes from Baton's origin, streamed,
// never executed: a raster picture inline as its sniffed type, a text as
// text/plain and anything else as application/octet-stream, both as a
// download; 304 while the client's copy is current, 410 once redacted or
// withdrawn.
func (s *service) content(ctx context.Context, c *core.ReadCmd, in *api.AttachmentContentIn) (*api.AttachmentFileOut, error) {
	var r *row
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		if _, err := ticket.ReadRef(ctx, q, c.WS, in.Key); err != nil {
			return err
		}
		var err error
		r, err = loadRow(ctx, q, c.WS, in.Key, in.ID)
		if err != nil {
			return err
		}
		if !r.live() && !guardGone.Off() {
			return gone(ctx, q, c.WS, r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ctype, disp := "application/octet-stream", "attachment"
	switch {
	case guardTypeSniffed.Off():
		ctype, disp = mime.TypeByExtension(fileExt(r.Filename)), "inline"
		if ctype == "" {
			ctype = "text/html"
		}
	case rasterTypes[r.MediaType] && r.Kind == api.AttachmentImage:
		ctype, disp = r.MediaType, "inline"
	case r.Kind == api.AttachmentText:
		ctype = "text/plain"
		var meta map[string]string
		_ = json.Unmarshal([]byte(r.Meta), &meta)
		if cs := meta["charset"]; cs != "" && mime.FormatMediaType("text/plain", map[string]string{"charset": cs}) != "" {
			ctype = mime.FormatMediaType("text/plain", map[string]string{"charset": cs})
		}
	}
	etag := `"` + r.SHA256 + `"`
	out := fileOut(ctype, disposition(disp, r.Filename), etag, namesContent(in.V, r))
	if matches(in.IfNoneMatch, etag) {
		out.NotModified = true
		return out, nil
	}
	key := blobstore.Key(c.WS, r.SHA256)
	out.Open = func() (io.ReadCloser, int64, error) {
		st := Store()
		if st == nil {
			return nil, 0, problem.StorageUnavailable("No attachment store is open.")
		}
		rc, n, err := st.Open(context.WithoutCancel(ctx), key)
		if err != nil {
			return nil, 0, storageProblem(err)
		}
		return rc, n, nil
	}
	return out, nil
}

func fileExt(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i:]
	}
	return ""
}

// thumbnail is attachment.thumbnail: a picture's thumbnail of 400 or 800
// pixels on its long side, as a PNG; 404 while it has none, 410 once
// redacted or withdrawn.
func (s *service) thumbnail(ctx context.Context, c *core.ReadCmd, in *api.AttachmentThumbnailIn) (*api.AttachmentFileOut, error) {
	size := in.Size
	if size != api.ThumbLarge {
		size = api.ThumbSmall
	}
	var r *row
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		if _, err := ticket.ReadRef(ctx, q, c.WS, in.Key); err != nil {
			return err
		}
		var err error
		r, err = loadRow(ctx, q, c.WS, in.Key, in.ID)
		if err != nil {
			return err
		}
		if !r.live() && !guardGone.Off() {
			return gone(ctx, q, c.WS, r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if (r.Kind != api.AttachmentImage && r.Kind != api.AttachmentPage) || r.ThumbState != api.AttachmentReady {
		what := "is no picture"
		switch r.ThumbState {
		case api.AttachmentPending:
			what = "has no thumbnail yet: it is on its way"
		case api.AttachmentNoPreview:
			what = "has no preview: it is too large to draw, or its frames cannot be drawn"
		}
		p := problem.NotFound("A thumbnail of " + r.ID)
		p.Detail = fmt.Sprintf("Attachment %s %s.", r.ID, what)
		p.Fix = "Open the file itself through its content."
		return nil, p
	}
	etag := fmt.Sprintf(`"%s-%d"`, r.SHA256, size)
	out := fileOut("image/png", disposition("inline", strings.TrimSuffix(r.Filename, fileExt(r.Filename))+".png"), etag, namesContent(in.V, r))
	if matches(in.IfNoneMatch, etag) {
		out.NotModified = true
		return out, nil
	}
	key := blobstore.ThumbKey(c.WS, r.SHA256, size)
	out.Open = func() (io.ReadCloser, int64, error) {
		st := Store()
		if st == nil {
			return nil, 0, problem.StorageUnavailable("No attachment store is open.")
		}
		rc, n, err := st.Open(context.WithoutCancel(ctx), key)
		if err != nil {
			return nil, 0, storageProblem(err)
		}
		return rc, n, nil
	}
	return out, nil
}
