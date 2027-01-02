package cli_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// What happens to a request on a line (line.lose).
type loss int

const (
	arrives    loss = iota
	lost            // the request never reaches the server
	answerLost      // the server does what was asked, and its answer is lost
)

// line stands between the command line and a server, as a train's network
// does: it loses what lose says.
type line struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
	lose func(call string) loss
}

// newLine is a line to server that loses nothing yet.
func newLine(t *testing.T, server string) *line {
	t.Helper()
	to, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(to) }}
	l := &line{}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := r.Method + " " + r.URL.Path
		l.mu.Lock()
		l.seen = append(l.seen, call)
		what := arrives
		if l.lose != nil {
			what = l.lose(call)
		}
		l.mu.Unlock()
		switch what {
		case arrives:
			proxy.ServeHTTP(w, r)
			return
		case answerLost:
			proxy.ServeHTTP(httptest.NewRecorder(), r)
		case lost:
			_, _ = io.Copy(io.Discard, r.Body)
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
	l.lose, l.seen = f, nil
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
	a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
	tr := &train{t: t, w: w, a: a, line: newLine(t, w.URL), cfg: enrolledAs(t, w, a)}
	creds, err := os.ReadFile(filepath.Join(tr.cfg, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(tr.cfg, "credentials.json"), strings.ReplaceAll(string(creds), w.URL, tr.line.URL))
	tr.must("session", "start", "--role", "PA=implementer")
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
					first, third, left, down := tr.held(), takeover(tr.keys[2]), c.times, false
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
					if r := run(t, strings.Fields(cmd)...); r.code != 0 || !strings.Contains(r.stdout, tr.keys[2]) {
						t.Fatalf("baton %s: exit %d\n%s%s", cmd, r.code, r.stdout, r.stderr)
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
		first := tr.held()
		tr.line.loses(nil)
		r := tr.rotate("--json=false")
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
