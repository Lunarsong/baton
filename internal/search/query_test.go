package search_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/search"
	"baton/internal/store"
	"baton/internal/testenv"
)

// search is search.query as c asks it.
func (x *world) search(c *apitest.Client, b body) (out api.SearchQueryOut) {
	x.Helper()
	c.Call("search.query", nil, b).WantSuccess(x.T).JSON(x.T, &out)
	return out
}

// keys holds what c finds, as KEY:in, to want.
func (x *world) keys(c *apitest.Client, b body, want ...string) []api.SearchRow {
	x.Helper()
	out := x.search(c, b)
	got := []string{}
	for _, r := range out.Rows {
		got = append(got, r.Key+":"+r.In)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		x.Errorf("%v finds %v; want %v", b, got, want)
	}
	return out.Rows
}

// TestQuery: every word typed, wherever each is; which place a row shows;
// and the order: a key, then titles, then the ticket changed last. Guard
// search_word_start.
func TestQuery(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		ticket := func(title, goal string) string {
			return x.call("ticket.create", "", body{"type": "bug", "title": title, "summary": body{"goal": goal}})
		}
		plum := ticket("Plum jam", "It sets.")
		fig := ticket("Quiet kettle", "Boil it.")
		pear := ticket("Pear", "The table is laid. Then the plum tart cools, and nobody eats it. Later.")
		note := x.call("entry.append", fig, body{"type": "finding", "body": "Übersicht of the plum kernels, see " + plum + ".", "fields": body{"severity": "minor", "at": "app/run_export.go"}})
		step := x.call("item.add", pear, body{"text": "Slice the quince"})
		for i := range 9 {
			ticket(fmt.Sprintf("Filler %d", i), "Nothing.")
		}
		tenth := ticket("Twelve", "See "+plum+"9, not the other.") // a longer key than plum's
		hash := ticket("Digest", "It is a sha-256, of the whole.")

		x.keys(x.lead, body{"words": "plum"}, plum+":title", pear+":goal", fig+":entry")
		x.keys(x.lead, body{"words": plum}, plum+":key", fig+":entry")
		x.keys(x.lead, body{"words": strings.ToLower(plum) + " jam"}, plum+":key")
		x.keys(x.lead, body{"words": plum + " quince"})
		x.keys(x.lead, body{"words": plum + "9"}, tenth+":goal")
		x.keys(x.lead, body{"words": "SHA-2"}, hash+":goal")       // no workspace of the lead's is SHA
		x.keys(x.lead, body{"words": "quince PLUM"}, pear+":goal") // the steps have one, the goal the other
		x.keys(x.lead, body{"words": "ubersicht"}, fig+":entry")
		x.keys(x.lead, body{"words": "“kernels,”"}, fig+":entry")
		x.keys(x.lead, body{"words": "xport"}, fig+":entry")
		x.keys(x.lead, body{"words": "exp"}, fig+":entry")
		x.keys(x.lead, body{"words": "xpo"})
		x.keys(x.lead, body{"words": "ab"}) // it is in "table"
		x.keys(x.lead, body{"words": "plum nowhere"})
		x.keys(x.lead, body{"words": "./"}, fig+":entry") // the one with a slash
		joined := ticket("기프트카드", "It has a note of itself.")
		x.call("entry.append", joined, body{"type": "note", "body": "This is " + joined + "."})
		x.keys(x.lead, body{"words": "카드"}, joined+":title")
		x.keys(x.lead, body{"words": joined}, joined+":key")
		x.keys(x.lead, body{"words": "**kernels** — `./app/run_export.go`"}, fig+":entry")
		if r := x.keys(x.lead, body{"words": "quiet kettle boil"}, fig+":title"); len(r) == 1 && r[0].Text != "" {
			t.Errorf("a row shows its title twice: %+v", r[0])
		}
		// A row with no sentence of its own says what the ticket is for, past
		// the headings over it.
		ticket("Loquat", "\n # Why\n\n## What\nIt ripens late. Pick it then.")
		ticket("Salak", "# Peel it")
		for words, want := range map[string]string{"loquat": "It ripens late.", "salak": "# Peel it", "quiet": "Boil it.", plum: "It sets.", "twelve": "See " + plum + "9, not the other.", "pear": "The table is laid.", "tart": "", "kernels": ""} {
			if r := x.search(x.lead, body{"words": words}).Rows; len(r) == 0 || r[0].Goal != want || (r[0].Goal == "") == (r[0].Text == "") {
				t.Errorf("%s: the goal is %q in %+v", words, want, r)
			}
		}
		x.lead.Call("search.query", nil, body{"words": " ´ "}).WantStatus(t, http.StatusBadRequest)

		r := x.keys(x.lead, body{"words": "tart"}, pear+":goal")[0]
		if r.Text != "Then the plum tart cools, and nobody eats it." || r.Title != "Pear" || r.ID != "" || r.UpdatedAt == 0 {
			t.Errorf("a goal's row: %+v", r)
		}
		if r = x.keys(x.lead, body{"words": "quince"}, pear+":step")[0]; r.ID != step || r.Text != "Slice the quince" {
			t.Errorf("a step's row: %+v; want step %s", r, step)
		}
		if r = x.keys(x.lead, body{"words": "kernels"}, fig+":entry")[0]; r.ID != note || r.Type != "finding" || r.By != x.lead.Handle || r.At == 0 || r.EntryState != "" {
			t.Errorf("an entry's row: %+v; want entry %s", r, note)
		}
		x.exec("UPDATE entry SET state = 'superseded' WHERE id = ?", note)
		if r = x.keys(x.lead, body{"words": "kernels"}, fig+":entry")[0]; r.EntryState != "superseded" {
			t.Errorf("a corrected entry's row does not say so: %+v", r)
		}
		x.exec("UPDATE entry SET state = 'open' WHERE id = ?", note)

		// A dropped step is found, and said in words with nothing to link to
		// but the ticket, and so is a field of a closed one.
		x.call("item.update", pear, body{"id": step, "expected_version": 1, "state": "dropped", "reason": "The medlar does it"})
		x.call("ticket.transition", pear, body{"expected_version": x.version("ticket", pear), "to": "wont-fix", "fields": body{"wont_fix_reason": "Sorbet won"}})
		if r := x.keys(x.lead, body{"words": "medlar"}, pear+":dropped step")[0]; r.ID != "" || r.Text != "The medlar does it" {
			t.Errorf("a dropped step's row: %+v", r)
		}
		if r := x.keys(x.lead, body{"words": "sorbet", "status": "closed"}, pear+":field")[0]; r.ID != "" || r.Text != "Sorbet won" || r.ClosedAs != "closed" {
			t.Errorf("a closed ticket's row, found by a field: %+v", r)
		}
		x.keys(x.lead, body{"words": "plum", "status": "closed"}, pear+":goal")
		x.keys(x.lead, body{"words": "plum", "status": "open"}, plum+":title", fig+":entry")

		// Pages: no count, and each ticket once.
		var got []string
		b := body{"words": "nothing", "limit": 4}
		for page := 0; page < 9; page++ {
			out := x.search(x.lead, b)
			for _, r := range out.Rows {
				got = append(got, r.Title)
			}
			if out.NextCursor == "" {
				break
			}
			b["cursor"] = out.NextCursor
		}
		if s := strings.Join(got, " "); s != "Filler 8 Filler 7 Filler 6 Filler 5 Filler 4 Filler 3 Filler 2 Filler 1 Filler 0" {
			t.Errorf("the pages hold %q", s)
		}
		b["words"] = "plum"
		x.lead.Call("search.query", nil, b).WantStatus(t, http.StatusBadRequest)
	})
}

// TestQuerySeveral: the tickets of several workspaces come in one order,
// titles first and then the one changed last, page by page; one whose text
// no longer has the word its copy has is left out; and why somebody declined
// an entry is not said to be its author's words.
func TestQuerySeveral(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		var keys []string
		for i, ws := range []string{apitest.PB, apitest.PA, apitest.PB, apitest.PB, apitest.PA, apitest.PA} {
			title := "Row"
			if i == 0 {
				title = "Damson"
			}
			var out struct{ Ticket struct{ Key string } }
			x.lead.Call("ticket.create", apitest.P{"ws": ws}, body{"type": "bug", "title": title, "summary": body{"goal": "A damson"}, "idempotency_key": fmt.Sprintf("several:%d", i)}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			keys = append(keys, out.Ticket.Key)
			x.w.Clock.Advance(time.Second)
		}
		x.exec("UPDATE summary SET goal = 'A plum' WHERE ticket_id = (SELECT id FROM ticket WHERE number = 3 AND workspace_id = ?)", x.w.WS(apitest.PA)) // keys[5]
		var got []string
		b := body{"words": "damson", "limit": 2}
		for page := 0; page < 9; page++ {
			out := x.search(x.lead, b)
			for _, r := range out.Rows {
				got = append(got, r.Key)
			}
			if b["cursor"] = out.NextCursor; out.NextCursor == "" {
				break
			}
		}
		if want := []string{keys[0], keys[4], keys[3], keys[2], keys[1]}; strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("the pages hold %v; want %v", got, want)
		}
		x.exec("UPDATE summary SET goal = 'A damson' WHERE goal = 'A plum'")

		impl := x.w.Agent("impl-1", "box-a", "implementer")
		var out api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": keys[1]}, body{"type": "finding", "body": "The medlar is hard.", "fields": body{"severity": "minor"}, "idempotency_key": "several:f"}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		x.call("entry.set_state", keys[1], body{"id": out.Entry.ID, "expected_version": 1, "state": "declined", "reason": "A medlar is eaten bletted"})
		if r := x.keys(x.lead, body{"words": "bletted"}, keys[1]+":entry")[0]; r.By != "" || r.At != 0 || r.EntryState != "declined" || r.ID != out.Entry.ID {
			t.Errorf("the lead's reason reads as its entry's author's: %+v", r)
		}
		if r := x.keys(x.lead, body{"words": "hard"}, keys[1]+":entry")[0]; r.By != "impl-1" || r.At == 0 {
			t.Errorf("a declined entry's own words: %+v; want by impl-1", r)
		}
	})
}

// TestQueryAccess: a word that only somebody else's workspace has answers as
// a word nobody has, and so do its key and its name; the statement itself
// finds nothing for one who is no member; a connection limited to some
// workspaces finds nothing in the others; an archived workspace is not
// looked in, and says so only to those who are in it; and while the copy is filled the answer says so. Guard
// search_member.
func TestQueryAccess(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Zebra", "summary": body{"goal": "Walnut"}})
		other := x.w.Human("other", apitest.Viewer, apitest.PB)
		nobody := string(other.Call("search.query", nil, body{"words": "nowhere"}).WantSuccess(t).Body)
		for _, w := range []string{"zebra", "walnut", k} {
			if got := string(other.Call("search.query", nil, body{"words": w}).WantSuccess(t).Body); got != nobody {
				t.Errorf("%q, only in PA, answers PB's member %s; a word nobody has %s", w, got, nobody)
			}
		}
		no := other.Call("search.query", nil, body{"words": "zebra", "ws": "PA"}).WantStatus(t, http.StatusNotFound)
		none := other.Call("search.query", nil, body{"words": "zebra", "ws": "PZ"}).WantStatus(t, http.StatusNotFound)
		if !strings.Contains(string(none.Body), "Workspace PZ was not found.") || !strings.Contains(string(no.Body), "Workspace PA was not found.") {
			t.Errorf("PA answers PB's member %s, and a workspace that is not there %s", no.Body, none.Body)
		}
		x.keys(x.w.Human("reader", apitest.Viewer, apitest.PA), body{"words": "zebra", "ws": "PA"}, k+":title")

		// Of one agent's two connections, the one that reaches PB alone
		// finds nothing of PA, though the agent is a member of both.
		x.keys(x.w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB)), body{"words": "zebra"}, k+":title")
		limited := x.w.Agent("impl-1", "box-b", "implementer", apitest.OnWorkspaces(apitest.PB))
		for _, w := range []string{"zebra", "walnut", k} {
			if got := string(limited.Call("search.query", nil, body{"words": w}).WantSuccess(t).Body); got != nobody {
				t.Errorf("%q, only in PA, answers a connection to PB alone %s; a word nobody has %s", w, got, nobody)
			}
		}
		limited.Call("search.query", nil, body{"words": "zebra", "ws": "PA"}).WantStatus(t, http.StatusNotFound)

		for handle, want := range map[string]int{"reader": 1, "other": 0} {
			var n int
			for _, titles := range []bool{true, false} {
				x.scan(&n, "SELECT COUNT(*) FROM ("+search.Statement(1, titles)+") f", x.w.ActorID(handle), x.w.WS(apitest.PA), 1<<40, 1<<40, 1<<40, "%zebra%", 11)
				if n != want {
					t.Errorf("the statement (titles %v) finds %d tickets of PA for %s; want %d", titles, n, handle, want)
				}
			}
		}

		if x.search(x.lead, body{"words": "zebra"}).Filling {
			t.Error("a server that has filled its copy says that it is filling it")
		}
		x.exec("INSERT INTO search_fill (workspace_id, ticket_id) SELECT workspace_id, id FROM ticket WHERE number = ?", k[3:])
		if !x.search(x.lead, body{"words": "zebra"}).Filling {
			t.Error("an answer that may miss tickets does not say so")
		}
		x.exec("DELETE FROM search_fill")
		x.exec("UPDATE workspace SET archived_at = 1 WHERE key = 'PA'")
		x.keys(x.lead, body{"words": "zebra"})
		// Named, it says that it is archived to those who are in it, as
		// ticket.get does, and to nobody else that it is there.
		reader := x.w.Human("reader", apitest.Viewer, apitest.PA)
		said := reader.Call("ticket.get", apitest.P{"key": k}, nil).WantProblem(t, http.StatusConflict, problem.CodeWorkspaceArchived).Detail
		for who, c := range map[string]*apitest.Client{"a viewer": reader, "an operator in it": x.lead} {
			if p := c.Call("search.query", nil, body{"words": "zebra", "ws": "PA"}).WantProblem(t, http.StatusConflict, problem.CodeWorkspaceArchived); p.Detail != said {
				t.Errorf("a search of an archived workspace tells %s %q; ticket.get says %q", who, p.Detail, said)
			}
		}
		x.exec("UPDATE actor SET operator = 1 WHERE handle = 'other'")
		for who, c := range map[string]*apitest.Client{"PB's member, an operator": other, "a connection to PB alone": limited} {
			gone := c.Call("search.query", nil, body{"words": "zebra", "ws": "PA"}).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			if none := c.Call("search.query", nil, body{"words": "zebra", "ws": "PZ"}).WantProblem(t, http.StatusNotFound, problem.CodeNotFound); strings.ReplaceAll(gone.Detail+gone.Fix, "PA", "PZ") != none.Detail+none.Fix {
				t.Errorf("an archived workspace answers %s %+v; one that is not there %+v", who, gone, none)
			}
		}
		x.exec("UPDATE workspace SET archived_at = NULL WHERE key = 'PA'")
	})
}

// TestQueryNotLogged: the words typed are in no log line. Guard
// search_not_logged.
func TestQueryNotLogged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var log bytes.Buffer
		w := apitest.New(t, engine, apitest.WithLog(&log))
		var before, after int
		x := &world{T: t, w: w, lead: w.Lead(), ctx: context.Background()}
		x.scan(&before, "SELECT COUNT(*) FROM event")
		w.Lead().Call("search.query", nil, body{"words": "quokka"}).WantSuccess(t)
		w.Lead().Call("search.query", nil, body{"words": "quokka", "ws": "PZ"}).WantStatus(t, http.StatusNotFound)
		x.scan(&after, "SELECT COUNT(*) FROM event")
		if strings.Contains(log.String(), "quokka") || after != before {
			t.Fatalf("a search wrote %d events and logged:\n%s", after-before, log.String())
		}
	})
}

// TestQueryTurns: two searches run at once, of two callers; one's second
// search waits for his first, and the next caller passes it; a third caller
// waits, holding no connection. A search whose caller leaves it ends its
// statement and gives its turn to the next, so a newer one of his does not
// wait behind it. Guards search_turns, search_turn_each and search_leave.
func TestQueryTurns(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var log syncBuffer
		x := newWorld(t, engine, apitest.WithLog(&log))
		one, two, three := x.w.Agent("impl-7", "host-7", "implementer"), x.w.Agent("impl-8", "host-8", "implementer"), x.w.Agent("impl-9", "host-9", "implementer")
		long := "SELECT pg_sleep(60)"
		if engine == store.SQLite {
			long = "WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT count(*) FROM n"
		}
		running, ended, end := make(chan struct{}, 4), make(chan error, 4), make(chan struct{})
		defer search.SetReading(func(ctx context.Context, q store.Queryer) error {
			running <- struct{}{}
			select {
			case <-end:
				return nil
			default:
			}
			var v any
			err := q.QueryRowContext(ctx, long).Scan(&v)
			ended <- err
			return err
		})()
		answered := make(chan error, 4)
		begin := func(agent *apitest.Client) (leave func()) {
			ctx, cancel := context.WithCancel(x.ctx)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.w.URL+"/v1/search", strings.NewReader(`{"words":"plum"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Baton-Client", "cli/apitest")
			req.Header.Set("Authorization", "Bearer "+agent.Secret())
			req.Header.Set("X-Forwarded-For", agent.Addr)
			go func() {
				res, err := http.DefaultClient.Do(req)
				if err == nil {
					if res.Body.Close(); res.StatusCode != http.StatusOK {
						err = errors.New(res.Status)
					}
				}
				answered <- err
			}()
			return cancel
		}
		within := func(what string, c <-chan struct{}) {
			t.Helper()
			select {
			case <-c:
			case <-time.After(3 * time.Second): // under the read limit
				t.Fatalf("not within 3 s: %s", what)
			}
		}
		waits := func(what string) {
			t.Helper()
			select {
			case <-running:
				t.Fatalf("%s runs", what)
			case err := <-answered:
				t.Fatalf("%s is not left waiting: %v", what, err)
			case <-time.After(200 * time.Millisecond):
			}
		}
		older := begin(one)
		defer older()
		within("the first caller's search runs", running)
		left := begin(one) // a word he types on from before its turn comes
		defer left()
		waits("a second search of the same caller, beside his first,")
		defer begin(one)()
		waits("a third one of his")
		other := begin(two)
		defer other()
		within("the next caller's search passes the one that waits for its own caller's", running)
		defer begin(three)()
		waits("a third caller's search, beside two others,")
		time.Sleep(400 * time.Millisecond) // with the 600 ms above, well past the 500 ms that make a request slow
		left()
		if err := <-answered; err == nil {
			t.Error("a search whose caller left as it waited was answered")
		}
		// The server learns of it a moment later: its slow-request line says so.
		for until := time.Now().Add(10 * time.Second); !leftAt.MatchString(log.String()); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatalf("10 s after its caller left a waiting search, the server has not ended it:\n%s", log.String())
			}
		}
		close(end) // the later ones' own reading ends at once
		older()
		within("the newest search runs once its caller has left his older ones", running)
		within("the third caller's search runs", running)
		if err := <-ended; err == nil {
			t.Error("the statement of a search whose caller left was not stopped")
		}
		n := 0
		for range 3 {
			if err := <-answered; err == nil {
				n++
			}
		}
		if n != 2 || len(running) != 0 {
			t.Errorf("of a search that was left, the newest one and a third caller's, %d are answered; want 2; and %d more ran, as one left while it waited", n, len(running))
		}
		other()
		if err := <-ended; err == nil {
			t.Error("the second caller's statement was not stopped")
		}
	})
}

// TestQueryTurnWait: a search that waited its turn is refused when its
// credential ended meanwhile, and the slow-request line counts the wait; one
// that panics gives its turn back.
func TestQueryTurnWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var log syncBuffer
		w := apitest.New(t, engine, apitest.WithLog(&log))
		w.AllowInternal()
		agent := w.Agent("impl-1", "box-a", "implementer")
		ask := func(c *apitest.Client) <-chan int {
			status := make(chan int, 1)
			go func() { status <- c.Call("search.query", nil, body{"words": "plum"}).Status }()
			return status
		}
		running, end := make(chan struct{}, 4), make(chan struct{})
		restore := search.SetReading(func(context.Context, store.Queryer) error {
			running <- struct{}{}
			<-end
			return nil
		})
		first, second := ask(w.Lead()), ask(w.Human("reader", apitest.Viewer, apitest.PA))
		<-running
		<-running
		ended, live := ask(agent), ask(w.Lead())
		time.Sleep(700 * time.Millisecond) // past the 500 ms that make a request slow
		agent.Call("session.end", apitest.P{"id": agent.SessionID}, body{}).WantStatus(t, http.StatusOK)
		close(end)
		if a, b, c, d := <-first, <-second, <-ended, <-live; a != 200 || b != 200 || c != http.StatusUnauthorized || d != 200 {
			t.Errorf("two searches answer %d and %d, one whose session ended as it waited %d, and one that waited %d; want 200, 200, 401 and 200", a, b, c, d)
		}
		waited := regexp.MustCompile(`op=search\.query .* pool_ms=([5-9]\d\d|\d{4,}) `)
		for until := time.Now().Add(3 * time.Second); len(waited.FindAllString(log.String(), -1)) != 2; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatalf("the slow-request lines count no wait for a turn, or not in two of them:\n%s", log.String())
			}
		}
		if strings.Contains(log.String(), "plum") {
			t.Errorf("a slow search's word is in the log:\n%s", log.String())
		}

		restore()
		restore = search.SetReading(func(context.Context, store.Queryer) error { panic("a stone") })
		w.Lead().Call("search.query", nil, body{"words": "plum"}).WantStatus(t, http.StatusInternalServerError)
		restore()
		select {
		case <-ask(w.Lead()):
		case <-time.After(3 * time.Second):
			t.Fatal("a search that panicked keeps its turn")
		}
	})
}

// leftAt is the slow-request line of a search whose caller left it.
var leftAt = regexp.MustCompile(`op=search\.query status=499 `)

// syncBuffer is a log that a test reads while the server writes it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestGoldenSizesSearch holds a row to 600 bytes, its sentence to 240 and a
// page to 8 KB, as sent, in Latin, in a script of three bytes a character
// and in text that JSON escapes, and cuts none inside a character. Guard
// search_fit.
func TestGoldenSizesSearch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		for name, s := range map[string]string{"latin": "word and more ", "three bytes": "漢字仮名交文", "escaped": "\"a\\b\"\t"} {
			title := []rune("needle" + name[:3] + " " + strings.Repeat(s, 200))[:200]
			for range 20 {
				k := x.call("ticket.create", "", body{"type": "bug", "title": strings.TrimSpace(strings.ReplaceAll(string(title), "\t", " ")), "summary": body{"goal": strings.TrimSpace(strings.Repeat(s, 280)[:270])}})
				x.call("entry.append", k, body{"type": "note", "body": strings.Repeat(s, 40) + "thimble" + name[:3] + strings.Repeat(s, 40)})
			}
			for _, w := range []string{"needle", "thimble"} {
				b, n := body{"words": w + name[:3], "limit": 20}, 0
				for {
					r := x.lead.Call("search.query", nil, b).WantSuccess(t)
					var out api.SearchQueryOut
					r.JSON(t, &out)
					if len(r.Body) > core.PageBudget+1 {
						t.Errorf("%s, %s: a page is %d bytes", name, w, len(r.Body))
					}
					for _, row := range out.Rows {
						if size, text := core.EncodedLen(row), core.EncodedLen(row.Text+row.Goal)-2; size > api.SearchRowBudget || text > api.SearchTextMax ||
							!utf8.ValidString(row.Title+row.Text+row.Goal) || strings.ContainsRune(row.Title+row.Text, utf8.RuneError) || !strings.Contains(row.Title+row.Text, w) {
							t.Fatalf("%s, %s: a row of %d bytes, its text %d: %+v", name, w, size, text, row)
						}
					}
					if n += len(out.Rows); out.NextCursor == "" {
						break
					}
					b["cursor"] = out.NextCursor
				}
				if n != 20 {
					t.Errorf("%s, %s: the pages hold %d tickets; want 20", name, w, n)
				}
			}
		}
		row, long := api.SearchRow{}, strings.Repeat("h", 40)
		row = api.SearchRow{Key: "ABCDEFGHIJ-" + strings.Repeat("9", 18), State: long, ClosedAs: "closed", UpdatedAt: 1 << 41, In: "entry", ID: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y",
			Type: "decision", EntryState: "reclassified", By: long, At: 1 << 41, Text: strings.Repeat("t", 240)}
		if n := core.EncodedLen(row); n > api.SearchRowBudget-30 {
			t.Errorf("a row's other members take %d of %d bytes, which leaves its title too little", n, api.SearchRowBudget)
		}
	})
}

// TestSentence: the sentence around the word, one line, from the text as
// written, whatever folding does to its length.
func TestSentence(t *testing.T) {
	far := strings.Repeat("ﬁﬁ™ straße ", 40)
	for _, c := range []struct{ text, typed, want string }{
		{"One. The v1.2 export\tfails! Two.", "export", "The v1.2 export fails!"},
		{"# Head\n- a gift card\n- a total", "gift", "- a gift card"},
		{"合計が違う。割引の前にカードを使う。以上", "カード", "割引の前にカードを使う。"},
		{"A card. The gift card is lost.", "card gift", "The gift card is lost."},
		{strings.Repeat("e\u0301", 200) + "needle", "needle", "…" + strings.Repeat("e\u0301", 25) + "needle"},
		{"Nothing.", "word", ""},
	} {
		if got := search.Sentence(c.text, c.typed); got != c.want {
			t.Errorf("%q in %q: %q; want %q", c.typed, c.text, got, c.want)
		}
	}
	for _, typed := range []string{"needle", strings.Repeat("n", 200)} {
		got := search.Sentence(far+typed+" "+far, typed)
		if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") || !strings.Contains(got, typed[:100%len(typed)+1]) || core.EncodedLen(got)-2 > api.SearchTextMax {
			t.Errorf("a word far into a long sentence: %q", got)
		}
	}
}

// TestQueryPlan: the statement walks the tickets by ticket_updated and asks
// each one's texts by search_text's key, on a database without statistics.
func TestQueryPlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		tx, err := x.w.Store().R.BeginTx(x.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		explain, want, never := "EXPLAIN QUERY PLAN ", []string{"ticket_updated (workspace_id=? AND updated_seq<?)", "s USING PRIMARY KEY (workspace_id=? AND ticket_id=?"}, "FOR ORDER BY"
		if engine == store.Postgres {
			explain, want, never = "EXPLAIN ", []string{"Backward using ticket_updated", "Presorted Key: t.updated_seq", "search_text_pkey", "(ticket_id = t.id)"}, "Hash"
			for _, off := range []string{"seqscan", "bitmapscan"} { // which a small table is read by
				if _, err := tx.ExecContext(x.ctx, "SET LOCAL enable_"+off+" = off"); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, titles := range []bool{true, false} {
			rows, err := tx.QueryContext(x.ctx, explain+search.Statement(2, titles), "a", 1, 9, 9, 9, "%a%", "%b%", 11)
			if err != nil {
				t.Fatal(err)
			}
			cols, _ := rows.Columns()
			var plan strings.Builder
			for rows.Next() {
				v, to := make([]any, len(cols)), make([]any, len(cols))
				for i := range v {
					to[i] = &v[i]
				}
				if err := rows.Scan(to...); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintln(&plan, v[len(v)-1])
			}
			rows.Close()
			for _, w := range want {
				if !strings.Contains(plan.String(), w) {
					t.Errorf("titles %v: the plan lacks %q:\n%s", titles, w, plan.String())
				}
			}
			if strings.Contains(plan.String(), never) {
				t.Errorf("titles %v: the plan has %q:\n%s", titles, never, plan.String())
			}
		}
	})
}

// TestQueryParity: both databases answer random words over random texts
// alike, a page at a time.
func TestQueryParity(t *testing.T) {
	var first []string
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		rng := rand.New(rand.NewPCG(296, 1))
		parts := strings.Fields("Export run_export app/run.go Übersicht STRASSE Straße ＡＢＣ abc a_b 100% 50 漢字 字 한글 naïve PA-1 PA-12 x.y (card) card, Card's … ﬁn")
		text := func(n int) string {
			var out []string
			for range 1 + rng.IntN(n) {
				out = append(out, parts[rng.IntN(len(parts))]+[]string{"", "", ".", "\n"}[rng.IntN(4)])
			}
			return strings.TrimSpace(strings.Join(out, " "))
		}
		for range 15 {
			k := x.call("ticket.create", "", body{"type": "bug", "title": strings.ReplaceAll(text(3), "\n", " "), "summary": body{"goal": text(6)}})
			for range rng.IntN(3) {
				x.call("entry.append", k, body{"type": "note", "body": text(12)})
			}
		}
		var got []string
		found := 0
		for range 60 {
			typed := []rune(parts[rng.IntN(len(parts))])
			at := rng.IntN(len(typed))
			words := string(typed[at:])
			if rng.IntN(2) == 0 {
				words += " " + parts[rng.IntN(len(parts))]
			}
			b := body{"words": words, "limit": 1 + rng.IntN(5)}
			r := x.lead.Call("search.query", nil, b)
			var out api.SearchQueryOut
			_ = json.Unmarshal(r.Body, &out)
			found += min(1, len(out.Rows))
			line := fmt.Sprintf("%q %d %v", words, r.Status, out.NextCursor != "")
			for _, row := range out.Rows {
				line += fmt.Sprintf(" %s:%s:%q", row.Key, row.In, row.Text)
			}
			got = append(got, line)
		}
		if found < 20 || found == 60 {
			t.Errorf("%d of 60 searches find a ticket, which compares too little", found)
		}
		if first == nil {
			first = got
			return
		}
		for i := range got {
			if got[i] != first[i] {
				t.Errorf("one database answers %s\nand the other %s", first[i], got[i])
			}
		}
	})
}
