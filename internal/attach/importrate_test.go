package attach_test

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestStalledImportCountsItsPictures: an import's pictures count in its
// actor's upload rate as each arrives, not once its form is whole, so
// imports that stall with a picture staged put no more on the disk in a
// minute than uploads do. Each picture counts once.
func TestStalledImportCountsItsPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		one, two := string(pngBytes(t, 40, 30)), string(pngBytes(t, 30, 40))
		defer attach.SetRates(int64(len(one)+len(two)), 1<<20)()
		w := newWorld(t, eng)
		send := func(release <-chan struct{}) *apitest.Response {
			b, _ := json.Marshal(body{"idempotency_key": w.key("import"), "title": "Checkout notes",
				"text": "# Checkout\n\n![one](one.png)\n\n![two](two.png)\n"})
			form, ct := halfForm(t, release, [3]string{"body", "", string(b)}, [3]string{"file", "one.png", one}, [3]string{"file", "two.png", two})
			return w.pat.FormStream("doc.import", "/v1/workspaces/PA/docs/import", form, ct)
		}
		w.pat.CSRF()
		release, whole, done := make(chan struct{}), make(chan struct{}), make(chan *apitest.Response, 1)
		close(whole)
		free := sync.OnceFunc(func() { close(release) })
		t.Cleanup(free) // a failed check leaves no request waiting for its body
		go func() { done <- send(release) }()
		for end := time.Now().Add(20 * time.Second); len(pendingFiles(t, w)) < 2 && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		}
		send(whole).WantProblem(t, http.StatusTooManyRequests, problem.CodeRateLimited)
		if l := pendingFiles(t, w); len(l) != 2 {
			t.Errorf("%d files pending beside the refused import, want the stalled one's 2", len(l))
		}
		free()
		(<-done).WantStatus(t, http.StatusCreated)
	})
}
