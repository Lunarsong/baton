package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

// baton needs (BAT-240). The tests against a stand-in check what it asks,
// prints and saves for each answer; those through the app run the commands
// it prints and read a long news to its end.

// needsFake stands in for needs.get: it answers the nth call (from 1) with
// answer's, and keeps each query.
type needsFake struct {
	*httptest.Server
	mu    sync.Mutex
	asked []url.Values
}

func newNeedsFake(t *testing.T, answer func(w http.ResponseWriter, q url.Values, n int)) *needsFake {
	t.Helper()
	f := &needsFake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked = append(f.asked, r.URL.Query())
		n := len(f.asked)
		f.mu.Unlock()
		answer(w, r.URL.Query(), n)
	}))
	t.Cleanup(f.Close)
	return f
}

// sent is the nth query (from 1), as KEY=value pairs in order.
func (f *needsFake) sent(n int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n > len(f.asked) {
		return ""
	}
	s, _ := url.QueryUnescape(f.asked[n-1].Encode())
	return s
}

// needsAnswer is an answer with sections, at next_since next of epoch ep1.
func needsAnswer(next string, more map[string]any, sections ...map[string]any) map[string]any {
	out := map[string]any{"counts": map[string]any{"total": 0}, "epoch": "ep1", "next_since": next, "sections": sections}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// newsSection is n news rows numbered from first, with more left.
func newsSection(first, n, more int) map[string]any {
	rows := []any{}
	for i := range n {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("e3.%d", first+i), "at": 1, "source": "question_answered", "workspace": "PA", "ticket": "PA-12",
			"object": "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "actor": "impl-2", "what": fmt.Sprintf("answer %d", first+i), "read": "entry.get"})
	}
	return map[string]any{"section": "news", "count": n + more, "more": more, "checks": rows}
}

// needsPlace is the place saved under key.
func needsPlace(t *testing.T, cfg, key string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, "needs-cursors.json"))
	if err != nil {
		return ""
	}
	var all map[string]struct{ Epoch, After string }
	decode(t, string(b), &all)
	if all[key].After == "" {
		return ""
	}
	return all[key].Epoch + " " + all[key].After
}

const (
	question1 = "e_01JA6Z3E4M7Q8R2S5T6V7W8XA0"
	answered1 = "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
)

// picture is the design's answer, with a mention besides.
func picture() map[string]any {
	return needsAnswer("PA:1290,PB:91,PC:9", map[string]any{"heads": map[string]any{"PA": 1290, "PB": 91}, "left_out": []string{"PC"}, "answer_with": api.AnswerWith("object")},
		map[string]any{"section": "news", "count": 3, "more": 0, "checks": []any{
			map[string]any{"id": "e3.1204", "at": 1, "source": "answered", "workspace": "PA", "object": "PA-D41", "actor": "lead", "option": "B",
				"answer": "Gift cards first", "what": "Which ships first?", "read": "decision.get"},
			map[string]any{"id": "e3.1233", "at": 2, "source": "question_answered", "workspace": "PA", "ticket": "PA-12", "object": answered1,
				"actor": "impl-2", "what": "Yes, the export includes refunds.", "read": "entry.get"},
			map[string]any{"id": "e3.1250", "at": 3, "source": "wait_satisfied", "workspace": "PA", "ticket": "PA-30", "target": "PA-28",
				"what": "your wait on PA-28 was met", "read": "ticket.get"}}},
		map[string]any{"section": "answer", "count": 1, "more": 0, "rows": []any{
			map[string]any{"section": "answer", "kind": "question", "workspace": "PA", "ticket": "PA-33", "object": question1, "by": "impl-4",
				"what": "Which currency does\nthe total use?", "since": 4, "new": true, "read": "entry.get"}}},
		map[string]any{"section": "review", "count": 1, "more": 0, "rows": []any{
			map[string]any{"section": "review", "kind": "review", "workspace": "PB", "ticket": "PB-7", "owed_by": "role:reviewer", "what": "Returns page",
				"state": "in-review", "since": 1, "read": "ticket.get"}}},
		map[string]any{"section": "check", "count": 1, "more": 0, "checks": []any{
			map[string]any{"id": "c_1", "at": 5, "source": "claim_lapsing", "workspace": "PA", "ticket": "PA-12", "what": "your claim lapses in 6 min", "read": "ticket.get"}}},
		map[string]any{"section": "fyi", "count": 1, "more": 0, "checks": []any{
			map[string]any{"id": "e3.1251", "at": 6, "source": "mention", "workspace": "PA", "ticket": "PA-40", "object": "dc_1", "actor": "rev-1",
				"entry_type": "doc_comment", "section": "h3", "what": "@impl-1 see this", "new": true, "read": "doc.read"}}})
}

const pictureText = `News (3)
  PA-D41  lead answered B, Gift cards first        baton call decision.get key=PA-D41
  PA-12   impl-2 answered you: Yes, the export includes refunds.
          baton call entry.get key=PA-12 id=e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y
  PA-30   your wait on PA-28 was met               baton call ticket.get key=PA-30
Waiting on you (3; 1 new)
  new     PA-33  impl-4 asks: Which currency does the total use?
          baton call entry.append key=PA-33 --body '{"body":"","fields":{"as_read":"e_01JA6Z3E4M7Q8R2S5T6V7W8XA0","target":"e_01JA6Z3E4M7Q8R2S5T6V7W8XA0"},"idempotency_key":"PA-33:answer:e_01JA6Z3E4M7Q8R2S5T6V7W8XA0:1290","type":"answer"}'
          PB-7   review it with review.submit: Returns page
          baton call ticket.get key=PB-7
          PA-12  your claim lapses in 6 min: renew it
          baton call claim.renew --body '{"tickets":["PA-12"]}'
FYI (1; 1 new)
  new     PA-40  rev-1 mentioned you in a doc comment: @impl-1 see this
          baton call doc.read ws=PA doc=PA-40 section=h3
  Mark read: baton call fyi.read ws=PA --body '{"seq":1290}'
PC is left out: this session does not act there.
`

// TestNeedsPicture: the design's answer prints as its picture; the first run
// asks since=session, the next from the place and epoch the answer gave,
// saved together. Off a terminal, as here, it prints the text all the same;
// with --json given the answer is printed as it came. From a server whose
// answer does not say fields.as_read, which refuses it, the command that
// answers the question names none (BAT-326; guard cli_as_read_taken).
func TestNeedsPicture(t *testing.T) {
	var raw []byte
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, n int) {
		shown := picture()
		if n == 3 {
			delete(shown, "answer_with")
		}
		raw, _ = json.Marshal(shown)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	r := run(t, "--config-dir", cfg, "needs")
	if r.code != 0 || r.stdout != pictureText || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q, printed\n%s\nwant\n%s", r.code, r.stderr, r.stdout, pictureText)
	}
	if got := f.sent(1); got != "since=session" {
		t.Errorf("the first run asked %q, want since=session alone", got)
	}
	if got := needsPlace(t, cfg, "needs"); got != "ep1 PA:1290,PB:91,PC:9" {
		t.Errorf("saved %q", got)
	}
	r = run(t, "--config-dir", cfg, "needs", "--json")
	if r.code != 0 || r.stdout != string(raw)+"\n" {
		t.Errorf("--json: exit %d, printed %s; want the answer as it came", r.code, r.stdout)
	}
	if got := f.sent(2); got != "epoch=ep1&since=PA:1290,PB:91,PC:9" {
		t.Errorf("the second run asked %q", got)
	}
	r = run(t, "--config-dir", cfg, "needs")
	if want := strings.Replace(pictureText, `"as_read":"`+question1+`",`, "", 1); r.stdout != want {
		t.Errorf("from a server that does not take as_read it printed\n%s\nwant\n%s", r.stdout, want)
	}
	st, err := os.Stat(filepath.Join(cfg, "needs-cursors.json"))
	if err != nil || st.Mode().Perm()&0o077 != 0 {
		t.Errorf("the place's file: %v, %v; want it owner-only", st, err)
	}
}

// brokenOut refuses every write, as a pipe whose reader has gone.
type brokenOut struct{}

func (brokenOut) Write([]byte) (int, error) { return 0, os.ErrClosed }

// TestNeedsSavesAfterPrinting: while the rows are not printed, the place
// stays where it was, so the next run shows them again. Guard
// cli_needs_save.
func TestNeedsSavesAfterPrinting(t *testing.T) {
	for _, form := range []string{"--json", "--json=false"} {
		f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
			writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", nil, newsSection(41, 1, 0)))
		})
		cfg := waitConfig(t, f.URL, "bt_s_fake", "")
		root := cli.NewRoot(brokenOut{}, &syncBuffer{})
		root.SetArgs([]string{"--config-dir", cfg, form, "needs"})
		if err := root.ExecuteContext(context.Background()); cli.ExitCode(err) != cli.ExitFailure {
			t.Errorf("%s: a write that failed gave exit %d (%v), want 1", form, cli.ExitCode(err), err)
		}
		if got := needsPlace(t, cfg, "needs"); got != "" {
			t.Errorf("%s: a write that failed saved the place %q", form, got)
		}
		if r := run(t, "--config-dir", cfg, form, "needs"); r.code != 0 || !strings.Contains(r.stdout, "answer 41") || f.sent(2) != "since=session" {
			t.Errorf("%s: the run after asked %q, exit %d, printed %s; want the row again", form, f.sent(2), r.code, r.stdout)
		}
	}
}

// TestNeedsExitCodes: 8 and nothing on standard output with nothing new or
// waiting, its notes on standard error and its place saved; never 8 when a
// part was left unread; 0 for a mention alone; and each refusal its own
// code, after which the place stands. Guard cli_needs_unread.
func TestNeedsExitCodes(t *testing.T) {
	cli.SetWaitBackoff(t, time.Millisecond, 5*time.Millisecond)
	none := newsSection(0, 0, 0)
	refuse := func(status int, code string, retry bool) func(http.ResponseWriter, url.Values, int) {
		return func(w http.ResponseWriter, _ url.Values, _ int) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "code": code, "detail": "x", "fix": "y", "retryable": retry, "retry_after_ms": 1})
		}
	}
	give := func(v map[string]any) func(http.ResponseWriter, url.Values, int) {
		return func(w http.ResponseWriter, _ url.Values, _ int) { writeWaitJSON(w, http.StatusOK, v) }
	}
	for _, c := range []struct {
		name          string
		answer        func(http.ResponseWriter, url.Values, int)
		code          int
		stdout, place string
		stderr        string
	}{
		{"nothing", give(needsAnswer("PA:50", nil, none)), cli.ExitNothing, "", "ep1 PA:50", "nothing is new"},
		{"nothing, one left out", give(needsAnswer("PA:50,PC:9", map[string]any{"left_out": []string{"PC"}}, none)), cli.ExitNothing, "", "ep1 PA:50,PC:9", "PC is left out: this session does not act there."},
		{"nothing, two unread", give(needsAnswer("PA:50", map[string]any{"unread": []string{"review", "check"}}, none)), cli.ExitRetryable, "", "ep1 PA:50", "too busy to read review and check. Run baton needs again"},
		{"news unread", give(map[string]any{"counts": map[string]any{}, "next_since": "PA:40", "epoch": "ep1", "unread": []string{"news"}, "sections": []any{none}}), cli.ExitRetryable, "", "ep1 PA:40", "too busy to read news"},
		{"a mention alone", give(needsAnswer("PA:50", nil, none, map[string]any{"section": "fyi", "count": 1, "more": 0, "checks": []any{map[string]any{"id": "e3.1", "at": 1,
			"source": "mention", "workspace": "PA", "ticket": "PA-7", "object": answered1, "actor": "lead", "what": "@impl-1", "read": "entry.get"}}})), 0, "FYI (1)\n", "ep1 PA:50", ""},
		{"session ended", refuse(401, "session_ended", false), cli.ExitAuth, "", "ep1 PA:40", "401 session_ended"},
		{"forbidden", refuse(403, "scope_missing", false), cli.ExitRefused, "", "ep1 PA:40", "403 scope_missing"},
		{"busy", refuse(503, "busy", true), cli.ExitRetryable, "", "ep1 PA:40", "the server answered 503 busy; trying again in"},
		{"no answer", func(w http.ResponseWriter, _ url.Values, _ int) { panic(http.ErrAbortHandler) }, cli.ExitFailure, "", "ep1 PA:40", "the server did not answer"},
		{"not needs.get's answer", func(w http.ResponseWriter, _ url.Values, _ int) { writeWaitJSON(w, http.StatusOK, []int{1}) }, cli.ExitFailure, "", "ep1 PA:40", "could not read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newNeedsFake(t, c.answer)
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "needs-cursors.json"), `{"needs":{"server":"`+f.URL+`","agent":"impl-1","epoch":"ep1","after":"PA:40"}}`)
			r := run(t, "--config-dir", cfg, "--json=false", "needs", "--timeout", "300ms")
			if r.code != c.code || c.stdout == "" && r.stdout != "" || !strings.HasPrefix(r.stdout, c.stdout) || !strings.Contains(r.stderr, c.stderr) {
				t.Errorf("exit %d, want %d\nstdout: %s\nstderr: %s; want %q", r.code, c.code, r.stdout, r.stderr, c.stderr)
			}
			if got := needsPlace(t, cfg, "needs"); got != c.place {
				t.Errorf("the place is %q, want %q", got, c.place)
			}
		})
	}
}

// TestNeedsBusyThenAnswered: a busy server is asked again, and the answer it
// then gives is printed.
func TestNeedsBusyThenAnswered(t *testing.T) {
	cli.SetWaitBackoff(t, time.Millisecond, 5*time.Millisecond)
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, n int) {
		if n <= 5 { // past the client's own four attempts
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": 503, "code": "busy", "retryable": true, "retry_after_ms": 1})
			return
		}
		writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", nil, newsSection(41, 1, 0)))
	})
	r := run(t, "--config-dir", waitConfig(t, f.URL, "bt_s_fake", ""), "--json=false", "needs", "--timeout", "20s")
	if r.code != 0 || !strings.Contains(r.stdout, "answer 41") || !strings.Contains(r.stderr, "503 busy; trying again in") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
}

// TestNeedsNotes: a restored server, a place that no longer holds, a place
// at the head and a part unread each make one plain line, after the rows;
// in JSON only the restore, which the answer does not say, on standard
// error.
func TestNeedsNotes(t *testing.T) {
	for _, c := range []struct {
		saved string
		more  map[string]any
		want  string
	}{
		{"ep0", map[string]any{"restarted": []string{"PA", "PB"}}, "The server was restored from a backup since the last run, so news starts again where this session's digest last read."},
		{"ep1", map[string]any{"restarted": []string{"PA", "PB"}}, "News of PA and PB starts again where this session's digest last read: the saved place no longer holds."},
		{"ep1", map[string]any{"from_head": []string{"PA"}}, "News of PA starts now: with no session there is no earlier place to start from."},
		{"ep1", map[string]any{"left_out": []string{"PC", "PD", "PE"}}, "PC, PD and PE are left out: this session does not act there."},
		{"ep1", map[string]any{"unread": []string{"review"}}, "The server was too busy to read review. Run baton needs again to see what is there."},
	} {
		f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
			writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", c.more, newsSection(41, 1, 0)))
		})
		for _, form := range []string{"--json=false", "--json"} {
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			writePrivate(t, filepath.Join(cfg, "needs-cursors.json"), `{"needs":{"server":"`+f.URL+`","agent":"impl-1","epoch":"`+c.saved+`","after":"PA:40"}}`)
			r := run(t, "--config-dir", cfg, form, "needs")
			lines := outLines(r.stdout)
			if r.code != 0 || needsPlace(t, cfg, "needs") != "ep1 PA:41" {
				t.Errorf("%s, %v: exit %d, place %q", form, c.more, r.code, needsPlace(t, cfg, "needs"))
			}
			if form == "--json=false" && (lines[len(lines)-1] != c.want || r.stderr != "") {
				t.Errorf("%v: printed\n%s\nstderr %q; want last %q", c.more, r.stdout, r.stderr, c.want)
			}
			if form == "--json" && (r.stderr != "") != (c.saved == "ep0") {
				t.Errorf("%v in JSON: stderr %q", c.more, r.stderr)
			}
		}
	}
}

// TestNeedsRepliesUnread: a run that could not read what the agent asked
// forgets no reply it was shown.
func TestNeedsRepliesUnread(t *testing.T) {
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
		writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", map[string]any{"unread": []string{"asked"}}, newsSection(41, 1, 0)))
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	writePrivate(t, filepath.Join(cfg, "needs-cursors.json"), `{"needs":{"server":"`+f.URL+`","agent":"impl-1","epoch":"ep1","after":"PA:40","replies":{"`+question1+`":"`+answered1+`"}}}`)
	r := run(t, "--config-dir", cfg, "needs")
	b, err := os.ReadFile(filepath.Join(cfg, "needs-cursors.json"))
	if r.code != 0 || err != nil || !strings.Contains(string(b), answered1) {
		t.Errorf("exit %d, %v, the file:\n%s", r.code, err, b)
	}
}

// TestNeedsDamagedPlace: a file of places that cannot be read ends the run
// before it asks, saying to remove it, which the session outlives; with the
// file gone the next run starts where the digest last read.
func TestNeedsDamagedPlace(t *testing.T) {
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
		writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", nil, newsSection(41, 1, 0)))
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	file := filepath.Join(cfg, "needs-cursors.json")
	writePrivate(t, file, `{"needs":{"server":"`)
	r := run(t, "--config-dir", cfg, "needs")
	if r.code != cli.ExitFailure || r.stdout != "" || !strings.Contains(r.stderr, "remove it and run this again") || strings.Contains(r.stderr, "session") || f.sent(1) != "" {
		t.Errorf("exit %d, asked %q\nstdout: %s\nstderr: %s", r.code, f.sent(1), r.stdout, r.stderr)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if r := run(t, "--config-dir", cfg, "needs"); r.code != 0 || f.sent(1) != "since=session" || needsPlace(t, cfg, "needs") != "ep1 PA:41" {
		t.Errorf("with the file gone: exit %d, asked %q, place %q", r.code, f.sent(1), needsPlace(t, cfg, "needs"))
	}
}

// TestNeedsOwnPlace: each session name, each agent and each server has a
// place of its own, so what one was shown is not hidden from another.
// Guard cli_needs_own_place.
func TestNeedsOwnPlace(t *testing.T) {
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
		writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", nil, newsSection(41, 1, 0)))
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	b, err := os.ReadFile(filepath.Join(cfg, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(cfg, "session-review.json"), string(b))
	saved := "epoch=ep1&since=PA:41"
	n := 0
	check := func(what, want string, args ...string) {
		t.Helper()
		n++
		if r := run(t, append([]string{"--config-dir", cfg, "needs"}, args...)...); r.code != 0 || f.sent(n) != want {
			t.Errorf("%s asked %q, exit %d; want %q", what, f.sent(n), r.code, want)
		}
	}
	check("the first run", "since=session")
	check("the next", saved)
	check("a session of another name", "since=session", "--session", "review")
	check("its next", saved, "--session", "review")
	writePrivate(t, filepath.Join(cfg, "session.json"), strings.Replace(string(b), `"impl-1"`, `"impl-2"`, 1))
	check("another agent in this directory", "since=session")
	check("its next", saved)
	writePrivate(t, filepath.Join(cfg, "needs-cursors.json"), `{"needs":{"server":"https://other.example","agent":"impl-2","epoch":"ep1","after":"PA:9"}}`)
	check("another server's place", "since=session")
}

// TestNeedsOldServer: a server whose answer or refusal shows that needs.get
// has no since ends it with exit 2 and what to call instead; no place is
// saved.
func TestNeedsOldServer(t *testing.T) {
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
		writeWaitJSON(w, http.StatusOK, map[string]any{"counts": map[string]any{"total": 1}, "sections": []any{}})
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	r := run(t, "--config-dir", cfg, "needs")
	if r.code != cli.ExitRefused || r.stdout != "" || !strings.Contains(r.stderr, "baton call needs.get") || needsPlace(t, cfg, "needs") != "" {
		t.Errorf("exit %d, place %q\nstdout: %s\nstderr: %s", r.code, needsPlace(t, cfg, "needs"), r.stdout, r.stderr)
	}
}

// printed is every command in a run's text, as the arguments a shell gives
// baton.
func printed(t *testing.T, text string) [][]string {
	t.Helper()
	var out [][]string
	for _, l := range regexp.MustCompile(`baton call .*`).FindAllString(text, -1) {
		call, body, quoted := strings.Cut(strings.TrimPrefix(l, "baton "), " --body ")
		args := strings.Fields(call)
		if quoted {
			if len(body) < 2 || strings.Count(body, "'") != 2 {
				t.Fatalf("a body a shell reads otherwise: %s", l)
			}
			args = append(args, "--body", strings.Trim(body, "'"))
		}
		out = append(out, args)
	}
	return out
}

// TestNeedsCommandsRun: every command a run prints is run as printed: the
// reads and the renewal answer, an answer is refused only for want of its
// words and with them settles the question, and a mention marked read is
// gone; the next run then lists what is left and no news twice.
func TestNeedsCommandsRun(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		cfg := agentConfig(t, w, impl)
		var made api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Export the orders",
			"summary": map[string]any{"goal": "The export runs each night."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		tk := made.Ticket.Key
		write := func(c *apitest.Client, body map[string]any) string {
			var e api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": tk}, body).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		lead.Call("ticket.transition", apitest.P{"key": tk}, map[string]any{"expected_version": made.Ticket.Version, "to": "ready"}).WantStatus(t, http.StatusOK)
		impl.Call("claim.take", apitest.P{"key": tk}, map[string]any{"move_to": "in-progress", "expected_version": 2, "ttl_s": 900}).WantSuccess(t)
		w.Advance(11 * time.Minute)
		d := raiseFor(t, impl, 1)
		mine := write(impl, map[string]any{"type": "question", "body": "Which orders?", "fields": map[string]any{"addressee": "lead"}, "idempotency_key": "q1"})
		if r := run(t, "--config-dir", cfg, "--json=false", "needs"); r.code != 0 || strings.Contains(r.stdout, "News") || !strings.Contains(r.stdout, "renew it") {
			t.Fatalf("before anything happened: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		w.Advance(time.Second)
		answer(t, w, d, "Once.")
		write(lead, map[string]any{"type": "answer", "body": "Paid ones.", "fields": map[string]any{"target": mine}})
		write(lead, map[string]any{"type": "question", "body": "Does it include the customer's refunds?", "fields": map[string]any{"addressee": "impl-1"}})
		write(lead, map[string]any{"type": "note", "body": "@impl-1 the sample file is up."})
		lead.Call("wait.add", apitest.P{"key": tk}, map[string]any{"kind": "actor", "target": "impl-1", "reason": "Send the sample"}).WantStatus(t, http.StatusCreated)
		r := run(t, "--config-dir", cfg, "--json=false", "needs")
		t.Logf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
		if r.code != 0 || !strings.HasPrefix(r.stdout, "News (2)\n") || !strings.Contains(r.stdout, "Waiting on you (") {
			t.Fatal("want 2 news rows, and rows waiting")
		}
		if !strings.Contains(r.stdout, `"fields":{"as_read":"e_`) {
			t.Error("the command that answers the question does not name the words it answers (BAT-326)")
		}
		ops := []string{}
		for _, args := range printed(t, r.stdout) {
			op := args[1]
			ops = append(ops, op)
			got := run(t, append([]string{"--config-dir", cfg}, args...)...)
			if op == "entry.append" {
				if got.code != cli.ExitRefused || !strings.Contains(got.stdout, "required_fields_missing") {
					t.Errorf("the answer or the result with no words: exit %d %s", got.code, got.stdout)
				}
				args[len(args)-1] = strings.Replace(args[len(args)-1], `"body":""`, `"body":"Yes, all of them."`, 1)
				got = run(t, append([]string{"--config-dir", cfg}, args...)...)
			}
			if got.code != 0 {
				t.Errorf("%q: exit %d %s%s", args, got.code, got.stdout, got.stderr)
			}
		}
		slices.Sort(ops)
		if want := []string{"claim.renew", "decision.get", "entry.append", "entry.append", "entry.get", "entry.get", "fyi.read"}; !slices.Equal(ops, want) {
			t.Errorf("the commands call %q, want %q", ops, want)
		}
		r = run(t, "--config-dir", cfg, "--json=false", "needs")
		if r.code != cli.ExitNothing || r.stdout != "" {
			t.Errorf("after them: exit %d\n%s%s\nwant nothing: the wait closed with its result", r.code, r.stdout, r.stderr)
		}
	})
}

// TestNeedsLongNews: 125 news rows come 100 in one run, the rest in the
// next, each once and in order, with how many are left; in JSON 20 a run.
// Another agent's directory on this host keeps a place of its own. The
// refusal of a parameter a server does not take is read as an older server's.
func TestNeedsLongNews(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl, other := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off")), w.Agent("impl-2", "box-a", "implementer", apitest.WithBinding("off"))
		d, cfg, cfg2 := raiseFor(t, impl, 1), agentConfig(t, w, impl), agentConfig(t, w, other)
		for _, c := range []string{cfg, cfg2} {
			if r := run(t, "--config-dir", c, "needs"); r.code != cli.ExitNothing || r.stdout != "" {
				t.Fatalf("before anything happened: exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
		}
		before := needsPlace(t, cfg2, "needs")
		ctx, pa := context.Background(), w.WS(apitest.PA)
		exec := func(stmt string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, stmt, args...); err != nil {
				t.Fatal(err)
			}
		}
		var head int64
		var id string
		if err := w.Store().R.QueryRowContext(ctx, `SELECT w.event_seq, d.id FROM workspace w JOIN decision d ON d.workspace_id = w.id WHERE w.id = ?`, pa).Scan(&head, &id); err != nil {
			t.Fatal(err)
		}
		for i := int64(1); i <= 125; i++ {
			exec(`INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash, redacted)
				VALUES (?, ?, ?, ?, 'human', '{"handle":"lead"}', 'decision.answered', 'decision', ?, 1, ?, '', '', '', 0)`, pa, head+i, w.Clock.NowMs(), w.ActorID(apitest.LeadHandle), id,
				fmt.Sprintf(`{"key":%q,"kind":"change","text":"answer %d"}`, d, i))
			exec(`INSERT INTO event_audience (workspace_id, seq, party) VALUES (?, ?, ?)`, pa, head+i, "actor:"+w.ActorID("impl-1"))
		}
		exec(`UPDATE workspace SET event_seq = ?, head_hash = '' WHERE id = ?`, head+125, pa)

		told := func(r result) (got []int) {
			for _, m := range regexp.MustCompile(`answer (\d+)`).FindAllStringSubmatch(r.stdout, -1) {
				n, _ := strconv.Atoi(m[1])
				got = append(got, n)
			}
			return got
		}
		want := func(what string, r result, from, to int) {
			t.Helper()
			all := []int{}
			for i := from; i <= to; i++ {
				all = append(all, i)
			}
			if got := told(r); r.code != 0 || !slices.Equal(got, all) {
				t.Errorf("%s: exit %d, answers %v, want %d to %d\n%s", what, r.code, got, from, to, r.stderr)
			}
		}
		place, err := os.ReadFile(filepath.Join(cfg, "needs-cursors.json"))
		if err != nil {
			t.Fatal(err)
		}
		r := run(t, "--config-dir", cfg, "--json=false", "needs")
		want("the first run", r, 1, 100)
		if !strings.HasPrefix(r.stdout, "News (125)\n") || !strings.Contains(r.stdout, "\n  25 more: run baton needs again, which goes on from here.\n") {
			t.Errorf("the first run says neither 125 nor 25 more:\n%s", r.stdout[:200])
		}
		r = run(t, "--config-dir", cfg, "--json=false", "needs")
		want("the second", r, 101, 125)
		if !strings.HasPrefix(r.stdout, "News (25)\n") || strings.Contains(r.stdout, " more:") {
			t.Errorf("the second run's heading or count:\n%s", r.stdout)
		}
		if r = run(t, "--config-dir", cfg, "needs"); r.code != cli.ExitNothing || r.stdout != "" {
			t.Errorf("the third: exit %d\n%s", r.code, r.stdout)
		}

		// The same news in JSON, one answer a run.
		writePrivate(t, filepath.Join(cfg, "needs-cursors.json"), string(place))
		for from := 1; from <= 125; from += 20 {
			want("in JSON", run(t, "--config-dir", cfg, "needs", "--json"), from, min(from+19, 125))
		}
		if got := needsPlace(t, cfg2, "needs"); got != before {
			t.Errorf("impl-2's place moved from %q to %q", before, got)
		}
		if r := run(t, "--config-dir", cfg2, "needs"); r.code != cli.ExitNothing {
			t.Errorf("impl-2 is told impl-1's news: exit %d\n%s", r.code, r.stdout)
		}

		// The words a server refuses a parameter it does not take with.
		res := impl.CallQuery("needs.get", nil, url.Values{"sinse": {"session"}}, nil)
		old := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(res.Status)
			_, _ = w.Write([]byte(strings.ReplaceAll(string(res.Body), "sinse", "since")))
		})
		if r := run(t, "--config-dir", waitConfig(t, old.URL, "bt_s_fake", ""), "needs"); r.code != cli.ExitRefused || r.stdout != "" || !strings.Contains(r.stderr, "older than this baton") {
			t.Errorf("an older server's refusal, %d %s: exit %d\n%s%s", res.Status, res.Body, r.code, r.stdout, r.stderr)
		}
	})
}

// TestNeedsRows: every kind of row prints its words on one line, a redacted
// one and one of a kind this client does not know included, and each
// command names its operation's own parameters.
func TestNeedsRows(t *testing.T) {
	news := func(source, key string, more map[string]any) map[string]any {
		r := map[string]any{"id": "e3.1", "at": 1, "source": source, "workspace": "PA", "actor": "lead", "read": "ticket.get", "ticket": key}
		if strings.Contains(key, "-D") {
			r["ticket"], r["object"], r["read"], r["what"] = "", key, "decision.get", "Which first?"
		}
		for k, v := range more {
			r[k] = v
		}
		return r
	}
	owed := func(kind, read string, more map[string]any) map[string]any {
		r := map[string]any{"section": "decide", "kind": kind, "workspace": "PA", "ticket": "PA-7", "by": "rev-1", "what": "The words", "since": 1, "read": read}
		for k, v := range more {
			r[k] = v
		}
		return r
	}
	f := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, n int) {
		if n > 1 { // the commands
			writeWaitJSON(w, http.StatusOK, map[string]any{})
			return
		}
		writeWaitJSON(w, http.StatusOK, needsAnswer("PA:50", nil,
			map[string]any{"section": "news", "count": 24, "more": 0, "checks": []any{
				news("answered", "PA-D1", map[string]any{"answer": "Neither"}), news("answered", "PA-D2", map[string]any{"what": ""}),
				news("default_applied", "PA-D3", map[string]any{"option": "A", "answer": "Discount first"}), news("delegated", "PA-D4", map[string]any{"answer": "pat"}),
				news("ratified", "PA-D5", nil), news("overridden", "PA-D6", nil), news("superseded", "PA-D7", map[string]any{"target": "PA-D9"}),
				news("moot", "PA-D8", nil), news("stood", "PA-D9", nil), news("wait_closed", "PA-1", nil),
				news("wait_cancelled", "PA-2", map[string]any{"what": "your wait on PA-3 was cancelled: Not needed"}),
				news("claim_lost", "PA-3", map[string]any{"code": "expired", "actor": "", "what": "your claim lapsed"}),
				news("claim_lost", "PA-4", map[string]any{"code": "taken_over", "what": "your claim was taken over: Needed today"}),
				news("claim_lost", "PA-5", map[string]any{"code": "broken", "what": "your claim was broken"}),
				news("claim_lost", "PA-6", map[string]any{"code": "broken"}),
				news("overridden", "PA-D10", map[string]any{"option": "B", "answer": "Gift cards first"}),
				news("withdrawn", "PA-D11", map[string]any{"reason": "The export is dropped."}), news("withdrawn", "PA-D12", nil),
				news("reclassified", "PA-D13", map[string]any{"answer": "business", "target": "PA-D14"}), news("reclassified", "PA-D15", map[string]any{"answer": "business"}),
				news("claim_lost", "PA-10", map[string]any{"code": "moved", "what": "your claim ended: the ticket was moved to ready: Not yet"}),
				news("claim_lost", "PA-11", map[string]any{"code": "closed", "what": "your claim ended: the ticket was closed"}),
				news("claim_lost", "PA-12", map[string]any{"code": "closed", "actor": "", "what": "your claim ended: the ticket was closed"}),
				news("moon_phase", "PA-7", map[string]any{"what": "It is full", "read": "moon.get"})}},
			map[string]any{"section": "decide", "count": 16, "more": 4, "rows": []any{
				owed("decision", "decision.get", map[string]any{"object": "PA-D1"}), owed("decision", "decision.get", map[string]any{"object": "PA-D2", "lean": true, "shared_by": "lead"}),
				owed("decision", "decision.get", map[string]any{"object": "PA-D3", "lean": true}), owed("ratification", "decision.get", map[string]any{"object": "PA-D4"}),
				owed("proposal", "proposal.get", map[string]any{"object": "PA-P5", "what": "focus.change: Gift cards ship"}), owed("approval", "ticket.get", nil),
				owed("approval", "ticket.get", map[string]any{"ticket": "PA-6", "owed_by": "lead", "asked_by": "lead"}),
				owed("enrolment_request", "enrolment.get", map[string]any{"ticket": "", "object": "er_1"}), owed("actor", "wait.get", map[string]any{"waits": []string{"w_1"}}),
				owed("ticket", "wait.get", map[string]any{"waits": []string{"w_2"}}), owed("items", "item.list", nil), owed("review", "ticket.get", nil),
				owed("moon", "wait.get", nil)}},
			map[string]any{"section": "check", "count": 3, "more": 0, "checks": []any{
				news("behind", "PA-8", map[string]any{"what": "you worked on it", "move": "move it to in-progress"}),
				news("behind", "PA-10", map[string]any{"what": "PA-10 was approved and is not closed", "move": "move it to done"}), news("steps_without_tickets", "PA-9", map[string]any{"read": "", "what": "3 steps have no ticket"})}},
			map[string]any{"section": "fyi", "count": 14, "more": 11, "checks": []any{
				news("mention", "PA-1", map[string]any{"what": "@impl-1", "entry_type": "summary", "read": "summary.get", "section": "goal"}),
				news("mention", "PA-2", map[string]any{"what": "@impl-1", "entry_type": "step", "read": "item.get", "object": "i_1"}),
				news("mention", "PA-3", map[string]any{"what": "@impl-1", "entry_type": "note", "read": "entry.get", "object": "e_1"})}}))
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	r := run(t, "--config-dir", cfg, "--json=false", "needs")
	const want = `News (24)
  PA-D1   lead answered: Neither                   baton call decision.get key=PA-D1
  PA-D2   lead answered                            baton call decision.get key=PA-D2
  PA-D3   its default was applied: A, Discount first
          baton call decision.get key=PA-D3
  PA-D4   lead passed it on to pat: Which first?   baton call decision.get key=PA-D4
  PA-D5   lead ratified it: Which first?           baton call decision.get key=PA-D5
  PA-D6   lead overrode its answer: Which first?   baton call decision.get key=PA-D6
  PA-D7   superseded by PA-D9: Which first?        baton call decision.get key=PA-D7
  PA-D8   no longer needed: Which first?           baton call decision.get key=PA-D8
  PA-D9   its answer stands: Which first?          baton call decision.get key=PA-D9
  PA-1    your wait was closed by hand             baton call ticket.get key=PA-1
  PA-2    your wait on PA-3 was cancelled: Not needed
          baton call ticket.get key=PA-2
  PA-3    your claim lapsed                        baton call ticket.get key=PA-3
  PA-4    your claim was taken over by lead: Needed today
          baton call ticket.get key=PA-4
  PA-5    your claim was broken by lead            baton call ticket.get key=PA-5
  PA-6    you lost your claim                      baton call ticket.get key=PA-6
  PA-D10  lead overrode its answer: B, Gift cards first
          baton call decision.get key=PA-D10
  PA-D11  lead withdrew it: The export is dropped. (Which first?)
          baton call decision.get key=PA-D11
  PA-D12  lead withdrew it: Which first?           baton call decision.get key=PA-D12
  PA-D13  lead changed its kind to business, and PA-D14 takes its place: Which first?
          baton call decision.get key=PA-D13
  PA-D15  lead changed its kind to business: Which first?
          baton call decision.get key=PA-D15
  PA-10   your claim ended: lead moved the ticket to ready: Not yet
          baton call ticket.get key=PA-10
  PA-11   your claim ended: lead closed the ticket
          baton call ticket.get key=PA-11
  PA-12   your claim ended: the server closed the ticket
          baton call ticket.get key=PA-12
  PA-7    moon phase: It is full
Waiting on you (19)
          PA-D1  rev-1 asks you to decide: The words      baton call decision.get key=PA-D1
          PA-D2  lead asks your view: The words           baton call decision.get key=PA-D2
          PA-D3  rev-1 asks your view: The words          baton call decision.get key=PA-D3
          PA-D4  ratify or override: The words            baton call decision.get key=PA-D4
          PA-P5  rev-1 proposes focus.change: Gift cards ship
          baton call proposal.get key=PA-P5
          PA-7   approve it or send it back: The words    baton call ticket.get key=PA-7
          PA-6   approve what lead asked for or send it back: The words
          baton call ticket.get key=PA-6
          PA     The words                                baton call enrolment.get id=er_1
          PA-7   rev-1 waits on you: The words
          baton call entry.append key=PA-7 --body '{"body":"","idempotency_key":"PA-7:result:w_1","satisfies":["w_1"],"type":"note"}'
          PA-7   The words                                baton call wait.get key=PA-7 id=w_2
          PA-7   The words                                baton call item.list key=PA-7
          PA-7   review it with review.submit: The words  baton call ticket.get key=PA-7
          PA-7   The words
          4 more: baton call needs.get section=decide
          PA-8   you worked on it: move it to in-progress
          baton call ticket.get key=PA-8
          PA-10  was approved and is not closed: move it to done
          baton call ticket.get key=PA-10
          PA-9   3 steps have no ticket
FYI (14)
          PA-1  lead mentioned you in a summary: @impl-1
          baton call summary.get key=PA-1
          PA-2  lead mentioned you in a step: @impl-1    baton call item.get key=PA-2 id=i_1
          PA-3  lead mentioned you in a note: @impl-1    baton call entry.get key=PA-3 id=e_1
          11 more: baton call needs.get section=fyi
`
	if r.code != 0 || r.stdout != want {
		t.Fatalf("exit %d, stderr %q, printed\n%s\nwant\n%s", r.code, r.stderr, r.stdout, want)
	}
	for _, args := range printed(t, r.stdout) {
		if r := run(t, append([]string{"--config-dir", cfg}, args...)...); r.code != 0 {
			t.Errorf("%q: exit %d %s", args, r.code, r.stderr)
		}
	}
}

// TestNeedsUnnamedQuestion (BAT-310): a question that names no one tells
// the coordinator that has it why, and how to send it on to a person; any
// other question's row is as it was.
func TestNeedsUnnamedQuestion(t *testing.T) {
	r := api.OwedRow{Kind: "question", By: "impl-4", What: "Which currency does the total use?", Why: api.AskedCoordinator}
	want := "impl-4 asks, naming no one, so it is yours as a coordinator: Which currency does the total use? (For a person to answer? " +
		"Ask them with a question of your own that names them in fields.addressee, then answer this with what they say.)"
	if got := cli.OwedWords(r); got != want {
		t.Errorf("a coordinator reads %q, want %q", got, want)
	}
	r.Why = api.AskedMentioned
	if got := cli.OwedWords(r); got != "impl-4 asks: Which currency does the total use?" {
		t.Errorf("one it mentions reads %q", got)
	}
}
