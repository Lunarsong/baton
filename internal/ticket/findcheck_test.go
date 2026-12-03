package ticket_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// The find check's tests (find-step plan, section 4 and appendix B; sub-lane
// 1c). A strong candidate here shares a ticket's error signature and test
// (score 90); a possible one shares a test and a path (50). Every ticket
// has its own title and goal, so text alone matches nothing.

const (
	sigTotals  = "AssertionError: total <n> != <n> | applyGiftCard totals.go"
	sigExport  = "KeyError: <s> | exportRows export.go"
	testTotals = "TestCheckoutTotals"
	testExport = "TestExportRows"
)

// findBody is a create naming its own title and goal, and the signals given.
func findBody(title, goal, sig, test string, paths ...string) body {
	b := body{"title": title, "summary": body{"goal": goal}}
	s := body{}
	if sig != "" {
		s["error"] = body{"signature": sig}
	}
	if test != "" {
		s["tests"] = []any{test}
	}
	if len(paths) > 0 {
		s["paths"] = paths
	}
	if len(s) > 0 {
		b["signals"] = s
	}
	return b
}

// fileAs sends ticket.create as c under key.
func fileAs(c *apitest.Client, key string, b body) *apitest.Response {
	b["idempotency_key"] = key
	return c.Call("ticket.create", apitest.P{"ws": apitest.PA}, b)
}

// listed is a refusal's candidates' keys, its omitted count and whether its
// resend_with offers duplicate_of.
func listed(t *testing.T, p *problem.Problem) (keys []string, omitted int, dupOf bool) {
	t.Helper()
	b, err := p.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > core.RefusalBudget {
		t.Errorf("the refusal is %d bytes, over %d", len(b), core.RefusalBudget)
	}
	var doc struct {
		Candidates []struct {
			Key string `json:"key"`
		} `json:"candidates"`
		Omitted    struct{ Candidates int } `json:"omitted"`
		AsOfSeq    int64                    `json:"as_of_seq"`
		ResendWith []map[string]any         `json:"resend_with"`
	}
	if err := jsonUnmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, c := range doc.Candidates {
		keys = append(keys, c.Key)
	}
	for _, w := range doc.ResendWith {
		if _, ok := w["duplicate_of"]; ok {
			dupOf = true
		}
	}
	if doc.AsOfSeq <= 0 || len(doc.ResendWith) < 2 || !strings.Contains(p.Fix, "relates_to") || !strings.Contains(p.Fix, "not_duplicate_of") ||
		!strings.Contains(p.Fix, "duplicate_of") {
		t.Errorf("the refusal lacks as_of_seq, resend_with or a fix naming the three ways: %s", b)
	}
	return keys, doc.Omitted.Candidates, dupOf
}

// TestCreateNeedsReview: an agent's create with a strong candidate is
// refused, listing it; naming another key does not pass, nor does naming
// it not_duplicate_of without because; naming it with because files the
// ticket under the same idempotency key, records the distinct pair, and
// ticket.created's similar member is what similar.stats counts. Guards
// dup_require_review, dup_names_strong.
func TestCreateNeedsReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		first := w.create(impl, apitest.PA, findBody("Gift card total wrong after a discount code",
			"A gift card applied after a discount code leaves the order total wrong.", sigTotals, testTotals))
		other := w.create(impl, apitest.PA, findBody("Receipt footer prints the old store address",
			"Printed receipts name the store's current address.", "", ""))
		b := findBody("Checkout sum off once a voucher follows a promo", "Vouchers redeemed after promotions keep the sum right.", sigTotals, testTotals)
		p := fileAs(impl, "PA:find:review", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if keys, _, dupOf := listed(t, p); len(keys) != 1 || keys[0] != first || !dupOf {
			t.Fatalf("the refusal lists %v (duplicate_of offered: %v); want [%s] with duplicate_of", keys, dupOf, first)
		}
		b["relates_to"] = []any{other}
		fileAs(impl, "PA:find:review", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		delete(b, "relates_to")
		b["not_duplicate_of"] = body{"keys": []any{first}}
		p = fileAs(impl, "PA:find:review", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if !strings.Contains(p.Detail, "because") {
			t.Errorf("a strong key named without because: the detail %q does not say because is needed", p.Detail)
		}
		b["not_duplicate_of"] = body{"keys": []any{first}, "because": "Same test, but the voucher is redeemed before the promotion here."}
		var out api.TicketCreateOut
		fileAs(impl, "PA:find:review", b).WantStatus(t, http.StatusCreated).JSON(t, &out)

		var sim api.TicketSimilarOut
		impl.Call("ticket.similar", apitest.P{"ws": apitest.PA}, body{"for": out.Ticket.Key}).WantSuccess(t).JSON(t, &sim)
		if len(sim.Rows) == 0 || sim.Rows[0].Key != first || !strings.HasPrefix(sim.Rows[0].Judged, "distinct") {
			t.Errorf("ticket.similar for %s: %+v; want %s first, judged distinct", out.Ticket.Key, sim.Rows, first)
		}
		ev := w.lastEventOf(out.Ticket.Key, "ticket.created")
		got, _ := ev.Payload["similar"].(map[string]any)
		if got == nil || !strings.Contains(jsonString(t, got), `"as":"not_duplicate_of"`) || !strings.Contains(jsonString(t, got), first) {
			t.Errorf("ticket.created's similar is %v; want %s shown and named not_duplicate_of", ev.Payload["similar"], first)
		}
		if s := stats(t, w); s.Distinct != 1 {
			t.Errorf("similar.stats counts %d creates passed by not_duplicate_of; want 1", s.Distinct)
		}
	})
}

// TestRefusalPassable: twelve strong candidates, four of them closed. The
// refusal lists five open ones and omits seven, and one resend naming the
// five listed keys files the ticket. With only closed candidates,
// resend_with has no duplicate_of. Guard dup_refusal_passable.
func TestRefusalPassable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		var closed []string
		for i := range 12 {
			k := w.create(w.lead, apitest.PA, findBody(apitest.Title(1000+i), apitest.Title(2000+i), sigTotals, testTotals))
			if i%3 == 0 {
				w.move(w.lead, k, "wont-fix", body{"fields": body{"wont_fix_reason": "Superseded"}})
				closed = append(closed, k)
			}
		}
		b := findBody(apitest.Title(3000), apitest.Title(3001), sigTotals, testTotals)
		p := fileAs(impl, "PA:find:twelve", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		keys, omitted, dupOf := listed(t, p)
		if len(keys) != 5 || omitted != 7 || !dupOf {
			t.Fatalf("the refusal lists %v and omits %d (duplicate_of offered: %v); want 5 listed, 7 omitted, duplicate_of", keys, omitted, dupOf)
		}
		for _, k := range keys {
			for _, c := range closed {
				if k == c {
					t.Errorf("the refusal lists closed %s among 5 while open candidates are left out", k)
				}
			}
		}
		named := make([]any, len(keys))
		for i, k := range keys {
			named[i] = k
		}
		b["relates_to"] = named
		fileAs(impl, "PA:find:twelve", b).WantStatus(t, http.StatusCreated)

		var gone []any
		for i := range 2 {
			k := w.create(w.lead, apitest.PA, findBody(apitest.Title(4000+i), apitest.Title(5000+i), sigExport, testExport))
			w.move(w.lead, k, "wont-fix", body{"fields": body{"wont_fix_reason": "Superseded"}})
			gone = append(gone, k)
		}
		b = findBody(apitest.Title(6000), apitest.Title(6001), sigExport, testExport)
		p = fileAs(impl, "PA:find:closed", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if keys, _, dupOf := listed(t, p); len(keys) != 2 || dupOf || !strings.Contains(p.Fix, "never added to") {
			t.Fatalf("closed candidates: the refusal lists %v, offers duplicate_of %v, fix %q; want 2, no duplicate_of, saying why", keys, dupOf, p.Fix)
		}
		b["not_duplicate_of"] = body{"keys": gone, "because": "The export now fails on a missing column, not a missing key."}
		fileAs(impl, "PA:find:closed", b).WantStatus(t, http.StatusCreated)
	})
}

// TestRefusalRecorded: a refusal records one agent_check row after the
// rollback (object refusal, the idempotency key, the top candidate), and
// similar.stats counts it as refused and, until the resend under its key,
// abandoned. Guard dup_refusal_recorded.
func TestRefusalRecorded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		first := w.create(w.lead, apitest.PA, findBody(apitest.Title(1), apitest.Title(2), sigTotals, testTotals))
		b := findBody(apitest.Title(3), apitest.Title(4), sigTotals, testTotals)
		fileAs(impl, "PA:find:recorded", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		rows := checkRows(t, w)
		if len(rows) != 1 || rows[0] != "refusal PA:find:recorded "+w.ticketID(first) {
			t.Fatalf("agent_check rows %v; want one: refusal PA:find:recorded %s", rows, w.ticketID(first))
		}
		if s := stats(t, w); s.Refused != 1 || s.RefusedAbandoned != 1 {
			t.Errorf("similar.stats: refused %d, abandoned %d; want 1 and 1", s.Refused, s.RefusedAbandoned)
		}
		b["relates_to"] = []any{first}
		fileAs(impl, "PA:find:recorded", b).WantStatus(t, http.StatusCreated)
		if s := stats(t, w); s.Refused != 1 || s.RefusedAbandoned != 0 {
			t.Errorf("after the resend, similar.stats: refused %d, abandoned %d; want 1 and 0", s.Refused, s.RefusedAbandoned)
		}
	})
}

// TestDuplicateRace (ticket's): two agents file one failure a second
// apart; the first waits between Prepare and the lock while the second
// commits, and is refused under the lock. So is a create racing a
// ticket.update that adds the fingerprint. Guard dup_lock_rescore.
func TestDuplicateRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		entered, release := make(chan struct{}, 1), make(chan struct{})
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op != "ticket.create" || !armed.CompareAndSwap(true, false) {
				return
			}
			entered <- struct{}{}
			select {
			case <-release:
			case <-time.After(20 * time.Second):
			}
		}}
		aw := apitest.New(t, engine, apitest.WithHooks(hooks))
		w := &world{World: aw, t: t, lead: aw.Lead()}
		a := w.Agent("impl-1", "box-a", "implementer")
		bAgent := w.Agent("impl-2", "box-b", "implementer")
		race := func(hold body, key string, commit func()) *apitest.Response {
			armed.Store(true)
			done := make(chan *apitest.Response, 1)
			go func() { done <- fileAs(a, key, hold) }()
			<-entered
			commit()
			close(release)
			return <-done
		}
		var second string
		r := race(findBody(apitest.Title(10), apitest.Title(11), sigTotals, testTotals), "PA:find:race-a", func() {
			second = w.create(bAgent, apitest.PA, findBody(apitest.Title(12), apitest.Title(13), sigTotals, testTotals))
		})
		p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if keys, _, _ := listed(t, p); len(keys) != 1 || keys[0] != second {
			t.Fatalf("the held create's refusal lists %v; want [%s], filed while it waited", keys, second)
		}

		release = make(chan struct{})
		target := w.create(w.lead, apitest.PA, findBody(apitest.Title(20), apitest.Title(21), "", ""))
		r = race(findBody(apitest.Title(22), apitest.Title(23), sigExport, testExport), "PA:find:race-b", func() {
			w.update(w.lead, target, body{"signals": body{"error": body{"signature": sigExport}, "tests": []any{testExport}}}).WantStatus(t, http.StatusOK)
		})
		p = r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if keys, _, _ := listed(t, p); len(keys) != 1 || keys[0] != target {
			t.Fatalf("the held create's refusal lists %v; want [%s], given the fingerprint while it waited", keys, target)
		}

		// A ticket the ranking listed below strong gains the signature and
		// test while the create waits: its rescored row refuses (R454).
		const sigCSV, testCSV = "ValueError: bad row <n> | writeCSV csvout.go", "TestWriteCSV"
		release = make(chan struct{})
		lower := w.create(w.lead, apitest.PA, findBody("Export rows job fails on large CSV files", "Large exports finish.", "", ""))
		var sim api.TicketSimilarOut
		w.lead.Call("ticket.similar", apitest.P{"ws": apitest.PA}, body{"text": "Export rows job fails on CSV export\nExports finish.",
			"error": sigCSV, "tests": []any{testCSV}, "state": "all"}).WantSuccess(t).JSON(t, &sim)
		at := 0
		for _, row := range sim.Rows {
			if row.Key == lower {
				at = row.Score
			}
		}
		if at == 0 || at >= 70 {
			t.Fatalf("before the race, the ranking gives %s %d; want it listed below strong (rows %+v)", lower, at, sim.Rows)
		}
		r = race(findBody("Export rows job fails on CSV export", "Exports finish.", sigCSV, testCSV), "PA:find:race-c", func() {
			w.update(w.lead, lower, body{"signals": body{"error": body{"signature": sigCSV}, "tests": []any{testCSV}}}).WantStatus(t, http.StatusOK)
		})
		if r.Status == http.StatusCreated {
			t.Fatalf("the held create was filed (%s); want it refused, %s listed at %d given the fingerprint while it waited", r.Body, lower, at)
		}
		p = r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if keys, _, _ := listed(t, p); len(keys) != 1 || keys[0] != lower {
			t.Fatalf("the held create's refusal lists %v; want [%s], listed at %d and given the fingerprint while it waited", keys, lower, at)
		}
	})
}

// TestDupWarnings: a possible candidate warns under title, files the
// ticket and records an agent_check row; a strong one refuses; agent_checks:
// refuse changes neither. Guards dup_tiers, dup_warn_recorded, dup_own_rule.
func TestDupWarnings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["agent_checks"] = "refuse" })
		near := w.create(w.lead, apitest.PA, findBody(apitest.Title(1), apitest.Title(2), "", testTotals, "checkout/totals.go"))
		var out api.TicketCreateOut
		fileAs(impl, "PA:find:warn", findBody(apitest.Title(3), apitest.Title(4), "", testTotals, "checkout/totals.go")).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		var warned bool
		for _, v := range out.Warnings {
			warned = warned || (v.Code == problem.CodePossibleDuplicate && v.Field == "title" && strings.Contains(v.Detail, near) &&
				strings.Contains(v.Detail, "relates-to"))
		}
		if !warned {
			t.Fatalf("warnings %+v; want possible_duplicate under title naming %s and relates-to", out.Warnings, near)
		}
		if rows := checkRows(t, w); len(rows) != 1 || rows[0] != "ticket "+w.ticketID(out.Ticket.Key)+" "+w.ticketID(out.Ticket.Key) {
			t.Errorf("agent_check rows %v; want one for the warned ticket", rows)
		}
		w.create(w.lead, apitest.PA, findBody(apitest.Title(5), apitest.Title(6), sigTotals, testTotals))
		fileAs(impl, "PA:find:strong", findBody(apitest.Title(7), apitest.Title(8), sigTotals, testTotals)).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
	})
}

// TestDupStrongBoundary (R454): a candidate scoring exactly the
// workspace's similar.strong refuses, and with strong one above its score
// it warns, through the check itself.
func TestDupStrongBoundary(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		near := w.create(w.lead, apitest.PA, findBody(apitest.Title(1), apitest.Title(2), "", testTotals, "checkout/totals.go"))
		var sim api.TicketSimilarOut
		w.lead.Call("ticket.similar", apitest.P{"ws": apitest.PA}, body{"text": apitest.Title(3) + "\n" + apitest.Title(4),
			"tests": []any{testTotals}, "paths": []any{"checkout/totals.go"}, "state": "all"}).WantSuccess(t).JSON(t, &sim)
		if len(sim.Rows) != 1 || sim.Rows[0].Key != near || sim.Rows[0].Score < 2 || sim.Rows[0].Score > 99 {
			t.Fatalf("the ranking lists %+v; want %s alone, between 2 and 99", sim.Rows, near)
		}
		s := sim.Rows[0].Score
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["similar"] = map[string]any{"strong": s, "possible": s - 1} })
		fileAs(impl, "PA:find:at-strong", findBody(apitest.Title(3), apitest.Title(4), "", testTotals, "checkout/totals.go")).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["similar"] = map[string]any{"strong": s + 1, "possible": s - 1} })
		var out api.TicketCreateOut
		fileAs(impl, "PA:find:below-strong", findBody(apitest.Title(3), apitest.Title(4), "", testTotals, "checkout/totals.go")).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		want := fmt.Sprintf("%s (%d)", near, s)
		var warned bool
		for _, v := range out.Warnings {
			warned = warned || (v.Code == problem.CodePossibleDuplicate && strings.Contains(v.Detail, want))
		}
		if !warned {
			t.Errorf("with strong %d, warnings %+v; want possible_duplicate naming %s", s+1, out.Warnings, want)
		}
	})
}

// TestDupExemptions: people are never refused; the named parent and its
// children are warned about but never refuse (R454). Guards dup_humans,
// dup_exempt_parent.
func TestDupExemptions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		parent := w.create(w.lead, apitest.PA, findBody(apitest.Title(1), apitest.Title(2), sigTotals, testTotals))
		w.create(w.lead, apitest.PA, findBody(apitest.Title(3), apitest.Title(4), sigTotals, testTotals))
		dup := w.create(w.lead, apitest.PA, findBody(apitest.Title(5), apitest.Title(6), sigExport, testExport))
		child := func(key string, b body, warned ...string) string {
			t.Helper()
			b["parent"] = dup
			var out api.TicketCreateOut
			fileAs(impl, key, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			for _, k := range warned {
				var named bool
				for _, v := range out.Warnings {
					named = named || (v.Code == problem.CodePossibleDuplicate && strings.Contains(v.Detail, k+" ("))
				}
				if !named {
					t.Errorf("%s: warnings %+v; want possible_duplicate naming %s, exempted by the parent", key, out.Warnings, k)
				}
			}
			return out.Ticket.Key
		}
		first := child("PA:find:child-1", findBody(apitest.Title(7), apitest.Title(8), sigExport, testExport), dup)
		child("PA:find:child-2", findBody(apitest.Title(9), apitest.Title(10), sigExport, testExport), dup, first)
		_ = parent
	})
}

// TestSignalsLinted: a signature holding a local path is refused by the
// redaction lint, on a create and on an update, and each match in it names
// the way through, baton call --error-file. Guard signals_lint.
func TestSignalsLinted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		local := "AssertionError: total <n> != <n> | applyGiftCard /home/alice/shop/totals.go"
		matches := func(p *problem.Problem) {
			t.Helper()
			b, err := p.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			var out struct {
				Matches []struct {
					Field string `json:"field"`
					Fix   string `json:"fix"`
				} `json:"matches"`
			}
			if err := json.Unmarshal(b, &out); err != nil {
				t.Fatal(err)
			}
			if len(out.Matches) == 0 {
				t.Fatalf("the refusal lists no matches: %s", b)
			}
			for _, m := range out.Matches {
				if m.Field != ticket.SignatureField || m.Fix != ticket.SignatureFix {
					t.Errorf("match in %s with fix %q; want %s with %q", m.Field, m.Fix, ticket.SignatureField, ticket.SignatureFix)
				}
			}
		}
		matches(fileAs(impl, "PA:find:lint", findBody(apitest.Title(1), apitest.Title(2), local, testTotals)).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint))
		key := w.create(w.lead, apitest.PA, findBody(apitest.Title(3), apitest.Title(4), sigTotals, ""))
		matches(w.update(w.lead, key, body{"signals": body{"error": body{"signature": local}}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint))
	})
}

// TestFindKeysChecked: relates_to and not_duplicate_of name tickets of
// this workspace; any other key is 422 invalid_reference on its field,
// for an agent and for a person.
func TestFindKeysChecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.create(w.lead, apitest.PA, findBody(apitest.Title(1), apitest.Title(2), sigTotals, testTotals))
		for i, c := range []struct {
			field, want string
			value       any
		}{
			{"relates_to", "relates_to", []any{"PA-999"}},
			{"not_duplicate_of", "not_duplicate_of.keys", body{"keys": []any{"PA-998"}, "because": "Another failure."}},
		} {
			for j, who := range []*apitest.Client{impl, w.lead} {
				b := findBody(apitest.Title(10+4*i+2*j), apitest.Title(11+4*i+2*j), "", "")
				b[c.field] = c.value
				p := fileAs(who, fmt.Sprintf("PA:find:keys-%d-%d", i, j), b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
				if p.Field != c.want {
					t.Errorf("%s: the refusal names the field %q; want %q", c.field, p.Field, c.want)
				}
			}
		}
	})
}

// TestResendSameKey: a refusal stores nothing but its agent_check row, so
// the same key is checked again when resent, refused again unanswered, and
// files once the resend answers; a further resend replays the ticket.
func TestResendSameKey(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		first := w.create(w.lead, apitest.PA, findBody(apitest.Title(1), apitest.Title(2), sigTotals, testTotals))
		count := func() (n int) {
			t.Helper()
			if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM ticket`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		before := count()
		b := findBody(apitest.Title(3), apitest.Title(4), sigTotals, testTotals)
		fileAs(impl, "PA:find:again", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		fileAs(impl, "PA:find:again", b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		if n := count(); n != before {
			t.Fatalf("%d tickets after two refusals; want %d", n, before)
		}
		if rows := checkRows(t, w); len(rows) != 2 {
			t.Fatalf("agent_check rows %v; want one per refusal", rows)
		}
		b["relates_to"] = []any{first}
		var made, again api.TicketCreateOut
		fileAs(impl, "PA:find:again", b).WantStatus(t, http.StatusCreated).JSON(t, &made)
		fileAs(impl, "PA:find:again", b).WantStatus(t, http.StatusOK).JSON(t, &again)
		if made.Ticket.Key == "" || again.Ticket.Key != made.Ticket.Key || count() != before+1 {
			t.Fatalf("resends filed %q then %q, %d tickets; want one ticket, replayed", made.Ticket.Key, again.Ticket.Key, count()-before)
		}
	})
}

// stats sums similar.stats' weeks.
func stats(t *testing.T, w *world) api.SimilarWeek {
	t.Helper()
	var out api.SimilarStatsOut
	w.lead.Call("similar.stats", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &out)
	var s api.SimilarWeek
	for _, wk := range out.Weeks {
		s.Refused += wk.Refused
		s.RefusedAbandoned += wk.RefusedAbandoned
		s.Warned += wk.Warned
		s.Distinct += wk.Distinct
	}
	return s
}

// checkRows are the possible_duplicate agent_check rows, as "object
// object_id ticket_id".
func checkRows(t *testing.T, w *world) []string {
	t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT object, object_id, ticket_id FROM agent_check
		WHERE code = ? ORDER BY created_at, object`, problem.CodePossibleDuplicate)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var o, id, tk string
		if err := rows.Scan(&o, &id, &tk); err != nil {
			t.Fatal(err)
		}
		out = append(out, o+" "+id+" "+tk)
	}
	return out
}

// ticketID is the id of the ticket key names.
func (w *world) ticketID(key string) string {
	w.t.Helper()
	_, n := splitKey(w.t, key)
	var id string
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?",
		w.WS(apitest.PA), n).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// lastEventOf is key's newest event of type typ.
func (w *world) lastEventOf(key, typ string) event {
	w.t.Helper()
	es := w.events(key)
	for i := len(es) - 1; i >= 0; i-- {
		if es[i].Type == typ {
			return es[i]
		}
	}
	w.t.Fatalf("%s has no %s", key, typ)
	return event{}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func jsonString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
