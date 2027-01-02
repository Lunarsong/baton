package feed

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/watermark"
)

var feedList = guard.Declare("event_list",
	"event.list reads only the workspaces its after names, so a workspace left out is never read and its events never wake the poll")

var listAtOnce = guard.Declare("event_list_at_once",
	"event.list with wait=0 is counted among the held long-polls, so a page that asks what is new now is refused while its browser holds four")

var listGone = guard.Declare("event_list_gone",
	"event.list's 404 of a workspace its after names says which one in its detail alone, so a caller of several cannot tell which to leave out")

// workspacePattern is a workspace's key.
var workspacePattern = regexp.MustCompile(api.PatternWorkspace)

// space is one workspace an event.list reads: its id and key, the cursor
// to read after, and whether the request named it.
type space struct {
	id    int64
	key   string
	after api.Place
	named bool
}

// listQuery is one event.list request, checked.
type listQuery struct {
	filter
	// cursors are the after the request names, by workspace key.
	cursors map[string]api.Place
	wait    time.Duration
	limit   int
	full    bool
	// spaces are the workspaces read, by key, found by the first page;
	// started is set then.
	spaces  []*space
	started bool
	// restarted are the workspaces, by key, whose cursor the server's history
	// does not hold (findCut), each now at its head.
	restarted []string
}

// list is event.list: the events of every workspace in the caller's scope
// after each one's cursor, by time, in one long-poll held at most the
// server's --max-poll-wait (appendix A9; slice 2c plan, ruling 19). With
// wait=0 it answers at once, as event.read does: it holds nothing, so it is
// not one of the credential's long-polls, and its session is not listening.
func (f *Feed) list(ctx context.Context, c *core.ReadCmd, in *api.EventListIn) (*api.EventListOut, error) {
	q, err := parseList(c, in)
	if err != nil {
		return nil, err
	}
	if q.wait == 0 && !listAtOnce.Off() {
		return f.listPage(ctx, c, q)
	}
	if f.maxWait > 0 && q.wait > f.maxWait && !pollWaitCap.Off() {
		q.wait = f.maxWait
	}
	return f.pollList(ctx, c, q)
}

// parseList checks event.list's parameters.
func parseList(c *core.ReadCmd, in *api.EventListIn) (*listQuery, error) {
	switch {
	case in.Limit < 0 || in.Limit > MaxLimit:
		return nil, problem.Validation("limit", fmt.Sprintf("limit is 1 to %d; without it a page holds %d.", MaxLimit, DefaultLimit))
	case in.Wait < 0 || in.Wait > MaxWait:
		return nil, problem.Validation("wait", fmt.Sprintf("wait is 0 to %d seconds.", MaxWait))
	}
	q := &listQuery{cursors: map[string]api.Place{}, wait: time.Duration(in.Wait) * time.Second, limit: in.Limit, full: in.Full}
	if q.limit == 0 {
		q.limit = DefaultLimit
	}
	if in.After != "" {
		for _, part := range strings.Split(in.After, ",") {
			key, place, ok := api.ParsePlace(part)
			if !ok || !workspacePattern.MatchString(key) {
				return nil, problem.Validation("after", fmt.Sprintf("after entry %q is not a workspace key and a place in its events, such as PA:1131-1a2b3c4d or PA:1131.", clip(part)))
			}
			if _, dup := q.cursors[key]; dup {
				return nil, problem.Validation("after", fmt.Sprintf("after names %s twice.", key))
			}
			q.cursors[key] = place
		}
	}
	if err := q.parseTypes(in.Types); err != nil {
		return nil, err
	}
	if err := q.parseNarrowing(c.Actor, in.AddressedTo, in.Decision, in.ActorKind, in.ExcludeSelf); err != nil {
		return nil, err
	}
	return q, nil
}

// start finds, in the first page's transaction, the workspaces the read
// covers: every workspace in the caller's scope (membership, and a token's
// list), each from its cursor or, when after leaves it out, from its head;
// and the decision the filter names. A workspace after names that the
// caller's connection holds, and its session does not act in, gets 403
// workspace_not_in_session (R224, R235); any other outside the caller's
// scope gets the 404 of an unknown key.
func (q *listQuery) start(ctx context.Context, db store.Queryer, c *core.ReadCmd) error {
	rows, err := db.QueryContext(ctx, `SELECT w.id, w.key, w.event_seq, w.head_hash FROM workspace w JOIN membership m ON m.workspace_id = w.id
		WHERE m.actor_id = ? AND `+core.LiveWorkspace("w")+` ORDER BY w.key`, c.Actor.ID)
	if err != nil {
		return err
	}
	type found struct {
		id       int64
		key      string
		head     int64
		headHash string
	}
	var all []found
	for rows.Next() {
		var x found
		if err := rows.Scan(&x.id, &x.key, &x.head, &x.headHash); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	q.spaces, q.restarted = nil, nil
	seen := map[string]bool{}
	var stands []*stand
	for _, x := range all {
		ok, err := inScope(ctx, db, c.Actor, x.id)
		if err != nil {
			return err
		}
		if !ok && !feedScope.Off() {
			if _, named := q.cursors[x.key]; named {
				p, err := core.NotInSession(ctx, db, c.Actor, x.id)
				if err != nil {
					return err
				}
				if p != nil {
					return p
				}
			}
			continue
		}
		after, named := q.cursors[x.key]
		if !named && feedList.Off() {
			continue
		}
		if !named {
			after = api.PlaceAt(x.head, x.headHash)
		}
		seen[x.key] = true
		q.spaces = append(q.spaces, &space{id: x.id, key: x.key, after: after, named: named})
		stands = append(stands, &stand{ws: x.id, place: after, head: x.head, headHash: x.headHash})
	}
	for key := range q.cursors {
		if !seen[key] {
			return workspaceGone(key)
		}
	}
	if err := findCut(ctx, db, stands); err != nil {
		return err
	}
	for i, s := range q.spaces {
		if stands[i].cut {
			s.after = api.PlaceAt(stands[i].head, stands[i].headHash)
			q.restarted = append(q.restarted, s.key)
		}
	}
	if q.decisionKey != "" {
		var ws int64 = -1
		for _, s := range q.spaces {
			if s.key == q.decisionWS {
				ws = s.id
			}
		}
		if ws < 0 {
			return problem.NotFound("Decision " + q.decisionKey)
		}
		if err := q.findDecision(ctx, db, ws); err != nil {
			return err
		}
	}
	q.started = true
	return nil
}

// workspaceGone is the 404 of a workspace the request's place names that is
// not there, or not the caller's, which its workspace member names: the
// caller can leave it out of its place and go on with the others.
func workspaceGone(key string) error {
	p := problem.NotFound("Workspace " + key)
	if listGone.Off() {
		return p
	}
	return p.With("workspace", key)
}

// listRow is one event a list page read, with its workspace.
type listRow struct {
	sp *space
	r  row
}

// pollList reads, and while the page is empty waits on every workspace's
// watermark and reads again, as poll does for one workspace: until an event
// arrives in any of them, the wait runs out, the caller leaves, the server
// shuts down, or the recheck refuses.
func (f *Feed) pollList(ctx context.Context, c *core.ReadCmd, q *listQuery) (*api.EventListOut, error) {
	f.listen(c)
	deadline := time.Now().Add(q.wait)
	waitCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if !feedDrain.Off() {
		defer context.AfterFunc(f.stopped, cancel)()
	}
	recheck := f.recheckList(ctx, c, q)
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	waited := false
	for {
		p, err := f.listPage(ctx, c, q)
		if err != nil {
			return nil, err
		}
		if len(p.Events) > 0 || len(p.Restarted) > 0 {
			if waited && recheck != nil && !feedAuthAfter.Off() {
				if err := recheck(); err != nil {
					return nil, err
				}
			}
			return p, nil
		}
		if release == nil {
			if release, err = f.polls.acquire(c.Actor, deadline); err != nil {
				return nil, err
			}
		}
		err = waitAny(waitCtx, c.Engine().Hub(), q.spaces, recheck, f.recheckEvery)
		switch {
		case err == nil:
			waited = true
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case waitCtx.Err() != nil && errors.Is(err, waitCtx.Err()):
			return p, nil
		default:
			return nil, err
		}
	}
}

// recheckList is pollList's recheck: the session kept seen, the
// credential, and every workspace read still in the caller's scope.
func (f *Feed) recheckList(ctx context.Context, c *core.ReadCmd, q *listQuery) func() error {
	seen := f.keepSeen(c)
	auth, scope := !feedAuth.Off(), !feedScope.Off()
	return func() error {
		seen()
		if auth {
			if err := c.Recheck(ctx); err != nil {
				return err
			}
		}
		if !scope {
			return nil
		}
		return c.Read(ctx, func(ctx context.Context, db store.Queryer) error {
			for _, s := range q.spaces {
				ok, err := inScope(ctx, db, c.Actor, s.id)
				if err != nil {
					return err
				}
				if !ok {
					return workspaceGone(s.key)
				}
			}
			return nil
		})
	}
}

// waitAny blocks until any workspace's watermark passes its cursor, then
// returns nil. It runs recheck before sleeping, after every commit to the
// instance stream, and at least every recheckEvery (watermark.RecheckEvery
// outside tests), returning its error, as watermark.Hub.Wait does for one
// stream; and ctx's error when ctx ends first. With no workspace to read it
// waits for ctx alone, rechecking, so a caller in none is held, not
// answered at once.
func waitAny(ctx context.Context, hub *watermark.Hub, spaces []*space, recheck func() error, recheckEvery time.Duration) error {
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	woke := make(chan struct{}, 1)
	wake := func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	}
	for _, s := range spaces {
		go func(ws, after int64) {
			if hub.Wait(wctx, ws, after, nil) == nil {
				wake()
			}
		}(s.id, s.after.Seq)
	}
	// The instance head is read before the first recheck, and again before
	// each wake, so a revocation committed after a recheck always passes
	// the head this goroutine waits on, and wakes the loop.
	identity := make(chan struct{}, 1)
	go func(after int64) {
		for wctx.Err() == nil {
			if hub.Wait(wctx, watermark.InstanceStream, after, nil) != nil {
				return
			}
			after = hub.Head(watermark.InstanceStream)
			select {
			case identity <- struct{}{}:
			default:
			}
		}
	}(hub.Head(watermark.InstanceStream))
	tick := time.NewTicker(recheckEvery)
	defer tick.Stop()
	for {
		if recheck != nil {
			if err := recheck(); err != nil {
				return err
			}
		}
		select {
		case <-woke:
			return nil
		case <-identity:
		case <-tick.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// listPage reads one page in one short transaction: on the first page, the
// workspaces and the decision; each workspace's committed head and the
// instance epoch; then up to limit matching events after each cursor and no
// later than its head, merged by time, then workspace key and sequence.
//
// Each workspace's next_after is its last event in the page when more of
// its events follow, and otherwise its head, so a filtered read never scans
// the same skipped events twice; has_more says some workspace has more.
func (f *Feed) listPage(ctx context.Context, c *core.ReadCmd, q *listQuery) (*api.EventListOut, error) {
	out := &api.EventListOut{Events: []api.Event{}}
	err := c.Read(ctx, func(ctx context.Context, db store.Queryer) error {
		if !q.started {
			if err := q.start(ctx, db, c); err != nil {
				return err
			}
		}
		if err := db.QueryRowContext(ctx, "SELECT epoch FROM instance WHERE id = 1").Scan(&out.Epoch); err != nil {
			return err
		}
		if len(q.restarted) > 0 {
			out.Epoch, out.Restarted = restartedEpoch(), q.restarted
			parts := make([]string, len(q.spaces))
			for i, s := range q.spaces {
				parts[i] = s.key + ":" + s.after.String()
			}
			out.NextAfter = strings.Join(parts, ",")
			return nil
		}
		var all []listRow
		heads := map[*space]api.Place{}
		more := map[*space]bool{}
		for _, s := range q.spaces {
			head, hash, err := store.StreamHead(ctx, db, s.id)
			if err != nil {
				return err
			}
			heads[s] = api.PlaceAt(head, hash)
			var to addressees
			if q.addressed {
				if to, err = audience(ctx, db, c.Actor, s.id); err != nil {
					return err
				}
			}
			text, args := q.sql(s.id, s.after.Seq, head, actorID(c.Actor), to)
			rs, err := db.QueryContext(ctx, text, args...)
			if err != nil {
				return err
			}
			n := 0
			for rs.Next() {
				var r row
				if err := rs.Scan(&r.seq, &r.at, &r.actor, &r.typ, &r.objectType, &r.objectID, &r.version, &r.tickets, &r.payload, &r.prevHash, &r.hash); err != nil {
					rs.Close()
					return err
				}
				if n++; n > q.limit {
					more[s] = true
					continue
				}
				all = append(all, listRow{sp: s, r: r})
			}
			err = rs.Err()
			rs.Close()
			if err != nil {
				return err
			}
		}
		sort.SliceStable(all, func(i, j int) bool {
			a, b := all[i], all[j]
			if a.r.at != b.r.at {
				return a.r.at < b.r.at
			}
			if a.sp.key != b.sp.key {
				return a.sp.key < b.sp.key
			}
			return a.r.seq < b.r.seq
		})
		if len(all) > q.limit {
			for _, x := range all[q.limit:] {
				more[x.sp] = true
			}
			all = all[:q.limit]
		}
		events, err := f.listEvents(ctx, db, c, q, all)
		if err != nil {
			return err
		}
		fitList(out, q.spaces, heads, more, all, events)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The next page reads on from here.
	cursors, err := parseCursors(out.NextAfter)
	if err != nil {
		return nil, err
	}
	for _, s := range q.spaces {
		s.after = cursors[s.key]
	}
	return out, nil
}

// sql is the page's event query in workspace ws, as a query's is event.read's.
func (q *listQuery) sql(ws, after, head int64, self string, to addressees) (string, []any) {
	const order = " ORDER BY seq LIMIT ?"
	cond, cargs := q.where(ws, after, head, "", "", self, to)
	from, args := q.from(ws, after, head, q.limit, order, false)
	return from + cond + order, append(append(args, cargs...), int64(q.limit+1))
}

// listEvents turns a list page's rows into events, as events does for one
// workspace's, each naming its workspace.
func (f *Feed) listEvents(ctx context.Context, db store.Queryer, c *core.ReadCmd, q *listQuery, all []listRow) ([]api.Event, error) {
	byWS := map[*space][]row{}
	var order []*space
	for _, x := range all {
		if _, ok := byWS[x.sp]; !ok {
			order = append(order, x.sp)
		}
		byWS[x.sp] = append(byWS[x.sp], x.r)
	}
	done := map[*space][]api.Event{}
	rq := &query{full: q.full}
	rq.addressed = q.addressed
	for _, s := range order {
		rc := &core.ReadCmd{Spec: c.Spec, Actor: c.Actor, WS: s.id, WSKey: s.key, Now: c.Now, Cred: c.Cred}
		evs, err := f.events(ctx, db, rc, rq, byWS[s])
		if err != nil {
			return nil, err
		}
		for i := range evs {
			evs[i].Workspace = s.key
		}
		done[s] = evs
	}
	out := make([]api.Event, 0, len(all))
	next := map[*space]int{}
	for _, x := range all {
		out = append(out, done[x.sp][next[x.sp]])
		next[x.sp]++
	}
	return out, nil
}

// fitList fills a list page: its events, cut at core.FeedPageBudget bytes as
// well as at the limit, keeping at least one, and every workspace's
// next_after and has_more for the events kept.
func fitList(out *api.EventListOut, spaces []*space, heads map[*space]api.Place, more map[*space]bool, all []listRow, events []api.Event) {
	cut := func(p *api.EventListOut, k int) {
		p.Events = events[:k]
		last := map[*space]api.Place{}
		cutHere := map[*space]bool{}
		for i, x := range all {
			if i < k {
				last[x.sp] = api.PlaceAt(x.r.seq, x.r.hash)
			} else {
				cutHere[x.sp] = true
			}
		}
		p.HasMore = false
		parts := make([]string, 0, len(spaces))
		for _, s := range spaces {
			next := heads[s]
			if more[s] || cutHere[s] {
				p.HasMore = true
				next = s.after
				if at, ok := last[s]; ok {
					next = at
				}
			}
			parts = append(parts, s.key+":"+next.String())
		}
		p.NextAfter = strings.Join(parts, ",")
	}
	n := core.FitPage(len(events), core.FeedPageBudget, func(k int) int {
		p := *out
		cut(&p, k)
		return core.EncodedLen(&p)
	})
	cut(out, n)
}

// parseCursors reads a next_after the list wrote.
func parseCursors(s string) (map[string]api.Place, error) {
	out := map[string]api.Place{}
	if s == "" {
		return out, nil
	}
	for _, part := range strings.Split(s, ",") {
		key, at, ok := api.ParsePlace(part)
		if !ok {
			return nil, fmt.Errorf("next_after %q: %q is no place", s, part)
		}
		out[key] = at
	}
	return out, nil
}
