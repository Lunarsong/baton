package doc_test

import (
	"image/color"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/httpapi"
	"baton/internal/store"
	"baton/internal/testenv"
)

// storedFiles are the disk store's files, pending ones apart.
func storedFiles(t *testing.T, w *apitest.World) (pending, promoted []string) {
	t.Helper()
	root := filepath.Join(w.DataDir(), "blobs")
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.Contains(filepath.ToSlash(p), "/pending/") {
			pending = append(pending, p)
		} else {
			promoted = append(promoted, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return pending, promoted
}

// slowForm is a form that stops 20 bytes into its last picture until
// release closes, then arrives whole.
func slowForm(t *testing.T, release <-chan struct{}, b body, pics ...pic) (io.Reader, string) {
	t.Helper()
	return slowFormIn(t, release, len(pics)-1, b, pics...)
}

// slowFormIn is slowForm that stops in picture n of the form.
func slowFormIn(t *testing.T, release <-chan struct{}, n int, b body, pics ...pic) (io.Reader, string) {
	t.Helper()
	form, ct := importForm(t, b, pics...)
	cut := strings.LastIndex(string(form), string(pics[n].data)) + 20
	pr, pw := io.Pipe()
	go func() {
		pw.Write(form[:cut])
		<-release
		pw.Write(form[cut:])
		pw.Close()
	}()
	return pr, ct
}

// TestImportSlowerThanTheWriteLimit (BAT-256): an import's write time-out
// starts once its whole form has arrived, and it promotes no picture
// before that: while the second picture stalls past the time-out, the
// first is only staged, so no job waits for its bytes' gate and none can
// delete them under the import. Once whole it commits with both pictures.
// Guards write_limit_after_body and import_whole_form.
func TestImportSlowerThanTheWriteLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		const limit = 4 * time.Second
		w := apitest.New(t, eng, apitest.WithHooks(&core.Hooks{WriteTimeout: func(op string) time.Duration {
			if op == "doc.import" {
				return limit
			}
			return 0
		}}))
		lead := w.Lead()
		release, done := make(chan struct{}), make(chan *apitest.Response, 1)
		form, ct := slowForm(t, release, body{"idempotency_key": "slow:import", "title": "Checkout notes",
			"text": "# Checkout notes\n\n![one](one.png)\n\n![two](two.png)\n"},
			pic{"one.png", pngOf(t, color.RGBA{200, 40, 40, 255})}, pic{"two.png", pngOf(t, color.RGBA{40, 40, 200, 255})})
		start := time.Now()
		go func() { done <- lead.FormStream("doc.import", "/v1/workspaces/PA/docs/import", form, ct) }()
		time.Sleep(limit + 500*time.Millisecond)
		if pending, promoted := storedFiles(t, w); len(pending) != 2 || len(promoted) != 0 {
			t.Errorf("while the second picture stalls: %d files pending and %v promoted; want both pending", len(pending), promoted)
		}
		close(release)
		res := <-done
		if res.Status != http.StatusCreated {
			t.Fatalf("an import whose form took %s to arrive, over its %s time-out: %d %s", time.Since(start).Round(time.Millisecond), limit, res.Status, res.Body)
		}
		if pending, promoted := storedFiles(t, w); len(pending) != 0 || len(promoted) != 2 {
			t.Errorf("once stored: %v pending and %d promoted", pending, len(promoted))
		}
	})
}

// TestImportPicturesStartLate: a picture whose bytes begin to arrive once
// the write's time-out has passed, those before it having taken that long,
// is taken in as the first is: its actor's turn, the quota and the
// free-space floor are asked under a time-out of its own. An import of
// several pictures over a slow link is stored.
func TestImportPicturesStartLate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		const limit = 4 * time.Second
		w := apitest.New(t, eng, apitest.WithHooks(&core.Hooks{WriteTimeout: func(op string) time.Duration {
			if op == "doc.import" {
				return limit
			}
			return 0
		}}))
		release := make(chan struct{})
		form, ct := slowFormIn(t, release, 0, body{"idempotency_key": "late:start", "title": "Checkout notes",
			"text": "# Checkout notes\n\n![one](one.png)\n\n![two](two.png)\n\n![three](three.png)\n"},
			pic{"one.png", pngOf(t, color.RGBA{200, 40, 40, 255})}, pic{"two.png", pngOf(t, color.RGBA{40, 40, 200, 255})},
			pic{"three.png", pngOf(t, color.RGBA{40, 200, 40, 255})})
		time.AfterFunc(limit+500*time.Millisecond, func() { close(release) })
		w.Lead().FormStream("doc.import", "/v1/workspaces/PA/docs/import", form, ct).WantStatus(t, http.StatusCreated)
		if pending, promoted := storedFiles(t, w); len(pending) != 0 || len(promoted) != 3 {
			t.Errorf("once stored: %v pending and %d promoted", pending, len(promoted))
		}
	})
}

// TestImportPastItsTime: an import whose form has not arrived within
// httpapi.UploadTimeout is refused in words that say so, which name no
// picture as refused, and leaves none of its pictures behind.
func TestImportPastItsTime(t *testing.T) {
	old := httpapi.UploadTimeout
	httpapi.UploadTimeout = 700 * time.Millisecond
	t.Cleanup(func() { httpapi.UploadTimeout = old })
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		never := make(chan struct{})
		defer close(never)
		form, ct := slowForm(t, never, body{"idempotency_key": "late:import", "title": "Checkout notes",
			"text": "# Checkout notes\n\n![one](one.png)\n\n![two](two.png)\n"},
			pic{"one.png", pngOf(t, color.RGBA{200, 40, 40, 255})}, pic{"two.png", pngOf(t, color.RGBA{40, 40, 200, 255})})
		res := w.Lead().FormStream("doc.import", "/v1/workspaces/PA/docs/import", form, ct)
		if res.Status != http.StatusBadRequest || !strings.Contains(string(res.Body), `"detail":"The body did not arrive within 700ms`) {
			t.Errorf("%d %s", res.Status, res.Body)
		}
		if pending, promoted := storedFiles(t, w); len(pending)+len(promoted) != 0 {
			t.Errorf("left behind: %v %v", pending, promoted)
		}
	})
}
