package apitest

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

// UploadForm is an upload's form but its file: the parts
// attachment.upload takes, each sent only when set.
type UploadForm struct {
	IdempotencyKey string
	Entry          string
	Meta           map[string]string
	// FileType is the file part's Content-Type; application/octet-stream
	// when empty.
	FileType string
	// Kind is the kind part: page uploads an interactive page.
	Kind string
}

// Upload sends attachment.upload as c: data as the file named filename on
// the ticket key, its form's small parts first and the file last, as
// multipart/form-data with the client's credential.
func (c *Client) Upload(key, filename string, data []byte, form UploadForm) *Response {
	c.w.T.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	field := func(name, value string) {
		if err := mw.WriteField(name, value); err != nil {
			c.w.T.Fatalf("apitest: upload: %v", err)
		}
	}
	if form.IdempotencyKey != "" {
		field("idempotency_key", form.IdempotencyKey)
	}
	if form.Entry != "" {
		field("entry", form.Entry)
	}
	if form.Kind != "" {
		field("kind", form.Kind)
	}
	if form.Meta != nil {
		b, err := json.Marshal(form.Meta)
		if err != nil {
			c.w.T.Fatalf("apitest: upload: %v", err)
		}
		field("meta", string(b))
	}
	ft := form.FileType
	if ft == "" {
		ft = "application/octet-stream"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+escapeQuotes(filename)+`"`)
	h.Set("Content-Type", ft)
	fw, err := mw.CreatePart(h)
	if err != nil {
		c.w.T.Fatalf("apitest: upload: %v", err)
	}
	fw.Write(data)
	if err := mw.Close(); err != nil {
		c.w.T.Fatalf("apitest: upload: %v", err)
	}
	return c.UploadRaw(key, buf.Bytes(), mw.FormDataContentType())
}

// UploadRaw sends body as attachment.upload's form with contentType, as
// it is, for a test of a malformed form.
func (c *Client) UploadRaw(key string, body []byte, contentType string) *Response {
	c.w.T.Helper()
	if c.web && c.csrf == "" && !c.csrfSet {
		c.fetchCSRF()
	}
	res := c.doType(http.MethodPost, "/v1/tickets/"+url.PathEscape(key)+"/attachments", bytes.NewReader(body), contentType)
	res.Op = "attachment.upload"
	return res
}

// UploadStream sends attachment.upload's form as body yields it, with
// contentType, for a test of a sender whose bytes arrive slowly. It may be
// called from a goroutine of the test's.
func (c *Client) UploadStream(key string, body io.Reader, contentType string) *Response {
	res := c.doType(http.MethodPost, "/v1/tickets/"+url.PathEscape(key)+"/attachments", body, contentType)
	res.Op = "attachment.upload"
	return res
}

// Form sends op's multipart form, body, with contentType to path, as a
// JSON or multipart operation takes it (doc.import's pictures).
func (c *Client) Form(op, path string, body []byte, contentType string) *Response {
	c.w.T.Helper()
	return c.FormStream(op, path, bytes.NewReader(body), contentType)
}

// FormStream is Form with a body sent as it comes.
func (c *Client) FormStream(op, path string, body io.Reader, contentType string) *Response {
	c.w.T.Helper()
	if c.web && c.csrf == "" && !c.csrfSet {
		c.fetchCSRF()
	}
	res := c.doType(http.MethodPost, path, body, contentType)
	res.Op = op
	return res
}

// doType is do with the body's Content-Type given.
func (c *Client) doType(method, path string, body io.Reader, contentType string) *Response {
	t := c.w.T
	t.Helper()
	req, err := http.NewRequest(method, c.w.URL+path, body)
	if err != nil {
		t.Fatalf("apitest: %v", err)
	}
	req.Header.Set("Content-Type", contentType)
	switch {
	case c.web:
		req.AddCookie(&http.Cookie{Name: c.w.cookieName(), Value: c.secret})
		req.Header.Set("Origin", c.w.origin())
		req.Header.Set("Baton-Client", "web")
		if c.csrf != "" {
			req.Header.Set("X-CSRF-Token", c.csrf)
		}
	case c.secret != "":
		req.Header.Set("Authorization", "Bearer "+c.secret)
		req.Header.Set("Baton-Client", "cli/apitest")
	}
	if c.Addr != "" {
		req.Header.Set("X-Forwarded-For", c.Addr)
	}
	res, err := c.w.server.Client().Do(req)
	if err != nil {
		t.Fatalf("apitest: %s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("apitest: %s %s: %v", method, path, err)
	}
	return &Response{Status: res.StatusCode, Header: res.Header, Body: b}
}

func escapeQuotes(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}
