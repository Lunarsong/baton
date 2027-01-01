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
// Answer when needs.get says one may have moved (look_again_s), and every
// lookEvery besides, as one asked since is not in that. It wakes for a
// question that names no one it has not told of. The cursor file keeps
// which it told of, as such a question has no place in the feed that a
// saved cursor would pass, and when to look next, so that a wait started
// again after each event does not look each time.

var (
	guardWaitLook = guard.Declare("wait_look",
		"a question that comes to a waiting agent by time, with no event, does not wake it")
	guardWaitLookOnce = guard.Declare("wait_look_once",
		"a question that came by time wakes every wait started while it is open")
	guardWaitLookEvent = guard.Declare("wait_look_event",
		"a question whose event a wait has not read yet wakes it twice, once found and once by its event")
	guardWaitLookSaved = guard.Declare("wait_look_saved",
		"each wait an agent starts reads all that waits for its answer, many times what the wait itself costs the server")
	guardWaitLookBeside = guard.Declare("wait_look_beside",
		"two waits of one agent side by side: the older one saves its place over the other's, and the next wait tells of the same question again")
	guardWaitLookFirst = guard.Declare("wait_look_first",
		"the first wait after an upgrade, or on a new computer, wakes for each question that waited before it")
)

// lookEvery is the longest a wait goes without looking: half of the time
// pick-up gives a question to an agent by default (question_s), which is the
// soonest one moves. lookRetry is when it looks again after a look that
// failed; one that was refused waits lookEvery. Tests shorten them.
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

// due says that it is time to look.
func (w *waiter) due() bool { return w.mode.looks() && !time.Now().Before(w.lookAt) }

// lookNext sets when to look from the saved place's time, at once when it
// has none or one further off than a look sets, as this computer's clock
// was put back.
func (w *waiter) lookNext(cur savedCursor) {
	if at := time.UnixMilli(cur.Look); at.Before(time.Now().Add(lookEvery)) && !guardWaitLookSaved.Off() {
		w.lookAt = at
	}
}

// look reads the questions that name no one in the caller's Answer and
// returns those it has not told of, at most waitLines, setting when to look
// next. The first look of a saved place that has none takes what waits as
// told: baton needs lists it. Its failure ends no wait: the feed's next
// call says what is wrong.
func (w *waiter) look(ctx context.Context, cur *savedCursor) []waitEvent {
	w.lookAt, w.looked = time.Now().Add(lookRetry), true
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	here := []string{} // never nil: a saved null reads as never looked
	var came []waitEvent
	next, whole := lookEvery, false
	query := url.Values{"section": {api.SectionAnswer}, "limit": {strconv.Itoa(lookPage)}}
	for n := 0; n < lookPages && !whole; n++ {
		res, err := w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: "/v1/needs", Query: query})
		if err != nil || !res.OK() {
			if err == nil && res.Status >= 400 && res.Status < 500 && res.Status != http.StatusTooManyRequests {
				w.lookAt = time.Now().Add(lookEvery)
			}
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
	if len(came) > waitLines {
		w.lookAt = time.Time{} // the next wait tells of the rest
	}
	return came[:min(len(came), waitLines)]
}

// cameEvent is the event question r was asked by, as far as its row in
// Answer has it: without its place in the feed.
func cameEvent(r api.OwedRow) waitEvent {
	data := map[string]any{"type": api.EntryQuestion, "ticket": r.Ticket, "body": r.What}
	if r.Truncated {
		data["truncated"] = true
	}
	// The entry whose words body has, as an answer names it in as_read.
	if r.Correction != "" {
		data["correction"] = r.Correction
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

// beside takes from old, the file's place, what another wait of the same
// agent told of since this one last looked, and when to look next.
func (cur *savedCursor) beside(old savedCursor) {
	if cur.looked || old.Asked == nil || old.Server != cur.Server || guardWaitLookBeside.Off() {
		return
	}
	told := slices.Clone(*old.Asked)
	if cur.Asked != nil {
		for _, id := range *cur.Asked {
			if !slices.Contains(told, id) {
				told = append(told, id)
			}
		}
	}
	cur.Asked, cur.Look = &told, old.Look
}

// untilLook is d, or what is left until the wait looks when that is less:
// at least a second, in whole seconds.
func (w *waiter) untilLook(d time.Duration) time.Duration {
	if !w.mode.looks() {
		return d
	}
	return min(d, max((time.Until(w.lookAt)+time.Second-1).Truncate(time.Second), time.Second))
}
