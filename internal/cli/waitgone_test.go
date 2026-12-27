package cli_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// loseWorkspace are the ways an agent in PA and PB loses PB.
var loseWorkspace = map[string]func(t *testing.T, w *apitest.World, a *apitest.Client){
	"archived": func(t *testing.T, w *apitest.World, _ *apitest.Client) {
		w.Lead().Call("workspace.archive", apitest.P{"ws": apitest.PB}, map[string]any{}).WantStatus(t, http.StatusOK)
	},
	"taken out": func(t *testing.T, w *apitest.World, a *apitest.Client) {
		var ml api.MemberListOut
		w.Lead().Call("member.list", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		for _, m := range ml.Members {
			if m.Handle == a.Handle {
				w.Lead().Call("member.remove", apitest.P{"ws": apitest.PB, "handle": a.Handle}, map[string]any{"expected_version": m.Version}).WantStatus(t, http.StatusOK)
			}
		}
	},
	// An admin of PB alone revokes the connection there: it keeps PA.
	"connection limited": func(t *testing.T, w *apitest.World, a *apitest.Client) {
		w.Human("ann", apitest.Admin, apitest.PB).Call("connection.revoke", apitest.P{"handle": a.Handle, "id": a.ConnectionID}, map[string]any{"reason": "Leaving PB"}).WantStatus(t, http.StatusOK)
	},
}

// startInPA puts a new session, acting in PA alone, in cfg.
func startInPA(t *testing.T, w *apitest.World, a *apitest.Client, cfg string) {
	t.Helper()
	var out api.SessionStartOut
	a.Connection().Call("session.start", nil, map[string]any{"acting_roles": map[string]any{apitest.PA: "implementer"}, "install_id": a.InstallID,
		"host_label": a.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	b, err := os.ReadFile(filepath.Join(waitConfig(t, w.URL, out.SessionToken, ""), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(cfg, "session.json"), string(b))
}

// TestWaitGoesOnWithoutALostWorkspace: an agent in PA and PB loses PB, while
// it waits or between two waits. The wait goes on without PB, says so in one
// line, once, and reports what happened in PA meanwhile; its saved place no
// longer names PB. An archive ends the agent's session first, and the wait
// goes on in the next one (BAT-303). Guard wait_gone.
func TestWaitGoesOnWithoutALostWorkspace(t *testing.T) {
	const said = "baton wait: PB was not found: it was archived, or it is no longer yours. The wait goes on without it\n"
	for name, lose := range loseWorkspace {
		for _, held := range []bool{false, true} {
			t.Run(name+map[bool]string{true: " while it waits"}[held], func(t *testing.T) {
				testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
					w := apitest.New(t, eng)
					a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
					key := raiseFor(t, a, 1)
					cfg := agentConfig(t, w, a)
					place := func() string { return cursors(t, cfg)["addressed-to-me"]["after"].(string) }
					wait := func(timeout string) result { return run(t, "--config-dir", cfg, "wait", "--timeout", timeout) }
					if r := wait("1s"); r.code != cli.ExitNothing || !strings.Contains(place(), "PB:") {
						t.Fatalf("the first wait: exit %d, place %s: %s", r.code, place(), r.stderr)
					}
					got := make(chan result, 1)
					if held {
						go func() { got <- wait("20s") }()
						time.Sleep(500 * time.Millisecond)
					}
					lose(t, w, a)
					if name == "archived" {
						if !held {
							got <- wait("5s")
						}
						if r := <-got; r.code != cli.ExitAuth || !strings.Contains(r.stderr, "was archived") {
							t.Fatalf("after the archive: exit %d: %s", r.code, r.stderr)
						}
						startInPA(t, w, a, cfg)
					}
					answer(t, w, key, answerWords)
					if name == "archived" || !held {
						got <- wait("10s")
					}
					r := <-got
					if r.code != 0 || r.stderr != said || answerOf(t, r.stdout) != answerWords || strings.Contains(place(), "PB") {
						t.Fatalf("the wait without PB: exit %d, place %s\nstdout: %s\nstderr: %s", r.code, place(), r.stdout, r.stderr)
					}
					if r := wait("1s"); r.code != cli.ExitNothing || strings.Contains(r.stderr, "PB") {
						t.Fatalf("the wait after it: exit %d: %s", r.code, r.stderr)
					}
				})
			})
		}
	}
}

// TestWaitLeavesOutGoneWorkspaces: what the wait does with each 404 of its
// saved place PA:40,PB:7,PC:9: several workspaces gone are left out one
// after another, also by an older server's, which names them in its detail
// alone; a place with nothing left, or a 404 of what the place does not
// name, ends the wait as any refusal does, its place kept. Guard wait_gone.
func TestWaitLeavesOutGoneWorkspaces(t *testing.T) {
	for _, c := range []struct {
		name  string
		field bool
		gone  []string // what each answer in turn says is gone
		code  int
		after string // the saved place at the end
	}{
		{"two gone", true, []string{"PB", "PC"}, 0, "PA:41"},
		{"two gone, an older server", false, []string{"PC", "PA"}, 0, "PB:41"},
		{"all gone", true, []string{"PC", "PB", "PA"}, cli.ExitRefused, "PA:40"},
		{"one the place does not name", true, []string{"P"}, cli.ExitRefused, "PA:40,PB:7,PC:9"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
				if n > len(c.gone) {
					key, _, _ := strings.Cut(r.URL.Query().Get("after"), ":")
					writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": "ep1", "next_after": key + ":41", "has_more": false,
						"events": []any{map[string]any{"workspace": key, "seq": 41, "at": 1700000000041, "type": "ticket.updated",
							"object_type": "ticket", "object": key + "-7", "actor": map[string]any{"handle": "lead", "kind": "human"}}}})
					return true
				}
				doc := map[string]any{"status": 404, "code": "not_found", "retryable": false, "detail": "Workspace " + c.gone[n-1] + " was not found.", "fix": "Check the key or id."}
				if c.field {
					doc["workspace"], doc["detail"] = c.gone[n-1], "Not here."
				}
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(doc)
				return true
			}
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), `{"addressed-to-me":{"server":"`+f.URL+`","epoch":"ep1","after":"PA:40,PB:7,PC:9","used":1}}`)
			r := run(t, "--config-dir", cfg, "wait", "--timeout", "10s")
			calls := len(c.gone) // one that ends the wait is the last
			if c.code == 0 {
				calls++
			}
			if got := cursors(t, cfg)["addressed-to-me"]["after"]; r.code != c.code || len(f.seen()) != calls || got != c.after {
				t.Fatalf("exit %d after %d calls, place %v; want %d after %d, %s\nstderr: %s", r.code, len(f.seen()), got, c.code, calls, c.after, r.stderr)
			}
		})
	}
}

// TestListenGoesOnWithoutALostWorkspace: a listener's agent is taken out of
// PB; the listener keeps what happens in PA after it. Guard wait_gone.
func TestListenGoesOnWithoutALostWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
		key := raiseFor(t, a, 1)
		cfg := agentConfig(t, w, a)
		b, err := os.ReadFile(filepath.Join(cfg, "session.json"))
		if err != nil {
			t.Fatal(err)
		}
		writePrivate(t, filepath.Join(cfg, "session-listen.json"), string(b))
		l := startListen(t, append([]string{"--config-dir", cfg, "listen"}, fast...)...)
		until(t, "a slice that saved its place", func() bool {
			files, _ := filepath.Glob(filepath.Join(cfg, "wait-cursors*.json"))
			return len(files) > 0
		})
		loseWorkspace["taken out"](t, w, a)
		answer(t, w, key, answerWords)
		until(t, "the answer in the inbox", func() bool {
			return slices.ContainsFunc(eventLines(t, cfg, "listen"), func(e map[string]any) bool { return e["type"] == "decision.answered" })
		})
		if r := l.end(t); r.code != 0 || strings.Count(r.stderr, "PB was not found") != 1 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
}
