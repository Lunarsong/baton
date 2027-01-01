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

// TestWaitLooks (BAT-313): a question that names no one and comes to a
// waiting coordinator by time, as the agent it mentions did not come back,
// wakes it once, with no event: while it waits, and at once when it moved
// while none waited. One whose event wakes it is not found again; one there
// at the first wait, or at the first after an upgrade, wakes nothing.
// Guards: wait_look, wait_look_once, wait_look_first.
func TestWaitLooks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		coord := w.Agent("coord-1", "box-c", "coordinator", apitest.WithBinding("off"))
		rev := w.Agent("rev-1", "box-b", "reviewer", apitest.WithBinding("off"))
		w.Clock.Advance(time.Minute)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		rev.Call("session.end", apitest.P{"id": rev.SessionID}, map[string]any{"abandon": true}).WantSuccess(t)
		w.Clock.Advance(time.Minute) // it was not there since the questions were asked
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "look-ticket", "type": "task", "title": "Receipt totals"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		n := 0
		ask := func(text string) string {
			t.Helper()
			n++
			var out api.EntryAppendOut
			impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, map[string]any{"idempotency_key": "look-" + string(rune('a'+n)), "type": "question", "body": text}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		cfg := agentConfig(t, w, coord)
		type line struct {
			Seq               int64
			Type, Object, Why string
			Data              struct{ Ticket, Body string }
			Workspace         string
			Actor             api.Actor
		}
		lines := func(r result) []line {
			t.Helper()
			if r.code != 0 && r.code != cli.ExitNothing {
				t.Fatalf("a wait: exit %d: %s", r.code, r.stderr)
			}
			var out []line
			for _, l := range outLines(r.stdout) {
				var e line
				if err := json.Unmarshal([]byte(l), &e); err != nil {
					t.Fatalf("line %q: %v", l, err)
				}
				out = append(out, e)
			}
			return out
		}
		wait := func(dir, timeout string) []line {
			t.Helper()
			return lines(run(t, "--config-dir", dir, "wait", "--timeout", timeout))
		}
		quiet := func(what, dir string) {
			t.Helper()
			// Two seconds, as a wait with less than one left makes no call.
			if got := wait(dir, "2s"); len(got) != 0 {
				t.Errorf("%s: it woke with %+v", what, got)
			}
		}
		// found checks that a wait woke once with id, found by a look.
		found := func(what, id, text string, got []line) {
			t.Helper()
			if len(got) != 1 || got[0].Object != id || got[0].Seq != 0 || got[0].Type != "entry.appended" || got[0].Workspace != apitest.PA ||
				got[0].Why != "a question that names no one, now yours to answer" || got[0].Actor.Handle != "impl-1" ||
				got[0].Data.Ticket != tk.Ticket.Key || got[0].Data.Body != text {
				t.Errorf("%s: it woke with %+v, want %s alone, with no number", what, got, id)
			}
		}

		first := ask("Which rounding does the export use?")
		quiet("the first wait, with a question there before it", cfg)

		// It moves while none waits.
		q := ask("@rev-1 is it half even?")
		quiet("a question with the agent it mentions", cfg)
		w.Clock.Advance(30 * time.Minute)
		lookDue(t, cfg) // the server's half an hour, on this computer
		found("one that moved while none waited", q, "@rev-1 is it half even?", wait(cfg, "5s"))
		quiet("the same at the next wait", cfg)

		// Its event wakes it, once.
		plain := ask("Is a refund a row of its own?")
		if got := wait(cfg, "5s"); len(got) != 1 || got[0].Object != plain || got[0].Seq == 0 {
			t.Errorf("a question asked of the coordinators: it woke with %+v, want %s by its event", got, plain)
		}
		quiet("the same at the next wait", cfg)

		// It moves while one waits, asked after that wait began.
		cli.SetLook(t, time.Second)
		done := make(chan result, 1)
		go func() { done <- run(t, "--config-dir", cfg, "wait", "--timeout", "20s") }()
		time.Sleep(1500 * time.Millisecond)
		late := ask("@rev-1 and is it rounded once a line?")
		w.Clock.Advance(30 * time.Minute)
		found("one that moved while it waited", late, "@rev-1 and is it rounded once a line?", lines(<-done))

		// A computer with no saved place, and a place an older baton saved.
		other := agentConfig(t, w, coord)
		quiet("the first wait on another computer", other)
		saved := cursors(t, cfg)
		place := saved["addressed-to-me"]
		if ids, ok := place["asked"].([]any); !ok || len(ids) != 4 {
			t.Errorf("the saved place holds %v, want the four questions", place["asked"])
		}
		delete(place, "asked")
		b, err := json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), string(b))
		quiet("the first wait after an upgrade", cfg)

		// One answered leaves the saved place.
		coord.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, map[string]any{"idempotency_key": "look-answer", "type": "answer", "body": "Half even.",
			"fields": map[string]any{"target": first}}).WantSuccess(t)
		quiet("with one answered", cfg)
		if ids, _ := cursors(t, cfg)["addressed-to-me"]["asked"].([]any); len(ids) != 3 {
			t.Errorf("with one answered the saved place holds %v, want the other three", cursors(t, cfg))
		}
		if r := run(t, "--config-dir", cfg, "wait", "--types", "entry.*", "--timeout", "2s"); r.code != cli.ExitNothing || strings.Contains(r.stdout, "entry") {
			t.Errorf("a wait for some types alone: exit %d: %s", r.code, r.stdout)
		}
	})
}

// TestWaitLooksAfterTheFeed: a question asked just as a wait looks is in
// the caller's Answer before the wait has read its event: the wait reads the
// feed again and tells of the event alone. With no event there it tells of
// the question, its correction beside the words that one has (BAT-326).
// Guard: wait_look_event.
func TestWaitLooksAfterTheFeed(t *testing.T) {
	const id, fix = "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"
	for _, event := range []bool{true, false} {
		f := newWaitFake(t)
		f.asked = []api.OwedRow{{Section: api.SectionAnswer, Kind: "question", Workspace: "PA", Ticket: "PA-7", Object: id, Correction: fix, Why: api.AskedCoordinator,
			What: "Is it half even?", By: "impl-1", Since: 1700000000000, Read: "entry.get"}}
		f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
			if n != 2 || !event {
				return false
			}
			writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": "ep1", "events": []any{map[string]any{"workspace": "PA", "seq": 41, "at": 1700000000000,
				"type": "entry.appended", "object_type": "entry", "object": id, "actor": map[string]any{"handle": "impl-1", "kind": "agent"}}},
				"next_after": "PA:41,PB:7", "has_more": false})
			return true
		}
		cfg := waitConfig(t, f.URL, "bt_s_fake", "")
		writePrivate(t, filepath.Join(cfg, "wait-cursors.json"),
			`{"addressed-to-me":{"server":"`+f.URL+`","epoch":"ep1","after":"PA:40,PB:7","asked":[],"used":1}}`)
		r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s")
		var e struct {
			Seq    int64
			Object string
			Data   struct{ Body, Correction string }
		}
		if lines := outLines(r.stdout); r.code != 0 || len(lines) != 1 || json.Unmarshal([]byte(lines[0]), &e) != nil || e.Object != id || (e.Seq == 41) != event {
			t.Errorf("with its event there %v: exit %d: %s%s", event, r.code, r.stdout, r.stderr)
		}
		if !event && (e.Data.Body != "Is it half even?" || e.Data.Correction != fix) {
			t.Errorf("it told of the question with %+v, want its words and %s, whose they are", e.Data, fix)
		}
		if calls := f.seen(); len(calls) != 2 || calls[0].query.Get("wait") != "0" || calls[1].query.Get("wait") != "0" {
			t.Errorf("with its event there %v it called the feed %d times, want twice, holding nothing", event, len(calls))
		}
		if ids, _ := cursors(t, cfg)["addressed-to-me"]["asked"].([]any); len(ids) != 1 || ids[0] != id {
			t.Errorf("with its event there %v the saved place holds %v, want the question", event, ids)
		}
	}
}

// TestWaitLooksWhenTold: the wait looks again when needs.get says to, long
// before it would look anyway.
func TestWaitLooksWhenTold(t *testing.T) {
	const id = "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
	f := newWaitFake(t)
	f.lookIn, f.fromLook = 1, 2
	f.asked = []api.OwedRow{{Section: api.SectionAnswer, Kind: "question", Workspace: "PA", Ticket: "PA-7", Object: id, Why: api.AskedCoordinator,
		What: "Is it half even?", By: "impl-1", Since: 1700000000000, Read: "entry.get"}}
	r := run(t, "--config-dir", waitConfig(t, f.URL, "bt_s_fake", ""), "wait", "--timeout", "10s")
	if r.code != 0 || !strings.Contains(r.stdout, id) || f.looks != 2 {
		t.Errorf("told to look in a second, it looked %d times: exit %d: %s%s", f.looks, r.code, r.stdout, r.stderr)
	}
}

// askedRow is a question that names no one, in Answer, by its id's last letter.
func askedRow(last string) api.OwedRow {
	return api.OwedRow{Section: api.SectionAnswer, Kind: "question", Workspace: "PA", Ticket: "PA-7", Object: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9" + last, Why: api.AskedCoordinator,
		What: "Is it half even?", By: "impl-1", Since: 1700000000000, Read: "entry.get"}
}

// lookPlace saves a place whose wait told of the questions ids.
func lookPlace(t *testing.T, f *waitFake, cfg string, ids ...string) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"addressed-to-me": map[string]any{"server": f.URL, "epoch": "ep1", "after": "PA:40,PB:7", "asked": append([]string{}, ids...), "used": 1}})
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), string(b))
}

// lookDue has the next wait of cfg's saved place look at once.
func lookDue(t *testing.T, cfg string) {
	t.Helper()
	all := cursors(t, cfg)
	delete(all["addressed-to-me"], "look")
	b, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(cfg, "wait-cursors.json"), string(b))
}

// lookCount is how many looks f has had.
func (f *waitFake) lookCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.looks
}

// TestWaitStartedAgain: a wait started again looks no sooner than the one
// before it would have: its first call holds, and the server reads Answer
// once, not at every start. One that found a question and told of an event
// instead looks at once when started again. Guard: wait_look_saved.
func TestWaitStartedAgain(t *testing.T) {
	f := newWaitFake(t)
	f.head = 40
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	for range 3 {
		if r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s"); r.code != cli.ExitNothing {
			t.Fatalf("a quiet wait: exit %d: %s", r.code, r.stderr)
		}
	}
	if n := f.lookCount(); n != 1 {
		t.Errorf("three waits looked %d times, want once", n)
	}
	for i, c := range f.seen()[1:] {
		if c.query.Get("wait") == "0" {
			t.Errorf("call %d of three waits asked wait=0, want all but the first held", i+2)
		}
	}

	// Its look finds a question, and the feed then holds another event.
	lookPlace(t, f, cfg)
	from := len(f.seen())
	f.mu.Lock()
	f.asked = []api.OwedRow{askedRow("A")}
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if n != from+2 {
			return false
		}
		listPage(w, 41, 1, false)
		return true
	}
	f.mu.Unlock()
	if r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s"); r.code != 0 || strings.Contains(r.stdout, askedRow("A").Object) {
		t.Fatalf("with an event there: exit %d: %s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s"); r.code != 0 || !strings.Contains(r.stdout, askedRow("A").Object) {
		t.Errorf("the next wait: exit %d: %s%s, want the question found before", r.code, r.stdout, r.stderr)
	}
}

// TestWaitLookRefused: a server that refuses the look is not asked again
// each minute.
func TestWaitLookRefused(t *testing.T) {
	f := newWaitFake(t)
	f.head = 40
	feed := f.Config.Handler
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("section") == api.SectionAnswer {
			http.NotFound(w, r)
			return
		}
		feed.ServeHTTP(w, r)
	})
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	if r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s"); r.code != cli.ExitNothing {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if at, _ := cursors(t, cfg)["addressed-to-me"]["look"].(float64); at < float64(time.Now().Add(10*time.Minute).UnixMilli()) {
		t.Errorf("refused, it looks again at %.0f, want a quarter of an hour on", at)
	}
}

// TestWaitPlaceUnsaved: a wait whose place cannot be saved still holds, and
// prints what happens before it ends on that.
func TestWaitPlaceUnsaved(t *testing.T) {
	f := newWaitFake(t)
	f.head = 40
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if r.URL.Query().Get("wait") == "0" {
			return false
		}
		listPage(w, 41, 1, false)
		return true
	}
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	if err := os.Chmod(cfg, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cfg, 0o700) })
	if r := run(t, "--config-dir", cfg, "wait", "--timeout", "20s"); r.code != cli.ExitFailure || len(outLines(r.stdout)) != 1 || !strings.Contains(r.stderr, "locking") {
		t.Errorf("exit %d: %s%s, want the event, then why its place is not saved", r.code, r.stdout, r.stderr)
	}
}

// TestWaitBeside: of two waits of one agent side by side, the one that
// began first saves its place after the other told of a question: the next
// wait is quiet about it. Guard: wait_look_beside.
func TestWaitBeside(t *testing.T) {
	f := newWaitFake(t)
	f.head = 40
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	lookPlace(t, f, cfg)
	first := make(chan result, 1)
	go func() { first <- run(t, "--config-dir", cfg, "wait", "--timeout", "6s") }()
	until(t, "the first wait's hold", func() bool { return len(f.seen()) == 2 })
	f.mu.Lock()
	f.asked = []api.OwedRow{askedRow("A")}
	f.mu.Unlock()
	lookDue(t, cfg)
	if r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s"); r.code != 0 || !strings.Contains(r.stdout, askedRow("A").Object) {
		t.Fatalf("the second wait: exit %d: %s%s", r.code, r.stdout, r.stderr)
	}
	if r := <-first; r.code != cli.ExitNothing {
		t.Fatalf("the first wait: exit %d: %s%s", r.code, r.stdout, r.stderr)
	}
	lookDue(t, cfg)
	if r := run(t, "--config-dir", cfg, "wait", "--timeout", "2s"); r.code != cli.ExitNothing {
		t.Errorf("the next wait told of it again: exit %d: %s", r.code, r.stdout)
	}
}

// TestWaitLooksAtEveryPage: Answer has its oldest first, so where more wait
// than a page holds, one that just came is past the first page: it wakes the
// wait all the same, and those that left Answer leave the saved place.
func TestWaitLooksAtEveryPage(t *testing.T) {
	f := newWaitFake(t)
	f.head, f.askedPage = 40, 2
	f.asked = []api.OwedRow{askedRow("A"), askedRow("B"), askedRow("C"), askedRow("D"), askedRow("E")}
	cfg := waitConfig(t, f.URL, "bt_s_fake", "")
	lookPlace(t, f, cfg, askedRow("A").Object, askedRow("B").Object, askedRow("C").Object, askedRow("D").Object, askedRow("Z").Object)
	r := run(t, "--config-dir", cfg, "wait", "--timeout", "5s")
	if lines := outLines(r.stdout); r.code != 0 || len(lines) != 1 || !strings.Contains(lines[0], askedRow("E").Object) {
		t.Errorf("one that came on the third page: exit %d: %s%s", r.code, r.stdout, r.stderr)
	}
	if ids, _ := cursors(t, cfg)["addressed-to-me"]["asked"].([]any); len(ids) != 5 || slices.Contains(ids, any(askedRow("Z").Object)) {
		t.Errorf("the saved place holds %v, want the five that wait", ids)
	}
}

// TestListenLooksOnce: a listener's waits, one a slice, look as one wait
// does, not at each slice's start.
func TestListenLooksOnce(t *testing.T) {
	f := newListenFake(t)
	l := startListen(t, listenArgs(enrolledConfig(t, f.URL))...) // slices of 2 s
	// The first slice calls the feed twice, holding nothing at first, and each other once.
	until(t, "a third slice", func() bool { _, polls := f.snapshot(); return len(polls) >= 4 })
	l.end(t)
	if n := f.looks.Load(); n != 1 {
		t.Errorf("in three slices the listener looked %d times, want once", n)
	}
}
