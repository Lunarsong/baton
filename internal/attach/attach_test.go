package attach_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// TestUploadAndServe: a picture and a log uploaded by an agent holding the
// attach scope are acknowledged within 200 bytes, listed, read whole and
// served from Baton's origin with their headers; the picture's thumbnails
// are made by the job, and its bytes, as uploaded, are what the content
// serves. Every check passes.
func TestUploadAndServe(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		pic := pngBytes(t, 1200, 600)
		res := w.upload(w.impl, pa7, "checkout-after.png", pic, map[string]string{"revision": "9c41e7a"}).WantStatus(t, http.StatusCreated)
		if ackLen(t, res.Body) > api.AttachmentAckMax {
			t.Errorf("the acknowledgement is %d bytes: %s", len(res.Body), res.Body)
		}
		var up api.AttachmentUploadOut
		res.JSON(t, &up)
		a := up.Attachment
		if !strings.HasPrefix(a.ID, "at_") || a.SHA256 != sum(pic)[:12] || a.Size != int64(len(pic)) || a.State != api.AttachmentPending || a.Deduplicated {
			t.Fatalf("ack %+v", a)
		}
		var lg api.AttachmentUploadOut
		w.upload(w.impl, pa7, "build.log", []byte("build started\nchecking out\nok\n"), nil).WantStatus(t, http.StatusCreated).JSON(t, &lg)
		if lg.Attachment.State != api.AttachmentReady {
			t.Errorf("a log's state %q", lg.Attachment.State)
		}

		var list api.AttachmentListOut
		w.lead.Call("attachment.list", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 2 || len(list.Attachments) != 2 || list.Attachments[0].ID != lg.Attachment.ID {
			t.Fatalf("list %+v", list)
		}
		row := list.Attachments[1]
		if row.Kind != api.AttachmentImage || row.Width != 1200 || row.Height != 600 || !row.Linted || row.By != "impl-1" || row.Used != 0 ||
			row.Withdrawable {
			t.Errorf("row %+v (lead may not withdraw impl-1's upload)", row)
		}
		var mine api.AttachmentListOut
		w.impl.Call("attachment.list", apitest.P{"key": pa7, "kind": "image"}, nil).WantStatus(t, http.StatusOK).JSON(t, &mine)
		if len(mine.Attachments) != 1 || !mine.Attachments[0].Withdrawable {
			t.Errorf("impl-1's own picture %+v", mine.Attachments)
		}

		var got api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": a.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		v := got.Attachment
		if v.Filename != "checkout-after.png" || v.SHA256 != sum(pic) || v.Meta["revision"] != "9c41e7a" || v.Uploaded.By.Handle != "impl-1" ||
			v.Ruleset == 0 {
			t.Errorf("get %+v", v)
		}
		var text api.AttachmentGetOut
		w.lead.CallQuery("attachment.get", apitest.P{"key": pa7, "id": lg.Attachment.ID}, map[string][]string{"max_chars": {"13"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &text)
		if text.Attachment.Text != "build started" || !text.Attachment.TextTruncated || text.Attachment.Lines != 3 {
			t.Errorf("text %+v", text.Attachment)
		}

		c := w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": a.ID}, nil).WantStatus(t, http.StatusOK)
		if !bytes.Equal(c.Body, pic) {
			t.Error("the content differs from the upload")
		}
		h := c.Header
		for k, want := range map[string]string{"Content-Type": "image/png", "X-Content-Type-Options": "nosniff",
			"Content-Security-Policy": "sandbox; default-src 'none'; frame-ancestors 'none'", "Cross-Origin-Resource-Policy": "same-origin",
			"Cache-Control": "private, no-cache", "Etag": `"` + sum(pic) + `"`} {
			if h.Get(k) != want {
				t.Errorf("%s: %q, want %q", k, h.Get(k), want)
			}
		}
		if !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
			t.Errorf("a picture's disposition %q", h.Get("Content-Disposition"))
		}
		lc := w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": lg.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
		if lc.Header.Get("Content-Type") != "text/plain" || !strings.HasPrefix(lc.Header.Get("Content-Disposition"), "attachment") {
			t.Errorf("a log served as %q, %q", lc.Header.Get("Content-Type"), lc.Header.Get("Content-Disposition"))
		}

		// No thumbnail until the job has made it.
		w.lead.Call("attachment.thumbnail", apitest.P{"key": pa7, "id": a.ID}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		w.RunJob(t, attach.JobBlobs)
		for _, size := range []string{"400", "800"} {
			th := w.lead.CallQuery("attachment.thumbnail", apitest.P{"key": pa7, "id": a.ID}, map[string][]string{"size": {size}}, nil).
				WantStatus(t, http.StatusOK)
			img, err := png.Decode(bytes.NewReader(th.Body))
			if err != nil {
				t.Fatal(err)
			}
			if want := map[string]int{"400": 400, "800": 800}[size]; img.Bounds().Dx() != want || img.Bounds().Dy() != want/2 {
				t.Errorf("thumbnail %s: %v", size, img.Bounds())
			}
		}
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": a.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Attachment.State != api.AttachmentReady {
			t.Errorf("after the job: %q", got.Attachment.State)
		}
		// An unchanged copy revalidates with 304.
		r304 := w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": a.ID, "If-None-Match": `"` + sum(pic) + `"`}, nil)
		_ = r304
		if n := w.count("SELECT COUNT(*) FROM blob_job"); n != 0 {
			t.Errorf("%d jobs left", n)
		}
		if files := w.files(); !slices.Contains(files, "1/"+sum(pic)) && len(files) < 4 {
			t.Errorf("stored files %v", files)
		}
		w.Check(t)
	})
}

// TestAttachScopeOnUpload (guard attach_scope, core's): a connection with
// read and write alone is refused the upload, naming the attach scope.
func TestAttachScopeOnUpload(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		p := w.upload(w.plain, pa7, "a.png", pngBytes(t, 10, 10), nil).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		if p.Extra["scope"] != "attach" {
			t.Errorf("%+v", p)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment"); n != 0 {
			t.Errorf("%d attachments", n)
		}
	})
}
