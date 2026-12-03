package registry_test

import (
	"io"
	"mime/multipart"
	"strings"
	"testing"

	"baton/internal/registry"
)

type uploadIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body struct {
		IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
		Note           string `json:"note,omitempty" lint:"text"`
	}
}

func (*uploadIn) ReadMultipart(*multipart.Reader) error { return nil }

type plainUploadIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body struct {
		IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	}
}

type fileIn struct {
	ID string `path:"id"`
}

type fileOut struct {
	ETag string `header:"ETag"`
}

func (*fileOut) FileStatus() int { return 200 }

func (*fileOut) OpenFile() (io.ReadCloser, int64, error) {
	return io.NopCloser(strings.NewReader("")), 0, nil
}

// Raw operations (slice 4 plan, sections 2 and 4): a multipart upload is a
// write sent with POST whose input implements MultipartInput and keeps
// the form's small parts in its Body; a file answer is a GET whose output
// implements FileAnswer. Validate refuses any other shape.
func TestValidateRaw(t *testing.T) {
	check := func(base registry.Spec, edit func(s *registry.Spec)) error {
		r := registry.New()
		s := base
		if edit != nil {
			edit(&s)
		}
		r.Declare(s)
		kind := registry.KindRead
		if s.IsWrite() {
			kind = registry.KindWrite
		}
		bind(r, s.Name, kind, s.In, s.Out)
		return r.Validate()
	}
	upload := registry.Spec{Name: "file.upload", Method: "POST", Path: "/v1/things/{key}/files", Summary: "Upload a file",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Attach, Stream: registry.Ticket("key"),
		Key: registry.KeyRequiredForAgents, Status: 201, Raw: registry.RawMultipart, In: uploadIn{}, Out: createOut{},
		Events: []string{"file.uploaded"}}
	file := registry.Spec{Name: "file.content", Method: "GET", Path: "/v1/files/{id}/content", Summary: "Read a file's bytes",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Raw: registry.RawFile, In: fileIn{}, Out: fileOut{}}
	if err := check(upload, nil); err != nil {
		t.Fatalf("a multipart upload: %v", err)
	}
	if err := check(file, nil); err != nil {
		t.Fatalf("a file answer: %v", err)
	}
	if !registry.Attach.Token() || registry.Attach.String() != "attach" {
		t.Fatalf("the attach scope: token %v, named %q", registry.Attach.Token(), registry.Attach)
	}
	for _, c := range []struct {
		name, want string
		base       registry.Spec
		edit       func(s *registry.Spec)
	}{
		{"an upload by PUT", "sent with POST", upload, func(s *registry.Spec) { s.Method = "PUT" }},
		{"an upload without ReadMultipart", "does not implement registry.MultipartInput", upload, func(s *registry.Spec) { s.In = plainUploadIn{} }},
		{"an upload as a dry run", "no batch, proposal, dry run", upload, func(s *registry.Spec) { s.ReadOnly = true }},
		{"a file by POST", "read sent with GET", file, func(s *registry.Spec) { s.Method = "POST"; s.ReadOnly = true }},
		{"a file without OpenFile", "does not implement registry.FileAnswer", file, func(s *registry.Spec) { s.Out = createOut{} }},
		{"an unknown kind", "is not RawMultipart, RawFile or RawJSONOrMultipart", file, func(s *registry.Spec) { s.Raw = 9 }},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			if err := check(c.base, c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate: %v; want %q", err, c.want)
			}
		})
	}
}
