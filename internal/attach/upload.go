package attach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/decode"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/thumb"
	"baton/internal/ticket"
)

// The limits of checking uploads (slice 4 plan, sections 2 and 4; ruling
// 35).
const (
	// checkSlots is how many uploads are checked at once across the
	// instance (read and linted, once their bytes are in), and checkWait
	// how long a further one waits for a slot.
	checkSlots = 4
	checkWait  = 10 * time.Second
	// actorUploads is how many uploads one actor sends at once, across
	// its credentials; a further one waits checkWait for its turn.
	actorUploads = 2
	// defaultQuota is a workspace's quota when its config sets none.
	defaultQuota = 10 << 30
)

// The guards of the upload path (slice 4 plan, sections 4 and 7).
var (
	guardLintFirst  = guard.Declare("attach_lint_first", "an upload's file is promoted and stored before its text and metadata pass the lint")
	guardPending    = guard.Declare("pending_cleaned", "a refused upload's staged file is left in the pending area")
	guardDedup      = guard.Declare("blob_dedup", "identical bytes uploaded again are stored as a second blob rather than reused")
	guardUnlinted   = guard.Declare("unlinted_default_off", "a file the lint cannot read is stored, unlinted, though the workspace has not turned unlinted binaries on")
	guardRulesMoved = guard.Declare("attach_rules_moved", "an upload checked under a ruleset that moved before its command is stored without lint_rules_changed")
	guardQuota      = guard.Declare("upload_quota", "an upload past the workspace's attachments.quota_bytes is stored")
	guardFloor      = guard.Declare("storage_floor", "an upload that leaves the disk store under storage.min_free_bytes is stored")
	guardRedacted   = guard.Declare("attach_redacted_hash", "an upload of bytes whose hash was redacted in the workspace is stored")
	guardBlobWS     = guard.Declare("blob_workspace", "identical bytes are shared between workspaces: an upload reuses another workspace's blob")
	guardSlotLate   = guard.Declare("check_slot_after_body", "an upload takes its checking slot before its body arrives, so slow bodies hold every slot")
	guardActorSends = guard.Declare("actor_uploads", "one actor sends any number of uploads at once")
	guardMetaLimits = guard.Declare("attach_meta_limits", "an upload's metadata is stored past 20 pairs, 40-character names of a-z, 0-9, '.', '-' and '_', or 200-character values")
)

// metaKey is what a metadata pair's name is made of.
var metaKey = regexp.MustCompile(api.AttachmentMetaKeyPattern)

// metaProblem refuses metadata past its limits, naming meta: at most 20
// pairs, each name 1 to 40 of a-z, 0-9, '.', '-' and '_', each value at
// most 200 characters (slice 4 plan, section 3), so attachment.get and
// the gallery hold every attachment's metadata.
func metaProblem(meta map[string]string) *problem.Problem {
	if guardMetaLimits.Off() {
		return nil
	}
	if len(meta) > api.AttachmentMetaMax {
		return problem.Validation("meta", fmt.Sprintf("The metadata has %d pairs, past %d.", len(meta), api.AttachmentMetaMax))
	}
	keys := make([]string, 0, len(meta))
	for k := range meta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !metaKey.MatchString(k) {
			return problem.Validation("meta", fmt.Sprintf("The name %q is not 1 to %d of a-z, 0-9, '.', '-' and '_'.", cutChars(k, api.AttachmentMetaKeyMax),
				api.AttachmentMetaKeyMax))
		}
		if n := utf8.RuneCountInString(meta[k]); n > api.AttachmentMetaValueMax {
			return problem.Validation("meta", fmt.Sprintf("%s's value is %d characters, past %d.", k, n, api.AttachmentMetaValueMax))
		}
	}
	return nil
}

// actorRate and workspaceRate are the bytes a minute an actor, across
// its credentials, and a workspace may upload (ruling 35).
var (
	actorRate     int64 = 200 << 20
	workspaceRate int64 = 400 << 20
)

// Upload is one file to check and store: where it goes, what its sender
// called it, and its bytes, at most Max of them.
type Upload struct {
	// Workspace is the workspace's id; Ticket and Entry the ticket's key
	// and, optionally, the entry's id it is attached to.
	Workspace int64
	Ticket    string
	Entry     string
	// Filename is its base name, and Meta its sender's name and value
	// pairs; meta's charset declares a text's charset.
	Filename string
	Meta     map[string]string
	Body     io.Reader
	Max      int64
	// UnlintedBinaries keeps a file the lint cannot read, marked not
	// linted (attachments.unlinted_binaries).
	UnlintedBinaries bool
	// Page reads the file as an interactive page (R400): a zip with
	// index.html at its root, its markup kept.
	Page bool
	// Check runs once the bytes are staged and hashed, before they are
	// read: the redacted hash, the quota and the rates refuse there.
	Check func(ctx context.Context, sha string, size int64) error
	// Slot, when set, takes one of the instance's checking slots once the
	// bytes are staged, for reading and linting them, and returns its
	// release.
	Slot func(ctx context.Context) (func(), error)
}

// Arrived is a file whose bytes have arrived whole: staged under the cap
// and hashed, and not yet read or checked. It holds nothing but its staged
// file: no checking slot, and no share of its bytes' gate.
type Arrived struct {
	u     Upload
	store blobstore.Store
	st    blobstore.Staged
	// counted: its bytes count in the rates already.
	counted bool
}

// SHA256 is the file's hash.
func (a *Arrived) SHA256() string { return a.st.SHA256 }

// Discard removes the staged file, for a write that ends without checking
// it.
func (a *Arrived) Discard(ctx context.Context) {
	if !guardPending.Off() {
		_ = a.store.Delete(context.WithoutCancel(ctx), a.st.Key)
	}
}

// Prepared is an upload checked outside the lock and promoted to its final
// key, ready for its command to insert.
type Prepared struct {
	u       Upload
	store   blobstore.Store
	sha     string
	size    int64
	file    *decode.File
	ruleset int64
	leave   func()
	// inserted is set once Insert has inserted the attachment; unneeded,
	// when set, queues the delete of bytes the upload promoted and did not
	// insert.
	inserted bool
	unneeded func(ws int64, sha string)
	// id, when set, is the attachment's id, minted before its command so
	// the texts citing it are written first (InsertOn).
	id string
}

// SHA256 is the file's hash, and IsImage whether it is a picture.
func (p *Prepared) SHA256() string { return p.sha }

func (p *Prepared) IsImage() bool { return p.file != nil && p.file.Kind == decode.KindImage }

// InsertOn inserts a file PrepareFile checked on the ticket key its
// command made, under the id id, as Insert does an upload.
func (p *Prepared) InsertOn(c *core.Cmd, key, id string) (*api.Attachment, error) {
	p.u.Ticket, p.id = key, id
	return p.Insert(c)
}

// files is the attach service a server bound, for PrepareFile.
type files struct {
	s *service
	d deps.Deps
}

var bound atomic.Pointer[files]

// ReceiveFile takes in a file that a write other than attachment.upload
// brings, before the ticket it goes on exists (doc.import's pictures,
// R340): as an upload's body arrives, in one of the actor's turns, under
// the quota and the free-space floor as they stand, and its bytes count in
// the rates. Once the write has all its files it says so
// (core.Pre.Received), then checks each with PrepareFile, or discards it.
func ReceiveFile(p *core.Pre, filename string, body io.Reader) (*Arrived, error) {
	f := bound.Load()
	if f == nil {
		return nil, problem.StorageUnavailable("No attachment store is open; nothing was stored.")
	}
	// The files before this one may have taken longer than the write's
	// time-out, which starts again only once the write has them all, so what
	// this one asks before its bytes has a time-out of its own.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(p.Ctx), max(f.d.Config.WriteTimeout, 15*time.Second))
	defer cancel()
	one := *p
	one.Ctx = ctx
	done, err := f.s.turn(&one)
	if err != nil {
		return nil, err
	}
	defer done()
	a, err := f.s.receive(&one, Upload{Workspace: p.WS, Filename: filename, Body: body})
	if err != nil {
		return nil, err
	}
	// Counted as it arrives: a write that then stalls keeps it staged.
	if err := f.s.rates.check(p.Actor.ID, p.WS, a.st.Size, time.UnixMilli(f.d.Clock.NowMs())); err != nil {
		a.Discard(ctx)
		return nil, err
	}
	a.counted = true
	return a, nil
}

// PrepareFile checks and promotes a file ReceiveFile took in, as an
// upload's Prepare phase does one: in one of the actor's turns, the
// redacted hash, the quota, a checking slot, the decode and the lint. Its
// command inserts it with InsertOn. A refused file is removed.
func PrepareFile(p *core.Pre, a *Arrived) (*Prepared, error) {
	f := bound.Load()
	if f == nil {
		a.Discard(p.Ctx)
		return nil, problem.StorageUnavailable("No attachment store is open; nothing was stored.")
	}
	done, err := f.s.turn(p)
	if err != nil {
		a.Discard(p.Ctx)
		return nil, err
	}
	defer done()
	prep, err := f.s.prepareArrived(p, a)
	if err != nil {
		return nil, err
	}
	prep.unneeded = func(ws int64, sha string) { f.s.queueUnneeded(f.d, ws, sha) }
	return prep, nil
}

// Arrive takes an upload's bytes in outside the lock: it streams them to
// the store's pending area under the cap and hashes them. It is the one
// part of an upload that waits on its sender.
func Arrive(ctx context.Context, s blobstore.Store, u Upload) (*Arrived, error) {
	if s == nil {
		return nil, problem.StorageUnavailable("No attachment store is open; nothing was stored.")
	}
	if u.Max <= 0 {
		u.Max = api.AttachmentMax
	}
	st, err := s.Stage(ctx, u.Body, u.Max)
	if errors.Is(err, blobstore.ErrTooLarge) {
		p := problem.TooLarge(fmt.Sprintf("The file is over the %d MB limit; nothing was stored.", u.Max>>20))
		p.Fix = "Attach a smaller file, or split it."
		p.Field = "file"
		return nil, p.With("limit", "size")
	}
	if err != nil {
		return nil, storageProblem(err)
	}
	return &Arrived{u: u, store: s, st: st}, nil
}

// Prepare checks a file that has arrived, outside the lock: it runs the
// upload's Check, takes its Slot, reads the bytes (decode) and lints what
// they hold with r, so nothing reaches a final key before the lint passes;
// then it promotes them to <workspace id>/<sha256>, holding the bytes'
// gate until Insert. A refused upload's staged file is removed.
func (a *Arrived) Prepare(ctx context.Context, r *lint.Rules) (*Prepared, error) {
	u, s, st := a.u, a.store, a.st
	cleanup := func() { a.Discard(ctx) }
	if u.Check != nil {
		if err := u.Check(ctx, st.SHA256, st.Size); err != nil {
			cleanup()
			return nil, err
		}
	}
	release := func() {}
	if u.Slot != nil {
		var err error
		if release, err = u.Slot(ctx); err != nil {
			cleanup()
			return nil, err
		}
	}
	f, err := checkStaged(ctx, s, st, u, r)
	release()
	if err != nil {
		cleanup()
		return nil, err
	}
	leave := bytesGate.share(gateKey(u.Workspace, st.SHA256), currentSettings().lease)
	if err := s.Promote(ctx, st, blobstore.Key(u.Workspace, st.SHA256)); err != nil {
		leave()
		cleanup()
		return nil, storageProblem(err)
	}
	var version int64
	if r != nil {
		version = r.Version
	}
	return &Prepared{u: u, store: s, sha: st.SHA256, size: st.Size, file: f, ruleset: version, leave: leave}, nil
}

// checkStaged reads the staged file and lints what it holds, the file
// open for both.
func checkStaged(ctx context.Context, s blobstore.Store, st blobstore.Staged, u Upload, r *lint.Rules) (*decode.File, error) {
	rc, _, err := s.Open(ctx, st.Key)
	if err != nil {
		return nil, storageProblem(err)
	}
	defer rc.Close()
	ra, ok := rc.(io.ReaderAt)
	if !ok {
		return nil, problem.Internal("the staged file cannot be read at an offset")
	}
	unlinted := u.UnlintedBinaries
	if guardUnlinted.Off() {
		unlinted = true
	}
	f, err := decode.Read(ra, st.Size, decode.Options{Charset: u.Meta["charset"], UnlintedBinaries: unlinted, Page: u.Page})
	if err != nil {
		return nil, refusalProblem(err)
	}
	if !guardLintFirst.Off() {
		if err := lintFile(r, f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// refusalProblem turns decode's refusal into the API's problem: 413 naming
// its limit, 415, or 422 redaction_lint under a picture's rule.
func refusalProblem(err error) error {
	r := decode.AsRefusal(err)
	if r == nil {
		return err
	}
	var p *problem.Problem
	switch r.Status {
	case 413:
		p = problem.TooLarge(r.Detail + " Nothing was stored.")
		p = p.With("limit", r.Limit)
	case 415:
		p = problem.UnsupportedMediaType(r.Detail + " Nothing was stored.")
	default:
		m := []lint.Match{{Field: r.Field, Rule: r.Rule, Rewrite: r.Fix}}
		p = problem.RedactionLint(m, map[string]int{r.Rule: 1})
		p.Detail = r.Detail + " Nothing was stored."
	}
	p.Field = r.Field
	p.Fix = r.Fix
	return p
}

// lintFile lints what the file holds: each text with its lines, a
// picture's metadata and an archive's member names as fields.
func lintFile(r *lint.Rules, f *decode.File) error {
	if r == nil {
		r = lint.Defaults()
	}
	var fields []lint.Field
	for _, x := range f.Fields {
		fields = append(fields, lint.Field{Name: x.Field, Value: x.Value, Class: lint.Text})
	}
	matches := r.Check(fields)
	metadata := len(matches) > 0
	for _, t := range f.Texts {
		rc, err := t.Open()
		if err != nil {
			return err
		}
		ms, err := r.CheckText(t.Field, rc)
		rc.Close()
		if err != nil {
			if rf := decode.AsRefusal(err); rf != nil {
				return refusalProblem(err)
			}
			return err
		}
		matches = append(matches, ms...)
	}
	if len(matches) == 0 {
		return nil
	}
	listed, counts := lint.Summarise(matches)
	p := problem.RedactionLint(listed, counts)
	p.Detail = fmt.Sprintf("The file holds %d %s the redaction lint matched; nothing was stored.", len(matches),
		plural(len(matches), "string", "strings"))
	switch {
	case metadata && len(f.Texts) == 0:
		p.Fix = "Remove the picture's metadata, then upload again."
	case len(f.Texts) > 0:
		p.Fix = "Remove the matched text from the file and upload it again; `baton lint file FILE` lists each match with its line."
	}
	return p
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// storageProblem is 503 storage_unavailable for a store that failed.
func storageProblem(err error) error {
	if problem.As(err) != nil {
		return err
	}
	return problem.StorageUnavailable("The attachment store did not answer; nothing was stored.")
}

// Release leaves the bytes' gate the upload shares, at once; core calls it
// when the upload's command ends, so a command that never reached Insert
// (a duplicate replayed under the lock, a session ended while it waited)
// holds the gate no longer than the command, not for its lease. An upload
// whose command did not insert its row (refused under the lock, replayed,
// or failed) then queues the delete of the bytes it promoted, which the
// job carries out unless a live attachment needs them by then.
func (p *Prepared) Release() {
	if !guardGateRelease.Off() {
		p.leave()
	}
	if !p.inserted && p.unneeded != nil && !guardPromotedUnneeded.Off() {
		p.unneeded(p.u.Workspace, p.sha)
	}
}

// guardGateRelease is the release of an upload's gate share when its
// command ends without inserting.
var guardGateRelease = guard.Declare("gate_release",
	"an upload whose command ends without inserting its row keeps sharing its bytes' gate until its lease lapses")

// guardPromotedUnneeded is the delete queued for bytes an upload promoted
// and did not insert.
var guardPromotedUnneeded = guard.Declare("promoted_unneeded",
	"bytes an upload promoted and did not insert stay stored until the daily sweep, though only withdrawn or redacted attachments had them")

// Insert stores the prepared upload in its command: it checks under the
// lock that the ruleset has not moved, that the hash is not redacted, the
// quota and the free-space floor, and that the promoted bytes are there;
// it inserts the blob, or reuses the workspace's blob of the same bytes,
// and the attachment, records attachment.uploaded, adds a new or revived
// blob's size to the workspace's stored bytes, and queues its thumbnails.
// It ends the bytes' gate share before the command commits: a job that
// would delete them then waits for the workspace's lock, behind this
// command.
func (p *Prepared) Insert(c *core.Cmd) (*api.Attachment, error) {
	defer p.leave()
	ref, err := ticket.LoadRef(c, p.u.Ticket)
	if err != nil {
		return nil, err
	}
	if p.u.Entry != "" {
		if err := entryOn(c.Ctx, c.Q, c.WS, ref.ID, p.u.Entry); err != nil {
			return nil, err
		}
	}
	var version, stored int64
	var cfgText string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT lint_version, stored_bytes, config FROM workspace WHERE id = ?", c.WS).
		Scan(&version, &stored, &cfgText); err != nil {
		return nil, err
	}
	if p.ruleset != 0 && version != p.ruleset && !guardRulesMoved.Off() {
		return nil, problem.LintRulesChanged(fmt.Sprintf("The workspace's lint rules moved from ruleset %d to %d while the file was checked; nothing was stored.",
			p.ruleset, version))
	}
	b, err := loadBlob(c.Ctx, c.Q, c.WS, p.sha)
	if err != nil {
		return nil, err
	}
	if redacted, err := redactedHash(c.Ctx, c.Q, c.WS, p.sha); err != nil {
		return nil, err
	} else if redacted && !guardRedacted.Off() {
		return nil, redactedProblem(p.sha)
	}
	live := false
	if b != nil {
		n, err := liveAttachments(c.Ctx, c.Q, c.WS, p.sha)
		if err != nil {
			return nil, err
		}
		live = n > 0
	}
	if guardDedup.Off() && b != nil {
		// The same bytes stored again, as a second blob would be: the
		// workspace's stored bytes count them twice.
		live = false
	}
	if !live {
		if quota := settingsOf(cfgText).quota; stored+p.size > quota && !guardQuota.Off() {
			return nil, quotaProblem(stored, p.size, quota)
		}
		if err := checkFloor(c.Ctx, p.store, 0); err != nil {
			return nil, err
		}
	}
	if storeKind(p.store) == "disk" {
		// A local check, never a call to another host: the promoted bytes
		// are there.
		rc, _, err := p.store.Open(c.Ctx, blobstore.Key(c.WS, p.sha))
		if err != nil {
			return nil, storageProblem(err)
		}
		rc.Close()
	}
	f := p.file
	thumbState := api.AttachmentReady
	if f.Kind == decode.KindImage {
		thumbState = api.AttachmentPending
		if !thumb.Previewable(f.MediaType, f.FirstWidth, f.FirstHeight) {
			thumbState = api.AttachmentNoPreview
		}
	}
	if f.Kind == decode.KindPage {
		// A page's card is its preview.png's thumbnail; without one the
		// card shows the page's title.
		thumbState = api.AttachmentNoPreview
		if f.Still != "" {
			thumbState = api.AttachmentPending
		}
	}
	switch {
	case b == nil:
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO blob (workspace_id, sha256, size, media_type, storage_key, thumb_state,
			created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.WS, p.sha, p.size, f.MediaType, blobstore.Key(c.WS, p.sha), thumbState, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
			return nil, err
		}
	case !live:
		// Bytes left only by withdrawn attachments, uploaded again: their
		// delete job is cancelled and their thumbnails made again.
		if _, err := c.Q.ExecContext(c.Ctx, `UPDATE blob SET thumb_state = ?, thumb_key = NULL, version = version + 1, updated_at = ?,
			updated_by = ? WHERE workspace_id = ? AND sha256 = ?`, thumbState, c.Now, c.Actor.ID, c.WS, p.sha); err != nil {
			return nil, err
		}
		if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM blob_job WHERE workspace_id = ? AND kind = 'delete' AND key = ?", c.WS, p.sha); err != nil {
			return nil, err
		}
	default:
		thumbState = b.thumbState
	}
	if !live {
		if thumbState == api.AttachmentPending {
			if err := queueJob(c.Ctx, c.Q, c.WS, jobThumbnail, p.sha, c.Now); err != nil {
				return nil, err
			}
		}
		if _, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET stored_bytes = stored_bytes + ? WHERE id = ?", p.size, c.WS); err != nil {
			return nil, err
		}
	}
	id := p.id
	if id == "" {
		id = clock.NewID(IDPrefix)
	}
	a := &api.Attachment{ID: id, Ticket: ref.Key, Entry: p.u.Entry, SHA256: p.sha, Size: p.size,
		MediaType: f.MediaType, Kind: kindOf(f.Kind), State: thumbState, Deduplicated: live}
	meta := p.u.Meta
	if meta == nil {
		meta = map[string]string{}
	}
	pl := uploadedPayload{Ticket: ref.Key, Entry: p.u.Entry, SHA256: p.sha, Size: p.size, MediaType: f.MediaType, Kind: a.Kind,
		Filename: p.u.Filename, Meta: meta, Linted: f.Linted, Ruleset: version, Inside: f.Inside, Lines: f.Lines,
		Width: f.Width, Height: f.Height, Frames: framesOf(f), Title: f.Title, Files: f.Files, Deduplicated: live}
	seq, err := c.Emit(core.EventIn{Type: EventUploaded, ObjectType: ObjectType, ObjectID: a.ID, VersionAfter: 1, TicketIDs: []string{ref.ID},
		Payload: pl})
	if err != nil {
		return nil, err
	}
	if err := ticket.Touch(c, ref.ID, seq, false); err != nil {
		return nil, err
	}
	a.Seq = seq
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO attachment (id, workspace_id, ticket_id, entry_id, blob_sha256, filename, media_type,
		kind, size, meta, linted, lint_ruleset_version, linted_inside, lines, width, height, frames, title, files, created_seq, created_at,
		created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, c.WS, ref.ID, nullString(p.u.Entry), p.sha, p.u.Filename, f.MediaType, a.Kind, p.size, string(metaJSON), boolInt(f.Linted),
		version, nullString(f.Inside), nullInt(f.Lines), nullInt(f.Width), nullInt(f.Height), nullInt(framesOf(f)), pageTitle(f), nullInt(f.Files),
		seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
		return nil, err
	}
	p.inserted = true
	return a, nil
}

// uploadedPayload is attachment.uploaded: everything the attachment row
// holds that its command chose, so replaying it rebuilds the row.
type uploadedPayload struct {
	Ticket       string            `json:"ticket"`
	Entry        string            `json:"entry,omitempty"`
	SHA256       string            `json:"sha256"`
	Size         int64             `json:"size"`
	MediaType    string            `json:"media_type"`
	Kind         string            `json:"kind"`
	Filename     string            `json:"filename"`
	Meta         map[string]string `json:"meta"`
	Linted       bool              `json:"linted"`
	Ruleset      int64             `json:"ruleset"`
	Inside       string            `json:"linted_inside,omitempty"`
	Lines        int               `json:"lines,omitempty"`
	Width        int               `json:"width,omitempty"`
	Height       int               `json:"height,omitempty"`
	Frames       int               `json:"frames,omitempty"`
	Title        string            `json:"title,omitempty"`
	Files        int               `json:"files,omitempty"`
	Deduplicated bool              `json:"deduplicated,omitempty"`
}

// framesOf is a picture's frames, or 0 for any other file.
func framesOf(f *decode.File) int {
	if f.Kind != decode.KindImage {
		return 0
	}
	return f.Frames
}

func kindOf(k string) string {
	switch k {
	case decode.KindImage:
		return api.AttachmentImage
	case decode.KindText:
		return api.AttachmentText
	case decode.KindArchive:
		return api.AttachmentArchive
	case decode.KindPage:
		return api.AttachmentPage
	}
	return api.AttachmentOther
}

// pageTitle is a page's title as its row keeps it: "" for a page without
// one, NULL on every other kind.
func pageTitle(f *decode.File) any {
	if f.Kind != decode.KindPage {
		return nil
	}
	return f.Title
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// entryOn checks that an entry is on the ticket.
func entryOn(ctx context.Context, q store.Queryer, ws int64, ticketID, entry string) error {
	var n int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND id = ? AND ticket_id = ?", ws, entry, ticketID).
		Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		p := problem.InvalidReference("The entry "+entry+" is not on this ticket.", "Name an entry of the ticket, or attach the file to the ticket alone.")
		p.Field = "entry"
		return p
	}
	return nil
}

// blobRow is a blob as its row holds it.
type blobRow struct {
	size        int64
	mediaType   string
	thumbState  string
	redactedSeq int64
}

func loadBlob(ctx context.Context, q store.Queryer, ws int64, sha string) (*blobRow, error) {
	b := &blobRow{}
	err := q.QueryRowContext(ctx, "SELECT size, media_type, thumb_state, COALESCE(redacted_seq, 0) FROM blob WHERE workspace_id = ? AND sha256 = ?",
		ws, sha).Scan(&b.size, &b.mediaType, &b.thumbState, &b.redactedSeq)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}

// redactedHash reports whether a hash was redacted in the workspace: in
// that workspace alone, since blobs are per workspace (I18).
func redactedHash(ctx context.Context, q store.Queryer, ws int64, sha string) (bool, error) {
	query := "SELECT COUNT(*) FROM blob WHERE workspace_id = ? AND sha256 = ? AND redacted_seq IS NOT NULL"
	args := []any{ws, sha}
	if guardBlobWS.Off() {
		query = "SELECT COUNT(*) FROM blob WHERE sha256 = ? AND redacted_seq IS NOT NULL"
		args = []any{sha}
	}
	var n int
	err := q.QueryRowContext(ctx, query, args...).Scan(&n)
	return n > 0, err
}

// liveAttachments counts the attachments of a hash neither withdrawn nor
// redacted.
func liveAttachments(ctx context.Context, q store.Queryer, ws int64, sha string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM attachment WHERE workspace_id = ? AND blob_sha256 = ? AND withdrawn_seq IS NULL
		AND redacted_seq IS NULL`, ws, sha).Scan(&n)
	return n, err
}

func redactedProblem(sha string) *problem.Problem {
	p := problem.ContentRedacted("These bytes were redacted in this workspace (SHA-256 " + sha[:12] + "…); they cannot be uploaded again.")
	p.Fix = "Attach another file; ask an admin if the redaction was a mistake."
	p.Field = "file"
	return p
}

func quotaProblem(stored, size, quota int64) *problem.Problem {
	p := problem.QuotaExceeded(fmt.Sprintf("The workspace's files take %s of its %s quota, and this file's %s would pass it; nothing was stored.",
		bytesText(stored), bytesText(quota), bytesText(size)))
	return p.With("quota_bytes", quota).With("stored_bytes", stored)
}

// staging is what the uploads being read may still write to the store,
// AttachmentMax each.
var staging atomic.Int64

// guardFloorStaging counts the uploads being read against the floor.
var guardFloorStaging = guard.Declare("storage_floor_staging",
	"uploads read at once each pass the free-space floor alone, so together they can write up to 25 MB each under it")

// stagingFloor checks the free-space floor before an upload's bytes are
// read, counting AttachmentMax for it and for each upload still being
// read, and holds its share until release.
func stagingFloor(ctx context.Context, st blobstore.Store) (release func(), err error) {
	n := staging.Add(api.AttachmentMax)
	release = func() { staging.Add(-api.AttachmentMax) }
	if guardFloorStaging.Off() {
		n = api.AttachmentMax
	}
	if err := checkFloor(ctx, st, n); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// checkFloor refuses an upload that would leave the disk store under its
// free-space floor: extra is what the uploads may still add (AttachmentMax
// for this one and for each still being read, before it is staged;
// nothing once its bytes are written).
func checkFloor(ctx context.Context, s blobstore.Store, extra int64) error {
	if guardFloor.Off() {
		return nil
	}
	floor := currentSettings().minFree
	if floor <= 0 {
		return nil
	}
	free, known, err := s.Free(ctx)
	if err != nil {
		return storageProblem(err)
	}
	if known && free-extra < floor {
		detail := fmt.Sprintf("The attachment store's disk has %s free, under its %s floor; nothing was stored.", bytesText(free), bytesText(floor))
		if free >= floor {
			detail = fmt.Sprintf("The attachment store's disk has %s free; the uploads being read, this one among them, may write %s more (%s each), "+
				"which would take it under its %s floor; nothing was stored.", bytesText(free), bytesText(extra), bytesText(api.AttachmentMax), bytesText(floor))
		}
		return problem.StorageFull(detail).With("free_bytes", free).With("min_free_bytes", floor)
	}
	return nil
}

// bytesText is a size as people read it: 4.2 MB, 10 GiB.
func bytesText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// wsSettings are a workspace's settings for files.
type wsSettings struct {
	unlinted bool
	quota    int64
}

// settingsOf reads a workspace config's attachments block: unlinted
// binaries off and a quota of 10 GiB when absent (ruling 35).
func settingsOf(config string) wsSettings {
	var c struct {
		Attachments *struct {
			UnlintedBinaries *bool  `json:"unlinted_binaries"`
			QuotaBytes       *int64 `json:"quota_bytes"`
		} `json:"attachments"`
	}
	_ = json.Unmarshal([]byte(config), &c)
	s := wsSettings{quota: defaultQuota}
	if c.Attachments != nil {
		if c.Attachments.UnlintedBinaries != nil {
			s.unlinted = *c.Attachments.UnlintedBinaries
		}
		if c.Attachments.QuotaBytes != nil {
			s.quota = *c.Attachments.QuotaBytes
		}
	}
	return s
}

// rates counts the bytes each actor and workspace uploaded in the last
// minute.
type rates struct {
	mu   sync.Mutex
	seen map[string][]sample
}

type sample struct {
	at   time.Time
	size int64
}

func newRates() *rates { return &rates{seen: map[string][]sample{}} }

// used returns the bytes key uploaded in the minute before now, and when
// the oldest of them leaves the window.
func (r *rates) used(key string, now time.Time) (int64, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	keep := r.seen[key][:0]
	var total int64
	for _, s := range r.seen[key] {
		if now.Sub(s.at) < time.Minute {
			keep = append(keep, s)
			total += s.size
		}
	}
	if len(keep) == 0 {
		delete(r.seen, key)
		return 0, 0
	}
	r.seen[key] = keep
	return total, time.Minute - now.Sub(keep[0].at)
}

func (r *rates) add(key string, now time.Time, size int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen[key] = append(r.seen[key], sample{at: now, size: size})
}

// guardRates is the rate limit of uploads.
var guardRates = guard.Declare("upload_rates", "uploads are not limited to 200 MB a minute per actor and 400 MB a minute per workspace")

// check refuses an upload of size bytes that would take its actor or
// workspace past its rate, and otherwise counts it.
func (r *rates) check(actor string, ws, size int64, now time.Time) error {
	if guardRates.Off() {
		return nil
	}
	keys := []struct {
		key   string
		limit int64
		who   string
	}{{"actor:" + actor, actorRate, "you"}, {fmt.Sprintf("ws:%d", ws), workspaceRate, "this workspace"}}
	for _, k := range keys {
		used, wait := r.used(k.key, now)
		if used+size > k.limit {
			p := problem.RateLimited(fmt.Sprintf("Uploads by %s passed %d MB in the last minute; nothing was stored.", k.who, k.limit>>20),
				max(wait.Milliseconds(), 1000))
			p.Fix = "Wait, then upload again."
			return p
		}
	}
	for _, k := range keys {
		r.add(k.key, now, size)
	}
	return nil
}

// uploadTarget is what attachment.upload's command loads: nothing, since
// Insert reads the ticket under the lock.
type uploadTarget struct{}

func (s *service) uploadHandler(d deps.Deps) core.Write[api.AttachmentUploadIn, uploadTarget, api.AttachmentUploadOut] {
	return core.Write[api.AttachmentUploadIn, uploadTarget, api.AttachmentUploadOut]{
		Prepare: func(p *core.Pre, in *api.AttachmentUploadIn) (any, error) {
			prep, err := s.prepareUpload(p, in)
			if err != nil {
				return nil, err
			}
			prep.unneeded = func(ws int64, sha string) { s.queueUnneeded(d, ws, sha) }
			return prep, nil
		},
		Apply: func(c *core.Cmd, in *api.AttachmentUploadIn, _ *uploadTarget) (*api.AttachmentUploadOut, error) {
			prep, ok := c.Prepared.(*Prepared)
			if !ok || prep == nil {
				return nil, problem.Internal("attachment.upload's command ran without its checked file")
			}
			a, err := prep.Insert(c)
			if err != nil {
				return nil, err
			}
			// An upload alone is never the agent's work on the ticket (BAT-D50
			// B): a bare file is usually a decision's picture, and one
			// attached to an entry rides with that entry's check.
			return &api.AttachmentUploadOut{Attachment: a.Ack(), EventSeq: a.Seq}, nil
		},
	}
}

// queueUnneeded queues the delete of bytes an upload promoted and did not
// insert, in a bookkeeping transaction of its own once the command has
// ended, when no live attachment holds them; the job checks again under
// the lock, holding the bytes' gate alone, before it deletes them. A
// failure is logged, and the daily sweep deletes what it leaves.
func (s *service) queueUnneeded(d deps.Deps, ws int64, sha string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := bookkeep(ctx, d.Store, ws, func(ctx context.Context, tx *store.Tx) error {
		n, err := liveAttachments(ctx, tx, ws, sha)
		if err != nil || n > 0 {
			return err
		}
		return queueJob(ctx, tx, ws, jobDelete, sha, d.Clock.NowMs())
	})
	if err != nil && s.log != nil {
		s.log.Warn("blob.delete_not_queued", "workspace", ws, "reason", "the database did not take the job")
	}
}

// prepareUpload is the upload's Prepare phase: the actor's turn to send
// (two at once), the ticket and entry, the free-space floor and the quota as they
// stand, and the body, which arrives in its own time; then, under the
// write's time-out, the workspace's rules and settings and Prepare, whose
// Check refuses a redacted hash, the rates and the quota with the file's
// size, and which takes a checking slot, so a slow body holds no slot
// (review round 1, S5).
func (s *service) prepareUpload(p *core.Pre, in *api.AttachmentUploadIn) (*Prepared, error) {
	ctx := p.Ctx
	if bad := metaProblem(in.Body.Meta); bad != nil {
		return nil, bad
	}
	done, err := s.turn(p)
	if err != nil {
		return nil, err
	}
	defer done()
	ref, err := ticket.ReadRef(ctx, p.Q, p.WS, in.Key)
	if err != nil {
		return nil, err
	}
	if in.Body.Entry != "" {
		if err := entryOn(ctx, p.Q, p.WS, ref.ID, in.Body.Entry); err != nil {
			return nil, err
		}
	}
	file := in.File()
	if file == nil {
		file = strings.NewReader("")
	}
	a, err := s.receive(p, Upload{Workspace: p.WS, Ticket: ref.Key, Entry: in.Body.Entry, Filename: in.Body.Filename, Meta: in.Body.Meta,
		Body: file, Page: in.Body.Kind == api.AttachmentPage})
	if err != nil {
		return nil, err
	}
	p.Received()
	return s.prepareArrived(p, a)
}

// turn waits for one of the actor's turns to send (two at once), and
// returns its release.
func (s *service) turn(p *core.Pre) (func(), error) {
	if guardActorSends.Off() {
		return func() {}, nil
	}
	done, err := s.sending.start(p.Ctx, p.Actor.ID, checkWait)
	if errors.Is(err, errNoTurn) {
		return nil, problem.RateLimited(fmt.Sprintf("%s is sending %d uploads already; this one waited %s and stored nothing.",
			p.Actor.Handle, actorUploads, checkWait), 1000)
	}
	return done, err
}

// storedAndSettings are workspace ws's stored bytes and its attachments'
// settings, as they stand.
func storedAndSettings(ctx context.Context, q store.Queryer, ws int64) (stored int64, _ wsSettings, _ error) {
	var cfgText string
	if err := q.QueryRowContext(ctx, "SELECT stored_bytes, config FROM workspace WHERE id = ?", ws).Scan(&stored, &cfgText); err != nil {
		return 0, wsSettings{}, err
	}
	return stored, settingsOf(cfgText), nil
}

// slot waits for one of the instance's checking slots, and returns its
// release.
func (s *service) slot(ctx context.Context) (func(), error) {
	timer := time.NewTimer(checkWait)
	defer timer.Stop()
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-timer.C:
		return nil, problem.Busy(fmt.Sprintf("%d uploads are being checked; this one waited %s and stored nothing.", checkSlots, checkWait))
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// receive takes u's bytes in, its ticket and entry checked already or made
// later: the quota and the free-space floor as they stand, then Arrive.
func (s *service) receive(p *core.Pre, u Upload) (*Arrived, error) {
	ctx := p.Ctx
	st := Store()
	if st == nil {
		return nil, problem.StorageUnavailable("No attachment store is open; nothing was stored.")
	}
	stored, ws, err := storedAndSettings(ctx, p.Q, p.WS)
	if err != nil {
		return nil, err
	}
	if stored >= ws.quota && !guardQuota.Off() {
		return nil, quotaProblem(stored, 0, ws.quota)
	}
	release, err := stagingFloor(ctx, st)
	if err != nil {
		return nil, err
	}
	defer release()
	if guardSlotLate.Off() {
		release, err := s.slot(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	u.Max = api.AttachmentMax
	return Arrive(ctx, st, u)
}

// prepareArrived checks and promotes a file that has arrived: the
// workspace's rules, settings and stored bytes as they stand now, however
// long the bytes took, then Prepare.
func (s *service) prepareArrived(p *core.Pre, a *Arrived) (*Prepared, error) {
	ctx := p.Ctx
	stored, ws, err := storedAndSettings(ctx, p.Q, p.WS)
	if err != nil {
		a.Discard(ctx)
		return nil, err
	}
	rules, err := lint.ForWorkspace(ctx, p.Q, p.WS)
	if err != nil {
		a.Discard(ctx)
		return nil, err
	}
	a.u.UnlintedBinaries, a.u.Slot = ws.unlinted, s.slot
	a.u.Check = func(ctx context.Context, sha string, size int64) error {
		if redacted, err := redactedHash(ctx, p.Q, p.WS, sha); err != nil {
			return err
		} else if redacted && !guardRedacted.Off() {
			return redactedProblem(sha)
		}
		b, err := loadBlob(ctx, p.Q, p.WS, sha)
		if err != nil {
			return err
		}
		if b == nil && stored+size > ws.quota && !guardQuota.Off() {
			return quotaProblem(stored, size, ws.quota)
		}
		if a.counted {
			return nil
		}
		return s.rates.check(p.Actor.ID, p.WS, size, time.UnixMilli(p.Now))
	}
	return a.Prepare(ctx, rules)
}

// sending holds each actor's turns to send an upload, actorUploads of
// them.
type sending struct {
	mu    sync.Mutex
	turns map[string]chan struct{}
}

// errNoTurn is an upload that waited for its actor's turn in vain.
var errNoTurn = errors.New("no turn to send")

// start waits up to wait for one of actor's turns, and returns its
// release.
func (s *sending) start(ctx context.Context, actor string, wait time.Duration) (done func(), err error) {
	s.mu.Lock()
	if s.turns == nil {
		s.turns = map[string]chan struct{}{}
	}
	ch := s.turns[actor]
	if ch == nil {
		ch = make(chan struct{}, actorUploads)
		s.turns[actor] = ch
	}
	s.mu.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-timer.C:
		return nil, errNoTurn
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
