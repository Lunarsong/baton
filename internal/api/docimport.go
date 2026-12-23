package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"

	"baton/internal/problem"
)

// doc.import's pictures (R340; appendix A3): a request sends them as the
// file parts of a multipart form after its JSON (registry.RawJSONOrMultipart),
// each named by the path the text cites it by, each at most an attachment's
// 25 MB and all of them together at most DocImportPicturesMax.
const (
	// DocImportBodyMax is the JSON an import sends, as a JSON body or as
	// its form's body part: 1 MB.
	DocImportBodyMax = 1 << 20
	// DocImportPicturesMax is the pictures one import sends, together:
	// 25 MB, as an upload's one file.
	DocImportPicturesMax = AttachmentMax
	// DocImportPicturesCount is the most pictures one import sends: 100
	// (R352).
	DocImportPicturesCount = 100
	// DocImportFormMax bounds a multipart import's body: its JSON, its
	// pictures and the form's framing.
	DocImportFormMax = DocImportBodyMax + DocImportPicturesMax + 64<<10
)

// multipartForm is a multipart import's form past its body part.
type multipartForm struct {
	mr *multipart.Reader
}

// ImportPicture is one picture part: the path the text cites it by, as the
// part's filename names it, and its bytes, unread.
type ImportPicture struct {
	Path string
	Body io.Reader
}

// MultipartMax is the most a multipart import's body holds.
func (in *DocImportIn) MultipartMax() int64 { return DocImportFormMax }

// ReadMultipart reads a multipart import (registry.MultipartInput): the
// part body first, the JSON a JSON import sends, at most 1 MB, with no
// member the JSON does not take; the file parts after it stay unread for
// NextPicture.
func (in *DocImportIn) ReadMultipart(mr *multipart.Reader) error {
	p, err := mr.NextPart()
	if errors.Is(err, io.EOF) {
		return formProblem("body", "The form has no body part.", "Send the import's JSON as the part named body, first, then each picture as a part named file.")
	}
	if err != nil {
		return formProblem("body", "The body is not a multipart form: "+err.Error()+".", "Send multipart/form-data, the part body first.")
	}
	if p.FormName() != "body" {
		return formProblem(p.FormName(), "The form's first part is "+p.FormName()+", not body.",
			"Send the import's JSON as the part named body, first, then each picture as a part named file.")
	}
	b, err := io.ReadAll(io.LimitReader(p, DocImportBodyMax+1))
	if err != nil {
		return err
	}
	if len(b) > DocImportBodyMax {
		tl := problem.New(problem.CodeTooLarge, fmt.Sprintf("The body part is over the %d-byte limit.", DocImportBodyMax),
			"Import the file without its history, or a shorter one.")
		tl.Field = "body"
		return tl
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in.Body); err != nil {
		return formProblem("body", "The body part is not doc.import's JSON: "+err.Error()+".", "Send as body the JSON a JSON import sends.")
	}
	in.form = &multipartForm{mr: mr}
	return nil
}

// Form reports whether the import came as a form some of which NextPicture
// has yet to read.
func (in *DocImportIn) Form() bool { return in.form != nil }

// NextPicture returns the form's next file part, unread, or nil past the
// last, and always nil for a JSON import. A part that is not named file,
// or names no filename, is refused with 400 validation_failed.
func (in *DocImportIn) NextPicture() (*ImportPicture, error) {
	if in.form == nil {
		return nil, nil
	}
	p, err := in.form.mr.NextPart()
	if errors.Is(err, io.EOF) {
		in.form = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if p.FormName() != "file" {
		return nil, formProblem(p.FormName(), "The form has a part named "+p.FormName()+" after body, where an import takes only pictures.",
			"Send each picture as a part named file, its filename the path the text cites.")
	}
	// The filename as sent: Part.FileName keeps only its base name.
	_, params, _ := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
	if params["filename"] == "" {
		return nil, formProblem("file", "A file part names no filename.", "Name each picture by the path the text cites, as its part's filename.")
	}
	return &ImportPicture{Path: params["filename"], Body: p}, nil
}
