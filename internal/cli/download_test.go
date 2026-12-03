package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/png"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// fileID is an attachment id for the fake server's file answers.
const fileID = "at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"

// saved is what baton download and baton call --out print.
type saved struct {
	File      string `json:"file"`
	Bytes     int    `json:"bytes"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"media_type"`
}

// etagOf is the ETag Baton gives a file of these bytes.
func etagOf(b []byte) string {
	s := sha256.Sum256(b)
	return `"` + hex.EncodeToString(s[:]) + `"`
}

// fileAt answers every request with body as a file named notes.txt, of
// type ctype, with the ETag etag (none when empty) and none of Baton's
// other headers.
func fileAt(body []byte, ctype, etag string) func(http.ResponseWriter, seen) {
	return func(w http.ResponseWriter, _ seen) {
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Content-Disposition", `attachment; filename="notes.txt"`)
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}
}

func (f *fakeServer) answerWith(a func(http.ResponseWriter, seen)) {
	f.mu.Lock()
	f.answer = a
	f.mu.Unlock()
}

// names lists a directory's entries.
func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n []string
	for _, e := range es {
		n = append(n, e.Name())
	}
	return n
}

// wantFile fails the test unless path holds want.
func wantFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s: %d bytes, %v; want the %d bytes", path, len(got), err, len(want))
	}
}

// TestDownload: baton download writes an attachment's bytes, a text file and
// a picture byte for byte, to its own base name or to --out, and a picture's
// thumbnail; it keeps an existing file unless --force; baton call on
// attachment.content writes them to a new --out file, or to standard output
// off a terminal; and a withdrawn file's 410 prints its problem document and
// exits 2.
func TestDownload(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "download:cli:1", "title": "Checkout flow"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		pa := created.Ticket.Key
		cfg := agentConfig(t, w, impl)
		work, dl := t.TempDir(), t.TempDir()
		text, pic := []byte("build started\nok: 12 tests\n"), smallPNG(t)
		os.WriteFile(filepath.Join(work, "notes.txt"), text, 0o600)
		os.WriteFile(filepath.Join(work, "shot.png"), pic, 0o600)
		ids := map[string]string{}
		for _, name := range []string{"notes.txt", "shot.png"} {
			r := inDir(t, work, "--config-dir", cfg, "--json", "attach", pa, name)
			var out api.AttachmentUploadOut
			if err := json.Unmarshal([]byte(r.stdout), &out); r.code != 0 || err != nil {
				t.Fatalf("attach %s: exit %d: %s %s", name, r.code, r.stdout, r.stderr)
			}
			ids[name] = out.Attachment.ID
		}
		download := func(args ...string) result {
			return inDir(t, dl, append([]string{"--config-dir", cfg, "download", pa}, args...)...)
		}

		for _, c := range []struct {
			args            []string
			file, mediaType string
			want            []byte
		}{
			{[]string{ids["notes.txt"]}, "notes.txt", "text/plain", text},
			{[]string{ids["shot.png"]}, "shot.png", "image/png", pic},
			{[]string{ids["shot.png"], "--out", "copy.png"}, "copy.png", "image/png", pic},
		} {
			r := download(c.args...)
			var s saved
			if err := json.Unmarshal([]byte(r.stdout), &s); r.code != 0 || err != nil {
				t.Fatalf("download %v: exit %d: %s %s", c.args, r.code, r.stdout, r.stderr)
			}
			if s.File != c.file || s.Bytes != len(c.want) || "\""+s.SHA256+"\"" != etagOf(c.want) || s.MediaType != c.mediaType {
				t.Errorf("download %v printed %+v", c.args, s)
			}
			wantFile(t, filepath.Join(dl, c.file), c.want)
		}

		// An existing file is kept without --force, and replaced with it.
		os.WriteFile(filepath.Join(dl, "notes.txt"), []byte("my own notes\n"), 0o600)
		if r := download(ids["notes.txt"]); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "notes.txt exists, and was kept. Fix: pass --force") {
			t.Errorf("an existing file: exit %d: %s", r.code, r.stderr)
		}
		wantFile(t, filepath.Join(dl, "notes.txt"), []byte("my own notes\n"))
		if r := download(ids["notes.txt"], "--force"); r.code != 0 {
			t.Errorf("--force: exit %d: %s", r.code, r.stderr)
		}
		wantFile(t, filepath.Join(dl, "notes.txt"), text)

		// A thumbnail, as a PNG named for its size, once the job has made it.
		w.RunJob(t, attach.JobBlobs)
		if r := download(ids["shot.png"], "--thumbnail", "400"); r.code != 0 || !strings.Contains(r.stdout, `"file":"shot-400.png"`) {
			t.Errorf("--thumbnail: exit %d: %s %s", r.code, r.stdout, r.stderr)
		} else if b, err := os.ReadFile(filepath.Join(dl, "shot-400.png")); err != nil {
			t.Error(err)
		} else if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
			t.Errorf("the thumbnail is not a PNG: %v", err)
		}

		// baton call writes the bytes to a new --out file, or to standard
		// output, which is not a terminal here.
		call := []string{"--config-dir", cfg, "call", "attachment.content", "key=" + pa, "id=" + ids["shot.png"]}
		if r := inDir(t, dl, append(call, "--out", "call.png")...); r.code != 0 || !strings.Contains(r.stdout, `"file":"call.png"`) {
			t.Errorf("call --out: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		wantFile(t, filepath.Join(dl, "call.png"), pic)
		if r := inDir(t, dl, append(call, "--out", "call.png")...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "baton download --out FILE --force") {
			t.Errorf("call --out over a file: exit %d: %s", r.code, r.stderr)
		}
		if r := inDir(t, dl, call...); r.code != 0 || r.stdout != string(pic) {
			t.Errorf("call to standard output: exit %d, %d bytes: %s", r.code, len(r.stdout), r.stderr)
		}

		// Withdrawn, the file is gone: 410, its problem document, exit 2,
		// and nothing written.
		if r := inDir(t, work, "--config-dir", cfg, "attach", "withdraw", pa, ids["notes.txt"]); r.code != 0 {
			t.Fatalf("withdraw: exit %d: %s", r.code, r.stderr)
		}
		gone := t.TempDir()
		r := inDir(t, gone, "--config-dir", cfg, "download", pa, ids["notes.txt"])
		if r.code != cli.ExitRefused || !strings.Contains(r.stdout, "410") {
			t.Errorf("a withdrawn file: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		if n := names(t, gone); len(n) != 0 {
			t.Errorf("a withdrawn file left %v", n)
		}
	})
}

// TestDownloadOnlyBatonsFile (guard client_file_etag): an answer to a file
// request is written only when it carries Baton's ETag, in its weak form
// too, and the file's bytes match it, whatever other headers a proxy
// strips; a proxy's page, or bytes changed on the way, get the "not in
// JSON" diagnosis, exit 1, and nothing is written, by baton download or by
// baton call --out; a thumbnail's ETag on the file itself is refused.
func TestDownloadOnlyBatonsFile(t *testing.T) {
	body := []byte("the file\n")
	sum := strings.Trim(etagOf(body), `"`)
	srv := newFake(t)
	cfg := waitConfig(t, srv.URL, "bt_s_session1", "")
	notJSON := "but not in JSON, as Baton's API answers"
	for _, c := range []struct {
		name     string
		answer   func(http.ResponseWriter, seen)
		code     int
		want     string
		callCode int
	}{
		{"a proxy's page", edgePage(200, nil), cli.ExitFailure, notJSON, cli.ExitFailure},
		{"bytes changed on the way", fileAt([]byte("the file, changed\n"), "text/plain", etagOf(body)), cli.ExitFailure, notJSON, cli.ExitFailure},
		{"bytes changed under a weakened ETag", fileAt([]byte("the file, changed\n"), "text/plain", "W/"+etagOf(body)), cli.ExitFailure, notJSON, cli.ExitFailure},
		{"an ETag of another form", fileAt(body, "text/plain", `"`+sum[:40]+`"`), cli.ExitFailure, notJSON, cli.ExitFailure},
		{"a thumbnail's ETag on the file", fileAt(body, "text/plain", `"`+sum+`-400"`), cli.ExitFailure, "with an ETag that is not the one asked for", cli.ExitFailure},
		{"Baton's file without its other headers", fileAt(body, "text/plain; charset=utf-8", etagOf(body)), 0, `"file":"notes.txt"`, 0},
		{"a weakened ETag", fileAt(body, "text/plain", "W/"+etagOf(body)), 0, `"file":"notes.txt"`, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv.answerWith(c.answer)
			dir := t.TempDir()
			r := inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID)
			if r.code != c.code || !strings.Contains(r.stdout+r.stderr, c.want) {
				t.Errorf("download: exit %d, want %d with %q: %s %s", r.code, c.code, c.want, r.stdout, r.stderr)
			}
			r = inDir(t, dir, "--config-dir", cfg, "call", "attachment.content", "key=PA-7", "id="+fileID, "--out", "call.txt")
			if r.code != c.callCode || c.callCode != 0 && !strings.Contains(r.stderr, c.want) {
				t.Errorf("call --out: exit %d, want %d with %q: %s %s", r.code, c.callCode, c.want, r.stdout, r.stderr)
			}
			want := []string(nil)
			if c.code == 0 {
				want = []string{"call.txt", "notes.txt"}
				wantFile(t, filepath.Join(dir, "notes.txt"), body)
			}
			if got := names(t, dir); strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("the directory holds %v, want %v", got, want)
			}
		})
	}

	// baton call --out - is standard output, as baton download's is.
	srv.answerWith(fileAt(body, "text/plain", etagOf(body)))
	dir := t.TempDir()
	r := inDir(t, dir, "--config-dir", cfg, "call", "attachment.content", "key=PA-7", "id="+fileID, "--out", "-")
	if got := names(t, dir); r.code != 0 || r.stdout != string(body) || len(got) != 0 {
		t.Errorf("call --out -: exit %d, %q, the directory holds %v: %s", r.code, r.stdout, got, r.stderr)
	}

	// A thumbnail's bytes are not the picture's, so the ETag's form alone
	// marks it Baton's.
	srv.answerWith(fileAt(body, "image/png", `"`+sum[:40]+`-400"`))
	dir = t.TempDir()
	r = inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID, "--thumbnail", "400")
	if got := names(t, dir); r.code != cli.ExitFailure || !strings.Contains(r.stderr, notJSON) || len(got) != 0 {
		t.Errorf("a thumbnail's ETag of another form: exit %d, the directory holds %v: %s", r.code, got, r.stderr)
	}
}

// TestDownloadWithoutHardLinks: where hard links fail, as on some file
// systems and network shares, baton download still writes a new file and
// never replaces one, even one made after it looked, unless --force; and
// it leaves no temporary file.
func TestDownloadWithoutHardLinks(t *testing.T) {
	body := []byte("the file\n")
	srv := newFake(t)
	srv.answerWith(fileAt(body, "text/plain", etagOf(body)))
	cfg := waitConfig(t, srv.URL, "bt_s_session1", "")
	dir := t.TempDir()
	noLinks := func(oldname, newname string) error {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: errors.ErrUnsupported}
	}
	cli.SetLinkFile(t, noLinks)
	if r := inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID); r.code != 0 {
		t.Fatalf("a new file: exit %d: %s", r.code, r.stderr)
	}
	wantFile(t, filepath.Join(dir, "notes.txt"), body)

	// Another writer makes the file after download looked for it.
	cli.SetLinkFile(t, func(oldname, newname string) error {
		os.WriteFile(newname, []byte("theirs\n"), 0o600)
		return noLinks(oldname, newname)
	})
	if r := inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID, "--out", "late.txt"); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "late.txt exists, and was kept") {
		t.Errorf("a file made meanwhile: exit %d: %s", r.code, r.stderr)
	}
	wantFile(t, filepath.Join(dir, "late.txt"), []byte("theirs\n"))
	if r := inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID, "--out", "late.txt", "--force"); r.code != 0 {
		t.Errorf("--force: exit %d: %s", r.code, r.stderr)
	}
	wantFile(t, filepath.Join(dir, "late.txt"), body)
	if got := strings.Join(names(t, dir), ","); got != "late.txt,notes.txt" {
		t.Errorf("the directory holds %s", got)
	}
}

// TestDownloadLeadingDots: baton download's default name drops the
// uploader's leading dots, so it never writes a hidden file such as .npmrc;
// --out writes the name it is given.
func TestDownloadLeadingDots(t *testing.T) {
	body := []byte("save-exact=true\n")
	srv := newFake(t)
	srv.answerWith(func(w http.ResponseWriter, _ seen) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Disposition", `attachment; filename=".npmrc"`)
		w.Header().Set("ETag", etagOf(body))
		_, _ = w.Write(body)
	})
	cfg := waitConfig(t, srv.URL, "bt_s_session1", "")
	dir := t.TempDir()
	if r := inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID); r.code != 0 || !strings.Contains(r.stdout, `"file":"npmrc"`) {
		t.Fatalf("download: exit %d: %s %s", r.code, r.stdout, r.stderr)
	}
	wantFile(t, filepath.Join(dir, "npmrc"), body)
	if r := inDir(t, dir, "--config-dir", cfg, "download", "PA-7", fileID, "--out", ".npmrc"); r.code != 0 {
		t.Fatalf("--out .npmrc: exit %d: %s", r.code, r.stderr)
	}
	wantFile(t, filepath.Join(dir, ".npmrc"), body)
	if got := strings.Join(names(t, dir), ","); got != ".npmrc,npmrc" {
		t.Errorf("the directory holds %s", got)
	}
}

// TestDownloadNames: baton download's default name is the uploader's base
// name in the current directory, its leading dots dropped, or the
// attachment's id when that leaves none or holds a control or format
// character; on Windows it names no drive,
// stream or device, whatever the extension, and ends in no dot or space,
// which Windows drops.
func TestDownloadNames(t *testing.T) {
	for _, c := range []struct{ upload, unix, windows string }{
		{"notes.txt", "notes.txt", "notes.txt"},
		{"../../etc/passwd", "passwd", "passwd"},
		{`..\..\Windows\win.ini`, "win.ini", "win.ini"},
		{"..", fileID, fileID},
		{" . ", fileID, fileID},
		{"...", fileID, fileID},
		{".npmrc", "npmrc", "npmrc"},
		{"../.bashrc", "bashrc", "bashrc"},
		{". .envrc", "envrc", "envrc"},
		{"notes.txt. . ", "notes.txt. .", "notes.txt"},
		{"C:x.txt", "C:x.txt", "C_x.txt"},
		{"notes.txt:hidden", "notes.txt:hidden", "notes.txt_hidden"},
		{"CON", "CON", fileID},
		{"nul.txt", "nul.txt", fileID},
		{"Com1.tar.gz", "Com1.tar.gz", fileID},
		{"LPT9 .log", "LPT9 .log", fileID},
		{"COM¹", "COM¹", fileID},
		{"conout$", "conout$", fileID},
		{"console.txt", "console.txt", "console.txt"},
		{"COM10", "COM10", "COM10"},
		{"tab\there", fileID, fileID},
		{"report‮fdp.exe", fileID, fileID},
		{"notes​.txt", fileID, fileID},
		{"", fileID, fileID},
	} {
		h := http.Header{"Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": c.upload})}}
		for _, windows := range []bool{false, true} {
			cli.SetWindowsNames(t, windows)
			want := c.unix
			if windows {
				want = c.windows
			}
			if got := cli.LocalName(h, fileID, 0); got != want {
				t.Errorf("%q, Windows %v: %q, want %q", c.upload, windows, got, want)
			}
		}
	}
	for _, windows := range []bool{false, true} {
		cli.SetWindowsNames(t, windows)
		if got := cli.LocalName(http.Header{"Content-Disposition": {`attachment; filename=".png"`}}, fileID, 400); got != "png-400.png" {
			t.Errorf(".png's thumbnail, Windows %v: %q, want png-400.png", windows, got)
		}
	}
	cli.SetWindowsNames(t, true)
	if got := cli.LocalName(http.Header{"Content-Disposition": {`attachment; filename="aux.png"`}}, fileID, 400); got != fileID+"-400.png" {
		t.Errorf("aux.png's thumbnail on Windows: %q", got)
	}
}
