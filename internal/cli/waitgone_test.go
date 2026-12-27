package cli_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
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

// enrolledAs is a configuration directory that holds a's connection.
func enrolledAs(t *testing.T, w *apitest.World, a *apitest.Client) string {
	t.Helper()
	cfg := enrolledConfig(t, w.URL)
	creds, _ := json.Marshal(map[string]any{"server": w.URL, "install_id": a.InstallID, "connection_token": a.Connection().Secret(),
		"connection": map[string]any{"id": a.ConnectionID, "agent": a.Handle, "host_label": a.HostLabel}})
	writePrivate(t, filepath.Join(cfg, "credentials.json"), string(creds))
	return cfg
}

// TestRotateWithoutALostWorkspace: an agent whose session acts in PA and PB,
// and holds a claim in PA, is taken out of PB. --replace still refuses to
// lose the claim, and --rotate, with a role in PA alone, keeps it (BAT-303).
func TestRotateWithoutALostWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
		cfg := enrolledAs(t, w, a)
		start := func(args ...string) result {
			return run(t, append([]string{"--config-dir", cfg, "session", "start", "--role", "PA=implementer"}, args...)...)
		}
		if r := start("--role", "PB=implementer"); r.code != 0 {
			t.Fatalf("the first start: exit %d: %s", r.code, r.stderr)
		}
		var made api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "rotate-1", "title": "A ticket to hold",
			"summary": map[string]any{"goal": "Held across a rotation."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		if r := run(t, "--config-dir", cfg, "call", "claim.take", "key="+made.Ticket.Key, "--body", "{}"); r.code != 0 {
			t.Fatalf("the claim: exit %d: %s", r.code, r.stderr)
		}
		if r := start("--rotate"); r.code == 0 || !strings.Contains(r.stderr, "may hold in PB") {
			t.Fatalf("--rotate without a role in PB, still the agent's: exit %d: %s", r.code, r.stderr)
		}
		loseWorkspace["taken out"](t, w, a)
		if r := start("--replace"); r.code != cli.ExitRefused || !strings.Contains(r.stderr, made.Ticket.Key) || !strings.Contains(r.stderr, "--rotate") {
			t.Fatalf("--replace: exit %d: %s", r.code, r.stderr)
		}
		if r := start("--rotate"); r.code != 0 || !strings.Contains(r.stdout, made.Ticket.Key) || strings.Contains(r.stdout, "not_resumed") {
			t.Fatalf("--rotate: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		}
	})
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
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for name, lose := range loseWorkspace {
			for _, held := range []bool{false, true} {
				t.Run(name+map[bool]string{true: " while it waits"}[held], func(t *testing.T) {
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
			}
		}
	})
}

// TestWaitLeavesOutGoneWorkspaces: what the wait does with each 404 of its
// saved place PA:40,PB:7,PC:9: several workspaces gone are left out one
// after another, also by an older server's, which names them in its detail
// alone; a place with nothing left ends the wait and is forgotten, so the
// next starts from the heads; a 404 of what the place does not name, as a
// workspace that went while a first wait read its head, is asked past once,
// and ends the wait as any refusal does when it comes again, the place kept.
// Guards wait_gone, wait_gone_place.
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
		{"all gone", true, []string{"PC", "PB", "PA"}, cli.ExitRefused, ""},
		{"all gone, an older server", false, []string{"PC", "PB", "PA"}, cli.ExitRefused, ""},
		{"one the place does not name", true, []string{"P"}, 0, "PA:41"},
		{"one the place does not name, again", true, []string{"P", "P"}, cli.ExitRefused, "PA:40,PB:7,PC:9"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
				if n > len(c.gone) {
					key, _, _ := strings.Cut(r.URL.Query().Get("after"), ":")
					if key == "" { // from the heads, in a workspace joined since
						key = "PD"
					}
					writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": "ep1", "next_after": key + ":41", "has_more": false,
						"events": []any{map[string]any{"workspace": key, "seq": 41, "at": 1700000000041, "type": "ticket.updated",
							"object_type": "ticket", "object": key + "-7", "actor": map[string]any{"handle": "lead", "kind": "human"}}}})
					return true
				}
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(goneDoc(c.gone[n-1], false, !c.field))
				return true
			}
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), `{"addressed-to-me":{"server":"`+f.URL+`","epoch":"ep1","after":"PA:40,PB:7,PC:9","used":1}}`)
			r := run(t, "--config-dir", cfg, "wait", "--timeout", "10s")
			calls := len(c.gone) // one that ends the wait is the last
			if c.code == 0 {
				calls++
			}
			if got, _ := cursors(t, cfg)["addressed-to-me"]["after"].(string); r.code != c.code || len(f.seen()) != calls || got != c.after {
				t.Fatalf("exit %d after %d calls, place %v; want %d after %d, %s\nstderr: %s", r.code, len(f.seen()), got, c.code, calls, c.after, r.stderr)
			}
			if c.after == "" {
				if !strings.Contains(r.stderr, "was removed") || !strings.Contains(r.stderr, "starts at each workspace's head") {
					t.Fatalf("the refusal does not say that the place is forgotten: %s", r.stderr)
				}
				r = run(t, "--config-dir", cfg, "wait", "--timeout", "10s")
				if got := cursors(t, cfg)["addressed-to-me"]["after"]; r.code != 0 || got != "PD:41" {
					t.Fatalf("the next wait: exit %d, place %v; want the event in PD: %s", r.code, got, r.stderr)
				}
			}
		})
	}
}

// goneDoc is a start's refusal of key, archived (409) or not the agent's
// (404); an older server's names it in the detail alone.
func goneDoc(key string, archived, older bool) map[string]any {
	doc := map[string]any{"status": 404, "code": "not_found", "detail": "Workspace " + key + " was not found.", "fix": "Check the key or id.", "retryable": false}
	if archived {
		doc["status"], doc["code"], doc["detail"] = 409, "workspace_archived", "The workspace "+key+" is archived."
	}
	if !older {
		doc["workspace"], doc["detail"] = key, "Not here."
	}
	return doc
}

// TestListenStartsWithoutGoneRoles: a listener whose roles name workspaces
// that are gone, or a role its agent does not hold there, starts at once in
// the others, one try for each, with no --restart-every between them, and
// its inbox says so once; with none left, or refused for anything else, it
// waits as ever. Guard listen_gone.
func TestListenStartsWithoutGoneRoles(t *testing.T) {
	for _, c := range []struct {
		name  string
		deny  map[string]map[string]any // the refusal of a start that names this workspace
		tries int                       // refused
		in    string                    // where the session acts, "" when none started
	}{
		{"two gone", map[string]map[string]any{"PB": goneDoc("PB", true, false), "PC": goneDoc("PC", false, false)}, 2, "PA"},
		{"two gone, an older server", map[string]map[string]any{"PA": goneDoc("PA", false, true), "PB": goneDoc("PB", true, true)}, 2, "PC"},
		{"all gone", map[string]map[string]any{"PA": goneDoc("PA", true, false), "PB": goneDoc("PB", true, false), "PC": goneDoc("PC", false, false)}, 3, ""},
		{"a role not held", map[string]map[string]any{"PB": {"status": 403, "code": "role_not_held", "detail": "Not held.", "workspace": "PB"}}, 1, "PAPC"},
		{"a role not held, an older server", map[string]map[string]any{"PB": {"status": 403, "code": "role_not_held", "detail": "Not held."}}, 1, ""},
		{"a workspace no role names", map[string]map[string]any{"PB": goneDoc("P", false, false)}, 1, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newListenFake(t)
			f.deny = func(roles map[string]string) map[string]any {
				for _, key := range []string{"PA", "PB", "PC"} {
					if roles[key] != "" && c.deny[key] != nil {
						return c.deny[key]
					}
				}
				return nil
			}
			cfg := enrolledConfig(t, f.URL)
			l := startListen(t, "--config-dir", cfg, "listen", "--role", "PA=implementer", "--role", "PB=implementer", "--role", "PC=reviewer", "--restart-every", "1h", "--slice", "2s")
			until(t, "a poll, or a wait for the next start", func() bool {
				_, polls := f.snapshot()
				return len(polls) > 0 || strings.Contains(l.stderr.String(), "starting its session failed")
			})
			r := l.end(t)
			in := ""
			starts, _ := f.snapshot()
			for _, s := range starts {
				in += strings.Join(slices.Sorted(maps.Keys(s.body.ActingRoles)), "")
			}
			if len(f.refusals) != c.tries || in != c.in || strings.Contains(r.stderr, "starts without") != (c.in != "") || strings.Contains(r.stderr, "WS=ROLE is required") {
				t.Fatalf("%d refused, started in %q; want %d and %q\n%s", len(f.refusals), in, c.tries, c.in, r.stderr)
			}
			said := 0
			if c.in != "" {
				for _, line := range inboxLines(t, cfg, "listen") {
					if strings.Contains(line["line"].(string), "starts without") {
						said++
					}
				}
			}
			if (said == 1) != (c.in != "") {
				t.Errorf("its agent's inbox says %d times that the session starts without a workspace", said)
			}
		})
	}
}

// TestListenSaysARoleLostOnce: an agent that loses its role in PB while its
// listener runs is told so once in its inbox, not at each later start, nor
// by the listener run again; a role it holds again and loses again is told.
func TestListenSaysARoleLostOnce(t *testing.T) {
	f := newListenFake(t)
	var lost atomic.Bool
	f.deny = func(roles map[string]string) map[string]any {
		if roles["PB"] == "" || !lost.Load() {
			return nil
		}
		return map[string]any{"status": 403, "code": "role_not_held", "detail": "Not held.", "workspace": "PB"}
	}
	cfg := enrolledConfig(t, f.URL)
	run := func(want int, change ...bool) {
		t.Helper()
		l := startListen(t, append([]string{"--config-dir", cfg, "listen", "--role", "PA=implementer", "--role", "PB=implementer", "--rotate-after", "300ms"}, fast...)...)
		starts := func() {
			had, _ := f.snapshot()
			until(t, "two more starts", func() bool { now, _ := f.snapshot(); return len(now) >= len(had)+2 })
		}
		starts()
		for _, c := range change {
			lost.Store(c)
			starts()
		}
		r := l.end(t)
		said := 0
		for _, line := range inboxLines(t, cfg, "listen") {
			if strings.Contains(line["line"].(string), "starts without PB") {
				said++
			}
		}
		if said != want {
			t.Fatalf("the inbox says %d times that the session starts without PB; want %d\n%s", said, want, r.stderr)
		}
	}
	run(1, true)
	if err := os.Remove(filepath.Join(cfg, "session-listen.json")); err != nil {
		t.Fatal(err)
	}
	run(1)
	run(2, false, true)
}

// TestListenGoesOnWithoutALostWorkspace: a listener in PA and PB loses PB.
// It keeps what happens in PA after it, in the session it has and in the
// ones it starts, and says once, in the inbox too, that they leave PB out.
// Each start tries PB again, so once PB is restored it is heard again, from
// its head, which the inbox says. Guards wait_gone, listen_gone.
func TestListenGoesOnWithoutALostWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for name, lose := range loseWorkspace {
			t.Run(name, func(t *testing.T) {
				w := apitest.New(t, eng)
				a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
				key := raiseFor(t, a, 1)
				cfg := enrolledAs(t, w, a)
				gaps := func(what string) (n int) {
					for _, line := range inboxLines(t, cfg, "listen") {
						if line["kind"] == "gap" && strings.Contains(line["line"].(string), what) {
							n++
						}
					}
					return n
				}
				var id, token string
				starts := func(workspaces int) {
					t.Helper()
					var held struct {
						Session api.SessionView `json:"session"`
						Token   string          `json:"session_token"`
					}
					until(t, "the listener's next session", func() bool {
						held.Session.ActingRoles = nil
						b, _ := os.ReadFile(filepath.Join(cfg, "session-listen.json"))
						return json.Unmarshal(b, &held) == nil && held.Session.ID != id
					})
					if r := held.Session.ActingRoles; r[apitest.PA] == "" || len(r) != workspaces {
						t.Fatalf("its session acts in %v; want PA, and %d in all", r, workspaces)
					}
					id, token = held.Session.ID, held.Token
				}
				end := func() {
					a.WithToken(token).Call("session.end", apitest.P{"id": id}, map[string]any{"reason": "Test"}).WantStatus(t, http.StatusOK)
				}
				l := startListen(t, append([]string{"--config-dir", cfg, "listen", "--role", "PA=implementer", "--role", "PB=implementer"}, fast...)...)
				starts(2)
				until(t, "a slice that saved its place", func() bool {
					files, _ := filepath.Glob(filepath.Join(cfg, "wait-cursors*.json"))
					return len(files) > 0
				})
				lose(t, w, a)
				if name == "archived" { // which ended its session
					starts(1)
				}
				answer(t, w, key, answerWords)
				until(t, "the answer in the inbox", func() bool {
					return slices.ContainsFunc(eventLines(t, cfg, "listen"), func(e map[string]any) bool { return e["type"] == "decision.answered" })
				})
				end()
				starts(1)
				if name == "archived" {
					w.Lead().Call("workspace.restore", apitest.P{"ws": apitest.PB}, map[string]any{}).WantStatus(t, http.StatusOK)
					end()
					starts(2)
					until(t, "the inbox to say that PB is heard again", func() bool { return gaps("PB is new to this wait, or back in it") == 1 })
				}
				if n := gaps("PB was not found"); n != 1 {
					t.Errorf("the inbox says %d times that PB is gone; want once", n)
				}
				if r := l.end(t); r.code != 0 || strings.Count(r.stderr, "PB was not found") != 1 || strings.Count(r.stderr, "starts without PB") != 1 {
					t.Fatalf("exit %d: %s", r.code, r.stderr)
				}
			})
		}
	})
}
