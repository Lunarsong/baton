package attach_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/config"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// setAttachments sets a workspace config's attachments block directly in
// its row, as config.change would leave it (a world built by New skips
// the config checks).
func (w *world) setAttachments(ws string, block map[string]any) {
	w.t.Helper()
	ctx := context.Background()
	var raw string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", ws).Scan(&raw); err != nil {
		w.t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		w.t.Fatal(err)
	}
	cfg["attachments"] = block
	b, _ := json.Marshal(cfg)
	if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ? WHERE key = ?", string(b), ws); err != nil {
		w.t.Fatal(err)
	}
}

// nothingStored fails unless no attachment, blob or job row exists, the
// event head is as it was, and no file is left in the store.
func (w *world) nothingStored(head int64, what string) {
	w.t.Helper()
	for _, table := range []string{"attachment", "blob", "blob_job"} {
		if n := w.count("SELECT COUNT(*) FROM " + table); n != 0 {
			w.t.Errorf("%s: %d %s rows", what, n, table)
		}
	}
	if h := w.head(apitest.PA); h != head {
		w.t.Errorf("%s: the event head moved from %d to %d", what, head, h)
	}
	if f := w.files(); len(f) != 0 {
		w.t.Errorf("%s: files left in the store: %v", what, f)
	}
}

func utf16le(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create(name)
	f.Write(data)
	z.Close()
	return b.Bytes()
}

// TestS7AttachmentsRefused (guards attach_lint_first, pending_cleaned): a
// home path in a log, in its gzip and zip, in UTF-16 and in a declared
// Latin-1, on a 200 KB line of minified JSON, and in ASCII after UTF-16,
// is refused with its line and rule; a picture's text chunk with the
// metadata fix; a location, an embedded picture and a cropped picture's
// rest under their rules. Nothing is stored: no row, no
// event, nothing left in the pending area or the store.
func TestS7AttachmentsRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		head := w.head(apitest.PA)
		minified := `{"a":"` + strings.Repeat("x", 200_000) + `","path":"` + home + `"}`
		// Review round 2, B1: a line of ASCII after more than the sniffed
		// head of UTF-16, which decodes as other characters, is linted as
		// the stored bytes hold it, on line 302 of their Latin-1 reading.
		asciiTail := "\n" + home + ": permission denied\n"
		if len(asciiTail)%2 == 1 {
			asciiTail = " " + asciiTail
		}
		asciiAfterUTF16 := append(utf16le(strings.Repeat("ordinary log line\n", 300)), asciiTail...)
		lines := map[string]struct {
			name  string
			data  []byte
			meta  map[string]string
			field string
			line  int
		}{
			"log":                {"build.log", []byte(logText), nil, "file", 3},
			"gzip":               {"build.log.gz", gzipped([]byte(logText)), nil, "members[0]", 3},
			"zip":                {"logs.zip", zipOf(t, "logs/build.log", []byte(logText)), nil, "members[0]", 3},
			"utf-16le":           {"build.log", utf16le(logText), nil, "file", 3},
			"declared latin-1":   {"build.log", []byte(strings.Replace(logText, "started", "d\xe9marr\xe9", 1)), map[string]string{"charset": "iso-8859-1"}, "file", 3},
			"a long line":        {"report.json", []byte(minified), nil, "file", 1},
			"ascii after utf-16": {"build.log", asciiAfterUTF16, nil, "file", 302},
		}
		for name, c := range lines {
			p := w.upload(w.impl, pa7, c.name, c.data, c.meta).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
			var ms []map[string]any
			b, _ := json.Marshal(p.Extra["matches"])
			json.Unmarshal(b, &ms)
			if len(ms) == 0 || ms[0]["rule"] != "home-path" || ms[0]["field"] != c.field || ms[0]["line"] != float64(c.line) {
				t.Errorf("%s: matches %v", name, p.Extra["matches"])
			}
			if !strings.Contains(p.Fix, "baton lint file") {
				t.Errorf("%s: fix %q", name, p.Fix)
			}
			w.nothingStored(head, name)
		}
		pictures := map[string]struct {
			data []byte
			rule string
		}{
			"png text chunk":   {pngBytes(t, 8, 8, pngChunk("tEXt", []byte("Comment\x00"+home))), "home-path"},
			"jpeg location":    {jpegBytes(t, 8, 8, exifGPS()), "image-location"},
			"jpeg thumbnail":   {jpegBytes(t, 8, 8, exifThumbnail()), "image-embedded"},
			"zip of a picture": {zipOf(t, "shots/a.png", pngBytes(t, 8, 8, pngChunk("tEXt", []byte("Comment\x00"+home)))), "home-path"},
			// Review round 2, S1: a cropped picture's rest after its end.
			"a cropped png's rest": {append(append(pngBytes(t, 8, 8), 0x9C, 0x13, 0x55, 0x01), append(pngChunk("IDAT", bytes.Repeat([]byte{7, 1}, 400)), pngChunk("IEND", nil)...)...), "image-embedded"},
		}
		for name, c := range pictures {
			p := w.upload(w.impl, pa7, "shot.png", c.data, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
			var ms []map[string]any
			b, _ := json.Marshal(p.Extra["matches"])
			json.Unmarshal(b, &ms)
			if len(ms) == 0 || ms[0]["rule"] != c.rule || !strings.Contains(ms[0]["field"].(string), "metadata") {
				t.Errorf("%s: matches %v", name, p.Extra["matches"])
			}
			if !strings.Contains(strings.ToLower(p.Fix), "metadata") {
				t.Errorf("%s: fix %q", name, p.Fix)
			}
			w.nothingStored(head, name)
		}
		// HTML, SVG and a binary are refused with 415.
		for name, data := range map[string][]byte{
			"html":   []byte("<!DOCTYPE html><html><body><script>alert(1)</script></body></html>"),
			"svg":    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
			"binary": {0, 1, 2, 3, 0xFF, 0, 0, 7},
		} {
			w.upload(w.impl, pa7, name+".bin", data, nil).WantProblem(t, http.StatusUnsupportedMediaType, problem.CodeUnsupportedMediaType)
			w.nothingStored(head, name)
		}
		// Past the cap, 413 naming the size.
		p := w.upload(w.impl, pa7, "big.log", bytes.Repeat([]byte("a line of a large log\n"), api.AttachmentMax/22+10), nil).
			WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge)
		if p.Extra["limit"] != "size" {
			t.Errorf("413 names %v", p.Extra["limit"])
		}
		w.nothingStored(head, "past the cap")
		w.Check(t)
	})
}

// TestDedup (guard blob_dedup): identical bytes uploaded again, to the same
// ticket or another, reuse the workspace's blob and count once in its
// stored bytes.
func TestDedup(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7, pa8 := w.ticket(), w.ticket()
		pic := pngBytes(t, 64, 40)
		first := w.uploaded(w.impl, pa7, "a.png", pic)
		again := w.uploaded(w.lead, pa8, "copy.png", pic)
		if first.Attachment.Deduplicated || !again.Attachment.Deduplicated || again.Attachment.ID == first.Attachment.ID {
			t.Errorf("first %+v, again %+v", first.Attachment, again.Attachment)
		}
		if n := w.count("SELECT COUNT(*) FROM blob"); n != 1 {
			t.Errorf("%d blobs", n)
		}
		if n := w.count("SELECT stored_bytes FROM workspace WHERE key = 'PA'"); n != len(pic) {
			t.Errorf("stored_bytes %d, want %d", n, len(pic))
		}
		w.RunJob(t, attach.JobBlobs)
		w.Check(t)
	})
}

// TestUnlintedOff (guard unlinted_default_off): a file the lint cannot read
// is refused while the workspace has not turned unlinted binaries on, and
// stored marked not linted once it has.
func TestUnlintedOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		bin := []byte{0x7F, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0}
		w.upload(w.impl, pa7, "tool", bin, nil).WantProblem(t, http.StatusUnsupportedMediaType, problem.CodeUnsupportedMediaType)
		w.setAttachments(apitest.PA, map[string]any{"unlinted_binaries": true})
		out := w.uploaded(w.impl, pa7, "tool", bin)
		var got api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": out.Attachment.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Attachment.Linted || got.Attachment.Kind != api.AttachmentOther || got.Attachment.MediaType != "application/octet-stream" {
			t.Errorf("%+v", got.Attachment)
		}
		c := w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": out.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
		if c.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(c.Header.Get("Content-Disposition"), "attachment") {
			t.Errorf("served as %q, %q", c.Header.Get("Content-Type"), c.Header.Get("Content-Disposition"))
		}
		w.Check(t)
	})
}

// get sends a GET with headers as c, a token's client.
func get(t *testing.T, w *world, c *apitest.Client, path string, h map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, w.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+c.Secret())
	req.Header.Set("Baton-Client", "cli/apitest")
	req.Header.Set("X-Forwarded-For", c.Addr)
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return res
}

// TestContentNeverExecutes (guards content_sandbox, type_sniffed,
// content_no_frame, content_disposition, content_revalidate): a GIF that
// is also a script is served as a GIF, inline, sandboxed and never framed;
// a text named .html is served as text/plain to download; a filename in a
// three-byte script and one with a quote are encoded, never joined; a copy
// revalidates with 304, and with 410 once withdrawn.
func TestContentNeverExecutes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		script := "*/=1;alert(document.domain);/*"
		gif := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff" +
			"!\xfe" + string(rune(len(script))) + script + "\x00" +
			",\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
		g := w.uploaded(w.impl, pa7, "x.html", gif)
		res := get(t, w, w.impl, "/v1/tickets/"+pa7+"/attachments/"+g.Attachment.ID+"/content", nil)
		if res.Header.Get("Content-Type") != "image/gif" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline") ||
			res.Header.Get("X-Content-Type-Options") != "nosniff" ||
			res.Header.Get("Content-Security-Policy") != "sandbox; default-src 'none'; frame-ancestors 'none'" {
			t.Errorf("the polyglot served with %v", res.Header)
		}
		txt := w.uploaded(w.impl, pa7, "notes.html", []byte("plain notes\nno markup here\n"))
		res = get(t, w, w.impl, "/v1/tickets/"+pa7+"/attachments/"+txt.Attachment.ID+"/content", nil)
		if res.Header.Get("Content-Type") != "text/plain" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
			t.Errorf("a text named .html served as %q, %q", res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition"))
		}
		for name, want := range map[string]string{
			"報告.txt":  `attachment; filename*=utf-8''%E5%A0%B1%E5%91%8A.txt`,
			`a"b.txt`: `attachment; filename="a\"b.txt"`,
		} {
			a := w.uploaded(w.impl, pa7, name, []byte("report "+name+"\n"))
			res := get(t, w, w.impl, "/v1/tickets/"+pa7+"/attachments/"+a.Attachment.ID+"/content", nil)
			if got := res.Header.Get("Content-Disposition"); got != want {
				t.Errorf("%q: Content-Disposition %q, want %q", name, got, want)
			}
		}
		pic := w.uploaded(w.impl, pa7, "shot.png", pngBytes(t, 50, 30))
		w.RunJob(t, attach.JobBlobs)
		path := "/v1/tickets/" + pa7 + "/attachments/" + pic.Attachment.ID
		full := get(t, w, w.impl, path+"/content", nil)
		thumb := get(t, w, w.impl, path+"/thumbnail", nil)
		if full.StatusCode != 200 || thumb.StatusCode != 200 || full.Header.Get("ETag") == "" || thumb.Header.Get("ETag") == full.Header.Get("ETag") {
			t.Fatalf("content %d %q, thumbnail %d %q", full.StatusCode, full.Header.Get("ETag"), thumb.StatusCode, thumb.Header.Get("ETag"))
		}
		if res := get(t, w, w.impl, path+"/content", map[string]string{"If-None-Match": full.Header.Get("ETag")}); res.StatusCode != 304 {
			t.Errorf("revalidating an unchanged copy: %d", res.StatusCode)
		}
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": pic.Attachment.ID}, body{"idempotency_key": w.key("w")}).
			WantStatus(t, http.StatusOK)
		for _, p := range []string{"/content", "/thumbnail"} {
			etag := full.Header.Get("ETag")
			if p == "/thumbnail" {
				etag = thumb.Header.Get("ETag")
			}
			if res := get(t, w, w.impl, path+p, map[string]string{"If-None-Match": etag}); res.StatusCode != http.StatusGone {
				t.Errorf("revalidating %s after the withdrawal: %d, want 410", p, res.StatusCode)
			}
		}
		w.RunJob(t, attach.JobBlobs)
		w.Check(t)
	})
}

// TestAttachmentWithdraw (guards withdraw_uploader, withdraw_uncited,
// withdraw_window, withdraw_shared_hash): the uploader takes back an
// upload nothing cites within 24 hours: 410 after, its bytes gone once the
// job runs, the same bytes uploadable again. Another actor gets 403, a
// cited one 409 attachment_in_use, one 25 hours old 409
// withdraw_window_closed; bytes another live attachment shares stay.
func TestAttachmentWithdraw(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		withdraw := func(c *apitest.Client, id string) *apitest.Response {
			return c.Call("attachment.withdraw", apitest.P{"key": pa7, "id": id}, body{"idempotency_key": w.key("w")})
		}
		wrong := []byte("the wrong log\nline two\n")
		a := w.uploaded(w.impl, pa7, "wrong.log", wrong)
		withdraw(w.lead, a.Attachment.ID).WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		var out api.AttachmentWithdrawOut
		withdraw(w.impl, a.Attachment.ID).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Attachment.State != api.AttachmentWithdrawn {
			t.Errorf("%+v", out)
		}
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": a.Attachment.ID}, nil).WantProblem(t, http.StatusGone, problem.CodeGone)
		w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": a.Attachment.ID}, nil).WantProblem(t, http.StatusGone, problem.CodeGone)
		if n := w.count("SELECT stored_bytes FROM workspace WHERE key = 'PA'"); n != 0 {
			t.Errorf("stored_bytes %d after the withdrawal", n)
		}
		w.RunJob(t, attach.JobBlobs)
		if f := w.files(); len(f) != 0 {
			t.Errorf("files after the job: %v", f)
		}
		w.Check(t)
		again := w.uploaded(w.impl, pa7, "wrong.log", wrong)
		if again.Attachment.Deduplicated {
			t.Error("bytes withdrawn and uploaded again read as deduplicated")
		}
		// Shared bytes stay.
		shared := w.uploaded(w.lead, pa7, "copy.log", wrong)
		withdraw(w.impl, again.Attachment.ID).WantStatus(t, http.StatusOK)
		w.RunJob(t, attach.JobBlobs)
		w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": shared.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
		// A cited one: a decision's picture.
		pic := w.uploaded(w.impl, pa7, "shot.png", pngBytes(t, 32, 20))
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, raiseWithPicture(w.key("d"), pa7, pic.Attachment.ID)).WantSuccess(t)
		p := withdraw(w.impl, pic.Attachment.ID).WantProblem(t, http.StatusConflict, problem.CodeAttachmentInUse)
		if places, _ := p.Extra["places"].([]any); len(places) != 1 {
			t.Errorf("places %v", p.Extra["places"])
		}
		// Past the window.
		late := w.uploaded(w.lead, pa7, "late.log", []byte("late\n"))
		w.Advance(25 * time.Hour)
		withdraw(w.lead, late.Attachment.ID).WantProblem(t, http.StatusConflict, problem.CodeWithdrawWindowClosed)
		w.RunJob(t, attach.JobBlobs)
		w.Check(t)
	})
}

// TestUploadQuota (guard upload_quota): with a quota of 1 MB a second file
// of 600 KB is refused with 507 quota_exceeded, and fits once the first is
// withdrawn.
func TestUploadQuota(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		w.setAttachments(apitest.PA, map[string]any{"quota_bytes": 1 << 20})
		log := func(c byte) []byte { return bytes.Repeat([]byte{c, c, c, '\n'}, 600<<10/4) }
		first := w.uploaded(w.impl, pa7, "a.log", log('a'))
		p := w.upload(w.impl, pa7, "b.log", log('b'), nil).WantProblem(t, http.StatusInsufficientStorage, problem.CodeQuotaExceeded)
		if p.Extra["quota_bytes"] != float64(1<<20) {
			t.Errorf("%+v", p)
		}
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": first.Attachment.ID}, body{"idempotency_key": w.key("w")}).
			WantStatus(t, http.StatusOK)
		w.uploaded(w.impl, pa7, "b.log", log('b'))
		w.RunJob(t, attach.JobBlobs)
		w.Check(t)
	})
}

// TestStorageFloor (guard storage_floor): with the floor set above the
// volume's free space, an upload is refused with 507 storage_full before
// anything is staged.
func TestStorageFloor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng, apitest.WithConfig(func(c *config.Config) { c.Storage.MinFreeBytes = 1 << 62 }))
		pa7 := w.ticket()
		head := w.head(apitest.PA)
		p := w.upload(w.impl, pa7, "a.log", []byte("a\n"), nil).WantProblem(t, http.StatusInsufficientStorage, problem.CodeStorageFull)
		if p.Extra["min_free_bytes"] == nil {
			t.Errorf("%+v", p)
		}
		w.nothingStored(head, "under the floor")
	})
}

// TestSweepKeepsUncited (guard sweep_rows_only): 25 hours on, the sweep
// keeps an attachment nothing cites, and deletes a staged file older than
// 24 hours and an object no blob row needs.
func TestSweepKeepsUncited(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		kept := w.uploaded(w.impl, pa7, "build.log", []byte("a log nothing cites\n"))
		root := filepath.Join(w.DataDir(), "blobs")
		stale := filepath.Join(root, "pending", "00000000000000000000000000000001")
		orphan := filepath.Join(root, "2", strings.Repeat("ab", 32))
		for _, p := range []string{stale, orphan} {
			os.MkdirAll(filepath.Dir(p), 0o700)
			if err := os.WriteFile(p, []byte("left behind"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		w.Advance(25 * time.Hour)
		old := time.UnixMilli(w.Clock.NowMs()).Add(-25 * time.Hour)
		os.Chtimes(stale, old, old)
		os.Chtimes(orphan, old, old)
		w.RunJob(t, attach.JobSweep)
		files := w.files()
		if slices.Contains(files, "pending/00000000000000000000000000000001") || slices.Contains(files, "2/"+strings.Repeat("ab", 32)) {
			t.Errorf("left after the sweep: %v", files)
		}
		w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": kept.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
		if s := attach.LastSweep(); s == nil || s.Pending != 1 || s.Orphans != 1 {
			t.Errorf("sweep %+v", s)
		}
		w.Check(t)

		// A copy of a data directory whose blobs/ is a link has the link, and
		// so another server's files, some of them of no row here.
		theirs := filepath.Join(t.TempDir(), "theirs")
		if err := os.Rename(root, theirs); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(theirs, root); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(orphan, []byte("another server's"), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(orphan, old, old)
		w.RunJob(t, attach.JobSweep)
		if _, err := os.Stat(orphan); err != nil {
			t.Errorf("the sweep deleted a file behind a link: %v", err)
		}
	})
}

// TestBlobPerWorkspace (guard blob_workspace): bytes redacted in one
// workspace are refused there and uploaded freely in another, which keeps
// a blob of its own.
func TestBlobPerWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		lead := w.lead
		pa7 := w.ticket()
		var pb api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PB}, body{"idempotency_key": w.key("pb"), "title": "In the other workspace"}).
			WantStatus(t, http.StatusCreated).JSON(t, &pb)
		pic := pngBytes(t, 20, 20)
		a := w.uploaded(lead, pa7, "a.png", pic)
		w.RedactAttachmentRow(t, a.Attachment.ID)
		w.upload(lead, pa7, "a.png", pic, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeContentRedacted)
		b := w.uploaded(lead, pb.Ticket.Key, "a.png", pic)
		if b.Attachment.Deduplicated {
			t.Error("bytes in another workspace read as deduplicated")
		}
		if n := w.count("SELECT COUNT(*) FROM blob"); n != 2 {
			t.Errorf("%d blobs", n)
		}
	})
}

// raiseWithPicture is a decision about ticket, asked of the owner, whose
// first option shows the picture id.
func raiseWithPicture(key, ticket, id string) body {
	return body{"idempotency_key": key, "question": "Which layout does the arcs page use?",
		"options": []any{
			body{"key": "A", "label": "One page", "explanation": "Every arc in one list.", "trade_off": "Long on a phone",
				"images": []any{body{"image": "attachment:" + id, "caption": "On a desktop"}}},
			body{"key": "B", "label": "Steps", "explanation": "One step per screen.", "trade_off": "More taps"}},
		"recommendation": body{"option": "A", "reason": "Matches the mock-up."}, "addressee": "role:owner",
		"fields": body{"about": []string{ticket}}}
}
