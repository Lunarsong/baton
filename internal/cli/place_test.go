package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/cli"
)

// placeAfter is the saved place of key in cfg's file, with its mark.
func placeAfter(t *testing.T, cfg, file, key string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, file))
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]struct{ After, Mark string }
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(all[key].After+" "+all[key].Mark, " ")
}

// TestWaitPlaceCut (BAT-285): baton wait whose place is not in the server's
// history says so once with exit 2, keeps the other workspaces' places, and
// goes on from the head the next time. Its event.read modes send the mark
// beside the number, and keep it beside the number in the file, where an
// older baton reads the number alone.
func TestWaitPlaceCut(t *testing.T) {
	for _, tc := range []struct{ mode, key, saved, sent, answer, next string }{
		{"--all", "all", `"after":"PA:40-0badc0de,PB:7-1a2b3c4d"`, "PA:40-0badc0de,PB:7-1a2b3c4d ",
			`{"epoch":"restarted-1","events":[],"next_after":"PA:30-5e6f7a8b,PB:7-1a2b3c4d","has_more":false,"restarted":["PA"]}`, "PA:30-5e6f7a8b,PB:7-1a2b3c4d"},
		{"--ticket=PA-7", "ticket PA-7", `"after":"PA:40","mark":"0badc0de"`, "40 0badc0de",
			`{"epoch":"restarted-1","events":[],"next_after":30,"next_mark":"5e6f7a8b","has_more":false,"head_seq":30,"restarted":true}`, "PA:30 5e6f7a8b"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
				if q := r.URL.Query(); q.Get("after")+" "+q.Get("mark") != tc.sent {
					return false
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.answer)
				return true
			}
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), fmt.Sprintf(`{%q:{"server":%q,"epoch":"ep1",%s,"used":1}}`, tc.key, f.URL, tc.saved))
			r := run(t, "--config-dir", cfg, "wait", tc.mode, "--timeout", "3s")
			if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "put back from an older backup: this wait's place in PA") || !strings.Contains(r.stderr, "read what you owe with baton") {
				t.Errorf("exit %d: %s", r.code, r.stderr)
			}
			if got := placeAfter(t, cfg, "wait-cursors.json", tc.key); got != tc.next {
				t.Errorf("the place after it is %q; want %q", got, tc.next)
			}
			if r := run(t, "--config-dir", cfg, "wait", tc.mode, "--timeout", "1s"); r.code != cli.ExitNothing {
				t.Errorf("the next wait: exit %d: %s", r.code, r.stderr)
			}
		})
	}
}

// TestWaitOlderServer (BAT-285): a server that takes no marks refuses a
// place that has them; baton wait asks again with the numbers alone, once.
func TestWaitOlderServer(t *testing.T) {
	for _, tc := range []struct{ mode, key, saved, bare string }{
		{"--all", "all", `"after":"PA:40-0badc0de,PB:7-1a2b3c4d"`, "PA:40,PB:7"},
		{"--ticket=PA-7", "ticket PA-7", `"after":"PA:40","mark":"0badc0de"`, "40"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
				q := r.URL.Query()
				if !strings.Contains(q.Get("after"), "-") && !q.Has("mark") {
					return false
				}
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"status":400,"code":"validation_failed","field":"after","detail":"The request does not match the operation's schema.","fix":"Correct after and resend.","retryable":false}`)
				return true
			}
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), fmt.Sprintf(`{%q:{"server":%q,"epoch":"ep1",%s,"used":1}}`, tc.key, f.URL, tc.saved))
			if r := run(t, "--config-dir", cfg, "wait", tc.mode, "--timeout", "2s"); r.code != cli.ExitNothing {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			if len(f.calls) < 2 || f.calls[1].query.Get("after") != tc.bare || f.calls[1].query.Has("mark") {
				t.Errorf("the calls: %+v; want the second after=%s with no mark", f.calls, tc.bare)
			}
			if got := placeAfter(t, cfg, "wait-cursors.json", tc.key); got == "" || strings.Contains(got, "-") || strings.Contains(got, " ") {
				t.Errorf("the place kept is %q; want one with no mark", got)
			}
		})
	}
}

// TestWaitRefusedPlace (BAT-285): a server that knows neither marks nor
// restarted refuses a saved place past its head. baton wait says so once
// with exit 2 and removes the place, and the next wait starts at the head.
func TestWaitRefusedPlace(t *testing.T) {
	for _, tc := range []struct{ mode, key, saved string }{
		{"--all", "all", `"after":"PA:90-0badc0de,PB:7-1a2b3c4d"`},
		{"--ticket=PA-7", "ticket PA-7", `"after":"PA:90","mark":"0badc0de"`},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
				q := r.URL.Query()
				if !strings.Contains(q.Get("after"), "90") && !q.Has("mark") {
					return false
				}
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"status":400,"code":"validation_failed","field":"after","detail":"after names PA:90, beyond PA's latest sequence number, 40.","fix":"Correct after and resend.","retryable":false}`)
				return true
			}
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), fmt.Sprintf(`{%q:{"server":%q,"epoch":"ep1",%s,"used":1}}`, tc.key, f.URL, tc.saved))
			r := run(t, "--config-dir", cfg, "wait", tc.mode, "--timeout", "3s")
			if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "put back from an older backup") || !strings.Contains(r.stderr, "read what you owe with baton") {
				t.Errorf("exit %d: %s", r.code, r.stderr)
			}
			if got := placeAfter(t, cfg, "wait-cursors.json", tc.key); got != "" {
				t.Errorf("the place refused is kept: %q", got)
			}
			if r := run(t, "--config-dir", cfg, "wait", tc.mode, "--timeout", "1s"); r.code != cli.ExitNothing || !strings.Contains(r.stderr, "head") {
				t.Errorf("the next wait: exit %d: %s", r.code, r.stderr)
			}
		})
	}
}

// TestListenPlaceCut (BAT-285): the listener writes a gap line naming the
// workspace whose place the server's history does not hold, and goes on.
func TestListenPlaceCut(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 2)}
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg)...)
	until(t, "event 2 in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) == 2 })
	f.mu.Lock()
	f.cut = true
	f.mu.Unlock()
	until(t, "a gap line after event 2", func() bool {
		ls := inboxLines(t, cfg, "listen")
		return len(ls) == 3 && ls[2]["kind"] == "gap" && strings.Contains(fmt.Sprint(ls[2]["line"]), "events of PA before this line")
	})
	l.end(t)
}

// TestNeedsOlderServer (BAT-285): baton needs, too, asks a server that takes
// no marks again with the numbers alone.
func TestNeedsOlderServer(t *testing.T) {
	var asked []string
	f := newNeedsFake(t, func(w http.ResponseWriter, q url.Values, _ int) {
		asked = append(asked, q.Get("since"))
		if strings.Contains(q.Get("since"), "-") {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"status":400,"code":"validation_failed","field":"since","detail":"The request does not match the operation's schema.","fix":"Correct since and resend.","retryable":false}`)
			return
		}
		writeWaitJSON(w, http.StatusOK, map[string]any{"counts": map[string]any{"total": 0}, "sections": []any{}, "epoch": "ep1", "next_since": "PA:41"})
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	run(t, "--config-dir", cfg, "needs")
	file := filepath.Join(cfg, "needs-cursors.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, file, strings.Replace(string(b), "PA:41", "PA:40-0badc0de", 1))
	asked = nil
	if r := run(t, "--config-dir", cfg, "needs"); r.code != cli.ExitNothing || fmt.Sprint(asked) != "[PA:40-0badc0de PA:40]" || needsPlace(t, cfg, "needs") != "ep1 PA:41" {
		t.Errorf("exit %d, asked %v, place %q: %s", r.code, asked, needsPlace(t, cfg, "needs"), r.stderr)
	}
}
