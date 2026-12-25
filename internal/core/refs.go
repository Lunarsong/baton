package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/store"
)

// inCommandKey marks a command's context: the one a write's phases under
// the lock run on (Cmd.Ctx).
type inCommandKey struct{}

// clockKey carries the engine's clock on a command's and a read's context.
type clockKey struct{}

// withClock returns ctx carrying clk.
func withClock(ctx context.Context, clk clock.Clock) context.Context {
	return context.WithValue(ctx, clockKey{}, clk)
}

// WithClock returns ctx carrying clk, as a command's and a read's context
// carry the engine's clock, for a context neither makes: the one a reply's
// notices are read on (R339), so they judge time as reads do.
func WithClock(ctx context.Context, clk clock.Clock) context.Context { return withClock(ctx, clk) }

// NowOf reads the time from the clock a command's or a read's context
// carries (UTC milliseconds); ok is false for any other context. It lets a
// fixed interface that takes a context and a queryer, such as claim.Live,
// judge a lease at the engine's time, which a test's fake clock sets.
func NowOf(ctx context.Context) (now int64, ok bool) {
	clk, ok := ctx.Value(clockKey{}).(clock.Clock)
	if !ok || clk == nil {
		return 0, false
	}
	return clk.NowMs(), true
}

// commandContext returns ctx marked as a command's.
func commandContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, inCommandKey{}, true)
}

// InCommand reports whether ctx is a command's: the context of a write's
// phases under the lock, from Load to Apply (Cmd.Ctx), and not its Prepare
// phase, which runs before the lock. The outbound client refuses a call
// made on it (slice 4 plan, section 4), so no network call ever holds the
// write lock.
func InCommand(ctx context.Context) bool {
	v, _ := ctx.Value(inCommandKey{}).(bool)
	return v
}

// RefPlace is where text, pictures or evidence that name attachments are
// stored (slice 4 plan, section 3's attachment_ref): the object, its id,
// the ticket it is on, and the place in it.
type RefPlace struct {
	// Object is summary, entry, decision, decision_answer or item.
	Object string
	ID     string
	// Ticket is the ticket the object is on, by its key; a decision's
	// pictures are checked against the tickets it blocks or is about.
	Ticket string
	// Place is body, options[1].images[2], looks[0], images[0] or
	// evidence[3].
	Place string
	// Name is how a refusal's detail says the place, where its writer
	// knows it by another name than Place, as "Picture 1 of option B
	// (Guest page)"; Place when empty.
	Name string
}

// AttachmentRefs resolves references to attachments in the command that
// stores them (slice 4 plan, sections 2 and 10). The attach package
// provides it and internal/app registers it, so no package that stores
// text imports attach: ticket, entry, item and decision reach attachments
// only through this.
type AttachmentRefs interface {
	// Resolve checks each reference, attachment:at_… or an attachment id,
	// against the workspace's attachments, under the lock: an unknown,
	// redacted or withdrawn one, or one of another workspace, refuses the
	// command with 422 invalid_reference naming its place. It writes an
	// attachment_ref row for each, replacing the place's earlier rows, and
	// returns what a read's refs list says of each.
	Resolve(c *Cmd, place RefPlace, refs []string) ([]api.AttachmentInfo, error)
}

var attachmentRefs atomic.Pointer[AttachmentRefs]

// UseAttachmentRefs registers the attachment-reference resolver;
// internal/app refuses to start without one. nil unregisters it (tests).
func UseAttachmentRefs(r AttachmentRefs) {
	if r == nil {
		attachmentRefs.Store(nil)
		return
	}
	attachmentRefs.Store(&r)
}

// AttachmentResolver returns the registered attachment-reference resolver,
// or nil.
func AttachmentResolver() AttachmentRefs {
	r := attachmentRefs.Load()
	if r == nil {
		return nil
	}
	return *r
}

// The forms of what a read says of the attachments it cites (slice 4 plan,
// section 5; R156).
const (
	// RefsCompact is the form on cards, rows and the current-state view:
	// id, ticket, state and size in pixels, and for a redacted one who
	// redacted it, by handle, and when.
	RefsCompact = false
	// RefsFull is the form of a whole read: with the type, who attached it
	// and when, and who redacted it.
	RefsFull = true
	// RefNameCompact is how many characters of a file name the compact
	// form keeps, with … where it cut it.
	RefNameCompact = 45
)

// AttachmentInfos reads what a read's refs say of the attachments ids
// names, in the order given, each once, through q in workspace ws: an id
// with no attachment of the workspace is left out. full adds the type, who
// attached it, and who redacted it as their compact actor.
func AttachmentInfos(ctx context.Context, q store.Queryer, ws int64, ids []string, full bool) ([]api.AttachmentInfo, error) {
	var uniq []string
	seen := map[string]bool{}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return nil, nil
	}
	args := []any{ws}
	marks := make([]string, len(uniq))
	for i, id := range uniq {
		args = append(args, id)
		marks[i] = "?"
	}
	rows, err := q.QueryContext(ctx, `SELECT a.id, w.key, t.number, a.media_type, COALESCE(a.width, 0), COALESCE(a.height, 0),
		COALESCE(b.thumb_state, ''), a.created_at, a.created_seq, COALESCE(a.redacted_seq, b.redacted_seq, 0),
		COALESCE(a.redacted_at, b.redacted_at, 0), COALESCE(a.withdrawn_seq, 0), a.blob_sha256, a.filename, a.size, a.kind, COALESCE(a.title, '')
		FROM attachment a JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
		JOIN workspace w ON w.id = a.workspace_id
		LEFT JOIN blob b ON b.workspace_id = a.workspace_id AND b.sha256 = a.blob_sha256
		WHERE a.workspace_id = ? AND a.id IN (`+strings.Join(marks, ", ")+`)`, args...)
	if err != nil {
		return nil, err
	}
	type found struct {
		info                         api.AttachmentInfo
		createdAt, createdSeq        int64
		redactedSeq, redactedAt, wdr int64
	}
	byID := map[string]*found{}
	for rows.Next() {
		f := &found{}
		var key, thumb, sha string
		var number int64
		if err := rows.Scan(&f.info.ID, &key, &number, &f.info.MediaType, &f.info.Width, &f.info.Height, &thumb,
			&f.createdAt, &f.createdSeq, &f.redactedSeq, &f.redactedAt, &f.wdr, &sha,
			&f.info.Filename, &f.info.Size, &f.info.Kind, &f.info.Title); err != nil {
			rows.Close()
			return nil, err
		}
		f.info.Ticket = key + "-" + strconv.FormatInt(number, 10)
		if name, cut := CutRunes(f.info.Filename, RefNameCompact); cut && !full {
			f.info.Filename = name + "…"
		}
		if title, cut := CutRunes(f.info.Title, RefNameCompact); cut && !full {
			f.info.Title = title + "…"
		}
		switch {
		case f.redactedSeq > 0:
			f.info.State = "redacted"
			f.info.Filename, f.info.Size, f.info.Kind, f.info.Title = "", 0, "", ""
		case f.wdr > 0:
			f.info.State = "withdrawn"
		case thumb == "pending" || thumb == "no_preview":
			f.info.State, f.info.SHA256 = thumb, api.HashPrefix(sha)
		default:
			f.info.State, f.info.SHA256 = "ready", api.HashPrefix(sha)
		}
		byID[f.info.ID] = f
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]api.AttachmentInfo, 0, len(uniq))
	for _, id := range uniq {
		f := byID[id]
		if f == nil {
			continue
		}
		info := f.info
		if full {
			by, err := eventActorAt(ctx, q, ws, f.createdSeq)
			if err != nil {
				return nil, err
			}
			info.Attached = &api.Changed{At: f.createdAt, Seq: f.createdSeq, By: by}
		} else {
			info.MediaType = ""
		}
		if f.redactedSeq > 0 {
			by, err := eventActorAt(ctx, q, ws, f.redactedSeq)
			if err != nil {
				return nil, err
			}
			info.Redacted = &api.Changed{At: f.redactedAt, Seq: f.redactedSeq, By: by}
			if !full {
				info.Redacted = &api.Changed{At: f.redactedAt, By: api.Actor{Handle: by.Handle}}
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// AttachmentName is the file name of attachment id in workspace ws, read
// through q, or "" when the workspace has no such attachment: the words of
// the line that cites it (R223).
func AttachmentName(ctx context.Context, q store.Queryer, ws int64, id string) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, "SELECT filename FROM attachment WHERE workspace_id = ? AND id = ?", ws, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// eventActorAt is the compact actor of an event of workspace ws, or the
// system's for seq 0 (a row a migration made).
func eventActorAt(ctx context.Context, q store.Queryer, ws, seq int64) (api.Actor, error) {
	if seq <= 0 {
		return api.Actor{Handle: "system", Kind: "system", Credential: "system"}, nil
	}
	var raw string
	err := q.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = ? AND seq = ?", ws, seq).Scan(&raw)
	if store.IsNoRows(err) {
		return api.Actor{}, nil
	}
	if err != nil {
		return api.Actor{}, err
	}
	var a api.Actor
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return api.Actor{}, fmt.Errorf("event %d actor: %w", seq, err)
	}
	return api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role, HostLabel: a.HostLabel,
		HostLabelReported: a.HostLabelReported, Session: a.Session}, nil
}

// RefIDs lists the attachment ids attachment_ref records for an object, in
// the order of their places, read through q in workspace ws.
func RefIDs(ctx context.Context, q store.Queryer, ws int64, object string, ids ...string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := []any{ws, object}
	marks := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		marks[i] = "?"
	}
	rows, err := q.QueryContext(ctx, `SELECT attachment_id FROM attachment_ref WHERE workspace_id = ? AND object = ? AND object_id IN (`+
		strings.Join(marks, ", ")+`) ORDER BY object_id, place, attachment_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
