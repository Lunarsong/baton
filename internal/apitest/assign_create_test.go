package apitest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/assign"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

type am = map[string]any

// autoWorld is automatic assignment's world through the real operations:
// lead, impl-1 and impl-2 (implementers), five unrelated tickets, three
// gift-card tickets impl-2 worked on (impl-1 handed off on the first) and
// an export ticket impl-1 worked on.
type autoWorld struct {
	*apitest.World
	t                  *testing.T
	lead, impl1, impl2 *apitest.Client
	gifts              []string
	n                  int
}

var giftDraft = am{"title": "Gift card balance is stale after a refund", "summary": am{"goal": "The balance is right after a refund."},
	"signals": am{"paths": []string{"giftcards/balance.go"}}, "type": "task"}

func newAutoWorld(t *testing.T, engine store.Engine) *autoWorld {
	t.Helper()
	w := apitest.New(t, engine)
	a := &autoWorld{World: w, t: t, lead: w.Lead()}
	a.impl1 = w.Agent("impl-1", "host-1", "implementer")
	a.impl2 = w.Agent("impl-2", "host-2", "implementer")
	for _, f := range [][2]string{{"Shipping label prints twice", "shipping/label.go"}, {"Discount code rejected at checkout", "discounts/codes.go"},
		{"Password reset mail never arrives", "accounts/reset.go"}, {"Receipt footer shows the wrong address", "receipts/footer.go"}} {
		a.file(f[0], f[1])
	}
	for i, title := range []string{"Gift card balance is stale after a refund", "Gift card balance shows the old amount after a refund",
		"Refunded gift card keeps its stale balance"} {
		k := a.file(title, "giftcards/balance.go")
		a.gifts = append(a.gifts, k)
		a.worked(a.impl2, k)
		if i == 0 {
			a.impl1.Call("entry.append", apitest.P{"key": k}, am{"idempotency_key": "h1-" + k, "type": "handoff",
				"fields": am{"stopped_at": "Looked at the cache; handed to impl-2."}}).WantStatus(t, http.StatusCreated)
		}
	}
	a.worked(a.impl1, a.file("Export columns in the wrong order", "exports/orders.go"))
	return a
}

func (a *autoWorld) file(title, path string) string {
	a.t.Helper()
	var out api.TicketCreateOut
	a.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, am{"title": title, "type": "task", "summary": am{"goal": "It works again."},
		"signals": am{"paths": []string{path}}}).WantStatus(a.t, http.StatusCreated).JSON(a.t, &out)
	return out.Ticket.Key
}

// worked is c's work on k: a claim, a hand-off and the claim released.
func (a *autoWorld) worked(c *apitest.Client, k string) {
	a.t.Helper()
	c.Call("claim.take", apitest.P{"key": k}, am{}).WantSuccess(a.t)
	c.Call("entry.append", apitest.P{"key": k}, am{"idempotency_key": "h-" + k, "type": "handoff",
		"fields": am{"stopped_at": "Done here; checks green."}}).WantStatus(a.t, http.StatusCreated)
	c.Call("claim.release", apitest.P{"key": k}, am{}).WantSuccess(a.t)
}

// auto files body with assign auto as c, under its own idempotency key
// unless body names one.
func (a *autoWorld) auto(c *apitest.Client, body am) *apitest.Response {
	a.t.Helper()
	b := am{"assign": "auto"}
	for k, v := range body {
		b[k] = v
	}
	if _, ok := b["idempotency_key"]; !ok {
		a.n++
		b["idempotency_key"] = "auto-" + string(rune('a'+a.n))
	}
	return c.Call("ticket.create", apitest.P{"ws": apitest.PA}, b)
}

func (a *autoWorld) created(c *apitest.Client, body am) api.TicketCreateOut {
	a.t.Helper()
	var out api.TicketCreateOut
	a.auto(c, body).WantStatus(a.t, http.StatusCreated).JSON(a.t, &out)
	return out
}

func (a *autoWorld) view(key string) api.TicketView {
	a.t.Helper()
	var out api.TicketGetOut
	r := a.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(a.t, http.StatusOK)
	r.JSON(a.t, &out)
	if out.Ticket.AutoAssigned != nil {
		if b, _ := json.Marshal(out.Ticket.AutoAssigned); len(b) > api.AutoAssignedMax {
			a.t.Fatalf("%s's auto_assigned is %d bytes, over %d", key, len(b), api.AutoAssignedMax)
		}
	}
	return out.Ticket
}

// payload is the event at seq's payload.
func (a *autoWorld) payload(seq int64, v any) {
	a.t.Helper()
	var raw string
	if err := a.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND seq = ?",
		a.WS(apitest.PA), seq).Scan(&raw); err != nil {
		a.t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		a.t.Fatal(err)
	}
}

func same(a, b *api.AssignedView) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// TestAssignCreate: assign auto on ticket.create through the real
// operations. A sure pick assigns the agent, files the ticket in Ready and
// keeps the pick, which ticket.get and ticket.created carry; each no-fit
// files it in Ready unassigned and names its real cause (no_history,
// not_sure with best, busy with open, no_agent with away); a retry
// replays the first reply although the pick is now busy.
func TestAssignCreate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		check := func(out api.TicketCreateOut, reason, detail, to, best string) {
			t.Helper()
			v := out.Assigned
			if v == nil || v.Reason != reason || v.Detail != detail || v.To != to || v.Best != best || v.Sure != (to != "") {
				t.Fatalf("%s: assigned %+v; want reason %s/%s, to %q, best %q", out.Ticket.Key, v, reason, detail, to, best)
			}
			tv := a.view(out.Ticket.Key)
			want := []string{}
			if to != "" {
				want = []string{to}
			}
			if tv.State != "ready" || len(tv.Assignees) != len(want) || (to != "" && tv.Assignees[0] != to) || !same(tv.AutoAssigned, v) {
				t.Fatalf("%s: state %s, assignees %v, auto_assigned %+v; want ready, %v, %+v", out.Ticket.Key, tv.State, tv.Assignees, tv.AutoAssigned, want, v)
			}
		}

		check(a.created(a.lead, am{"title": "Password reset mail never arrives", "summary": am{"goal": "Mail arrives."},
			"signals": am{"paths": []string{"accounts/reset.go"}}}), api.AssignNoHistory, "unworked", "", "")
		check(a.created(a.lead, am{"title": "Export columns in the wrong order", "summary": am{"goal": "Columns in order."},
			"signals": am{"paths": []string{"exports/orders.go"}}}), api.AssignNotSure, "", "", "impl-1")

		first := am{"idempotency_key": "gift-first"}
		for k, v := range giftDraft {
			first[k] = v
		}
		r1 := a.auto(a.lead, first).WantStatus(t, http.StatusCreated)
		var out api.TicketCreateOut
		r1.JSON(t, &out)
		check(out, api.AssignSimilar, "", "impl-2", "")
		if v := out.Assigned; v.N < 2 || len(v.Tickets) == 0 || !contains(a.gifts, v.Tickets[0]) {
			t.Fatalf("the pick's evidence: %+v; want impl-2's gift tickets", v)
		}
		var created struct {
			Auto *api.AssignedView `json:"auto"`
		}
		a.payload(out.EventSeq, &created)
		if !same(created.Auto, out.Assigned) {
			t.Fatalf("ticket.created's auto: %+v; want %+v", created.Auto, out.Assigned)
		}

		// Four more sure picks give impl-2 five open tickets: the next is
		// busy, and names it.
		for range 4 {
			check(a.created(a.lead, giftDraft), api.AssignSimilar, "", "impl-2", "")
		}
		check(a.created(a.lead, giftDraft), api.AssignBusy, api.AssignDetailOpen, "", "impl-2")

		// A retry replays the first reply, the pick whole, though impl-2
		// is busy now.
		var again api.TicketCreateOut
		a.auto(a.lead, first).WantSuccess(t).JSON(t, &again)
		if again.Ticket != out.Ticket || !same(again.Assigned, out.Assigned) {
			t.Fatalf("the retry: %+v, assigned %+v; want %+v, assigned %+v", again.Ticket, again.Assigned, out.Ticket, out.Assigned)
		}

		// A week on, nobody has started a session: away.
		a.Advance(8 * 24 * time.Hour)
		check(a.created(a.lead, giftDraft), api.AssignNoAgent, api.AssignDetailAway, "", "impl-2")
	})
}

// TestAssignCreateNotFedByItself: an automatic pick nobody has acted on is
// no evidence for the next pick. Guard: assign_self_feed.
func TestAssignCreateNotFedByItself(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		suggest := func() api.AssignedView {
			var out api.AssigneeSuggestOut
			a.lead.Call("assignee.suggest", apitest.P{"ws": apitest.PA}, am{"text": "Gift card balance is stale after a refund",
				"paths": []string{"giftcards/balance.go"}, "type": "task"}).WantSuccess(t).JSON(t, &out)
			return out.AssignedView
		}
		before := suggest()
		out := a.created(a.lead, giftDraft)
		if out.Assigned == nil || out.Assigned.To != "impl-2" {
			t.Fatalf("the pick: %+v; want impl-2", out.Assigned)
		}
		if after := suggest(); after.N != before.N || contains(after.Tickets, out.Ticket.Key) {
			t.Fatalf("after an untouched pick of %s: %+v; want the evidence of before, %+v", out.Ticket.Key, after, before)
		}
	})
}

// recheckAssigner disables impl-2 after Prepare ranked and judged, before
// the lock: the pick Prepare saw is no longer eligible under it.
type recheckAssigner struct {
	assign.Assigner
	w *apitest.World
}

func (r recheckAssigner) Prepare(p *core.Pre, in *api.TicketCreateIn) (any, error) {
	out, err := r.Assigner.Prepare(p, in)
	if _, e := r.w.Store().W.ExecContext(context.Background(), "UPDATE actor SET disabled_at = ? WHERE handle = ?", p.Now, "impl-2"); e != nil {
		r.w.T.Fatal(e)
	}
	return out, err
}

// TestAssignCreateRecheck: a pick that is no longer eligible under the
// lock is not applied. Guard: assign_recheck.
func TestAssignCreateRecheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		ticket.UseAssigner(recheckAssigner{w: a.World})
		t.Cleanup(func() { ticket.UseAssigner(assign.Assigner{}) })
		out := a.created(a.lead, giftDraft)
		if v := out.Assigned; v == nil || v.Sure || v.To != "" {
			t.Fatalf("impl-2 disabled before the lock: assigned %+v; want no pick", v)
		}
		if tv := a.view(out.Ticket.Key); len(tv.Assignees) != 0 {
			t.Fatalf("assignees %v; want none", tv.Assignees)
		}
	})
}

// TestAssignCreateAlone: assign auto with named assignees is 400. Guard:
// assign_alone.
func TestAssignCreateAlone(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	var p problem.Problem
	a.auto(a.lead, am{"title": "Gift card balance", "assignees": []string{"impl-1"}}).WantStatus(t, http.StatusBadRequest).JSON(t, &p)
	if p.Code != problem.CodeValidationFailed || p.Field != "assign" {
		t.Fatalf("assign auto with assignees: %+v; want validation_failed on assign", p)
	}
}

// TestAssignCreateHumanOnly: where human_only_fields keeps assignees for
// people, an agent's assign auto picks nobody (human_only). Guard:
// assign_human_only.
func TestAssignCreateHumanOnly(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	var cfg api.ConfigGetOut
	a.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	cfg.Config.HumanOnlyFields = append(cfg.Config.HumanOnlyFields, "assignees")
	a.lead.Call("config.change", apitest.P{"ws": apitest.PA}, am{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
	out := a.created(a.impl1, am{"title": "Gift card total rounds down after a partial refund", "summary": am{"goal": "Totals round right."},
		"signals": am{"paths": []string{"giftcards/balance.go"}}})
	if v := out.Assigned; v == nil || v.Reason != api.AssignHumanOnly || v.To != "" {
		t.Fatalf("an agent's assign auto under human_only_fields: %+v; want human_only", v)
	}
	if tv := a.view(out.Ticket.Key); len(tv.Assignees) != 0 || tv.AutoAssigned == nil || tv.AutoAssigned.Reason != api.AssignHumanOnly {
		t.Fatalf("assignees %v, auto_assigned %+v; want none, human_only", tv.Assignees, tv.AutoAssigned)
	}
}

// TestAssignCreateReady: assign auto files in the first ready state when
// its required fields are met (Basic's ready needs summary.goal), else in
// the initial state with auto_not_ready. Guard: assign_ready.
func TestAssignCreateReady(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		out := a.created(a.lead, giftDraft)
		if tv := a.view(out.Ticket.Key); tv.State != "ready" || len(out.Warnings) != 0 {
			t.Fatalf("with a goal: state %s, warnings %+v; want ready and none", tv.State, out.Warnings)
		}
		out = a.created(a.lead, am{"title": "Gift card balance is stale after a refund", "signals": am{"paths": []string{"giftcards/balance.go"}}})
		tv := a.view(out.Ticket.Key)
		if tv.State != "backlog" || len(out.Warnings) != 1 || out.Warnings[0].Code != api.WarnAutoNotReady {
			t.Fatalf("with no goal: state %s, warnings %+v; want backlog and auto_not_ready", tv.State, out.Warnings)
		}
		// Its pick is judged for Ready, where impl-2 takes it.
		if v := out.Assigned; v == nil || v.To != "impl-2" || len(tv.Assignees) != 1 || tv.Assignees[0] != "impl-2" {
			t.Fatalf("with no goal: assigned %+v, assignees %v; want impl-2", out.Assigned, tv.Assignees)
		}
		// An arc files in To shape for a person on the web; an agent's
		// stays in Idea, since Shape this is a person's move while
		// agents_may_shape is off (TestAssignAutoArc has the rest).
		for _, c := range []struct {
			by   *apitest.Client
			want string
		}{{a.lead, "to-shape"}, {a.impl1, "idea"}} {
			arc := a.created(c.by, am{"title": "Gift card rework", "type": "arc"})
			if st := a.view(arc.Ticket.Key).State; st != c.want {
				t.Fatalf("an arc: state %s, warnings %+v; want %s", st, arc.Warnings, c.want)
			}
		}
	})
}

// TestAssignCreateCleared: a change of assignees clears the record, whose
// ticket.updated names the pick it replaced; assigning the pick again does
// not bring the line back. Guard: assign_clears.
func TestAssignCreateCleared(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		key := a.created(a.lead, giftDraft).Ticket.Key
		var up api.TicketUpdateOut
		a.lead.Call("ticket.update", apitest.P{"key": key}, am{"assignees": []string{"impl-1"}, "expected_version": a.view(key).Version}).WantSuccess(t).JSON(t, &up)
		var pl struct {
			AutoReplaced string `json:"auto_replaced"`
		}
		a.payload(up.EventSeq, &pl)
		if pl.AutoReplaced != "impl-2" {
			t.Fatalf("ticket.updated's auto_replaced: %q; want impl-2", pl.AutoReplaced)
		}
		a.lead.Call("ticket.update", apitest.P{"key": key}, am{"assignees": []string{"impl-2"}, "expected_version": a.view(key).Version}).WantSuccess(t)
		if tv := a.view(key); tv.AutoAssigned != nil {
			t.Fatalf("assigned impl-2 again by hand: auto_assigned %+v; want none", tv.AutoAssigned)
		}
	})
}

// TestAssignQuestion: a question's assign auto goes, in order, to the live
// claim's holder, the agent that last edited the summary, the sole
// assignee, each skipping the asker, else the board's sure pick;
// assignee.suggest's for answers the same. A client's assign_reason is
// refused.
func TestAssignQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		key := a.file("Gift card balance is stale after a refund", "giftcards/balance.go")
		n := 0
		ask := func(c *apitest.Client, want, reason string) {
			t.Helper()
			n++
			var out api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "q-" + string(rune('a'+n)), "type": "question",
				"body": "Where does the balance come from?", "fields": am{"assign": "auto"}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			if v := out.Assigned; v == nil || v.To != want || v.Reason != reason {
				t.Fatalf("question %d: assigned %+v; want %s, %s", n, v, want, reason)
			}
		}
		// The board's pick asking about the ticket is not its own
		// addressee: the preview agrees with the question.
		var own api.AssigneeSuggestOut
		a.impl2.Call("assignee.suggest", apitest.P{"ws": apitest.PA}, am{"for": key}).WantSuccess(t).JSON(t, &own)
		if own.To != "" || own.Best != "impl-2" || own.Reason != api.AssignNotSure {
			t.Fatalf("assignee.suggest for %s by impl-2: %+v; want not_sure, best impl-2", key, own.AssignedView)
		}
		ask(a.lead, "impl-2", api.AssignSimilar)
		a.lead.Call("ticket.update", apitest.P{"key": key}, am{"assignees": []string{"impl-1"}, "expected_version": a.view(key).Version}).WantSuccess(t)
		ask(a.lead, "impl-1", api.AssignOnTicket)
		a.impl2.Call("claim.take", apitest.P{"key": key}, am{}).WantSuccess(t)
		a.impl2.Call("summary.update", apitest.P{"key": key}, am{"expected_version": 1, "status": "Read the ledger."}).WantSuccess(t)
		a.impl2.Call("claim.release", apitest.P{"key": key}, am{}).WantSuccess(t)
		ask(a.lead, "impl-2", api.AssignOnTicket)
		a.impl1.Call("claim.take", apitest.P{"key": key}, am{}).WantSuccess(t)
		ask(a.lead, "impl-1", api.AssignOnTicket)
		ask(a.impl1, "impl-2", api.AssignOnTicket)
		var s api.AssigneeSuggestOut
		a.lead.Call("assignee.suggest", apitest.P{"ws": apitest.PA}, am{"for": key}).WantSuccess(t).JSON(t, &s)
		if s.To != "impl-1" || s.Reason != api.AssignOnTicket {
			t.Fatalf("assignee.suggest for %s: %+v; want impl-1, on_ticket", key, s.AssignedView)
		}
		var p problem.Problem
		a.lead.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "q-reason", "type": "question", "body": "Why?",
			"fields": am{"assign": "auto", "assign_reason": "similar"}}).WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
	})
}

// TestAssignQuestionAlone: assign auto with an addressee is 400. Guard:
// assign_addressee.
func TestAssignQuestionAlone(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	var p problem.Problem
	a.lead.Call("entry.append", apitest.P{"key": a.gifts[0]}, am{"idempotency_key": "q-alone", "type": "question", "body": "Who?",
		"fields": am{"assign": "auto", "addressee": "impl-1"}}).WantStatus(t, http.StatusBadRequest).JSON(t, &p)
	if p.Code != problem.CodeValidationFailed || p.Field != "fields.assign" {
		t.Fatalf("assign auto with an addressee: %+v; want validation_failed on fields.assign", p)
	}
}

// TestAssignQuestionBlocks: a question with no fit stays unaddressed, and
// cannot be waited on; with block it goes to any_human, and its wait is
// added. Guard: assign_wait.
func TestAssignQuestionBlocks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		key := a.file("Password reset mail never arrives", "accounts/reset.go")
		for i, block := range []bool{false, true} {
			f := am{"assign": "auto"}
			if block {
				f["block"] = true
			}
			var out api.EntryAppendOut
			a.impl1.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "qb-" + string(rune('a'+i)), "type": "question",
				"body": "Which mail service sends the reset?", "fields": f}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			want, status := "", http.StatusUnprocessableEntity
			if block {
				want, status = "any_human", http.StatusCreated
			}
			if v := out.Assigned; v == nil || v.To != want || v.Reason != api.AssignNoHistory {
				t.Fatalf("block %v: assigned %+v; want %q, no_history", block, v, want)
			}
			a.impl1.Call("wait.add", apitest.P{"key": key}, am{"idempotency_key": "w-" + string(rune('a'+i)), "kind": "question",
				"target": out.Entry.ID}).WantStatus(t, status)
		}
	})
}

// preparedAssigner empties the find step's profiles and signals as a
// question's pick is judged under the lock: a ranking made there finds no
// similar ticket, the one made before the lock still names impl-2.
type preparedAssigner struct {
	assign.Assigner
}

func (r preparedAssigner) Question(c *core.Cmd, ref *ticket.Ref, pre any) (*api.AssignedView, error) {
	for _, tb := range []string{"ticket_signal", "ticket_profile"} {
		if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM "+tb+" WHERE workspace_id = ?", c.WS); err != nil {
			return nil, err
		}
	}
	return r.Assigner.Question(c, ref, pre)
}

// TestAssignQuestionPrepared: a question's assign auto is ranked in
// entry.append's Prepare, outside the lock, and only judged under it, as
// ticket.create's is.
func TestAssignQuestionPrepared(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		key := a.file("Gift card balance is stale after a refund", "giftcards/balance.go")
		ticket.UseAssigner(preparedAssigner{})
		t.Cleanup(func() { ticket.UseAssigner(assign.Assigner{}) })
		var out api.EntryAppendOut
		a.lead.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "q-prepared", "type": "question",
			"body": "Where does the balance come from?", "fields": am{"assign": "auto"}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if v := out.Assigned; v == nil || v.To != "impl-2" || v.Reason != api.AssignSimilar {
			t.Fatalf("assigned %+v; want impl-2, similar, from the ranking made before the lock", v)
		}
	})
}
