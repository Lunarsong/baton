package httpapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rawPicture is a file answer's bytes in the test: a PNG's signature, which
// is not UTF-8.
const rawPicture = "\x89PNG\r\n\x1a\nnot a whole picture"

// rawETag is the test picture's ETag.
const rawETag = `"9f86d081884c"`

// bindRaw binds the test's upload and content handlers: the upload reads
// its file in its Prepare phase, before the lock, and acknowledges its
// size and hash; the content answers the test picture, or 304 when
// If-None-Match names its ETag.
func bindRaw(r *registry.Registry) {
	core.BindWrite(r, "attachment.upload", core.Write[api.AttachmentUploadIn, struct{}, api.AttachmentUploadOut]{
		Prepare: func(p *core.Pre, in *api.AttachmentUploadIn) (any, error) {
			if core.InCommand(p.Ctx) {
				return nil, errors.New("the upload's Prepare phase ran on a command's context")
			}
			if in.File() == nil {
				return nil, errors.New("the upload has no file part")
			}
			return io.ReadAll(in.File())
		},
		Apply: func(c *core.Cmd, in *api.AttachmentUploadIn, _ *struct{}) (*api.AttachmentUploadOut, error) {
			b := c.Prepared.([]byte)
			sum := sha256.Sum256(b)
			a := api.Attachment{ID: "at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b)), State: api.AttachmentReady}
			return &api.AttachmentUploadOut{Attachment: a.Ack()}, nil
		},
	})
	core.BindRead(r, "attachment.content", func(_ context.Context, _ *core.ReadCmd, in *api.AttachmentContentIn) (*api.AttachmentFileOut, error) {
		out := &api.AttachmentFileOut{ContentType: "image/png", ContentDisposition: `inline; filename="shot.png"`, ETag: rawETag,
			CacheControl: "private, no-cache", ContentSecurity: "sandbox; default-src 'none'; frame-ancestors 'none'", NoSniff: "nosniff",
			ResourcePolicy: "same-origin"}
		if in.IfNoneMatch == rawETag {
			out.NotModified = true
			return out, nil
		}
		out.Open = func() (io.ReadCloser, int64, error) {
			return io.NopCloser(strings.NewReader(rawPicture)), int64(len(rawPicture)), nil
		}
		return out, nil
	})
}

// form builds a multipart body: the fields in order, then, unless file is
// nil, the file part named filename.
func form(t *testing.T, fields [][2]string, filename string, file []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			t.Fatal(err)
		}
	}
	if file != nil {
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), mw.FormDataContentType()
}

// TestRawRoutes (slice 4 plan, sections 2 and 4; registry.Spec.Raw): a
// multipart upload is served through every layer and core, its small parts
// read and checked against the Body's schema and its file part streamed by
// the write's Prepare phase, outside the lock, bytes that are not UTF-8
// included; a body that is not multipart/form-data gets 415, a form with no
// file part or with a filename past its limit 400 validation_failed. A file
// answer streams its bytes with its output's headers, and 304 with no body
// when If-None-Match names its ETag.
func TestRawRoutes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, withBind(bindRaw))
		upload := func(body []byte, contentType string) resp {
			t.Helper()
			return w.do(req{method: http.MethodPost, path: "/v1/tickets/PA-1/attachments", raw: body, cookie: webLead,
				header: map[string]string{"Content-Type": contentType}})
		}

		file := []byte(rawPicture + strings.Repeat("\xff", 4096))
		body, ct := form(t, [][2]string{{"idempotency_key", "PA-1:attach:shot"}, {"meta", `{"revision":"9c41e7a"}`}}, "shots/shot.png", file)
		r := upload(body, ct)
		r.want(t, http.StatusCreated, "")
		var out api.AttachmentUploadOut
		r.json(t, &out)
		sum := sha256.Sum256(file)
		if out.Attachment.Size != int64(len(file)) || out.Attachment.SHA256 != hex.EncodeToString(sum[:])[:12] {
			t.Fatalf("the upload's acknowledgement: %+v, want %d bytes and hash %s", out.Attachment, len(file), hex.EncodeToString(sum[:])[:12])
		}
		if len(r.body) > api.AttachmentAckMax {
			t.Errorf("the acknowledgement is %d bytes; the budget is %d", len(r.body), api.AttachmentAckMax)
		}

		upload([]byte(`{"filename":"shot.png"}`), "application/json").want(t, http.StatusUnsupportedMediaType, problem.CodeUnsupportedMediaType)

		body, ct = form(t, [][2]string{{"idempotency_key", "PA-1:attach:none"}}, "", nil)
		if p := upload(body, ct).want(t, http.StatusBadRequest, problem.CodeValidationFailed).problem(t); p.Field != "file" {
			t.Errorf("a form with no file part: field %q, want file", p.Field)
		}
		body, ct = form(t, nil, strings.Repeat("n", api.AttachmentFilenameMax+1), []byte("x"))
		upload(body, ct).want(t, http.StatusBadRequest, problem.CodeValidationFailed)
		body, ct = form(t, [][2]string{{"colour", "blue"}}, "shot.png", []byte("x"))
		if p := upload(body, ct).want(t, http.StatusBadRequest, problem.CodeValidationFailed).problem(t); p.Field != "colour" {
			t.Errorf("a form with an unknown part: field %q, want colour", p.Field)
		}

		get := func(header map[string]string) resp {
			t.Helper()
			return w.do(req{method: http.MethodGet, path: "/v1/tickets/PA-1/attachments/at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y/content", cookie: webLead,
				header: header})
		}
		r = get(nil)
		r.want(t, http.StatusOK, "")
		if string(r.body) != rawPicture {
			t.Fatalf("the file answer's bytes: %q", r.body)
		}
		for name, want := range map[string]string{"Content-Type": "image/png", "X-Content-Type-Options": "nosniff", "ETag": rawETag,
			"Cache-Control": "private, no-cache", "Content-Security-Policy": "sandbox; default-src 'none'; frame-ancestors 'none'",
			"Cross-Origin-Resource-Policy": "same-origin", "Content-Length": fmt.Sprint(len(rawPicture))} {
			if got := r.header.Get(name); got != want {
				t.Errorf("the file answer's %s: %q, want %q", name, got, want)
			}
		}
		r = get(map[string]string{"If-None-Match": rawETag})
		if r.status != http.StatusNotModified || len(r.body) != 0 {
			t.Fatalf("a request naming the ETag: %d with %d bytes, want 304 with none", r.status, len(r.body))
		}
	})
}
