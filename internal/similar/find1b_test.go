package similar_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

const (
	dayMs  = int64(24 * 60 * 60 * 1000)
	weekMs = 7 * dayMs
	hourMs = int64(60 * 60 * 1000)
)

// statsLog writes events and agent_check rows straight into a world's store:
// what 1c's, 2a's and 2b's commands will write, for similar.stats to count.
type statsLog struct {
	t  *testing.T
	st *store.Store
	ws int64
}

func (l statsLog) event(at int64, actor, kind, typ, object string, tickets []string, payload any, key string) {
	l.t.Helper()
	ctx := context.Background()
	var seq int64
	if err := l.st.R.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", l.ws).Scan(&seq); err != nil {
		l.t.Fatal(err)
	}
	ids, _ := json.Marshal(tickets)
	p, _ := json.Marshal(payload)
	if _, err := l.st.W.ExecContext(ctx, `INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id,
		version_after, ticket_ids, payload, payload_hash, prev_hash, hash, idempotency_key) VALUES (?, ?, ?, ?, ?, ?, ?, 'ticket', ?, 1, ?, ?, 'x', 'x', 'x', ?)`,
		l.ws, seq+1, at, actor, kind, actor, typ, object, string(ids), string(p), key); err != nil {
		l.t.Fatal(err)
	}
}

func (l statsLog) check(at int64, actor, code, object, objectID string) {
	l.t.Helper()
	if _, err := l.st.W.ExecContext(context.Background(), `INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
		VALUES (?, ?, ?, ?, ?, '', ?)`, l.ws, actor, code, object, objectID, at); err != nil {
		l.t.Fatal(err)
	}
}

// ticketID is a ticket's id by its key.
func (x *world) ticketID(key string) string {
	x.t.Helper()
	ws, n, _ := strings.Cut(key, "-")
	var id string
	if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?",
		x.w.WS(ws), n).Scan(&id); err != nil {
		x.t.Fatal(err)
	}
	return id
}

type similarObj = map[string]any

// TestSimilarStats (appendix B): similar.stats reproduces every count from
// a log of events and the refusals' agent_check rows, by week and creator
// kind; a week outside the window and another check's rows count
// nothing. Guard stats_reproduced.
func TestSimilarStats(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.Agent("impl-1", "box-a", "implementer")
		impl, lead := x.w.ActorID("impl-1"), x.w.ActorID(apitest.LeadHandle)
		var k [5]string
		for i := 1; i <= 4; i++ {
			k[i] = x.file(apitest.PA, filing{Title: fmt.Sprintf("Stats ticket number %d of four", i), Type: "bug", Goal: "Counted."})
		}
		id := func(i int) string { return x.ticketID(k[i]) }
		l := statsLog{t, x.w.Store(), x.w.WS(apitest.PA)}
		now := x.w.Clock.NowMs()
		w0 := similar.WeekOf(now)
		at := func(weeksAgo, days int64) int64 { return w0 - weeksAgo*weekMs + days*dayMs + hourMs }
		a, p := core.KindAgent, core.KindHuman
		named := func(key string) similarObj {
			return similarObj{"similar": similarObj{"shown": []similarObj{{"key": key, "score": 82}},
				"named": []similarObj{{"key": key, "as": "not_duplicate_of"}}, "because": "Another path."}}
		}
		// Week 6: five filings by the agent. Two pass by not_duplicate_of:
		// one never joined (a false block), one linked within 30 days.
		// Two merged (one whose canonical was shown), 26 and 10 hours
		// after filing (median 18); one merged and unmerged.
		l.event(at(6, 0), impl, a, "ticket.created", "t_s1", nil, named(k[1]), "")
		l.event(at(6, 0), impl, a, "ticket.created", "t_s2", nil, named(k[2]), "")
		l.event(at(6, 2), impl, a, "link.added", "t_s2", []string{"t_s2", id(2)}, similarObj{}, "")
		l.event(at(6, 0), impl, a, "ticket.created", "t_s3", nil, similarObj{"similar": similarObj{"shown": []similarObj{{"key": k[3], "score": 75}}}}, "")
		l.event(at(6, 0)+26*hourMs, impl, a, "ticket.merged", "t_s3", []string{"t_s3", id(3)}, similarObj{"key": "PA-90", "of": k[3]}, "")
		l.event(at(6, 1), impl, a, "ticket.created", "t_s4", nil, similarObj{}, "")
		l.event(at(6, 1)+10*hourMs, impl, a, "ticket.merged", "t_s4", []string{"t_s4", id(4)}, similarObj{"key": "PA-91", "of": k[4]}, "")
		l.event(at(6, 1), impl, a, "ticket.created", "t_s5", nil, similarObj{}, "")
		l.event(at(6, 1)+5*hourMs, impl, a, "ticket.merged", "t_s5", []string{"t_s5", id(4)}, similarObj{"key": "PA-92", "of": k[4]}, "")
		l.event(at(6, 1)+6*hourMs, impl, a, "ticket.unmerged", "t_s5", []string{"t_s5", id(4)}, similarObj{"key": "PA-92", "of": k[4]}, "")
		l.event(at(6, 2), impl, a, "ticket.report_added", id(1), []string{id(1)}, similarObj{"to": k[1]}, "")
		// Week 3: a person's distinct filing, its 30 days not yet passed;
		// the agent's hand-off lists PA-2 and PA-3: PA-2 dismissed within
		// 7 days, PA-3 linked after them, and PA-4, never listed, linked.
		l.event(at(3, 0), lead, p, "ticket.created", "t_s6", nil, named(k[1]), "")
		l.event(at(3, 0), impl, a, "entry.appended", "e_1", []string{id(1)}, similarObj{"related_shown": []string{k[2], k[3]}}, "")
		l.event(at(3, 3), impl, a, "similar.dismissed", id(1), []string{id(1), id(2)}, similarObj{"ticket": k[1], "other": k[2]}, "")
		l.event(at(3, 1), impl, a, "link.added", id(1), []string{id(1), id(4)}, similarObj{}, "")
		l.event(at(3, 10), impl, a, "link.added", id(1), []string{id(1), id(3)}, similarObj{}, "")
		// Week 2: three refusals, one resent under its key by the agent,
		// one never, one "resent" by someone else; a warning; another
		// check's warning, which similar.stats never counts.
		l.check(at(2, 0), impl, "possible_duplicate", "refusal", "key-1")
		l.event(at(2, 0)+60_000, impl, a, "ticket.created", "t_s7", nil, similarObj{}, "key-1")
		l.check(at(2, 0), impl, "possible_duplicate", "refusal", "key-2")
		l.check(at(2, 0), impl, "possible_duplicate", "refusal", "key-3")
		l.event(at(2, 0)+60_000, lead, p, "ticket.created", "t_s8", nil, similarObj{}, "key-3")
		l.check(at(2, 1), impl, "possible_duplicate", "ticket", "t_s7")
		l.check(at(2, 1), impl, "title_vague", "ticket", "t_s7")
		// Outside the 26 weeks: counted nowhere.
		l.event(at(30, 0), impl, a, "ticket.created", "t_s9", nil, similarObj{}, "")
		l.check(at(27, 0), impl, "possible_duplicate", "refusal", "key-9")

		want := []api.SimilarWeek{
			{Week: w0 - 6*weekMs, Creator: "agent", Created: 5, ReportsAdded: 1, Merged: 2, MergedShown: 1, Distinct: 2, FalseBlocks: 1, MergeHoursMedian: 18},
			{Week: w0 - 3*weekMs, Creator: "agent", RelatedShown: 2, RelatedAnswered: 1, RelatedMissed: 1},
			{Week: w0 - 3*weekMs, Creator: "person", Created: 1, Distinct: 1},
			{Week: w0 - 2*weekMs, Creator: "agent", Created: 1, Refused: 3, RefusedAbandoned: 2, Warned: 1},
			{Week: w0 - 2*weekMs, Creator: "person", Created: 1},
			{Week: w0, Creator: "person", Created: 4},
		}
		stats := func(q string) api.SimilarStatsOut {
			var out api.SimilarStatsOut
			params := apitest.P{"ws": apitest.PA}
			if q != "" {
				params["since"] = q
			}
			x.lead.Call("similar.stats", params, nil).WantSuccess(t).JSON(t, &out)
			return out
		}
		out := stats("")
		if got, w := fmt.Sprintf("%+v", out.Weeks), fmt.Sprintf("%+v", want); got != w {
			t.Errorf("similar.stats counts\n%s\nwant\n%s", got, w)
		}
		if out.Since != w0-25*weekMs {
			t.Errorf("since is %d; want the 26th week back, %d", out.Since, w0-25*weekMs)
		}
		from := w0 - 3*weekMs
		out = stats(fmt.Sprint(from))
		if got, w := fmt.Sprintf("%+v", out.Weeks), fmt.Sprintf("%+v", want[1:]); out.Since != from || got != w {
			t.Errorf("since %d: %d and\n%s\nwant\n%s", from, out.Since, got, w)
		}
	})
}

// TestSimilarFit: a row at the write limits (29-character keys, 40-byte
// names, three 205-byte whys) fits core.RowBudget with a title it can
// still be read by; a row with short whys keeps all three; and 26 weeks of
// both creator kinds fit similar.stats's 8 KB by leaving out the oldest
// weeks, since moving to the first kept. Guard similar_fit.
func TestSimilarFit(t *testing.T) {
	long := strings.Repeat("é", 250)
	name := strings.Repeat("s", 40)
	why := "path " + strings.Repeat("p", 200)
	r := api.SimilarRow{Key: "PROJECTAB-" + strings.Repeat("9", 18), Title: long, State: name, Type: name, Kind: "design", Score: 100,
		Why: []string{why, why, why}, ClosedAs: "closed", Judged: "dismissed, " + name}
	fixed := r
	fixed.Title, fixed.Why = "", nil
	similar.FitRow(&r)
	n := len(mustJSON(t, r))
	t.Logf("a row at the limits: fixed members %d bytes, %d left of %d; fitted to %d bytes, title %d bytes, %d whys",
		len(mustJSON(t, fixed)), core.RowBudget-len(mustJSON(t, fixed)), core.RowBudget, n, len(r.Title), len(r.Why))
	if n > core.RowBudget || !strings.HasSuffix(r.Title, "…") || len(r.Title) < 2 {
		t.Errorf("a row at the limits is %d bytes with title %q; want at most %d with a cut title", n, r.Title, core.RowBudget)
	}
	short := api.SimilarRow{Key: "PA-42", Title: long, State: "ready", Type: "bug", Kind: "ticket", Score: 91,
		Why: []string{"same error fingerprint", "path checkout/totals.go", "words gift, card"}}
	similar.FitRow(&short)
	if n := len(mustJSON(t, short)); n > core.RowBudget || len(short.Why) != 3 || len(short.Title) < 40 {
		t.Errorf("a row with short whys: %d bytes, %d whys, title %d bytes; want three whys and a title of 40 bytes or more", n, len(short.Why), len(short.Title))
	}

	const w0 = int64(1_790_000_000_000)
	out := api.SimilarStatsOut{Since: w0 - 25*weekMs}
	for i := int64(25); i >= 0; i-- {
		for _, c := range []string{"agent", "person"} {
			out.Weeks = append(out.Weeks, api.SimilarWeek{Week: w0 - i*weekMs, Creator: c, Created: 9999, ReportsAdded: 9999, Merged: 9999,
				MergedShown: 9999, Refused: 9999, RefusedAbandoned: 9999, Warned: 9999, Distinct: 9999, FalseBlocks: 9999, RelatedShown: 9999,
				RelatedAnswered: 9999, RelatedMissed: 9999, MergeHoursMedian: 9999})
		}
	}
	whole := len(mustJSON(t, out))
	similar.FitStats(&out)
	n = len(mustJSON(t, out))
	t.Logf("similar.stats: 52 rows are %d bytes; fitted, %d rows (%d weeks) in %d bytes", whole, len(out.Weeks), len(out.Weeks)/2, n)
	small := api.SimilarStatsOut{Since: w0 - weekMs, Weeks: slices.Clone(out.Weeks[len(out.Weeks)-4:])}
	if similar.FitStats(&small); !out.WindowCut || small.WindowCut || small.Since != w0-weekMs {
		t.Errorf("window_cut is %v fitted, %v (since %d) for 4 rows; want true, then false with since kept", out.WindowCut, small.WindowCut, small.Since)
	}
	if n > 8<<10 || len(out.Weeks) == 0 || out.Since != out.Weeks[0].Week || out.Weeks[len(out.Weeks)-1].Week != w0 {
		t.Errorf("similar.stats fitted to %d bytes, %d rows, since %d; want 8 KB at most, the newest week kept and since its first week", n, len(out.Weeks), out.Since)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestNotDuplicateCheck: a ticket an agent filed as distinct from an open
// one sharing its fingerprint is an FYI for that one's assignees, quoting
// because; not when a person filed it, nor when no fingerprint is shared.
func TestNotDuplicateCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.Agent("impl-1", "box-a", "implementer")
		impl, lead := x.w.ActorID("impl-1"), x.w.ActorID(apitest.LeadHandle)
		f := filing{Title: "Gift card total wrong at checkout", Type: "bug", Goal: "The total is right.", ErrorText: totalsPanic,
			Assignees: []string{apitest.LeadHandle}}
		named := x.file(apitest.PA, f)
		f.Title, f.Assignees = "Gift card total wrong on the receipt", nil
		filed := x.file(apitest.PA, f)
		f.Title = "Gift card total wrong in the email"
		byPerson := x.file(apitest.PA, f)
		g := filing{Title: "Shipping quote missing for islands", Type: "bug", Goal: "Islands get a quote.", Assignees: []string{apitest.LeadHandle}}
		plain := x.file(apitest.PA, g)
		g.Title, g.Assignees = "Shipping quote missing for ferries", nil
		other := x.file(apitest.PA, g)
		x.index()
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		pair := func(a, b, actor, because string) {
			var seq int64
			if err := st.R.QueryRowContext(ctx, "SELECT seq FROM event WHERE workspace_id = ? AND type = 'ticket.created' AND object_id = ?",
				ws, x.ticketID(a)).Scan(&seq); err != nil {
				t.Fatal(err)
			}
			if _, err := st.W.ExecContext(ctx, `INSERT INTO similar_pair (id, workspace_id, ticket_a_id, ticket_b_id, judged, because, actor_id, seq)
				VALUES (?, ?, ?, ?, 'distinct', ?, ?, ?)`, "sp_"+a+b+actor, ws, x.ticketID(a), x.ticketID(b), because, actor, seq); err != nil {
				t.Fatal(err)
			}
		}
		pair(filed, named, impl, "The receipt rounds, not the total.")
		pair(other, plain, impl, "Ferries are not islands.")
		pair(byPerson, named, lead, "A person's filing.")
		rows, err := similar.Check(ctx, st.R, lead, []int64{ws}, api.CheckCursor{})
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprintf("%+v", rows)
		if len(rows) != 1 || rows[0].Source != "not_duplicate" || rows[0].Ticket != named || rows[0].Object != filed ||
			rows[0].Actor != "impl-1" || rows[0].What != "The receipt rounds, not the total." || !strings.HasPrefix(rows[0].ID, fmt.Sprintf("e%d.", ws)) {
			t.Errorf("the FYI lists %s; want one not_duplicate row for %s from %s by impl-1, quoting because", got, named, filed)
		}
		if rows, err := similar.Check(ctx, st.R, lead, []int64{ws}, api.CheckCursor{At: x.w.Clock.NowMs() + 1}); err != nil || len(rows) != 0 {
			t.Errorf("after since, the FYI lists %+v (%v); want none", rows, err)
		}
		// The row is read when the FYI is (R432): once the named ticket
		// closes, it leaves.
		var tg api.TicketGetOut
		x.lead.Call("ticket.get", apitest.P{"key": named}, nil).WantSuccess(t).JSON(t, &tg)
		x.lead.Call("ticket.transition", apitest.P{"key": named}, map[string]any{"expected_version": tg.Ticket.Version, "to": "wont-fix",
			"fields": map[string]any{"wont_fix_reason": "The receipt is out of scope."}}).WantSuccess(t)
		if rows, err := similar.Check(ctx, st.R, lead, []int64{ws}, api.CheckCursor{}); err != nil || len(rows) != 0 {
			t.Errorf("with %s closed, the FYI lists %+v (%v); want none", named, rows, err)
		}
	})
}

// TestServerFingerprint (R433): the server computes an error's fingerprint
// from its signature whenever one is sent, never trusting the client's.
func TestServerFingerprint(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close."})
		sig, fp := similar.Fingerprint(totalsPanic)
		const told = "0123456789abcdef"
		b := mustJSON(t, map[string]any{"error": map[string]any{"signature": sig, "fingerprint": told}})
		if _, err := x.w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET signals = ? WHERE workspace_id = ? AND id = ?",
			string(b), x.w.WS(apitest.PA), x.ticketID(k)); err != nil {
			t.Fatal(err)
		}
		x.index()
		if out := x.similar(apitest.PA, map[string]any{"error": fp}); keys(out.Rows) != k {
			t.Errorf("by the signature's fingerprint %s, ticket.similar lists %q; want %s", fp, keys(out.Rows), k)
		}
		if out := x.similar(apitest.PA, map[string]any{"error": told}); len(out.Rows) != 0 {
			t.Errorf("by the client's fingerprint, ticket.similar lists %q; want none", keys(out.Rows))
		}
	})
}

// TestMergeRowsKept (R435): when Index or Rebuild rewrites a ticket's own
// signal rows, the rows a merge copied in (source "merge") stay; only the
// unmerge removes them.
func TestMergeRowsKept(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close.", Paths: []string{"ledger/close.go"}})
		x.index()
		ctx, st, ws, id := context.Background(), x.w.Store(), x.w.WS(apitest.PA), x.ticketID(k)
		if _, err := st.W.ExecContext(ctx, `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
			VALUES (?, ?, 'path', 'ledger/post.go', 'merge', 'merged-ticket')`, ws, id); err != nil {
			t.Fatal(err)
		}
		merged := func(after string) {
			t.Helper()
			var n int
			if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source = 'merge'",
				ws, id).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Errorf("after %s, %s has %d merge rows; want 1", after, k, n)
			}
		}
		if err := similar.Index(&core.Cmd{Ctx: ctx, Q: st.W, WS: ws}, id); err != nil {
			t.Fatal(err)
		}
		merged("Index")
		x.index()
		merged("Rebuild")
		if out := x.similar(apitest.PA, map[string]any{"paths": []string{"ledger/post.go"}}); keys(out.Rows) != k {
			t.Errorf("by the merged path, ticket.similar lists %q; want %s", keys(out.Rows), k)
		}
	})
}

// TestRescoreTieOrder (R433): Rescore keeps Rank's order at a score. Two
// rows at 100, the later ticket first by its raw score, stay so once a
// profile written since asOf makes Rescore sort.
func TestRescoreTieOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/giftcard.go"}
		a := x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close.", ErrorText: totalsPanic, Paths: paths})
		b := x.file(apitest.PA, filing{Title: "Gift card total wrong at checkout", Type: "bug", Goal: "The total is right.", ErrorText: totalsPanic, Paths: paths})
		x.index()
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		in := api.SimilarQuery{Text: "Gift card total wrong at checkout", Error: totalsPanic, Paths: paths}
		rows, asOf, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		if keys(rows) != b+" "+a || rows[0].Score != 100 || rows[1].Score != 100 {
			t.Fatalf("Rank lists %+v; want %s then %s, both at 100", rows, b, a)
		}
		x.file(apitest.PA, filing{Title: "Shipping quote missing for islands", Type: "bug", Goal: "Islands get a quote."})
		x.index()
		got, err := similar.Rescore(&core.Cmd{Ctx: ctx, Q: st.R, WS: ws}, in, rows, asOf)
		if err != nil {
			t.Fatal(err)
		}
		if keys(got) != b+" "+a {
			t.Errorf("Rescore lists %q; want Rank's %s %s", keys(got), b, a)
		}
	})
}

// TestDecisionBoost: on ticket.similar for a ticket, a decision about both
// adds 0.1 and a why; the check's ranking (Finder.Rank) adds nothing.
func TestDecisionBoost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		f := filing{Title: "Loyalty points vanish after a partial refund", Type: "bug", Goal: "The points stay."}
		a := x.file(apitest.PA, f)
		b := x.file(apitest.PA, f)
		c := x.file(apitest.PA, f)
		x.index()
		var dec api.DecisionRaiseOut
		x.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "raise-boost", "kind": "technical",
			"addressees": []string{"any_human"}, "question": "Refund the points or keep them?",
			"options": []any{map[string]any{"key": "A", "label": "Refund", "explanation": "Give them back.", "trade_off": "Costly"},
				map[string]any{"key": "B", "label": "Keep", "explanation": "Keep them.", "trade_off": "Unhappy"}},
			"recommendation": map[string]any{"option": "A", "reason": "The customer paid for them."},
			"fields":         map[string]any{"about": []string{a, b}}}).WantStatus(t, 201).JSON(t, &dec)
		pull := x.similar(apitest.PA, map[string]any{"for": a})
		score := map[string]api.SimilarRow{}
		for _, r := range pull.Rows {
			score[r.Key] = r
		}
		why := "decision " + dec.Decision.Key + " about both"
		if score[b].Score != min(100, score[c].Score+10) || !strings.Contains(strings.Join(score[b].Why, "|"), why) {
			t.Errorf("ticket.similar for %s: %s %d %v, %s %d; want %s 10 more, with %q", a, b, score[b].Score, score[b].Why, c, score[c].Score, b, why)
		}
		rows, _, err := similar.Finder{}.Rank(context.Background(), x.w.Store().R, x.w.WS(apitest.PA), api.SimilarQuery{For: a})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Key == b && (r.Score != score[c].Score || strings.Contains(strings.Join(r.Why, "|"), "decision")) {
				t.Errorf("the check's ranking boosts %s: %d %v", b, r.Score, r.Why)
			}
		}
	})
}

// TestTwoWorlds: two databases in one process, each with its workspace 1,
// hold their own postings (keyed by the first event's hash), and neither
// ranks the other's tickets.
func TestTwoWorlds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x, y := twoWorlds(t, engine)
		kx := x.file(apitest.PA, filing{Title: "Invoice PDF misses the logo", Type: "bug", Goal: "The logo prints."})
		y.file(apitest.PA, filing{Title: "Webhook retries flood the queue", Type: "bug", Goal: "Retries back off."})
		ky := y.file(apitest.PA, filing{Title: "Invoice PDF misses the footer", Type: "bug", Goal: "The footer prints."})
		x.index()
		y.index()
		q := map[string]any{"text": "invoice pdf misses"}
		gx := x.similar(apitest.PA, q)
		hx := similar.HeldRef(x.w.Store(), x.w.WS(apitest.PA))
		gy := y.similar(apitest.PA, q)
		if hx == nil || !similar.HeldIs(x.w.Store(), x.w.WS(apitest.PA), hx) {
			t.Errorf("the other world's ranking dropped this world's held postings: their key is not this database's")
		}
		if keys(gx.Rows) != kx || keys(gy.Rows) != ky {
			t.Errorf("one world lists %q, the other %q; want %s and %s", keys(gx.Rows), keys(gy.Rows), kx, ky)
		}
		if !similar.Held(x.w.Store(), x.w.WS(apitest.PA)) || !similar.Held(y.w.Store(), y.w.WS(apitest.PA)) {
			t.Errorf("each world's postings are not held apart")
		}
		if gx.Rows[0].Title == gy.Rows[0].Title {
			t.Errorf("both worlds list %q", gx.Rows[0].Title)
		}
	})
}

// TestDismissDirection (R429, R432): lead dismisses PA-2 from PA-1; the
// pair is kept as a PA-1, b PA-2, and ticket.similar for PA-2 still shows
// PA-1 dismissed by lead, since a ranking reads the pair either way round.
func TestDismissDirection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		f := filing{Title: "Loyalty points vanish after a partial refund", Type: "bug", Goal: "The points stay."}
		p1, p2 := x.file(apitest.PA, f), x.file(apitest.PA, f)
		x.index()
		x.lead.Call("similar.dismiss", apitest.P{"key": p1}, map[string]any{"other": p2, "reason": "Different refunds."}).WantSuccess(t)
		var a, b string
		err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT ticket_a_id, ticket_b_id FROM similar_pair WHERE workspace_id = ? AND judged = 'dismissed'",
			x.w.WS(apitest.PA)).Scan(&a, &b)
		if err != nil || a != x.ticketID(p1) || b != x.ticketID(p2) {
			t.Errorf("the dismissed pair is a %s, b %s (%v); want a %s (%s), b %s (%s)", a, b, err, x.ticketID(p1), p1, x.ticketID(p2), p2)
		}
		out := x.similar(apitest.PA, map[string]any{"for": p2})
		if len(out.Rows) == 0 || out.Rows[0].Key != p1 || out.Rows[0].Judged != "dismissed, "+apitest.LeadHandle {
			t.Errorf("ticket.similar for %s lists %+v; want %s first, dismissed by %s", p2, out.Rows, p1, apitest.LeadHandle)
		}
	})
}

// TestDismissedStays (R441): lead dismisses PA-2 from PA-1, then impl-1
// judges the pair distinct; ticket.similar still reads it dismissed by
// lead, either way round, since a dismissal is a person's choice to hide
// the pair and the web leaves a dismissed pair out of its rows.
func TestDismissedStays(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.Agent("impl-1", "box-a", "implementer")
		f := filing{Title: "Loyalty points vanish after a partial refund", Type: "bug", Goal: "The points stay."}
		p1, p2 := x.file(apitest.PA, f), x.file(apitest.PA, f)
		x.index()
		x.lead.Call("similar.dismiss", apitest.P{"key": p1}, map[string]any{"other": p2}).WantSuccess(t)
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		var seq int64
		if err := st.R.QueryRowContext(ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ?", ws).Scan(&seq); err != nil {
			t.Fatal(err)
		}
		if _, err := st.W.ExecContext(ctx, `INSERT INTO similar_pair (id, workspace_id, ticket_a_id, ticket_b_id, judged, because, actor_id, seq)
			VALUES (?, ?, ?, ?, 'distinct', ?, ?, ?)`, "sp_later", ws, x.ticketID(p2), x.ticketID(p1), "Another refund path.", x.w.ActorID("impl-1"), seq+1); err != nil {
			t.Fatal(err)
		}
		for _, k := range [][2]string{{p1, p2}, {p2, p1}} {
			out := x.similar(apitest.PA, map[string]any{"for": k[0]})
			if len(out.Rows) == 0 || out.Rows[0].Key != k[1] || out.Rows[0].Judged != "dismissed, "+apitest.LeadHandle {
				t.Errorf("ticket.similar for %s lists %+v; want %s, dismissed by %s", k[0], out.Rows, k[1], apitest.LeadHandle)
			}
		}
	})
}
