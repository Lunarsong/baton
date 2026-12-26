package needs_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// news reads needs.get with since as c, with the other parameters in more.
func news(t *testing.T, c *apitest.Client, since string, more ...string) api.NeedsGetOut {
	t.Helper()
	q := url.Values{"since": {since}}
	for i := 0; i < len(more); i += 2 {
		q.Set(more[i], more[i+1])
	}
	return needs(t, c, q)
}

// told is a read's news, each row its source and its ticket or decision.
func told(t *testing.T, out api.NeedsGetOut) []string {
	t.Helper()
	got := []string{}
	for _, r := range section(t, out, api.SectionNews).Checks {
		on := r.Ticket
		if on == "" {
			on = r.Object
		}
		got = append(got, r.Source+" "+on)
	}
	return got
}

// here is since for the workspaces' heads now.
func here(t *testing.T, w *world, keys ...string) string {
	t.Helper()
	at := []string{}
	for _, k := range keys {
		var hash string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT head_hash FROM workspace WHERE id = ?`, w.WS(k)).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		at = append(at, k+":"+api.PlaceAt(headSeq(t, w, k), hash).String())
	}
	return strings.Join(at, ",")
}

// wantTold fails unless a read's news is want.
func wantTold(t *testing.T, what string, out api.NeedsGetOut, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := told(t, out); !slices.Equal(got, want) {
		t.Errorf("%s: news %q, want %q", what, got, want)
	}
}

func (w *world) exec(stmt string, args ...any) {
	w.t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), stmt, args...); err != nil {
		w.t.Fatal(err)
	}
}

// event records an event of ws by lead on object, addressed to parties,
// outside the commands, for the kinds and the numbers a test needs of them.
func (w *world) event(ws, typ, objectType, object string, at int64, payload body, parties ...string) int64 {
	w.t.Helper()
	seq, redacted := headSeq(w.t, w, ws)+1, 0
	if payload["redacted"] == true {
		redacted = 1
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		w.t.Fatal(err)
	}
	w.exec(`INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash, redacted)
		VALUES (?, ?, ?, ?, 'human', '{"handle":"lead"}', ?, ?, ?, 1, ?, '', '', ?, ?)`, w.WS(ws), seq, at, w.ActorID(apitest.LeadHandle), typ, objectType, object, string(raw), fmt.Sprintf("%064x", seq), redacted)
	for _, p := range parties {
		w.exec(`INSERT INTO event_audience (workspace_id, seq, party) VALUES (?, ?, ?)`, w.WS(ws), seq, p)
	}
	w.exec(`UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = ?`, seq, fmt.Sprintf("%064x", seq), w.WS(ws))
	return seq
}

// decisionID is a decision's id by key.
func (w *world) decisionID(key string) string {
	w.t.Helper()
	ws, n, _ := strings.Cut(key, "-D")
	var id string
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT id FROM decision WHERE workspace_id = ? AND CAST(number AS TEXT) = ?`, w.WS(ws), n).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// TestNewsKinds (BAT-240): each kind of news shows once, with the words and
// the read its row names, and is gone past next_since; two equal reads give
// equal answers, for a read moves nothing; news counts nowhere; and a
// waiting row that began after the cursor is marked new, one from before is
// not. The kinds whose commands need days or a config are recorded as
// their commands record them.
func TestNewsKinds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		tk := w.ticket(apitest.PA, "Totals on the receipt")
		old := w.ask(w.lead, tk, "impl-1")
		d := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		q := w.ask(w.impl, tk, apitest.LeadHandle)
		wait := func(kind, target string) string {
			var out api.WaitAddOut
			w.impl.Call("wait.add", apitest.P{"key": tk}, body{"idempotency_key": w.key("wait"), "kind": kind, "target": target}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Wait.ID
		}
		wait("question", q)
		third := w.ticket(apitest.PA, "The import")
		closed, cancelled, own := wait("actor", apitest.LeadHandle), wait("ticket", third), wait("actor", "pat")
		start := here(t, w, apitest.PA, apitest.PB)
		if out := news(t, w.impl, start); len(told(t, out)) != 0 || out.NextSince != start || out.Epoch == "" {
			t.Fatalf("nothing new: news %q, next_since %s, epoch %q; want none, %s and an epoch", told(t, out), out.NextSince, out.Epoch, start)
		}
		w.Advance(time.Second)
		// Its own act is never news.
		w.impl.Call("wait.close", apitest.P{"key": tk, "id": own}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		w.answer(w.lead, d)
		w.lead.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("answer"), "type": "answer", "body": "The one with tax.",
			"fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		w.lead.Call("wait.close", apitest.P{"key": tk, "id": closed}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		w.lead.Call("wait.cancel", apitest.P{"key": tk, "id": cancelled}, body{"expected_version": 1, "reason": "Not needed"}).WantStatus(t, http.StatusOK)
		me, id, now := "actor:"+w.ActorID("impl-1"), w.decisionID(d), w.Clock.NowMs()
		w.event(apitest.PA, "decision.answered", "decision", id, now, body{"key": d, "kind": "delegate", "delegate_to": "pat"}, me)
		w.event(apitest.PA, "decision.answered", "decision", id, now, body{"key": d, "kind": "ratify"}, me)
		w.event(apitest.PA, "decision.defaulted", "decision", id, now, body{"key": d, "kind": "default", "option": "B"}, me)
		w.event(apitest.PA, "decision.answered", "decision", id, now, body{"key": d, "kind": "override", "option": "B"}, me)
		w.event(apitest.PA, "decision.superseded", "decision", id, now, body{"key": d, "by": "PA-D9"}, me)
		w.event(apitest.PA, "decision.moot", "decision", id, now, body{"key": d}, me)
		w.event(apitest.PA, "ratification.stood", "decision", id, now, body{"key": d}, me)
		w.event(apitest.PA, "decision.answered", "decision", id, now, body{"redacted": true}, me)
		fresh := w.ask(w.lead, tk, "impl-1")

		out := news(t, w.impl, start)
		if again := news(t, w.impl, start); !reflect.DeepEqual(out, again) {
			t.Errorf("two equal reads differ:\n%+v\n%+v", out, again)
		}
		want := []string{"answered " + d, "question_answered " + tk, "wait_satisfied " + tk, "wait_closed " + tk, "wait_cancelled " + tk,
			"delegated " + d, "ratified " + d, "default_applied " + d, "overridden " + d, "superseded " + d, "moot " + d, "stood " + d, "answered " + d}
		got := told(t, out)
		if len(got) == len(want) {
			// The answer and the wait it met are one command's two events.
			slices.Sort(got[1:3])
		}
		if !slices.Equal(got, want) {
			t.Fatalf("news %q\nwant %q", got, want)
		}
		words := map[string]string{}
		for _, r := range section(t, out, api.SectionNews).Checks {
			if words[r.Source] == "" {
				words[r.Source] = strings.Join([]string{r.Actor, r.Option, r.Answer, r.Target, r.What, r.Read}, "|")
			}
		}
		asked := "With a discount code and a gift card, which applies first?"
		for source, want := range map[string]string{
			"answered":          "lead|A|Discount first||" + asked + "|decision.get",
			"delegated":         "lead||pat||" + asked + "|decision.get",
			"default_applied":   "lead|B|Gift card first||" + asked + "|decision.get",
			"superseded":        "lead|||PA-D9|" + asked + "|decision.get",
			"question_answered": "lead||||The one with tax.|entry.get",
			"wait_satisfied":    "lead||||your wait on a question was met|ticket.get",
			"wait_closed":       "lead|||lead|your wait on lead was closed by hand|ticket.get",
			"wait_cancelled":    "lead|||" + third + "|your wait on " + third + " was cancelled: Not needed|ticket.get",
		} {
			if words[source] != want {
				t.Errorf("%s's row says %q, want %q", source, words[source], want)
			}
		}
		rows := section(t, out, api.SectionNews).Checks
		if last := rows[len(rows)-1]; last.What != "" || last.Answer != "" {
			t.Errorf("a redacted event's row has words: %+v", last)
		}
		if n := out.Counts; n.Total != n.Decide+n.Ratify+n.Approve+n.Answer+n.Unblock+n.Review+n.Check+n.Answers {
			t.Errorf("news is counted: %+v", n)
		}
		for _, r := range section(t, out, api.SectionAnswer).Rows {
			if want := map[string]bool{old: false, fresh: true}[r.Object]; r.New != want {
				t.Errorf("question %s: new %v, want %v", r.Object, r.New, want)
			}
		}
		next := news(t, w.impl, out.NextSince, "epoch", out.Epoch)
		wantTold(t, "past the cursor", next)
		if next.NextSince != out.NextSince || out.NextSince != here(t, w, apitest.PA, apitest.PB) {
			t.Errorf("next_since %s, then %s; want both the heads, %s", out.NextSince, next.NextSince, here(t, w, apitest.PA, apitest.PB))
		}
	})
}

// reply answers a decision as c with b.
func (w *world) reply(c *apitest.Client, key string, b body) {
	w.t.Helper()
	var d api.DecisionGetOut
	w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &d)
	b["expected_version"], b["idempotency_key"] = d.Decision.Version, w.key("reply")
	c.Call("decision.answer", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated)
}

// said is c's news after since, each row its source and object, then who
// did it, the option, the answer, the target and the code.
func said(t *testing.T, c *apitest.Client, since string) []string {
	t.Helper()
	got := []string{}
	for _, r := range section(t, news(t, c, since, "section", "news"), api.SectionNews).Checks {
		on := r.Ticket
		if on == "" {
			on = r.Object
		}
		got = append(got, strings.Join([]string{r.Source + " " + on, r.Actor, r.Option, r.Answer, r.Target, r.Code}, "|"))
	}
	return got
}

// TestNewsByCommand (BAT-240): what the commands that end a decision or a
// wait record reads as news to its raiser or to whom the wait was owed:
// an override is one row, with the answer it gives; what the server did by
// itself, a default applied or a ratification that stood, names no actor; a
// wait on another's question is not said to be on the agent's own; and a
// wait's end is no news to who holds its ticket.
func TestNewsByCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		rev := w.Agent("rev-1", "box-r", "reviewer", apitest.WithScopes("read", "write", "decide"))
		impl2 := w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		toRole := func(fields body) string { return w.raise(w.impl, apitest.PA, "role:reviewer", fields) }
		over, old := toRole(nil), w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		w.answer(rev, over)
		w.answer(w.lead, old)
		later := w.raise(w.impl, apitest.PA, apitest.LeadHandle, body{"supersedes": old})
		given, ratified, stood := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil), toRole(body{"requires_ratification": true}), toRole(body{"requires_ratification": true})
		w.answer(rev, ratified)
		w.answer(rev, stood)
		late := toRole(body{"default": body{"option": "B", "deadline": w.Clock.NowMs() + (4 * time.Hour).Milliseconds(), "on_deadline": "apply_default"}})
		blocked, tk, held := w.ticket(apitest.PA, "The export"), w.ticket(apitest.PA, "Totals on the receipt"), w.ticket(apitest.PA, "Totals on the invoice")
		moot := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil, blocked)
		withdrawn, open, answered := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil), w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil), toRole(nil)
		w.answer(rev, answered)
		stricter := func(key string, version int) {
			w.lead.Call("decision.reclassify", apitest.P{"key": key}, body{"idempotency_key": w.key("reclassify"), "expected_version": version, "kind": "product-direction"}).WantSuccess(t)
		}
		theirs := w.ask(w.coord, tk, apitest.LeadHandle)
		w.move(w.lead, held, "ready", nil)
		impl2.Call("claim.take", apitest.P{"key": held}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		var onLead api.WaitAddOut
		w.impl.Call("wait.add", apitest.P{"key": held}, body{"idempotency_key": w.key("wait"), "kind": "actor", "target": apitest.LeadHandle}).
			WantStatus(t, http.StatusCreated).JSON(t, &onLead)
		w.impl.Call("wait.add", apitest.P{"key": tk}, body{"idempotency_key": w.key("wait"), "kind": "question", "target": theirs}).WantStatus(t, http.StatusCreated)

		for _, x := range []struct {
			name string
			do   func()
			want []string
		}{
			{"overridden", func() {
				w.reply(w.lead, over, body{"kind": "override", "option": "B", "reasoning": "Second thoughts."})
			},
				[]string{"overridden " + over + "|lead|B|Gift card first||"}},
			{"superseded", func() { w.answer(w.lead, later) },
				[]string{"answered " + later + "|lead|A|Discount first||", "superseded " + old + "|lead|||" + later + "|"}},
			{"delegated", func() { w.reply(w.lead, given, body{"kind": "delegate", "delegate_to": "pat"}) },
				[]string{"delegated " + given + "|lead||pat||"}},
			{"ratified", func() { w.reply(w.lead, ratified, body{"kind": "ratify"}) }, []string{"ratified " + ratified + "|lead||||"}},
			{"moot", func() { w.move(w.lead, blocked, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed."}}) },
				[]string{"moot " + moot + "|lead||||"}},
			{"withdrawn by whom it was addressed to", func() {
				w.lead.Call("decision.withdraw", apitest.P{"key": withdrawn}, body{"expected_version": 1, "reason": "Settled in the plan."}).WantStatus(t, http.StatusOK)
			}, []string{"withdrawn " + withdrawn + "|lead||||"}},
			{"reclassified while open", func() { stricter(open, 1) }, []string{"reclassified " + open + "|lead||product-direction||"}},
			{"reclassified once answered", func() { stricter(answered, 2) },
				[]string{"reclassified " + answered + "|lead||product-direction|" + "PA-D12" + "|"}},
			{"a wait on another's question", func() {
				w.lead.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("answer"), "type": "answer", "body": "The one with tax.",
					"fields": body{"target": theirs}}).WantStatus(t, http.StatusCreated)
			}, []string{"wait_satisfied " + tk + "|lead||||"}},
			{"a wait on the ticket another holds", func() {
				w.lead.Call("wait.close", apitest.P{"key": held, "id": onLead.Wait.ID}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
			}, []string{"wait_closed " + held + "|lead|||lead|"}},
			{"defaulted", func() { w.Advance(5 * time.Hour); w.RunJob(t, "decision.deadline") },
				[]string{"default_applied " + late + "||B|Gift card first||"}},
		} {
			at := here(t, w, apitest.PA)
			x.do()
			if got := said(t, w.impl, at); !slices.Equal(got, x.want) {
				t.Errorf("%s: news %q, want %q", x.name, got, x.want)
			}
			if got := said(t, impl2, at); len(got) != 0 {
				t.Errorf("%s: news to another agent, %q; want none", x.name, got)
			}
			for _, r := range section(t, news(t, w.impl, at), api.SectionNews).Checks {
				if strings.Contains(r.What, "your question") {
					t.Errorf("%s: %q, and the question is another's", x.name, r.What)
				}
				if want := map[string]string{"withdrawn": "Settled in the plan."}[r.Source]; r.Reason != want {
					t.Errorf("%s: reason %q, want %q", x.name, r.Reason, want)
				}
			}
		}
		// Seven days on, past the session's end: the agent's connection reads.
		at := here(t, w, apitest.PA)
		w.Advance(7 * 24 * time.Hour)
		w.RunJob(t, "decision.deadline")
		if got, want := said(t, w.impl.Connection(), at), []string{"stood " + stood + "|||||"}; !slices.Equal(got, want) {
			t.Errorf("stood: news %q, want %q", got, want)
		}
	})
}

// TestNewsPages (BAT-240): 25 news rows of two workspaces, among events
// that are not the caller's, come in pages by next_since, none skipped and
// none twice, for the whole read, for section=news with a limit and for a
// page the 16 KB cuts; also when a workspace's clock went back. A read
// that shows one workspace's news, another section or the counts alone
// passes none of the rest.
func TestNewsPages(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		me, now := "actor:"+w.ActorID("impl-1"), w.Clock.NowMs()
		mine, theirs := map[string]string{}, w.decisionID(w.raise(w.coord, apitest.PA, apitest.LeadHandle, nil))
		for _, ws := range []string{apitest.PA, apitest.PB} {
			mine[ws] = w.decisionID(w.raise(w.impl, ws, apitest.LeadHandle, body{"context": "Before the release."}))
		}
		start := here(t, w, apitest.PA, apitest.PB)
		long := strings.Repeat("Gift cards first, then the code. ", 20)
		var want []string
		record := func(i int) {
			ws := []string{apitest.PA, apitest.PA, apitest.PB}[i%3]
			// An event on a ticket the agent holds, of someone else's decision.
			w.event(apitest.PA, "decision.answered", "decision", theirs, now, body{"kind": "option", "option": "A"}, me)
			at := now + int64(i)*1000
			if i == 9 {
				at = now
			}
			seq := w.event(ws, "decision.answered", "decision", mine[ws], at, body{"kind": "other", "text": long}, me)
			want = append(want, fmt.Sprintf("e%d.%d", w.WS(ws), seq))
			slices.Sort(want)
		}
		for i := range 25 {
			record(i)
		}
		pages := func(what string, sizes []int, more ...string) {
			t.Helper()
			since, got := start, []string{}
			var given []int
			for range 30 {
				out := news(t, w.impl, since, more...)
				s := section(t, out, api.SectionNews)
				if s.Count != len(want)-len(got) || s.More != s.Count-len(s.Checks) {
					t.Errorf("%s: after %d rows, count %d and more %d with %d rows given", what, len(got), s.Count, s.More, len(s.Checks))
				}
				if n := len(encoded(t, out)); n > api.NeedsMax {
					t.Errorf("%s: a page of %d bytes, over %d", what, n, api.NeedsMax)
				}
				if len(s.Checks) == 0 {
					break
				}
				given = append(given, len(s.Checks))
				for _, r := range s.Checks {
					got = append(got, r.ID)
				}
				since = out.NextSince
			}
			if sizes != nil && !slices.Equal(given, sizes) {
				t.Errorf("%s: pages of %v rows, want %v", what, given, sizes)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s: rows %v\nwant each of %v once", what, got, want)
			}
		}
		pages("whole reads", []int{20, 5})
		pages("section=news", []int{7, 7, 7, 4}, "section", "news", "limit", "7")
		out := news(t, w.impl, start, "workspace", apitest.PB)
		pa, _, _ := strings.Cut(start, ",")
		if s := section(t, out, api.SectionNews); len(s.Checks) != 8 || s.More != 0 || s.Count != 25 || !strings.HasPrefix(out.NextSince, pa+",") {
			t.Errorf("workspace=PB: %d rows, more %d of %d, next_since %s; want PB's 8, none more, 25, and PA where it was, %s", len(s.Checks), s.More, s.Count, out.NextSince, pa)
		}
		// One workspace fills the page alone: its place is its last row given.
		one := news(t, w.impl, fmt.Sprintf("%s,PB:%d", pa, headSeq(t, w, apitest.PB)), "section", "news", "limit", "5")
		rest := news(t, w.impl, one.NextSince, "section", "news")
		if a, b := section(t, one, api.SectionNews), section(t, rest, api.SectionNews); len(a.Checks) != 5 || a.More != 12 || len(b.Checks) != 12 {
			t.Errorf("PA's 17 rows alone: %d, more %d, then %d; want 5, 12 and 12", len(a.Checks), a.More, len(b.Checks))
		}
		// Fifty rows whose words fill them are more than 16 KB.
		for i := 25; i < 50; i++ {
			record(i)
		}
		w.exec(`UPDATE decision SET question = ? WHERE id IN (?, ?)`, long, mine[apitest.PA], mine[apitest.PB])
		pages("cut to 16 KB", nil, "section", "news", "limit", "50")
		if out := news(t, w.impl, start, "section", "news", "limit", "50"); len(section(t, out, api.SectionNews).Checks) == 50 {
			t.Error("the 16 KB cut nothing, so this test shows nothing of it")
		}

		if out := news(t, w.impl, start, "section", "decide"); out.NextSince != start {
			t.Errorf("section=decide, which gives no news, moves next_since from %s to %s", start, out.NextSince)
		}
		if out := news(t, w.impl, start, "fields", "counts"); out.NextSince != "" || out.Epoch != "" || out.Sections != nil {
			t.Errorf("fields=counts gives more than the counts: %+v", out)
		}
	})
}

// encoded is an answer as the API sends it, near enough to weigh it.
func encoded(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestNewsPlaces (BAT-240): no place is skipped without a word. A
// workspace the caller lost is named in left_out, as an unknown one is,
// and read on from its place once it is back; after a restore (another
// epoch), and for a cursor past the head, a workspace starts where the
// session's digest last read and is named in restarted; one since leaves
// out starts there too; a connection, which has no session, starts at the
// head and is told so in from_head.
func TestNewsPlaces(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		a, b := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil), w.raise(w.impl, apitest.PB, apitest.LeadHandle, nil)
		start := here(t, w, apitest.PA, apitest.PB)
		pa, pb, _ := strings.Cut(start, ",")
		w.answer(w.lead, a)
		w.answer(w.lead, b)
		both := []string{"answered " + a, "answered " + b}
		epoch := news(t, w.impl, start).Epoch

		wantTold(t, "since=session, a session with no digest", news(t, w.impl, "session"), both...)
		wantTold(t, "PB left out of since", news(t, w.impl, pa), both...)

		// Lost: named, its place kept, nothing of it shown; an unknown key
		// answers alike.
		var access, roles string
		row := w.Store().R.QueryRowContext(context.Background(), `SELECT access, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?`, w.WS(apitest.PB), w.ActorID("impl-1"))
		if err := row.Scan(&access, &roles); err != nil {
			t.Fatal(err)
		}
		w.exec(`DELETE FROM membership WHERE workspace_id = ? AND actor_id = ?`, w.WS(apitest.PB), w.ActorID("impl-1"))
		lost := news(t, w.impl, start, "epoch", epoch)
		wantTold(t, "PB lost", lost, both[0])
		if !slices.Equal(lost.LeftOut, []string{apitest.PB}) || !strings.HasSuffix(lost.NextSince, ","+pb) {
			t.Errorf("PB lost: left_out %v, next_since %s; want PB, and its place %s", lost.LeftOut, lost.NextSince, pb)
		}
		unknown := news(t, w.impl, pa+",ZZ"+strings.TrimPrefix(pb, apitest.PB), "epoch", epoch)
		if got, want := string(encoded(t, unknown)), strings.ReplaceAll(strings.ReplaceAll(string(encoded(t, lost)), `"PB"`, `"ZZ"`), ",PB:", ",ZZ:"); got != want {
			t.Errorf("an unknown workspace answers\n%s\nand one the caller may not read\n%s", got, want)
		}
		// Lost across a restore: its place is void, and none is given for it.
		if out := news(t, w.impl, start, "epoch", "another"); !slices.Equal(out.LeftOut, []string{apitest.PB}) || strings.Contains(out.NextSince, apitest.PB) {
			t.Errorf("PB lost, another epoch: left_out %v, next_since %s; want PB named, with no place", out.LeftOut, out.NextSince)
		}
		w.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, 1, 'a', 1, 'a')`,
			w.WS(apitest.PB), w.ActorID("impl-1"), access, roles)
		wantTold(t, "PB back", news(t, w.impl, lost.NextSince, "epoch", epoch), both[1])

		// A role changed: news is the agent's own, so it stays.
		w.exec(`UPDATE membership SET role_labels = '["reviewer"]' WHERE actor_id = ?`, w.ActorID("impl-1"))
		wantTold(t, "another role", news(t, w.impl, start, "epoch", epoch), both...)
		w.exec(`UPDATE membership SET role_labels = ? WHERE actor_id = ?`, roles, w.ActorID("impl-1"))

		head := here(t, w, apitest.PA, apitest.PB)
		restored := news(t, w.impl, head, "epoch", "another")
		wantTold(t, "another epoch", restored, both...)
		if !slices.Equal(restored.Restarted, []string{apitest.PA, apitest.PB}) || restored.Epoch != epoch {
			t.Errorf("another epoch: restarted %v, epoch %q; want both, and %q", restored.Restarted, restored.Epoch, epoch)
		}
		w.exec(`UPDATE session SET ended_at = NULL WHERE id = ?`, w.impl.SessionID)
		past := news(t, w.impl, fmt.Sprintf("PA:%d,PB:%d", headSeq(t, w, apitest.PA), headSeq(t, w, apitest.PB)+1), "epoch", epoch)
		wantTold(t, "PB's cursor one past its head", past, both[1])
		if !slices.Equal(past.Restarted, []string{apitest.PB}) {
			t.Errorf("PB's cursor past its head: restarted %v; want PB", past.Restarted)
		}
		// Another event under the place's number, or none: PB's history was cut
		// before it (BAT-285). A bare place is not checked.
		for _, seq := range []int64{1, headSeq(t, w, apitest.PB), headSeq(t, w, apitest.PB) + 1} {
			cut := news(t, w.impl, here(t, w, apitest.PA)+fmt.Sprintf(",PB:%d-0badc0de", seq), "epoch", epoch)
			wantTold(t, fmt.Sprintf("PB cut before %d", seq), cut, both[1])
			if !slices.Equal(cut.Restarted, []string{apitest.PB}) || cut.NextSince != head || cut.Epoch != epoch {
				t.Errorf("PB cut before %d: restarted %v, next_since %s, epoch %s; want PB, %s and the server's", seq, cut.Restarted, cut.NextSince, cut.Epoch, head)
			}
		}
		if out := news(t, w.impl, fmt.Sprintf("PA:%d,PB:%d", headSeq(t, w, apitest.PA), headSeq(t, w, apitest.PB)), "epoch", epoch); out.Restarted != nil || len(told(t, out)) != 0 || out.NextSince != head {
			t.Errorf("bare cursors at the heads: restarted %v, news %q, next_since %s", out.Restarted, told(t, out), out.NextSince)
		}
		if out := news(t, w.impl, head, "epoch", epoch); out.Restarted != nil || len(told(t, out)) != 0 {
			t.Errorf("cursors at the heads: restarted %v, news %q; want neither", out.Restarted, told(t, out))
		}

		conn := news(t, w.impl.Connection(), pa)
		wantTold(t, "a connection, PB left out", conn, both[0])
		if !slices.Equal(conn.FromHead, []string{apitest.PB}) || conn.Restarted != nil {
			t.Errorf("a connection: from_head %v, restarted %v; want PB alone", conn.FromHead, conn.Restarted)
		}

		for _, q := range []url.Values{{"since": {"PA"}}, {"since": {"PA:1,PA:2"}}, {"since": {"PA:-1"}}, {"section": {"news"}}, {"epoch": {epoch}},
			{"since": {pa}, "section": {"news"}, "cursor": {"x"}}} {
			w.impl.CallQuery("needs.get", nil, q, nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		}
	})
}

// TestNewsIsTheCallers (BAT-240): news is read by the agent's id. The
// ticket's holder and assignee, another agent of the role, a person and a
// later agent with the handle see none of it, and a revoked connection's
// session is refused.
func TestNewsIsTheCallers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		impl2 := w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		tk := w.ticket(apitest.PA, "Totals on the receipt")
		w.move(w.lead, tk, "ready", nil)
		impl2.Call("claim.take", apitest.P{"key": tk}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		d := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil, tk)
		q := w.ask(w.impl, tk, apitest.LeadHandle)
		start := here(t, w, apitest.PA)
		w.answer(w.lead, d)
		w.lead.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("answer"), "type": "answer", "body": "The one with tax.",
			"fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		wantTold(t, "the raiser", news(t, w.impl, start), "answered "+d, "question_answered "+tk)
		wantTold(t, "the ticket's holder, of the same role", news(t, impl2, start))
		wantTold(t, "a person", news(t, w.pat, start))
		wantTold(t, "who answered", news(t, w.lead, start))
		later := w.Agent("impl-9", "box-z", "implementer")
		w.exec(`UPDATE actor SET handle = 'impl-old' WHERE id = ?`, w.ActorID("impl-1"))
		w.exec(`UPDATE actor SET handle = 'impl-1' WHERE id = ?`, w.ActorID("impl-9"))
		wantTold(t, "a later agent with the handle", news(t, later, start))
		w.lead.Call("session.revoke", apitest.P{"id": w.impl.SessionID}, body{"reason": "Replaced"}).WantSuccess(t)
		w.impl.CallQuery("needs.get", nil, url.Values{"since": {start}}, nil).WantStatus(t, http.StatusUnauthorized)
	})
}

// TestClaimNews (BAT-240): the session's claim is in Check from the last
// third of its lease, until it is renewed or lapses, on a read with since;
// then a lapse, a takeover, a break, and a person's move or close of the
// ticket each show once as news, and a release of its own never does.
func TestClaimNews(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		take := func(title string) (string, api.ClaimOut) {
			key := w.ticket(apitest.PA, title)
			w.move(w.lead, key, "ready", nil)
			var c api.ClaimOut
			w.impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": 900}).WantSuccess(t).JSON(t, &c)
			return key, c
		}
		lapses, _ := take("Totals on the receipt")
		start := here(t, w, apitest.PA)
		about := func() []string {
			t.Helper()
			out := news(t, w.impl, start)
			var got []string
			lost := 0 // a claim that lapsed meanwhile, with since or without
			for _, r := range section(t, out, api.SectionCheck).Checks {
				if r.Source == api.CheckClaimLapsing {
					got = append(got, r.Ticket+" "+r.What)
				} else if r.Source == api.NewsClaimLost && r.Code == api.LostQuiet {
					lost++
				}
			}
			if out.Counts.Check != len(got)+lost || needs(t, w.impl, nil).Counts.Check != lost {
				t.Errorf("check counts %d with since and %d without; want %d and %d", out.Counts.Check, needs(t, w.impl, nil).Counts.Check, len(got)+lost, lost)
			}
			return got
		}
		for _, x := range []struct {
			after time.Duration
			renew bool
			want  string
		}{{10*time.Minute - time.Millisecond, false, ""}, {time.Millisecond, false, lapses + " your claim lapses in 5 min"},
			{4*time.Minute + 30*time.Second, false, lapses + " your claim lapses in 1 min"}, {0, true, ""}, {10 * time.Minute, false, lapses + " your claim lapses in 5 min"},
			{5 * time.Minute, false, ""}} {
			w.Advance(x.after)
			if x.renew {
				w.impl.Call("claim.renew", nil, body{"tickets": []string{lapses}}).WantSuccess(t)
			}
			if got := strings.Join(about(), ","); got != x.want {
				t.Errorf("%v on, renewed %v: %q, want %q", x.after, x.renew, got, x.want)
			}
		}
		w.RunJob(t, "claim.reap")
		out := news(t, w.impl, start)
		wantTold(t, "lapsed", out, "claim_lost "+lapses)
		wantTold(t, "lapsed, past the cursor", news(t, w.impl, out.NextSince))

		// The agent's own next claim finds the lapse before the reaper does:
		// a lapse is not its act, so it is told.
		again, _ := take("Totals on the label")
		start = here(t, w, apitest.PA)
		w.Advance(16 * time.Minute)
		w.impl.Call("claim.take", apitest.P{"key": again}, body{}).WantSuccess(t)
		wantTold(t, "a lapse its own command found", news(t, w.impl, start), "claim_lost "+again)

		taken, tc := take("Totals on the invoice")
		broken, bc := take("Totals on the order")
		moved, _ := take("Totals on the quote")
		closed, _ := take("Totals on the label again")
		released := w.ticket(apitest.PA, "Totals on the refund")
		w.move(w.lead, released, "ready", nil)
		w.impl.Call("claim.take", apitest.P{"key": released}, body{}).WantSuccess(t)
		start = here(t, w, apitest.PA)
		w.lead.Call("claim.takeover", apitest.P{"key": taken}, body{"idempotency_key": w.key("takeover"), "expected_claim_id": tc.Claim,
			"expected_claim_version": 1, "reason": "Needed today", "force": true}).WantSuccess(t)
		w.lead.Call("claim.break", apitest.P{"key": broken}, body{"idempotency_key": w.key("break"), "expected_claim_id": bc.Claim,
			"expected_claim_version": 1, "reason": "Wrong ticket"}).WantSuccess(t)
		w.move(w.lead, moved, "ready", nil)
		w.move(w.lead, closed, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed."}})
		w.impl.Call("claim.release", apitest.P{"key": released}, body{}).WantSuccess(t)
		out = news(t, w.impl, start)
		wantTold(t, "taken over, broken, moved and closed", out, "claim_lost "+taken, "claim_lost "+broken, "claim_lost "+moved, "claim_lost "+closed)
		var said []string
		for _, r := range section(t, out, api.SectionNews).Checks {
			said = append(said, r.Code+" "+r.Actor+" "+r.What)
		}
		if want := []string{"taken_over lead your claim was taken over: Needed today", "broken lead your claim was broken: Wrong ticket",
			"moved lead your claim ended: the ticket was moved to ready", "closed lead your claim ended: the ticket was closed"}; !slices.Equal(said, want) {
			t.Errorf("the losses say %q, want %q", said, want)
		}
		wantTold(t, "who took it over", news(t, w.lead, start))
		wantTold(t, "past the cursor", news(t, w.impl, out.NextSince))
	})
}

// TestNewsUnread (BAT-240): news not read in time is named in unread, and
// the place the caller sent comes back as it was, so the next read gives
// it; the waiting rows show without it. The world reads for 3 s at most, as
// the slowed news takes all its read gives it.
func TestNewsUnread(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng, apitest.WithConfig(func(c *config.Config) { c.ReadTimeout = 3 * time.Second }))
		d := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		start := here(t, w, apitest.PA, apitest.PB)
		w.answer(w.lead, d)
		w.raise(w.lead, apitest.PA, "impl-1", nil)
		t.Run("slowed", func(t *testing.T) {
			needspkg.SlowPart(t, eng, "news")
			// Not by news: it asks again while a section is unread. The
			// parts after the news have no time left, so they are unread
			// too; only the owed rows come before it, and a computer too
			// busy to read them answers 503.
			var out api.NeedsGetOut
			for try := 0; try < 20 && len(out.Unread) == 0; try++ {
				if res := w.impl.CallQuery("needs.get", nil, url.Values{"since": {start}, "epoch": {"another"}}, nil); res.Status != http.StatusServiceUnavailable {
					res.WantStatus(t, http.StatusOK).JSON(t, &out)
				}
			}
			if len(out.Unread) == 0 || out.Unread[0] != api.SectionNews || out.NextSince != start || out.Epoch != "another" || out.Counts.Decide != 1 {
				t.Errorf("unread %v, next_since %s, epoch %s, counts %+v; want news, both as sent, %s, and Decide 1", out.Unread, out.NextSince, out.Epoch, out.Counts, start)
			}
		})
		wantTold(t, "read again", news(t, w.impl, start), "answered "+d)
	})
}

// TestNewsCost (BAT-240): news costs a statement a workspace, and one for
// the epoch, however many rows it gives; the claims about to lapse cost
// one a read.
func TestNewsCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		d, me := w.decisionID(w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)), "actor:"+w.ActorID("impl-1")
		impl := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent, SessionID: w.impl.SessionID}
		cost := func(rows int, workspaces []int64, since string) int {
			t.Helper()
			impl.Workspaces = workspaces
			q := &countingQ{q: w.Store().R}
			got, err := needspkg.NewsReads(context.Background(), q, impl, since, api.NewsRows)
			if err != nil || len(got) != rows {
				t.Fatalf("%d rows, %v; want %d", len(got), err, rows)
			}
			return q.n
		}
		pa, pb := w.WS(apitest.PA), w.WS(apitest.PB)
		// The scope and the epoch, then one a workspace.
		if one, two := cost(0, []int64{pa}, here(t, w, apitest.PA)), cost(0, []int64{pa, pb}, here(t, w, apitest.PA, apitest.PB)); one != 3 || two != 4 {
			t.Errorf("no news: %d statements for one workspace, %d for two; want 3 and 4", one, two)
		}
		start := here(t, w, apitest.PA, apitest.PB)
		for range 12 {
			w.event(apitest.PA, "decision.answered", "decision", d, w.Clock.NowMs(), body{"kind": "option", "option": "A"}, me)
		}
		if n := cost(12, []int64{pa, pb}, start); n != 4 {
			t.Errorf("12 rows: %d statements for two workspaces, want 4", n)
		}
	})
}

// TestNewsPlan (BAT-240): on a workspace of many events, with the
// statistics each engine has as a server runs it, the news statement finds the events addressed to the caller by
// event_audience's key after its cursor and its claims' losses by
// event_type, and walks no workspace's events, on both engines.
func TestNewsPlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		d := w.decisionID(w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil))
		first := headSeq(t, w, apitest.PA)
		const many = 40_000
		gen := `WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n WHERE x < ` + fmt.Sprint(many) + `)`
		at := w.Clock.NowMs()
		w.exec(gen+` INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash)
			SELECT CAST(? AS BIGINT), CAST(? AS BIGINT) + x, CAST(? AS BIGINT), CAST(? AS TEXT), 'human', '{"handle":"lead"}', CASE WHEN x % 50 = 0 THEN 'decision.answered' WHEN x % 97 = 0 THEN 'claim.expired' ELSE 'ticket.updated' END,
			'decision', CASE WHEN x % 500 = 0 THEN CAST(? AS TEXT) ELSE 'x' END, 1, '{}', '', '', '' FROM n`, w.WS(apitest.PA), first, at, w.ActorID(apitest.LeadHandle), d)
		w.exec(gen+` INSERT INTO event_audience (workspace_id, seq, party) SELECT CAST(? AS BIGINT), CAST(? AS BIGINT) + x,
			CASE WHEN x % 10 = 0 THEN CAST(? AS TEXT) ELSE 'actor:other' || (x % 7) END FROM n`, w.WS(apitest.PA), first, "actor:"+w.ActorID("impl-1"))
		w.exec(`UPDATE workspace SET event_seq = ? WHERE id = ?`, first+many, w.WS(apitest.PA))
		if eng == store.Postgres {
			w.exec(`ANALYZE`) // as autovacuum does; a server's SQLite has no statistics
		}
		impl := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent, SessionID: w.impl.SessionID, Workspaces: []int64{w.WS(apitest.PA)}}
		for _, back := range []int64{500, many} {
			pr := &planReads{Queryer: w.Store().R}
			since := fmt.Sprintf("PA:%d", first+many-back)
			from := time.Now()
			rows, err := needspkg.NewsReads(context.Background(), pr, impl, since, api.NewsRows)
			if took := time.Since(from); err != nil || len(rows) == 0 {
				t.Fatalf("%d rows, %v", len(rows), err)
			} else {
				t.Logf("%s, %d events after the cursor: %d rows in %v", eng, back, len(rows), took)
			}
			i := slices.IndexFunc(pr.stmts, func(s string) bool { return strings.Contains(s, "event_audience") })
			plan := strings.Join(queryPlan(t, w.Store().R, eng, pr.stmts[i], pr.args[i]), "\n")
			t.Logf("%s, %d events after the cursor:\n%s", eng, back, plan)
			if back == many {
				continue
			}
			byKey := regexp.MustCompile(`a USING (COVERING )?INDEX sqlite_autoindex_event_audience_1 \(workspace_id=\? AND party=\? AND seq>\? AND seq<\?\)|event_audience_pkey on event_audience a`)
			byType := regexp.MustCompile(`e USING INDEX event_type \(workspace_id=\? AND type=\? AND seq>\? AND seq<\?\)|event_type on event e`)
			walks := regexp.MustCompile(`SCAN (e|a|event|event_audience)\b|Seq Scan on event`)
			if !byKey.MatchString(plan) || walks.MatchString(plan) || eng == store.SQLite && !byType.MatchString(plan) {
				t.Errorf("%s: the news statement does not read by event_audience's key and event_type:\n%s", eng, plan)
			}
		}
	})
}

// TestNewsOfAQuestionMarkedAnswered (BAT-240): the one asked marks a
// question answered with a note it wrote before. Its asker is told once, as
// of an answer: the event is addressed to it, with why, and the news names
// the note and gives its words. Guard marked_answered_audience.
func TestNewsOfAQuestionMarkedAnswered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		tk := w.ticket(apitest.PA, "Totals on the receipt")
		q := w.ask(w.impl, tk, apitest.LeadHandle)
		start := here(t, w, apitest.PA)
		var n api.EntryAppendOut
		w.lead.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("note"), "type": "note", "body": "The one with tax."}).
			WantStatus(t, http.StatusCreated).JSON(t, &n)
		w.lead.Call("entry.set_state", apitest.P{"key": tk, "id": q}, body{"state": "answered", "answer": n.Entry.ID, "expected_version": 1}).WantStatus(t, http.StatusOK)
		told := news(t, w.impl, start)
		wantTold(t, "its question, marked answered", told, "question_answered "+tk)
		for _, s := range told.Sections {
			if s.Section == api.SectionNews && len(s.Checks) == 1 && (s.Checks[0].Object != n.Entry.ID || s.Checks[0].What != "The one with tax." || s.Checks[0].Actor != apitest.LeadHandle) {
				t.Errorf("the news row is %+v", s.Checks[0])
			}
		}
		var page api.EventReadOut
		w.impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(n.EventSeq)}, "addressed_to": {"me"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Events) != 1 || page.Events[0].Type != "entry.state_set" || page.Events[0].Why != "an answer" {
			t.Errorf("impl-1's baton wait hears %+v", page.Events)
		}
		wantTold(t, "past it", news(t, w.impl, here(t, w, apitest.PA)))
		// Opened again by lead and marked again, on a ticket impl-1 is
		// assigned: one row, of the mark that holds.
		var v api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
		w.lead.Call("ticket.update", apitest.P{"key": tk}, body{"assignees": []string{"impl-1"}, "expected_version": v.Ticket.Version}).WantStatus(t, http.StatusOK)
		start = here(t, w, apitest.PA)
		w.Advance(time.Second)
		w.lead.Call("entry.set_state", apitest.P{"key": tk, "id": q}, body{"state": "open", "expected_version": 2}).WantStatus(t, http.StatusOK)
		wantTold(t, "open again", news(t, w.impl, start))
		w.Advance(time.Second)
		w.lead.Call("entry.set_state", apitest.P{"key": tk, "id": q}, body{"state": "answered", "answer": n.Entry.ID, "expected_version": 3}).WantStatus(t, http.StatusOK)
		wantTold(t, "marked again", news(t, w.impl, start), "question_answered "+tk)
	})
}
