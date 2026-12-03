package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"

	"baton/internal/api"
)

// DocPicture is one picture an import sends: the path its text cites it
// by, relative to the file, and its bytes.
type DocPicture struct {
	Path string
	Data []byte
}

// ImportDoc sends doc.import: a markdown file as a document of the
// workspace ws, as version 1 or with its history as versions. With
// pictures, it sends a multipart form: the body part, then each picture
// as a file part named by its path (R340).
func (c *Client) ImportDoc(ctx context.Context, ws string, body api.DocImportBody, pictures ...DocPicture) (*api.DocAck, *Response, error) {
	if len(pictures) == 0 {
		return call[api.DocAck](ctx, c, "doc.import", map[string]string{"ws": ws}, body)
	}
	form, contentType, err := importForm(body, pictures)
	if err != nil {
		return nil, nil, err
	}
	op, ok := Lookup("doc.import")
	if !ok {
		return nil, nil, fmt.Errorf("no operation doc.import in the API contract")
	}
	p, err := FillPath(op.Path, map[string]string{"ws": ws})
	if err != nil {
		return nil, nil, fmt.Errorf("doc.import: %w", err)
	}
	res, err := c.Do(ctx, Request{Method: op.Method, Path: p, Body: form, Header: http.Header{"Content-Type": {contentType}}})
	if err != nil {
		return nil, res, err
	}
	out, err := Decode[api.DocAck](res)
	return out, res, err
}

// quoted escapes a filename for a Content-Disposition header.
var quoted = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// importForm is doc.import's multipart form: the body part, its JSON, then
// a file part for each picture, its filename the path the text cites.
func importForm(body api.DocImportBody, pictures []DocPicture) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="body"`)
	h.Set("Content-Type", "application/json")
	w, err := mw.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return nil, "", err
	}
	for _, p := range pictures {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, quoted.Replace(p.Path)))
		h.Set("Content-Type", "application/octet-stream")
		w, err := mw.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := w.Write(p.Data); err != nil {
			return nil, "", err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// ExportDoc sends doc.export: the document's current version as plain
// markdown, with the pictures it cites.
func (c *Client) ExportDoc(ctx context.Context, ws, doc string) (*api.DocExportOut, *Response, error) {
	return call[api.DocExportOut](ctx, c, "doc.export", map[string]string{"ws": ws, "doc": doc}, nil)
}
