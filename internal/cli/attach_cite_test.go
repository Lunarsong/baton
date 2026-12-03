package cli_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAttachCite (R223.1): baton attach prints the line that cites the
// file, ![name](attachment:at_…), under its acknowledgement; --caption sets
// the words, escaped so the line stays one image; its JSON, the default off
// a terminal, carries the same line as cite beside the server's reply.
func TestAttachCite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "attach:cite:1", "title": "Arcs page"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		pa := created.Ticket.Key
		cfg := agentConfig(t, w, impl)
		work := t.TempDir()
		os.WriteFile(filepath.Join(work, "a-desktop.png"), smallPNG(t), 0o600)

		r := inDir(t, work, "--config-dir", cfg, "--json=false", "attach", pa, "a-desktop.png")
		lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
		if r.code != 0 || len(lines) != 2 {
			t.Fatalf("exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		id, _, _ := strings.Cut(lines[0], " ")
		if want := "![a-desktop.png](attachment:" + id + ")"; !strings.HasPrefix(id, "at_") || lines[1] != want {
			t.Errorf("the cite line %q; want %q", lines[1], want)
		}

		r = inDir(t, work, "--config-dir", cfg, "--json=false", "attach", pa, "a-desktop.png", "--caption", "  The arcs page [draft]\non a desktop ")
		if want := `![The arcs page \[draft\] on a desktop](attachment:` + id + ")"; r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), "\n"+want) {
			t.Errorf("with --caption: exit %d: %q; want its last line %q", r.code, r.stdout, want)
		}

		// Off a terminal, JSON is the default.
		r = inDir(t, work, "--config-dir", cfg, "attach", pa, "a-desktop.png", "--caption", "On a desktop")
		var out struct {
			api.AttachmentUploadOut
			Cite string `json:"cite"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || r.code != 0 {
			t.Fatalf("--json: exit %d: %s: %v", r.code, r.stdout, err)
		}
		if out.Attachment.ID != id || out.Cite != "![On a desktop](attachment:"+id+")" {
			t.Errorf("--json: %s", r.stdout)
		}
	})
}

// TestAttachScopeMissingAsk (R228): at a terminal (--json=false), an
// upload refused scope_missing prints the detail, the fix and the sentence
// for the agent to ask its person, as its JSON carries them.
func TestAttachScopeMissingAsk(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		var created api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "attach:ask:1", "title": "Arcs page"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		cfg := agentConfig(t, w, impl)
		work := t.TempDir()
		os.WriteFile(filepath.Join(work, "a-desktop.png"), smallPNG(t), 0o600)

		r := inDir(t, work, "--config-dir", cfg, "--json=false", "attach", created.Ticket.Key, "a-desktop.png")
		if r.code == 0 || !strings.Contains(r.stderr, "scope_missing") || !strings.Contains(r.stderr, "Fix: Ask ") ||
			!strings.Contains(r.stderr, "Ask: Please add the attach permission to my Baton connection") {
			t.Errorf("exit %d: %q; want scope_missing with its fix and its ask", r.code, r.stderr)
		}
	})
}
