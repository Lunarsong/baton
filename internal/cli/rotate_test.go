package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// What happens to a request on a line (line.lose).
type loss int

const (
	arrives    loss = iota
	lost            // the request never reaches the server
	answerLost      // the server does what was asked, and its answer is lost
	silent          // no answer comes, and the connection stays
	elsewhere       // the server refuses it, as from another network
)

// line stands between the command line and a server, as a train's network
// does: it loses what lose says.
type line struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
	auth map[string]bool // each call's token, as "TOKEN METHOD PATH"
	lose func(call string) loss
	// before, when set, is told of each call first.
	before func(call string)
	// instead, when set, may answer a call that does not reach the server:
	// it gives nil for one that goes on.
	instead func(call string) http.HandlerFunc
}

// newLine is a line to server that loses nothing yet.
func newLine(t *testing.T, server string) *line {
	t.Helper()
	to, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	// Its own connections to the server, closed first: the server waits 5 s
	// for one that it never heard from.
	out := &http.Transport{}
	t.Cleanup(out.CloseIdleConnections)
	proxy := &httputil.ReverseProxy{Transport: out, Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(to) }}
	l := &line{auth: map[string]bool{}}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := r.Method + " " + r.URL.Path
		l.mu.Lock()
		l.seen = append(l.seen, call)
		l.auth[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")+" "+call] = true
		lose, instead := l.lose, l.instead
		l.mu.Unlock()
		if instead != nil {
			if answer := instead(call); answer != nil {
				answer(w, r)
				return
			}
		}
		what := arrives
		if l.before != nil {
			l.before(call)
		}
		if lose != nil {
			what = lose(call)
		}
		switch what {
		case arrives:
			proxy.ServeHTTP(w, r)
			return
		case elsewhere:
			writeProblem(w, 403, map[string]any{"code": "connection_mismatch"})
			return
		case answerLost:
			proxy.ServeHTTP(httptest.NewRecorder(), r)
		case lost, silent:
			_, _ = io.Copy(io.Discard, r.Body)
			if what == silent {
				<-r.Context().Done()
			}
		}
		panic(http.ErrAbortHandler) // the connection breaks
	}))
	l.Server.Config.ErrorLog = nil
	t.Cleanup(l.Close)
	return l
}

// loses makes the line lose what f says from now on, and forget what it has
// seen.
func (l *line) loses(f func(call string) loss) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lose, l.seen, l.auth = f, nil, map[string]bool{}
}

// answers makes the line answer each of calls with answer, in the server's
// place, from now on; none ends it.
func (l *line) answers(answer http.HandlerFunc, calls ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.instead = func(call string) http.HandlerFunc {
		if slices.Contains(calls, call) {
			return answer
		}
		return nil
	}
}

// calls is what the line has seen, in order, each ticket's calls by its key.
func (l *line) calls() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.seen)
}

// takeover is the call that takes over key's claim.
func takeover(key string) string { return "POST /v1/tickets/" + key + "/claim/takeover" }

// train is an agent whose session holds tickets, at the end of a line.
type train struct {
	t    *testing.T
	w    *apitest.World
	a    *apitest.Client
	line *line
	cfg  string
	keys []string
}

// newTrain starts an agent's session over a line and claims n tickets in
// it.
func newTrain(t *testing.T, eng store.Engine, n int) *train {
	t.Helper()
	w := apitest.New(t, eng)
	return newTrainOf(t, w, w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off")), n)
}

// newTrainOf is newTrain for agent a of w, whose session also takes roles.
func newTrainOf(t *testing.T, w *apitest.World, a *apitest.Client, n int, roles ...string) *train {
	t.Helper()
	tr := &train{t: t, w: w, a: a, line: newLine(t, w.URL), cfg: enrolledAs(t, w, a)}
	creds, err := os.ReadFile(filepath.Join(tr.cfg, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(tr.cfg, "credentials.json"), strings.ReplaceAll(string(creds), w.URL, tr.line.URL))
	tr.must(append([]string{"session", "start", "--role", "PA=implementer"}, roles...)...)
	for i := range n {
		var made api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("train-%d", i),
			"title": fmt.Sprintf("Ticket %d to hold", i+1), "summary": map[string]any{"goal": "Held across a rotation."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		tr.keys = append(tr.keys, made.Ticket.Key)
		tr.must("call", "claim.take", "key="+made.Ticket.Key, "--body", "{}")
	}
	return tr
}

func (tr *train) run(args ...string) result {
	tr.t.Helper()
	return run(tr.t, append([]string{"--config-dir", tr.cfg}, args...)...)
}

func (tr *train) must(args ...string) result {
	tr.t.Helper()
	return mustRun(tr.t, append([]string{"--config-dir", tr.cfg}, args...)...)
}

// rotate is baton session start --rotate.
func (tr *train) rotate(args ...string) result {
	tr.t.Helper()
	return tr.run(append([]string{"session", "start", "--role", "PA=implementer", "--rotate"}, args...)...)
}

// token is the token of the session the directory's file holds.
func (tr *train) token() string {
	tr.t.Helper()
	b, err := os.ReadFile(filepath.Join(tr.cfg, "session.json"))
	var s struct {
		Token string `json:"session_token"`
	}
	if err != nil || json.Unmarshal(b, &s) != nil || s.Token == "" {
		tr.t.Fatalf("session.json holds no token (%v)", err)
	}
	return s.Token
}

// leaves rotates while the line loses the takeover of each of keys, and
// fails the test unless the session held before stays, with the claims on
// them, and the command says which one finishes it.
func (tr *train) leaves(keys ...string) {
	tr.t.Helper()
	first := tr.held()
	tr.line.loses(func(call string) loss {
		for _, k := range keys {
			if call == takeover(k) {
				return lost
			}
		}
		return arrives
	})
	r := tr.rotate()
	tr.line.loses(nil)
	if r.code != 1 || !strings.Contains(r.stderr, " --role PA=implementer --rotate to take what is left") || !tr.live(first) || tr.holder(keys[0]) != first {
		tr.t.Fatalf("--rotate, %q lost: exit %d, %s live %v\n%s%s", keys, r.code, first, tr.live(first), r.stdout, r.stderr)
	}
}

// held is the id of the session the directory's file holds.
func (tr *train) held() string {
	tr.t.Helper()
	b, err := os.ReadFile(filepath.Join(tr.cfg, "session.json"))
	if err != nil {
		tr.t.Fatal(err)
	}
	var s struct {
		Session api.SessionView `json:"session"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		tr.t.Fatal(err)
	}
	return s.Session.ID
}

// holder is the session that holds key's live claim, "" when none does.
func (tr *train) holder(key string) string {
	tr.t.Helper()
	var snap api.Snapshot
	tr.w.Lead().Call("snapshot.get", apitest.P{"key": key}, nil).WantStatus(tr.t, http.StatusOK).JSON(tr.t, &snap)
	if snap.Claim.Active == nil {
		return ""
	}
	return snap.Claim.Active.Session
}

// live reports whether session id is live.
func (tr *train) live(id string) bool {
	tr.t.Helper()
	var n int
	if err := tr.w.Store().R.QueryRowContext(tr.t.Context(), "SELECT COUNT(*) FROM session WHERE id = ? AND ended_at IS NULL", id).Scan(&n); err != nil {
		tr.t.Fatal(err)
	}
	return n == 1
}

// holdsAll fails the test unless the directory's session holds every
// ticket, the session before it has ended and its token is gone from the
// directory.
func (tr *train) holdsAll(first string) {
	tr.t.Helper()
	now := tr.held()
	if now == first {
		tr.t.Fatalf("the directory still holds session %s", first)
	}
	for _, k := range tr.keys {
		if h := tr.holder(k); h != now {
			tr.t.Errorf("%s is held by %q; want the directory's session %s", k, h, now)
		}
	}
	if tr.live(first) {
		tr.t.Errorf("session %s, held before, is still live", first)
	}
	if b, err := os.ReadFile(filepath.Join(tr.cfg, "session.json")); err != nil || strings.Contains(string(b), first) {
		tr.t.Errorf("session.json still names session %s, which has ended (%v)", first, err)
	}
}

// TestRotateOnASlowLine: an agent that holds three tickets renews its
// session on a train. The line loses the third takeover once, every time,
// or everything from it on, before the server sees it or its answer alone.
// The agent then holds all three, or is told in one line what is left and
// the command that takes it, which does (BAT-331).
func TestRotateOnASlowLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for name, c := range map[string]struct {
			from  bool // everything from the third takeover on
			times int  // how often
			whole bool // the one command takes everything
		}{
			"once":       {times: 1, whole: true},
			"each time":  {times: 1000},
			"everything": {from: true, times: 1000},
		} {
			for how, what := range map[string]loss{"lost": lost, "its answer lost": answerLost} {
				t.Run(name+" "+how, func(t *testing.T) {
					tr := newTrain(t, eng, 3)
					first, token, third, left, down := tr.held(), tr.token(), takeover(tr.keys[2]), c.times, false
					tr.line.loses(func(call string) loss {
						down = down || c.from && call == third
						if (down || call == third) && left > 0 {
							left--
							return what
						}
						return arrives
					})
					r := tr.rotate()
					tr.line.loses(nil)
					if said := r.stdout + r.stderr; strings.Contains(said, token) || strings.Contains(said, tr.token()) {
						t.Fatalf("--rotate prints a session's token:\n%s", said)
					}
					if fi, err := os.Stat(filepath.Join(tr.cfg, "session.json")); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
						t.Fatalf("session.json, which holds both tokens: %v, %v", fi.Mode(), err)
					}
					if c.whole {
						if r.code != 0 {
							t.Fatalf("--rotate: exit %d\n%s%s", r.code, r.stdout, r.stderr)
						}
						tr.holdsAll(first)
						return
					}
					if r.code == 0 || !tr.live(first) || tr.holder(tr.keys[2]) == "" {
						t.Fatalf("--rotate: exit %d, the session held before live %v, %s held by %q; want a failure that leaves both\n%s%s",
							r.code, tr.live(first), tr.keys[2], tr.holder(tr.keys[2]), r.stdout, r.stderr)
					}
					_, cmd, named := strings.Cut(r.stderr, "run baton ")
					cmd, _, _ = strings.Cut(cmd, " to ")
					if !named || !strings.Contains(r.stderr, tr.keys[2]) || strings.Contains(r.stderr, tr.keys[0]+" (") {
						t.Fatalf("--rotate says %q; want %s left alone, and the command that takes it", r.stderr, tr.keys[2])
					}
					second := tr.held()
					if r := run(t, strings.Fields(cmd)...); r.code != 0 || !strings.Contains(r.stdout, tr.keys[2]) {
						t.Fatalf("baton %s: exit %d\n%s%s", cmd, r.code, r.stdout, r.stderr)
					}
					if tr.held() != second {
						t.Errorf("baton %s started session %s; want it to finish in %s", cmd, tr.held(), second)
					}
					tr.holdsAll(first)
				})
			}
		}
	})
}

// TestRotateOnAGoodLine: a rotation that loses nothing makes the calls it
// needs and no more: the start, one list, each ticket's snapshot and
// takeover, and the end; and says what it did and nothing of what is left.
func TestRotateOnAGoodLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		tr := newTrain(t, eng, 2)
		first, token := tr.held(), tr.token()
		tr.line.loses(nil)
		r := tr.rotate("--json=false")
		// The old token does what any address may: after a change of network
		// the rotation goes on.
		for call := range tr.line.auth {
			if by, what, _ := strings.Cut(call, " "); by == token && what != "POST /v1/sessions/"+first+"/end" {
				t.Errorf("--rotate sent %s with the token of the session held before", what)
			}
		}
		want := []string{"POST /v1/sessions", "GET /v1/workspaces/PA/tickets", "POST /v1/sessions/" + first + "/end"}
		for _, k := range tr.keys {
			want = append(want, "GET /v1/tickets/"+k+"/snapshot", takeover(k))
		}
		got := tr.line.calls()
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("--rotate made the calls %q; want %q", got, want)
		}
		says := "Session " + first + ", held before, ended.\nSession " + tr.held() + " started: "
		if r.code != 0 || !strings.HasPrefix(r.stdout, says) || !strings.Contains(r.stdout, "\nResumed its claims on "+tr.keys[0]+", "+tr.keys[1]+".\n") ||
			strings.Contains(r.stdout+r.stderr, "--rotate") {
			t.Errorf("--rotate: exit %d; want %q and the claims it resumed\n%s%s", r.code, says, r.stdout, r.stderr)
		}
		tr.holdsAll(first)
	})
}

// TestRotateOneSilentClaim: one claim whose takeover never gets an answer
// keeps the others from nothing: each has its own limit. A command stopped
// while it waits has left the rest in the directory. Two claims in a row
// without an answer end the command, and the rest waits for the next one
// (BAT-331).
func TestRotateOneSilentClaim(t *testing.T) {
	cli.SetRotateWait(t, 1500*time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		rotate := func(tr *train, ctx context.Context, how loss, quiet ...string) result {
			tr.line.loses(func(call string) loss {
				if slices.ContainsFunc(quiet, func(k string) bool { return call == takeover(k) }) {
					return how
				}
				return arrives
			})
			defer tr.line.loses(nil)
			return runCtx(t, ctx, nil, "--config-dir", tr.cfg, "session", "start", "--role", "PA=implementer", "--rotate")
		}
		t.Run("one", func(t *testing.T) {
			tr := newTrain(t, eng, 3)
			first := tr.held()
			// Without a limit of its own the claim takes all there is.
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			r := rotate(tr, ctx, silent, tr.keys[1])
			if r.code != 1 || tr.holder(tr.keys[0]) != tr.held() || tr.holder(tr.keys[1]) != first || tr.holder(tr.keys[2]) != tr.held() {
				t.Fatalf("--rotate: exit %d; want %s alone left with session %s\n%s%s", r.code, tr.keys[1], first, r.stdout, r.stderr)
			}
			tr.must("session", "start", "--role", "PA=implementer", "--rotate")
			tr.holdsAll(first)
		})
		t.Run("all", func(t *testing.T) {
			tr := newTrain(t, eng, 3)
			first := tr.held()
			r := rotate(tr, t.Context(), lost, tr.keys...)
			calls := tr.line.calls()
			if r.code != 1 || !strings.Contains(r.stderr, " may still hold "+strings.Join(tr.keys, ", ")+", for want of an answer") || len(calls) > 7 {
				t.Fatalf("--rotate: exit %d after %q; want it to stop after two claims\n%s%s", r.code, calls, r.stdout, r.stderr)
			}
			tr.must("session", "start", "--role", "PA=implementer", "--rotate")
			tr.holdsAll(first)
		})
		t.Run("stopped", func(t *testing.T) {
			// What the directory holds when the command is killed, which
			// stores nothing more: as the second ask comes in.
			tr, asked, killed := newTrain(t, eng, 2), 0, []byte(nil)
			p := filepath.Join(tr.cfg, "session.json")
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			tr.line.before = func(call string) {
				if call == takeover(tr.keys[1]) {
					if asked++; asked == 2 {
						killed, _ = os.ReadFile(p)
						stop()
					}
				}
			}
			first := tr.held()
			if r := rotate(tr, ctx, silent, tr.keys[1]); r.code == 0 || !strings.Contains(r.stderr, "If this is stopped, baton session start ") {
				t.Fatalf("--rotate, stopped while it waits: exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
			if !strings.Contains(string(killed), first) || !strings.Contains(string(killed), `"`+tr.keys[1]+`"`) {
				t.Fatalf("while it waits, session.json lacks session %s or %s", first, tr.keys[1])
			}
			writePrivate(t, p, string(killed))
			tr.must("session", "start", "--role", "PA=implementer", "--rotate")
			tr.holdsAll(first)
		})
	})
}

// TestRotateAfterALeftClaim: what may happen between a rotation that left a
// claim and the command that finishes it (BAT-331).
func TestRotateAfterALeftClaim(t *testing.T) {
	type left struct {
		*train
		first, second, key string
	}
	edit := func(l left, f func(m map[string]any)) {
		p := filepath.Join(l.cfg, "session.json")
		b, err := os.ReadFile(p)
		m := map[string]any{}
		if err != nil || json.Unmarshal(b, &m) != nil {
			l.t.Fatal(err)
		}
		f(m)
		b, _ = json.Marshal(m)
		writePrivate(l.t, p, string(b))
	}
	revoke := func(l left, id string) {
		l.w.Lead().Call("session.revoke", apitest.P{"id": id}, map[string]any{"reason": "A test."}).WantSuccess(l.t)
	}
	refused := func(l left, want string, args ...string) {
		l.t.Helper()
		r := l.run(args...)
		if r.code == 0 || !strings.Contains(r.stderr, want) || !l.live(l.first) || !l.live(l.second) || l.holder(l.key) != l.first {
			l.t.Errorf("baton %q: exit %d, %s live %v, %s live %v, %s held by %q; want %q and nothing lost\n%s%s",
				args, r.code, l.first, l.live(l.first), l.second, l.live(l.second), l.key, l.holder(l.key), want, r.stdout, r.stderr)
		}
	}
	cases := map[string]func(l left){
		// The next command says which ticket is lost, and is done.
		"the claim is broken": func(l left) {
			var snap api.Snapshot
			l.w.Lead().Call("snapshot.get", apitest.P{"key": l.key}, nil).JSON(l.t, &snap)
			l.w.Lead().Call("claim.break", apitest.P{"key": l.key}, map[string]any{"reason": "Needed elsewhere.",
				"expected_claim_id": snap.Claim.Active.ID, "expected_claim_version": snap.Claim.Active.Version}).WantSuccess(l.t)
			r := l.rotate()
			if r.code != 1 || !strings.Contains(r.stderr, "session "+l.second+" goes on, but these claims were not resumed: "+l.key+" (its claim ended") || l.live(l.first) {
				l.t.Errorf("--rotate: exit %d; want %s named\n%s%s", r.code, l.key, r.stdout, r.stderr)
			}
		},
		"the session before has ended": func(l left) {
			revoke(l, l.first)
			if r := l.rotate(); r.code != 1 || !strings.Contains(r.stderr, l.key+" (its claim ended") || l.held() != l.second {
				l.t.Errorf("--rotate: exit %d; want %s named\n%s%s", r.code, l.key, r.stdout, r.stderr)
			}
			if b, _ := os.ReadFile(filepath.Join(l.cfg, "session.json")); strings.Contains(string(b), l.first) {
				l.t.Errorf("session.json still names session %s", l.first)
			}
		},
		// A third session takes what the first holds.
		"the new session has ended": func(l left) {
			revoke(l, l.second)
			r := l.rotate()
			if now := l.held(); r.code != 0 || now == l.second || l.holder(l.key) != now || l.live(l.first) {
				l.t.Errorf("--rotate: exit %d, %s held by %q\n%s%s", r.code, l.key, l.holder(l.key), r.stdout, r.stderr)
			}
		},
		// So does one started on the network that the computer is on now.
		"the network changes": func(l left) {
			token := l.token()
			l.line.loses(func(call string) loss {
				if l.held() == l.second && call != "POST /v1/sessions" {
					return elsewhere
				}
				return arrives
			})
			if r := l.rotate(); r.code != 0 || l.held() == l.second || l.live(l.second) || strings.Contains(r.stdout+r.stderr, token) {
				l.t.Errorf("--rotate: exit %d; want a new session\n%s%s", r.code, r.stdout, r.stderr)
			}
			l.holdsAll(l.first)
		},
		"half a day passes": func(l left) {
			edit(l, func(m map[string]any) { m["rotated_at"] = time.Now().Add(-12*time.Hour - time.Minute).UnixMilli() })
			if r := l.rotate(); r.code != 0 || l.held() == l.second || l.live(l.second) {
				l.t.Errorf("--rotate: exit %d; want a new session\n%s%s", r.code, r.stdout, r.stderr)
			}
			l.holdsAll(l.first)
		},
		"other roles": func(l left) {
			edit(l, func(m map[string]any) {
				m["session"].(map[string]any)["acting_roles"] = map[string]any{"PA": "reviewer"}
			})
			if r := l.rotate(); r.code != 0 || l.held() == l.second || l.live(l.second) {
				l.t.Errorf("--rotate: exit %d; want a session in the roles asked for\n%s%s", r.code, r.stdout, r.stderr)
			}
			l.holdsAll(l.first)
		},
		"other commands": func(l left) {
			next := "baton session start --config-dir " + l.cfg + " --role PA=implementer --rotate"
			refused(l, next, "session", "start", "--role", "PA=implementer")
			refused(l, next, "session", "start", "--role", "PA=implementer", "--replace")
			refused(l, next, "enroll", "--server", l.line.URL, "--host-label", "box-a", "--code", "K7QM-4TZP-9XWR-2HJN", "--replace")
			if r := l.run("session", "show", "--json=false"); r.code != 0 || !strings.Contains(r.stdout, "Session "+l.first+", held before, may still be live and hold claims: run "+next) {
				l.t.Errorf("session show: exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
			l.must("session", "end")
			if _, err := os.Stat(filepath.Join(l.cfg, "session.json")); err == nil || l.live(l.first) || l.live(l.second) {
				l.t.Errorf("session end: %s live %v, %s live %v, session.json %v", l.first, l.live(l.first), l.second, l.live(l.second), err)
			}
		},
		// From another network the old token reads no claim, so --replace
		// knows of this one from the directory alone.
		"the network changes, and --replace": func(l left) {
			l.line.loses(func(call string) loss {
				if strings.HasPrefix(call, "GET ") {
					return elsewhere
				}
				return arrives
			})
			refused(l, l.key, "session", "start", "--role", "PA=implementer", "--replace")
		},
		// It is not forgotten while it may be live.
		"session end, and no answer": func(l left) {
			l.line.answers(page(http.StatusBadGateway), "POST /v1/sessions/"+l.first+"/end")
			refused(l, "session "+l.first+", held before, was not ended", "session", "end")
			l.line.answers(nil)
			l.must("session", "start", "--role", "PA=implementer", "--rotate")
			l.holdsAll(l.first)
		},
		// Another session of the agent's keeps what it holds.
		"another session holds one": func(l left) {
			key := l.keys[0]
			l.must("call", "claim.release", "key="+key, "--body", "{}")
			l.must("session", "start", "--name", "review", "--role", "PA=implementer")
			l.must("--session", "review", "call", "claim.take", "key="+key, "--body", "{}")
			review := l.holder(key)
			l.must("session", "start", "--role", "PA=implementer", "--rotate")
			if l.holder(key) != review || l.holder(l.key) != l.second || l.live(l.first) {
				l.t.Errorf("--rotate: %s held by %q, want %s; %s by %q", key, l.holder(key), review, l.key, l.holder(l.key))
			}
		},
		// Nothing is left to lose, so --replace goes on.
		"the session before has ended, and --replace": func(l left) {
			revoke(l, l.first)
			l.must("call", "claim.release", "key="+l.keys[0], "--body", "{}")
			if r := l.run("session", "start", "--role", "PA=implementer", "--replace"); r.code != 0 || l.held() == l.second || l.live(l.second) {
				l.t.Errorf("--replace: exit %d, want another session\n%s%s", r.code, r.stdout, r.stderr)
			}
		},
		// The second waits for the first, and finishes what it left.
		"two at once": func(l left) {
			var wg sync.WaitGroup
			for range 2 {
				wg.Go(func() { l.rotate() })
			}
			wg.Wait()
			l.holdsAll(l.first)
		},
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for name, then := range cases {
			t.Run(name, func(t *testing.T) {
				tr := newTrain(t, eng, 2)
				l := left{train: tr, first: tr.held(), key: tr.keys[1]}
				tr.leaves(l.key)
				l.second = tr.held()
				then(l)
			})
		}
	})
}

// TestRotateRefusedClaim: a takeover that is refused is told as refused,
// and the session before is ended; while the server does not let it end,
// for a claim on a ticket in progress, its token stays and the next
// --rotate takes that claim too (BAT-331).
func TestRotateRefusedClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for name, active := range map[string]bool{"in the backlog": false, "in progress": true} {
			t.Run(name, func(t *testing.T) {
				tr := newTrain(t, eng, 1)
				first, key := tr.held(), tr.keys[0]
				if active {
					var got api.TicketGetOut
					tr.w.Lead().Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &got)
					tr.w.Lead().Call("ticket.transition", apitest.P{"key": key}, map[string]any{"to": "ready", "expected_version": got.Ticket.Version}).WantSuccess(t)
					tr.w.Lead().Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &got)
					tr.must("call", "claim.take", "key="+key, "--body", fmt.Sprintf(`{"move_to":"in-progress","expected_version":%d}`, got.Ticket.Version))
				}
				old := tr.w.Token(tr.token())
				var renewed *apitest.Response
				tr.line.loses(func(call string) loss {
					if call == takeover(key) {
						renewed = old.Call("claim.renew", nil, map[string]any{"tickets": []string{key}, "progress": map[string]any{"note": "Another program of the agent's is at work."}})
					}
					return arrives
				})
				r := tr.rotate()
				asked := 0
				for _, call := range tr.line.calls() {
					if call == takeover(key) {
						asked++
					}
				}
				tr.line.loses(nil)
				renewed.WantSuccess(t)
				if r.code != 1 || asked != 1 || !strings.Contains(r.stderr, "these claims were not resumed: "+key+" (") || tr.live(first) != active {
					t.Fatalf("--rotate: exit %d, asked %d times, %s live %v\n%s%s", r.code, asked, first, tr.live(first), r.stdout, r.stderr)
				}
				if active {
					if !strings.Contains(r.stderr, "was not ended") {
						t.Errorf("--rotate does not say that %s was not ended: %s", first, r.stderr)
					}
					tr.must("session", "start", "--role", "PA=implementer", "--rotate")
					tr.holdsAll(first)
				}
			})
		}
	})
}

// TestRotateNamedSession: a session kept under a name leaves its rest in
// its own file, and the command that finishes it names it; the directory's
// first session is untouched (BAT-331).
func TestRotateNamedSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		tr := newTrain(t, eng, 1)
		first, key := tr.held(), tr.keys[0]
		named := func() string {
			b, err := os.ReadFile(filepath.Join(tr.cfg, "session-review.json"))
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		tr.must("call", "claim.release", "key="+key, "--body", "{}")
		tr.must("session", "start", "--name", "review", "--role", "PA=implementer")
		tr.must("--session", "review", "call", "claim.take", "key="+key, "--body", "{}")
		held := tr.holder(key)
		tr.line.loses(func(call string) loss {
			if call == takeover(key) {
				return lost
			}
			return arrives
		})
		r := tr.rotate("--name", "review")
		tr.line.loses(nil)
		_, cmd, _ := strings.Cut(r.stderr, "run baton ")
		cmd, _, _ = strings.Cut(cmd, " to take ")
		if r.code != 1 || !strings.Contains(cmd, " --name review ") || !strings.Contains(named(), held) {
			t.Fatalf("--rotate --name review: exit %d, names %q\n%s%s", r.code, cmd, r.stdout, r.stderr)
		}
		mustRun(t, strings.Fields(cmd)...)
		if now := tr.holder(key); now == held || !strings.Contains(named(), now) || strings.Contains(named(), held) || tr.live(held) || tr.held() != first || !tr.live(first) {
			t.Errorf("baton %s: %s held by %q, session %s live %v, the first session %s live %v", cmd, key, now, held, tr.live(held), first, tr.live(first))
		}
	})
}

// TestRotateNamesWhatItDidNotComeTo: a line that goes down at the third of
// five tickets leaves three, and the command names all three; the next one
// comes after the session before has ended with their claims, and names all
// three again, as lost. None is lost without a word (BAT-331).
func TestRotateNamesWhatItDidNotComeTo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		tr := newTrain(t, eng, 5)
		first, down := tr.held(), false
		tr.line.loses(func(call string) loss {
			if down = down || call == takeover(tr.keys[2]); down {
				return lost
			}
			return arrives
		})
		r := tr.rotate()
		tr.line.loses(nil)
		if left := strings.Join(tr.keys[2:], ", "); r.code != 1 || !strings.Contains(r.stderr, " may still hold "+left+", for want of an answer") {
			t.Fatalf("--rotate: exit %d; want %s named as left\n%s%s", r.code, left, r.stdout, r.stderr)
		}
		tr.w.Lead().Call("session.revoke", apitest.P{"id": first}, map[string]any{"reason": "A test."}).WantSuccess(t)
		r = tr.rotate()
		for _, k := range tr.keys[2:] {
			if r.code != 1 || !strings.Contains(r.stderr, k+" (") {
				t.Errorf("the next --rotate: exit %d; want %s named as lost\n%s%s", r.code, k, r.stdout, r.stderr)
			}
		}
	})
}

// notOfTheClaim are answers that say nothing of what was asked: a proxy's,
// one that asks to wait, one that no program can read.
var notOfTheClaim = map[string]http.HandlerFunc{
	"a proxy's 502":         page(http.StatusBadGateway),
	"a proxy's 530":         page(530),
	"a sign-in page":        page(http.StatusOK),
	"the server is busy":    refuses(http.StatusServiceUnavailable, "busy", true),
	"too many requests":     refuses(http.StatusTooManyRequests, "rate_limited", true),
	"too many for an hour":  refuses(http.StatusTooManyRequests, "rate_limited", false),
	"half an answer":        answersJSON(`{"claim":`),
	"another's JSON answer": answersJSON(`{"portal":"Accept the terms"}`),
}

func page(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "<html><body>A page.</body></html>")
	}
}

func refuses(status int, code string, retryable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, status, map[string]any{"code": code, "retryable": retryable, "retry_after_ms": 1})
	}
}

func answersJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

// TestRotateAnswersThatSayNothing: an answer that says nothing of what was
// asked is none, whatever it is and whichever call it answers: the session
// before stays in the directory, with the claim unless that was taken, and
// the command that the message names does the rest (BAT-331).
func TestRotateAnswersThatSayNothing(t *testing.T) {
	cli.SetRotateWait(t, 1500*time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for name, answer := range notOfTheClaim {
			for _, to := range []string{"the list", "the snapshot", "the takeover", "the end"} {
				t.Run(name+" to "+to, func(t *testing.T) {
					tr := newTrain(t, eng, 1)
					first, key := tr.held(), tr.keys[0]
					tr.line.answers(answer, map[string]string{"the list": "GET /v1/workspaces/PA/tickets", "the snapshot": "GET /v1/tickets/" + key + "/snapshot",
						"the takeover": takeover(key), "the end": "POST /v1/sessions/" + first + "/end"}[to])
					r := tr.rotate()
					tr.line.answers(nil)
					holder := first
					if to == "the end" {
						holder = tr.held()
					}
					if r.code != 1 || !tr.live(first) || tr.holder(key) != holder || !strings.Contains(r.stderr, "session "+first+", held before, ") ||
						!strings.Contains(r.stderr, " --role PA=implementer --rotate to ") {
						t.Fatalf("--rotate: exit %d, %s live %v, %s held by %q; want the rest left there, and the command that does it\n%s%s",
							r.code, first, tr.live(first), key, tr.holder(key), r.stdout, r.stderr)
					}
					tr.must("session", "start", "--role", "PA=implementer", "--rotate")
					tr.holdsAll(first)
				})
			}
		}
	})
}

// TestRotateKilledAtItsFirstClaim: a command killed while it waits for its
// first claim's answer has left the tickets in the directory, so the next
// one, which comes after the session before has ended with their claims,
// names each as lost (BAT-331).
func TestRotateKilledAtItsFirstClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		tr := newTrain(t, eng, 2)
		first, p, killed := tr.held(), filepath.Join(tr.cfg, "session.json"), []byte(nil)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		tr.line.before = func(call string) {
			if call == takeover(tr.keys[0]) && killed == nil {
				killed, _ = os.ReadFile(p)
				stop()
			}
		}
		tr.line.loses(func(call string) loss {
			if call == takeover(tr.keys[0]) {
				return lost
			}
			return arrives
		})
		runCtx(t, ctx, nil, "--config-dir", tr.cfg, "session", "start", "--role", "PA=implementer", "--rotate")
		tr.line.loses(nil)
		writePrivate(t, p, string(killed))
		tr.w.Lead().Call("session.revoke", apitest.P{"id": first}, map[string]any{"reason": "A test."}).WantSuccess(t)
		r := tr.rotate()
		for _, k := range tr.keys {
			if r.code != 1 || !strings.Contains(r.stderr, k+" (") {
				t.Errorf("the next --rotate: exit %d; want %s named as lost\n%s%s", r.code, k, r.stdout, r.stderr)
			}
		}
	})
}

// TestRotateNamesALostTicketWithoutAWorkspace: an agent whose session acts
// in PA and PB leaves a claim in PA, loses PB, and the claim ends. The next
// --rotate, with a role in PA alone, names the ticket as lost (BAT-331).
func TestRotateNamesALostTicketWithoutAWorkspace(t *testing.T) {
	cli.SetRotateWait(t, 1500*time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
		tr := newTrainOf(t, w, a, 1, "--role", "PB=implementer")
		first, key := tr.held(), tr.keys[0]
		tr.line.answers(page(http.StatusBadGateway), takeover(key))
		r := tr.rotate("--role", "PB=implementer")
		tr.line.answers(nil)
		if r.code != 1 || tr.holder(key) != first {
			t.Fatalf("--rotate: exit %d, %s held by %q\n%s%s", r.code, key, tr.holder(key), r.stdout, r.stderr)
		}
		loseWorkspace["taken out"](t, w, a)
		w.Lead().Call("session.revoke", apitest.P{"id": first}, map[string]any{"reason": "A test."}).WantSuccess(t)
		if r := tr.rotate(); r.code != 1 || !strings.Contains(r.stderr, key+" (its claim ended") {
			t.Errorf("--rotate without PB: exit %d; want %s named as lost\n%s%s", r.code, key, r.stdout, r.stderr)
		}
	})
}

// TestReplaceWithoutTheClaims: --replace ends the held session only when it
// has read that it holds no claim, or the server refuses that session
// itself: an answer that says nothing of its claims leaves it live.
func TestReplaceWithoutTheClaims(t *testing.T) {
	cli.SetRotateWait(t, 1500*time.Millisecond)
	cli.SetEdgeDelay(t, time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		lost := func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
		answers := map[string]http.HandlerFunc{"no answer": lost}
		maps.Copy(answers, notOfTheClaim)
		for name, answer := range answers {
			t.Run(name, func(t *testing.T) {
				tr := newTrain(t, eng, 1)
				first, key := tr.held(), tr.keys[0]
				tr.line.answers(answer, "GET /v1/workspaces/PA/tickets")
				r := tr.run("session", "start", "--role", "PA=implementer", "--replace")
				tr.line.answers(nil)
				if r.code == 0 || tr.holder(key) != first || tr.held() != first || !strings.Contains(r.stderr, "session "+first) || !strings.Contains(r.stderr, "no session was started") {
					t.Errorf("--replace, its claims not read: exit %d, %s held by %q; want session %s left alone\n%s%s", r.code, key, tr.holder(key), first, r.stdout, r.stderr)
				}
			})
		}
	})
}
