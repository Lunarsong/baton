package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

// A question that names no one moves on by time, with no event, as the
// agent that had it is gone (internal/entry's unnamed; BAT-313). So a wait
// for what is addressed to the caller also looks: it reads the caller's
// Answer when it starts, when needs.get says one may have moved
// (look_again_s), and every lookEvery besides, as one asked since is not in
// that. It wakes for a question that names no one it has not told of. The
// cursor file keeps which it told of, as such a question has no place in
// the feed that a saved cursor would pass.

var (
	guardWaitLook = guard.Declare("wait_look",
		"a question that comes to a waiting agent by time, with no event, does not wake it")
	guardWaitLookOnce = guard.Declare("wait_look_once",
		"a question that came by time wakes every wait started while it is open")
	guardWaitLookEvent = guard.Declare("wait_look_event",
		"a question whose event a wait has not read yet wakes it twice, once found and once by its event")
	guardWaitLookFirst = guard.Declare("wait_look_first",
		"the first wait after an upgrade, or on a new computer, wakes for each question that waited before it")
)

// lookEvery is the longest a wait goes without looking: half of the time
// pick-up gives a question to an agent by default (question_s), which is the
// soonest one moves. lookRetry is when it looks again after a look that
// failed. Tests shorten them.
var (
	lookEvery = 15 * time.Minute
	lookRetry = time.Minute
)

// lookPage is how many of the caller's Answer rows one read of a look asks
// for, and lookPages how many reads it makes at most: the oldest stand
// first, so one that just came is on the last page.
const (
	lookPage  = 50
	lookPages = 20
)

// cameWhy is why a question the wait found woke it.
const cameWhy = "a question that names no one, now yours to answer"

// looks says that the wait looks: for what is addressed to the caller,
// narrowed to no types and no kind of actor.
func (m *waitMode) looks() bool {
	return m.query.Get("addressed_to") == "me" && !m.query.Has("types") && !m.query.Has("actor_kind") && !guardWaitLook.Off()
}

// look reads the questions that name no one in the caller's Answer and
// returns those it has not told of, at most waitLines, setting when to look
// next. The first look of a saved place that has none takes what waits as
// told: baton needs lists it. Its failure ends no wait: the feed's next
// call says what is wrong.
func (w *waiter) look(ctx context.Context, cur *savedCursor) []waitEvent {
	w.lookAt = time.Now().Add(lookRetry)
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	here := []string{} // never nil: a saved null reads as never looked
	var came []waitEvent
	next, whole := lookEvery, false
	query := url.Values{"section": {api.SectionAnswer}, "limit": {strconv.Itoa(lookPage)}}
	for n := 0; n < lookPages && !whole; n++ {
		res, err := w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: "/v1/needs", Query: query})
		if err != nil || !res.OK() {
			return nil
		}
		var out api.NeedsGetOut
		if json.Unmarshal(res.Body, &out) != nil || slices.Contains(out.Unread, api.SectionAnswer) {
			return nil
		}
		if s := time.Duration(out.LookAgainS) * time.Second; s > 0 {
			next = min(next, s)
		}
		whole = true
		for _, s := range out.Sections {
			if s.NextCursor != "" {
				whole = false
				query.Set("cursor", s.NextCursor)
			}
			for _, r := range s.Rows {
				if r.Kind != "question" || r.Why == "" {
					continue
				}
				here = append(here, r.Object)
				if cur.Asked == nil || !slices.Contains(*cur.Asked, r.Object) {
					came = append(came, cameEvent(r))
				}
			}
		}
	}
	w.lookAt = time.Now().Add(next)
	if cur.Asked == nil && !guardWaitLookFirst.Off() {
		cur.Asked = &here
		return nil
	}
	// What left Answer is forgotten, so it is told again when it is back.
	told := []string{}
	if cur.Asked != nil {
		for _, id := range *cur.Asked {
			if !whole || slices.Contains(here, id) {
				told = append(told, id)
			}
		}
	}
	cur.Asked = &told
	return came[:min(len(came), waitLines)]
}

// cameEvent is the event question r was asked by, as far as its row in
// Answer has it: without its place in the feed.
func cameEvent(r api.OwedRow) waitEvent {
	data := map[string]any{"type": api.EntryQuestion, "ticket": r.Ticket, "body": r.What}
	if r.Truncated {
		data["truncated"] = true
	}
	b, _ := json.Marshal(data)
	return waitEvent{Workspace: r.Workspace, At: r.Since, Type: "entry.appended", ObjectType: "entry", Object: r.Object, Tickets: []string{r.Ticket},
		Actor: api.Actor{Handle: r.By}, Data: b, Why: cameWhy}
}

// tell notes in cur that the entries these events are of were told of.
func (cur *savedCursor) tell(events []waitEvent) {
	if cur.Asked == nil || guardWaitLookOnce.Off() {
		return
	}
	for _, e := range events {
		if strings.HasPrefix(e.Type, "entry.") && !slices.Contains(*cur.Asked, e.Object) {
			*cur.Asked = append(*cur.Asked, e.Object)
		}
	}
}

// untilLook is d, or what is left until the wait looks when that is less:
// at least a second, in whole seconds.
func (w *waiter) untilLook(d time.Duration) time.Duration {
	if !w.mode.looks() {
		return d
	}
	return min(d, max((time.Until(w.lookAt)+time.Second-1).Truncate(time.Second), time.Second))
}
