package attach_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/blobstore"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/store"
	"baton/internal/testenv"
)

// withdraw withdraws an attachment as the agent that uploaded it.
func (w *world) withdraw(ticket string, a api.AttachmentUploadOut) {
	w.t.Helper()
	w.impl.Call("attachment.withdraw", apitest.P{"key": ticket, "id": a.Attachment.ID}, body{"idempotency_key": w.key("w")}).
		WantStatus(w.t, http.StatusOK)
}

// redact redacts an attachment.
func (w *world) redact(a api.AttachmentUploadOut) {
	w.t.Helper()
	target := []any{body{"object": "attachment", "id": a.Attachment.ID, "field": "content"}}
	var plan api.RedactionPlanOut
	w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(w.t, http.StatusOK).JSON(w.t, &plan)
	w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a token", "as_of_seq": plan.AsOfSeq,
		"idempotency_key": w.key("r")}).WantStatus(w.t, http.StatusCreated)
}

// blobKey is the key of data's file in PA.
func (w *world) blobKey(data []byte) string { return blobstore.Key(w.WS(apitest.PA), sum(data)) }

// stored runs the check of the stored files as baton audit verify does, on
// the store the world's configuration names or st, and returns what it says.
func (w *world) stored(st blobstore.Store) string {
	w.t.Helper()
	f := attach.FilesOf(deps.Deps{Config: w.Config()})
	if st != nil {
		f.Store = st
	}
	if err := f.Check(context.Background(), w.OpenReadOnly(w.t).R); err != nil {
		return err.Error()
	}
	return ""
}

// TestStoredFilesFound (guards blob_present and blob_size): on a store of
// invented files, the check passes, then finds each way a file and its row
// can disagree, and nothing else: a delete still pending and a file with no
// row are none.
func TestStoredFilesFound(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		log, pic, secret, dropped := []byte("a log of the run\n"), pngBytes(t, 900, 300), pngBytes(t, 32, 16), []byte("a log withdrawn\n")
		w.uploaded(w.impl, pa7, "run.log", log)
		w.uploaded(w.impl, pa7, "shot.png", pic)
		redacted := w.uploaded(w.impl, pa7, "secret.png", secret)
		withdrawn := w.uploaded(w.impl, pa7, "dropped.log", dropped)
		w.RunJob(t, attach.JobBlobs)
		w.redact(redacted)
		w.withdraw(pa7, withdrawn)
		if got := w.stored(nil); got != "" {
			t.Fatalf("with two deletes pending: %s", got)
		}
		w.RunJob(t, attach.JobBlobs)
		if got := w.stored(nil); got != "" {
			t.Fatalf("a sound store: %s", got)
		}

		root := filepath.Join(w.DataDir(), "blobs")
		path := func(key string) string { return filepath.Join(root, filepath.FromSlash(key)) }
		write := func(key string, data []byte, age time.Duration) {
			t.Helper()
			if err := os.WriteFile(path(key), data, 0o600); err != nil {
				t.Fatal(err)
			}
			at := time.Now().Add(-age)
			if err := os.Chtimes(path(key), at, at); err != nil {
				t.Fatal(err)
			}
		}
		assumed := "\nthe files were looked for in " + root +
			", as no --storage was given: if the server was started with --storage s3, give the --storage flags it was started with"
		ws, hash := w.WS(apitest.PA), sum(pic)
		small, large := blobstore.ThumbKey(ws, hash, 400), blobstore.ThumbKey(ws, hash, 800)
		for _, c := range []struct {
			name, key string
			data      []byte // what the key then holds; nil removes it
			age       time.Duration
			want      string
		}{
			{"a file removed", w.blobKey(log), nil, 0, w.blobKey(log) + ": a live blob's bytes are missing" + assumed},
			{"a file truncated", w.blobKey(log), log[:5], 0,
				fmt.Sprintf("%s: a live blob's file has 5 bytes, and its row says %d%s", w.blobKey(log), len(log), assumed)},
			{"a thumbnail removed", small, nil, 0, small + ": a thumbnail made of a live blob is missing or empty" + assumed},
			{"a thumbnail emptied", large, []byte{}, 0, large + ": a thumbnail made of a live blob is missing or empty" + assumed},
			{"a redacted file left", w.blobKey(secret), secret, time.Hour, w.blobKey(secret) + ": a redacted blob's bytes are still stored"},
			{"a redacted file written just now, as an upload in flight writes one", w.blobKey(secret), secret, 0, ""},
			{"a redacted picture's thumbnail left", blobstore.ThumbKey(ws, sum(secret), 400), pic, time.Hour,
				blobstore.ThumbKey(ws, sum(secret), 400) + ": a redacted blob's thumbnail is still stored"},
			{"a withdrawn file left", w.blobKey(dropped), dropped, time.Hour, w.blobKey(dropped) + ": a withdrawn-only blob's bytes are still stored"},
			{"a file with no row", w.blobKey([]byte("no row")), []byte("no row"), time.Hour, ""},
		} {
			was, err := os.ReadFile(path(c.key))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if c.data == nil {
				if err := os.Remove(path(c.key)); err != nil {
					t.Fatal(err)
				}
			} else {
				write(c.key, c.data, c.age)
			}
			if got := w.stored(nil); got != c.want {
				t.Errorf("%s: %q, want %q", c.name, got, c.want)
			}
			if was == nil {
				if err := os.Remove(path(c.key)); err != nil {
					t.Fatal(err)
				}
			} else {
				write(c.key, was, 0)
			}
		}

		// Every file gone, their folders kept: the first are named, the rest
		// counted.
		for i := range 25 {
			w.uploaded(w.lead, pa7, fmt.Sprintf("many-%d.log", i), fmt.Appendf(nil, "log %d\n", i))
		}
		if err := os.Rename(root, root+"-kept"); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, fmt.Sprint(ws)), 0o700); err != nil {
			t.Fatal(err)
		}
		if got := w.stored(nil); strings.Count(got, "\n") != 21 || !strings.Contains(got, "\nand 9 more\n") {
			t.Errorf("29 files gone: %s", got)
		}
		// The folder may be a link to where the files are.
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(root+"-kept", root); err != nil {
			t.Fatal(err)
		}
		if got := w.stored(nil); got != "" {
			t.Errorf("the store's folder behind a link: %s", got)
		}
	})
}

// besides is a store that runs a step before its nth listing, and another
// after it, as a server writing beside the check would.
type besides struct {
	blobstore.Store
	n           int
	step, after func(n int)
}

func (b *besides) List(ctx context.Context, prefix string, fn func(blobstore.Object) error) error {
	b.n++
	b.step(b.n)
	defer func() {
		if b.after != nil {
			b.after(b.n)
		}
	}()
	return b.Store.(blobstore.Lister).List(ctx, prefix, fn)
}

// TestStoredFilesBesideWrites (guard blob_present_beside): a write that
// lands between the check's reading of the rows and its listing of the
// files is no break: a withdrawal and a redaction whose delete jobs ran, an
// upload of bytes only a withdrawn attachment had, a withdrawal and an
// upload of the same bytes with a listing between them, and an upload in
// flight, its bytes promoted and its command not yet run.
func TestStoredFilesBesideWrites(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		var hold atomic.Pointer[chan struct{}]
		reached := make(chan struct{}, 1)
		w := newWorld(t, eng, apitest.WithHooks(&core.Hooks{BeforeLock: func(op string) {
			if c := hold.Load(); c != nil && op == "attachment.upload" {
				reached <- struct{}{}
				<-*c
			}
		}}))
		pa7 := w.ticket()
		one, two, three := []byte("the first log\n"), []byte("the second log\n"), []byte("the third log\n")
		a, b := w.uploaded(w.impl, pa7, "one.log", one), w.uploaded(w.impl, pa7, "two.log", two)
		w.uploaded(w.impl, pa7, "three.log", three)
		disk := attach.FilesOf(deps.Deps{Config: w.Config()}).Store
		beside := func(what string, at int, fn func()) {
			t.Helper()
			ran := false
			if got := w.stored(&besides{Store: disk, step: func(n int) {
				if n == at {
					ran = true
					fn()
				}
			}}); got != "" {
				t.Errorf("%s: %s", what, got)
			}
			if !ran {
				t.Errorf("%s: the check made no listing %d", what, at)
			}
			if got := w.stored(nil); got != "" {
				t.Errorf("after %s: %s", what, got)
			}
		}
		beside("a withdrawal and its delete job", 1, func() { w.withdraw(pa7, a); w.RunJob(t, attach.JobBlobs) })
		beside("a redaction and its delete job", 1, func() { w.redact(b); w.RunJob(t, attach.JobBlobs) })
		beside("an upload of a withdrawn file", 1, func() { a = w.uploaded(w.impl, pa7, "one.log", one) })

		// Both listings miss the file, and the rows read before and after
		// them have it live, by another attachment.
		if got := w.stored(&besides{Store: disk, step: func(n int) {
			if n == 1 {
				w.withdraw(pa7, a)
				w.RunJob(t, attach.JobBlobs)
			}
		}, after: func(n int) {
			if n == 2 {
				a = w.uploaded(w.impl, pa7, "one.log", one)
			}
		}}); got != "" {
			t.Errorf("a withdrawal, its delete job and an upload of the same bytes: %s", got)
		}

		// The upload's bytes are promoted, and its command waits longer than
		// the check looks.
		w.withdraw(pa7, a)
		w.RunJob(t, attach.JobBlobs)
		run := make(chan struct{})
		let := sync.OnceFunc(func() { hold.Store(nil); close(run) })
		defer let()
		hold.Store(&run)
		done := make(chan *apitest.Response, 1)
		form := apitest.UploadForm{IdempotencyKey: w.key("attach")}
		go func() { done <- w.impl.Upload(pa7, "one.log", one, form) }()
		<-reached
		if got := w.stored(nil); got != "" {
			t.Errorf("an upload in flight: %s", got)
		}
		let()
		if r := <-done; r.Status != http.StatusCreated {
			t.Errorf("the upload held: %d %s", r.Status, r.Body)
		}
		if got := w.stored(nil); got != "" {
			t.Errorf("after an upload in flight: %s", got)
		}
	})
}

// TestAuditBesideUploadsAndDeletes: baton audit verify passes each time it
// runs beside a server that uploads, withdraws and redacts files, some of
// the same bytes, and runs its jobs.
func TestAuditBesideUploadsAndDeletes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		stop := make(chan struct{})
		stopped := func() bool {
			select {
			case <-stop:
				return true
			default:
				return false
			}
		}
		var wg sync.WaitGroup
		var uploads, deletes atomic.Int64
		pic := pngBytes(t, 64, 32)
		for i := range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for n := 0; !stopped(); n++ {
					data, name := pic, "shared.png"
					if n%3 != 0 {
						data, name = fmt.Appendf(nil, "log %d of %d\n", n%5, i), "own.log"
					}
					r := w.impl.Upload(pa7, name, data, apitest.UploadForm{IdempotencyKey: fmt.Sprintf("test:beside:%d:%d", i, n)})
					if r.Status != http.StatusCreated {
						continue // two at once an agent; the rest are refused
					}
					uploads.Add(1)
					var a api.AttachmentUploadOut
					r.JSON(t, &a)
					if w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": a.Attachment.ID},
						body{"idempotency_key": fmt.Sprintf("test:beside-w:%d:%d", i, n)}).Status == http.StatusOK {
						deletes.Add(1)
					}
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stopped() {
				w.RunJob(t, attach.JobBlobs)
			}
		}()
		until := time.Now().Add(2 * time.Minute)
		for n := 0; n < 8 || (uploads.Load() < 8 || deletes.Load() < 8) && time.Now().Before(until); n++ {
			w.Audit(t)
		}
		close(stop)
		wg.Wait()
		if uploads.Load() < 8 || deletes.Load() < 8 {
			t.Errorf("only %d uploads and %d withdrawals ran beside the audit", uploads.Load(), deletes.Load())
		}
		w.RunJob(t, attach.JobBlobs)
		w.Audit(t)
	})
}

// TestStoredFilesInS3 (guard blob_present_unchecked): the check lists the
// bucket the configuration names, and is not made, which is no pass, while
// the store does not answer, without its keys, or when no --storage named
// the store and the data directory never held a file.
func TestStoredFilesInS3(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w, fake := s3World(t, eng)
		pa7 := w.ticket()
		pic, log := pngBytes(t, 900, 300), []byte("a log\n")
		w.uploaded(w.impl, pa7, "shot.png", pic)
		only := w.uploaded(w.impl, pa7, "a.log", log)
		w.RunJob(t, attach.JobBlobs)
		before := fake.Calls()
		if got := w.stored(nil); got != "" {
			t.Fatalf("a sound bucket: %s", got)
		}
		if after := fake.Calls(); after["LIST"]-before["LIST"] != 1 || after["GET"]+after["HEAD"] != before["GET"]+before["HEAD"] {
			t.Errorf("the check called the bucket %v, and before it %v; want one listing more", after, before)
		}

		given := func(change func(c *config.Config)) error {
			cfg := w.Config()
			change(&cfg)
			return attach.FilesOf(deps.Deps{Config: cfg}).Check(context.Background(), w.OpenReadOnly(t).R)
		}
		unchecked := func(what, want string, err error) {
			t.Helper()
			if !errors.Is(err, attach.ErrNotChecked) || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %q", what, err, want)
			}
		}
		fake.Down(true)
		unchecked("while the store is down", "not checked: the attachments' store could not be read", given(func(*config.Config) {}))
		fake.Down(false)
		unchecked("without its keys", "the environment variables TEST_ATTACH_S3_NONE and TEST_ATTACH_S3_SECRET must hold the S3 store's keys",
			given(func(c *config.Config) { c.Storage.AccessKeyEnv = "TEST_ATTACH_S3_NONE" }))
		dataAlone := func(c *config.Config) { c.Storage = config.Default().Storage }
		unchecked("given --data alone", "give the --storage flags it was started with", given(dataAlone))

		if err := attach.Store().Delete(context.Background(), w.blobKey(log)); err != nil {
			t.Fatal(err)
		}
		if got, want := w.stored(nil), w.blobKey(log)+": a live blob's bytes are missing"; got != want {
			t.Errorf("an object removed: %q, want %q", got, want)
		}
		w.withdraw(pa7, only)
		w.RunJob(t, attach.JobBlobs)
		if err := given(func(c *config.Config) { dataAlone(c); c.Storage.Named = true }); err == nil || errors.Is(err, attach.ErrNotChecked) ||
			!strings.Contains(err.Error(), "a live blob's bytes are missing") {
			t.Errorf("given --storage disk: %v, want the files missing", err)
		}
	})
}
