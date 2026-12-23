package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
)

// Raw operations (registry.Spec.Raw; slice 4 plan, sections 2 and 4): an
// upload whose body is multipart/form-data, streamed, and a read whose
// answer is a file's bytes. Both are served inside every layer (the host
// and same-origin checks, the credential, the security headers) and run
// through core.Execute as any operation does; only the body or the answer
// travels outside Huma's JSON.
//
// A multipart operation is mounted on the mux directly, since Huma would
// read its body as JSON, and described by hand from the same parts as any
// other: its path parameters are set and checked here, its form's small
// parts are read by the input's ReadMultipart and checked against the
// Body's schema, and its file part stays unread for the write's Prepare
// phase to stream outside the lock. A file answer is a GET that Huma
// decodes as usual; its reply streams the bytes the output opens.

// The limits of a multipart body.
const (
	// UploadMaxBody bounds a multipart body: the largest file (C1's 25 MB),
	// the form's other parts, and the form's own framing.
	UploadMaxBody = api.AttachmentMax + api.AttachmentFormMax + 64<<10
)

// UploadTimeout bounds how long a multipart body may take to arrive, from
// the moment its headers were read: a 25 MB file over a slow link, within
// the 125 s a proxy in front of Baton waits for an answer.
var UploadTimeout = 120 * time.Second

// lateBody is a multipart body under UploadTimeout: once the deadline has
// passed, every read answers with the refusal of a body that came too
// slowly, whichever stage was reading it, and the connection closes, since
// what is left of the body may yet come.
type lateBody struct {
	io.ReadCloser
	w    http.ResponseWriter
	late *problem.Problem
}

func (b *lateBody) Read(p []byte) (int, error) {
	if b.late != nil {
		return 0, b.late
	}
	n, err := b.ReadCloser.Read(p)
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		b.late = problem.Validation("body", fmt.Sprintf("The body did not arrive within %s; nothing was stored.", timeText(UploadTimeout)))
		b.late.Fix = "Send a smaller file, or send it again over a faster link."
		b.w.Header().Set("Connection", "close")
		return n, b.late
	}
	return n, err
}

// timeText is a limit as people read it: 2 minutes, 90s.
func timeText(d time.Duration) string {
	if d > time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%d minutes", d/time.Minute)
	}
	return d.String()
}

// registerMultipart describes a multipart operation in the OpenAPI
// document and, when h serves it, mounts it on mux.
func (typed[I, O]) registerMultipart(mux humago.Mux, hapi huma.API, op huma.Operation, spec *registry.Spec, h handler) error {
	in := reflect.TypeFor[I]()
	shape, err := registry.InputShape(in)
	if err != nil {
		return fmt.Errorf("%s: %w", spec.Name, err)
	}
	hreg := hapi.OpenAPI().Components.Schemas
	var paths []rawParam
	for _, p := range shape.Params {
		if p.In != "path" {
			return fmt.Errorf("%s: a multipart operation takes path parameters only, not the %s parameter %s", spec.Name, p.In, p.Name)
		}
		f := in.FieldByIndex(p.Index)
		pat := f.Tag.Get("pattern")
		rp := rawParam{name: p.Name, index: p.Index}
		if pat != "" {
			rp.pattern = regexp.MustCompile(pat)
		}
		paths = append(paths, rp)
		param := &huma.Param{Name: p.Name, In: "path", Required: true, Description: f.Tag.Get("doc"),
			Schema: &huma.Schema{Type: huma.TypeString, Pattern: pat}}
		if ex := f.Tag.Get("example"); ex != "" {
			param.Example = ex
		}
		op.Parameters = append(op.Parameters, param)
	}
	bodyField, ok := in.FieldByName("Body")
	if !ok {
		return fmt.Errorf("%s: a multipart operation's input has no Body for its form's small parts", spec.Name)
	}
	form := hreg.Schema(bodyField.Type, false, spec.Name+"Form")
	op.RequestBody = &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
		"multipart/form-data": {Schema: formSchema(bodyField.Type, form), Encoding: map[string]*huma.Encoding{
			"meta": {ContentType: "application/json"}, "file": {ContentType: "application/octet-stream"}}}}}
	hapi.OpenAPI().AddOperation(&op)
	if h == nil {
		return nil
	}
	mux.HandleFunc(spec.Method+" "+spec.Path, func(w http.ResponseWriter, r *http.Request) {
		hc := humago.NewContext(&op, r, w)
		in := new(I)
		release, p := readMultipart(w, r, spec, in, paths, hreg, form, UploadMaxBody)
		defer release()
		if p != nil {
			writeProblem(hc, p)
			return
		}
		h(r.Context(), hc, spec, in)
	})
	return nil
}

// formRoute is a JSON or multipart operation's multipart route
// (registry.RawJSONOrMultipart): its path parameters as Huma reads them,
// checked against their patterns, then the form through the input's
// ReadMultipart, its JSON checked against the Body's schema as Huma checks
// a JSON body. Its files stay unread for the write's Prepare phase. Huma
// serves the operation's JSON body on the same route (formMux).
func (typed[I, O]) formRoute(hapi huma.API, op huma.Operation, spec *registry.Spec, h handler) (http.HandlerFunc, error) {
	in := reflect.TypeFor[I]()
	shape, err := registry.InputShape(in)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", spec.Name, err)
	}
	var paths []rawParam
	for _, p := range shape.Params {
		if p.In != "path" {
			return nil, fmt.Errorf("%s: a JSON or multipart operation takes path parameters only, not the %s parameter %s", spec.Name, p.In, p.Name)
		}
		rp := rawParam{name: p.Name, index: p.Index}
		if pat := in.FieldByIndex(p.Index).Tag.Get("pattern"); pat != "" {
			rp.pattern = regexp.MustCompile(pat)
		}
		paths = append(paths, rp)
	}
	bodyField, ok := in.FieldByName("Body")
	if !ok {
		return nil, fmt.Errorf("%s: a JSON or multipart operation's input has no Body", spec.Name)
	}
	hreg := hapi.OpenAPI().Components.Schemas
	schema := hreg.Schema(bodyField.Type, false, spec.Name+"Body")
	return func(w http.ResponseWriter, r *http.Request) {
		hc := humago.NewContext(&op, r, w)
		in := new(I)
		limit := int64(UploadMaxBody)
		if m, ok := any(in).(interface{ MultipartMax() int64 }); ok {
			limit = m.MultipartMax()
		}
		release, p := readMultipart(w, r, spec, in, paths, hreg, schema, limit)
		defer release()
		if p != nil {
			writeProblem(hc, p)
			return
		}
		h(r.Context(), hc, spec, in)
	}, nil
}

// describeForm adds a JSON or multipart operation's form to its request
// body in the OpenAPI document, beside the JSON Huma describes: the part
// body, the same JSON, then a file part for each file, its filename the
// name the JSON gives it.
func describeForm(hapi huma.API, op huma.Operation) {
	item := hapi.OpenAPI().Paths[op.Path]
	if item == nil || item.Post == nil || item.Post.RequestBody == nil {
		return
	}
	rb := item.Post.RequestBody
	json := rb.Content["application/json"]
	if json == nil {
		return
	}
	rb.Content["multipart/form-data"] = &huma.MediaType{
		Schema: &huma.Schema{Type: huma.TypeObject, Required: []string{"body"}, Properties: map[string]*huma.Schema{
			"body": json.Schema,
			"file": {Type: huma.TypeArray, Description: "Each file, after body; its filename is the name the body's text gives it",
				Items: &huma.Schema{Type: huma.TypeString, Format: "binary"}},
		}},
		Encoding: map[string]*huma.Encoding{"body": {ContentType: "application/json"}, "file": {ContentType: "application/octet-stream"}},
	}
}

// formMux is the mux Huma mounts its routes on: a JSON or multipart
// operation's route sends a multipart/form-data body to its form route
// and any other to Huma's.
type formMux struct {
	humago.Mux
	forms map[string]http.HandlerFunc
}

func (m *formMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	form := m.forms[pattern]
	if form == nil {
		m.Mux.HandleFunc(pattern, h)
		return
	}
	m.Mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if isForm(r) {
			form(w, r)
			return
		}
		h(w, r)
	})
}

// isForm reports whether a request's body is multipart/form-data.
func isForm(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "multipart/form-data"
}

// rawParam is one path parameter of a multipart operation.
type rawParam struct {
	name    string
	index   []int
	pattern *regexp.Regexp
}

// formSchema is a multipart form's schema: the Body's members but those it
// fills from the file part (tagged form:"file"), then the file.
func formSchema(body reflect.Type, s *huma.Schema) *huma.Schema {
	out := &huma.Schema{Type: huma.TypeObject, Properties: map[string]*huma.Schema{}, Description: s.Description}
	fromFile := map[string]bool{}
	for _, f := range reflect.VisibleFields(body) {
		if f.Tag.Get("form") == "file" {
			name, _, _ := cutComma(f.Tag.Get("json"))
			fromFile[name] = true
		}
	}
	for name, p := range s.Properties {
		if !fromFile[name] {
			out.Properties[name] = p
		}
	}
	out.Properties["file"] = &huma.Schema{Type: huma.TypeString, Format: "binary",
		Description: "The file, last; its filename is the part's, its base name only"}
	out.Required = []string{"file"}
	return out
}

func cutComma(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// readMultipart reads a multipart request into in: the path parameters,
// each checked against its pattern, then the form's small parts through
// the input's ReadMultipart, checked against the Body's schema. The body
// is held to UploadMaxBody and must arrive within UploadTimeout; release
// lifts that deadline once the request is served.
func readMultipart(w http.ResponseWriter, r *http.Request, spec *registry.Spec, in any, paths []rawParam, hreg huma.Registry,
	form *huma.Schema, limit int64) (release func(), _ *problem.Problem) {
	release = func() {}
	mi, ok := in.(registry.MultipartInput)
	if !ok {
		return release, problem.Internal(spec.Name + " takes a multipart body, but its input reads none.")
	}
	v := reflect.ValueOf(in).Elem()
	for _, p := range paths {
		s := r.PathValue(p.name)
		if p.pattern != nil && !p.pattern.MatchString(s) {
			return release, problem.Validation(p.name, fmt.Sprintf("The request does not match the operation's schema: %s: %s.", p.name, patternWords(p.name, p.pattern.String())))
		}
		v.FieldByIndex(p.index).SetString(s)
	}
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		p := problem.UnsupportedMediaType(spec.Name + " takes a body of multipart/form-data with a boundary.")
		p.Fix = "Send the form as multipart/form-data, the file part last."
		return release, p
	}
	if !guardBodyTimeout.Off() {
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(UploadTimeout))
		release = func() { _ = rc.SetReadDeadline(time.Time{}) }
	}
	body := &lateBody{ReadCloser: http.MaxBytesReader(w, r.Body, limit), w: w}
	r.Body = body
	if err := mi.ReadMultipart(multipart.NewReader(r.Body, params["boundary"])); err != nil {
		if body.late != nil {
			return release, body.late
		}
		if p := problem.As(err); p != nil {
			return release, p
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return release, problem.TooLarge(fmt.Sprintf("The body is over the %d-byte limit.", limit))
		}
		p := problem.Validation("body", "The form could not be read: "+err.Error()+".")
		p.Fix = "Send multipart/form-data, the file part last, and resend."
		return release, p
	}
	// The small parts against the Body's schema, as Huma checks a JSON
	// body; the strings' UTF-8 and NUL are core's to check, on the values
	// as sent.
	raw, err := json.Marshal(v.FieldByName("Body").Interface())
	if err != nil {
		return release, problem.Internal(spec.Name + "'s form could not be read back.")
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return release, problem.Internal(spec.Name + "'s form could not be read back.")
	}
	pb := huma.NewPathBuffer(make([]byte, 0, 128), 0)
	pb.Push("body")
	res := &huma.ValidateResult{}
	huma.Validate(hreg, form, pb, huma.ModeWriteToServer, generic, res)
	if len(res.Errors) > 0 {
		return release, schemaProblem(spec.Name, declaredFields(spec.In), "validation failed", res.Errors)
	}
	return release, nil
}

// fileContent is a file answer's success content: its bytes, whose type
// Content-Type names.
func fileContent() map[string]*huma.MediaType {
	return map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: huma.TypeString, Format: "binary",
		Description: "The file's bytes; Content-Type names their type: a raster image's, text/plain or application/octet-stream"}}}
}

// writeFile writes a file answer (registry.FileAnswer): the headers its
// output's header-tagged fields hold (application/octet-stream when it
// names no type), then its status, and for a 200 its bytes, streamed. A
// 304 has no body.
func writeFile(hc huma.Context, rep *core.Reply) {
	fa, ok := rep.Value.(registry.FileAnswer)
	if !ok {
		writeProblem(hc, problem.Internal("A file answer had no file to send."))
		return
	}
	status := fa.FileStatus()
	if status == http.StatusNotModified {
		setHeaders(hc, rep.Value)
		hc.SetStatus(status)
		return
	}
	rc, n, err := fa.OpenFile()
	if err != nil {
		if p := problem.As(err); p != nil {
			writeProblem(hc, p)
			return
		}
		writeProblem(hc, problem.StorageUnavailable("The file store did not give the file's bytes."))
		return
	}
	defer rc.Close()
	hc.SetHeader("Content-Type", "application/octet-stream")
	setHeaders(hc, rep.Value)
	hc.SetHeader("Content-Length", strconv.FormatInt(n, 10))
	hc.SetStatus(status)
	_, _ = io.Copy(hc.BodyWriter(), rc)
}
