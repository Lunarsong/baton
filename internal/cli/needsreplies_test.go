package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNeedsReplies (BAT-240): a note on the ticket of the agent's own open
// question, which no event tells it of, is printed once under Your open
// questions, with the command that reads it, on the sixth question as on
// the first; a newer one is printed again; the answer is news alone; and
// with nothing new there, the part is absent and the exit is 8. Guard
// cli_needs_replies.
func TestNeedsReplies(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		cfg := agentConfig(t, w, impl)
		write := func(c *apitest.Client, key string, body map[string]any) string {
			t.Helper()
			var e api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, body).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		var keys, asked []string
		for i := range 6 {
			var made api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": fmt.Sprintf("Export part %d", i+1),
				"summary": map[string]any{"goal": "The export runs each night."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
			keys = append(keys, made.Ticket.Key)
			asked = append(asked, write(impl, made.Ticket.Key, map[string]any{"type": "question", "body": fmt.Sprintf("Which orders go in part %d?", i+1),
				"fields": map[string]any{"addressee": "lead"}, "idempotency_key": fmt.Sprintf("q%d", i)}))
		}
		needs := func() result { t.Helper(); return run(t, "--config-dir", cfg, "needs") }
		quiet := func(when string) {
			t.Helper()
			if r := needs(); r.code != cli.ExitNothing || r.stdout != "" {
				t.Fatalf("%s: exit %d\n%s%s", when, r.code, r.stdout, r.stderr)
			}
		}
		quiet("open questions with no reply")
		for i, key := range keys {
			note := write(lead, key, map[string]any{"type": "note", "body": "I ask the shop first."})
			want := fmt.Sprintf("Your open questions (1 new)\n  %s  lead replied: I ask the shop first. (you asked: Which orders go in part %d?)\n", key, i+1) +
				strings.Repeat(" ", len(key)+4) + "baton call entry.get key=" + key + " id=" + note + "\n"
			r := needs()
			if r.code != 0 || r.stdout != want {
				t.Fatalf("a note on question %d: exit %d, printed\n%s%s\nwant\n%s", i+1, r.code, r.stdout, r.stderr, want)
			}
			for _, args := range printed(t, r.stdout) {
				if got := run(t, append([]string{"--config-dir", cfg}, args...)...); got.code != 0 {
					t.Errorf("%q: exit %d %s", args, got.code, got.stderr)
				}
			}
			quiet("the note shown")
		}
		write(lead, keys[0], map[string]any{"type": "note", "body": "Tomorrow."})
		if r := needs(); !strings.Contains(r.stdout, "lead replied: Tomorrow.") || strings.Contains(r.stdout, "I ask the shop") {
			t.Errorf("a second note: exit %d\n%s", r.code, r.stdout)
		}
		// A note of before its question's correction says to which words it was given (BAT-326).
		write(lead, keys[0], map[string]any{"type": "note", "body": "Paid ones."})
		write(lead, keys[0], map[string]any{"type": "correction", "body": "Which orders go in the first part?", "fields": map[string]any{"target": asked[0]}})
		if r, want := needs(), `lead replied: Paid ones. (given to your question's earlier words: "Which orders go in part 1?") (you asked: Which orders go in the first part?)`; !strings.Contains(r.stdout, want) {
			t.Errorf("a note, then the question corrected: exit %d\n%s\nwant %s", r.code, r.stdout, want)
		}
		// --json prints the answer, which lists five of the six: the sixth's
		// reply is still new to the next run.
		for _, key := range keys {
			write(lead, key, map[string]any{"type": "note", "body": "Soon."})
		}
		var listed api.NeedsGetOut
		if r := run(t, "--config-dir", cfg, "needs", "--json"); json.Unmarshal([]byte(r.stdout), &listed) != nil || r.code != 0 {
			t.Fatalf("--json: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		left := slices.Clone(keys)
		for _, s := range listed.Sections {
			for _, a := range s.Asked {
				left = slices.DeleteFunc(left, func(k string) bool { return k == a.Ticket })
			}
		}
		if r := needs(); len(left) != 1 || !strings.HasPrefix(r.stdout, "Your open questions (1 new)\n  "+left[0]+"  lead replied: Soon.") {
			t.Errorf("past --json, which left out %v: exit %d\n%s%s", left, r.code, r.stdout, r.stderr)
		}
		// What --json does not list stays seen, once it was shown.
		if r := run(t, "--config-dir", cfg, "needs", "--json"); r.code != cli.ExitNothing {
			t.Fatalf("--json again: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		quiet("all shown, then --json")
		write(lead, keys[1], map[string]any{"type": "answer", "body": "Paid ones.", "fields": map[string]any{"target": asked[1]}})
		if r := needs(); !strings.HasPrefix(r.stdout, "News (1)\n") || strings.Contains(r.stdout, "Your open questions") {
			t.Errorf("an answer: exit %d\n%s", r.code, r.stdout)
		}
		quiet("the answer shown")
	})
}
