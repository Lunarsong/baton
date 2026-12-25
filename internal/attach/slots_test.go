package attach_test

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"sync"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// trickle sends an upload whose file arrives a byte at a time until
// release closes, then whole; it answers on done.
func trickle(c *apitest.Client, ticket, key string, release <-chan struct{}, done chan<- *apitest.Response) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		mw.WriteField("idempotency_key", key)
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="file"; filename="slow.log"`)
		h.Set("Content-Type", "text/plain")
		fw, _ := mw.CreatePart(h)
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-release:
				fw.Write([]byte("\n"))
				mw.Close()
				pw.Close()
				return
			case <-tick.C:
				if _, err := fw.Write([]byte("x")); err != nil {
					return
				}
			}
		}
	}()
	var res *apitest.Response
	defer func() { done <- res }()
	res = c.UploadStream(ticket, pr, mw.FormDataContentType())
}

// TestSlowBodiesHoldNoSlot: an upload takes one of the instance's four
// checking slots only once its body has arrived, for reading and linting
// it, and one actor sends two uploads at once, a third waiting its turn
// (review round 1, S5). Two agents each send two uploads whose bytes
// trickle in; lead's ordinary upload is stored while the four trickle,
// without waiting for a slot, and a third of one agent's waits until its
// two are whole, then is stored. Guards check_slot_after_body and
// actor_uploads.
func TestSlowBodiesHoldNoSlot(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		other := w.Agent("impl-3", "box-c", "implementer", apitest.WithScopes("read", "write", "attach"))
		pa7 := w.ticket()
		release := make(chan struct{})
		whole := sync.OnceFunc(func() { close(release) })
		// Before the server stops, which waits for the uploads still arriving.
		t.Cleanup(whole)
		done := make(chan *apitest.Response, 4)
		for i, c := range []*apitest.Client{w.impl, w.impl, other, other} {
			go trickle(c, pa7, fmt.Sprintf("slow:%d", i), release, done)
		}
		// The four bodies are arriving: each has its turn, and its bytes in
		// pending/.
		for start := time.Now(); len(pendingFiles(t, w)) < 4; time.Sleep(20 * time.Millisecond) {
			if time.Since(start) > 30*time.Second {
				t.Fatalf("the four slow uploads did not begin: %v", pendingFiles(t, w))
			}
		}
		third := make(chan *apitest.Response, 1)
		start := time.Now()
		go func() {
			var res *apitest.Response
			defer func() { third <- res }()
			res = w.impl.Upload(pa7, "third.log", []byte("third\n"), apitest.UploadForm{IdempotencyKey: "third"})
		}()
		// Waiting for a slot, it would be refused after 10 s: none comes free
		// before release.
		w.upload(w.lead, pa7, "lead.log", []byte("lead's\n"), nil).WantStatus(t, http.StatusCreated)
		// The third holds no turn while impl-1's two trickle: within 3 s,
		// well inside the 10 s it may wait, it is still waiting.
		var early *apitest.Response
		select {
		case early = <-third:
			t.Errorf("impl-1's third upload did not wait for its turn while its two trickled: %+v", early)
		case <-time.After(3*time.Second - time.Since(start)):
		}
		whole()
		for i := 0; i < 4; i++ {
			if res := <-done; res == nil || res.Status != http.StatusCreated {
				t.Errorf("a slow upload, once whole: %+v", res)
			}
		}
		if early == nil {
			if res := <-third; res == nil || res.Status != http.StatusCreated {
				t.Errorf("impl-1's third upload, once its turn came: %+v", res)
			}
		}
	})
}
