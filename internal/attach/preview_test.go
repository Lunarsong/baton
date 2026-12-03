package attach_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/store"
	"baton/internal/testenv"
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
		w.RunJob(t, attach.JobBlobs)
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
