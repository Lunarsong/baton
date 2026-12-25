package claim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// told is what agent c reads of the tickets it lost: the notices of a call,
// its needs.get's Check, its digest's claims and the stream's words for
// the claims' ends since start, each as its place gives it.
type told struct{ notices, check, digest, stream []string }

func readLost(t *testing.T, c *apitest.Client, after int64) (out told) {
	t.Helper()
	// needs.get's own reply is the call whose notices it reads.
	r := c.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK)
	var beside struct{ Notices []string }
	if err := json.Unmarshal(r.Body, &beside); err != nil {
		t.Fatal(err)
	}
	out.notices = beside.Notices
	var n api.NeedsGetOut
	r.JSON(t, &n)
	for _, s := range n.Sections {
		for _, k := range s.Checks {
			if s.Section == api.SectionCheck && k.Source == "claim_lost" {
				out.check = append(out.check, k.Ticket+" "+k.Code+": "+k.What+": "+k.Move)
			}
		}
	}
	var d api.Digest
	c.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
	for _, k := range d.Claims.Rows {
		out.digest = append(out.digest, strings.TrimSuffix(fmt.Sprintf("%s %s: %s; %s v%d", k.Ticket, k.Why, k.Text, k.MoveTo, k.TicketVersion), ";  v0"))
	}
	var e api.EventReadOut
	c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {fmt.Sprint(after)}, "addressed_to": {"me"},
		"types": {"claim.expired,claim.returned,claim.revoked"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
	for _, x := range e.Events {
		out.stream = append(out.stream, x.Type+": "+x.Why)
	}
	return out
}

// runCall makes the one call that line gives, as an agent types it.
func runCall(t *testing.T, c *apitest.Client, line string) *apitest.Response {
	t.Helper()
	_, call, ok := strings.Cut(line, "baton call ")
	if !ok {
		t.Fatalf("no call in %q", line)
	}
	op, rest, _ := strings.Cut(call, " key=")
	key, b := strings.TrimSpace(rest), "{}"
	if k, quoted, ok := strings.Cut(rest, " --body '"); ok {
		key = k
		b, _, _ = strings.Cut(quoted, "'")
	}
	key, _, _ = strings.Cut(key, ",")
	return c.Call(op, apitest.P{"key": key}, []byte(b))
}

func head(t *testing.T, w *apitest.World) (seq int64) {
	t.Helper()
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT MAX(seq) FROM event WHERE workspace_id = ?", w.WS(apitest.PA)).Scan(&seq); err != nil {
		t.Fatal(err)
	}
	return seq
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func working(t *testing.T, w *apitest.World, a *apitest.Client, n int) string {
	t.Helper()
	key := newTicket(t, w, n)
	move(t, w.Lead(), key, 1, "ready")
	take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
	return key
}

// TestLostTold (BAT-239, BAT-D121): an agent whose claim ran out reads, in
// a call's notices, its needs.get, its digest and its stream, that the
// ticket is quiet since when, when it goes back to ready, and the call that
// takes it; then that it lost it, and the call that takes it and moves it
// on. Another session on another connection reads it too; the words are
// the same an hour apart; the call is accepted as written; and it ends when
// the ticket is held, moves on or is handed off. Guards lost_told and
// notice_lost.
func TestLostTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, lead := w.Agent("impl-1", "host-1", "implementer"), w.Lead()
		tick := func(d time.Duration) { w.Clock.Advance(d); w.RunJob(t, "claim.reap") }
		at := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2 Jan 15:04") }

		key := working(t, w, a, 1)
		start, end := head(t, w), w.Clock.NowMs()+15*60_000
		tick(20 * time.Minute)
		quiet := "quiet since " + at(end) + " UTC, goes back to ready at " + at(end+4*3600_000)
		call := "baton call claim.take key=" + key
		got := readLost(t, a, start)
		same(t, "quiet, a call's notices", got.notices, []string{key + ": " + quiet + ". Take it: " + call})
		same(t, "quiet, needs.get", got.check, []string{key + " quiet: " + quiet + ": " + call})
		same(t, "quiet, the digest", got.digest, []string{key + " quiet: " + quiet})
		same(t, "quiet, the stream", got.stream, []string{"claim.expired: " + key + ": " + quiet + ". Take it: " + call})
		tick(time.Hour)
		later := readLost(t, a, start)
		same(t, "an hour later, the notices", later.notices, got.notices)
		next := w.Agent("impl-1", "host-9", "implementer")
		same(t, "a session on another connection, the notices", readLost(t, next, start).notices, got.notices)
		same(t, "the same, its needs.get", readLost(t, next, start).check, got.check)

		tick(3 * time.Hour)
		lost := "you lost it: back in ready, quiet since " + at(end) + " UTC"
		call += ` --body '{"expected_version":5,"move_to":"in-progress"}'`
		got = readLost(t, a, start)
		same(t, "returned, a call's notices", got.notices, []string{key + ": " + lost + ". Take it: " + call})
		same(t, "returned, needs.get", got.check, []string{key + " returned: " + lost + ": " + call + ", or give it up with handoff.write"})
		same(t, "returned, the digest", got.digest, []string{key + " returned: " + lost + "; in-progress v5"})
		same(t, "returned, the stream", got.stream[1:], []string{"claim.returned: " + key + ": " + lost + ". Take it: " + call})
		tick(20 * time.Hour)
		day := w.Agent("impl-1", "host-8", "implementer")
		same(t, "a day later, a new session's notices", readLost(t, day, start).notices, got.notices)

		var news api.NeedsGetOut
		day.Call("needs.get", apitest.P{"since": fmt.Sprintf("PA:%d", start), "section": "news"}, nil).WantStatus(t, http.StatusOK).JSON(t, &news)
		if rows := news.Sections[0].Checks; len(rows) != 1 || rows[0].Code != "returned" || rows[0].What != lost {
			t.Errorf("news of the lapse and the return: %+v, want one row", rows)
		}

		runCall(t, next, got.notices[0]).WantSuccess(t)
		if state, card := quietCard(t, w, key); state != "in-progress" || card.Holder == nil {
			t.Errorf("after the call it gave, %s is in %s held by %+v", key, state, card.Holder)
		}
		if g := readLost(t, next, start); g.notices != nil || g.check != nil {
			t.Errorf("held again, it is still told %q, %q", g.notices, g.check)
		}
		if g := readLost(t, day, start); len(g.digest) != 1 || !strings.HasPrefix(g.digest[0], key+" on another connection: held by your session") {
			t.Errorf("its other session's digest: %q, want the ticket as its own", g.digest)
		}

		// The ready ticket is handed off with no claim: given up, once.
		next.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "half", "stopped_at": "Half done.", "release": true}).WantSuccess(t)
		a = w.Agent("impl-1", "host-7", "implementer")
		gave, moved := working(t, w, a, 2), working(t, w, a, 3)
		tick(16 * time.Minute)
		tick(4 * time.Hour)
		a.Call("handoff.write", apitest.P{"key": gave}, body{"idempotency_key": "give-up", "stopped_at": "Not going on."}).WantSuccess(t)
		w.Clock.Advance(time.Minute)
		move(t, lead, moved, 5, "in-progress")
		if g := readLost(t, a, start); g.notices != nil || g.check != nil || g.digest != nil {
			t.Errorf("given up and moved on, it is still told %q, %q, %q", g.notices, g.check, g.digest)
		}
		if state, _ := quietCard(t, w, gave); state != "ready" {
			t.Errorf("the ticket given up is in %s, want ready", state)
		}
		// A person's own move there is not the loss.
		move(t, lead, moved, 6, "ready")
		if g := readLost(t, a, start); g.notices != nil || g.check != nil {
			t.Errorf("moved to ready by a person, it is told %q, %q", g.notices, g.check)
		}
	})
}

// TestLapseAfterNote (BAT-239, BAT-D121): a hand-off an agent writes while
// it keeps its claim is a note on the way. When the claim then runs out,
// the ticket is quiet like any other, its agent told and, after the hours,
// back in ready; where the workflow has no way back it stays, and its
// person is asked to look. Guard quiet_note.
func TestLapseAfterNote(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		tick := func(d time.Duration) { w.Clock.Advance(d); w.RunJob(t, "claim.reap") }
		note := func(a *apitest.Client, key, at string) {
			t.Helper()
			a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "note:" + key, "stopped_at": at}).WantSuccess(t)
		}
		flags := func(when, key, state, flag string) {
			t.Helper()
			if s, card := quietCard(t, w, key); s != state || !slices.Contains(card.ClaimFlags, flag) && flag != "" ||
				flag != api.FlagHandedOff && slices.Contains(card.ClaimFlags, api.FlagHandedOff) {
				t.Errorf("%s: %s is in %s, flagged %v; want %s, %q", when, key, s, card.ClaimFlags, state, flag)
			}
		}
		a := w.Agent("impl-1", "host-1", "implementer")
		key := working(t, w, a, 1)
		start := head(t, w)
		note(a, key, "Half done.")
		tick(16 * time.Minute)
		var payload string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE type = 'claim.expired' ORDER BY seq DESC LIMIT 1").Scan(&payload); err != nil ||
			!strings.Contains(payload, key) || !strings.Contains(payload, `"returns_to":"ready"`) || !strings.Contains(payload, `"quiet":true`) {
			t.Errorf("the lapse after a note: %s, %v; want it quiet, back to ready", payload, err)
		}
		flags("its claim ran out", key, "in-progress", api.FlagQuiet)
		if g := readLost(t, a, start); len(g.check) != 1 || !strings.Contains(g.check[0], "goes back to ready") {
			t.Errorf("its agent's Check: %q, want the ticket quiet", g.check)
		}
		tick(4 * time.Hour)
		flags("its hours are over", key, "ready", "")

		noWayBack(t, w)
		a = w.Agent("impl-1", "host-1", "implementer")
		stays := working(t, w, a, 2)
		note(a, stays, "Half done.")
		tick(16 * time.Minute)
		tick(4*time.Hour + 2*time.Minute)
		flags("with no way back", stays, "in-progress", "stranded")
		same(t, "its person's Check", strandedRows(t, w), []string{"lease: impl-1's claim on " + stays + " ran out, and nobody is working on it"})

		// A day after a note the ticket is not Not moved, handed off, as
		// well, which would be a second row for one fact; nor is one that
		// its holder still holds.
		a = w.Agent("impl-1", "host-1", "implementer")
		held := working(t, w, a, 3)
		note(a, held, "Half done.")
		for _, q := range []string{`UPDATE claim SET expires_at = ? WHERE state = 'active' AND session_id = ?`, `UPDATE session SET expires_at = ? WHERE id = ?`} {
			if _, err := w.Store().W.ExecContext(context.Background(), q, w.Clock.NowMs()+48*3600_000, a.SessionID); err != nil {
				t.Fatal(err)
			}
		}
		tick(25 * time.Hour)
		for _, key := range []string{stays, held} {
			if s, card := quietCard(t, w, key); s != "in-progress" || card.Behind != "" || (card.Holder != nil) != (key == held) {
				t.Errorf("a day after its note %s is in %s, Not moved %q, holder %+v", key, s, card.Behind, card.Holder)
			}
		}
	})
}

// TestLostHeld (BAT-239): an agent whose lost ticket another took is told
// who has it, and given no call: by the event of the lapse and in its
// digest; its Check has no row. Guard lost_held.
func TestLostHeld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, b := w.Agent("impl-1", "host-1", "implementer"), w.Agent("impl-2", "host-2", "implementer")
		key, start := working(t, w, a, 1), head(t, w)
		var news api.NeedsGetOut
		a.Call("needs.get", apitest.P{"since": fmt.Sprintf("PA:%d", start)}, nil).WantStatus(t, http.StatusOK)
		w.Clock.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		take(b, key, nil).WantSuccess(t)
		words := "you lost it, and impl-2 holds it since " + time.UnixMilli(w.Clock.NowMs()).UTC().Format("2 Jan 15:04") + " UTC: nothing to take"
		got := readLost(t, a, start)
		same(t, "a call's notices", got.notices, []string{key + ": " + words})
		same(t, "needs.get's Check", got.check, nil)
		same(t, "the digest", got.digest, []string{key + " held: " + words})
		same(t, "the stream", got.stream, []string{"claim.expired: " + key + ": " + words})
		a.Call("needs.get", apitest.P{"since": fmt.Sprintf("PA:%d", start), "section": "news"}, nil).WantStatus(t, http.StatusOK).JSON(t, &news)
		if len(news.Sections) != 1 || len(news.Sections[0].Checks) != 1 || news.Sections[0].Checks[0].What != words {
			t.Errorf("news: %+v", news.Sections)
		}
		if g := readLost(t, a, start); g.notices != nil || g.digest != nil {
			t.Errorf("told again: %q, %q", g.notices, g.digest)
		}
	})
}

// noWayBack takes from PA's workflow every edge that a lapse could take
// back to ready, leaving one that needs a reason.
func noWayBack(t *testing.T, w *apitest.World) {
	t.Helper()
	var got api.ConfigGetOut
	w.Lead().Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	for i := range got.Config.Workflow.Transitions {
		if e := &got.Config.Workflow.Transitions[i]; e.To == "ready" && slices.Contains(e.From, "in-progress") {
			e.Guards.RequiresReason = true
		}
	}
	got.Config.Types = slices.Clone(got.Config.Types)
	w.Lead().Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).WantSuccess(t)
}

// strandedRows are the lead's Check rows of tickets their agents left.
func strandedRows(t *testing.T, w *apitest.World) (out []string) {
	t.Helper()
	var n api.NeedsGetOut
	w.Lead().Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
	for _, s := range n.Sections {
		for _, k := range s.Checks {
			if k.Source == api.CheckClaimStranded {
				out = append(out, k.Code+": "+k.What)
			}
		}
	}
	return out
}

// TestLostStays (BAT-239): where a lapse has no way back to ready, or a
// claim ended with its session, no place says that the ticket goes back: it
// stays where it is, and a person is asked to look at it when the hours
// end, which the person's Check then does. The call is accepted, after an
// idle stop too. Guards lost_stays and stranded_lapse.
func TestLostStays(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, how := range []string{"no way back", "session ended"} {
			w := apitest.New(t, engine)
			a := w.Agent("impl-1", "host-1", "implementer")
			row := "session_ended: impl-1 ended its session still holding PA-1, and nobody is working on it"
			if how == "no way back" {
				noWayBack(t, w)
				row = "lease: impl-1's claim on PA-1 ran out, and nobody is working on it"
			}
			key, start := working(t, w, a, 1), head(t, w)
			end := w.Clock.NowMs() + 15*60_000
			if how == "session ended" {
				end = w.Clock.NowMs()
				a.Call("session.end", apitest.P{"id": a.SessionID}, body{"abandon": true}).WantSuccess(t)
				row = strings.Replace(row, "session_ended", "abandoned", 1)
				a = w.Agent("impl-1", "host-1", "implementer")
			}
			at := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2 Jan 15:04") }
			w.Clock.Advance(20 * time.Minute)
			w.RunJob(t, "claim.reap")
			quiet := "quiet since " + at(end) + " UTC, stays in in-progress, and a person is asked to look at it at " + at(end+4*3600_000)
			got := readLost(t, a, start)
			line := key + ": " + quiet + ". Take it: baton call claim.take key=" + key
			same(t, how+", a call's notices", got.notices, []string{line})
			same(t, how+", needs.get", got.check, []string{key + " quiet: " + quiet + ": baton call claim.take key=" + key})
			same(t, how+", the digest", got.digest, []string{key + " quiet: " + quiet})
			if len(got.stream) != 1 || !strings.HasSuffix(got.stream[0], ": "+line) {
				t.Errorf("%s, the stream: %q", how, got.stream)
			}
			if _, card := quietCard(t, w, key); card.Quiet == nil || card.Quiet.Since != end || card.Quiet.BackTo != "" {
				t.Errorf("%s: the card is quiet %+v, want since %d and no way back", how, card.Quiet, end)
			}
			same(t, how+", the person's rows meanwhile", strandedRows(t, w), nil)
			w.Clock.Advance(4 * time.Hour)
			w.RunJob(t, "claim.reap")
			same(t, how+", the person's rows after the hours", strandedRows(t, w), []string{row})
			got = readLost(t, a, start)
			quiet = "quiet since " + at(end) + " UTC, stays in in-progress, a person is asked to look at it"
			same(t, how+", needs.get after the hours", got.check, []string{key + " quiet: " + quiet + ": baton call claim.take key=" + key})
			same(t, how+", the notices after them", got.notices, nil)
			runCall(t, a, got.check[0]).WantSuccess(t)
			same(t, how+", the person's rows once it is held", strandedRows(t, w), nil)

			// Its renewals stop at the idle limit, and it lapses again.
			for m := 0; m < 125; m += 5 {
				w.Clock.Advance(5 * time.Minute)
				renew(t, a, body{"tickets": []string{key}})
			}
			w.Clock.Advance(15 * time.Minute)
			w.RunJob(t, "claim.reap")
			runCall(t, a, readLost(t, a, start).notices[0]).WantSuccess(t)
		}
	})
}

// TestQuietAnswer (BAT-239): with no quiet hours, a ticket that waited on a
// person goes back to ready only when its agent has had its claim's length,
// an hour at most, from the answer to come back for it. Guard quiet_answer.
func TestQuietAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		setQuietHours(t, w, 0)
		a := w.Agent("impl-1", "host-1", "implementer")
		in := func(what, key, want string) {
			t.Helper()
			if got, _ := quietCard(t, w, key); got != want {
				t.Errorf("%s: %s is in %s, want %s", what, key, got, want)
			}
		}
		tick := func(d time.Duration) { w.Clock.Advance(d); w.RunJob(t, "claim.reap") }
		for i, c := range []struct {
			answered, lease, grace time.Duration
			ttl                    int
		}{
			{3 * time.Hour, 15 * time.Minute, 15 * time.Minute, 0},     // long after the lapse
			{14 * time.Minute, 15 * time.Minute, 15 * time.Minute, 0},  // a minute before it
			{3 * time.Hour, 2 * time.Hour, time.Hour, 7200},            // a claim longer than an hour
			{119 * time.Minute, 2 * time.Hour, 60 * time.Minute, 7200}, // the same, just before it
		} {
			key := newTicket(t, w, i+1)
			move(t, w.Lead(), key, 1, "ready")
			b := body{"move_to": "in-progress", "expected_version": 2}
			if c.ttl > 0 {
				b["ttl_s"] = c.ttl
			}
			take(a, key, b).WantSuccess(t)
			var q api.EntryAppendOut
			a.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": key + "-ask", "type": "question", "body": "Which total is right?",
				"fields": body{"addressee": apitest.LeadHandle}}).WantSuccess(t).JSON(t, &q)
			a.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": key + "-wait", "kind": "question", "target": q.Entry.ID}).WantSuccess(t)
			tick(c.answered)
			in("before the answer", key, "in-progress")
			w.Lead().Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": key + "-say", "type": "answer", "body": "The receipt's.",
				"fields": body{"target": q.Entry.ID}}).WantSuccess(t)
			tick(c.grace - time.Minute)
			in(fmt.Sprintf("case %d, a minute before its time is over", i), key, "in-progress")
			tick(90 * time.Second)
			in(fmt.Sprintf("case %d, after it", i), key, "ready")
		}
	})
}

// TestQuietFirstTick (BAT-239): the first tick of a server upgraded from
// one with no quiet hours finds tickets that lapsed days ago: each goes back
// to ready once, with its note and its event, and its agent has one row for
// each, however often the reaper runs.
func TestQuietFirstTick(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		setQuietHours(t, w, 168)
		a := w.Agent("impl-1", "host-1", "implementer")
		var keys []string
		for n := 1; n <= 3; n++ {
			keys = append(keys, working(t, w, a, n))
		}
		w.Clock.Advance(16 * time.Minute)
		w.RunJob(t, "claim.reap")
		w.Clock.Advance(100 * time.Hour)
		// The claims' ends as the server before this one recorded them.
		setQuietHours(t, w, 4)
		count := func(what, sql string, want int) {
			t.Helper()
			var n int
			if err := w.Store().R.QueryRowContext(context.Background(), sql).Scan(&n); err != nil || n != want {
				t.Errorf("%s: %d, %v; want %d", what, n, err, want)
			}
		}
		for i := range 5 {
			w.RunJob(t, "claim.reap")
			w.Clock.Advance(15 * time.Second)
			if i == 4 {
				w.Clock.Advance(2 * time.Hour)
				w.RunJob(t, "claim.reap")
			}
			count("returns", "SELECT COUNT(*) FROM event WHERE type = 'claim.returned'", 3)
			count("notes", "SELECT COUNT(*) FROM entry WHERE type = 'note' AND body LIKE '%then quiet for%'", 3)
			count("ready", "SELECT COUNT(*) FROM ticket WHERE state = 'ready'", 3)
		}
		next := w.Agent("impl-1", "host-1", "implementer")
		got := readLost(t, next, 0)
		if len(got.check) != 3 || len(got.digest) != 3 || len(got.notices) != 1 || !strings.Contains(got.notices[0], ": you lost it: back in ready") {
			t.Errorf("its agent reads %q, %q, %q; want a row for each and one line", got.check, got.digest, got.notices)
		}
		for i, key := range keys {
			if len(got.check) == 3 && !strings.HasPrefix(got.check[i], key+" returned: ") {
				t.Errorf("row %d is %q, want %s's", i, got.check[i], key)
			}
		}
	})
}

// TestLostGiven (BAT-239): an agent is not told to take a ticket that was
// given to another since it lost it, quiet or back in ready; it is told of
// one it shares, and of one it held though it was another's all along.
func TestLostGiven(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, lead := w.Agent("impl-1", "host-1", "implementer"), w.Lead()
		w.Agent("impl-2", "host-2", "implementer")
		give := func(key string, to ...string) {
			t.Helper()
			lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": stateOf(t, lead, key).Version, "assignees": to}).WantSuccess(t)
		}
		told := func(what string, want ...string) {
			t.Helper()
			got := readLost(t, a, 0)
			var check []string
			for _, r := range got.check {
				key, _, _ := strings.Cut(r, " ")
				check = append(check, key)
			}
			same(t, what+", its rows", check, want)
			if len(got.digest) != len(want) {
				t.Errorf("%s, its digest: %q, want %d", what, got.digest, len(want))
			}
			for _, n := range got.notices {
				if strings.Contains(n, "claim.take key=PA-1") {
					t.Errorf("%s, it is told %q", what, n)
				}
			}
		}
		given, shared, others := working(t, w, a, 1), working(t, w, a, 2), newTicket(t, w, 3)
		give(others, apitest.LeadHandle)
		move(t, lead, others, 2, "ready")
		take(a, others, body{"move_to": "in-progress", "expected_version": 3}).WantSuccess(t)
		w.Clock.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		give(given, "impl-2")
		give(shared, "impl-1", "impl-2")
		told("quiet", shared, others)
		w.Clock.Advance(4 * time.Hour)
		w.RunJob(t, "claim.reap")
		told("back in ready", shared, others)
		give(others, "impl-2")
		told("the third given away in ready", shared)
	})
}
