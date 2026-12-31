package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/edgetest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// baton wait (slice 2c plan, section 7; R93 as hardened, extended and
// settled; rulings 25 and 34). The tests against a server stand-in check
// what each call asks and how each answer ends the wait; those through the
// app check that it wakes within 2 s of a person's answer and resumes from
// its cursor.

// waitCall is one request the wait stand-in received.
type waitCall struct {
	path  string
	query url.Values
	at    time.Time
}

// waitFake stands in for the server's event.list and event.read. answer,
// when set, answers the nth call (from 1); otherwise each call is held for
// its wait and answered with an empty page at head.
type waitFake struct {
	*httptest.Server
	mu     sync.Mutex
	calls  []waitCall
	head   int64
	epoch  string
	review int           // needs.get's counts.review, which the owed hint reads (R358)
	since  bool          // needs.get takes since, as an older server's does not
	asked  []api.OwedRow // needs.get's Answer, which a look reads, askedPage rows a page
	// looks counts those reads; asked is there from the read fromLook on,
	// and lookIn is their look_again_s.
	looks, fromLook int
	askedPage       int
	lookIn          int64
	answer          func(w http.ResponseWriter, r *http.Request, n int) bool
}

func newWaitFake(t *testing.T) *waitFake {
	t.Helper()
	f := &waitFake{head: 40, epoch: "ep1"}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *waitFake) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v1/needs" { // the owed hint's read, not an event call
		f.mu.Lock()
		review, since, asked, lookIn, next := f.review, f.since, f.asked, f.lookIn, ""
		if r.URL.Query().Get("section") == api.SectionAnswer {
			if f.looks++; f.looks < f.fromLook {
				asked = nil
			}
			asked, next = askedAt(asked, f.askedPage, r.URL.Query().Get("cursor"))
		}
		f.mu.Unlock()
		if r.URL.Query().Get("section") == api.SectionAnswer {
			writeWaitJSON(w, http.StatusOK, api.NeedsGetOut{Sections: []api.NeedsSection{{Section: api.SectionAnswer, Count: len(asked), Rows: asked, NextCursor: next}}, LookAgainS: lookIn})
			return
		}
		if r.URL.Query().Has("since") && !since {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": 400, "code": "validation_failed", "field": "since",
				"detail": "The request does not match the operation's schema: since: unknown query parameter."})
			return
		}
		switch review { // -1: the read fails; -2: a busy server left Review unread
		case -1:
			writeWaitJSON(w, http.StatusInternalServerError, map[string]any{"title": "Internal Server Error"})
		case -2:
			writeWaitJSON(w, http.StatusOK, map[string]any{"counts": map[string]any{"review": 0}, "unread": []string{"review"}})
		default:
			writeWaitJSON(w, http.StatusOK, map[string]any{"counts": map[string]any{"review": review}})
		}
		return
	}
	f.mu.Lock()
	f.calls = append(f.calls, waitCall{path: r.URL.Path, query: r.URL.Query(), at: time.Now()})
	n, answer, head := len(f.calls), f.answer, f.head
	f.mu.Unlock()
	if answer != nil && answer(w, r, n) {
		return
	}
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	select {
	case <-time.After(time.Duration(wait) * time.Second):
	case <-r.Context().Done():
		return
	}
	if strings.HasPrefix(r.URL.Path, "/v1/workspaces/") {
		writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": f.epoch, "events": []any{}, "next_after": head, "has_more": false, "head_seq": head})
		return
	}
	writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": f.epoch, "events": []any{}, "next_after": fmt.Sprintf("PA:%d,PB:7", head), "has_more": false})
}

// askedAt is the page of rows, n a page (0 for all), at cursor, the number
// of its first row, and the next page's.
func askedAt(rows []api.OwedRow, n int, cursor string) (page []api.OwedRow, next string) {
	from, _ := strconv.Atoi(cursor)
	rows = rows[min(from, len(rows)):]
	if n == 0 || len(rows) <= n {
		return rows, ""
	}
	return rows[:n], strconv.Itoa(from + n)
}

func (f *waitFake) seen() []waitCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]waitCall(nil), f.calls...)
}

func writeWaitJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// listPage answers an event.list page of events, numbered from first.
func listPage(w http.ResponseWriter, first, n int, more bool) {
	var events []any
	for i := range n {
		seq := first + i
		events = append(events, map[string]any{"workspace": "PA", "seq": seq, "at": 1700000000000 + seq, "type": "ticket.updated",
			"object_type": "ticket", "object": "PA-7", "actor": map[string]any{"handle": "lead", "kind": "human"}})
	}
	writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": "ep1", "events": events, "next_after": fmt.Sprintf("PA:%d,PB:7", first+n-1), "has_more": more})
}

// problem401 answers Baton's 401 with code.
func problem401(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": "Unauthorized", "status": 401, "code": code,
		"detail": "The session has ended.", "fix": "Start a new session: baton session start.", "retryable": false})
}

// waitConfig makes a configuration directory holding a session for server
// with token, and, when ca is set, its certificate file.
func waitConfig(t *testing.T, server, token, ca string) string {
	t.Helper()
	dir := newConfigDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]any{"server": server, "ca_file": ca, "credential": "connection_token", "session_token": token,
		"session": map[string]any{"id": "s_01JA6Z3E4M7Q8R2S5T6V7W7K2F", "kind": "agent_run", "actor": "impl-1",
			"acting_roles": map[string]string{"PA": "implementer"}, "started_at": 1, "expires_at": 2}})
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(dir, "session.json"), string(b))
	return dir
}

// cursors reads the saved cursors.
func cursors(t *testing.T, dir string) map[string]map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "wait-cursors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]map[string]any
	decode(t, string(b), &m)
	return m
}

// outLines splits standard output into its lines.
func outLines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// TestWaitDefaultIsAddressedToMe: with no filter, baton wait reads
// event.list addressed_to=me across the caller's workspaces, prints what
// woke it and exits 0; --all asks for everything. Guard wait_default.
func TestWaitDefaultIsAddressedToMe(t *testing.T) {
	f := newWaitFake(t)
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		listPage(w, 41, 1, false)
		return true
	}
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s")
	if r.code != 0 || len(outLines(r.stdout)) != 1 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
	c := f.seen()[0]
	if c.path != "/v1/events" || c.query.Get("addressed_to") != "me" {
		t.Fatalf("the default wait asked %s?%s; want event.list with addressed_to=me", c.path, c.query.Encode())
	}
	var e map[string]any
	decode(t, outLines(r.stdout)[0], &e)
	if e["type"] != "ticket.updated" || e["workspace"] != "PA" || e["seq"] != float64(41) {
		t.Fatalf("printed %s", r.stdout)
	}
	r = run(t, "--config-dir", cfg, "wait", "--all", "--timeout", "5s")
	if c := f.seen()[1]; r.code != 0 || c.query.Has("addressed_to") {
		t.Fatalf("--all asked %s; exit %d: %s", c.query.Encode(), r.code, r.stderr)
	}
	if r := run(t, "--config-dir", cfg, "wait", "--all", "--decision", "PA-D7"); r.code != cli.ExitRefused {
		t.Fatalf("two filters: exit %d", r.code)
	}
}

// TestWaitAllCoalesces: a burst of 50 events gives at most 20 lines and a
// count, which names where to read them all. Guard wait_all.
func TestWaitAllCoalesces(t *testing.T) {
	f := newWaitFake(t)
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if n == 1 {
			listPage(w, 41, 50, false)
			return true
		}
		return false
	}
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	before := `{"addressed-to-me":{"server":"` + f.URL + `","epoch":"ep1","after":"PA:40,PB:7","used":1},"all":{"server":"` + f.URL + `","epoch":"ep1","after":"PA:40,PB:7","used":1}}`
	writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), before)
	t0 := time.Now()
	r := run(t, "--config-dir", cfg, "wait", "--all", "--timeout", "30s")
	lines := outLines(r.stdout)
	if r.code != 0 || len(lines) != 21 {
		t.Fatalf("exit %d, %d lines\nstdout: %s\nstderr: %s", r.code, len(lines), r.stdout, r.stderr)
	}
	var count map[string]any
	decode(t, lines[20], &count)
	if count["more"] != float64(30) || count["read"] != "baton call event.list after=PA:40,PB:7" {
		t.Fatalf("the count line: %s", lines[20])
	}
	if took := time.Since(t0); took > 4*time.Second {
		t.Fatalf("--all took %s to print a burst", took)
	}
	if got := cursors(t, cfg)["all"]["after"]; got != "PA:90,PB:7" {
		t.Fatalf("the cursor after the burst is %v", got)
	}
}

// TestWaitTimeoutExits8: with nothing to come, --timeout ends the wait with
// exit 8 and nothing on standard output, and no call asks a wait past what
// --timeout leaves. Guard wait_timeout.
func TestWaitTimeoutExits8(t *testing.T) {
	f := newWaitFake(t)
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	t0 := time.Now()
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s")
	if r.code != cli.ExitNothing || r.stdout != "" || !strings.Contains(r.stderr, "nothing happened") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
	if took := time.Since(t0); took < 1500*time.Millisecond || took > 5*time.Second {
		t.Fatalf("a 2 s wait took %s", took)
	}
	for _, c := range f.seen() {
		if w, _ := strconv.Atoi(c.query.Get("wait")); w > 2 {
			t.Fatalf("a call asked wait=%d past the 2 s --timeout", w)
		}
	}
}

// TestWaitExitsOnSessionEnded: each 401 ends the wait after one call with
// exit 4 and the server's fix; it never retries one. Guard wait_fatal.
func TestWaitExitsOnSessionEnded(t *testing.T) {
	cli.SetWaitBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	for _, code := range []string{"session_ended", "token_revoked", "unauthenticated"} {
		t.Run(code, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool { problem401(w, code); return true }
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s")
			if r.code != cli.ExitAuth || len(f.seen()) != 1 || !strings.Contains(r.stderr, "401 "+code) || !strings.Contains(r.stderr, "Fix: Start a new session") {
				t.Fatalf("exit %d after %d calls\nstderr: %s", r.code, len(f.seen()), r.stderr)
			}
		})
	}
	// Any other refusal not marked retryable ends it too, with 2: a 409
	// and a 410 included.
	for _, status := range []int{http.StatusConflict, http.StatusGone, http.StatusNotFound} {
		f := newWaitFake(t)
		f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "code": "gone", "detail": "x", "fix": "y", "retryable": false})
			return true
		}
		cfg := waitConfig(t, f.URL, "bt_s_fake", "")
		if r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s"); r.code != cli.ExitRefused || len(f.seen()) != 1 {
			t.Fatalf("a %d: exit %d after %d calls: %s", status, r.code, len(f.seen()), r.stderr)
		}
	}
}

// TestWaitEndsOnWorkspaceNotInSession: event.list's 403
// workspace_not_in_session (R224, R235) with no saved cursor to leave a
// workspace out of ends the wait after one call with exit 2, its detail and
// fix printed. Guard wait_fatal.
func TestWaitEndsOnWorkspaceNotInSession(t *testing.T) {
	cli.SetWaitBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	f := newWaitFake(t)
	fix := "Start a session that also acts in PB: baton session start --replace --role PA=implementer --role PB=implementer."
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 403, "code": "workspace_not_in_session", "retryable": false,
			"detail": "impl-1's session acts in PA, not in PB.", "fix": fix, "session_workspaces": []string{"PA"}})
		return true
	}
	r := run(t, "--config-dir", waitConfig(t, f.URL, "bt_s_fake", ""), "wait", "--timeout", "2s")
	if r.code != cli.ExitRefused || len(f.seen()) != 1 || f.seen()[0].path != "/v1/events" || !strings.Contains(r.stderr, "403 workspace_not_in_session") ||
		!strings.Contains(r.stderr, "acts in PA, not in PB") || !strings.Contains(r.stderr, fix) {
		t.Fatalf("exit %d after %d calls\nstderr: %s", r.code, len(f.seen()), r.stderr)
	}
}

// TestWaitLeavesOutWorkspacesNotInSession: a saved cursor names PB, which
// the session no longer acts in (the agent narrowed it on purpose), and
// event.list answers 403 workspace_not_in_session. The wait drops PB from
// its cursor, says so in one line naming PB and how to add it back, and
// goes on waiting on PA; the saved cursor no longer names PB (R224).
// Guard wait_not_in_session.
func TestWaitLeavesOutWorkspacesNotInSession(t *testing.T) {
	f := newWaitFake(t)
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if n > 1 {
			if r.URL.Query().Get("after") != "PA:40" {
				writeWaitJSON(w, http.StatusInternalServerError, map[string]any{"after": r.URL.Query().Get("after")})
				return true
			}
			writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": "ep1", "next_after": "PA:41", "has_more": false,
				"events": []any{map[string]any{"workspace": "PA", "seq": 41, "at": 1700000000041, "type": "ticket.updated",
					"object_type": "ticket", "object": "PA-7", "actor": map[string]any{"handle": "lead", "kind": "human"}}}})
			return true
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 403, "code": "workspace_not_in_session", "retryable": false,
			"detail": "impl-1's session acts in PA, not in PB.", "session_workspaces": []string{"PA"},
			"fix": "Start a session that also acts in PB: baton session start --replace --role PA=implementer --role PB=implementer."})
		return true
	}
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), `{"addressed-to-me":{"server":"`+f.URL+`","epoch":"ep1","after":"PA:40,PB:7","used":1}}`)
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "10s")
	if r.code != 0 || len(f.seen()) != 2 || len(outLines(r.stdout)) != 1 {
		t.Fatalf("exit %d after %d calls\nstdout: %s\nstderr: %s", r.code, len(f.seen()), r.stdout, r.stderr)
	}
	want := "baton wait: this session does not act in PB, so the wait goes on without it; to wait on PB again, start a session that also acts there " +
		"(baton session start --replace, with a --role for each workspace), then run baton wait\n"
	if r.stderr != want {
		t.Errorf("stderr %q; want %q", r.stderr, want)
	}
	if got := cursors(t, cfg)["addressed-to-me"]["after"]; got != "PA:41" {
		t.Errorf("the saved cursor is %v; want PA:41", got)
	}
}

// TestWaitEndsOnASuccessNotAPage: a success of Baton's that does not read
// as a page of events (the server's API and the CLI's differ), and a 2xx
// page that is not JSON (a proxy's), each end the wait after one call with
// exit 1, as every command does (appendix A11): no wait fixes either.
// Guard wait_unreadable.
func TestWaitEndsOnASuccessNotAPage(t *testing.T) {
	cli.SetWaitBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	for _, c := range []struct {
		name, ctype, body, want string
	}{
		{"unreadable", "application/json", `{"epoch":"ep1","events":"none","next_after":"PA:3"}`, "could not read as its answer"},
		{"not JSON", "text/html", "<html>a proxy's page</html>", "but not in JSON"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newWaitFake(t)
			f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
				w.Header().Set("Content-Type", c.ctype)
				_, _ = w.Write([]byte(c.body))
				return true
			}
			cfg := waitConfig(t, f.URL, "bt_s_fake", "")
			r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s")
			if r.code != cli.ExitFailure || len(f.seen()) != 1 || !strings.Contains(r.stderr, c.want) || r.stdout != "" {
				t.Fatalf("exit %d after %d calls\nstdout: %s\nstderr: %s", r.code, len(f.seen()), r.stdout, r.stderr)
			}
		})
	}
}

// TestWaitFirstRun: with no saved cursor, the wait starts at each
// workspace's head, sending no after, and says so on standard error; it
// saves the cursor it reaches, from which the next run carries on. A
// --decision wait reads its decision first and, while it is open, waits
// from the event that read saw; one whose read fails reads PA's head.
// Guard wait_first_run.
func TestWaitFirstRun(t *testing.T) {
	f := newWaitFake(t)
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if r.URL.Path == "/v1/events" && r.URL.Query().Has("after") && r.URL.Query().Get("after") != "PA:41,PB:7" {
			listPage(w, 1, 1, false) // what a read from the start would give
			return true
		}
		if n == 1 {
			listPage(w, 41, 1, false)
			return true
		}
		return false
	}
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s")
	if r.code != 0 || !strings.Contains(r.stderr, "starting at each workspace's head") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
	for _, c := range f.seen() {
		if c.query.Has("after") {
			t.Fatalf("the first run asked after=%s; want each workspace's head", c.query.Get("after"))
		}
	}
	if got := cursors(t, cfg)["addressed-to-me"]["after"]; got != "PA:41,PB:7" {
		t.Fatalf("saved cursor %v", got)
	}
	n := len(f.seen())
	f.mu.Lock()
	f.head = 41 // where the empty pages stand
	f.mu.Unlock()
	r = run(t, "--config-dir", cfg, "wait", "--timeout", "2s")
	if c := f.seen()[n]; r.code != cli.ExitNothing || c.query.Get("after") != "PA:41,PB:7" || strings.Contains(r.stderr, "head") {
		t.Fatalf("the second run asked after=%q, exit %d: %s", c.query.Get("after"), r.code, r.stderr)
	}

	// --decision reads its decision, open at PA's event 38, then waits from there.
	f2 := newWaitFake(t)
	f2.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if r.URL.Path != "/v1/decisions/PA-D7" {
			return false
		}
		writeWaitJSON(w, http.StatusOK, map[string]any{"decision": map[string]any{"key": "PA-D7", "state": "open",
			"changed": map[string]any{"at": 1, "seq": 30, "by": map[string]any{"handle": "impl-1", "kind": "agent"}}}, "as_of_seq": 38})
		return true
	}
	cfg2 := waitConfig(t, f2.URL, "bt_s_fake", "")
	r = run(t, "--config-dir", cfg2, "wait", "--decision", "PA-D7", "--timeout", "2s")
	calls := f2.seen()
	if r.code != cli.ExitNothing || len(calls) < 2 || calls[0].path != "/v1/decisions/PA-D7" || calls[1].query.Get("after") != "38" ||
		calls[1].query.Get("decision") != "PA-D7" || !strings.Contains(r.stderr, "PA-D7 is open: waiting from PA's event 38") {
		t.Fatalf("--decision's first run: exit %d, calls %+v: %s", r.code, calls, r.stderr)
	}

	// A decision that cannot be read: PA's head, then from it.
	f3 := newWaitFake(t)
	f3.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if r.URL.Path != "/v1/decisions/PA-D7" {
			return false
		}
		writeWaitJSON(w, http.StatusNotFound, map[string]any{"code": "not_found", "status": 404})
		return true
	}
	cfg3 := waitConfig(t, f3.URL, "bt_s_fake", "")
	r = run(t, "--config-dir", cfg3, "wait", "--decision", "PA-D7", "--timeout", "2s")
	calls = f3.seen()
	var after []string
	for _, c := range calls {
		if c.path != "/v1/decisions/PA-D7" {
			after = append(after, c.query.Get("after"))
		}
	}
	if r.code != cli.ExitNothing || len(after) < 2 || after[0] != "0" || after[1] != "40" || !strings.Contains(r.stderr, "starting at PA's head") {
		t.Fatalf("--decision's first run, its decision unread: exit %d, after %v: %s", r.code, after, r.stderr)
	}
}

// TestWaitOwedHint (R358; BAT-240): a first run with no saved cursor, and a
// run whose server's epoch changed, say where to read what the agent already
// owes: baton needs; on a server whose needs.get has no since, needs.get
// when that includes a review, which owed.list never lists, and owed.list
// otherwise.
func TestWaitOwedHint(t *testing.T) {
	for _, review := range []int{0, 2, -1, -2, 1} { // -1, -2: the counts can't say (waitFake.serve); 1: a server with since
		want, not := "baton call owed.list dir=by party=me", "needs"
		if review != 0 {
			want, not = "baton call needs.get", "owed.list"
		}
		f := newWaitFake(t)
		f.review, f.since = review, review == 1
		if f.since {
			want, not = "with baton needs", "baton call"
		}
		cfg := waitConfig(t, f.URL, "bt_s_fake", "")
		r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s")
		if !strings.Contains(r.stderr, "no saved cursor") || !strings.Contains(r.stderr, want) || strings.Contains(r.stderr, not) {
			t.Errorf("%d reviews owed, a first run: exit %d: %s; want %q, not %q", review, r.code, r.stderr, want, not)
		}
		writePrivate(t, filepath.Join(cfg, "wait-cursors.json"),
			`{"addressed-to-me":{"server":"`+f.URL+`","epoch":"ep0","after":"PA:40,PB:7","used":1}}`)
		r = run(t, "--config-dir", cfg, "wait", "--timeout", "2s")
		if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "epoch changed") || !strings.Contains(r.stderr, want) ||
			strings.Contains(r.stderr, not) {
			t.Errorf("%d reviews owed, the epoch changed: exit %d: %s; want %q, not %q", review, r.code, r.stderr, want, not)
		}
	}
}

// TestWaitBacksOffWhenServerDown: while nothing answers, the wait tries
// again after a growing spacing, under one call per first spacing on
// average, saying so on standard error only, until --timeout. Guard
// wait_backoff.
func TestWaitBacksOffWhenServerDown(t *testing.T) {
	const base = 40 * time.Millisecond
	cli.SetWaitBackoff(t, base, 640*time.Millisecond)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var at []time.Time
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			at = append(at, time.Now())
			mu.Unlock()
			c.Close()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	cfg := waitConfig(t, "http://"+ln.Addr().String(), "bt_s_fake", "")
	t0 := time.Now()
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "3s")
	took := time.Since(t0)
	if r.code != cli.ExitNothing || r.stdout != "" || !strings.Contains(r.stderr, "trying again in") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(at) < 4 {
		t.Fatalf("only %d calls in %s", len(at), took)
	}
	if float64(len(at)) > float64(took)/float64(base)/4 {
		t.Fatalf("%d calls in %s: the spacing did not grow", len(at), took)
	}
	// Each wait is twice the last, within a tenth. A busy computer only
	// stretches a spacing, so each has its least, and is not held against
	// the one before.
	for i := 2; i < min(len(at), 5); i++ {
		if gap, least := at[i].Sub(at[i-1]), base*9/10<<(i-2); gap < least {
			t.Fatalf("spacing %d is %s, want at least %s: it did not grow (%v)", i-1, gap, least, at)
		}
	}
}

// TestWaitThroughTheEdge: behind the hosting step's fake of Cloudflare
// Access, no call asks a wait over 90 s whatever --timeout is; an error page
// while Baton is away backs off as a server that is down, and the wait goes
// on; Access's sign-in exits 4, its refusal 2, and a 524 that cut the
// long-poll 1 (ruling 34). Guard wait_edge.
func TestWaitThroughTheEdge(t *testing.T) {
	cli.SetEdgeDelay(t, time.Millisecond)
	cli.SetWaitBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	up := newWaitFake(t)
	var mu sync.Mutex
	event := false
	up.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		mu.Lock()
		defer mu.Unlock()
		if event && r.URL.Query().Get("wait") != "0" { // a wait's first call, which holds nothing
			listPage(w, 41, 1, false)
			return true
		}
		return false
	}
	px, err := edgetest.Start(edgetest.Options{Upstream: up.URL, ClientID: fakeID, ClientSecret: fakeSecret})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(px.Close)
	ca := filepath.Join(t.TempDir(), "proxy.pem")
	if err := px.WriteCA(ca); err != nil {
		t.Fatal(err)
	}
	cfg := waitConfig(t, px.URL, "bt_s_fake", ca)
	setAccess(t, cfg, px.URL)
	setEvent := func(v bool) { mu.Lock(); event = v; mu.Unlock() }

	// A long --timeout: the call asks 90 s, and the event answers it.
	setEvent(true)
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "10m")
	if r.code != 0 || len(outLines(r.stdout)) != 1 {
		t.Fatalf("through the edge: exit %d: %s", r.code, r.stderr)
	}
	for _, c := range up.seen() {
		if w, _ := strconv.Atoi(c.query.Get("wait")); w > 90 {
			t.Fatalf("a call asked wait=%d, past Cloudflare's limit", w)
		}
	}
	if w := up.seen()[1].query.Get("wait"); w != strconv.Itoa(int(cli.WaitCallMax/time.Second)) {
		t.Fatalf("the call after the first, which holds nothing, asked wait=%s; want 90", w)
	}

	// Error pages while Baton is away: the client's own retries spent, the
	// wait backs off and carries on, and never exits 6.
	px.Fail(http.StatusBadGateway, 8, edgetest.Before)
	r = run(t, "--config-dir", cfg, "wait", "--timeout", "20s")
	if r.code != 0 || len(outLines(r.stdout)) != 1 || !strings.Contains(r.stderr, "Cloudflare answered with its 502 page, not Baton; trying again in") {
		t.Fatalf("after error pages: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}

	// Access's refusal, and a 524 on the long-poll: a wait for some types
	// holds from its first call.
	if r := run(t, "--config-dir", cfg, "wait", "--types", "ticket.*", "--timeout", "20s"); r.code != 0 {
		t.Fatalf("a wait for some types: exit %d: %s", r.code, r.stderr)
	}
	setEvent(false)
	for _, c := range []struct {
		status, code int
		want         string
	}{
		{http.StatusForbidden, cli.ExitRefused, "Cloudflare refused GET /v1/events"},
		{524, cli.ExitFailure, "Cloudflare cut the long-poll GET /v1/events"},
	} {
		px.Fail(c.status, 1, edgetest.Before)
		r := run(t, "--config-dir", cfg, "wait", "--types", "ticket.*", "--timeout", "20s")
		if r.code != c.code || !strings.Contains(r.stderr, c.want) {
			t.Fatalf("a %d page: exit %d, want %d: %s", c.status, r.code, c.code, r.stderr)
		}
	}
	// Access's sign-in: this host's token is not the one it admits.
	px.SetToken("another-id.access", "another-secret-not-a-token")
	r = run(t, "--config-dir", cfg, "wait", "--timeout", "20s")
	if r.code != cli.ExitAuth || !strings.Contains(r.stderr, "with its sign-in") {
		t.Fatalf("Access's sign-in: exit %d: %s", r.code, r.stderr)
	}
}

// agentConfig makes a configuration directory holding a's session on w's
// server, as baton session start leaves it.
func agentConfig(t *testing.T, w *apitest.World, a *apitest.Client) string {
	t.Helper()
	return waitConfig(t, w.URL, a.Secret(), "")
}

// raiseFor raises a decision as a, addressed to lead, and returns its key.
func raiseFor(t *testing.T, a *apitest.Client, n int) string {
	t.Helper()
	var raised api.DecisionRaiseOut
	a.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("PA:wait:%d", n), "kind": "technical",
		"addressee": "lead", "question": "With a discount code and a gift card, which applies first?",
		"options": []any{map[string]any{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
			map[string]any{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
		"recommendation": map[string]any{"option": "A", "reason": "Matches the terms; smallest change."}}).
		WantStatus(t, http.StatusCreated).JSON(t, &raised)
	return raised.Decision.Key
}

// answer has lead answer key on the web with words.
func answer(t *testing.T, w *apitest.World, key, words string) {
	t.Helper()
	var d api.DecisionGetOut
	w.Lead().Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
	w.Lead().Call("decision.answer", apitest.P{"key": key}, map[string]any{"expected_version": d.Decision.Version,
		"kind": "change", "option": "A", "text": words, "comment": "Re-check the printed view."}).WantStatus(t, http.StatusCreated)
}

// answerOf finds decision.answered among printed lines and returns its
// data's text.
func answerOf(t *testing.T, stdout string) string {
	t.Helper()
	for _, l := range outLines(stdout) {
		var e struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		decode(t, l, &e)
		if e.Type == "decision.answered" {
			text, _ := e.Data["text"].(string)
			return text
		}
	}
	t.Fatalf("no decision.answered printed: %s", stdout)
	return ""
}

// The words of an answer: what a normaliser or an escaper would change.
const answerWords = "Once, at the top.\r\nKeep é, <b> & \"quotes\" as typed \U0001F4C4."

// TestWaitReturnsOnAnswer: baton wait --decision, running in the
// background, exits 0 within 2 s of a person's answer on the web, printing
// it with the answer's words verbatim. Guard wait_answer.
func TestWaitReturnsOnAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		key := raiseFor(t, impl, 1)
		cfg := agentConfig(t, w, impl)

		done := make(chan result, 1)
		var errb syncBuffer
		go func() {
			var out bytes.Buffer
			root := cli.NewRoot(&out, &errb)
			root.SetArgs([]string{"--config-dir", cfg, "wait", "--decision", key, "--timeout", "30s"})
			err := root.ExecuteContext(context.Background())
			done <- result{code: cli.ExitCode(err), stdout: out.String(), stderr: errb.String() + fmt.Sprint(err)}
		}()
		// Its long-poll is held once it has read its decision, open.
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(errb.String(), key+" is open: waiting from PA's event") {
			if time.Now().After(deadline) {
				t.Fatalf("baton wait never started: %s", errb.String())
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		answer(t, w, key, answerWords)
		answered := time.Now()
		var r result
		select {
		case r = <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("baton wait did not exit within 5 s of the answer")
		}
		if took := time.Since(answered); took > 2*time.Second {
			t.Fatalf("baton wait exited %s after the answer; want within 2 s", took)
		}
		if r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		if got := answerOf(t, r.stdout); got != answerWords {
			t.Fatalf("the answer's words printed %q; want %q verbatim", got, answerWords)
		}
	})
}

// TestWaitFirstRunReadsItsObject (2c's review round 1, S5): an agent raises
// a decision, a person answers it, and only then does the agent's first
// wait on it start: it reports the answer at once, with the words, rather
// than waiting from the head for an answer already given. On a ticket, a
// move another made before the first wait is reported at once; the
// caller's own last move is not. Guard wait_first_object.
func TestWaitFirstRunReadsItsObject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		key := raiseFor(t, impl, 3)
		answer(t, w, key, answerWords)
		cfg := agentConfig(t, w, impl)
		t0 := time.Now()
		r := run(t, "--config-dir", cfg, "wait", "--decision", key, "--timeout", "3s")
		if r.code != 0 || time.Since(t0) > 2*time.Second || !strings.Contains(r.stderr, key+" is answered already") {
			t.Fatalf("the first wait on a decision answered before it: exit %d after %s: %s", r.code, time.Since(t0), r.stderr)
		}
		if got := answerOf(t, r.stdout); got != answerWords {
			t.Fatalf("printed %q; want the answer's words verbatim", got)
		}

		// A ticket lead moved: reported at once. One impl-1 moved last: not.
		var made api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:wait:ticket", "title": "Receipt wording",
			"summary": map[string]any{"goal": "The receipt names the gift card."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		tk := made.Ticket.Key
		w.Lead().Call("ticket.transition", apitest.P{"key": tk}, map[string]any{"expected_version": made.Ticket.Version, "to": "ready"}).
			WantStatus(t, http.StatusOK)
		r = run(t, "--config-dir", cfg, "wait", "--ticket", tk, "--timeout", "3s")
		if r.code != 0 || !strings.Contains(r.stdout, "ticket.transitioned") || !strings.Contains(r.stderr, "last change is lead's") {
			t.Fatalf("the first wait on a ticket lead moved: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		}
		var g api.TicketGetOut
		impl.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		impl.Call("ticket.update", apitest.P{"key": tk}, map[string]any{"idempotency_key": "PA:wait:title", "expected_version": g.Ticket.Version,
			"title": "Receipt wording, again"}).WantStatus(t, http.StatusOK)
		cfg2 := agentConfig(t, w, impl)
		if r = run(t, "--config-dir", cfg2, "wait", "--ticket", tk, "--timeout", "1s"); r.code != cli.ExitNothing || !strings.Contains(r.stderr, "last change is yours") {
			t.Fatalf("the first wait on a ticket impl-1 changed last: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		}
	})
}

// TestWaitResumesFromCursor: an answer given while no wait runs is reported
// at once by the next wait, from the cursor the last one saved. The wait is
// the default one, addressed to the agent, which with no cursor would start
// at the head; a first --decision wait reads its decision instead
// (TestWaitFirstRunReadsItsObject). Guard wait_cursor.
func TestWaitResumesFromCursor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		key := raiseFor(t, impl, 2)
		cfg := agentConfig(t, w, impl)
		if r := run(t, "--config-dir", cfg, "wait", "--timeout", "1s"); r.code != cli.ExitNothing {
			t.Fatalf("the first wait: exit %d: %s", r.code, r.stderr)
		}
		answer(t, w, key, answerWords)
		t0 := time.Now()
		r := run(t, "--config-dir", cfg, "wait", "--timeout", "10s")
		if r.code != 0 || time.Since(t0) > 8*time.Second {
			t.Fatalf("the next wait: exit %d after %s: %s", r.code, time.Since(t0), r.stderr)
		}
		if got := answerOf(t, r.stdout); got != answerWords {
			t.Fatalf("printed %q", got)
		}
	})
}

// TestWaitFirstRunLeavesACursor: a first wait whose --timeout ends before it
// has asked the server anything, as on a busy computer, still leaves its
// place, so the next one reports what was answered between them.
func TestWaitFirstRunLeavesACursor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		key := raiseFor(t, impl, 2)
		cfg := agentConfig(t, w, impl)
		if r := run(t, "--config-dir", cfg, "wait", "--timeout", "1ms"); r.code != cli.ExitNothing {
			t.Fatalf("the first wait: exit %d: %s", r.code, r.stderr)
		}
		answer(t, w, key, answerWords)
		r := run(t, "--config-dir", cfg, "wait", "--timeout", "30s")
		if r.code != 0 || strings.Contains(r.stderr, "no saved cursor") || answerOf(t, r.stdout) != answerWords {
			t.Fatalf("the next wait: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		}
	})
}
