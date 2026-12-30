package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/secevent"
	"baton/internal/store"
	"baton/internal/testenv"
)

// What waits on a person (slice 2c plan, sections 0, 2 and 7): needs.get's
// sections and its one count, owed.list both ways, Check and FYI with their
// markers, and read_marker.set. The waits and items other packages build
// join these through their own sources; here decisions, questions,
// approval waits, enrolment requests and proposals stand for them.

type body = map[string]any

// world is an API world for needs.get: lead (an operator, admin and owner of
// PA and PB), impl-1 (an implementer with decide) and coord-1 (a
// coordinator with propose), and pat (a member of PA and PB).
type world struct {
	*apitest.World
	t                 *testing.T
	lead, impl, coord *apitest.Client
	pat               *apitest.Client
	keys              int
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	t.Helper()
	w := apitest.New(t, engine, opts...)
	return &world{World: w, t: t, lead: w.Lead(),
		impl:  w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"), apitest.OnWorkspaces(apitest.PA, apitest.PB)),
		coord: w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose")),
		pat:   w.Human("pat", apitest.Member, apitest.PA, apitest.PB)}
}

func (w *world) key(tag string) string {
	w.keys++
	return fmt.Sprintf("%s:%d", tag, w.keys)
}

// ticket creates a ticket in ws as lead, with a goal, and returns its key.
func (w *world) ticket(ws, title string) string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key(ws + ":ticket"), "title": title,
		"summary": body{"goal": "The total is right."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// move moves a ticket as c.
func (w *world) move(c *apitest.Client, key, to string, extra body) {
	w.t.Helper()
	var g api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &g)
	b := body{"expected_version": g.Ticket.Version, "to": to}
	for k, v := range extra {
		b[k] = v
	}
	c.Call("ticket.transition", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusOK)
}

// awaitingApproval takes a new ticket in ws to awaiting-approval as lead,
// and makes sure it holds its one open approval wait, as a move into the
// state or the upgrade gives it.
func (w *world) awaitingApproval(ws, title string) string {
	w.t.Helper()
	key := w.ticket(ws, title)
	w.move(w.lead, key, "ready", nil)
	w.move(w.lead, key, "in-progress", nil)
	w.move(w.lead, key, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
		"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
	w.lead.ReviewFirst(w.t, w.pat, key, "awaiting-approval")
	w.move(w.lead, key, "awaiting-approval", nil)
	ctx := context.Background()
	q := w.Store().R
	_, n := splitKey(key)
	var id string
	var entered int64
	if err := q.QueryRowContext(ctx, "SELECT id, state_entered_at FROM ticket WHERE workspace_id = ? AND number = ?", w.WS(ws), n).
		Scan(&id, &entered); err != nil {
		w.t.Fatal(err)
	}
	var open int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND kind = 'approval' AND state = 'open'",
		w.WS(ws), id).Scan(&open); err != nil {
		w.t.Fatal(err)
	}
	if open == 0 {
		if _, err := w.Store().W.ExecContext(ctx, `INSERT INTO wait (id, workspace_id, ticket_id, kind, target, owed_to, state, created_seq,
			version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, 'approval', 'awaiting-approval', ?, 'open', 0, 1, ?, 'system', ?, 'system')`,
			clock.NewID("w"), w.WS(ws), id, w.ActorID(apitest.LeadHandle), entered, entered); err != nil {
			w.t.Fatal(err)
		}
	}
	return key
}

func splitKey(key string) (string, int64) {
	i := strings.LastIndex(key, "-")
	var n int64
	fmt.Sscan(key[i+1:], &n)
	return key[:i], n
}

// raise raises a decision in ws as c, addressed to addressee, blocking
// the tickets named, and returns its key.
func (w *world) raise(c *apitest.Client, ws, addressee string, fields body, blocks ...string) string {
	w.t.Helper()
	f := body{}
	for k, v := range fields {
		f[k] = v
	}
	if len(blocks) > 0 {
		f["blocks"] = blocks
	}
	b := body{"idempotency_key": w.key(ws + ":raise"), "kind": "technical", "addressee": addressee,
		"question": "With a discount code and a gift card, which applies first?",
		"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms"},
			body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
		"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}}
	if len(f) > 0 {
		b["fields"] = f
	}
	var out api.DecisionRaiseOut
	c.Call("decision.raise", apitest.P{"ws": ws}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Decision.Key
}

// answer answers a decision as c with option A.
func (w *world) answer(c *apitest.Client, key string) {
	w.t.Helper()
	var d api.DecisionGetOut
	w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &d)
	c.Call("decision.answer", apitest.P{"key": key}, body{"expected_version": d.Decision.Version, "kind": "option", "option": "A",
		"idempotency_key": w.key("answer")}).WantStatus(w.t, http.StatusCreated)
}

// ask appends a question to ticket key as c, addressed to to ("" for no
// addressee), and returns its entry's id.
func (w *world) ask(c *apitest.Client, key, to string) string {
	w.t.Helper()
	b := body{"idempotency_key": w.key(key + ":question"), "type": "question", "body": "Which total does the receipt show?"}
	if to != "" {
		b["fields"] = body{"addressee": to}
	}
	var out api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Entry.ID
}

// needs reads c's needs.get, again while a stalled computer's answer is
// busy or leaves parts unread, as the Dashboard does.
func needs(t *testing.T, c *apitest.Client, q url.Values) api.NeedsGetOut {
	t.Helper()
	for try := 0; try < 20; try++ {
		res := c.CallQuery("needs.get", nil, q, nil)
		if res.Status == http.StatusServiceUnavailable {
			continue
		}
		var out api.NeedsGetOut
		res.WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Unread) == 0 {
			return out
		}
	}
	return needsOnce(t, c, q)
}

// needsOnce is c's needs.get as it first answers, parts left unread and
// all.
func needsOnce(t *testing.T, c *apitest.Client, q url.Values) api.NeedsGetOut {
	t.Helper()
	var out api.NeedsGetOut
	c.CallQuery("needs.get", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out
}

// pinCounts reads c's needs whole, its counts alone and its Approve, Check
// and FYI pages, which give one set of counts, and checks that set is want
// (R212 item 3: a counts-only read leaves out the rows' words, never a row).
func pinCounts(t *testing.T, c *apitest.Client, want string) {
	t.Helper()
	whole := needs(t, c, nil).Counts
	for _, q := range []url.Values{{"fields": {"counts"}}, {"section": {api.SectionApprove}}, {"section": {api.SectionCheck}}, {"section": {api.SectionFYI}}} {
		out := needs(t, c, q)
		if out.Counts != whole {
			t.Errorf("needs.get?%s counts %+v; the whole read %+v", q.Encode(), out.Counts, whole)
		}
		if s := q.Get("section"); s == api.SectionCheck && section(t, out, s).Count != whole.Check || s == api.SectionFYI && section(t, out, s).Count != whole.FYI {
			t.Errorf("needs.get?%s holds %d rows; the counts say %+v", q.Encode(), section(t, out, s).Count, whole)
		}
	}
	if got := fmt.Sprintf("%+v", whole); got != want {
		t.Errorf("needs.get's counts are %s; want %s", got, want)
	}
}

// section returns a section of a needs.get answer.
func section(t *testing.T, out api.NeedsGetOut, name string) api.NeedsSection {
	t.Helper()
	for _, s := range out.Sections {
		if s.Section == name {
			return s
		}
	}
	t.Fatalf("needs.get has no section %s", name)
	return api.NeedsSection{}
}

// names lists a section's rows as kind and object (or ticket).
func names(rows []api.OwedRow) []string {
	var out []string
	for _, r := range rows {
		x := r.Object
		switch {
		case r.Kind == "approval" || r.Kind == "items":
			x = r.Ticket
		case x == "" && len(r.Waits) > 0:
			x = r.Waits[0]
		}
		out = append(out, r.Kind+" "+x)
	}
	return out
}

// owed reads owed.list as c.
func owed(t *testing.T, c *apitest.Client, q url.Values) api.OwedListOut {
	t.Helper()
	var out api.OwedListOut
	c.CallQuery("owed.list", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out
}

// TestNeedsMeSections: lead's needs.get holds each decision, approval wait,
// enrolment request, proposal and question waiting on lead once, in its
// section, overdue first; the one count equals the sections' sum with FYI
// and You asked left out, a pending request counted; acting on a row
// removes it and lowers the count. A decision lead raised to pat is under
// You asked, uncounted (R2-24). Rows from two workspaces whose sequence
// order and time order differ come in time order. Guard needs_sections.
func TestNeedsMeSections(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1 := w.ticket(apitest.PA, "Checkout flow: order of discounts")
		// Decide: two decisions impl-1 asks of lead; the second has a
		// deadline that passes, so it is overdue and first.
		first := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil, t1)
		w.Clock.Advance(time.Minute)
		due := w.Clock.NowMs() + (5 * time.Hour).Milliseconds()
		overdue := w.raise(w.impl, apitest.PA, apitest.LeadHandle, body{"default": body{"option": "A", "deadline": due, "on_deadline": "keep_waiting"}})
		// Approve: a ticket in awaiting-approval in PB, a pending enrolment
		// request and a pending proposal.
		w.Clock.Advance(time.Minute)
		pb := w.awaitingApproval(apitest.PB, "Invoice footer names the office")
		// A request whose time is up by the read waits on no one.
		w.Anonymous().From("10.200.2.10").Call("enrolment.request", nil, body{"install_id": "0123456789ABCDEFGHJKMNPQRT", "host_label": "box-v",
			"client_version": "1.0.0", "agent": "impl-8", "new_agent": true, "workspaces": []any{body{"workspace": "PA", "role": "implementer"}},
			"scopes": []string{"read", "write"}}).WantStatus(t, http.StatusCreated)
		var cfg struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		labels, _ := cfg.Config["labels"].([]any)
		cfg.Config["labels"] = append(labels, "review")
		var prop api.ProposalCreateOut
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "config.change",
			"body": body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}, "reason": "Reviews need their own label."}).
			WantStatus(t, http.StatusCreated).JSON(t, &prop)
		// Answer: a question in PB, then one in PA a second later; PA's
		// sequence numbers are higher, PB's question older.
		w.Clock.Advance(time.Minute)
		pbQ := w.ask(w.impl, pb, apitest.LeadHandle)
		w.Clock.Advance(time.Second)
		paQ := w.ask(w.impl, t1, apitest.LeadHandle)
		// You asked: lead asks pat.
		asked := w.raise(w.lead, apitest.PA, "pat", nil)
		w.Clock.Advance(6 * time.Hour)
		// A request made now, still pending: its time is not up.
		var req api.EnrolmentRequestOut
		w.Anonymous().From("10.200.1.10").Call("enrolment.request", nil, body{"install_id": "0123456789ABCDEFGHJKMNPQRS", "host_label": "box-w",
			"client_version": "1.0.0", "agent": "impl-9", "new_agent": true, "workspaces": []any{body{"workspace": "PA", "role": "implementer"}},
			"scopes": []string{"read", "write"}}).WantStatus(t, http.StatusCreated).JSON(t, &req)

		out := needs(t, w.lead, nil)
		want := map[string][]string{
			api.SectionDecide: {"decision " + overdue, "decision " + first},
			// Those with a due time first: the request's, then the
			// proposal's; then the approval, which has none.
			api.SectionApprove: {"enrolment_request " + req.Request.ID, "proposal " + prop.Proposal.Key, "approval " + pb},
			api.SectionAnswer:  {"question " + pbQ, "question " + paQ},
		}
		for _, s := range actionSections() {
			got := names(section(t, out, s).Rows)
			if strings.Join(got, ", ") != strings.Join(want[s], ", ") {
				t.Errorf("%s holds %v; want %v", s, got, want[s])
			}
			if c := section(t, out, s).Count; c != len(want[s]) {
				t.Errorf("%s counts %d; want %d", s, c, len(want[s]))
			}
		}
		decide := section(t, out, api.SectionDecide)
		if !decide.Rows[0].Overdue || decide.Rows[1].Overdue {
			t.Errorf("Decide's overdue row is not first: %+v", decide.Rows)
		}
		// Each row says what needs.html draws: a decision's kind, the
		// state an approval waits in.
		for _, r := range decide.Rows {
			if r.DecisionKind != "technical" {
				t.Errorf("a Decide row names the kind %q; want technical: %+v", r.DecisionKind, r)
			}
		}
		for _, r := range section(t, out, api.SectionApprove).Rows {
			if r.Kind == "approval" && r.State != "awaiting-approval" {
				t.Errorf("an approval row names the state %q; want awaiting-approval: %+v", r.State, r)
			}
		}
		if got := names(decide.Asked); len(got) != 1 || got[0] != "decision "+asked {
			t.Errorf("You asked holds %v; want %s", got, asked)
		}
		n := out.Counts
		if n.Decide != 2 || n.Approve != 3 || n.Answer != 2 || n.Requests != 2 || n.Asked != 1 ||
			n.Total != n.Decide+n.Ratify+n.Approve+n.Answer+n.Unblock+n.Check {
			t.Fatalf("counts %+v; want decide 2, approve 3 (2 requests), answer 2, asked 1 not counted, the total their sum", n)
		}
		// The counts read alone says the same, within 1 KB.
		r := w.lead.CallQuery("needs.get", nil, url.Values{"fields": {"counts"}}, nil).WantStatus(t, http.StatusOK)
		var counts api.NeedsGetOut
		r.JSON(t, &counts)
		if counts.Counts != n || len(counts.Sections) != 0 || len(r.Body) > api.NeedsCountsMax {
			t.Fatalf("fields=counts: %s", r.Body)
		}
		// Acting removes the row and lowers the count.
		w.answer(w.lead, first)
		after := needs(t, w.lead, nil)
		if after.Counts.Decide != 1 || after.Counts.Total != n.Total-1 {
			t.Fatalf("after answering %s: %+v", first, after.Counts)
		}
		// The workspace filter narrows the rows, never the counts.
		pbOnly := needs(t, w.lead, url.Values{"workspace": {apitest.PB}})
		if got := names(section(t, pbOnly, api.SectionAnswer).Rows); len(got) != 1 || got[0] != "question "+pbQ ||
			pbOnly.Counts != after.Counts {
			t.Fatalf("workspace=PB: Answer %v, counts %+v", got, pbOnly.Counts)
		}
		// pat, a person in PA and PB, owes lead's decision to pat alone
		// (R406). impl-1's open one to lead, which pat may still answer,
		// and PB's approval, which any person may give and lead sent, owed
		// by lead, are pat's quiet lines, never counted. No request or
		// proposal: an admin approves those.
		patOut := needs(t, w.pat, nil)
		if got := patOut.Counts; got.Decide != 1 || got.Approve != 0 || got.Requests != 0 || got.Total != 1 {
			t.Fatalf("pat's counts %+v; want lead's decision to pat alone", got)
		}
		for _, name := range []string{api.SectionDecide, api.SectionApprove} {
			if s := section(t, patOut, name); s.Others != 1 || len(s.OthersOf) != 1 || s.OthersOf[0] != apitest.LeadHandle {
				t.Fatalf("pat's %s quiet line: %d of %v; want 1 of lead", name, s.Others, s.OthersOf)
			}
		}
	})
}

func actionSections() []string {
	return []string{api.SectionDecide, api.SectionRatify, api.SectionApprove, api.SectionAnswer, api.SectionUnblock}
}

// youAsked reads c's needs.get and its Answer section's You asked.
func youAsked(t *testing.T, c *apitest.Client) (api.NeedsCounts, []api.OwedRow) {
	t.Helper()
	out := needs(t, c, nil)
	if counts := needs(t, c, url.Values{"fields": {"counts"}}).Counts; counts != out.Counts {
		t.Fatalf("the counts read %+v; the whole read %+v", counts, out.Counts)
	}
	return out.Counts, section(t, out, api.SectionAnswer).Asked
}

// TestMoveProposalRowWhole (R304): an agent's move proposal's row on Needs
// me says the move and its reason in what, whole, and fits its 420 bytes:
// it carries no separate reason, which only a focus proposal's row draws.
// The words are spec 140's.
func TestMoveProposalRowWhole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(apitest.PA, "Login fails on the old browser")
		const why = "Same crash as the login ticket, fixed there."
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		var prop api.ProposalCreateOut
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition",
			"params": body{"key": tk}, "body": body{"to": "wont-fix", "expected_version": g.Ticket.Version, "fields": body{"wont_fix_reason": why}},
			"reason": why}).WantStatus(t, http.StatusCreated).JSON(t, &prop)
		for _, r := range section(t, needs(t, w.lead, nil), api.SectionApprove).Rows {
			if r.Object != prop.Proposal.Key {
				continue
			}
			if n := core.EncodedLen(&r); n > api.OwedRowMax || r.Truncated || r.What != "Move "+tk+" from Backlog to Won't fix: "+why || r.Reason != "" ||
				r.Operation != "ticket.transition" || r.Title != "Login fails on the old browser" {
				t.Fatalf("the move's row, %d bytes, truncated %v: what %q, reason %q, operation %q, title %q", n, r.Truncated, r.What, r.Reason, r.Operation, r.Title)
			}
			return
		}
		t.Fatalf("lead's Approve has no row for %s", prop.Proposal.Key)
	})
}

// TestYouAskedAnswers:lead's question to impl-1 is listed in You asked
// under Answer and not counted while open; impl-1's answer counts it, with
// the answer, until lead accepts (the question marker), replies on the
// ticket, or reopens it; an answer after a reopen counts again (D66 B;
// R241). Guards asked_accept and asked_reply.
func TestYouAskedAnswers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		q := w.ask(w.lead, key, "impl-1")
		reply := func(c *apitest.Client, typ, text string) string {
			t.Helper()
			w.Advance(time.Minute)
			b := body{"idempotency_key": w.key(key + ":" + typ), "type": typ, "body": text}
			if typ == "answer" {
				b["fields"] = body{"target": q}
			}
			var out api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		n, rows := youAsked(t, w.lead)
		if len(rows) != 1 || rows[0].Object != q || rows[0].State != "open" || n.Asked != 1 || n.Answers != 0 || n.Total != 0 {
			t.Fatalf("an open question: counts %+v, You asked %+v; want it listed, not counted", n, rows)
		}
		a := reply(w.impl, "answer", "Yes: refunds are rows with a negative total.")
		n, rows = youAsked(t, w.lead)
		// The row names the answer's entry, which its link opens the ticket at (R270).
		if len(rows) != 1 || rows[0].State != "answered" || rows[0].Answer == nil || rows[0].Answer.By != "impl-1" ||
			rows[0].Answer.Text != "Yes: refunds are rows with a negative total." || rows[0].Answer.At == 0 || rows[0].Answer.Entry != a || rows[0].Truncated ||
			n.Asked != 0 || n.Answers != 1 || n.Total != 1 {
			t.Fatalf("an answered question: counts %+v, You asked %+v, answer %+v; want it counted, with impl-1's answer %s", n, rows, rows[0].Answer, a)
		}
		w.lead.Call("read_marker.set", nil, body{"scope": "question", "workspace": apitest.PA, "entry": q, "at": rows[0].Answer.At}).
			WantStatus(t, http.StatusOK)
		if n, rows = youAsked(t, w.lead); len(rows) != 0 || n.Answers != 0 || n.Total != 0 {
			t.Fatalf("after Accept: counts %+v, You asked %+v; want it gone", n, rows)
		}
		var e api.EntryGetOut
		w.lead.Call("entry.get", apitest.P{"key": key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
		w.lead.Call("entry.set_state", apitest.P{"key": key, "id": q}, body{"state": "open", "expected_version": e.Entry.Version}).
			WantStatus(t, http.StatusOK)
		if n, rows = youAsked(t, w.lead); len(rows) != 1 || rows[0].State != "open" || n.Answers != 0 {
			t.Fatalf("after Reopen: counts %+v, You asked %+v; want it open, not counted", n, rows)
		}
		reply(w.impl, "answer", "Refunds and chargebacks, both negative.")
		if n, rows = youAsked(t, w.lead); len(rows) != 1 || rows[0].State != "answered" || n.Answers != 1 {
			t.Fatalf("answered after a reopen: counts %+v, You asked %+v; want it counted again", n, rows)
		}
		reply(w.lead, "note", "Thanks, that settles the totals.")
		if n, rows = youAsked(t, w.lead); len(rows) != 0 || n.Answers != 0 || n.Total != 0 {
			t.Fatalf("after lead's reply: counts %+v, You asked %+v; want it gone", n, rows)
		}
		// A question marker is the caller's own: pat cannot set one on lead's question.
		w.pat.Call("read_marker.set", nil, body{"scope": "question", "workspace": apitest.PA, "entry": q, "at": 1}).
			WantStatus(t, http.StatusNotFound)
	})
}

// TestYouAskedAnswerWritten: an answered You asked row says when its answer
// was written (written) apart from when the question was answered (at,
// what Accept sends): impl-1 marks lead's question answered an hour after
// writing the note that answers it. An answer appended to the question
// is written as it answers.
func TestYouAskedAnswerWritten(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		q := w.ask(w.lead, key, "impl-1")
		w.Advance(time.Minute)
		wrote := w.Clock.NowMs()
		var note api.EntryAppendOut
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": "Refunds are rows with a negative total."}).
			WantStatus(t, http.StatusCreated).JSON(t, &note)
		w.Advance(time.Hour)
		marked := w.Clock.NowMs()
		setAnswered := func(q string, b body) {
			t.Helper()
			var e api.EntryGetOut
			w.impl.Call("entry.get", apitest.P{"key": key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
			b["state"], b["expected_version"] = "answered", e.Entry.Version
			w.impl.Call("entry.set_state", apitest.P{"key": key, "id": q}, b).WantStatus(t, http.StatusOK)
		}
		setAnswered(q, body{"answer": note.Entry.ID})
		_, rows := youAsked(t, w.lead)
		if len(rows) != 1 || rows[0].Answer == nil || rows[0].Answer.Entry != note.Entry.ID || rows[0].Answer.At != marked || rows[0].Answer.Written != wrote {
			t.Fatalf("marked answered with an earlier note: You asked %+v, answer %+v; want at %d (marked), written %d (the note)", rows, rows[0].Answer, marked, wrote)
		}
		// An answer to the question, appended: written as it answers.
		key2 := w.ticket(apitest.PA, "Chargebacks in the export")
		q2 := w.ask(w.lead, key2, "impl-1")
		w.Advance(time.Minute)
		answered := w.Clock.NowMs()
		w.impl.Call("entry.append", apitest.P{"key": key2}, body{"idempotency_key": w.key(key2 + ":answer"), "type": "answer", "body": "In their own file.", "fields": body{"target": q2}}).
			WantStatus(t, http.StatusCreated)
		_, rows = youAsked(t, w.lead)
		var got *api.OwedAnswer
		for _, r := range rows {
			if r.Object == q2 {
				got = r.Answer
			}
		}
		if got == nil || got.At != answered || got.Written != answered {
			t.Fatalf("an appended answer: You asked %+v, answer %+v; want at and written %d", rows, got, answered)
		}
	})
}

// TestYouAskedReply: an open You asked question shows its newest reply by
// someone else, uncounted (R306); the asker's own later entry hides it; a
// question read marker at the reply sets it aside (Reopen) until a newer
// one; another question or a decision's entry is no reply; the asker
// marks the question answered with the reply (Accept) and the row leaves.
// Guards asked_open_reply and asked_reply_aside.
func TestYouAskedReply(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		q := w.ask(w.lead, key, "impl-1")
		note := func(c *apitest.Client, name, text string) string {
			t.Helper()
			w.Advance(time.Minute)
			var out api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":" + name), "type": "note", "body": text}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		one := func(when string) api.OwedRow {
			t.Helper()
			n, rows := youAsked(t, w.lead)
			if len(rows) != 1 || rows[0].Object != q || rows[0].State != "open" || n.Answers != 0 || n.Total != 0 {
				t.Fatalf("%s: counts %+v, You asked %+v; want the open question, uncounted", when, n, rows)
			}
			return rows[0]
		}
		r1 := note(w.impl, "r1", "Refunds are rows with a negative total.")
		if r := one("a reply"); r.Answer == nil || r.Answer.Entry != r1 || r.Answer.By != "impl-1" || r.Answer.Text != "Refunds are rows with a negative total." ||
			r.Answer.At == 0 || r.Answer.Written != r.Answer.At {
			t.Fatalf("a reply: answer %+v; want impl-1's note %s, written as at", r.Answer, r1)
		}
		note(w.lead, "own", "Which file are they in?")
		if r := one("the asker wrote last"); r.Answer != nil {
			t.Fatalf("the asker wrote last: answer %+v; want none", r.Answer)
		}
		r2 := note(w.impl, "r2", "In the same file.")
		r := one("a newer reply")
		if r.Answer == nil || r.Answer.Entry != r2 {
			t.Fatalf("a newer reply: answer %+v; want %s", r.Answer, r2)
		}
		// Reopen: the reply set aside, until a newer one.
		w.lead.Call("read_marker.set", nil, body{"scope": "question", "workspace": apitest.PA, "entry": q, "at": r.Answer.At}).WantStatus(t, http.StatusOK)
		if r := one("set aside"); r.Answer != nil {
			t.Fatalf("set aside: answer %+v; want none", r.Answer)
		}
		r3 := note(w.pat, "r3", "Chargebacks too.")
		if r = one("after setting one aside"); r.Answer == nil || r.Answer.Entry != r3 || r.Answer.By != "pat" {
			t.Fatalf("after setting one aside: answer %+v; want pat's %s", r.Answer, r3)
		}
		// A note that replies to another entry is no reply to the question.
		w.Advance(time.Minute)
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":aimed"), "type": "note", "body": "Agreed.",
			"fields": body{"target": r3}}).WantStatus(t, http.StatusCreated)
		if r := one("after a reply to another entry"); r.Answer == nil || r.Answer.Entry != r3 {
			t.Fatalf("after a reply to another entry: answer %+v; want pat's %s still", r.Answer, r3)
		}
		// Another question, or a decision's entry, is no reply: the row
		// looks back to pat's.
		w.Advance(time.Minute)
		w.ask(w.impl, key, "pat")
		if r := one("after another question"); r.Answer == nil || r.Answer.Entry != r3 {
			t.Errorf("after another question: answer %+v; want pat's %s still", r.Answer, r3)
		}
		w.Advance(time.Minute)
		w.answer(w.pat, w.raise(w.impl, apitest.PA, "pat", nil, key))
		if r := one("after a decision"); r.Answer == nil || r.Answer.Entry != r3 {
			t.Errorf("after a decision: answer %+v; want pat's %s still", r.Answer, r3)
		}
		// Accept: the question answered with the reply, by its asker.
		var e api.EntryGetOut
		w.lead.Call("entry.get", apitest.P{"key": key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
		w.lead.Call("entry.set_state", apitest.P{"key": key, "id": q}, body{"state": "answered", "answer": r.Answer.Entry, "expected_version": e.Entry.Version}).
			WantStatus(t, http.StatusOK)
		if n, rows := youAsked(t, w.lead); len(rows) != 0 || n.Answers != 0 || n.Total != 0 {
			t.Fatalf("after Accept: counts %+v, You asked %+v; want it gone", n, rows)
		}
		w.lead.Call("entry.get", apitest.P{"key": key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
		if e.Entry.State != "answered" || e.Entry.Resolution == nil || e.Entry.Resolution.Entry != r3 {
			t.Fatalf("after Accept: question %+v; want answered with %s", e.Entry, r3)
		}
	})
}

// TestYouAskedAnswerToAnotherQuestion (R306, review round 1's F2): an
// answer to another question is no reply to an open one: the open row
// looks back past it to the reply before.
func TestYouAskedAnswerToAnotherQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		q1 := w.ask(w.lead, key, "impl-1")
		w.Advance(time.Minute)
		var r1, a2 api.EntryAppendOut
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":r1"), "type": "note",
			"body": "Refunds are rows with a negative total."}).WantStatus(t, http.StatusCreated).JSON(t, &r1)
		w.Advance(time.Minute)
		q2 := w.ask(w.lead, key, "impl-1")
		w.Advance(time.Minute)
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":a2"), "type": "answer",
			"body": "Totals are in cents.", "fields": body{"target": q2}}).WantStatus(t, http.StatusCreated).JSON(t, &a2)
		_, rows := youAsked(t, w.lead)
		found := false
		for _, r := range rows {
			if r.Object != q1 {
				continue
			}
			found = true
			if r.State != "open" || r.Answer == nil || r.Answer.Entry != r1.Entry.ID {
				t.Errorf("q1's row: %s, reply %+v; want open with impl-1's note %s, not the answer %s to q2", r.State, r.Answer, r1.Entry.ID, a2.Entry.ID)
			}
		}
		if !found {
			t.Fatalf("You asked %+v; want q1 %s listed", rows, q1)
		}
	})
}

// TestYouAskedReopen: an answered question its asker takes back to open
// through entry.set_state sets its answer aside, so the open row shows no
// reply until a newer one (R306); the one who marked it answered taking
// it back sets nothing aside for the asker. Guard reopen_answer_aside.
func TestYouAskedReopen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		answered := func(key, q string) string {
			t.Helper()
			w.Advance(time.Minute)
			var out api.EntryAppendOut
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":answer"), "type": "answer",
				"body": "Refunds are rows with a negative total.", "fields": body{"target": q}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		reopen := func(c *apitest.Client, key, q string) {
			t.Helper()
			var e api.EntryGetOut
			c.Call("entry.get", apitest.P{"key": key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
			c.Call("entry.set_state", apitest.P{"key": key, "id": q}, body{"state": "open", "expected_version": e.Entry.Version}).
				WantStatus(t, http.StatusOK)
		}
		row := func(q, when string) api.OwedRow {
			t.Helper()
			_, rows := youAsked(t, w.lead)
			for _, r := range rows {
				if r.Object == q {
					if r.State != "open" {
						t.Fatalf("%s: %+v; want it open", when, r)
					}
					return r
				}
			}
			t.Fatalf("%s: You asked %+v; want %s", when, rows, q)
			return api.OwedRow{}
		}
		key := w.ticket(apitest.PA, "Refunds in the export")
		q := w.ask(w.lead, key, "impl-1")
		answered(key, q)
		reopen(w.lead, key, q)
		if r := row(q, "reopened by its asker"); r.Answer != nil {
			t.Fatalf("reopened by its asker: answer %+v; want the answer set aside", r.Answer)
		}
		w.Advance(time.Minute)
		var n api.EntryAppendOut
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":newer"), "type": "note", "body": "And chargebacks."}).
			WantStatus(t, http.StatusCreated).JSON(t, &n)
		if r := row(q, "a newer reply"); r.Answer == nil || r.Answer.Entry != n.Entry.ID {
			t.Fatalf("a newer reply: answer %+v; want %s", r.Answer, n.Entry.ID)
		}
		// impl-1 marked the other answered and takes it back: lead's row
		// shows the answer as a reply, to accept or set aside.
		other := w.ticket(apitest.PA, "Totals on the receipt")
		q2 := w.ask(w.lead, other, "impl-1")
		a2 := answered(other, q2)
		reopen(w.impl, other, q2)
		if r := row(q2, "reopened by the one who answered"); r.Answer == nil || r.Answer.Entry != a2 {
			t.Fatalf("reopened by the one who answered: answer %+v; want %s still", r.Answer, a2)
		}
	})
}

// TestAgentAnswersListed: lead's answer to impl-1's question is listed in
// impl-1's You asked, answered, and never counted: an agent acts on it
// through its wait and its next move (R243). Guard asked_agent.
func TestAgentAnswersListed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		q := w.ask(w.impl, key, "lead")
		w.Advance(time.Minute)
		w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":answer"), "type": "answer",
			"body": "Refunds are rows with a negative total.", "fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		n, rows := youAsked(t, w.impl)
		if len(rows) != 1 || rows[0].Object != q || rows[0].State != "answered" || rows[0].Answer == nil || rows[0].Answer.By != "lead" ||
			n.Answers != 0 || n.Total != 0 {
			t.Fatalf("impl-1's answered question: counts %+v, You asked %+v; want it listed, answered by lead, not counted", n, rows)
		}
	})
}

// TestYouAskedOrder: needs.get's section=asked lists lead's answered
// questions first, then its open ones, then the decisions it asked of
// someone else, so a short page, as the web's Retry reads, never loses an
// answer to decisions; paged one row at a time it gives each row once, in
// that order (R254). Guards asked_order and asked_cursor.
func TestYouAskedOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.raise(w.lead, apitest.PA, "pat", nil)
		w.raise(w.lead, apitest.PA, "pat", nil)
		open := w.ask(w.lead, w.ticket(apitest.PA, "Refunds in the export"), "impl-1")
		key := w.ticket(apitest.PA, "Totals on the receipt")
		answered := w.ask(w.lead, key, "impl-1")
		w.Advance(time.Minute)
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":answer"), "type": "answer",
			"body": "The total after refunds.", "fields": body{"target": answered}}).WantStatus(t, http.StatusCreated)
		page := func(limit string) []api.OwedRow {
			t.Helper()
			s := section(t, needs(t, w.lead, url.Values{"section": {api.SectionAsked}, "limit": {limit}}), api.SectionAsked)
			if s.Count != 4 {
				t.Fatalf("You asked counts %d rows; want lead's two questions and two decisions", s.Count)
			}
			return s.Rows
		}
		if rows := page("2"); len(rows) != 2 || rows[0].Object != answered || rows[0].State != api.EntryAnswered || rows[1].Object != open {
			t.Fatalf("a page of two of You asked: %+v; want the answered question, then the open one", rows)
		}
		all := page("10")
		if len(all) != 4 || all[2].Kind != "decision" || all[3].Kind != "decision" {
			t.Fatalf("You asked: %+v; want the two questions, then the two decisions", all)
		}
		// R254: a page of one at a time crosses all three runs, from the
		// answered question, asked last, to the open one and the decisions,
		// raised first, and within the decisions' run: each row once, in
		// order, with what is left after each page.
		var got []string
		cursor := ""
		for i := 0; i < len(all)+1; i++ {
			q := url.Values{"section": {api.SectionAsked}, "limit": {"1"}}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			s := section(t, needs(t, w.lead, q), api.SectionAsked)
			for _, r := range s.Rows {
				got = append(got, r.Object)
			}
			if s.More != len(all)-len(got) {
				t.Fatalf("section=asked page %d: more %d after %d rows; want %d", i+1, s.More, len(got), len(all)-len(got))
			}
			if cursor = s.NextCursor; cursor == "" {
				break
			}
		}
		want := []string{all[0].Object, all[1].Object, all[2].Object, all[3].Object}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("section=asked paged one at a time: %q; want %q, each row once in order", got, want)
		}
	})
}

// TestQuestionOwnWordsFirst (R288): a question that opens with a fenced
// block longer than its row's room reads its own words first wherever its
// words show on one line: lead's You asked row, impl-1's Answer row and
// owed.list row, each cut after the ordering, and the ticket's open
// question excerpt the composer and Add wait read. The entry keeps its
// body as written.
func TestQuestionOwnWordsFirst(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		const fence = "```\nThree levels: the summary row for each month, the line per order with its refunds and chargebacks, " +
			"and the raw export the shop's own report gives, which holds every column whether or not the accounts read it.\n```\n\n"
		const own = "Which level should the accounts file start from?"
		var out api.EntryAppendOut
		w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":question"), "type": "question",
			"body": fence + own, "fields": body{"addressee": "impl-1"}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		lead := func(where, what string) {
			t.Helper()
			if !strings.HasPrefix(what, own) {
				t.Fatalf("%s reads %q; want the question's own words first", where, what)
			}
		}
		_, asked := youAsked(t, w.lead)
		if len(asked) != 1 {
			t.Fatalf("You asked: %+v; want lead's question", asked)
		}
		lead("lead's You asked row", asked[0].What)
		answer := section(t, needs(t, w.impl, nil), api.SectionAnswer).Rows
		if len(answer) != 1 {
			t.Fatalf("impl-1's Answer: %+v; want lead's question", answer)
		}
		lead("impl-1's Answer row", answer[0].What)
		rows := owed(t, w.impl, nil).Rows
		if len(rows) != 1 {
			t.Fatalf("impl-1's owed.list: %+v; want lead's question", rows)
		}
		lead("impl-1's owed.list row", rows[0].What)
		var g api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if g.Current == nil || len(g.Current.OpenQuestions) != 1 {
			t.Fatalf("the ticket's current view: %+v; want one open question", g.Current)
		}
		lead("the open question's excerpt", g.Current.OpenQuestions[0].Excerpt)
		var e api.EntryGetOut
		w.lead.Call("entry.get", apitest.P{"key": key, "id": out.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
		if e.Entry.Body != fence+own {
			t.Fatalf("the question's entry reads %q; want its body as written", e.Entry.Body)
		}
		// entry.list orders a question's words alone: a note's keep their order.
		w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": fence + own}).WantStatus(t, http.StatusCreated)
		var l api.EntryListOut
		w.lead.CallQuery("entry.list", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		starts := map[string]string{"question": own, "note": "``` Three levels"}
		for _, r := range l.Entries {
			if want, ok := starts[string(r.Type)]; ok && !strings.HasPrefix(r.Excerpt, want) {
				t.Errorf("entry.list's %s row reads %q; want it to start %q", r.Type, r.Excerpt, want)
			}
			delete(starts, string(r.Type))
		}
		if len(starts) != 0 {
			t.Errorf("entry.list: %+v; want a question row and a note row", l.Entries)
		}
		// impl-1's question to pat on lead's ticket is lead's FYI reply row, its own words first.
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":fyi"), "type": "question",
			"body": fence + own, "fields": body{"addressee": "pat"}}).WantStatus(t, http.StatusCreated)
		var fyi []string
		for _, r := range section(t, needs(t, w.lead, nil), api.SectionFYI).Checks {
			if r.Source == api.CheckReply && r.EntryType == api.EntryQuestion {
				fyi = append(fyi, r.What)
			}
		}
		if len(fyi) != 1 || !strings.HasPrefix(fyi[0], own) {
			t.Errorf("lead's FYI reply rows of a question: %q; want impl-1's, its own words first", fyi)
		}
	})
}

// TestQuestionExcerptOrderedBeforeCut (R290): a block of 380 characters
// before a question leaves its own words whole in the open question's
// excerpt and in its entry.list row: the server reads the question's body
// past the block, orders it, then cuts it, and the row says it was cut.
func TestQuestionExcerptOrderedBeforeCut(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		fence := "```\n" + strings.Repeat("refund -12.00 order 1042 chargeback pending\n", 8) + "total -96.00 net 0\n```\n\n"
		const own = "Which level should the accounts file start from?"
		if len(fence) != 380 {
			t.Fatalf("the block is %d characters; want 380", len(fence))
		}
		w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":question"), "type": "question",
			"body": fence + own, "fields": body{"addressee": "impl-1"}}).WantStatus(t, http.StatusCreated)
		whole := func(where string, r api.EntryRow) {
			t.Helper()
			if !strings.HasPrefix(r.Excerpt, own+" ```") || !r.Truncated {
				t.Errorf("%s reads %q, truncated %v; want the whole question first, then the block, cut", where, r.Excerpt, r.Truncated)
			}
		}
		var g api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if g.Current == nil || len(g.Current.OpenQuestions) != 1 {
			t.Fatalf("the ticket's current view: %+v; want one open question", g.Current)
		}
		whole("the open question's excerpt", g.Current.OpenQuestions[0])
		var l api.EntryListOut
		w.lead.CallQuery("entry.list", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		if len(l.Entries) != 1 {
			t.Fatalf("entry.list: %+v; want the question's row", l.Entries)
		}
		whole("entry.list's row", l.Entries[0])
	})
}

// TestFyiReplies: an entry by someone else on a ticket lead filed shows in
// lead's FYI, not counted, the newest of each ticket, for 7 days; lead's
// own newer entry, and an answer to lead's own question, show none; Mark
// read (the fyi marker) dismisses it (D67, D71; R241). Guards
// fyi_reply_own and fyi_reply_days.
func TestFyiReplies(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		write := func(c *apitest.Client, key, typ, text string, fields body) {
			t.Helper()
			w.Advance(time.Minute)
			b := body{"idempotency_key": w.key(key + ":" + typ), "type": typ, "body": text}
			if fields != nil {
				b["fields"] = fields
			}
			c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated)
		}
		replies := func() (api.NeedsCounts, []string) {
			t.Helper()
			out := needs(t, w.lead, nil)
			var got []string
			for _, r := range section(t, out, api.SectionFYI).Checks {
				if r.Source == api.CheckReply {
					got = append(got, fmt.Sprintf("%s %s %s %s: %s", r.Ticket, r.Actor, r.EntryType, r.Title, r.What))
				}
			}
			return out.Counts, got
		}
		print := w.ticket(apitest.PA, "A print view for invoices")
		write(w.coord, print, "note", "Three layouts are drawn; B fits A4 and Letter.", nil)
		write(w.impl, print, "status", "Layout B is built.", nil)
		n, got := replies()
		if strings.Join(got, "; ") != "PA-1 impl-1 status A print view for invoices: Layout B is built." || n.FYI != 1 || n.Total != 0 {
			t.Fatalf("FYI after two replies on PA-1: %q, counts %+v; want impl-1's, the newest, not counted", got, n)
		}
		write(w.lead, print, "note", "Thanks, B it is.", nil)
		if _, got = replies(); len(got) != 0 {
			t.Fatalf("FYI after lead's own note on PA-1: %q; want none", got)
		}
		export := w.ticket(apitest.PA, "October's export")
		q := w.ask(w.lead, export, "impl-1")
		write(w.impl, export, "answer", "Yes, refunds included.", body{"target": q})
		if _, got = replies(); len(got) != 0 {
			t.Fatalf("FYI after impl-1 answers lead's question on PA-2: %q; want none, You asked shows it", got)
		}
		write(w.coord, export, "note", "The export runs nightly.", nil)
		out := needs(t, w.lead, nil)
		fyi := section(t, out, api.SectionFYI).Checks
		if len(fyi) != 1 || fyi[0].Ticket != export {
			t.Fatalf("FYI after coord-1's note on PA-2: %+v", fyi)
		}
		var seq int64
		fmt.Sscanf(fyi[0].ID, "e%d.%d", new(int64), &seq)
		w.lead.Call("read_marker.set", nil, body{"scope": "fyi", "workspace": apitest.PA, "seq": seq}).WantStatus(t, http.StatusOK)
		if _, got = replies(); len(got) != 0 {
			t.Fatalf("FYI after Mark read: %q; want none", got)
		}
		late := w.ticket(apitest.PA, "A late reply")
		write(w.coord, late, "note", "Seen.", nil)
		w.Advance(8 * 24 * time.Hour)
		if _, got = replies(); len(got) != 0 {
			t.Fatalf("FYI 8 days after coord-1's note: %q; want none after 7 days", got)
		}
	})
}

// TestFyiReview: pat's NOT-READY review of a ticket lead filed, with two
// findings, gives lead one FYI row, the review's: it leads to the review
// entry, its id is the review's event, and its words start with the
// verdict; never counted (R294).
func TestFyiReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(apitest.PA, "A print view for invoices")
		w.Advance(time.Minute)
		var out api.ReviewSubmitOut
		w.pat.Call("review.submit", apitest.P{"key": tk}, body{"idempotency_key": w.key("review"), "verdict": "NOT-READY",
			"body": "Two gaps before this ships.", "findings": []any{body{"text": "No test for Letter."}, body{"text": "The footer overlaps."}}}).
			WantSuccess(t).JSON(t, &out)
		got := needs(t, w.lead, nil)
		fyi := section(t, got, api.SectionFYI).Checks
		if len(fyi) != 1 || got.Counts.FYI != 1 || got.Counts.Total != 0 {
			t.Fatalf("FYI after pat's review with two findings: %+v, counts %+v; want one row, not counted", fyi, got.Counts)
		}
		r := fyi[0]
		if r.Source != api.CheckReply || r.EntryType != api.EntryReview || r.Object != out.Entry || r.Actor != "pat" ||
			!strings.HasSuffix(r.ID, fmt.Sprintf(".%d", out.EventSeq-2)) || r.What != "NOT-READY. Two gaps before this ships." {
			t.Fatalf("FYI row %+v; want the review %s (event %d) with its verdict first", r, out.Entry, out.EventSeq-2)
		}
	})
}

// TestFyiMentions: impl-1's note that mentions pat shows under pat's FYI,
// source mention, never counted; coord-1's note that mentions lead on a
// ticket lead filed shows once, as a mention, not also as a reply; a
// question to pat, which Answer shows, and an answer to pat's own question,
// which You asked shows, show none; Mark read dismisses it, and a mention
// is gone after 7 days (R254). Guards fyi_mentions, fyi_mention_skip and
// fyi_mention_once.
func TestFyiMentions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		write := func(c *apitest.Client, key, typ, text string, fields body) {
			t.Helper()
			w.Advance(time.Minute)
			b := body{"idempotency_key": w.key(key + ":" + typ), "type": typ, "body": text}
			if fields != nil {
				b["fields"] = fields
			}
			c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated)
		}
		fyi := func(c *apitest.Client) (api.NeedsCounts, []api.CheckRow, string) {
			t.Helper()
			out := needs(t, c, nil)
			rows := section(t, out, api.SectionFYI).Checks
			var got []string
			for _, r := range rows {
				got = append(got, fmt.Sprintf("%s %s %s %s: %s", r.Source, r.Ticket, r.Actor, r.EntryType, r.What))
			}
			return out.Counts, rows, strings.Join(got, "; ")
		}
		print := w.ticket(apitest.PA, "A print view for invoices")
		write(w.impl, print, "note", "@pat, layout B fits A4 and Letter.", nil)
		n, _, got := fyi(w.pat)
		if got != "mention PA-1 impl-1 note: @pat, layout B fits A4 and Letter." || n.FYI != 1 || n.Total != 0 {
			t.Fatalf("pat's FYI after impl-1's note mentions pat: %q, counts %+v; want the mention, not counted", got, n)
		}
		write(w.coord, print, "note", "@"+apitest.LeadHandle+", B is built.", nil)
		if _, _, got = fyi(w.lead); got != "mention PA-1 coord-1 note: @"+apitest.LeadHandle+", B is built." {
			t.Fatalf("lead's FYI after coord-1's note mentions lead on PA-1, which lead filed: %q; want the mention once, not also a reply", got)
		}
		export := w.ticket(apitest.PA, "October's export")
		write(w.impl, export, "question", "@pat, which total does the receipt show?", body{"addressee": "pat"})
		q := w.ask(w.pat, export, "impl-1")
		write(w.impl, export, "answer", "@pat, yes: refunds included.", body{"target": q})
		_, rows, got := fyi(w.pat)
		if len(rows) != 1 || rows[0].Ticket != print {
			t.Fatalf("pat's FYI after a question to pat and an answer to pat's question, each mentioning pat: %q; want PA-1's mention alone", got)
		}
		var seq int64
		fmt.Sscanf(rows[0].ID, "e%d.%d", new(int64), &seq)
		w.pat.Call("read_marker.set", nil, body{"scope": "fyi", "workspace": apitest.PA, "seq": seq}).WantStatus(t, http.StatusOK)
		if _, _, got = fyi(w.pat); got != "" {
			t.Fatalf("pat's FYI after Mark read: %q; want none", got)
		}
		write(w.impl, print, "note", "@pat, one more layout.", nil)
		if n, _, got = fyi(w.pat); n.FYI != 1 {
			t.Fatalf("pat's FYI after a new mention: %q", got)
		}
		w.Advance(8 * 24 * time.Hour)
		if _, _, got = fyi(w.pat); got != "" {
			t.Fatalf("pat's FYI 8 days after the mention: %q; want none after 7 days", got)
		}
	})
}

// TestOwedByAndTo: what a party owes and what is owed to it hold the same
// row in opposite lists: a decision impl-1 asked of lead is in lead's
// owed.list by and in impl-1's to, and a question too; once answered,
// neither holds it. A role reads by its label. Guard owed_lists.
func TestOwedByAndTo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1 := w.ticket(apitest.PA, "Checkout flow: order of discounts")
		d := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil, t1)
		w.Clock.Advance(time.Second)
		q := w.ask(w.impl, t1, "role:owner")
		by := owed(t, w.lead, url.Values{"dir": {"by"}, "party": {"me"}})
		to := owed(t, w.lead, url.Values{"dir": {"to"}, "party": {"actor:impl-1"}})
		if strings.Join(names(by.Rows), ", ") != "decision "+d+", question "+q || by.Party != apitest.LeadHandle {
			t.Fatalf("lead's owed by: %v (%s)", names(by.Rows), by.Party)
		}
		if strings.Join(names(to.Rows), ", ") != "decision "+d+", question "+q || to.Party != "impl-1" {
			t.Fatalf("what is owed to impl-1: %v", names(to.Rows))
		}
		if to.Rows[0].OwedBy != apitest.LeadHandle || to.Rows[1].OwedBy != "role:owner" {
			t.Fatalf("owed by: %q and %q", to.Rows[0].OwedBy, to.Rows[1].OwedBy)
		}
		role := owed(t, w.lead, url.Values{"party": {"role:owner"}})
		if strings.Join(names(role.Rows), ", ") != "question "+q {
			t.Fatalf("role owner owes %v", names(role.Rows))
		}
		w.answer(w.lead, d)
		if by := owed(t, w.lead, url.Values{"section": {"decide"}}); by.Total != 0 {
			t.Fatalf("after the answer lead owes %v", names(by.Rows))
		}
		if to := owed(t, w.impl, url.Values{"dir": {"to"}}); strings.Join(names(to.Rows), ", ") != "question "+q {
			t.Fatalf("after the answer impl-1 is owed %v", names(to.Rows))
		}
		// An actor no one has is unknown.
		w.impl.CallQuery("owed.list", nil, url.Values{"party": {"actor:nobody"}}, nil).WantProblem(t, http.StatusNotFound, "not_found")
	})
}

// TestCheckAcknowledged: answers by an agent lead is responsible for are
// Check rows, counted until acknowledged; read_marker.set moves Check's
// marker to the last row shown, and the rows past it stay (seven rows, five
// acknowledged, two remain). The marker never moves back. Guard
// check_marker.
func TestCheckAcknowledged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for range 7 {
			d := w.raise(w.lead, apitest.PA, "impl-1", nil)
			w.Clock.Advance(time.Second)
			w.answer(w.impl, d)
		}
		out := needs(t, w.lead, nil)
		check := section(t, out, api.SectionCheck)
		if out.Counts.Check != 7 || len(check.Checks) != 5 || check.More != 2 {
			t.Fatalf("Check: count %d, %d shown, %d more; want 7, 5 and 2", out.Counts.Check, len(check.Checks), check.More)
		}
		for _, r := range check.Checks {
			if r.Source != "agent_answer" || r.Actor != "impl-1" || r.Workspace != apitest.PA || !strings.HasPrefix(r.Object, "PA-D") {
				t.Fatalf("a Check row: %+v", r)
			}
		}
		last := check.Checks[4]
		var set api.ReadMarkerSetOut
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": last.At, "id": last.ID}).WantStatus(t, http.StatusOK).JSON(t, &set)
		if !set.Moved || set.ID != last.ID {
			t.Fatalf("read_marker.set: %+v", set)
		}
		out = needs(t, w.lead, nil)
		if out.Counts.Check != 2 || out.Counts.Total != out.Counts.Check {
			t.Fatalf("after acknowledging five, Check counts %d (total %d); want 2", out.Counts.Check, out.Counts.Total)
		}
		// Back to the first row: the marker stays.
		first := check.Checks[0]
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": first.At, "id": first.ID}).WantStatus(t, http.StatusOK).JSON(t, &set)
		if set.Moved || set.ID != last.ID {
			t.Fatalf("read_marker.set moved back: %+v", set)
		}
		if got := needs(t, w.lead, nil).Counts.Check; got != 2 {
			t.Fatalf("after a move back, Check counts %d", got)
		}
		// Only a web session moves a marker.
		w.impl.Call("read_marker.set", nil, body{"scope": "check", "at": last.At, "id": last.ID}).WantStatus(t, http.StatusForbidden)
	})
}

// TestFyiSinceMarker: lead's decisions gone moot are FYI rows, never
// counted; read_marker.set's fyi marker dismisses those it reaches in its
// workspace. Guard fyi_marker.
func TestFyiSinceMarker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var keys []string
		for i := range 2 {
			key := w.ticket(apitest.PA, fmt.Sprintf("Checkout flow %d", i))
			w.move(w.lead, key, "ready", nil)
			w.raise(w.lead, apitest.PA, "impl-1", nil, key)
			keys = append(keys, key)
		}
		for _, key := range keys {
			w.move(w.lead, key, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed after all."}})
		}
		out := needs(t, w.lead, nil)
		fyi := section(t, out, api.SectionFYI)
		if out.Counts.FYI != 2 || len(fyi.Checks) != 2 || out.Counts.Total != 0 {
			t.Fatalf("FYI: count %d, rows %+v, total %d; want 2 moot rows, not counted", out.Counts.FYI, fyi.Checks, out.Counts.Total)
		}
		for _, r := range fyi.Checks {
			if r.Source != "moot" {
				t.Fatalf("an FYI row: %+v", r)
			}
		}
		var seq int64
		fmt.Sscanf(fyi.Checks[0].ID, "e%d.%d", new(int64), &seq)
		w.lead.Call("read_marker.set", nil, body{"scope": "fyi", "workspace": apitest.PA, "seq": seq}).WantStatus(t, http.StatusOK)
		if out := needs(t, w.lead, nil); out.Counts.FYI != 1 {
			t.Fatalf("after dismissing one, FYI counts %d", out.Counts.FYI)
		}
	})
}

// TestCheckScopedToMembership: an agent in PA and PB answers a decision in
// each; its responsible person, pat, is in PA alone. pat's Check shows PA's
// row whole and counts PB's with no key and no words (P-03). Guard
// check_scope.
func TestCheckScopedToMembership(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		ctx := context.Background()
		for _, x := range []struct{ table, id string }{{"connection", w.impl.ConnectionID}, {"session", w.impl.SessionID}} {
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE "+x.table+" SET responsible_human = ? WHERE id = ?", w.ActorID("dev-1"), x.id); err != nil {
				t.Fatal(err)
			}
		}
		pa := w.raise(w.lead, apitest.PA, "impl-1", nil)
		pb := w.raise(w.lead, apitest.PB, "impl-1", nil)
		w.answer(w.impl, pa)
		w.answer(w.impl, pb)
		out := needs(t, dev, nil)
		check := section(t, out, api.SectionCheck)
		if out.Counts.Check != 2 || check.Elsewhere != 1 || len(check.Checks) != 2 {
			t.Fatalf("dev-1's Check: count %d, elsewhere %d, rows %+v", out.Counts.Check, check.Elsewhere, check.Checks)
		}
		var shown, hidden int
		for _, r := range check.Checks {
			switch {
			case r.Object == pa && r.Workspace == apitest.PA && r.What != "":
				shown++
			case r.Object == "" && r.Workspace == "" && r.What == "" && r.Actor == "":
				hidden++
			default:
				t.Fatalf("a Check row of dev-1's: %+v", r)
			}
		}
		if shown != 1 || hidden != 1 {
			t.Fatalf("dev-1's Check: %d shown, %d with no key; want 1 and 1", shown, hidden)
		}
	})
}

// TestCheckSources: each source of Check reaches the person it concerns.
// An agent lead is responsible for is refused a human-only move: one row a
// day for that agent and code, with its count, naming no address,
// credential or connection (guard check_security). A grant lead made is
// used: a row naming its grantee (guard check_grants). Its agent's answer
// is a row lead may reclassify (guard check_decision). A row on a
// decision's answer or default says what was chosen, its option and label,
// and an answer who gave it, so lead need not open it (guard
// check_answer; 2c's review round 1, S4).
func TestCheckSources(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA) // the review FYI counts is asked by the rule (R302)
		key := w.awaitingApproval(apitest.PA, "Receipt shows the gift card total")
		for range 2 {
			var g api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			w.impl.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": g.Ticket.Version, "to": "approved"}).
				WantStatus(t, http.StatusForbidden)
		}
		// A person-only read of the agent's own connection.
		w.impl.Call("connection.get", apitest.P{"handle": "impl-1", "id": w.impl.ConnectionID}, nil).WantProblem(t, http.StatusForbidden, "human_only")
		w.RunJob(t, "secevent.flush")

		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		on := true
		c := cfg.Config
		c.ProvisioningGrants = &on
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": c}).WantStatus(t, http.StatusOK)
		grantee := w.Agent("coord-2", "box-g", "coordinator", apitest.WithScopes("read", "write", "provision"))
		var grant api.GrantCreateOut
		w.lead.Call("grant.create", nil, body{"grantee": "coord-2", "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
			"roles": []string{"implementer"}, "max_count": 2, "expires_in_days": 1, "new_agents": true}).WantStatus(t, http.StatusCreated).JSON(t, &grant)
		grantee.Call("provision.member_add", nil, body{"idempotency_key": "PA:check:grant", "grant": grant.Grant.ID, "agent": "made-1",
			"new_agent": true, "workspace": apitest.PA, "roles": []string{"implementer"}}).WantStatus(t, http.StatusCreated)

		d := w.raise(w.lead, apitest.PA, "impl-1", nil)
		w.answer(w.impl, d)
		// A decision lead raised to impl-1 takes its default, B, once its deadline passes.
		def := w.raise(w.lead, apitest.PA, "impl-1", body{"default": body{"option": "B", "deadline": w.Clock.NowMs() + (4 * time.Hour).Milliseconds(), "on_deadline": "apply_default"}})
		w.Clock.Advance(4*time.Hour + time.Second)
		w.RunJob(t, "decision.deadline")

		bySource := map[string]api.CheckRow{}
		refused := map[string]api.CheckRow{}
		out := needs(t, w.lead, url.Values{"section": {api.SectionCheck}})
		checks := section(t, out, api.SectionCheck).Checks
		for _, r := range checks {
			bySource[r.Source] = r
			if r.Source == "human_only_refused" {
				refused[r.Operation] = r
			}
		}
		// Each refused operation is its row, naming its object when it is
		// in one of lead's workspaces, never an address, credential or
		// connection id.
		if r, ok := refused["ticket.transition"]; !ok || r.Actor != "impl-1" || r.Code != "human_only" || r.Count != 2 ||
			r.Workspace != apitest.PA || r.Ticket != key || r.Object != "" || strings.Contains(r.What, "10.") || strings.Contains(r.ID, w.impl.CredentialID) {
			t.Errorf("the refused human-only moves: %+v (all: %+v)", r, checks)
		}
		if r, ok := refused["connection.get"]; !ok || r.Actor != "impl-1" || r.Count != 1 || r.Workspace != "" || r.Ticket != "" || r.Object != "" ||
			strings.Contains(r.What, w.impl.ConnectionID) || strings.Contains(r.ID, w.impl.ConnectionID) || strings.Contains(r.ID, w.impl.CredentialID) {
			t.Errorf("the refused connection read: %+v (all: %+v)", r, checks)
		}
		// read_marker.set takes each refused row's id, at most 64 characters.
		for _, r := range refused {
			w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": r.At, "id": r.ID}).WantStatus(t, http.StatusOK)
		}
		// To a person in none of the ticket's workspaces, the row leaves
		// the ticket out, its id too.
		elsewhere, err := secevent.Check(context.Background(), w.Store().R, w.ActorID(apitest.LeadHandle), []int64{w.WS(apitest.PB)}, api.CheckCursor{})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range elsewhere {
			if r.Operation == "ticket.transition" && (r.Ticket != "" || r.Workspace != "" || strings.Contains(r.ID, key) || strings.Contains(r.What, key)) {
				t.Errorf("the move, read outside PA: %+v", r)
			}
		}
		if r, ok := bySource["grant_used"]; !ok || r.Actor != "coord-2" || r.Workspace != apitest.PA || r.Object != grant.Grant.ID {
			t.Errorf("the grant's use: %+v", r)
		}
		if r, ok := bySource["agent_answer"]; !ok || r.Object != d || r.Actor != "impl-1" || r.Option != "A" || r.Answer != "Discount first" {
			t.Errorf("the agent's answer: %+v", r)
		}
		if r, ok := bySource["default_applied"]; !ok || r.Object != def || r.Option != "B" || r.Answer != "Gift card first" || r.Actor != "" {
			t.Errorf("the default applied: %+v", r)
		}
		if out.Counts.Check != len(checks) {
			t.Errorf("Check counts %d, rows %d", out.Counts.Check, len(checks))
		}
		// FYI's one row is pat's review on lead's ticket, which
		// awaitingApproval asks before the move (R226): a reply on a ticket
		// lead filed (R241).
		pinCounts(t, w.lead, "{Total:2 Decide:0 Ratify:0 Approve:1 Answer:0 Unblock:0 Review:0 Check:1 FYI:1 Asked:0 Finished:0 Answers:0 Requests:0}")
	})
}

// TestCheckDecisionAskedOfSeveral: an agent's answer to a decision asked of
// it and of pat is a row of pat's, and a ratification that stood is one of
// the person who gave it, though neither raised the decision.
func TestCheckDecisionAskedOfSeveral(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		d := w.raise(w.lead, apitest.PA, "impl-1", nil)
		w.answer(w.impl, d)
		w.exec(`UPDATE decision SET addressees = '["impl-1","pat"]', ratified_by = 'pat' WHERE id = ?`, w.decisionID(d))
		w.event(apitest.PA, "ratification.stood", "decision", w.decisionID(d), w.Clock.NowMs(), body{"key": d})
		got := map[string]string{}
		out := needs(t, w.pat, nil)
		for _, s := range out.Sections {
			for _, r := range s.Checks {
				got[r.Source] = r.Object + " " + r.Answer
			}
		}
		if got["answered_for_you"] != d+" Discount first" || got["stood"] != d+" " {
			t.Errorf("pat's rows on %s: %v", d, got)
		}
	})
}

// TestNeedsSectionPages: section= pages one section after its cursor, its
// more counting the rows past the page.
func TestNeedsSectionPages(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var want []string
		for range 7 {
			want = append(want, "decision "+w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil))
			w.Clock.Advance(time.Second)
		}
		var got []string
		cursor := ""
		for page := 0; ; page++ {
			q := url.Values{"section": {api.SectionDecide}, "limit": {"3"}}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			s := section(t, needs(t, w.lead, q), api.SectionDecide)
			got = append(got, names(s.Rows)...)
			if s.Count != 7 || s.More != 7-len(got) {
				t.Fatalf("page %d: count %d, more %d after %d rows", page, s.Count, s.More, len(got))
			}
			if s.NextCursor == "" {
				break
			}
			cursor = s.NextCursor
		}
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Fatalf("the pages hold %v; want %v", got, want)
		}
	})
}

// requireBuilt skips a whole test, before its engines' subtests, when the
// server binds none of ops' handlers in this build.
func requireBuilt(t *testing.T, ops ...string) {
	t.Helper()
	w := apitest.New(t, store.SQLite)
	for _, op := range ops {
		if !w.Built(op) {
			t.Skipf("%s is not bound in this build", op)
		}
	}
}

// TestOwedWaitsByAndTo: a person, a role and an agent each hold the same
// wait in opposite owed lists: impl-1's wait on pat is in pat's by and
// impl-1's to; its wait on role reviewer in the role's by, rev-1's
// Unblock, and impl-1's to; once each closes, neither list holds it.
// Guard owed_lists.
func TestOwedWaitsByAndTo(t *testing.T) {
	requireBuilt(t, "wait.add", "wait.close")
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.Agent("rev-1", "box-r", "reviewer")
		key := w.ticket(apitest.PA, "Receipt shows the gift card total")
		add := func(kind, target string) string {
			var out api.WaitAddOut
			w.impl.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("wait"), "kind": kind, "target": target,
				"reason": "Needed before the move."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Wait.ID
		}
		holds := func(c *apitest.Client, q url.Values, id string) bool {
			for _, r := range owed(t, c, q).Rows {
				for _, x := range r.Waits {
					if x == id {
						return true
					}
				}
			}
			return false
		}
		onPat, onRole := add("actor", "pat"), add("role", "reviewer")
		for _, c := range []struct {
			name string
			c    *apitest.Client
			q    url.Values
			id   string
		}{
			{"pat's by", w.pat, url.Values{"dir": {"by"}}, onPat},
			{"impl-1's to, pat's", w.impl, url.Values{"dir": {"to"}}, onPat},
			{"role reviewer's by", w.lead, url.Values{"party": {"role:reviewer"}}, onRole},
			{"rev-1's by", rev, url.Values{"dir": {"by"}}, onRole},
			{"impl-1's to, the role's", w.impl, url.Values{"dir": {"to"}}, onRole},
		} {
			if !holds(c.c, c.q, c.id) {
				t.Errorf("%s does not hold %s", c.name, c.id)
			}
		}
		if holds(w.impl, url.Values{"dir": {"by"}}, onPat) || holds(w.pat, url.Values{"dir": {"to"}}, onPat) {
			t.Error("a wait is in the wrong list")
		}
		for _, x := range []struct {
			c  *apitest.Client
			id string
		}{{w.pat, onPat}, {rev, onRole}} {
			var g api.WaitGetOut
			w.lead.Call("wait.get", apitest.P{"key": key, "id": x.id}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			x.c.Call("wait.close", apitest.P{"key": key, "id": x.id}, body{"idempotency_key": w.key("close"), "expected_version": g.Wait.Version,
				"reason": "Done."}).WantStatus(t, http.StatusOK)
		}
		if holds(w.pat, url.Values{"dir": {"by"}}, onPat) || holds(w.impl, url.Values{"dir": {"to"}}, onPat) ||
			holds(rev, url.Values{"dir": {"by"}}, onRole) || holds(w.impl, url.Values{"dir": {"to"}}, onRole) {
			t.Error("a closed wait is still owed")
		}
	})
}

// TestItemsAcrossTickets: lead's items on three tickets are three Unblock
// rows, two on one ticket one row counted once ("2 items"); an item ticked
// done leaves the list. Guard owed_items.
func TestItemsAcrossTickets(t *testing.T) {
	requireBuilt(t, "item.add", "item.update")
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var keys []string
		var first string
		for i := range 3 {
			key := w.ticket(apitest.PA, fmt.Sprintf("Checkout case %d", i))
			keys = append(keys, key)
			for j := range 1 + i%2 {
				var out api.ItemAddOut
				w.impl.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": w.key("item"), "text": fmt.Sprintf("Check case %d.%d", i, j),
					"owner": apitest.LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &out)
				if first == "" {
					first = out.Item.ID
				}
			}
		}
		out := needs(t, w.lead, url.Values{"section": {api.SectionUnblock}})
		s := section(t, out, api.SectionUnblock)
		var got []string
		for i, r := range s.Rows {
			if r.Kind == "items" {
				got = append(got, fmt.Sprintf("%s:%d", r.Ticket, r.Count))
				// Each row names its ticket's title, as needs.html draws it.
				if want := fmt.Sprintf("Checkout case %d", i); r.Title != want {
					t.Errorf("the items row of %s names %q; want %q", r.Ticket, r.Title, want)
				}
			}
		}
		want := keys[0] + ":1, " + keys[1] + ":2, " + keys[2] + ":1"
		if strings.Join(got, ", ") != want || out.Counts.Unblock != 3 {
			t.Fatalf("lead's Unblock: %v (count %d); want %s, counted 3", got, out.Counts.Unblock, want)
		}
		var g api.ItemGetOut
		w.lead.Call("item.get", apitest.P{"key": keys[0], "id": first}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		w.lead.Call("item.update", apitest.P{"key": keys[0], "id": first}, body{"expected_version": g.Item.Version, "state": "done"}).
			WantStatus(t, http.StatusOK)
		if n := needs(t, w.lead, nil).Counts.Unblock; n != 2 {
			t.Fatalf("after ticking %s, Unblock counts %d; want 2", first, n)
		}
	})
}

// TestFyiWaitsSatisfied: every wait that ends satisfied on a ticket pat is
// assigned reaches pat's FYI once, however it ends: an actor wait its party
// closes by hand (wait.closed) and a ticket wait its target's close
// satisfies (wait.satisfied). A withdrawn wait does not. Guard
// fyi_wait_closed.
func TestFyiWaitsSatisfied(t *testing.T) {
	requireBuilt(t, "wait.add", "wait.close", "wait.withdraw")
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.Agent("rev-1", "box-r", "reviewer")
		var created api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("PA:ticket"), "title": "Receipt shows the gift card total",
			"summary": body{"goal": "The total is right."}, "assignees": []string{"pat"}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		key := created.Ticket.Key
		target := w.ticket(apitest.PA, "Gift card balance on the account page")
		add := func(b body) string {
			b["idempotency_key"] = w.key("wait")
			b["reason"] = "Needed before the move."
			var out api.WaitAddOut
			w.impl.Call("wait.add", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Wait.ID
		}
		version := func(id string) int64 {
			var g api.WaitGetOut
			w.lead.Call("wait.get", apitest.P{"key": key, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return g.Wait.Version
		}
		onRev := add(body{"kind": "actor", "target": "rev-1"})
		onTarget := add(body{"kind": "ticket", "target": target})
		gone := add(body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "deployed", "status": "success"}})
		rev.Call("wait.close", apitest.P{"key": key, "id": onRev}, body{"idempotency_key": w.key("close"), "expected_version": version(onRev),
			"reason": "Confirmed."}).WantStatus(t, http.StatusOK)
		w.move(w.lead, target, "ready", nil)
		w.move(w.lead, target, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed after all."}})
		w.impl.Call("wait.withdraw", apitest.P{"key": key, "id": gone}, body{"idempotency_key": w.key("withdraw"), "reason": "Added by mistake."}).
			WantStatus(t, http.StatusOK)
		seen := map[string]int{}
		// Each row names what the wait waited on, as needs.html draws it.
		targets := map[string]string{onRev: "rev-1", onTarget: target}
		for _, r := range section(t, needs(t, w.pat, nil), api.SectionFYI).Checks {
			if r.Source == "wait_satisfied" {
				if r.Ticket != key || r.Target != targets[r.Object] {
					t.Errorf("a satisfied wait's row names %s and %q; want %s and %q", r.Ticket, r.Target, key, targets[r.Object])
				}
				seen[r.Object]++
			}
		}
		if seen[onRev] != 1 || seen[onTarget] != 1 || len(seen) != 2 {
			t.Fatalf("pat's FYI holds %v; want the wait rev-1 closed (%s) and the one PA's close satisfied (%s), once each, and not the withdrawn %s",
				seen, onRev, onTarget, gone)
		}
		pinCounts(t, w.pat, "{Total:0 Decide:0 Ratify:0 Approve:0 Answer:0 Unblock:0 Review:0 Check:0 FYI:2 Asked:0 Finished:0 Answers:0 Requests:0}")
	})
}

// TestTicketMarkerKeyNamesItsWorkspace (R251): a ticket marker whose key
// has another workspace's prefix answers not_found, as an unknown key does.
func TestTicketMarkerKeyNamesItsWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, key := range []string{"PB-1", "PA-999"} {
			w.lead.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": key, "seq": 0}).
				WantProblem(t, http.StatusNotFound, "not_found")
		}
	})
}

// TestFyiHandoff: coord-1's hand-off on a ticket lead filed, with no body,
// gives lead an FYI row that says what the hand-off says: where the work
// stopped, then the next steps, on one line (BAT-105).
func TestFyiHandoff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(apitest.PA, "A print view for invoices")
		w.Advance(time.Minute)
		w.coord.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("handoff"), "type": "handoff",
			"fields": body{"stopped_at": "F3 fixed at 9c41e7a;\nCI green", "next": []any{"Reviewer re-checks F3", "Merge"}}}).
			WantStatus(t, http.StatusCreated)
		got := needs(t, w.lead, nil)
		fyi := section(t, got, api.SectionFYI).Checks
		if len(fyi) != 1 || fyi[0].Source != api.CheckReply || fyi[0].EntryType != api.EntryHandoff {
			t.Fatalf("FYI after coord-1's hand-off: %+v; want one reply row, the hand-off", fyi)
		}
		if want := "F3 fixed at 9c41e7a; CI green. Next: Reviewer re-checks F3; Merge."; fyi[0].What != want {
			t.Fatalf("the hand-off's FYI words %q; want %q", fyi[0].What, want)
		}
		// A hand-off that mentions pat gives pat's mention row the same words.
		w.Advance(time.Minute)
		w.coord.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("handoff-pat"), "type": "handoff",
			"body": "@pat, over to you.", "fields": body{"stopped_at": "Layout B built", "next": []any{"Check it on A4"}}}).
			WantStatus(t, http.StatusCreated)
		fyi = section(t, needs(t, w.pat, nil), api.SectionFYI).Checks
		if len(fyi) != 1 || fyi[0].Source != api.CheckMention || fyi[0].What != "Layout B built. Next: Check it on A4." {
			t.Fatalf("pat's FYI after coord-1's hand-off mentions pat: %+v; want one mention row, \"Layout B built. Next: Check it on A4.\"", fyi)
		}
		// A last step that asks or exclaims keeps its own mark, with no full
		// stop added; a step with no words is left out, and the clause with
		// it when no step has any.
		for _, c := range []struct {
			title, stopped string
			next           []any
			want           string
		}{
			{"A print view for receipts", "Layout C built", []any{"Merge", "Should it print on A5?"}, "Layout C built. Next: Merge; Should it print on A5?"},
			{"A print view for refunds", "Layout D built", []any{".", "Ship it!"}, "Layout D built. Next: Ship it!"},
			{"A print view for credit notes", "Layout E built", []any{"."}, "Layout E built."},
		} {
			w.Advance(time.Minute)
			key := w.ticket(apitest.PA, c.title)
			w.coord.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("handoff-" + key), "type": "handoff",
				"fields": body{"stopped_at": c.stopped, "next": c.next}}).WantStatus(t, http.StatusCreated)
			var what []string
			for _, r := range section(t, needs(t, w.lead, nil), api.SectionFYI).Checks {
				if r.Ticket == key {
					what = append(what, r.What)
				}
			}
			if len(what) != 1 || what[0] != c.want {
				t.Errorf("the FYI words of %s's hand-off: %q; want %q", key, what, c.want)
			}
		}
	})
}

// TestYouAskedReopenMarkerForward (R306; reopen_answer_aside): the asker's
// reopen moves the question marker forward only, so a newer reply the
// asker set aside before accepting an older one stays aside.
func TestYouAskedReopenMarkerForward(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		q := w.ask(w.lead, key, "impl-1")
		var n [2]api.EntryAppendOut
		for i := range n {
			w.Advance(time.Minute)
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(fmt.Sprint(key, ":reply", i)), "type": "note",
				"body": "Refunds are rows with a negative total."}).WantStatus(t, http.StatusCreated).JSON(t, &n[i])
		}
		if _, rows := youAsked(t, w.lead); len(rows) != 1 || rows[0].Answer == nil || rows[0].Answer.Entry != n[1].Entry.ID {
			t.Fatalf("You asked %+v; want the newer reply, %s", rows, n[1].Entry.ID)
		} else {
			w.lead.Call("read_marker.set", nil, body{"scope": "question", "workspace": apitest.PA, "entry": q, "at": rows[0].Answer.At}).WantStatus(t, http.StatusOK)
		}
		for _, b := range []body{{"state": "answered", "answer": n[0].Entry.ID}, {"state": "open"}} {
			var e api.EntryGetOut
			w.lead.Call("entry.get", apitest.P{"key": key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
			b["expected_version"] = e.Entry.Version
			w.lead.Call("entry.set_state", apitest.P{"key": key, "id": q}, b).WantStatus(t, http.StatusOK)
		}
		if _, rows := youAsked(t, w.lead); len(rows) != 1 || rows[0].Answer != nil {
			t.Errorf("after the reopen: You asked %+v; want the question open with no reply, the newer one still set aside", rows)
		}
	})
}
