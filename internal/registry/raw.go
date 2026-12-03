package registry

import (
	"io"
	"mime/multipart"
	"net/http"
	"reflect"
)

// Raw operations (Spec.Raw; slice 4 plan, sections 2 and 4): an upload
// whose body is multipart/form-data, streamed, and a read whose answer is
// a file's bytes. Each is still a registry operation, so its route, its
// credentials, its scope and its refusals are declared like any other, the
// CLI and the client list it, and the HTTP layer's checks run on it.

// MultipartInput is implemented by a RawMultipart operation's input (a
// pointer to it). The HTTP layer sets the input's path parameters, then
// calls ReadMultipart with the request's form. It reads the small parts
// (the idempotency key among them) into the input's Body, so the request
// hash, the key rule and the lint read them as they read a JSON body, and
// keeps the file's part unread, for the write's Prepare phase to stream
// outside the lock. It refuses a form that is not as the operation
// declares, with a problem (400 validation_failed, 413 too_large).
type MultipartInput interface {
	ReadMultipart(mr *multipart.Reader) error
}

// FileAnswer is implemented by a RawFile operation's output (a pointer to
// it). The HTTP layer sets the headers the output's header-tagged fields
// hold, writes FileStatus, and streams OpenFile's bytes.
type FileAnswer interface {
	// FileStatus is the answer's status: 200, or 304 when the request's
	// If-None-Match names the file's ETag, with no body.
	FileStatus() int
	// OpenFile returns the file's bytes and their length; the HTTP layer
	// closes it. It is not called for a 304.
	OpenFile() (io.ReadCloser, int64, error)
}

var (
	multipartInputType = reflect.TypeFor[MultipartInput]()
	fileAnswerType     = reflect.TypeFor[FileAnswer]()
)

func implementsPtr(t, iface reflect.Type) bool {
	if t.Kind() != reflect.Pointer {
		t = reflect.PointerTo(t)
	}
	return t.Implements(iface)
}

// validateRaw checks a raw operation's spec (Spec.Raw): a RawMultipart
// operation is a write sent with POST whose input implements
// MultipartInput and has a Body for the form's small parts; a RawFile one
// is a GET whose output implements FileAnswer. Neither is a batch, a
// proposal, a dry run, bookkeeping or a system operation.
func validateRaw(s *Spec, shape *Shape, in, out reflect.Type, bad func(string, ...any)) {
	if s.IsBatch() || s.Proposable || s.ReadOnly || s.Bookkeeping || s.SystemOnly {
		bad("a raw operation is no batch, proposal, dry run, bookkeeping or system operation")
	}
	switch s.Raw {
	case RawMultipart:
		if s.Method != http.MethodPost || !s.IsWrite() {
			bad("a multipart operation is a write sent with POST")
		}
		if !implementsPtr(in, multipartInputType) {
			bad("its input %s does not implement registry.MultipartInput", in)
		}
		if shape.Body == nil {
			bad("a multipart operation's input keeps the form's small parts in its Body")
		}
	case RawJSONOrMultipart:
		if s.Method != http.MethodPost || !s.IsWrite() {
			bad("a JSON or multipart operation is a write sent with POST")
		}
		if !implementsPtr(in, multipartInputType) {
			bad("its input %s does not implement registry.MultipartInput", in)
		}
		if shape.Body == nil {
			bad("a JSON or multipart operation's input has a Body for its JSON")
		}
	case RawFile:
		if s.Method != http.MethodGet {
			bad("a file answer is a read sent with GET")
		}
		if !implementsPtr(out, fileAnswerType) {
			bad("its output %s does not implement registry.FileAnswer", out)
		}
	default:
		bad("raw kind %d is not RawMultipart, RawFile or RawJSONOrMultipart", s.Raw)
	}
}
