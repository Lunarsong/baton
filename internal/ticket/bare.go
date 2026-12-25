package ticket

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
)

// Bare attachment ids (R223.2). An at_… id written in text, outside an
// image, a link and code, is no reference: nothing records it and nothing
// refuses it. The write that stores it warns, under the field that names
// it, with how to show it: in markdown the line that cites it, in a
// decision option's plain text the entry for the option's images (R228).
// A read lists its attachment in refs, straight from the workspace's
// attachments, so the web draws the id in markdown as the attachment's
// chip. An id the workspace has no attachment for is not listed, and
// stays text.

var (
	guardBareWarning = guard.Declare("bare_attachment_warning",
		"a write whose text names an attachment id bare carries no bare_attachment warning saying how to show it")
	guardBareRefs = guard.Declare("bare_attachment_refs",
		"a read lists no attachment its text names bare, so the web shows the id as text")
)

// BareAttachmentCode is the warning of a write whose text names an
// attachment id bare.
const BareAttachmentCode = "bare_attachment"

// BareText is one text a write stores, with the field a warning names:
// markdown, or the plain text of the decision option keyed Option. Plain
// is a text that is not Markdown, a document comment's (R393): the ask
// path reads its handles as plain text.
type BareText struct {
	Field, Text string
	Option      string
	Plain       bool
}

// BareIDs are the ids a text names bare.
func BareIDs(t BareText) []string {
	if t.Option != "" {
		return mdref.BarePlain(t.Text)
	}
	return mdref.Bare(t.Text)
}

// bareFile is a file of the workspace a text names bare. gone is one
// withdrawn or redacted, whose bytes no text can show.
type bareFile struct {
	name          string
	picture, gone bool
}

// captionMax is the most characters of a decision picture's caption.
const captionMax = 24

// BareWarning is the bare_attachment warnings of a write whose texts name
// attachment ids bare (R223.2, R228): one for each text that names one,
// under its field, naming its ids (as many as fit 120 bytes, then a
// count). In markdown each file of the workspace shows as a small chip,
// and the fix is the line that cites the first picture, or the first
// file. An option's text is plain and shows each id as text: the fix is
// the entry to add to that option's images for its first picture, or for
// a file that is no picture the line that cites it in the context. An id
// that is no file of the workspace stays text, and one whose file is
// withdrawn or redacted cannot be shown: the warning says so and offers no
// line nor entry for it, which the write would refuse. It never refuses.
func BareWarning(c *core.Cmd, texts []BareText) ([]problem.Violation, error) {
	if guardBareWarning.Off() {
		return nil, nil
	}
	named := make([][]string, len(texts))
	var all []string
	for i, t := range texts {
		named[i] = BareIDs(t)
		all = append(all, named[i]...)
	}
	if len(all) == 0 {
		return nil, nil
	}
	files, err := bareFiles(c, all)
	if err != nil {
		return nil, err
	}
	var out []problem.Violation
	for i, t := range texts {
		if len(named[i]) > 0 {
			out = append(out, problem.Violation{Code: BareAttachmentCode, Field: t.Field, Detail: bareDetail(t, named[i], files)})
		}
	}
	return out, nil
}

// bareFiles are the files of the command's workspace among ids, by id.
func bareFiles(c *core.Cmd, ids []string) (map[string]bareFile, error) {
	args := []any{c.WS}
	marks := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			args = append(args, id)
			marks = append(marks, "?")
		}
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT id, filename, media_type, redacted_seq IS NOT NULL OR withdrawn_seq IS NOT NULL FROM attachment WHERE workspace_id = ? AND id IN ("+
		strings.Join(marks, ", ")+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bareFile{}
	for rows.Next() {
		var id, name, media string
		var gone bool
		if err := rows.Scan(&id, &name, &media, &gone); err != nil {
			return nil, err
		}
		out[id] = bareFile{name: name, picture: rasterTypes[media], gone: gone}
	}
	return out, rows.Err()
}

// rasterTypes are the picture types a decision's images take.
var rasterTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// bareDetail is the warning's words for the ids text t names bare.
func bareDetail(t BareText, ids []string, files map[string]bareFile) string {
	var known, unknown, gone []string
	first, picture := "", ""
	for _, id := range ids {
		f, ok := files[id]
		switch {
		case !ok:
			unknown = append(unknown, id)
			continue
		case f.gone:
			known, gone = append(known, id), append(gone, id)
			continue
		case f.picture && picture == "":
			picture = id
		}
		if first == "" {
			first = id
		}
		known = append(known, id)
	}
	list, _ := core.KeyList(ids, 120)
	var b strings.Builder
	fmt.Fprintf(&b, "%s names %s bare", t.Field, list)
	if len(known) == 0 {
		if len(ids) == 1 {
			b.WriteString(": it is no file of this workspace and stays text.")
		} else {
			b.WriteString(": they are no files of this workspace and stay text.")
		}
		return b.String()
	}
	switch {
	case t.Option == "":
		b.WriteString(": each file of this workspace shows as a small chip")
	case len(ids) == 1:
		b.WriteString(": an option's text is plain, so the id shows as text")
	default:
		b.WriteString(": an option's text is plain, so the ids show as text")
	}
	if len(unknown) > 0 {
		ul, _ := core.KeyList(unknown, 120)
		if len(unknown) == 1 {
			fmt.Fprintf(&b, "; %s is no file of this workspace and stays text", ul)
		} else {
			fmt.Fprintf(&b, "; %s are no files of this workspace and stay text", ul)
		}
	}
	if len(gone) > 0 {
		gl, _ := core.KeyList(gone, 120)
		if len(gone) == 1 {
			fmt.Fprintf(&b, "; %s is withdrawn or redacted and cannot be shown", gl)
		} else {
			fmt.Fprintf(&b, "; %s are withdrawn or redacted and cannot be shown", gl)
		}
	}
	switch {
	case first == "":
		them := "id"
		if len(gone) > 1 {
			them = "ids"
		}
		fmt.Fprintf(&b, ". Take the %s out of the text, or name another attachment.", them)
	case t.Option != "" && picture != "":
		fmt.Fprintf(&b, ". To show the picture in option %s's card, take the id out of its text and add %s to the option's images.",
			t.Option, imageEntry(picture, files[picture].name))
	case t.Option != "":
		fmt.Fprintf(&b, ". An option's images take only pictures: to cite the file, write %s in fields.context.",
			api.AttachmentCite(files[first].name, first))
	case picture != "":
		fmt.Fprintf(&b, ". To show the picture in place, write %s", api.AttachmentCite(files[picture].name, picture))
	default:
		fmt.Fprintf(&b, ". To cite the file in place, write %s", api.AttachmentCite(files[first].name, first))
	}
	return b.String()
}

// imageEntry is an option's images entry for picture id, captioned with
// its file's name cut to a caption's length, as JSON.
func imageEntry(id, name string) string {
	caption, _ := core.CutRunes(strings.Join(strings.Fields(name), " "), captionMax)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(api.DecisionImage{Image: mdref.Scheme + id, Caption: strings.TrimSpace(caption)})
	return strings.TrimSpace(b.String())
}

// BareRefs are the compact or full refs of the attachments ids names, in
// order, that have does not list: what a read adds to its refs for the
// ids its shown text names bare. An id the workspace has no attachment
// for is left out.
func BareRefs(ctx context.Context, q store.Queryer, ws int64, ids []string, have []api.AttachmentInfo, full bool) ([]api.AttachmentInfo, error) {
	if guardBareRefs.Off() || len(ids) == 0 {
		return nil, nil
	}
	listed := map[string]bool{}
	for _, r := range have {
		listed[r.ID] = true
	}
	var want []string
	for _, id := range ids {
		if !listed[id] {
			want = append(want, id)
		}
	}
	return core.AttachmentInfos(ctx, q, ws, want, full)
}
