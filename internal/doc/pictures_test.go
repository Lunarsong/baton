package doc_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// pic is one picture part: the path the text cites and its bytes.
type pic struct {
	path string
	data []byte
}

// pngOf is a small PNG of one colour.
func pngOf(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func shaOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// importForm is doc.import's multipart form: body, then each picture.
func importForm(t *testing.T, b body, pics ...pic) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="body"`)
	h.Set("Content-Type", "application/json")
	w, _ := mw.CreatePart(h)
	if err := json.NewEncoder(w).Encode(b); err != nil {
		t.Fatal(err)
	}
	for _, p := range pics {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, p.path))
		w, _ := mw.CreatePart(h)
		_, _ = w.Write(p.data)
	}
	_ = mw.Close()
	return buf.Bytes(), mw.FormDataContentType()
}

func importWith(t *testing.T, c *apitest.Client, b body, pics ...pic) *apitest.Response {
	t.Helper()
	form, ct := importForm(t, b, pics...)
	return c.Form("doc.import", "/v1/workspaces/PA/docs/import", form, ct)
}

// attached is each attachment of a document: its id, its bytes' hash and
// its thumbnail's state.
func attached(t *testing.T, w *apitest.World, doc string) map[string][2]string {
	t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT a.id, a.blob_sha256, b.thumb_state FROM attachment a
		JOIN ticket k ON k.id = a.ticket_id JOIN blob b ON b.workspace_id = a.workspace_id AND b.sha256 = a.blob_sha256
		WHERE k.number = ?`, strings.TrimPrefix(doc, "PA-"))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][2]string{}
	for rows.Next() {
		var id, sha, state string
		if err := rows.Scan(&id, &sha, &state); err != nil {
			t.Fatal(err)
		}
		out[id] = [2]string{sha, state}
	}
	return out
}

// TestImportPictures (R340): an import with two pictures gives version 1
// whole: both links name the document's attachments, which get their
// thumbnails, and no local path is left.
func TestImportPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		flow, form := pngOf(t, color.RGBA{200, 40, 40, 255}), pngOf(t, color.RGBA{40, 40, 200, 255})
		text := "# Checkout\nThe flow:\n\n![flow](images/flow.png)\n\n## Form\n![form](./images/form.png)\n\n`![code](images/flow.png)`\n"
		var ack api.DocAck
		importWith(t, w.Lead(), body{"idempotency_key": "pics:1", "title": "Checkout", "text": text},
			pic{"images/flow.png", flow}, pic{"images/form.png", form}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		got := versions(t, w, ack.Doc)
		if len(got) != 1 || len(ack.Warnings) != 0 {
			t.Fatalf("%d versions, warnings %v", len(got), ack.Warnings)
		}
		files := attached(t, w, ack.Doc)
		if len(files) != 2 {
			t.Fatalf("the document has %d attachments, want 2", len(files))
		}
		for id, f := range files {
			if !strings.Contains(got[0].Text, "](attachment:"+id+")") {
				t.Errorf("version 1 does not cite %s: %q", id, got[0].Text)
			}
			if f[0] != shaOf(flow) && f[0] != shaOf(form) {
				t.Errorf("attachment %s holds %s, neither picture", id, f[0])
			}
		}
		if rest := strings.Replace(got[0].Text, "`![code](images/flow.png)`", "", 1); strings.Contains(rest, "](images/") || strings.Contains(rest, "](./images/") {
			t.Errorf("version 1 keeps a local link: %q", got[0].Text)
		}
		if !strings.Contains(got[0].Text, "`![code](images/flow.png)`") {
			t.Errorf("a link in code was rewritten: %q", got[0].Text)
		}
		w.RunJob(t, attach.JobBlobs)
		for id, f := range attached(t, w, ack.Doc) {
			if f[1] != api.AttachmentReady {
				t.Errorf("attachment %s's thumbnail is %s, want ready", id, f[1])
			}
			w.Lead().Call("attachment.thumbnail", apitest.P{"key": ack.Doc, "id": id}, nil).WantStatus(t, http.StatusOK)
		}
		w.Check(t)
	})
}

// TestImportPicturesHistory (R340): with history, a picture that changed
// between commits is sent once per content, and each version's link names
// the content its commit held.
func TestImportPicturesHistory(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a, b := pngOf(t, color.RGBA{10, 160, 10, 255}), pngOf(t, color.RGBA{160, 10, 160, 255})
		t1 := "# Flow\n![flow](images/flow.png)\n"
		t2 := t1 + "\n## Notes\nMore.\n"
		hist := []map[string]any{
			{"commit": "000b001", "at": 1760000000000, "handle": "dev-1", "message": "one", "text": t1, "pictures": map[string]string{"images/flow.png": shaOf(a)}},
			{"commit": "000b002", "at": 1760086400000, "handle": "dev-1", "message": "two", "text": t2, "pictures": map[string]string{"images/flow.png": shaOf(a)}},
			{"commit": "000b003", "at": 1760172800000, "handle": "dev-2", "message": "three", "text": t2, "pictures": map[string]string{"images/flow.png": shaOf(b)}},
		}
		var ack api.DocAck
		importWith(t, w.Lead(), body{"idempotency_key": "pics:h", "title": "Flow", "text": t2, "history": hist},
			pic{"images/flow.png", a}, pic{"images/flow.png", b}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		files := attached(t, w, ack.Doc)
		bySHA := map[string]string{}
		for id, f := range files {
			bySHA[f[0]] = id
		}
		if len(files) != 2 || bySHA[shaOf(a)] == "" || bySHA[shaOf(b)] == "" {
			t.Fatalf("attachments %v, want one of each content", files)
		}
		got := versions(t, w, ack.Doc)
		want := []string{shaOf(a), shaOf(a), shaOf(b)}
		if len(got) != 3 {
			t.Fatalf("%d versions, want 3", len(got))
		}
		for i, v := range got {
			if !strings.Contains(v.Text, "(attachment:"+bySHA[want[i]]+")") {
				t.Errorf("version %d cites %q, want the attachment of %s", i+1, v.Text, want[i][:12])
			}
		}
		w.Check(t)
	})
}

// TestImportPictureRefusals (R340): a cited picture the request lacks keeps
// its link with a warning naming it; a picture no text cites is refused,
// as is one past the limit, naming it; nothing is stored then.
func TestImportPictureRefusals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		a := pngOf(t, color.RGBA{90, 90, 10, 255})
		text := "# Plan\n![a](images/a.png)\n![gone](images/gone.png)\n"
		var ack api.DocAck
		importWith(t, lead, body{"idempotency_key": "miss:1", "title": "Plan", "text": text}, pic{"images/a.png", a}).
			WantStatus(t, http.StatusCreated).JSON(t, &ack)
		// The detail opens with a word, so the web's capital keeps the path's case.
		if len(ack.Warnings) != 1 || ack.Warnings[0].Code != "picture_missing" || !strings.HasPrefix(ack.Warnings[0].Detail, "The picture images/gone.png is cited") {
			t.Errorf("warnings %+v, want one picture_missing naming images/gone.png", ack.Warnings)
		}
		if v := versions(t, w, ack.Doc); len(v) != 1 || !strings.Contains(v[0].Text, "](images/gone.png)") || strings.Contains(v[0].Text, "](images/a.png)") {
			t.Errorf("version 1 %q: want images/gone.png kept and images/a.png rewritten", v[0].Text)
		}

		docs := func() int {
			var n int
			_ = w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM document").Scan(&n)
			return n
		}
		before := docs()
		importWith(t, lead, body{"idempotency_key": "uncited:1", "title": "Plan", "text": text}, pic{"images/a.png", a}, pic{"images/extra.png", a}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
		if p := importWith(t, lead, body{"idempotency_key": "uncited:2", "title": "Plan", "text": text}, pic{"images/extra.png", a}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid); !strings.Contains(p.Detail, "images/extra.png") {
			t.Errorf("the uncited picture's refusal %q does not name it", p.Detail)
		}
		big := append(append([]byte(nil), a...), make([]byte, api.DocImportPicturesMax)...)
		if p := importWith(t, lead, body{"idempotency_key": "big:1", "title": "Plan", "text": text}, pic{"images/a.png", big}).
			WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge); !strings.Contains(p.Detail, "images/a.png") || !strings.Contains(p.Detail, "25 MB") {
			t.Errorf("the large picture's refusal %q names neither it nor its limit", p.Detail)
		}
		// Two pictures, each under 25 MB, over it together.
		noisy := image.NewRGBA(image.Rect(0, 0, 256, 256))
		rand.New(rand.NewSource(1)).Read(noisy.Pix)
		var first bytes.Buffer
		if err := png.Encode(&first, noisy); err != nil {
			t.Fatal(err)
		}
		second := append(append([]byte(nil), a...), make([]byte, api.DocImportPicturesMax-first.Len()/2)...)
		if p := importWith(t, lead, body{"idempotency_key": "big:2", "title": "Plan", "text": "# Plan\n![n](images/n.png)\n![b](images/b.png)\n"},
			pic{"images/n.png", first.Bytes()}, pic{"images/b.png", second}).
			WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge); !strings.Contains(p.Detail, "images/b.png") || !strings.Contains(p.Detail, "25 MB an import's pictures hold together") {
			t.Errorf("the pictures' refusal %q names neither the second nor the limit together", p.Detail)
		}
		// A picture is one by its bytes, as attachment.upload reads them,
		// not by its name: a text or an SVG named .png is refused.
		for i, notPicture := range []string{"a plain text, named as a picture\n", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`} {
			if p := importWith(t, lead, body{"idempotency_key": fmt.Sprintf("kind:%d", i), "title": "Plan", "text": text}, pic{"images/a.png", []byte(notPicture)}).
				WantProblem(t, http.StatusUnsupportedMediaType, problem.CodeUnsupportedMediaType); !strings.HasPrefix(p.Detail, "The file images/a.png ") {
				t.Errorf("the refusal %q does not open with the file's path in its own case", p.Detail)
			} else if i == 0 && p.Fix != "Send a picture: PNG, JPEG, GIF or WebP." {
				t.Errorf("the refusal's fix %q, want one that fits a non-picture", p.Fix)
			}
		}
		if n := docs(); n != before {
			t.Errorf("%d documents after the refusals, want %d", n, before)
		}
		w.Check(t)
	})
}

// TestImportPictureAboveFolder (R352): a picture cited above the text's
// folder, as a text in docs/ cites ../images/, is one the import sends; the
// CLI bounds it by the repository.
func TestImportPictureAboveFolder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a := pngOf(t, color.RGBA{30, 60, 200, 255})
		var ack api.DocAck
		importWith(t, w.Lead(), body{"idempotency_key": "above:1", "title": "Plan", "text": "# Plan\n![a](../images/a.png)\n"},
			pic{"../images/a.png", a}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		files := attached(t, w, ack.Doc)
		var id string
		for k := range files {
			id = k
		}
		if v := versions(t, w, ack.Doc); len(files) != 1 || len(v) != 1 || !strings.Contains(v[0].Text, "(attachment:"+id+")") {
			t.Errorf("attachments %v, versions %+v; want ../images/a.png stored and its link rewritten", files, v)
		}
		var name string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT filename FROM attachment WHERE id = ?", id).Scan(&name); err != nil || name != "a.png" {
			t.Errorf("stored as %q (%v); want a.png, the path's base name", name, err)
		}
		w.Check(t)
	})
}

// TestImportPicturesAtMost100 (R352): an import sends 100 pictures at most;
// the 101st is refused 413 naming the limit, and nothing is stored.
func TestImportPicturesAtMost100(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a := pngOf(t, color.RGBA{200, 60, 30, 255})
		text := "# Many\n"
		var pics []pic
		for i := 0; i < 101; i++ {
			name := fmt.Sprintf("images/p%03d.png", i)
			text += "\n![p](" + name + ")\n"
			pics = append(pics, pic{name, a})
		}
		// The 101st is refused for its count before it is prepared: its
		// bytes, not a picture's, are never checked.
		pics[100].data = []byte("not a picture")
		count := func(table string) int {
			var n int
			_ = w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+table).Scan(&n)
			return n
		}
		docs, files := count("document"), count("attachment")
		if p := importWith(t, w.Lead(), body{"idempotency_key": "many:1", "title": "Many", "text": text}, pics...).
			WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge); !strings.Contains(p.Detail, "100 pictures") {
			t.Errorf("the refusal %q does not name the 100", p.Detail)
		}
		if count("document") != docs || count("attachment") != files {
			t.Errorf("a document or an attachment was stored")
		}
		importWith(t, w.Lead(), body{"idempotency_key": "many:2", "title": "Many", "text": text}, pics[:100]...).
			WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestImportPictureNamedNone (R352): with history, a commit that cites a
// picture it does not hold names none of the path's pictures (""), so the
// import goes ahead: its link stays as written, with picture_missing. A
// commit that names nothing for a path sent twice is still refused.
func TestImportPictureNamedNone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a, b := pngOf(t, color.RGBA{10, 160, 10, 255}), pngOf(t, color.RGBA{160, 10, 160, 255})
		t1 := "# Flow\n![flow](images/flow.png)\n"
		t2 := t1 + "\n## Notes\nMore.\n"
		hist := func(first map[string]string) []map[string]any {
			one := map[string]any{"commit": "000b001", "at": 1760000000000, "handle": "dev-1", "message": "one", "text": t1}
			if first != nil {
				one["pictures"] = first
			}
			return []map[string]any{
				one,
				{"commit": "000b002", "at": 1760086400000, "handle": "dev-1", "message": "two", "text": t2, "pictures": map[string]string{"images/flow.png": shaOf(a)}},
				{"commit": "000b003", "at": 1760172800000, "handle": "dev-2", "message": "three", "text": t2, "pictures": map[string]string{"images/flow.png": shaOf(b)}},
			}
		}
		importWith(t, w.Lead(), body{"idempotency_key": "none:0", "title": "Flow", "text": t2, "history": hist(nil)},
			pic{"images/flow.png", a}, pic{"images/flow.png", b}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
		var ack api.DocAck
		importWith(t, w.Lead(), body{"idempotency_key": "none:1", "title": "Flow", "text": t2, "history": hist(map[string]string{"images/flow.png": ""})},
			pic{"images/flow.png", a}, pic{"images/flow.png", b}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		if len(ack.Warnings) != 1 || ack.Warnings[0].Code != "picture_missing" || !strings.HasPrefix(ack.Warnings[0].Detail, "The text at history[0].text cites images/flow.png,") {
			t.Errorf("warnings %+v, want one picture_missing naming images/flow.png", ack.Warnings)
		}
		bySHA := map[string]string{}
		for id, f := range attached(t, w, ack.Doc) {
			bySHA[f[0]] = id
		}
		v := versions(t, w, ack.Doc)
		if len(v) != 3 || !strings.Contains(v[0].Text, "](images/flow.png)") ||
			!strings.Contains(v[1].Text, "(attachment:"+bySHA[shaOf(a)]+")") || !strings.Contains(v[2].Text, "(attachment:"+bySHA[shaOf(b)]+")") {
			t.Errorf("versions %+v; want version 1's link as written, then a's and b's", v)
		}
		w.Check(t)
	})
}

// TestImportPictureRedacted (R340): an imported picture is redacted as any
// attachment is: its bytes answer 410, and the document still reads.
func TestImportPictureRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		var ack api.DocAck
		importWith(t, lead, body{"idempotency_key": "red:1", "title": "Secret", "text": "# Secret\n![s](s.png)\n"},
			pic{"s.png", pngOf(t, color.RGBA{1, 2, 3, 255})}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		var id string
		for k := range attached(t, w, ack.Doc) {
			id = k
		}
		target := []any{body{"object": "attachment", "id": id, "field": "content"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a token", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "red:apply"}).WantStatus(t, http.StatusCreated)
		lead.Call("attachment.content", apitest.P{"key": ack.Doc, "id": id}, nil).WantProblem(t, http.StatusGone, problem.CodeGone)
		lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}
