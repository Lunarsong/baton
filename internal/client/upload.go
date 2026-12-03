package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"strings"

	"baton/internal/api"
)

// UploadForm is an upload's form but its file (attachment.upload): each
// part is sent only when set.
type UploadForm struct {
	IdempotencyKey string
	Entry          string
	Meta           map[string]string
	// Kind page uploads the file as an interactive page.
	Kind string
}

// ErrUploadTooLarge is a file over the upload's 25 MB limit, refused
// before anything is sent.
var ErrUploadTooLarge = fmt.Errorf("the file is over the %d MB upload limit", api.AttachmentMax>>20)

// Upload sends attachment.upload through the client's own request path,
// so its token, its name and the Access headers go with it as with any
// call: the form's small parts, then the file, read whole from r (at most
// 25 MB) and named by its base name, as multipart/form-data. Do retries
// what the server marks retryable with the same bytes. A refusal is the
// answer, not an error.
func (c *Client) Upload(ctx context.Context, ticket, filename string, r io.Reader, form UploadForm) (*api.AttachmentUploadOut, *Response, error) {
	body, contentType, err := uploadBody(filename, r, form)
	if err != nil {
		return nil, nil, err
	}
	op, ok := Lookup("attachment.upload")
	if !ok {
		return nil, nil, fmt.Errorf("no operation attachment.upload in the API contract")
	}
	p, err := FillPath(op.Path, map[string]string{"key": ticket})
	if err != nil {
		return nil, nil, fmt.Errorf("attachment.upload: %w", err)
	}
	res, err := c.Do(ctx, Request{Method: op.Method, Path: p, Body: body, Header: http.Header{"Content-Type": {contentType}}})
	if err != nil {
		return nil, res, err
	}
	out, err := Decode[api.AttachmentUploadOut](res)
	return out, res, err
}

// uploadBody is an upload's multipart form: idempotency_key, entry and
// meta when set, then the file, last.
func uploadBody(filename string, r io.Reader, form UploadForm) ([]byte, string, error) {
	data, err := io.ReadAll(io.LimitReader(r, api.AttachmentMax+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > api.AttachmentMax {
		return nil, "", ErrUploadTooLarge
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if form.IdempotencyKey != "" {
		if err := mw.WriteField("idempotency_key", form.IdempotencyKey); err != nil {
			return nil, "", err
		}
	}
	if form.Entry != "" {
		if err := mw.WriteField("entry", form.Entry); err != nil {
			return nil, "", err
		}
	}
	if len(form.Meta) > 0 {
		b, err := marshal(form.Meta)
		if err != nil {
			return nil, "", err
		}
		if err := mw.WriteField("meta", string(b)); err != nil {
			return nil, "", err
		}
	}
	if form.Kind != "" {
		if err := mw.WriteField("kind", form.Kind); err != nil {
			return nil, "", err
		}
	}
	name := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "").Replace(name)+`"`)
	h.Set("Content-Type", "application/octet-stream")
	fw, err := mw.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, "", err
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}
