package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// inDir runs args with the working directory dir.
func inDir(t *testing.T, dir string, args ...string) result {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	return run(t, args...)
}

func smallPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		img.Set(x, x%20, color.RGBA{200, 30, 30, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestAttachCommand (guards attach_path_tree, attach_local_lint): baton
// attach uploads a file inside its directory tree through the client's own
// request path, sending only its base name, with its metadata, and a run
// again with the same file answers the first upload, while the same bytes
// under another name or other metadata are a new upload; it refuses here,
// sending nothing, a file outside the tree, in a dot-directory or in its
// configuration directory, and one the lint matches, printing its line;
// baton attach withdraw takes it back.
func TestAttachCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "attach:cli:1", "title": "Checkout flow"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		pa := created.Ticket.Key
		cfg := agentConfig(t, w, impl)
		work := t.TempDir()
		os.MkdirAll(filepath.Join(work, "checkout"), 0o700)
		os.WriteFile(filepath.Join(work, "checkout", "build.log"), []byte("build started\nok\n"), 0o600)
		os.WriteFile(filepath.Join(work, "shot.png"), smallPNG(t), 0o600)

		r := inDir(t, work, "--config-dir", cfg, "--json", "attach", pa, "checkout/build.log", "--meta", "revision=9c41e7a")
		if r.code != 0 {
			t.Fatalf("exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		var out api.AttachmentUploadOut
		if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || !strings.HasPrefix(out.Attachment.ID, "at_") {
			t.Fatalf("%s: %v", r.stdout, err)
		}
		var got api.AttachmentGetOut
		w.Lead().Call("attachment.get", apitest.P{"key": pa, "id": out.Attachment.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Attachment.Filename != "build.log" || got.Attachment.Meta["revision"] != "9c41e7a" {
			t.Errorf("stored %+v", got.Attachment)
		}
		again := inDir(t, work, "--config-dir", cfg, "--json", "attach", pa, "checkout/build.log", "--meta", "revision=9c41e7a")
		var replay api.AttachmentUploadOut
		json.Unmarshal([]byte(again.stdout), &replay)
		if again.code != 0 || replay.Attachment.ID != out.Attachment.ID {
			t.Errorf("a second run: exit %d, %s", again.code, again.stdout)
		}
		if r := inDir(t, work, "--config-dir", cfg, "attach", pa, "shot.png"); r.code != 0 || !strings.Contains(r.stdout, "at_") {
			t.Errorf("a picture: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		// The same bytes under another name, or with other metadata, are
		// uploads of their own, stored once.
		os.WriteFile(filepath.Join(work, "copy.log"), []byte("build started\nok\n"), 0o600)
		for _, args := range [][]string{{"copy.log"}, {"checkout/build.log", "--meta", "revision=0d1e2f3"}} {
			r := inDir(t, work, append([]string{"--config-dir", cfg, "--json", "attach", pa}, args...)...)
			var copied api.AttachmentUploadOut
			json.Unmarshal([]byte(r.stdout), &copied)
			if r.code != 0 || copied.Attachment.ID == out.Attachment.ID || !copied.Attachment.Deduplicated {
				t.Errorf("%v: exit %d: %s %s", args, r.code, r.stdout, r.stderr)
			}
		}

		// Refused here, nothing sent.
		before := countRows(t, w)
		outside := filepath.Join(t.TempDir(), "secret.log")
		os.WriteFile(outside, []byte("x\n"), 0o600)
		os.MkdirAll(filepath.Join(work, ".git"), 0o700)
		os.WriteFile(filepath.Join(work, ".git", "config"), []byte("[core]\n"), 0o600)
		os.WriteFile(filepath.Join(work, ".env"), []byte("A=1\n"), 0o600)
		os.WriteFile(filepath.Join(work, "leak.log"), []byte("one\ntwo\n/home/alice/checkout/build.log failed\n"), 0o600)
		for name, args := range map[string][]string{
			"outside the tree": {"attach", pa, outside},
			"a dot-directory":  {"attach", pa, ".git/config"},
			"a dotfile":        {"attach", pa, ".env"},
		} {
			r := inDir(t, work, append([]string{"--config-dir", cfg}, args...)...)
			if r.code != cli.ExitRefused {
				t.Errorf("%s: exit %d: %s", name, r.code, r.stderr)
			}
		}
		lr := inDir(t, work, "--config-dir", cfg, "attach", pa, "leak.log")
		if lr.code != cli.ExitLint || !strings.Contains(lr.stderr, "leak.log:3:") || !strings.Contains(lr.stderr, "home-path") {
			t.Errorf("a file the lint matches: exit %d: %s", lr.code, lr.stderr)
		}
		if n := countRows(t, w); n != before {
			t.Errorf("attachments %d, want %d: a refused file reached the server", n, before)
		}

		// The form's 16 KB counts the bytes as sent, which baton writes as
		// the web does, without HTML escaping (R165's RR1-G7): 20 pairs at
		// their limits of '<' are stored; of a four-byte character they
		// pass it, 413 naming meta.
		for _, c := range []struct {
			name, char string
			stored     bool
		}{{"less-than", "<", true}, {"four-byte", "\U0001F600", false}} {
			args := []string{"--config-dir", cfg, "--json", "attach", pa, "checkout/build.log"}
			for i := range 20 {
				args = append(args, "--meta", fmt.Sprintf("k%02d", i)+strings.Repeat("a", 37)+"="+strings.Repeat(c.char, 200))
			}
			r := inDir(t, work, args...)
			if c.stored && r.code != 0 {
				t.Errorf("%s at the pair limits: exit %d: %.300s %.300s", c.name, r.code, r.stdout, r.stderr)
			}
			if !c.stored && (r.code == 0 || !strings.Contains(r.stdout+r.stderr, "too_large") || !strings.Contains(r.stdout+r.stderr, "meta")) {
				t.Errorf("%s at the pair limits: exit %d, want 413 naming meta: %.300s %.300s", c.name, r.code, r.stdout, r.stderr)
			}
		}

		// baton lint file names the line.
		lf := inDir(t, work, "lint", "file", "leak.log")
		if lf.code != cli.ExitLint || !strings.Contains(lf.stdout, "leak.log:3:1: home-path") {
			t.Errorf("baton lint file: exit %d: %s %s", lf.code, lf.stdout, lf.stderr)
		}
		if clean := inDir(t, work, "lint", "file", "checkout/build.log"); clean.code != 0 || !strings.Contains(clean.stdout, "clean") {
			t.Errorf("a clean file: exit %d: %s", clean.code, clean.stdout)
		}

		wd := inDir(t, work, "--config-dir", cfg, "--json", "attach", "withdraw", pa, out.Attachment.ID)
		if wd.code != 0 || !strings.Contains(wd.stdout, `"withdrawn"`) {
			t.Errorf("withdraw: exit %d: %s %s", wd.code, wd.stdout, wd.stderr)
		}
		if ls := inDir(t, work, "--config-dir", cfg, "--json", "attach", "list", pa); ls.code != 0 || strings.Contains(ls.stdout, out.Attachment.ID) {
			t.Errorf("list after the withdrawal: exit %d: %s", ls.code, ls.stdout)
		}
	})
}

// TestAttachPageCommand (R400): baton attach uploads a folder as a page,
// which the server lists with the kind page, its title and its file
// count; a folder that holds Baton's configuration directory is refused,
// nothing sent.
func TestAttachPageCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "attach:page:1", "title": "Checkout flow"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		pa := created.Ticket.Key
		cfg := agentConfig(t, w, impl)
		work := t.TempDir()
		os.MkdirAll(filepath.Join(work, "checkout"), 0o700)
		os.WriteFile(filepath.Join(work, "checkout", "index.html"), []byte("<!doctype html><title>Checkout steps</title><p>Pay</p>\n"), 0o600)
		os.WriteFile(filepath.Join(work, "checkout", "style.css"), []byte("p { color: red; }\n"), 0o600)
		if r := inDir(t, work, "--config-dir", cfg, "attach", pa, "checkout"); r.code != 0 || !strings.Contains(r.stdout, "checkout.zip") {
			t.Fatalf("exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		var list api.AttachmentListOut
		w.Lead().CallQuery("attachment.list", apitest.P{"key": pa}, map[string][]string{"kind": {"page"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Attachments) != 1 || list.Attachments[0].Title != "Checkout steps" || list.Attachments[0].Files != 2 {
			t.Fatalf("the page's row %+v", list.Attachments)
		}

		home := filepath.Dir(cfg)
		os.WriteFile(filepath.Join(home, "index.html"), []byte("<!doctype html><title>Home</title>\n"), 0o600)
		before := countRows(t, w)
		if r := inDir(t, home, "--config-dir", cfg, "attach", pa, "."); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "configuration directory") {
			t.Errorf("a folder holding the configuration directory: exit %d: %s", r.code, r.stderr)
		}
		if countRows(t, w) != before {
			t.Error("a folder holding the configuration directory was sent")
		}
	})
}

func countRows(t *testing.T, w *apitest.World) int {
	t.Helper()
	var n int
	w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM attachment").Scan(&n)
	return n
}
