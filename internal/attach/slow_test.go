package attach_test

import (
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/httpapi"
	"baton/internal/store"
	"baton/internal/testenv"
)

// uploadLimit gives attachment.upload a write time-out of its own, so a
// set-up slowed by load keeps the configured one.
func uploadLimit(h *core.Hooks, d time.Duration) {
	h.WriteTimeout = func(op string) time.Duration {
		if op == "attachment.upload" {
			return d
		}
		return 0
	}
}

// pendingFiles are the files in the disk store's pending area.
func pendingFiles(t *testing.T, w *world) []string {
	t.Helper()
	l, err := os.ReadDir(filepath.Join(w.DataDir(), "blobs", "pending"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range l {
		out = append(out, e.Name())
	}
	return out
}

// TestUploadSlowerThanTheWriteLimit (BAT-256): an upload's write time-out
// starts once its body has arrived. One whose bytes take longer than it is
// stored, and the workspace takes other writes meanwhile, so it holds no
// lock; one stalled for longer than it after its bytes arrived is refused
// as busy, whose words name the time-out, and stores nothing. Guard
// write_limit_after_body.
func TestUploadSlowerThanTheWriteLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		const limit = 4 * time.Second
		hooks := &core.Hooks{}
		uploadLimit(hooks, limit)
		var stall atomic.Bool
		hooks.BeforeLock = func(op string) {
			if op == "attachment.upload" && stall.Load() {
				time.Sleep(1500 * time.Millisecond)
			}
		}
		w := newWorld(t, eng, apitest.WithHooks(hooks))
		pa7 := w.ticket()
		release, done := make(chan struct{}), make(chan *apitest.Response, 1)
		start := time.Now()
		go trickle(w.impl, pa7, "slow:body", release, done)
		w.ticket()
		if took := time.Since(start); took > limit {
			t.Logf("a ticket made while the body arrived took %s", took)
		}
		time.Sleep(limit + 500*time.Millisecond - time.Since(start))
		close(release)
		(<-done).WantStatus(t, http.StatusCreated)

		uploadLimit(hooks, time.Second)
		stall.Store(true)
		res := w.upload(w.impl, pa7, "late.log", []byte("late\n"), nil)
		if res.Status != http.StatusServiceUnavailable || !strings.Contains(string(res.Body), "1s write time-out") {
			t.Errorf("an upload stalled past its time-out, its bytes there: %d %s", res.Status, res.Body)
		}
		if l := pendingFiles(t, w); len(l) > 0 {
			t.Errorf("files left pending: %v", l)
		}
	})
}

// TestUploadPastItsTime: an upload whose body has not arrived within
// httpapi.UploadTimeout is refused with 400 in words that say so, not as a
// store that did not answer, and its staged file, its turn and its
// connection are given up; the form's small parts are under the same
// limit. Guard body_timeout.
func TestUploadPastItsTime(t *testing.T) {
	old := httpapi.UploadTimeout
	httpapi.UploadTimeout = 700 * time.Millisecond
	t.Cleanup(func() { httpapi.UploadTimeout = old })
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		cut := func(what string, res *apitest.Response) {
			t.Helper()
			if res.Status != http.StatusBadRequest || !strings.Contains(string(res.Body), "did not arrive within 700ms") ||
				!strings.Contains(string(res.Body), "faster link") {
				t.Errorf("%s: %d %s", what, res.Status, res.Body)
			}
		}
		never := make(chan struct{})
		defer close(never)
		for i := range 3 { // more than the actor's two turns
			done := make(chan *apitest.Response, 1)
			go trickle(w.impl, pa7, w.key("slow"), never, done)
			select {
			case res := <-done:
				cut("a file still arriving", res)
			case <-time.After(20 * time.Second):
				t.Fatalf("upload %d still arriving after 20 s", i)
			}
		}
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			mw.WriteField("idempotency_key", "slow:part")
			mw.CreateFormField("entry")
		}()
		cut("a small part still arriving", w.impl.UploadStream(pa7, pr, mw.FormDataContentType()))
		pw.Close()
		if l := pendingFiles(t, w); len(l) > 0 {
			t.Errorf("files left pending: %v", l)
		}
		w.upload(w.impl, pa7, "next.log", []byte("next\n"), nil).WantStatus(t, http.StatusCreated)
	})
}
