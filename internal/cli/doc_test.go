package cli_test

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
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// gitCmd is git in dir as dev-1, with no user or system configuration.
func gitCmd(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=dev-1", "GIT_AUTHOR_EMAIL=dev",
		"GIT_COMMITTER_NAME=dev-1", "GIT_COMMITTER_EMAIL=dev")
	return cmd
}

// gitT runs git in dir and returns its output, failing the test on an
// error.
func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitCmd(dir, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commitDesign writes text as design.md in dir and commits it.
func commitDesign(t *testing.T, dir, text, msg string, day int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "design.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "add", "design.md")
	gitT(t, dir, "commit", "-q", "-m", msg, "--date", fmt.Sprintf("2026-10-%02dT09:00:00Z", day))
}

// gitRepo makes a repository in a new directory and commits each text as
// design.md in turn, returning the directory and each commit's short sha.
func gitRepo(t *testing.T, texts ...string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q")
	var shas []string
	for i, text := range texts {
		commitDesign(t, dir, text, fmt.Sprintf("Change %d", i+1), 10+i)
		shas = append(shas, gitT(t, dir, "rev-parse", "--short=7", "HEAD"))
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return dir, shas
}

func designTexts(n int) []string {
	var out []string
	text := "# Guest checkout\nWhy a guest pays without an account.\n"
	for i := 1; i <= n; i++ {
		if i > 1 {
			text += fmt.Sprintf("\n## Part %d\nWhat part %d holds.\n", i, i)
		}
		out = append(out, text)
	}
	return out
}

// TestDocImport: baton doc import brings a file in a repository as
// version 1, with its path and commit, and with --history each of its
// commits as a version, oldest first, each named by its commit; outside a
// repository --history refuses, as it does for a file its last commit
// does not hold.
func TestDocImport(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		cfg := agentConfig(t, w, agent)
		dir, shas := gitRepo(t, designTexts(9)...)

		r := inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA")
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), " version 1, 0 pictures sent") {
			t.Fatalf("without --history: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		r = inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA", "--history", "--title", "With history")
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), " version 9, 0 pictures sent") {
			t.Fatalf("--history: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		doc := strings.Fields(r.stdout)[0]
		var h api.DocHistoryOut
		w.Lead().Call("doc.history", apitest.P{"ws": apitest.PA, "doc": doc}, nil).WantSuccess(t).JSON(t, &h)
		for i, v := range h.Versions {
			n := 9 - i
			if want := fmt.Sprintf("dev-1, 2026-10-%02d, commit %s: Change %d", 9+n, shas[n-1], n); v.Note != want || v.By != "write-2" {
				t.Errorf("version %d: note %q by %s; want %q by write-2", v.Number, v.Note, v.By, want)
			}
		}

		os.WriteFile(filepath.Join(dir, "design.md"), []byte(designTexts(9)[8]+"\nUncommitted.\n"), 0o600)
		if r = inDir(t, dir, "--config-dir", cfg, "doc", "import", "design.md", "--workspace", "PA", "--history"); r.code != 2 ||
			!strings.Contains(r.stderr, "differs from its last commit, "+shas[8]) {
			t.Errorf("an uncommitted change: exit %d: %s", r.code, r.stderr)
		}
		if r = inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA", "--title", "Uncommitted"); r.code != 0 {
			t.Fatalf("an uncommitted change without --history: exit %d: %s", r.code, r.stderr)
		}
		var dirty api.DocHistoryOut
		w.Lead().Call("doc.history", apitest.P{"ws": apitest.PA, "doc": strings.Fields(r.stdout)[0]}, nil).WantSuccess(t).JSON(t, &dirty)
		if v := dirty.Versions[0]; v.ImportCommit != "" || v.Note != "Imported from a repository: design.md" {
			t.Errorf("an uncommitted change without --history: version 1's commit %q, note %q; want no commit", v.ImportCommit, v.Note)
		}
		plain := t.TempDir()
		os.WriteFile(filepath.Join(plain, "notes.md"), []byte("# Notes\nA file.\n"), 0o600)
		if r = inDir(t, plain, "--config-dir", cfg, "doc", "import", "notes.md", "--workspace", "PA", "--history"); r.code != 2 ||
			!strings.Contains(r.stderr, "not in a git repository") {
			t.Errorf("--history outside a repository: exit %d: %s", r.code, r.stderr)
		}
		if r = inDir(t, plain, "--config-dir", cfg, "--json=false", "doc", "import", "notes.md", "--workspace", "PA"); r.code != 0 {
			t.Errorf("outside a repository: exit %d: %s", r.code, r.stderr)
		}
		w.Check(t)
	})
}

// TestDocImportPictures (R340): baton doc import sends the pictures the
// text cites, read beside the file, and names one it cannot find; with
// --history it sends each distinct content once, and each version cites
// the content its commit held. A picture past the limit is refused before
// anything is sent.
func TestDocImportPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		cfg := agentConfig(t, w, agent)
		dir, _ := gitRepo(t)
		a, b := colorPNG(t, color.RGBA{10, 160, 10, 255}), colorPNG(t, color.RGBA{160, 10, 160, 255})
		flow := filepath.Join(dir, "images", "flow.png")
		if err := os.MkdirAll(filepath.Dir(flow), 0o700); err != nil {
			t.Fatal(err)
		}
		text := "# Flow\n![flow](images/flow.png)\n\n![gone](images/gone.png)\n"
		for i, pic := range [][]byte{a, b, nil} {
			if pic != nil {
				os.WriteFile(flow, pic, 0o600)
				gitT(t, dir, "add", "images")
			}
			text += fmt.Sprintf("\n## Part %d\nWhat part %d holds.\n", i+1, i+1)
			commitDesign(t, dir, text, fmt.Sprintf("Change %d", i+1), 10+i)
		}

		r := inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA")
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), " version 1, 1 picture sent") ||
			!strings.Contains(r.stderr, "design.md cites images/gone.png, which is not at images/gone.png, so it is not sent.") ||
			!strings.Contains(r.stderr, "picture_missing: The picture images/gone.png is cited") {
			t.Fatalf("without --history: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		files, texts := importedPictures(t, w, strings.Fields(r.stdout)[0])
		if len(files) != 1 || files[shaHex(b)] == "" || len(texts) != 1 ||
			!strings.Contains(texts[0], "(attachment:"+files[shaHex(b)]+")") || !strings.Contains(texts[0], "(images/gone.png)") {
			t.Errorf("without --history: attachments %v, versions %q", files, texts)
		}

		r = inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA", "--history", "--title", "With history")
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), " version 3, 2 pictures sent") ||
			!strings.Contains(r.stderr, "of design.md cites images/gone.png, which it does not hold, so it is not sent.") {
			t.Fatalf("--history: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		files, texts = importedPictures(t, w, strings.Fields(r.stdout)[0])
		if len(files) != 2 || len(texts) != 3 {
			t.Fatalf("--history: attachments %v, %d versions; want 2 and 3", files, len(texts))
		}
		for i, pic := range [][]byte{a, b, b} {
			if id := files[shaHex(pic)]; id == "" || !strings.Contains(texts[i], "(attachment:"+id+")") {
				t.Errorf("--history: version %d %q; want the attachment of %s", i+1, texts[i], shaHex(pic)[:12])
			}
		}

		big := filepath.Join(dir, "images", "big.png")
		os.WriteFile(big, nil, 0o600)
		if err := os.Truncate(big, api.AttachmentMax+1); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, "big.md"), []byte("# Big\n![big](images/big.png)\n"), 0o600)
		if r = inDir(t, dir, "--config-dir", cfg, "doc", "import", "big.md", "--workspace", "PA"); r.code != 2 ||
			!strings.Contains(r.stderr, "big.md cites images/big.png, which is over the 25 MB a picture holds") {
			t.Errorf("a picture over the limit: exit %d: %s", r.code, r.stderr)
		}
		w.Check(t)
	})
}

// TestDocImportNoPictures (guard attach_scope, core's): from a connection
// without the attach permission, baton doc import of a text that cites a
// picture is refused and names what works: the permission, and
// --no-pictures, which imports the text alone, each link as written, with
// --history too.
func TestDocImportNoPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		cfg := agentConfig(t, w, w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write")))
		dir, _ := gitRepo(t)
		if err := os.MkdirAll(filepath.Join(dir, "images"), 0o700); err != nil {
			t.Fatal(err)
		}
		// Large, so the refusal comes while the form is still being sent, and
		// is what the command prints all the same.
		os.WriteFile(filepath.Join(dir, "images", "flow.png"), bytes.Repeat([]byte("picture "), 1<<20), 0o600)
		gitT(t, dir, "add", "images")
		text := "# Flow\n![flow](images/flow.png)\n"
		commitDesign(t, dir, text, "Change 1", 10)
		commitDesign(t, dir, text+"\n## Part 2\nMore.\n", "Change 2", 11)

		for _, history := range [][]string{nil, {"--history"}} {
			args := append([]string{"--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA"}, history...)
			if r := inDir(t, dir, args...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "scope_missing") ||
				!strings.Contains(r.stderr, "to add attach to connection") || !strings.Contains(r.stderr, "baton doc import --no-pictures") {
				t.Errorf("%v: exit %d: %q %s; want the attach permission and --no-pictures named", history, r.code, r.stdout, r.stderr)
			}
			r := inDir(t, dir, append(args, "--no-pictures")...)
			if want := map[int]string{0: " version 1, 0 pictures sent", 1: " version 2, 0 pictures sent"}[len(history)]; r.code != 0 ||
				!strings.HasSuffix(strings.TrimSpace(r.stdout), want) || !strings.Contains(r.stderr, "picture_missing: The picture images/flow.png is cited") {
				t.Fatalf("%v --no-pictures: exit %d: %q %s; want%s", history, r.code, r.stdout, r.stderr, want)
			}
			files, texts := importedPictures(t, w, strings.Fields(r.stdout)[0])
			if len(files) != 0 || !strings.Contains(texts[len(texts)-1], "](images/flow.png)") {
				t.Errorf("%v --no-pictures: attachments %v, versions %q; want none and the link as written", history, files, texts)
			}
		}
		// A CLI older than the flag has the refusal's other way: the text in
		// baton call's JSON.
		sent, _ := json.Marshal(api.DocImportBody{Title: "Flow", Text: text})
		if r := inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA"); !strings.Contains(r.stderr, "where the CLI lacks that flag, baton call doc.import with title and text as its JSON") {
			t.Errorf("the refusal names no way for a CLI with no --no-pictures: %s", r.stderr)
		}
		if r := inDir(t, dir, "--config-dir", cfg, "call", "doc.import", "ws=PA", "--body", string(sent)); r.code != 0 {
			t.Errorf("baton call doc.import with the text alone: exit %d: %s", r.code, r.stderr)
		}
		w.Check(t)
	})
}

// TestImportPicturesStayInBound (R352): baton doc import reads pictures only
// inside the file's repository, or its folder outside one, through no
// `..`, absolute path or link that leads out of it, and names each picture
// it does not send in plain words; with --history, git reads each commit's
// tree, which follows no link.
func TestImportPicturesStayInBound(t *testing.T) {
	base := t.TempDir()
	secret := []byte("the bytes outside the repository")
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(base, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(base, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("outside/secret.png", secret)
	write("doc/images/ok.png", []byte("ok"))
	link("ok.png", "doc/images/inside.png")
	link("../../outside/secret.png", "doc/images/key.png")
	link(filepath.Join(base, "outside", "secret.png"), "doc/images/abs.png")
	link("../outside", "doc/linked")
	abs := filepath.ToSlash(filepath.Join(base, "outside", "secret.png"))
	cites := []string{"images/ok.png", "images/inside.png", "images/key.png", "images/abs.png", "linked/secret.png",
		"../outside/secret.png", abs, "%2e%2e/outside/secret.png", "https://example.invalid/x.png", "attachment:at_0123456789"}
	text := "# Plan\n"
	for _, c := range cites {
		text += "\n![p](<" + c + ">)\n"
	}
	file, sub := filepath.Join(base, "doc", "design.md"), filepath.Join(base, "doc", "sub", "plan.md")
	write("doc/design.md", []byte(text))
	write("doc/sub/plan.md", []byte("# Sub\n\n![ok](../images/ok.png)\n\n![out](../../outside/secret.png)\n"))
	// escapes is each of design.md's cites that leads out of the bound,
	// named once: %2e%2e/ reads as ../.
	escapes := []string{"images/key.png", "images/abs.png", "linked/secret.png", "../outside/secret.png", abs}

	check := func(what, file string, body *api.DocImportBody, wantSent string, outside []string, others int) {
		t.Helper()
		pics, missing, err := cli.ImportPictures(file, body)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		var sent []string
		for _, p := range pics {
			if bytes.Equal(p.Data, secret) {
				t.Errorf("%s: %s sent the bytes outside the bound", what, p.Path)
			}
			sent = append(sent, p.Path)
		}
		if strings.Join(sent, " ") != wantSent {
			t.Errorf("%s: sent %v, want %q", what, sent, wantSent)
		}
		named := strings.Join(missing, "\n")
		for _, c := range outside {
			if !strings.Contains(named, "cites "+c+", which is outside the repository (or the folder)") {
				t.Errorf("%s: %s is not named as outside:\n%s", what, c, named)
			}
		}
		if len(missing) != len(outside)+others {
			t.Errorf("%s: %d named, want %d:\n%s", what, len(missing), len(outside)+others, named)
		}
	}
	// Outside a repository, the bound is the file's folder.
	check("folder", file, &api.DocImportBody{Text: text}, "images/ok.png images/inside.png", escapes, 0)
	check("folder, sub", sub, &api.DocImportBody{Text: "# Sub\n\n![ok](../images/ok.png)\n\n![out](../../outside/secret.png)\n"},
		"", []string{"../images/ok.png", "../../outside/secret.png"}, 0)

	// In a repository (doc/), the bound is the repository: sub/plan.md's
	// ../images/ok.png is inside it.
	repo := filepath.Join(base, "doc")
	gitT(t, repo, "init", "-q")
	gitT(t, repo, "add", ".")
	gitT(t, repo, "commit", "-q", "-m", "Plan")
	commit := gitT(t, repo, "rev-parse", "HEAD")
	subText := "# Sub\n\n![ok](../images/ok.png)\n\n![out](../../outside/secret.png)\n"
	check("repository", file, &api.DocImportBody{Text: text}, "images/ok.png images/inside.png", escapes, 0)
	check("repository, sub", sub, &api.DocImportBody{Text: subText}, "../images/ok.png", []string{"../../outside/secret.png"}, 0)
	// Through a link from outside the repository (door, to doc/sub), ../
	// reads inside the repository, through the root, never beside the link.
	write("images/ok.png", secret)
	link(filepath.Join("doc", "sub"), "door")
	check("repository, through a link", filepath.Join(base, "door", "plan.md"), &api.DocImportBody{Text: subText},
		"../images/ok.png", []string{"../../outside/secret.png"}, 0)
	subBody := &api.DocImportBody{Text: subText, RepoPath: "sub/plan.md", History: []api.DocImportCommit{{Commit: commit, Text: subText}}}
	check("--history, sub", sub, subBody, "../images/ok.png", []string{"../../outside/secret.png"}, 0)
	if subBody.History[0].Pictures["../images/ok.png"] != shaHex([]byte("ok")) {
		t.Errorf("--history, sub: pictures %v", subBody.History[0].Pictures)
	}
	// --history reads each link as its blob, the link's text, and no
	// folder through a link (linked/secret.png: not held).
	pics, missing, err := cli.ImportPictures(file, &api.DocImportBody{Text: text, RepoPath: "design.md",
		History: []api.DocImportCommit{{Commit: commit, Text: text}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pics {
		if bytes.Equal(p.Data, secret) || p.Path == "linked/secret.png" || strings.Contains(p.Path, "outside") {
			t.Errorf("--history sent %s (%q)", p.Path, p.Data)
		}
	}
	for _, c := range []string{"../outside/secret.png", abs} {
		if !strings.Contains(strings.Join(missing, "\n"), "cites "+c+", which is outside the repository (or the folder)") {
			t.Errorf("--history: %s is not named as outside:\n%s", c, strings.Join(missing, "\n"))
		}
	}
}

// TestImportPicturesAtMost100 (R352): baton doc import refuses a text citing
// more than the 100 pictures an import sends, before it sends any.
func TestImportPicturesAtMost100(t *testing.T) {
	dir := t.TempDir()
	text := "# Many\n"
	for i := 0; i < 101; i++ {
		name := fmt.Sprintf("p%03d.png", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		text += "\n![p](" + name + ")\n"
	}
	file := filepath.Join(dir, "many.md")
	_, _, err := cli.ImportPictures(file, &api.DocImportBody{Text: text})
	if err == nil || !strings.Contains(err.Error(), "the 100 pictures an import sends") {
		t.Errorf("101 pictures: %v; want a refusal naming the 100", err)
	}
	if _, _, err := cli.ImportPictures(file, &api.DocImportBody{Text: strings.SplitAfter(text, "p099.png)\n")[0]}); err != nil {
		t.Errorf("100 pictures: %v", err)
	}
}

// TestDocImportLatePicture (R352): with --history, a commit that cites a
// picture it does not hold yet names none, so the import goes ahead though
// the picture changes later: that version's link stays as written, with
// picture_missing, and each later version cites its own content.
func TestDocImportLatePicture(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		cfg := agentConfig(t, w, agent)
		dir, _ := gitRepo(t)
		a, b := colorPNG(t, color.RGBA{10, 160, 10, 255}), colorPNG(t, color.RGBA{160, 10, 160, 255})
		flow := filepath.Join(dir, "images", "flow.png")
		if err := os.MkdirAll(filepath.Dir(flow), 0o700); err != nil {
			t.Fatal(err)
		}
		text := "# Flow\n![flow](images/flow.png)\n"
		for i, pic := range [][]byte{nil, a, b} {
			if pic != nil {
				os.WriteFile(flow, pic, 0o600)
				gitT(t, dir, "add", "images")
			}
			text += fmt.Sprintf("\n## Part %d\nWhat part %d holds.\n", i+1, i+1)
			commitDesign(t, dir, text, fmt.Sprintf("Change %d", i+1), 10+i)
		}
		r := inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA", "--history")
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), " version 3, 2 pictures sent") ||
			!strings.Contains(r.stderr, "of design.md cites images/flow.png, which it does not hold, so it is not sent.") ||
			!strings.Contains(r.stderr, "picture_missing: ") {
			t.Fatalf("exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		files, texts := importedPictures(t, w, strings.Fields(r.stdout)[0])
		if len(files) != 2 || len(texts) != 3 || !strings.Contains(texts[0], "](images/flow.png)") ||
			!strings.Contains(texts[1], "(attachment:"+files[shaHex(a)]+")") || !strings.Contains(texts[2], "(attachment:"+files[shaHex(b)]+")") {
			t.Errorf("attachments %v, versions %q", files, texts)
		}
		w.Check(t)
	})
}

func colorPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// importedPictures is a document's attachments, each id by its content's
// SHA-256, and its versions' texts, oldest first.
func importedPictures(t *testing.T, w *apitest.World, doc string) (map[string]string, []string) {
	t.Helper()
	number := strings.TrimPrefix(doc, "PA-")
	files := map[string]string{}
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT a.id, a.blob_sha256 FROM attachment a
		JOIN ticket k ON k.id = a.ticket_id WHERE k.number = ?`, number)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, sha string
		if err := rows.Scan(&id, &sha); err != nil {
			t.Fatal(err)
		}
		files[sha] = id
	}
	rows.Close()
	var texts []string
	rows, err = w.Store().R.QueryContext(context.Background(), `SELECT v.text FROM document_version v
		JOIN ticket k ON k.id = v.ticket_id WHERE k.number = ? ORDER BY v.number`, number)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			t.Fatal(err)
		}
		texts = append(texts, text)
	}
	return files, texts
}

// TestImportAfterMerge: a file last changed by a merge's conflict
// resolution imports with --history, and HEAD, the merge, is its last
// version, though git log --follow lists no merge (R340).
func TestImportAfterMerge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		cfg := agentConfig(t, w, agent)
		dir, _ := gitRepo(t, "# Guest checkout\nWhy a guest pays without an account.\n")
		gitT(t, dir, "checkout", "-q", "-b", "side")
		commitDesign(t, dir, "# Guest checkout\nWhy a guest pays by card.\n", "Pay by card", 11)
		gitT(t, dir, "checkout", "-q", "-")
		commitDesign(t, dir, "# Guest checkout\nWhy a guest pays in cash.\n", "Pay in cash", 12)
		if out, err := gitCmd(dir, "merge", "-q", "side").CombinedOutput(); err == nil {
			t.Fatalf("the merge did not conflict: %s", out)
		}
		commitDesign(t, dir, "# Guest checkout\nWhy a guest pays by card or in cash.\n", "Merge side", 13)
		merge := gitT(t, dir, "rev-parse", "--short=7", "HEAD")

		r := inDir(t, dir, "--config-dir", cfg, "--json=false", "doc", "import", "design.md", "--workspace", "PA", "--history")
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), " version 4, 0 pictures sent") {
			t.Fatalf("exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		var h api.DocHistoryOut
		w.Lead().Call("doc.history", apitest.P{"ws": apitest.PA, "doc": strings.Fields(r.stdout)[0]}, nil).WantSuccess(t).JSON(t, &h)
		if v := h.Versions[0]; v.ImportCommit != merge || v.Note != "dev-1, 2026-10-13, commit "+merge+": Merge side" {
			t.Errorf("version %d: commit %q, note %q; want the merge, %s", v.Number, v.ImportCommit, v.Note, merge)
		}
		w.Check(t)
	})
}

// TestImportCommitsCountedFirst: a file of 201 commits is refused before
// any commit's text is read, so baton doc import runs no git show (R340).
func TestImportCommitsCountedFirst(t *testing.T) {
	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	var s strings.Builder
	text := "# Guest checkout\n"
	for i := 1; i <= 201; i++ {
		text += fmt.Sprintf("Step %d.\n", i)
		msg := fmt.Sprintf("Change %d", i)
		fmt.Fprintf(&s, "commit refs/heads/main\ncommitter dev-1 <dev> %d +0000\ndata %d\n%s\nM 100644 inline design.md\ndata %d\n%s\n",
			1760000000+60*i, len(msg), msg, len(text), text)
	}
	cmd := gitCmd(dir, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(s.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v: %s", err, out)
	}
	gitT(t, dir, "reset", "-q", "--hard")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)

	r := inDir(t, dir, "--config-dir", t.TempDir(), "doc", "import", "design.md", "--workspace", "PA", "--history")
	if r.code != 2 || !strings.Contains(r.stderr, "has 201 commits, over the 200 an import brings") {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
	got, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(got), "built-in: git show "); n != 0 {
		t.Errorf("git show ran %d times before the refusal", n)
	}
}

// TestImportHistoryLinted (appendix A6, doc_import_lint): a commit whose
// text names a local path refuses the import with the commit and the line,
// and nothing is stored; the file without its history imports.
func TestImportHistoryLinted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		cfg := agentConfig(t, w, agent)
		local := "/" + strings.Join([]string{"home", "dev", "notes", "plan.md"}, "/")
		texts := designTexts(4)
		texts[2] = strings.Replace(texts[2], "What part 3 holds.", "What part 3 holds, from "+local+".", 1)
		dir, shas := gitRepo(t, texts...)

		r := inDir(t, dir, "--config-dir", cfg, "doc", "import", "design.md", "--workspace", "PA", "--history")
		if want := "design.md at commit " + shas[2] + ", line 8: "; r.code != 5 || !strings.Contains(r.stderr, want) {
			t.Errorf("a commit naming a local path: exit %d: %s; want exit 5 naming %q", r.code, r.stderr, want)
		}
		var l api.DocListOut
		w.Lead().Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		if len(l.Docs) != 0 {
			t.Errorf("a refused import stored %+v", l.Docs)
		}
		if r = inDir(t, dir, "--config-dir", cfg, "doc", "import", "design.md", "--workspace", "PA"); r.code != 0 {
			t.Errorf("without its history: exit %d: %s", r.code, r.stderr)
		}
		w.Check(t)
	})
}

// TestImportServerLintNamed (doc_import_lint): a commit's text that Baton's
// default rules pass but the workspace's own rule matches is refused by the
// server on history[i].text, and baton doc import names that commit and
// the line; nothing is stored.
func TestImportServerLintNamed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		cfg := agentConfig(t, w, agent)
		w.Lead().Call("lint_rule.add", apitest.P{"ws": apitest.PA}, map[string]any{"rule": "codename", "kind": "literal", "pattern": "bluefinch",
			"reason": "Codenames stay out of documents."}).WantStatus(t, http.StatusCreated)
		texts := designTexts(4)
		texts[1] = strings.Replace(texts[1], "What part 2 holds.", "What part 2 holds, for bluefinch.", 1)
		dir, shas := gitRepo(t, texts...)

		r := inDir(t, dir, "--config-dir", cfg, "doc", "import", "design.md", "--workspace", "PA", "--history")
		if want := "design.md at commit " + shas[1] + ", line 5: codename"; r.code != 5 || !strings.Contains(r.stderr, want) {
			t.Errorf("the workspace's rule on commit 2: exit %d: %s; want exit 5 naming %q", r.code, r.stderr, want)
		}
		var l api.DocListOut
		w.Lead().Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		if len(l.Docs) != 0 {
			t.Errorf("a refused import stored %+v", l.Docs)
		}
		w.Check(t)
	})
}

// TestImportLintedBeforeSent (doc_import_lint): baton doc import lints each
// version before it sends anything, so a history too large to send still
// names the commit and line the lint matched, which the server, never
// seeing it, could not.
func TestImportLintedBeforeSent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		cfg := agentConfig(t, w, w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write")))
		local := "/" + strings.Join([]string{"home", "dev", "notes", "plan.md"}, "/")
		filler := strings.Repeat("What the part holds.\n", 11000)
		var texts []string
		for i := 1; i <= 5; i++ {
			texts = append(texts, fmt.Sprintf("# Guest checkout\n%sChange %d.\n", filler, i))
		}
		texts[1] = "# Guest checkout\nFrom " + local + ".\n" + filler + "Change 2.\n"
		dir, shas := gitRepo(t, texts...)
		r := inDir(t, dir, "--config-dir", cfg, "doc", "import", "design.md", "--workspace", "PA", "--history")
		if want := "design.md at commit " + shas[1] + ", line 2: "; r.code != 5 || !strings.Contains(r.stderr, want) {
			t.Errorf("a history over 1 MB, commit 2 naming a local path: exit %d: %s; want exit 5 naming %q", r.code, r.stderr, want)
		}
	})
}
