package feed_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/feed"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Slice 2c's feed (plan sections 2 and 7): event.list, one long-poll across
// the caller's workspaces; event.read's and event.list's filters, among them
// addressed_to=me through each event's stamped audience; and a held poll that
// keeps its session seen (R93, hardened). The commands that stamp audiences
// belong to other packages; here a test handler stamps them, as section 2
// says a question's does, so that the feed's own code is what is exercised.

// bindAddressedWrites binds entry.append to a test handler that records an
// entry.appended event on the ticket whose audience is the question's
// addressee: a member's handle (stored as actor:<id>), role:<label> or
// any_human; a note has none.
func bindAddressedWrites(r *registry.Registry) {
	core.BindWrite(r, "entry.append", core.Write[api.EntryAppendIn, struct{}, api.EntryAppendOut]{
		Apply: func(c *core.Cmd, in *api.EntryAppendIn, _ *struct{}) (*api.EntryAppendOut, error) {
			_, n, _ := core.SplitTicketKey(in.Key)
			var tid string
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", c.WS, n).Scan(&tid); err != nil {
				return nil, err
			}
			var audience []string
			if in.Body.Fields != nil && in.Body.Fields.Addressee != "" {
				to := in.Body.Fields.Addressee
				switch {
				case strings.HasPrefix(to, core.AudienceRole), to == core.AudienceAnyHuman:
					audience = []string{to}
				default:
					var id string
					if err := c.Q.QueryRowContext(c.Ctx, "SELECT id FROM actor WHERE handle = ?", to).Scan(&id); err != nil {
						return nil, err
					}
					audience = []string{core.AudienceActor + id}
				}
			}
			id := clock.NewID("e")
			seq, err := c.Emit(core.EventIn{Type: "entry.appended", ObjectType: "entry", ObjectID: id, VersionAfter: 1,
				TicketIDs: []string{tid}, Payload: map[string]any{"type": in.Body.Type, "body": in.Body.Body}, Audience: audience})
			if err != nil {
				return nil, err
			}
			return &api.EntryAppendOut{Entry: api.EntryRef{ID: id, Version: 1}, EventSeq: seq}, nil
		},
	})
}

// ask appends an entry of type typ to ticket key as w, addressed to to when
// it is set, and returns its event's sequence.
func (w *who) ask(key, typ, to string) int64 {
	w.f.t.Helper()
	body := api.EntryAppendBody{IdempotencyKey: fmt.Sprintf("%s:entry:%d", key, w.f.keys.Add(1)), Type: typ, Body: "Which total is right?"}
	if to != "" {
		body.Fields = &api.EntryFields{Addressee: to}
	}
	r, err := w.execute(ctx, "entry.append", &api.EntryAppendIn{Key: key, Body: body})
	if err != nil {
		w.f.t.Fatalf("entry.append as %s: %v", w.handle, err)
	}
	return r.Value.(*api.EntryAppendOut).EventSeq
}

// workspace adds a workspace with key, numbered after the last.
func (f *fx) workspace(key string) {
	f.t.Helper()
	id := int64(len(f.ws) + 1)
	now := f.clock.NowMs()
	f.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, '{}', ?, 'system', ?, 'system')`, id, key, "Project "+key[1:], now, now)
	f.ws[key] = id
	f.exec("UPDATE instance SET next_workspace_id = ? WHERE id = 1", id+1)
}

// list runs event.list as w.
func (w *who) list(c context.Context, in api.EventListIn) (*api.EventListOut, error) {
	r, err := w.execute(c, "event.list", &in)
	if err != nil {
		return nil, err
	}
	return r.Value.(*api.EventListOut), nil
}

// listResult is what a background event.list returned, and when.
type listResult struct {
	p   *api.EventListOut
	err error
	at  time.Time
}

// pollList runs event.list as w in the background.
func (w *who) pollList(c context.Context, in api.EventListIn) <-chan listResult {
	ch := make(chan listResult, 1)
	go func() {
		p, err := w.list(c, in)
		ch <- listResult{p, err, time.Now()}
	}()
	return ch
}

// lines names each event of a list page: workspace, type and object.
func lines(p *api.EventListOut) string {
	var out []string
	for _, e := range p.Events {
		out = append(out, e.Workspace+" "+e.Type+" "+e.Object)
	}
	return strings.Join(out, "; ")
}

// TestEventListAcrossWorkspaces: one long-poll holds five workspaces, counts
// as one of the credential's four, and wakes on an event in any of them;
// each event names its workspace; next_after carries every workspace's
// cursor; pages are in time order across workspaces; a workspace after
// leaves out is read from its head, and one outside the caller's scope gets
// the 404 of an unknown key. Guard event_list: with it off, a workspace
// after leaves out is never read.
func TestEventListAcrossWorkspaces(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		for _, k := range []string{"PC", "PD", "PE"} {
			f.workspace(k)
			f.member(k, f.lead.actorID, "admin", "owner")
		}
		a := f.agent("impl-1", "box-a", "implementer", "PA", "PB", "PC", "PD", "PE")
		f.lead.create("PA", "Checkout flow")

		// One poll from every head, woken by an event in PD.
		got := a.pollList(ctx, api.EventListIn{Wait: 10})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		key := f.lead.create("PD", "Gift card total")
		r := within(t, 2*time.Second, "the poll after PD's create", got)
		if r.err != nil {
			t.Fatal(r.err)
		}
		if lines(r.p) != "PD ticket.created "+key || r.p.HasMore || r.p.Epoch != f.epoch() {
			t.Fatalf("woke with %s (has_more %v)", lines(r.p), r.p.HasMore)
		}
		var heads []string
		for _, ws := range []string{"PA", "PB", "PC", "PD", "PE"} {
			heads = append(heads, f.place(ws, f.head(ws)))
		}
		want := strings.Join(heads, ",")
		if r.p.NextAfter != want {
			t.Fatalf("next_after %q; want %q", r.p.NextAfter, want)
		}
		waitFor(t, "the poll's slot to be freed", func() bool { return f.feed.OpenPolls(a.credentialID) == 0 })

		// From that cursor: PE's event, then PB's a second later, in time
		// order, though PB's key sorts first.
		cursor := r.p.NextAfter
		pe := f.lead.create("PE", "Receipts")
		f.clock.Advance(time.Second)
		pb := f.lead.create("PB", "Refunds")
		p, err := a.list(ctx, api.EventListIn{After: cursor, Wait: 1})
		if err != nil {
			t.Fatal(err)
		}
		if lines(p) != "PE ticket.created "+pe+"; PB ticket.created "+pb {
			t.Fatalf("page: %s", lines(p))
		}

		// A limit of one across two workspaces says has_more, and carries
		// on from the event it holds.
		p, err = a.list(ctx, api.EventListIn{After: cursor, Wait: 1, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		if lines(p) != "PE ticket.created "+pe || !p.HasMore {
			t.Fatalf("limited page: %s, has_more %v", lines(p), p.HasMore)
		}
		p, err = a.list(ctx, api.EventListIn{After: p.NextAfter, Wait: 1, Limit: 1})
		if err != nil || lines(p) != "PB ticket.created "+pb || p.HasMore {
			t.Fatalf("next limited page: %v %s", err, lines(p))
		}

		// A workspace after leaves out is read from its head: a poll naming
		// PA alone wakes on PC.
		got = a.pollList(ctx, api.EventListIn{After: fmt.Sprintf("PA:%d", f.head("PA")), Wait: 10})
		waitFor(t, "the narrow poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		pc := f.lead.create("PC", "Coupons")
		r = within(t, 2*time.Second, "the narrow poll after PC's create", got)
		if r.err != nil || lines(r.p) != "PC ticket.created "+pc {
			t.Fatalf("narrow poll: %v %+v", r.err, r.p)
		}

		// Outside the caller's scope: the 404 of an unknown key, for a
		// workspace that exists and for one that does not.
		f.workspace("PF")
		for _, ws := range []string{"PF", "ZZ"} {
			if _, err := a.list(ctx, api.EventListIn{After: ws + ":0", Wait: 1}); code(err) != problem.CodeNotFound {
				t.Fatalf("after %s:0: %v; want 404", ws, err)
			}
		}
	})
}

// TestEventListNamesTheWorkspaceGone: the 404 of a place that names a
// workspace archived, taken from the caller, another's or unknown says
// which in its workspace member, at once and to a read held when it went,
// so the caller goes on with the others; the four are the same but for the
// key (BAT-303). Guard event_list_gone.
func TestEventListNamesTheWorkspaceGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		for _, k := range []string{"PC", "PF"} {
			f.workspace(k)
			f.member(k, f.lead.actorID, "admin", "owner")
		}
		a := f.agent("impl-1", "box-a", "implementer", "PA", "PB", "PC")
		gone := func(what, key string, err error) string {
			t.Helper()
			p, _ := err.(*problem.Problem)
			if p == nil || p.Status != 404 || p.Extra["workspace"] != key {
				t.Fatalf("%s: %v (%+v); want a 404 whose workspace is %s", what, err, p, key)
			}
			b, err := json.Marshal(p)
			f.must(err)
			return strings.ReplaceAll(string(b), key, "KEY")
		}
		place := fmt.Sprintf("PA:%d,", f.head("PA"))
		held := a.pollList(ctx, api.EventListIn{After: place + fmt.Sprintf("PB:%d", f.head("PB")), Wait: 10})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		f.exec("DELETE FROM membership WHERE workspace_id = ? AND actor_id = ?", f.ws["PB"], a.actorID)
		want := gone("held, taken out of PB", "PB", within(t, 5*time.Second, "the refusal", held).err)
		f.exec("UPDATE workspace SET archived_at = 1 WHERE id = ?", f.ws["PC"])
		for what, key := range map[string]string{"taken out": "PB", "archived": "PC", "another's": "PF", "unknown": "ZZ"} {
			_, err := a.list(ctx, api.EventListIn{After: place + key + ":0"})
			if got := gone(what, key, err); got != want {
				t.Errorf("%s: %s; want %s", what, got, want)
			}
		}
		if _, err := a.list(ctx, api.EventListIn{After: strings.TrimSuffix(place, ",")}); err != nil {
			t.Fatalf("PA alone: %v", err)
		}
	})
}

// TestAddressedToMe: addressed_to=me keeps only the events whose audience
// names the caller, a role it holds, or any human for a person, on
// event.read and event.list alike, and a long-poll so filtered holds
// through every other event. The audience never grants a read: a caller
// outside a workspace never sees its events, whatever they name. Guard
// addressed_to.
func TestAddressedToMe(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		impl := f.agent("impl-1", "box-a", "implementer", "PA", "PB")
		rev := f.agent("rev-1", "box-r", "reviewer", "PA")
		outsider := f.agent("ops-1", "box-o", "reviewer", "PB")
		key := f.lead.create("PA", "Checkout flow")
		head := f.head("PA")

		// A filtered poll holds through unrelated events, and wakes on the
		// one question addressed to impl-1.
		got := impl.poll(ctx, api.EventReadIn{WS: "PA", After: head, Wait: 10, AddressedTo: "me"})
		waitFor(t, "impl-1's poll to wait", func() bool { return f.feed.OpenPolls(impl.credentialID) == 1 })
		f.lead.update(key, "Checkout flow: wrong total")
		f.lead.ask(key, "note", "")
		f.lead.ask(key, "question", "rev-1")
		f.lead.ask(key, "question", "role:reviewer")
		select {
		case r := <-got:
			t.Fatalf("impl-1's filtered poll woke on another's event: %+v %v", r.p, r.err)
		case <-time.After(300 * time.Millisecond):
		}
		mine := f.lead.ask(key, "question", "impl-1")
		r := within(t, 2*time.Second, "impl-1's poll after its question", got)
		if r.err != nil || len(r.p.Events) != 1 || r.p.Events[0].Seq != mine {
			t.Fatalf("impl-1 woke with %+v, %v; want only event %d", r.p, r.err, mine)
		}
		f.lead.ask(key, "question", "any_human")

		cases := []struct {
			name string
			w    *who
			want int // how many of the five questions it sees
		}{
			{"agent by handle", impl, 1},
			{"agent by role", rev, 2},
			{"person: any_human", f.lead, 1},
		}
		for _, c := range cases {
			p := c.w.mustRead(api.EventReadIn{WS: "PA", After: head, AddressedTo: "me"})
			for _, e := range p.Events {
				if e.Type != "entry.appended" {
					t.Fatalf("%s: addressed_to=me gave %s", c.name, e.Type)
				}
			}
			if len(p.Events) != c.want {
				t.Fatalf("%s: %d events addressed; want %d (%s)", c.name, len(p.Events), c.want, types(p))
			}
			if p.NextAfter != f.head("PA") {
				t.Fatalf("%s: next_after %d, not the head read %d", c.name, p.NextAfter, f.head("PA"))
			}
		}
		// event.list reads the same way, across the caller's workspaces.
		lp, err := rev.list(ctx, api.EventListIn{After: fmt.Sprintf("PA:%d", head), Wait: 1, AddressedTo: "me"})
		if err != nil || len(lp.Events) != 2 {
			t.Fatalf("rev-1's event.list: %v %s", err, lines(lp))
		}
		// The audience never grants a read: ops-1 holds the reviewer role
		// in PB alone, and reads none of PA's.
		if _, err := outsider.read(ctx, api.EventReadIn{WS: "PA", AddressedTo: "me"}); code(err) != problem.CodeNotFound {
			t.Fatalf("an outsider read PA: %v", err)
		}
		if lp, err := outsider.list(ctx, api.EventListIn{Wait: 1, AddressedTo: "me"}); err != nil || len(lp.Events) != 0 || strings.Contains(lp.NextAfter, "PA:") {
			t.Fatalf("an outsider's event.list: %v %+v", err, lp)
		}
	})
}

// TestFeedFilters: decision= keeps a decision's own events, actor_kind= the
// events of actors of that kind, and exclude_self= leaves out the caller's
// own; a filtered long-poll holds until a matching event. A decision of
// another workspace is refused on event.read, and an unknown one is the 404
// of an unknown key. Guard feed_filters.
func TestFeedFilters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		impl := f.agent("impl-1", "box-a", "implementer")
		head := f.head("PA")
		key := impl.create("PA", "Checkout flow")
		d1 := f.lead.raise("Use the gift card's total", "Which total?")
		d2 := f.lead.raise("Refund the difference", "Refund how?")

		p := impl.mustRead(api.EventReadIn{WS: "PA", After: head, Decision: d2})
		if len(p.Events) != 4 {
			t.Fatalf("decision=%s: %s", d2, types(p))
		}
		for _, e := range p.Events {
			if e.Object != d2 {
				t.Fatalf("decision=%s gave an event on %s", d2, e.Object)
			}
		}
		_ = d1
		p = impl.mustRead(api.EventReadIn{WS: "PA", After: head, ActorKind: "agent"})
		if types(p) != "ticket.created" || p.Events[0].Object != key {
			t.Fatalf("actor_kind=agent: %s", types(p))
		}
		p = impl.mustRead(api.EventReadIn{WS: "PA", After: head, ExcludeSelf: true})
		for _, e := range p.Events {
			if e.Actor.Handle == "impl-1" {
				t.Fatalf("exclude_self gave impl-1's own %s", e.Type)
			}
		}
		if len(p.Events) != 8 {
			t.Fatalf("exclude_self: %d events (%s); want lead's 8", len(p.Events), types(p))
		}
		// A filtered poll holds through what it filters out.
		h := f.head("PA")
		got := impl.poll(ctx, api.EventReadIn{WS: "PA", After: h, Wait: 10, ExcludeSelf: true, ActorKind: "human"})
		waitFor(t, "the filtered poll to wait", func() bool { return f.feed.OpenPolls(impl.credentialID) == 1 })
		impl.update(key, "Checkout flow: wrong total")
		select {
		case r := <-got:
			t.Fatalf("the filtered poll woke on impl-1's own update: %+v %v", r.p, r.err)
		case <-time.After(300 * time.Millisecond):
		}
		f.lead.update(key, "Checkout flow: the gift card total")
		if r := within(t, 2*time.Second, "the filtered poll after lead's update", got); r.err != nil || types(r.p) != "ticket.updated" || r.p.Events[0].Actor.Handle != "lead" {
			t.Fatalf("woke with %+v, %v", r.p, r.err)
		}
		// event.list takes the same filters.
		lp, err := impl.list(ctx, api.EventListIn{After: fmt.Sprintf("PA:%d", head), Wait: 1, Decision: d2})
		if err != nil || len(lp.Events) != 4 {
			t.Fatalf("event.list decision=%s: %v %s", d2, err, lines(lp))
		}
		// A decision of another workspace, and an unknown one.
		if _, err := impl.read(ctx, api.EventReadIn{WS: "PA", Decision: "PB-D1"}); code(err) != problem.CodeValidationFailed {
			t.Fatalf("decision=PB-D1 on PA: %v", err)
		}
		if _, err := impl.read(ctx, api.EventReadIn{WS: "PA", Decision: "PA-D99"}); code(err) != problem.CodeNotFound {
			t.Fatalf("decision=PA-D99: %v", err)
		}
	})
}

// TestHeldPollKeepsSessionSeen: a long-poll held for a session marks it seen
// through the server's touch tables when it starts and at least every
// SeenEvery of the server's clock while it waits, on event.read and
// event.list alike, so a wait held across the unseen limit never ends its
// own session (R93, hardened). Guard held_poll_seen.
func TestHeldPollKeepsSessionSeen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		touches := f.feed.Touches()
		started := f.clock.NowMs()
		seen := func() int64 {
			at, err := touches.LastSeen(ctx, f.st.R, a.sessionID, 0)
			f.must(err)
			return at
		}
		for _, read := range []string{"event.read", "event.list"} {
			t.Run(read, func(t *testing.T) {
				pctx, cancel := context.WithCancel(ctx)
				defer cancel()
				var done <-chan struct{}
				if read == "event.read" {
					got := a.poll(pctx, api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 30})
					done = drain(got)
				} else {
					got := a.pollList(pctx, api.EventListIn{Wait: 30})
					done = drain(got)
				}
				waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
				waitFor(t, "the poll to mark its session seen at its start", func() bool { return seen() >= f.clock.NowMs() })
				// 29 minutes on the server's clock pass while it waits: the
				// poll marks the session seen again within a recheck.
				f.clock.Advance(29 * time.Minute)
				waitFor(t, "the held poll to mark its session seen", func() bool { return seen() >= f.clock.NowMs() })
				cancel()
				<-done
			})
		}
		if seen() <= started {
			t.Fatal("the session was never marked seen")
		}
	})
}

// TestHeldPollListens: a long-poll, on event.read and event.list alike,
// records that its session listened when it starts, so a wait answered at
// once counts, and again while it is held; a read with no wait never does,
// and a held poll's mark lands in session_seen.listened_at with the touch
// flush. Guard held_poll_listened.
func TestHeldPollListens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		touches := f.feed.Touches()
		listened := func() int64 {
			_, at, err := touches.Sighting(ctx, f.st.R, a.sessionID, 0)
			f.must(err)
			return at
		}
		// A read with no wait is not listening.
		<-a.poll(ctx, api.EventReadIn{WS: "PA", After: 0})
		if got := listened(); got != 0 {
			t.Fatalf("a read with no wait listened at %d", got)
		}
		// A wait answered at once, with events already past its cursor.
		<-a.poll(ctx, api.EventReadIn{WS: "PA", After: 0, Wait: 30})
		if got, now := listened(), f.clock.NowMs(); got != now {
			t.Fatalf("a wait answered at once listened at %d, want %d", got, now)
		}
		f.clock.Advance(time.Minute)
		<-a.pollList(ctx, api.EventListIn{Wait: 30})
		if got, now := listened(), f.clock.NowMs(); got != now {
			t.Fatalf("event.list's wait answered at once listened at %d, want %d", got, now)
		}
		// A held wait marks it again as the server's clock passes.
		pctx, cancel := context.WithCancel(ctx)
		done := drain(a.poll(pctx, api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 30}))
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		f.clock.Advance(5 * time.Minute)
		waitFor(t, "the held poll to mark its session listened", func() bool { return listened() >= f.clock.NowMs() })
		cancel()
		<-done
		want := listened()
		f.must(touches.Flush(ctx, f.st))
		var stored int64
		f.must(f.st.R.QueryRowContext(ctx, "SELECT listened_at FROM session_seen WHERE session_id = ?", a.sessionID).Scan(&stored))
		if stored != want {
			t.Fatalf("session_seen.listened_at = %d after the flush, want %d", stored, want)
		}
	})
}

// drain waits for a background poll's result and closes the channel it
// returns.
func drain[T any](got <-chan T) <-chan struct{} {
	done := make(chan struct{})
	go func() { <-got; close(done) }()
	return done
}

// TestEventListOverHTTP: event.list at GET /v1/events, with after in the
// query, as the registry mounts it.
func TestEventListOverHTTP(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer", "PA", "PB")
		head := f.head("PA")
		key := f.lead.create("PA", "Checkout flow")
		status, _, body := a.get(fmt.Sprintf("/v1/events?after=PA:%d,PB:%d&wait=1", head, f.head("PB")))
		var p api.EventListOut
		if status != http.StatusOK || json.Unmarshal(body, &p) != nil || lines(&p) != "PA ticket.created "+key {
			t.Fatalf("GET /v1/events: %d %s", status, body)
		}
	})
}

// TestEventListAtOnce: event.list with wait=0 answers at once and takes no
// place among the held reads: beside four held ones it still answers, the
// four stay four, and it does not mark its session as listening. A read that
// waits is still refused there, with no wait named too, and so is a stream,
// before it opens. Guard event_list_at_once.
func TestEventListAtOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer", "PA", "PB")
		p, err := a.list(ctx, api.EventListIn{})
		if err != nil || len(p.Events) != 0 || p.NextAfter != fmt.Sprintf("PA:%d,PB:%d", f.head("PA"), f.head("PB")) {
			t.Fatalf("wait=0 with nothing new: %+v, %v", p, err)
		}
		if _, listened, err := f.feed.Touches().Sighting(ctx, f.st.R, a.sessionID, 0); err != nil || listened != 0 {
			t.Fatalf("wait=0 listened at %d, %v", listened, err)
		}

		held, cancel := context.WithCancel(ctx)
		var ends []<-chan struct{}
		for range feed.MaxPollsPerCredential {
			ends = append(ends, drain(a.pollList(held, api.EventListIn{Wait: 30})))
		}
		defer func() {
			cancel()
			for _, e := range ends {
				<-e
			}
		}()
		waitFor(t, "four held reads", func() bool { return f.feed.OpenPolls(a.credentialID) == feed.MaxPollsPerCredential })
		after := fmt.Sprintf("after=PA:%d,PB:%d", f.head("PA"), f.head("PB"))
		if status, _, body := a.get("/v1/events?wait=0&" + after); status != http.StatusOK {
			t.Fatalf("wait=0 beside four held reads: %d %s", status, body)
		}
		if n := f.feed.OpenPolls(a.credentialID); n != feed.MaxPollsPerCredential {
			t.Fatalf("%d held reads after wait=0, want %d", n, feed.MaxPollsPerCredential)
		}
		for _, path := range []string{"/v1/events?wait=1&" + after, "/v1/events?" + after, "/v1/events/stream?" + after} {
			if status, _, body := a.get(path); status != http.StatusTooManyRequests {
				t.Fatalf("GET %s beside four held reads: %d %s, want 429", path, status, body)
			}
		}
	})
}
