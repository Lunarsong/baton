package doc

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/attach"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/registry"
)

// An import's pictures (R340): the files a multipart doc.import sends
// after its JSON, each named by the path its text cites. Prepare checks
// and promotes each as attachment.upload's Prepare phase does a file; the
// command rewrites every version's links to the attachments' ids, minted
// here, before it splits them, and stores each as the new document's
// attachment. A token that sends one needs the attach scope, as an upload
// does (BAT-D120); the text alone needs write.

// picture is one picture the request sends: the path it is cited by, its
// checked bytes, and its attachment's id.
type picture struct {
	path string
	prep *attach.Prepared
	id   string
	used bool
}

// pictures is doc.import's Prepare phase: each picture sent, in order.
type pictures struct {
	list []*picture
}

// Release leaves each picture's share of its bytes' gate once the command
// ends (core.Execute).
func (ps *pictures) Release() {
	for _, p := range ps.list {
		p.prep.Release()
	}
}

// capped reads a picture under what the pictures still have of their
// limit together, and says when it passed it.
type capped struct {
	r    io.Reader
	left int64
	n    int64
	over bool
}

var errPicturesOver = errors.New("the pictures pass their limit")

func (c *capped) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	if c.n > c.left {
		c.over = true
		return n, errPicturesOver
	}
	return n, err
}

// citedPaths is every local path the import's texts cite as a picture.
func citedPaths(b *api.DocImportBody) map[string]bool {
	out := map[string]bool{}
	add := func(text string) {
		for _, img := range mdref.Images(text) {
			if p, ok := mdref.LocalPath(img.Destination); ok {
				out[p] = true
			}
		}
	}
	add(b.Text)
	for _, h := range b.History {
		add(h.Text)
	}
	return out
}

// guardImportWhole is an import's promotes waiting for its whole form.
var guardImportWhole = guard.Declare("import_whole_form",
	"an import checks and promotes each picture as it arrives, so one whose next picture stalls holds the bytes' gate of those before it, and commits after their lease")

// arrivedPicture is a picture that has arrived: the path it is cited by, and its
// file.
type arrivedPicture struct {
	path string
	file *attach.Arrived
	prep *attach.Prepared // set at once only with import_whole_form off
}

// preparePictures takes in every picture the form sends, then checks and
// promotes each: a form whose sender stalls holds none of its pictures'
// gates and no checking slot, and the write's time-out starts once the
// form is whole. A refusal releases what it had promoted and discards the
// rest.
func preparePictures(p *core.Pre, in *api.DocImportIn) (_ *pictures, err error) {
	out := &pictures{}
	form := in.Form()
	var list []arrivedPicture
	defer func() {
		if err != nil {
			out.Release()
			for _, s := range list[len(out.list):] {
				s.file.Discard(p.Ctx)
			}
		}
	}()
	if list, err = receivePictures(p, in); err != nil {
		return nil, err
	}
	if form {
		p.Received()
	}
	for _, s := range list {
		prep := s.prep
		if prep == nil {
			if prep, err = attach.PrepareFile(p, s.file); err != nil {
				return nil, namePicture(err, s.path)
			}
		}
		if !prep.IsImage() {
			prep.Release()
			bad := problem.New(problem.CodeUnsupportedMediaType, "The file "+s.path+" is not a picture: an import's file parts are the pictures its text cites.",
				"Send a picture: PNG, JPEG, GIF or WebP.")
			bad.Field = "file"
			return nil, bad
		}
		out.list = append(out.list, &picture{path: s.path, prep: prep, id: clock.NewID(attach.IDPrefix)})
	}
	return out, nil
}

// needAttach refuses a form that sends a picture from a token without the
// attach scope, as attachment.upload is refused, and says the text alone
// imports.
func needAttach(p *core.Pre) error {
	r := p.NeedScope("An import that sends pictures", registry.Attach)
	if r == nil {
		return nil
	}
	r.Fix = strings.TrimSuffix(r.Fix, ".") + ". Or import the text alone, which needs only write: baton doc import --no-pictures, or, where the CLI lacks that flag, baton call doc.import with title and text as its JSON."
	return r
}

// receivePictures reads each picture the form sends into the store's
// pending area, the first only once the caller may store one (needAttach):
// cited by some version, under the limits, and not sent twice. It returns
// those it had read beside a refusal, for its caller to discard. The texts
// are read for the paths they cite at the first picture, so an import that
// sends none reads none.
func receivePictures(p *core.Pre, in *api.DocImportIn) (list []arrivedPicture, err error) {
	var cited map[string]bool
	var total int64
	for {
		pic, err := in.NextPicture()
		if err != nil {
			return list, formError(err)
		}
		if pic == nil {
			return list, nil
		}
		if len(list) == 0 {
			if err := needAttach(p); err != nil {
				return list, err
			}
		}
		if len(list) == api.DocImportPicturesCount {
			p := problem.TooLarge(fmt.Sprintf("The form sends more than the %d pictures an import sends, at %s; nothing was stored.", api.DocImportPicturesCount, pic.Path))
			p.Fix = fmt.Sprintf("Import the file with %d pictures at most, and attach the rest to the document after.", api.DocImportPicturesCount)
			p.Field = "file"
			return list, p
		}
		if cited == nil {
			cited = citedPaths(&in.Body)
		}
		where, ok := mdref.LocalPath(pic.Path)
		if !ok || !cited[where] {
			return list, uncited(pic.Path)
		}
		c := &capped{r: pic.Body, left: api.DocImportPicturesMax - total}
		file, err := attach.ReceiveFile(p, path.Base(where), c)
		total += c.n
		if c.over {
			return list, picturesTooLarge(where, len(list) == 0)
		}
		if err != nil {
			// A form that came too slowly is refused as a whole, not for
			// the picture it was in.
			if late := problem.As(err); late != nil && late.Field == "body" {
				return list, err
			}
			return list, namePicture(formError(err), where)
		}
		for _, x := range list {
			if x.path == where && x.file.SHA256() == file.SHA256() {
				file.Discard(p.Ctx)
				return list, problem.Validation("file", "The form sends "+where+" twice with the same bytes.")
			}
		}
		s := arrivedPicture{path: where, file: file}
		if guardImportWhole.Off() {
			if s.prep, err = attach.PrepareFile(p, file); err != nil {
				return list, namePicture(err, where)
			}
		}
		list = append(list, s)
	}
}

// formError is a picture's read error as the API's problem: a body past
// the request's limit is 413 too_large, as a multipart upload's is.
func formError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return problem.TooLarge(fmt.Sprintf("The body is over the %d-byte limit.", api.DocImportFormMax))
	}
	return err
}

func uncited(name string) error {
	p := problem.New(problem.CodeDocInvalid, "The form sends "+name+", which no version's text cites as a picture.",
		"Send only the pictures the text cites, each named by the path it cites.")
	p.Field = "file"
	return p
}

func picturesTooLarge(where string, first bool) error {
	detail := fmt.Sprintf("The picture %s is over the %d MB limit; nothing was stored.", where, api.AttachmentMax>>20)
	if !first {
		detail = fmt.Sprintf("The pictures pass the %d MB an import's pictures hold together, at %s; nothing was stored.", api.DocImportPicturesMax>>20, where)
	}
	p := problem.TooLarge(detail)
	p.Fix = "Import the file with smaller pictures, or attach the rest to the document after."
	p.Field = "file"
	return p.With("limit", "size")
}

// namePicture names the picture in a refusal of its file. The detail opens
// with a word, so a page that capitalises a detail's first letter keeps the
// path's case.
func namePicture(err error, where string) error {
	if p := problem.As(err); p != nil {
		p.Detail = "The file " + where + " is refused. " + p.Detail
		return p
	}
	return err
}

// rewritePictures rewrites a copy of the import's texts: each local link
// to a picture the request sends becomes attachment:<its id>. With history,
// a version citing a path sent more than once takes the content its
// commit's pictures name, and one whose commit names none ("": it does not
// hold the picture yet) keeps its link, with picture_missing. A link to a picture the request lacks stays as
// written, with one picture_missing warning for each such path; a picture
// no version takes, and a path sent more than once that a version cites
// without naming which, are refused.
func rewritePictures(v *core.Violations, b *api.DocImportBody, ps *pictures) (*api.DocImportBody, []problem.Violation) {
	if ps == nil || len(ps.list) == 0 {
		if len(citedPaths(b)) == 0 {
			return b, nil
		}
	}
	out := *b
	var warnings []problem.Violation
	warned := map[string]bool{}
	resolve := func(field string, named map[string]string) func(string) (string, bool) {
		return func(where string) (string, bool) {
			var sent []*picture
			if ps != nil {
				for _, p := range ps.list {
					if p.path == where {
						sent = append(sent, p)
					}
				}
			}
			var pick *picture
			sha, none := named[where]
			none = none && sha == ""
			switch {
			case none:
				// The commit names none of the path's pictures (R352): it
				// cites one it does not hold, which a later commit brings.
				if len(sent) > 0 && !warned[where] {
					warned[where] = true
					warnings = append(warnings, problem.Violation{Code: "picture_missing", Field: field,
						Detail: "The text at " + field + " cites " + where + ", which its commit does not hold; its link stays as written."})
				}
			case sha != "":
				for _, p := range sent {
					if p.prep.SHA256() == strings.ToLower(sha) {
						pick = p
					}
				}
			case len(sent) == 1:
				pick = sent[0]
			case len(sent) > 1:
				bad := problem.New(problem.CodeDocInvalid, fmt.Sprintf("The form sends %s %d times, and %s names none of them.", where, len(sent), field),
					"Name the SHA-256 of the picture each commit holds in its pictures.")
				bad.Field = strings.TrimSuffix(field, ".text") + ".pictures"
				v.Add(bad)
				return "", false
			}
			if pick == nil {
				if !warned[where] {
					warned[where] = true
					warnings = append(warnings, problem.Violation{Code: "picture_missing", Field: field,
						Detail: "The picture " + where + " is cited, but the import does not send it; its link stays as written."})
				}
				return "", false
			}
			pick.used = true
			return pick.id, true
		}
	}
	if len(b.History) > 0 {
		out.History = append([]api.DocImportCommit(nil), b.History...)
		for i := range out.History {
			field := fmt.Sprintf("history[%d].text", i)
			out.History[i].Text = rewriteLinks(out.History[i].Text, resolve(field, out.History[i].Pictures))
		}
		if last := len(b.History) - 1; b.Text == b.History[last].Text {
			out.Text = out.History[last].Text
		} else {
			out.Text = rewriteLinks(b.Text, resolve("text", b.History[last].Pictures))
		}
	} else {
		out.Text = rewriteLinks(b.Text, resolve("text", nil))
	}
	if ps != nil {
		for _, p := range ps.list {
			if !p.used {
				v.Add(uncited(p.path + " (" + p.prep.SHA256()[:12] + ")").(*problem.Problem))
			}
		}
	}
	return &out, warnings
}

// rewriteLinks rewrites each local picture link resolve names an
// attachment for, by the parser's offsets: a link in code is no link, and
// a definition several images share is rewritten once.
func rewriteLinks(text string, resolve func(string) (string, bool)) string {
	type span struct {
		start, end int
		id         string
	}
	var spans []span
	done := map[int]bool{}
	for _, img := range mdref.Images(text) {
		where, ok := mdref.LocalPath(img.Destination)
		if !ok || img.Start < 0 || done[img.Start] {
			continue
		}
		id, ok := resolve(where)
		if !ok {
			continue
		}
		done[img.Start] = true
		spans = append(spans, span{img.Start, img.End, id})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	for _, s := range spans {
		text = text[:s.start] + mdref.Scheme + s.id + text[s.end:]
	}
	return text
}

// insertPictures stores each picture as the new document's attachment,
// under the id its links were rewritten to.
func insertPictures(c *core.Cmd, d *docRow, ps *pictures) error {
	if ps == nil {
		return nil
	}
	for _, p := range ps.list {
		if _, err := p.prep.InsertOn(c, d.Key, p.id); err != nil {
			return err
		}
	}
	return nil
}
