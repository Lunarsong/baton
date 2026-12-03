package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestJSONUnescaped: the client writes JSON without HTML escaping, as the
// web's JSON.stringify does, so the web, baton attach and the client send
// the same bytes. An upload's metadata at its pair limits, 20 names of 40
// and values of 200 '<', takes one byte a character and fits the form's
// 16 KB (R165's RR1-G7); an operation's body keeps '<', '>' and '&' as
// they are.
func TestJSONUnescaped(t *testing.T) {
	meta := map[string]string{}
	for i := range 20 {
		meta[fmt.Sprintf("n%02d", i)+strings.Repeat("x", 37)] = strings.Repeat("<", 200)
	}
	body, contentType, err := uploadBody("run.log", strings.NewReader("first\n"), UploadForm{Meta: meta})
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	var sent []byte
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if p.FormName() == "meta" {
			if sent, err = io.ReadAll(p); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !bytes.Contains(sent, []byte(strings.Repeat("<", 200))) || bytes.Contains(sent, []byte("\\u003c")) {
		t.Errorf("the meta part escapes '<': %.80s…", sent)
	}
	if len(sent) > api.AttachmentFormMax {
		t.Errorf("the meta part takes %d bytes at the pair limits, past the form's %d", len(sent), api.AttachmentFormMax)
	}

	c, f, _ := newClient(t, Options{}, okAnswer(`{}`))
	if _, err := c.Call(context.Background(), "ticket.create", map[string]string{"ws": "PA"}, map[string]string{"title": "a < b && c > d"}); err != nil {
		t.Fatal(err)
	}
	if f.bodies[0] != `{"title":"a < b && c > d"}` {
		t.Errorf("ticket.create sent %s", f.bodies[0])
	}
}
