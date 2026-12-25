package attach

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/decode"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/thumb"
)

// The kinds of bookkeeping job (blob_job).
const (
	jobThumbnail = "thumbnail"
	jobDelete    = "delete"
)

// A job's states. A thumbnail's row says a try has begun before anything of
// the picture is read, so a try the server ended in is counted: the next
// start finds the row still drawing. A try that returns, whatever it found,
// and one stopped with the server, leaves it waiting.
const (
	jobPending   = "pending"      // waiting, or a delete to do
	jobRunning   = "running"      // a delete, or a first try to draw
	jobEnded     = "ended"        // waiting; the server ended in a try once
	jobRedrawing = "ended_redraw" // a try to draw after the server ended in one
)

// The guards of the jobs (slice 4 plan, sections 2 and 7).
var (
	guardDrawEnds   = guard.Declare("thumb_draw_ends", "a picture the server ends in drawing is drawn again at every start, without limit")
	guardTurns      = guard.Declare("thumb_turns", "pictures are drawn in the order they came, so one account's many slow ones hold everyone's previews")
	guardRound      = guard.Declare("thumb_round", "a round draws all it read, however long that takes, before it looks at what came since")
	guardFirstTurns = guard.Declare("thumb_first_turns", "a round past its time stops before every account has had a turn, so four with slow pictures hold a fifth's")
	guardSweepRows  = guard.Declare("sweep_rows_only", "the sweep deletes an attachment nothing cites, not only the objects no row needs")
	guardDeleteJob  = guard.Declare("blob_delete_job", "a delete job leaves a withdrawn or redacted file's bytes and thumbnails in the store")
)

// JobBlobs and JobSweep are the jobs' names, as apitest's RunJob takes
// them.
const (
	JobBlobs = "attach.blob_jobs"
	JobSweep = "attach.sweep"
)

func (s *service) jobs(d deps.Deps) []deps.Job {
	return []deps.Job{
		{Name: JobBlobs, Every: 2 * time.Second, Run: func(ctx context.Context) error { return s.runBlobJobs(ctx, d) }},
		{Name: JobSweep, Every: 24 * time.Hour, Run: func(ctx context.Context) error {
			_, err := s.sweep(ctx, d)
			return err
		}},
	}
}

// job is one due bookkeeping job.
type job struct {
	ws       int64
	kind     string
	sha      string
	state    string
	attempts int
	turn     int // which of its account's this is in the round, from 1
}

// ended says the server ended in a try to draw it.
func (j job) ended() bool { return j.state != jobPending }

// waits is the state a thumbnail's job waits in once a try returns.
func (j job) waits() string {
	if j.kind == jobThumbnail && j.ended() {
		return jobEnded
	}
	return jobPending
}

// dueJobs reads the jobs that are due, at most 32: the accounts that brought
// the files in turn, each one's first tries before its retries, so that many
// slow pictures of one hold nobody else's.
const dueJobs = `SELECT workspace_id, kind, key, state, attempts, turn FROM (
		SELECT j.workspace_id, j.kind, j.key, j.state, j.attempts, j.next_at, ROW_NUMBER() OVER (PARTITION BY j.kind, b.created_by
			ORDER BY CASE WHEN j.attempts = 0 THEN 0 ELSE 1 END, j.next_at, j.workspace_id, j.key) AS turn
		FROM blob_job j LEFT JOIN blob b ON b.workspace_id = j.workspace_id AND b.sha256 = j.key
		WHERE j.state IN ('pending', 'running', 'ended', 'ended_redraw') AND j.next_at <= ?) due
	ORDER BY turn, next_at, workspace_id, key LIMIT 32`

// roundTime is how long a round goes on starting to draw, once each account
// has had a turn: what it has not begun by then is read again, with what has
// come since. A var for the tests.
var roundTime = 10 * time.Second

// runBlobJobs runs the jobs that are due: thumbnails, thumb.Slots at a
// time, then those the server ended in once, each alone, so a picture that
// ends the server is found and no other is blamed for it, then deletes. A
// job that fails is retried later, its wait doubling up to an hour; a job
// never gives up, but for a picture too slow to draw (slowTries) and one
// the server ended in twice.
func (s *service) runBlobJobs(ctx context.Context, d deps.Deps) error {
	if s.store == nil {
		return nil
	}
	now := d.Clock.NowMs()
	query := dueJobs
	if guardTurns.Off() {
		query = `SELECT workspace_id, kind, key, state, attempts, 2 FROM blob_job WHERE state IN ('pending', 'running', 'ended', 'ended_redraw')
			AND next_at <= ? ORDER BY next_at, workspace_id, key LIMIT 32`
	}
	rows, err := d.Store.R.QueryContext(ctx, query, now)
	if err != nil {
		return err
	}
	var due []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.ws, &j.kind, &j.sha, &j.state, &j.attempts, &j.turn); err != nil {
			rows.Close()
			return err
		}
		due = append(due, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, thumb.Slots)
	var errs []error
	var mu sync.Mutex
	run := func(j job, fn func() error) {
		if err := fn(); err != nil {
			mu.Lock()
			errs = append(errs, fmt.Errorf("%s %d/%s: %w", j.kind, j.ws, j.sha[:12], err))
			mu.Unlock()
			s.retry(ctx, d, j, err)
		}
	}
	// Each round begins one picture of each sort at least, the first of every
	// account it read, however long those before took, and every delete.
	begun, began := 0, time.Now()
	over := func() bool { return begun > 0 && time.Since(began) > roundTime && !guardRound.Off() }
	for _, j := range due {
		if j.kind != jobThumbnail || j.ended() {
			continue
		}
		sem <- struct{}{}
		if over() && (j.turn > 1 || guardFirstTurns.Off()) {
			<-sem
			break
		}
		begun++
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			run(j, func() error { return s.makeThumbnails(ctx, d, j) })
		}(j)
	}
	wg.Wait()
	begun = 0
	for _, j := range due {
		if j.kind == jobThumbnail && j.ended() {
			if over() {
				break
			}
			begun++
			run(j, func() error { return s.makeThumbnails(ctx, d, j) })
		}
	}
	for _, j := range due {
		if j.kind == jobDelete {
			run(j, func() error { return s.deleteBytes(ctx, d, j.ws, j.sha) })
		}
	}
	return errors.Join(errs...)
}

// retry records a job's failure and when it is tried again; only the kind
// of failure is recorded, never an address or a body. A job stopped with
// the server is no failure: it waits as it did.
func (s *service) retry(ctx context.Context, d deps.Deps, j job, cause error) {
	wait := min(time.Duration(1<<min(j.attempts, 12))*time.Second, time.Hour)
	reason := "the store failed"
	if errors.Is(cause, blobstore.ErrUnavailable) {
		reason = "the store did not answer"
	} else if errors.Is(cause, thumb.ErrSlow) {
		reason = "the picture took too long to draw"
	}
	now := d.Clock.NowMs()
	stopped := ctx.Err() != nil
	_ = bookkeep(context.WithoutCancel(ctx), d.Store, 0, func(ctx context.Context, tx *store.Tx) error {
		if stopped {
			_, err := tx.ExecContext(ctx, `UPDATE blob_job SET state = ?, updated_at = ? WHERE workspace_id = ? AND kind = ? AND key = ?`,
				j.waits(), now, j.ws, j.kind, j.sha)
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE blob_job SET state = ?, attempts = attempts + 1, next_at = ?, last_error = ?, updated_at = ?
			WHERE workspace_id = ? AND kind = ? AND key = ?`, j.waits(), now+wait.Milliseconds(), reason, now, j.ws, j.kind, j.sha)
		return err
	})
}

// begin records that a try to draw a picture begins, committed before
// anything of it is read. It answers false when there is nothing to draw:
// the job is gone, or the server ended in two tries, and then the picture
// has no preview.
func (s *service) begin(ctx context.Context, d deps.Deps, j job) (bool, error) {
	if guardDrawEnds.Off() {
		return true, nil
	}
	if j.state == jobRedrawing {
		if s.log != nil {
			s.log.Warn("attach.no_preview", "workspace", j.ws, "sha256", j.sha[:12], "why", "the server ended twice while it was drawn")
		}
		return false, s.finishThumb(ctx, d, j.ws, j.sha, api.AttachmentNoPreview)
	}
	next := jobRunning
	if j.ended() {
		next = jobRedrawing
	}
	begun := false
	err := bookkeep(ctx, d.Store, 0, func(ctx context.Context, tx *store.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE blob_job SET state = ?, updated_at = ? WHERE workspace_id = ? AND kind = ? AND key = ? AND state = ?`,
			next, d.Clock.NowMs(), j.ws, j.kind, j.sha, j.state)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		begun = n > 0
		return err
	})
	return begun, err
}

// putter writes a file the server made itself.
type putter interface {
	Put(ctx context.Context, key string, r io.Reader, size int64) error
}

// local is a stored file read from the local disk: the disk store's own,
// or a copy staged from S3.
func local(ctx context.Context, st blobstore.Store, key string) (*localFile, error) {
	rc, size, err := st.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	if ra, ok := rc.(interface {
		io.ReaderAt
		io.Closer
	}); ok {
		return &localFile{ra: ra, size: size, closer: rc}, nil
	}
	defer rc.Close()
	staged, err := st.Stage(ctx, rc, api.AttachmentMax)
	if err != nil {
		return nil, err
	}
	rc2, size, err := st.Open(ctx, staged.Key)
	if err != nil {
		return nil, err
	}
	ra, ok := rc2.(interface {
		io.ReaderAt
		io.Closer
	})
	if !ok {
		rc2.Close()
		return nil, errors.New("a staged copy cannot be read at an offset")
	}
	return &localFile{ra: ra, size: size, closer: closerFunc(func() error {
		err := rc2.Close()
		_ = st.Delete(context.WithoutCancel(ctx), staged.Key)
		return err
	})}, nil
}

type localFile struct {
	ra     io.ReaderAt
	size   int64
	closer io.Closer
}

func (f *localFile) Close() error { return f.closer.Close() }

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

// slowTries is how often a picture whose drawing runs past its time is
// tried again before it is said to have no preview: a computer busy for
// some minutes delays a preview and does not lose it, and a picture made
// to be slow takes a slot eleven times at most. The waits between, from
// 1 s and doubling, come to 17 minutes.
const slowTries = 10

// draw makes a picture's thumbnails; the tests put a slow one in its place.
var draw = (*thumb.Pool).Make

// makeThumbnails makes a picture's two thumbnails and records them: ready,
// or no_preview when no thumbnail can be made. It shares the bytes' gate
// while it reads them, so a delete job waits.
func (s *service) makeThumbnails(ctx context.Context, d deps.Deps, j job) error {
	ws, sha := j.ws, j.sha
	if ok, err := s.begin(ctx, d, j); err != nil || !ok {
		return err
	}
	leave := bytesGate.share(gateKey(ws, sha), currentSettings().lease)
	defer leave()
	b, err := loadBlob(ctx, d.Store.R, ws, sha)
	if err != nil {
		return err
	}
	if b == nil || b.redactedSeq > 0 || b.thumbState != api.AttachmentPending {
		return s.finishThumb(ctx, d, ws, sha, "")
	}
	f, err := local(ctx, s.store, blobstore.Key(ws, sha))
	if errors.Is(err, blobstore.ErrNotFound) {
		// Bytes already deleted: nothing to draw.
		return s.finishThumb(ctx, d, ws, sha, "")
	}
	if err != nil {
		return err
	}
	defer f.Close()
	src, held := io.NewSectionReader(f.ra, 0, f.size), int64(0)
	info, err := decode.Read(f.ra, f.size, decode.Options{})
	if err != nil {
		// A page's card shows the preview.png at its root (R400), which is
		// read into memory: one at a time, whatever waits for the budget.
		select {
		case oneStill <- struct{}{}:
			defer func() { <-oneStill }()
		case <-ctx.Done():
			return ctx.Err()
		}
		if b, ok := pageStill(f.ra, f.size); ok {
			src, held = io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b))), int64(len(b))
			info, err = decode.Read(src, held, decode.Options{})
		}
	}
	state := api.AttachmentNoPreview
	var made *thumb.Thumbs
	if err == nil && info.Kind == decode.KindImage {
		made, err = draw(s.pool, ctx, src, thumb.Source{MediaType: info.MediaType, Width: info.FirstWidth,
			Height: info.FirstHeight, Orientation: info.Orientation, Held: held})
		if err == nil {
			state = api.AttachmentReady
		} else if slow := errors.Is(err, thumb.ErrSlow); slow && j.attempts < slowTries || !slow && !errors.Is(err, thumb.ErrNoPreview) {
			return err
		}
	}
	if made != nil {
		p, ok := s.store.(putter)
		if !ok {
			return errors.New("the store cannot keep thumbnails")
		}
		for _, t := range []struct {
			size int
			b    []byte
		}{{thumb.Small, made.Small}, {thumb.Large, made.Large}} {
			if err := p.Put(ctx, blobstore.ThumbKey(ws, sha, t.size), bytes.NewReader(t.b), int64(len(t.b))); err != nil {
				return err
			}
		}
	}
	return s.finishThumb(ctx, d, ws, sha, state)
}

// oneStill is held by the one job that keeps a page's preview.png in
// memory.
var oneStill = make(chan struct{}, 1)

// pageStill is a stored page's preview.png, when its root holds one.
func pageStill(ra io.ReaderAt, size int64) ([]byte, bool) {
	rc, n, _, err := decode.OpenPageFile(ra, size, decode.PageStill)
	if err != nil {
		return nil, false
	}
	defer rc.Close()
	if n > api.AttachmentMax {
		return nil, false
	}
	b := make([]byte, n)
	_, err = io.ReadFull(rc, b)
	return b, err == nil
}

// finishThumb records a thumbnail job's outcome and removes the job; an
// empty state records nothing but the job's end.
func (s *service) finishThumb(ctx context.Context, d deps.Deps, ws int64, sha, state string) error {
	now := d.Clock.NowMs()
	return bookkeep(ctx, d.Store, ws, func(ctx context.Context, tx *store.Tx) error {
		if state != "" {
			key := any(nil)
			if state == api.AttachmentReady {
				key = blobstore.Key(ws, sha)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE blob SET thumb_state = ?, thumb_key = ?, version = version + 1, updated_at = ?,
				updated_by = 'system' WHERE workspace_id = ? AND sha256 = ? AND thumb_state = 'pending' AND redacted_seq IS NULL`,
				state, key, now, ws, sha); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM blob_job WHERE workspace_id = ? AND kind = 'thumbnail' AND key = ?", ws, sha)
		return err
	})
}

// deleteBytes deletes a withdrawn or redacted file's bytes and thumbnails:
// holding the bytes' gate alone, it checks under the workspace's lock that
// no live attachment needs them (a redacted hash's never are), deletes
// them, then removes its job.
func (s *service) deleteBytes(ctx context.Context, d deps.Deps, ws int64, sha string) error {
	release, err := bytesGate.hold(ctx, gateKey(ws, sha))
	if err != nil {
		return err
	}
	defer release()
	needed := false
	if err := bookkeep(ctx, d.Store, ws, func(ctx context.Context, tx *store.Tx) error {
		n, err := liveAttachments(ctx, tx, ws, sha)
		if err != nil {
			return err
		}
		b, err := loadBlob(ctx, tx, ws, sha)
		if err != nil {
			return err
		}
		needed = n > 0 && (b == nil || b.redactedSeq == 0)
		if needed {
			_, err = tx.ExecContext(ctx, "DELETE FROM blob_job WHERE workspace_id = ? AND kind = 'delete' AND key = ?", ws, sha)
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE blob_job SET state = 'running', updated_at = ? WHERE workspace_id = ? AND kind = 'delete' AND key = ?",
			d.Clock.NowMs(), ws, sha)
		return err
	}); err != nil || needed {
		return err
	}
	if !guardDeleteJob.Off() {
		for _, key := range []string{blobstore.Key(ws, sha), blobstore.ThumbKey(ws, sha, thumb.Small), blobstore.ThumbKey(ws, sha, thumb.Large)} {
			if err := s.store.Delete(ctx, key); err != nil {
				return err
			}
		}
	}
	return bookkeep(ctx, d.Store, ws, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE blob SET thumb_key = NULL, updated_at = ?, updated_by = 'system' WHERE workspace_id = ? AND sha256 = ?`,
			d.Clock.NowMs(), ws, sha); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM blob_job WHERE workspace_id = ? AND kind = 'delete' AND key = ? AND state = 'running'", ws, sha)
		return err
	})
}

// Swept is what a sweep deleted, by why.
type Swept struct {
	At int64 `json:"at"`
	// Pending are staged files older than 24 hours; Orphans objects whose
	// hash has no blob row (a promote whose command never committed);
	// Redacted and Withdrawn the bytes of redacted hashes and of hashes
	// left only by withdrawn attachments.
	Pending, Orphans, Redacted, Withdrawn int
}

var lastSweep atomic.Pointer[Swept]

// LastSweep returns the last sweep's counts, or nil before the first.
func LastSweep() *Swept { return lastSweep.Load() }

// sweep is the daily sweep (slice 4 plan, section 2; appendix G9): it
// deletes the store's objects no row needs, never an attachment nothing
// cites: staged files older than 24 hours, objects whose hash has no blob
// row and that are older than an hour, and the bytes of redacted hashes
// and of hashes left only by withdrawn attachments. Each object is checked
// under its workspace's lock, holding its bytes' gate alone.
func (s *service) sweep(ctx context.Context, d deps.Deps) (*Swept, error) {
	if s.store == nil {
		return nil, nil
	}
	lister, ok := s.store.(blobstore.Lister)
	if !ok {
		return nil, errors.New("the store cannot list its files")
	}
	now := time.UnixMilli(d.Clock.NowMs())
	out := &Swept{At: now.UnixMilli()}
	var objects []blobstore.Object
	if err := lister.List(ctx, "", func(o blobstore.Object) error {
		objects = append(objects, o)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, o := range objects {
		if strings.HasPrefix(o.Key, blobstore.PendingPrefix) {
			if now.Sub(o.Modified) > 24*time.Hour {
				if err := s.store.Delete(ctx, o.Key); err != nil {
					return nil, err
				}
				out.Pending++
			}
			continue
		}
		ws, sha, ok := parseKey(o.Key)
		if !ok {
			continue
		}
		why, err := s.sweepOne(ctx, d, ws, sha, o, now)
		if err != nil {
			return nil, err
		}
		switch why {
		case "orphan":
			out.Orphans++
		case "redacted":
			out.Redacted++
		case "withdrawn":
			out.Withdrawn++
		}
	}
	lastSweep.Store(out)
	if s.log != nil {
		s.log.Info("blob.swept", "pending", out.Pending, "orphans", out.Orphans, "redacted", out.Redacted, "withdrawn", out.Withdrawn)
	}
	return out, nil
}

// sweepOne deletes one object when no row needs it, saying why, or "".
func (s *service) sweepOne(ctx context.Context, d deps.Deps, ws int64, sha string, o blobstore.Object, now time.Time) (string, error) {
	release, err := bytesGate.hold(ctx, gateKey(ws, sha))
	if err != nil {
		return "", err
	}
	defer release()
	why := ""
	if err := bookkeep(ctx, d.Store, ws, func(ctx context.Context, tx *store.Tx) error {
		b, err := loadBlob(ctx, tx, ws, sha)
		if err != nil {
			return err
		}
		switch {
		case b == nil:
			if now.Sub(o.Modified) > time.Hour {
				why = "orphan"
			}
		case b.redactedSeq > 0:
			why = "redacted"
		default:
			n, err := liveAttachments(ctx, tx, ws, sha)
			if err != nil {
				return err
			}
			if n == 0 {
				var total int
				if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM attachment WHERE workspace_id = ? AND blob_sha256 = ?", ws, sha).
					Scan(&total); err != nil {
					return err
				}
				if total > 0 || guardSweepRows.Off() {
					why = "withdrawn"
				}
			}
		}
		return nil
	}); err != nil {
		return "", err
	}
	if guardSweepRows.Off() && why == "" {
		// Off: an attachment nothing cites is swept too.
		var cites int
		_ = d.Store.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM attachment_ref r JOIN attachment a ON a.workspace_id = r.workspace_id
			AND a.id = r.attachment_id WHERE a.workspace_id = ? AND a.blob_sha256 = ?`, ws, sha).Scan(&cites)
		if cites == 0 {
			why = "withdrawn"
		}
	}
	if why == "" {
		return "", nil
	}
	return why, s.store.Delete(ctx, o.Key)
}

// parseKey reads a stored object's workspace and hash from its key.
func parseKey(key string) (int64, string, bool) {
	wsText, rest, ok := strings.Cut(key, "/")
	if !ok {
		return 0, "", false
	}
	ws, err := strconv.ParseInt(wsText, 10, 64)
	if err != nil || len(rest) < 64 {
		return 0, "", false
	}
	return ws, rest[:64], true
}
