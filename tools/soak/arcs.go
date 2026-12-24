package main

// The arcs step's part of the soak (arcs plan, section 7): arcs in PA,
// approved by real moves, with pool tickets under them; lead changes the
// focus while agents claim, take over and hand off under it; and each
// round runs the focus's checks and arc_off_board.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/client"
	"baton/internal/problem"
)

const (
	arcsWS = "PA"
	// focusGroup is focus.GroupFocus, the group of the focus's checks;
	// the import graph keeps tools/soak off internal/focus.
	focusGroup = "focus"
)

// arcReasons are the reasons a claim under an arc is refused
// (focus.ClaimCheck).
var arcReasons = []string{"paused", "not_approved", "sent_back", "not_in_now", "full", "reserved"}

// arcsSoak is the arcs part's world: three arcs at the top, two in Now
// and one in Next, and a smaller arc inside the first, which a pause of
// the first may except.
type arcsSoak struct {
	top      []string // A1, A2, A3
	inner    string   // A4, inside A1
	done     string   // A5, accepted with no children, out of the focus: a done arc, which board.get leaves off its done column
	password string   // lead's, for the board reader's sign-in again
	board    *web     // lead's web session that reads board.get for arc_off_board
}

func (a *arcsSoak) known(arc string) bool {
	return arc == a.inner || arc == a.done || slices.Contains(a.top, arc)
}

// arcOpen reports whether an arc in state may hold a claim (I17): every
// state of the default arc workflow but Done (done) and Dropped (closed).
// The planner who shaped an arc keeps its claim while it builds.
func arcOpen(state string) bool { return state != "done" && state != "dropped" }

// arcsBuild files the arcs in PA as lead and takes each through Shape
// this, a claim into shaping, a plan item, the plan's submission and its
// approval with a place (now:1, now:2, next; the smaller arc with
// none), so the focus is written by the approvals as a team's is; a
// fifth, approved out of the focus with no children, goes on to Done. Eight
// PA pool tickets are then put under them by link.add's child-of.
func (s *soak) arcsBuild(password string) {
	lead := s.lead.c
	ws := map[string]string{"ws": arcsWS}
	move := func(key, to string, extra map[string]any) {
		got := decode[api.TicketGetOut](s.call(lead, "ticket.get", map[string]string{"key": key}, nil, http.StatusOK))
		body := map[string]any{"expected_version": got.Ticket.Version, "to": to}
		for k, v := range extra {
			body[k] = v
		}
		s.call(lead, "ticket.transition", map[string]string{"key": key}, body, http.StatusOK)
	}
	file := func(i int, title, parent, place string) string {
		body := map[string]any{"idempotency_key": fmt.Sprintf("arcs:file:%d", i), "type": "arc", "title": title,
			"summary": map[string]any{"goal": fmt.Sprintf("%s ships behind its flag with every check green.", title)}}
		if parent != "" {
			body["parent"] = parent
		}
		key := decode[api.TicketCreateOut](s.call(lead, "ticket.create", ws, body, http.StatusCreated)).Ticket.Key
		move(key, "to-shape", nil)
		got := decode[api.TicketGetOut](s.call(lead, "ticket.get", map[string]string{"key": key}, nil, http.StatusOK))
		s.call(lead, "claim.take", map[string]string{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("arcs:shape:%d", i),
			"move_to": "shaping", "expected_version": got.Ticket.Version}, http.StatusOK)
		s.call(lead, "item.add", map[string]string{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("arcs:item:%d", i),
			"text": title + ": the first step", "done_when": "Its tests pass"}, http.StatusCreated)
		move(key, "plan-review", nil)
		extra := map[string]any{}
		if place != "" {
			extra["place"] = place
		}
		move(key, "building", extra)
		return key
	}
	s.arcs = &arcsSoak{password: password}
	for i, a := range []struct{ title, place string }{{"Checkout redesign", "now:1"}, {"Search revamp", "now:2"}, {"Receipts", "next"}} {
		s.arcs.top = append(s.arcs.top, file(i, a.title, "", a.place))
	}
	s.arcs.inner = file(3, "Checkout receipts", s.arcs.top[0], "")
	s.arcs.done = file(4, "Gift card refunds", "", "later")
	move(s.arcs.done, "checking", nil)
	move(s.arcs.done, "done", nil)
	under := []string{s.arcs.top[0], s.arcs.top[0], s.arcs.top[0], s.arcs.top[1], s.arcs.top[1], s.arcs.top[2], s.arcs.inner, s.arcs.inner}
	n := 0
	for _, t := range s.pool {
		if t.ws != arcsWS || n == len(under) {
			continue
		}
		s.call(lead, "link.add", map[string]string{"key": t.key}, map[string]any{"idempotency_key": fmt.Sprintf("arcs:under:%d", n),
			"kind": "child-of", "target": under[n]}, http.StatusCreated)
		n++
	}
	s.arcs.board = s.login(leadHandle, password)
}

// focusChange is lead changing PA's focus at the version it read: a
// pause (of the first arc, half the time with its smaller arc excepted),
// a resume, a reorder, a move between Now and Next, an arc's at least and
// at most, or the loose-work row's place. Each body passes
// focus.Validate by construction, so the change applies or races
// another (version_conflict). dev-1, a member at no arcs level, is
// refused arcs_permission_required.
func (s *soak) focusChange(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	w.next++
	key := fmt.Sprintf("w%d:focus:%d", w.id, w.next)
	ws := map[string]string{"ws": arcsWS}
	if sl.handle != leadHandle {
		res, code := s.answerKeyed(ctx, ses.c, "focus.change", ws, map[string]any{"idempotency_key": key, "expected_version": 0})
		if code == "arcs_permission_required" {
			s.checked("focus.change: a member without the arcs permission refused")
			return code
		}
		s.want("focus.change", sl, code, res, "arcs_permission_required")
		return code
	}
	a := s.send(ctx, ses.c, "focus.get", ws, nil)
	if code := s.record("focus.get", "first", nil, &a); code != "" {
		if code != "cancelled" {
			s.want("focus.get", sl, code, a.res)
		}
		return code
	}
	var g api.FocusGetOut
	if !s.unmarshal("focus.get", a.res.Body, &g) {
		return ""
	}
	body := s.arcs.change(w, g)
	body.IdempotencyKey, body.ExpectedVersion = key, &g.Version
	res, code := s.answerKeyed(ctx, ses.c, "focus.change", ws, body)
	switch code {
	case "":
		var ack api.FocusChangeOut
		if !s.unmarshal("focus.change", res.Body, &ack) {
			return code
		}
		if want := g.Version + 1; ack.Unchanged && ack.Version != g.Version || !ack.Unchanged && ack.Version != want {
			s.bad("focus.change at version %d: answered version %d (unchanged %v)", g.Version, ack.Version, ack.Unchanged)
		}
		s.checked("focus.change: applied")
	case "version_conflict":
		s.checked("focus.change: raced another change")
	default:
		s.want("focus.change", sl, code, res, "version_conflict")
	}
	return code
}

// change is g as focus.change's body, with one change made.
func (a *arcsSoak) change(w *worker, g api.FocusGetOut) api.FocusChangeBody {
	b := api.FocusChangeBody{Release: g.Release, NowMax: max(g.NowMax, 3), LooseAt: g.LooseAt}
	for _, p := range g.Now {
		b.Now = append(b.Now, api.FocusPlace{Arc: p.Arc, AtLeast: p.AtLeast, AtMost: p.AtMost})
	}
	b.Next = append(b.Next, g.Next...)
	for _, p := range g.Paused {
		b.Paused = append(b.Paused, api.FocusPause{Arc: p.Arc, Except: p.Except})
	}
	without := func(ps []api.FocusPlace, arc string) []api.FocusPlace {
		return slices.DeleteFunc(ps, func(p api.FocusPlace) bool { return p.Arc == arc })
	}
	pick := func(ps []api.FocusPlace) string { return ps[w.rng.IntN(len(ps))].Arc }
	switch w.rng.IntN(6) {
	case 0: // pause an arc in Now or Next
		if all := append(slices.Clone(b.Now), b.Next...); len(all) > 0 {
			arc := pick(all)
			b.Now, b.Next = without(b.Now, arc), without(b.Next, arc)
			p := api.FocusPause{Arc: arc}
			if arc == a.top[0] && w.rng.IntN(2) == 0 {
				p.Except = []string{a.inner}
			}
			b.Paused = append(b.Paused, p)
		}
	case 1: // resume a paused arc into Now, or Next when Now is full
		if len(b.Paused) > 0 {
			i := w.rng.IntN(len(b.Paused))
			arc := b.Paused[i].Arc
			b.Paused = slices.Delete(b.Paused, i, i+1)
			if len(b.Now) < b.NowMax {
				r := w.rng.IntN(len(b.Now) + 1)
				b.Now = slices.Insert(b.Now, r, api.FocusPlace{Arc: arc, AtLeast: 1})
			} else {
				b.Next = append(b.Next, api.FocusPlace{Arc: arc})
			}
		}
	case 2: // reorder Now
		if len(b.Now) > 1 {
			i, j := w.rng.IntN(len(b.Now)), w.rng.IntN(len(b.Now))
			b.Now[i], b.Now[j] = b.Now[j], b.Now[i]
		}
	case 3: // a Now arc to Next, or a Next arc (or an arc out of the focus) to Now
		if len(b.Now) > 0 && w.rng.IntN(2) == 0 {
			arc := pick(b.Now)
			b.Now, b.Next = without(b.Now, arc), append(b.Next, api.FocusPlace{Arc: arc})
		} else if len(b.Now) < b.NowMax {
			for _, arc := range a.top {
				paused := slices.ContainsFunc(b.Paused, func(p api.FocusPause) bool { return p.Arc == arc })
				if !paused && !slices.ContainsFunc(b.Now, func(p api.FocusPlace) bool { return p.Arc == arc }) {
					b.Next = without(b.Next, arc)
					b.Now = append(b.Now, api.FocusPlace{Arc: arc, AtLeast: 1})
					break
				}
			}
		}
	case 4: // an arc's at least (0 to 1) and at most (0 to 2)
		if len(b.Now) > 0 {
			i := w.rng.IntN(len(b.Now))
			b.Now[i].AtLeast, b.Now[i].AtMost = w.rng.IntN(2), w.rng.IntN(3)
			if b.Now[i].AtMost > 0 && b.Now[i].AtLeast > b.Now[i].AtMost {
				b.Now[i].AtLeast = b.Now[i].AtMost
			}
		}
	default: // the loose-work row's place
		b.LooseAt = w.rng.IntN(len(b.Now) + 1)
	}
	b.LooseAt = min(b.LooseAt, len(b.Now))
	return b
}

// arcRefusal judges a claim.take refused wip_limit_reached: one with
// scope arc names one of the soak's arcs and one of the claim check's
// reasons.
func (s *soak) arcRefusal(t ticketRef, sl *slot, res *client.Response) {
	var got struct{ Scope, Reason, Arc string }
	if res == nil || json.Unmarshal(res.Body, &got) != nil || got.Scope != "arc" {
		return
	}
	if !s.arcs.known(got.Arc) || !slices.Contains(arcReasons, got.Reason) {
		s.bad("claim.take of %s by %s: refused under arc %q for %q, not one of the soak's arcs and a claim check's reason: %.300s",
			t.key, sl.handle, got.Arc, got.Reason, res.Body)
		return
	}
	s.checked("claim.take: refused under an arc, " + got.Reason)
}

// checkArcs runs the focus's checks (focus replay, focus_valid,
// arc_state_known, focus_after_approval) and arc_off_board, which reads
// every workspace's board.get through lead's board session, at the
// round's snapshot.
func (s *soak) checkArcs(ctx context.Context, q queryer) []error {
	var checks []check.Check
	for _, c := range s.app.Checks() {
		if c.Group == focusGroup {
			checks = append(checks, c)
		}
	}
	checks = append(checks, check.ArcOffBoard(s.boardCards))
	if err := check.Run(ctx, q, checks); err != nil {
		return []error{err}
	}
	return nil
}

// boardCards is ws's board.get cards' keys as lead reads them, signing in
// again once when the session has ended. A busy answer, a loaded host's,
// says nothing of the board: it is asked again for some seconds.
func (s *soak) boardCards(ctx context.Context, ws string) ([]string, error) {
	for again, busy := false, 0; ; {
		res, err := s.arcs.board.c.Call(ctx, "board.get", map[string]string{"ws": ws}, nil)
		if err != nil {
			return nil, err
		}
		if res.Problem != nil && res.Problem.Code == problem.CodeBusy && busy < 10 {
			busy++
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if res.Status == http.StatusUnauthorized && !again {
			again = true
			s.arcs.board = s.login(leadHandle, s.arcs.password)
			continue
		}
		if !res.OK() {
			return nil, fmt.Errorf("board.get of %s: %d %.200s", ws, res.Status, res.Body)
		}
		var out api.BoardGetOut
		if err := json.Unmarshal(res.Body, &out); err != nil {
			return nil, err
		}
		var keys []string
		for _, col := range out.Columns {
			for _, c := range col.Cards {
				keys = append(keys, c.Key)
			}
		}
		return keys, nil
	}
}
