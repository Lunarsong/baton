package cli_test

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestImportAgainAnswersTheFirst: baton doc import run again, as after an
// answer a proxy did not wait for, makes no second document, with no --key
// given; one that sends anything else, a changed picture alone, or a new
// --key, is an import of its own.
func TestImportAgainAnswersTheFirst(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		cfg := agentConfig(t, w, w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach")))
		dir := t.TempDir()
		put := func(name string, b []byte) {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		put("flow.md", []byte("# Flow\n\n![flow](flow.png)\n"))
		put("flow.png", colorPNG(t, color.RGBA{10, 160, 10, 255}))
		run := func(more ...string) string {
			t.Helper()
			r := inDir(t, dir, append([]string{"--config-dir", cfg, "--json=false", "doc", "import", "flow.md", "--workspace", "PA"}, more...)...)
			if r.code != 0 {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			return r.stdout
		}
		first := run()
		doc, _, ok := strings.Cut(first, " version 1, 1 picture sent\n")
		if !ok {
			t.Fatalf("the first import printed %q", first)
		}
		already := doc + " version 1, already imported with this key: nothing new was stored\n"
		if again := run(); again != already {
			t.Errorf("the same import again answered %q, want %q", again, already)
		}
		if other := run("--key", "import:again"); other == first {
			t.Errorf("a new --key answered the first import, %q", other)
		}
		put("flow.png", colorPNG(t, color.RGBA{160, 10, 160, 255}))
		if other := run(); other == first {
			t.Errorf("an import whose picture changed answered the first, %q", other)
		}
		// Under a key already used, the changed picture is not stored, and the
		// line does not say that it was sent.
		mine := run("--key", "import:mine")
		put("flow.png", colorPNG(t, color.RGBA{10, 10, 160, 255}))
		if other := run("--key", "import:mine"); strings.Contains(other, "sent") || strings.Fields(other)[0] != strings.Fields(mine)[0] {
			t.Errorf("another picture under a used key printed %q, the first %q", other, mine)
		}
	})
}
