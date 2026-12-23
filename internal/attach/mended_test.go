package attach_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"baton/internal/attach"
	"baton/internal/deps"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestUploadMendsTruncated: when a stored file was cut short, as by a
// restore that ran out of disk, uploading the same bytes again stores them
// whole, though the workspace has a live blob of them: the check of the
// stored files, which named the file, then passes.
func TestUploadMendsTruncated(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		data := bytes.Repeat([]byte("a build log line\n"), 400)
		w.upload(w.impl, pa7, "build.log", data, nil).WantStatus(t, http.StatusCreated)
		file := filepath.Join(w.DataDir(), "blobs", filepath.FromSlash(w.blobKey(data)))
		if err := os.Truncate(file, 100); err != nil {
			t.Fatal(err)
		}
		check := func() error {
			return attach.FilesOf(deps.Deps{Config: w.Config()}).Check(context.Background(), w.OpenReadOnly(t).R)
		}
		if err := check(); err == nil {
			t.Fatal("the check passes a truncated file")
		}
		w.upload(w.impl, pa7, "build.log", data, nil).WantStatus(t, http.StatusCreated)
		if b, err := os.ReadFile(file); err != nil || !bytes.Equal(b, data) {
			t.Errorf("the stored file holds %d bytes of %d, %v", len(b), len(data), err)
		}
		if err := check(); err != nil {
			t.Errorf("the check after the upload: %v", err)
		}
	})
}
