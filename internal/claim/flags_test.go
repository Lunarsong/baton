package claim_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestClaimFlags (ruling 21, appendix A4): board.get's cards carry the
// claim flags, and ticket.list's flag= lists the tickets with one
// (claim_flags). An agent quiet for half the idle limit is idle, dated; an
// active ticket whose claim ran out with no hand-off is stranded; one never
// claimed is unheld; one released parked with its wait open is parked, and
// a day later never stale, while the unheld one is, dated a day after it
// entered its state.
func TestClaimFlags(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()
		inProgress := func(n int, c *apitest.Client, ttl int) (string, api.ClaimOut) {
			t.Helper()
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			var out api.ClaimOut
			if c == nil {
				move(t, lead, key, 2, "in-progress")
				return key, out
			}
			take(c, key, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": ttl}).WantSuccess(t).JSON(t, &out)
			return key, out
		}
		idle, _ := inProgress(1, a, 7200)
		stranded, _ := inProgress(2, a, 60)
		unheld, _ := inProgress(3, nil, 0)
		parked, _ := inProgress(4, a, 7200)
		a.Call("handoff.write", apitest.P{"key": parked}, body{"idempotency_key": "ho-park", "stopped_at": "Waiting on the unheld ticket."}).WantSuccess(t)
		a.Call("wait.add", apitest.P{"key": parked}, body{"idempotency_key": "wait-park", "kind": "ticket", "target": unheld}).WantSuccess(t)
		a.Call("claim.release", apitest.P{"key": parked}, body{"park": true}).WantSuccess(t)
		start := w.Clock.NowMs()

		cards := func() map[string]api.Card {
			t.Helper()
			var out api.BoardGetOut
			lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			m := map[string]api.Card{}
			for _, col := range out.Columns {
				for _, k := range col.Cards {
					m[k.Key] = k
				}
			}
			return m
		}
		listed := func(flag string) []string {
			t.Helper()
			var out api.TicketListOut
			lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"flag": {flag}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, r := range out.Tickets {
				keys = append(keys, r.Key)
			}
			slices.Sort(keys)
			return keys
		}

		w.Clock.Advance(61 * time.Minute)
		m := cards()
		for key, want := range map[string][]string{idle: {"idle"}, stranded: {"quiet"}, unheld: {"unheld"}, parked: {"parked"}} {
			if !slices.Equal(m[key].ClaimFlags, want) {
				t.Errorf("%s's flags after an hour: %v, want %v", key, m[key].ClaimFlags, want)
			}
		}
		if got, want := m[idle].IdleSince, start+3600*1000; got > want || got < want-60*1000 {
			t.Errorf("idle_since %d, want about %d", got, want)
		}
		for flag, want := range map[string][]string{"idle": {idle}, "quiet": {stranded}, "stranded": nil, "unheld": {unheld}, "parked": {parked}, "stale": nil} {
			if got := listed(flag); !slices.Equal(got, want) {
				t.Errorf("flag=%s lists %v, want %v", flag, got, want)
			}
		}

		w.Clock.Advance(24 * time.Hour)
		m = cards()
		if !slices.Contains(m[unheld].ClaimFlags, "stale") || m[unheld].StaleSince == 0 || m[unheld].StaleSince > w.Clock.NowMs()-60*60*1000 {
			t.Errorf("an unheld ticket a day later: %v, stale since %d", m[unheld].ClaimFlags, m[unheld].StaleSince)
		}
		if slices.Contains(m[parked].ClaimFlags, "stale") {
			t.Errorf("a parked ticket a day later: %v", m[parked].ClaimFlags)
		}
	})
}

// TestClaimFlagsByState: the claim flags and the hand-off mark are read in
// every state that may raise them, an arc's own among them, and a ticket in
// review left alone is stale after stale_review_s. The arc is in Shaping:
// one being built has no hand-off mark (BAT-283).
func TestClaimFlagsByState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()
		arc, review := newTicket(t, w, 1), newTicket(t, w, 2)
		set := func(key, typ, state string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET type = ?, state = ? WHERE workspace_id = ? AND ? = '"+apitest.PA+"-' || number",
				typ, state, w.WS(apitest.PA), key); err != nil {
				t.Fatal(err)
			}
		}
		set(arc, "arc", "shaping")
		set(review, "task", "in-review")
		w.Clock.Advance(time.Minute)
		take(a, arc, nil).WantSuccess(t)
		a.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": "ho-arc", "stopped_at": "Two parts are left.", "release": true}).WantSuccess(t)
		w.Clock.Advance(73 * time.Hour)
		for flag, want := range map[string][]string{"stale": {arc, review}, "unheld": {arc}} {
			var out api.TicketListOut
			lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"flag": {flag}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, r := range out.Tickets {
				got = append(got, r.Key)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("flag=%s lists %v, want %v", flag, got, want)
			}
		}
		var out api.NeedsGetOut
		lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Sections) != 1 || !slices.ContainsFunc(out.Sections[0].Checks, func(r api.CheckRow) bool { return r.Ticket == arc && r.Code == api.BehindHandoff }) {
			t.Errorf("no Check row says %s was handed off: %+v", arc, out.Sections)
		}
	})
}

// TestFlagCursor: a flag= page's cursor carries its flag in the query's
// print, so the next page sent under another flag, or none, is refused as
// a cursor of other filters is.
func TestFlagCursor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var keys []string
		for n := 1; n <= 2; n++ {
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			move(t, lead, key, 2, "in-progress")
			keys = append(keys, key)
		}
		page := func(flag, cursor string) *apitest.Response {
			q := url.Values{"limit": {"1"}}
			if flag != "" {
				q.Set("flag", flag)
			}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			return lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil)
		}
		var p1, p2 api.TicketListOut
		page("unheld", "").WantStatus(t, http.StatusOK).JSON(t, &p1)
		if len(p1.Tickets) != 1 || p1.NextCursor == "" {
			t.Fatalf("flag=unheld's first page: %d rows, cursor %q", len(p1.Tickets), p1.NextCursor)
		}
		page("idle", p1.NextCursor).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		page("", p1.NextCursor).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		page("unheld", p1.NextCursor).WantStatus(t, http.StatusOK).JSON(t, &p2)
		if len(p2.Tickets) != 1 || p2.Tickets[0].Key != keys[1] {
			t.Errorf("flag=unheld's second page: %+v, want %s", p2.Tickets, keys[1])
		}
	})
}
