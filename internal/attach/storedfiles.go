package attach

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/thumb"
)

// The guards of the check of the stored files.
var (
	guardPresent = guard.Declare("blob_present", "the check of the store passes whatever the store holds")
	guardSize    = guard.Declare("blob_size", "the check of the store passes a live blob's file of another size than its row's")
	guardBeside  = guard.Declare("blob_present_beside", "the check of the store reports what one look at it found, "+
		"so an upload, a withdrawal or a delete job running beside it shows as a break")
	guardUnchecked = guard.Declare("blob_present_unchecked", "a store the check could not read, or whose folder holds no workspace's files "+
		"while no one named the store, passes as checked")
)

// ErrNotChecked is why the stored files were not checked: their store
// could not be read, or is not known. It is a failure of the check, never
// a pass, but says nothing about the files.
var ErrNotChecked = errors.New("not checked")

func notChecked(format string, args ...any) error {
	if guardUnchecked.Off() {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrNotChecked, fmt.Errorf(format, args...))
}

// StoredFiles is the store that the check of the stored files
// (blob_present) reads.
type StoredFiles struct {
	Store blobstore.Store
	// Err says why the store could not be opened.
	Err error
	// Assumed is the disk store's folder when no --storage named the store,
	// so it is only the default; empty when one did.
	Assumed string
}

// blobsDir is the disk store's folder, where an S3 store stages.
func blobsDir(d deps.Deps) string { return filepath.Join(d.Config.Data, "blobs") }

// openStore opens the store that d's configuration names, dir its blobsDir.
// It writes nothing.
func openStore(d deps.Deps, dir string) (blobstore.Store, error) {
	s := d.Config.Storage
	return blobstore.ForInstance(dir, s.Kind, api.S3Config{Endpoint: s.Endpoint, Bucket: s.Bucket, Region: s.Region,
		PathStyle: s.PathStyle, AccessKeyEnv: s.AccessKeyEnv, SecretKeyEnv: s.SecretKeyEnv}, d.Config.OutboundAllow)
}

// FilesOf returns the stored files of a server with d's configuration, the
// only part of d it reads, for a check run outside one (baton audit
// verify). It opens their store as the server does, but lists the disk
// store's files where its folder leads when that is a link, which a listing
// does not follow.
func FilesOf(d deps.Deps) StoredFiles {
	dir := blobsDir(d)
	real, err := filepath.EvalSymlinks(dir)
	if err == nil {
		dir = real
	} else if !errors.Is(err, os.ErrNotExist) {
		return StoredFiles{Err: err}
	}
	st, err := openStore(d, dir)
	f := StoredFiles{Store: st, Err: err}
	if !d.Config.Storage.Named && storeKind(st) == "disk" {
		f.Assumed = blobsDir(d)
	}
	return f
}

// blobPresent checks the running server's store.
func blobPresent(ctx context.Context, q store.Queryer) error {
	return StoredFiles{Store: Store()}.Check(ctx, q)
}

// The times that tell a file left behind from one an upload in flight has
// promoted before its command commits.
var (
	// leftAge is the age past which a file is no upload's in flight: it was
	// written before its upload was checked.
	leftAge = 10 * time.Minute
	// leftWatch is how long a younger one is watched: until its upload's
	// share of the bytes' gate lapses, and the delete a refused upload
	// queues had its time (queueUnneeded).
	leftWatch = func() time.Duration { return currentSettings().lease + 10*time.Second }
)

// Check compares the store with the blobs (slice 4 plan, section 3): a
// live blob's file is there and of its row's size, and so are its
// thumbnails once made; a redacted blob's files are gone once no delete job
// is pending, and so are those of a hash left only by withdrawn
// attachments. It lists the store once and opens no file, so it says
// nothing of their content. A file with no blob row is no break: an
// upload promotes its bytes before its command commits, and the sweep
// deletes what stays.
//
// A server may write beside it. What one look finds is therefore reported
// only when a second listing and the rows read again after it still say
// so: a file missing under a blob that some attachment kept live
// throughout, or a file still stored that no row needs. A young one of
// those may be an upload in flight, so it is watched until it settles, or
// is too old to be one. q reads the rows as they stand; over a snapshot
// the check still holds while nothing writes.
func (f StoredFiles) Check(ctx context.Context, q store.Queryer) error {
	if f.Err != nil {
		return notChecked("the attachments' store could not be opened: %w", f.Err)
	}
	rows, err := readBlobs(ctx, q)
	if err != nil {
		return err
	}
	if f.Store == nil {
		if len(rows) == 0 {
			return nil
		}
		return notChecked("no attachments' store is open")
	}
	if err := f.assumedHere(rows); err != nil {
		return err
	}
	stored, err := listStore(ctx, f.Store)
	if err != nil {
		return notChecked("the attachments' store could not be read: %w", err)
	}
	found := compare(rows, stored)
	if guardPresent.Off() {
		return nil
	}
	first := time.Now()
	for wait := 250 * time.Millisecond; len(found) > 0 && !guardBeside.Off(); wait = min(2*wait, 5*time.Second) {
		if stored, err = listStore(ctx, f.Store); err != nil {
			return notChecked("the attachments' store could not be read: %w", err)
		}
		again, err := readBlobs(ctx, q)
		if err != nil {
			return err
		}
		still, unsettled := compare(again, stored), false
		for k, b := range found {
			now, ok := still[k]
			if !ok || !b.left && !liveThroughout(rows[b.blob], again[b.blob]) {
				delete(found, k)
				continue
			}
			unsettled = unsettled || b.left && time.Since(now.modified) < leftAge && time.Since(first) < leftWatch()
		}
		if !unsettled {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return f.report(found)
}

// assumedHere refuses to check the disk store when no one named it and it
// never kept a file of any workspace that has some: the first promote of a
// workspace's file makes its folder, and nothing removes it, while a server
// with an S3 store makes none.
func (f StoredFiles) assumedHere(rows map[blobID]blobState) error {
	if f.Assumed == "" || len(rows) == 0 {
		return nil
	}
	seen := map[int64]bool{}
	for id := range rows {
		if seen[id.ws] {
			continue
		}
		seen[id.ws] = true
		_, err := os.Stat(filepath.Join(f.Assumed, strconv.FormatInt(id.ws, 10)))
		if err == nil {
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return notChecked("the attachments' store could not be read: %w", err)
		}
	}
	return notChecked("no --storage was given, and %s holds no folder of a workspace that has files. A server with an S3 store keeps them there: "+
		"give the --storage flags it was started with. If its files belong in that folder, they are gone: give --storage disk to list them", f.Assumed)
}

// blobID is a blob's workspace and hash.
type blobID struct {
	ws  int64
	sha string
}

// blobState is a blob as the check reads it: one an upload recorded.
type blobState struct {
	size int64
	// redacted: its hash is redacted. live: how many of its attachments are
	// neither withdrawn nor redacted, whose created_seq run from liveFirst
	// to liveLast. deleting: a delete job is pending. thumbs: its
	// thumbnails are made.
	redacted            bool
	live                int64
	liveFirst, liveLast int64
	deleting, thumbs    bool
}

func (b blobState) isLive() bool { return !b.redacted && b.live > 0 }

// liveThroughout reports whether one attachment kept a blob live from the
// first reading of it to the second, so its files were there all along: a
// withdrawal and a redaction are for good, so an attachment live in the
// second that the first already had was live in it too.
func liveThroughout(first, second blobState) bool {
	return first.isLive() && second.isLive() && second.liveFirst <= first.liveLast
}

func readBlobs(ctx context.Context, q store.Queryer) (map[blobID]blobState, error) {
	rows, err := q.QueryContext(ctx, `SELECT b.workspace_id, b.sha256, b.size, CASE WHEN b.redacted_seq IS NULL THEN 0 ELSE 1 END,
		CASE WHEN b.thumb_key IS NOT NULL OR b.thumb_state = 'ready' AND b.media_type LIKE 'image/%' THEN 1 ELSE 0 END,
		(SELECT COUNT(*) FROM blob_job j WHERE j.workspace_id = b.workspace_id AND j.kind = 'delete' AND j.key = b.sha256),
		COUNT(CASE WHEN a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL THEN 1 END),
		COALESCE(MIN(CASE WHEN a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL THEN a.created_seq END), 0),
		COALESCE(MAX(CASE WHEN a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL THEN a.created_seq END), 0)
		FROM blob b JOIN attachment a ON a.workspace_id = b.workspace_id AND a.blob_sha256 = b.sha256
		GROUP BY b.workspace_id, b.sha256 HAVING MAX(a.created_seq) > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[blobID]blobState{}
	for rows.Next() {
		var id blobID
		var b blobState
		var redacted, thumbs, deleting int64
		if err := rows.Scan(&id.ws, &id.sha, &b.size, &redacted, &thumbs, &deleting, &b.live, &b.liveFirst, &b.liveLast); err != nil {
			return nil, err
		}
		b.redacted, b.thumbs, b.deleting = redacted != 0, thumbs != 0, deleting != 0
		out[id] = b
	}
	return out, rows.Err()
}

// listStore lists the store's files by key.
func listStore(ctx context.Context, st blobstore.Store) (map[string]blobstore.Object, error) {
	lister, ok := st.(blobstore.Lister)
	if !ok {
		return nil, errors.New("the store cannot list its files")
	}
	out := map[string]blobstore.Object{}
	err := lister.List(ctx, "", func(o blobstore.Object) error {
		out[o.Key] = o
		return nil
	})
	return out, err
}

// disagreement is a file and a blob's row that disagree.
type disagreement struct {
	blob blobID
	what string
	// left: a file still stored that no row needs, last written at
	// modified; else one a live blob needs is missing or of another size.
	left     bool
	modified time.Time
}

// compare returns where the blobs and the store's files disagree, by key.
func compare(rows map[blobID]blobState, stored map[string]blobstore.Object) map[string]disagreement {
	out := map[string]disagreement{}
	for id, b := range rows {
		key := blobstore.Key(id.ws, id.sha)
		thumbs := []string{blobstore.ThumbKey(id.ws, id.sha, thumb.Small), blobstore.ThumbKey(id.ws, id.sha, thumb.Large)}
		if b.isLive() {
			switch o, there := stored[key]; {
			case !there:
				out[key] = disagreement{blob: id, what: "a live blob's bytes are missing"}
			case o.Size != b.size && !guardSize.Off():
				out[key] = disagreement{blob: id, what: fmt.Sprintf("a live blob's file has %d bytes, and its row says %d", o.Size, b.size)}
			}
			for _, k := range thumbs {
				if o, there := stored[k]; b.thumbs && (!there || o.Size == 0) {
					out[k] = disagreement{blob: id, what: "a thumbnail made of a live blob is missing or empty"}
				}
			}
			continue
		}
		if b.deleting {
			continue
		}
		what := "a withdrawn-only blob's"
		if b.redacted {
			what = "a redacted blob's"
		}
		for i, k := range append([]string{key}, thumbs...) {
			if o, there := stored[k]; there {
				part := "bytes are"
				if i > 0 {
					part = "thumbnail is"
				}
				out[k] = disagreement{blob: id, what: what + " " + part + " still stored", left: true, modified: o.Modified}
			}
		}
	}
	return out
}

// reportMax is how many disagreements the check names; it counts the rest.
const reportMax = 20

func (f StoredFiles) report(found map[string]disagreement) error {
	keys := make([]string, 0, len(found))
	missing := false
	for k, d := range found {
		keys = append(keys, k)
		missing = missing || !d.left
	}
	sort.Strings(keys)
	var errs []error
	for i, k := range keys {
		if i == reportMax {
			errs = append(errs, fmt.Errorf("and %d more", len(keys)-reportMax))
			break
		}
		errs = append(errs, fmt.Errorf("%s: %s", k, found[k].what))
	}
	if missing && f.Assumed != "" {
		errs = append(errs, fmt.Errorf("the files were looked for in %s, as no --storage was given: "+
			"if the server was started with --storage s3, give the --storage flags it was started with", f.Assumed))
	}
	return errors.Join(errs...)
}
