package attach_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/thumb"
)

// TestTallScreenshotPreview: a PNG screenshot past 25 megapixels (2,600 ×
// 10,000) is acknowledged pending, not "no preview", and the job makes its
// thumbnails, 800 and 400 pixels tall (R473).
func TestTallScreenshotPreview(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2600, 10000))
	for i := range img.Pix {
		img.Pix[i] = byte(i/img.Stride%7*30 + i%4*10)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	pic := b.Bytes()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		a := w.uploaded(w.impl, pa7, "admin-page.png", pic).Attachment
		if a.State != api.AttachmentPending {
			t.Fatalf("a 26-megapixel PNG is acknowledged %q", a.State)
		}
		w.drawn(t)
		for size, want := range map[string]image.Point{"400": {104, 400}, "800": {208, 800}} {
			th := w.lead.CallQuery("attachment.thumbnail", apitest.P{"key": pa7, "id": a.ID}, map[string][]string{"size": {size}}, nil).
				WantStatus(t, http.StatusOK)
			got, err := png.Decode(bytes.NewReader(th.Body))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds().Size() != want {
				t.Errorf("thumbnail %s: %v, want %v", size, got.Bounds().Size(), want)
			}
		}
		var after api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": a.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		if after.Attachment.State != api.AttachmentReady {
			t.Errorf("after the job: %q", after.Attachment.State)
		}
	})
}

// blobJobs runs the attach module's blob jobs once.
func (w *world) blobJobs(t *testing.T) error {
	t.Helper()
	for _, m := range w.App.Modules {
		if m.Jobs == nil {
			continue
		}
		for _, j := range m.Jobs(w.App.Deps) {
			if j.Name == attach.JobBlobs {
				return j.Run(context.Background())
			}
		}
	}
	t.Fatal("no module has the blob jobs")
	return nil
}

// drawn runs the blob jobs until no picture's drawing ran past its time, as
// a large one's can on a computer busy with other work.
func (w *world) drawn(t *testing.T) {
	t.Helper()
	for range attach.SlowTries + 1 {
		err := w.blobJobs(t)
		if err == nil {
			return
		}
		if !errors.Is(err, thumb.ErrSlow) {
			t.Fatal(err)
		}
		w.Advance(20 * time.Minute)
	}
	t.Fatal("the picture is too slow to draw")
}

// A picture whose drawing runs past its time, as on a computer busy with
// other work, stays on its way and is tried again later: its preview is
// late, not lost. One that is slow every time has none in the end, and is
// not tried again.
func TestSlowPreviewIsTriedAgain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		draws, slowUntil := 0, 3
		t.Cleanup(attach.SetSlowDraws(func() bool { draws++; return draws <= slowUntil }))
		state := func(id string) string {
			var got api.AttachmentGetOut
			w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Attachment.State
		}
		a := w.uploaded(w.impl, pa7, "busy.png", pngBytes(t, 40, 30)).Attachment
		for try := 1; try <= slowUntil; try++ {
			if err := w.blobJobs(t); !errors.Is(err, thumb.ErrSlow) || draws != try {
				t.Fatalf("draw %d ran past its time: %d draws, %v", try, draws, err)
			}
			if got := state(a.ID); got != api.AttachmentPending {
				t.Fatalf("after %d slow draws: %q, want it still pending", try, got)
			}
			// Not at once: its wait doubles from a second.
			if err := w.blobJobs(t); err != nil || draws != try {
				t.Fatalf("tried again at once: %d draws after %d, %v", draws, try, err)
			}
			w.Advance(time.Duration(1<<(try-1)) * time.Second)
		}
		if err := w.blobJobs(t); err != nil || state(a.ID) != api.AttachmentReady {
			t.Fatalf("a quick draw after %d slow ones: %q, %v; want ready", slowUntil, state(a.ID), err)
		}

		draws, slowUntil = 0, 1<<30
		b := w.uploaded(w.impl, pa7, "slow.png", pngBytes(t, 41, 30)).Attachment
		for draws <= attach.SlowTries {
			if got := state(b.ID); got != api.AttachmentPending {
				t.Fatalf("after %d slow draws: %q, want it still pending", draws, got)
			}
			before := draws
			if err := w.blobJobs(t); draws != before+1 || !errors.Is(err, thumb.ErrSlow) && draws <= attach.SlowTries {
				t.Fatalf("%d draws, %v", draws, err)
			}
			w.Advance(time.Hour)
		}
		if got := state(b.ID); got != api.AttachmentNoPreview {
			t.Errorf("after %d slow draws: %q, want no preview", draws, got)
		}
		if n := draws; w.blobJobs(t) != nil || draws != n {
			t.Errorf("a picture given up on was drawn again")
		}
	})
}
