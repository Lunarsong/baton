package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWaitSaysWhy (hotfix-batch-7b's review round 1): baton wait
// --addressed-to-me says why each event woke it, as "why" in its JSON: a
// question to the agent, an answer to the agent's question, a mention of
// it, a reply to its entry (BAT-78) and its assignment to a ticket, each wake resuming the last's cursor.
func TestWaitSaysWhy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		lead := w.Lead()
		cfg := agentConfig(t, w, impl)
		n := 0
		idem := func() string { n++; return fmt.Sprintf("why:%d", n) }
		create := func(assignees []string) string {
			var out struct {
				Ticket struct {
					Key string `json:"key"`
				} `json:"ticket"`
			}
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": idem(), "title": "Refund rows in the October export",
				"type": "task", "priority": "normal", "assignees": assignees}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		appendAs := func(c *apitest.Client, key string, b map[string]any) string {
			b["idempotency_key"] = idem()
			var out struct {
				Entry struct {
					ID string `json:"id"`
				} `json:"entry"`
			}
			c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		// woke runs the next wait and returns the why of each event it printed.
		woke := func(what string) []string {
			t.Helper()
			r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s")
			if r.code != 0 {
				t.Fatalf("%s: exit %d: %s", what, r.code, r.stderr)
			}
			var whys []string
			for _, line := range strings.Split(strings.TrimSpace(r.stdout), "\n") {
				var e struct {
					Type string `json:"type"`
					Why  string `json:"why"`
				}
				if err := json.Unmarshal([]byte(line), &e); err != nil {
					t.Fatalf("%s: line %q: %v", what, line, err)
				}
				whys = append(whys, e.Type+": "+e.Why)
			}
			return whys
		}
		want := func(what string, got []string, line string) {
			t.Helper()
			if len(got) != 1 || got[0] != line {
				t.Fatalf("%s: woke on %q; want [%q]", what, got, line)
			}
		}
		if r := run(t, "--config-dir", cfg, "wait", "--timeout", "1s"); r.code != cli.ExitNothing {
			t.Fatalf("the first wait: exit %d: %s", r.code, r.stderr)
		}

		key := create(nil)
		appendAs(lead, key, map[string]any{"type": "question", "body": "Do refunds count in October's total?", "fields": map[string]any{"addressee": "impl-1"}})
		want("a question", woke("a question"), "entry.appended: a question to you")

		q := appendAs(impl, key, map[string]any{"type": "question", "body": "Is a partial refund a row of its own?", "fields": map[string]any{"addressee": "lead"}})
		appendAs(lead, key, map[string]any{"type": "answer", "body": "Yes: each refund is a row.", "fields": map[string]any{"target": q}})
		want("an answer", woke("an answer"), "entry.appended: an answer")

		appendAs(lead, key, map[string]any{"type": "note", "body": "@impl-1, the export runs tonight."})
		want("a mention", woke("a mention"), "entry.appended: a mention")
		mine := appendAs(impl, key, map[string]any{"type": "note", "body": "Both files are in."})
		appendAs(lead, key, map[string]any{"type": "note", "body": "Thanks.", "fields": map[string]any{"target": mine}})
		want("a reply that names nobody", woke("a reply that names nobody"), "entry.appended: a reply to you")
		appendAs(lead, key, map[string]any{"type": "note", "body": "@impl-1 the refunds too?", "fields": map[string]any{"target": mine}})
		want("a reply that mentions too", woke("a reply that mentions too"), "entry.appended: a reply to you")

		create([]string{"impl-1"})
		want("an assignment", woke("an assignment"), "ticket.created: an assignment")
	})
}

// TestWaitWhyREADME: the README says, as wait's help does, that each line
// says why it woke with --addressed-to-me.
func TestWaitWhyREADME(t *testing.T) {
	if r := run(t, "wait", "--help"); !strings.Contains(r.stdout, "With --addressed-to-me each line says why\nit woke") {
		t.Fatalf("wait's help does not say each line says why it woke with --addressed-to-me:\n%s", r.stdout)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.Contains(line, "says why it woke (in JSON, `why`)") {
			continue
		}
		n++
		if !strings.HasPrefix(line, "With `--addressed-to-me`, each line it prints says why it woke") {
			t.Errorf("README.md's why sentence does not say it applies with --addressed-to-me: %q", line)
		}
	}
	if n != 1 {
		t.Fatalf("README.md has %d why sentences; want 1", n)
	}
}
