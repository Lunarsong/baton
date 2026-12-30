package pickup_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/pickup"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

// world is a workspace with an agent, impl-1, whose person is the lead,
// a person, ana, who asks it, and a ticket.
type world struct {
	t         *testing.T
	w         *apitest.World
	impl, ana *apitest.Client
	key       string
	n         int
}

func newWorld(t *testing.T, engine store.Engine) *world {
	x := unswept(t, engine)
	x.w.RunJob(t, pickup.JobName)
	return x
}

// unswept is newWorld before pick-up's first sweep in its workspace,
// which begins pick-up there: items from before it never get a record.
func unswept(t *testing.T, engine store.Engine) *world {
	w := apitest.NewReal(t, engine)
	x := &world{t: t, w: w, impl: w.Agent("impl-1", "box-a", "implementer"), ana: w.Human("ana", apitest.Member, apitest.PA)}
	var out api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "pk:ticket", "title": "Receipt total",
		"summary": body{"goal": "The total is right."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	x.key = out.Ticket.Key
	return x
}

func (x *world) idem(s string) string { x.n++; return s + ":" + string(rune('a'+x.n)) }

// ask appends a question as c to to, returning its entry id.
func (x *world) ask(c *apitest.Client, to string) string {
	x.t.Helper()
	var out api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": x.key}, body{"idempotency_key": x.idem("ask"), "type": "question",
		"body": "Which total does the receipt show?", "fields": body{"addressee": to}}).WantStatus(x.t, http.StatusCreated).JSON(x.t, &out)
	return out.Entry.ID
}

// answer answers question id as c, wanting status.
func (x *world) answer(c *apitest.Client, id string, status int) {
	x.t.Helper()
	c.Call("entry.append", apitest.P{"key": x.key}, body{"idempotency_key": x.idem("answer"), "type": "answer", "body": "The net total.",
		"fields": body{"target": id}}).WantStatus(x.t, status)
}

// inbox reads c's inbox, by object.
func (x *world) inbox(c *apitest.Client) map[string]api.InboxItem {
	x.t.Helper()
	var out api.InboxListOut
	c.Call("inbox.list", nil, nil).WantStatus(x.t, http.StatusOK).JSON(x.t, &out)
	m := map[string]api.InboxItem{}
	for _, it := range out.Items {
		m[it.Object] = it
	}
	return m
}

// events counts the events of type typ addressed to c.
func (x *world) events(c *apitest.Client, typ string) int {
	x.t.Helper()
	var out api.EventReadOut
	c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"addressed_to": {"me"}, "after": {"0"}}, nil).
		WantStatus(x.t, http.StatusOK).JSON(x.t, &out)
	n := 0
	for _, e := range out.Events {
		if e.Type == typ {
			n++
		}
	}
	return n
}

func (x *world) sweepAfter(d time.Duration) {
	x.t.Helper()
	x.w.Clock.Idle(d)
	x.w.RunJob(x.t, pickup.JobName)
}

// TestPickupOffTellsOnly: with no pickup block, a question to an agent
// not picked up in 30 minutes is told to its person, once, and stays the
// agent's: the person is not asked to answer it.
func TestPickupOffTellsOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(29 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.Object != "" {
			t.Fatalf("before 30 minutes the lead's inbox has %+v", it)
		}
		x.sweepAfter(2 * time.Minute)
		it := x.inbox(x.w.Lead())[id]
		if it.State != api.PickupTold || it.ToldAt == 0 || it.Person != apitest.LeadHandle || it.Agent != "impl-1" {
			t.Fatalf("off, the lead's item is %+v; want told", it)
		}
		var bell api.NotificationListOut
		x.w.Lead().Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &bell)
		var rang bool
		for _, r := range bell.Notifications {
			rang = rang || r.Kind == "pickup_told" && r.Actor == "impl-1" && r.Ticket == x.key && r.New
		}
		if !rang {
			t.Fatalf("the lead's bell has no new pickup_told row for impl-1 on %s: %+v", x.key, bell.Notifications)
		}
		if n := x.events(x.w.Lead(), pickup.EventTold); n != 1 {
			t.Fatalf("pickup.told addressed to the lead %d times, want 1", n)
		}
		x.answer(x.w.Lead(), id, http.StatusCreated)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupTold {
			t.Fatalf("after the lead's reply, the item is %+v; want still open, told", it)
		}
	})
}

// TestQuestionPassesAfterPickupTime: on, a question not picked up in its
// time is also sent to the agent's person, whose wait wakes on
// pickup.passed and who may answer it; the first answer settles it, and
// a second sweep sends nothing again.
func TestQuestionPassesAfterPickupTime(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(11 * time.Minute)
		x.sweepAfter(time.Minute)
		it := x.inbox(x.w.Lead())[id]
		if it.State != api.PickupPassed || it.PassedAt == 0 {
			t.Fatalf("on, the lead's item is %+v; want passed", it)
		}
		for _, c := range []*apitest.Client{x.w.Lead(), x.impl, x.ana} {
			if n := x.events(c, pickup.EventPassed); n != 1 {
				t.Fatalf("pickup.passed addressed %d times to a party, want 1", n)
			}
		}
		var owed api.OwedListOut
		x.w.Lead().CallQuery("owed.list", nil, url.Values{"section": {"answer"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &owed)
		var row api.OwedRow
		for _, r := range owed.Rows {
			if r.Object == id {
				row = r
			}
		}
		if row.PassedFrom != "impl-1" || row.PassedAt != it.PassedAt {
			t.Fatalf("the lead's Answer row for the passed question is %+v; want passed_from impl-1", row)
		}
		x.answer(x.w.Lead(), id, http.StatusCreated)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.impl)[id]; it.Object != "" {
			t.Fatalf("after the person's answer the agent's inbox still has %+v", it)
		}
	})
}

// TestPassedQuestionMarkedAnswered (BAT-310): the person a question was
// also sent to may mark it answered with an entry already written, as their
// answer would close it, and the moves name them; before it was sent on,
// they may not. Guard: pickup_person_answers.
func TestPassedQuestionMarkedAnswered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		var said api.EntryAppendOut
		x.w.Lead().Call("entry.append", apitest.P{"key": x.key}, body{"idempotency_key": "said", "type": "note", "body": "Half up."}).
			WantStatus(t, http.StatusCreated).JSON(t, &said)
		mark := func() *apitest.Response {
			return x.w.Lead().Call("entry.set_state", apitest.P{"key": x.key, "id": id}, body{"expected_version": 1, "state": "answered", "answer": said.Entry.ID})
		}
		mark().WantStatus(t, http.StatusForbidden)
		x.sweepAfter(11 * time.Minute)
		x.sweepAfter(time.Minute)
		var got api.EntryGetOut
		x.w.Lead().Call("entry.get", apitest.P{"key": x.key, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		for _, m := range got.Entry.Moves {
			if m.To == api.EntryAnswered && !slices.Contains(m.WhoCan.Actors, "lead") {
				t.Errorf("the moves name %v as those who may mark it answered", m.WhoCan.Actors)
			}
		}
		mark().WantStatus(t, http.StatusOK)
	})
}

// TestAnswerAfterPassStillSettles: the agent keeps the item after a pass,
// and its own answer settles it.
func TestAnswerAfterPassStillSettles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(11 * time.Minute)
		x.answer(x.impl, id, http.StatusCreated)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.Object != "" {
			t.Fatalf("after the agent's answer the lead's inbox still has %+v", it)
		}
	})
}

// TestHeardIsNotPickedUp: a session of the agent listening records heard,
// never picked up, so the item still passes.
func TestHeardIsNotPickedUp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		x.impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {"0"}, "wait": {"30"}}, nil).WantStatus(t, http.StatusOK)
		x.w.Clock.Idle(time.Minute)
		x.w.RunJob(t, "auth.touch_flush")
		x.sweepAfter(time.Minute)
		x.sweepAfter(10 * time.Minute)
		it := x.inbox(x.impl)[id]
		if it.HeardAt == 0 || it.PickedUpAt != 0 || it.State != api.PickupPassed {
			t.Fatalf("heard, the agent's item is %+v; want heard_at set, not picked up, passed", it)
		}
	})
}

// TestTakeDefersThenPasses: pickup.take holds an item past its due time
// until its eta, capped by take_max_s; past it the item passes. Only the
// agent it asks may take it, and it may before the sweep has seen it.
func TestTakeDefersThenPasses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600, "take_max_s": 1200})
		id := x.ask(x.ana, "impl-1")
		x.w.Lead().Call("pickup.take", apitest.P{"ws": apitest.PA}, body{"object": id}).WantStatus(t, http.StatusUnprocessableEntity)
		x.w.Agent("impl-2", "box-b", "implementer").Call("pickup.take", apitest.P{"ws": apitest.PA}, body{"object": id}).
			WantStatus(t, http.StatusUnprocessableEntity)
		x.w.Clock.Idle(5 * time.Minute)
		var out api.PickupTakeOut
		x.impl.Call("pickup.take", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "take-1", "object": id, "eta_s": 86400}).
			WantSuccess(t).JSON(t, &out)
		if out.Item.State != api.PickupTaken || out.Item.TakeUntil != out.Item.PickedUpAt+1200*1000 {
			t.Fatalf("taken: %+v; want taken for take_max_s", out.Item)
		}
		x.sweepAfter(15 * time.Minute)
		if it := x.inbox(x.impl)[id]; it.State != api.PickupTaken {
			t.Fatalf("20 minutes in, within the take, the item is %+v; want taken", it)
		}
		x.sweepAfter(6 * time.Minute)
		if it := x.inbox(x.impl)[id]; it.State != api.PickupPassed {
			t.Fatalf("past the take, the item is %+v; want passed", it)
		}
	})
}

// TestPickupNeverPeople: a question to a person gets no record.
func TestPickupNeverPeople(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.impl, "ana")
		x.sweepAfter(5 * time.Minute)
		if it := x.inbox(x.ana)[id]; it.Object != "" {
			t.Fatalf("a question to ana has a record: %+v", it)
		}
		x.sweepAfter(6 * time.Minute)
		if it := x.inbox(x.ana)[id]; it.Object != "" {
			t.Fatalf("a question to ana has a record: %+v", it)
		}
		if it := x.inbox(x.w.Lead())[id]; it.Object != "" {
			t.Fatalf("a question to ana was sent on: %+v", it)
		}
	})
}
