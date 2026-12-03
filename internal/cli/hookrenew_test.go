package cli_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
)

// TestHookRenews (BAT-247): after a tool call, the PostToolUse hook renews
// the claims the agent's own session holds, read with ticket.list
// claimed_by=me, at most once a minute by its stamp in the inbox folder,
// a subagent's tool call too; it prints nothing, and a failing server
// fails nothing. The other hooks renew nothing. Guard hook_renews.
func TestHookRenews(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	fail := false
	f.answer = func(w http.ResponseWriter, r seen) {
		switch {
		case fail:
			writeProblem(w, 500, map[string]any{"code": "internal"})
		case r.Method == http.MethodGet && r.Path == "/v1/workspaces/PA/tickets" && r.Query.Get("claimed_by") == "me":
			writeJSON(w, 200, api.TicketListOut{Tickets: []api.TicketRow{{Key: "PA-7", Holder: "me"}, {Key: "PA-8", Holder: "other"}}, Total: 2})
		case r.Method == http.MethodPost && r.Path == "/v1/claims/renew":
			writeJSON(w, 200, api.ClaimRenewOut{Renewed: []string{"PA-7"}})
		default:
			writeProblem(w, 404, map[string]any{"code": "not_found"})
		}
	}
	renewals := func() []string {
		var out []string
		for _, r := range f.requests() {
			if r.Path == "/v1/claims/renew" {
				var b api.ClaimRenewBody
				_ = json.Unmarshal(r.Body, &b)
				out = append(out, strings.Join(b.Tickets, ","))
			}
		}
		return out
	}
	hook := func(event, stdin string) {
		t.Helper()
		r := runIn(t, strings.NewReader(stdin), "--config-dir", cfg, "inbox", "read", "--hook", event, "--reader", "claude-code")
		if r.code != 0 || r.stdout != "" {
			t.Fatalf("%s: exit %d, %q", event, r.code, r.stdout)
		}
	}
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "Stop"} {
		hook(event, "{}")
	}
	if got := renewals(); len(got) != 0 {
		t.Fatalf("hooks other than PostToolUse renewed: %v", got)
	}
	hook("PostToolUse", "{}")
	if got := renewals(); len(got) != 1 || got[0] != "PA-7" {
		t.Fatalf("the first tool call's renewals: %v, want PA-7 once", got)
	}
	hook("PostToolUse", `{"agent_id":"sub-1"}`)
	if got := renewals(); len(got) != 1 {
		t.Fatalf("a second tool call within the minute renewed again: %v", got)
	}
	stamp := filepath.Join(cfg, "inbox", "session.renewed")
	ago := time.Now().Add(-61 * time.Second)
	if err := os.Chtimes(stamp, ago, ago); err != nil {
		t.Fatal(err)
	}
	hook("PostToolUse", `{"agent_id":"sub-1"}`)
	if got := renewals(); len(got) != 2 {
		t.Fatalf("a subagent's tool call a minute on: renewals %v, want a second", got)
	}
	fail = true
	if err := os.Chtimes(stamp, ago, ago); err != nil {
		t.Fatal(err)
	}
	hook("PostToolUse", "{}")
}
