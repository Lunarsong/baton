package similar_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// suggested is an agent whose commit link on own listed three related open
// tickets, unanswered.
type suggested struct {
	x      *world
	impl   *apitest.Client
	own    string
	listed []string
	titles map[string]string
}

func newSuggested(t *testing.T, engine store.Engine) *suggested {
	t.Helper()
	x := newWorld(t, engine)
	s := &suggested{x: x, impl: x.w.Agent("impl-1", "box-a", "implementer"), titles: map[string]string{}}
	paths := []string{"checkout/totals.go", "checkout/round.go"}
	file := func(title, goal string) string {
		k := x.file(apitest.PA, filing{Title: title, Type: "bug", Goal: goal, Paths: paths})
		s.titles[k] = title
		return k
	}
	s.own = file("Order total off by a cent with two discount codes", "Totals round each line once, before the discount.")
	file("Receipt header breaks when the store name is long", "The header wraps.")
	file("Tax line prints twice on the receipt", "One tax line.")
	file("Gift card balance shown in cents", "It shows in dollars.")
	var out api.LinkAddOut
	s.impl.Call("link.add", apitest.P{"key": s.own}, map[string]any{"idempotency_key": "suggested:commit", "kind": "external",
		"url": "https://git.example.org/acme/shop/commit/abc1234def5678", "url_kind": "commit"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	if out.RelatedOpen == nil || len(out.RelatedOpen.Rows) != 3 {
		t.Fatalf("the commit link's related_open: %+v; want 3 rows", out.RelatedOpen)
	}
	for _, r := range out.RelatedOpen.Rows {
		s.listed = append(s.listed, r.Key)
	}
	return s
}

// version reads key's version.
func (s *suggested) version(t *testing.T, key string) int64 {
	t.Helper()
	var out api.TicketGetOut
	s.x.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Ticket.Version
}

// answer answers one suggestion each way: impl dismisses the first pair,
// links the second fixed-by its ticket, and the lead closes the third.
func (s *suggested) answer(t *testing.T, i int) {
	t.Helper()
	switch i {
	case 0:
		s.impl.Call("similar.dismiss", apitest.P{"key": s.own}, map[string]any{"idempotency_key": "suggested:dismiss", "other": s.listed[0],
			"reason": "Different screens."}).WantSuccess(t)
	case 1:
		s.impl.Call("link.add", apitest.P{"key": s.listed[1]}, map[string]any{"idempotency_key": "suggested:fixed", "kind": "fixed-by",
			"target": s.own, "reason": "The rounding fix covers this total."}).WantStatus(t, http.StatusCreated)
	case 2:
		s.x.lead.Call("ticket.transition", apitest.P{"key": s.listed[2]}, map[string]any{"expected_version": s.version(t, s.listed[2]),
			"to": "wont-fix", "fields": map[string]any{"wont_fix_reason": "Text receipts wait."}}).WantSuccess(t)
	}
}

// TestMayAlsoResolve (find-step plan, section 6; R447): an agent's
// digest.get lists, under may_also_resolve, the related open tickets its
// replies listed that it has not answered, the newest first, each with
// its title and "may also be fixed by your PA-7"; one leaves once it is
// dismissed, linked to the ticket or closed. Another's digest lists none.
func TestMayAlsoResolve(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		s := newSuggested(t, engine)
		other := s.x.w.Agent("impl-2", "box-b", "implementer")
		digest := func(c *apitest.Client) api.DigestPart {
			t.Helper()
			var d api.Digest
			c.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			return d.MayAlsoResolve
		}
		for i := range s.listed {
			p := digest(s.impl)
			want := s.listed[i:]
			if p.Count != len(want) || len(p.Rows) != len(want) {
				t.Fatalf("may_also_resolve with %d answered: %+v; want %v", i, p, want)
			}
			for j, r := range p.Rows {
				if r.Ticket != want[j] || r.Text != s.titles[want[j]] || r.Why != "may also be fixed by your "+s.own {
					t.Errorf("may_also_resolve's row %d: %+v; want %s, %q, may also be fixed by your %s", j, r, want[j], s.titles[want[j]], s.own)
				}
			}
			if p := digest(other); p.Count != 0 || len(p.Rows) != 0 {
				t.Errorf("another agent's may_also_resolve: %+v; want none", p)
			}
			s.answer(t, i)
		}
		if p := digest(s.impl); p.Count != 0 || len(p.Rows) != 0 {
			t.Errorf("may_also_resolve with every one answered: %+v; want none", p)
		}
		s.x.w.Check(t)
	})
}

// TestRelatedNotice (find-step plan, section 6; R447): a day after an
// agent's reply listed related open tickets it has not answered, every
// reply to its session tokens, in a session started since too, carries
// one notice, "PA-12 may also be fixed by your PA-7", for the one listed
// longest ago, until it is answered; then the next one's. Within the day,
// none; past seven days after the listing, none (R448). A held ticket
// behind takes the one notice's slot; once it is released, the related
// notice is back.
func TestRelatedNotice(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		s := newSuggested(t, engine)
		notices := func() []string {
			t.Helper()
			r := s.impl.Call("ticket.get", apitest.P{"key": s.own}, nil).WantStatus(t, http.StatusOK)
			var out struct {
				Notices []string `json:"notices"`
			}
			if err := json.Unmarshal(r.Body, &out); err != nil {
				t.Fatal(err)
			}
			return out.Notices
		}
		s.x.w.Advance(23 * time.Hour)
		if got := notices(); len(got) != 0 {
			t.Errorf("notices within the day: %q; want none", got)
		}
		// Its session has reached its 24-hour limit: the next one is told.
		s.x.w.Advance(2 * time.Hour)
		s.impl = s.impl.SecondSession(t, "implementer")
		related := func(i int) []string { return []string{similar.RelatedNotice(s.listed[i], s.own)} }
		held := s.x.file(apitest.PA, filing{Title: "Refund email has no order number", Type: "bug", Goal: "It names the order."})
		s.impl.Call("claim.take", apitest.P{"key": held}, map[string]any{}).WantSuccess(t)
		s.x.w.Advance(2 * time.Minute)
		if got := notices(); len(got) != 1 || !strings.HasPrefix(got[0], held+": not moved since") {
			t.Errorf("notices with a held ticket behind: %q; want its behind notice alone", got)
		}
		s.impl.Call("claim.release", apitest.P{"key": held}, map[string]any{}).WantSuccess(t)
		for i := range 2 {
			for range 2 {
				if got := notices(); !slices.Equal(got, related(i)) {
					t.Fatalf("notices with %d answered: %q; want %q", i, got, related(i))
				}
			}
			s.answer(t, i)
		}
		// The third, unanswered, 6 days 23 hours after its listing (25 hours
		// and 2 minutes have passed), then 7 days and an hour after it.
		s.x.w.Advance(167*time.Hour - 25*time.Hour - 2*time.Minute)
		s.impl = s.impl.SecondSession(t, "implementer")
		if got := notices(); !slices.Equal(got, related(2)) {
			t.Errorf("notices 6 days 23 hours after the listing: %q; want %q", got, related(2))
		}
		s.x.w.Advance(2 * time.Hour)
		if got := notices(); len(got) != 0 {
			t.Errorf("notices 7 days and an hour after the listing: %q; want none", got)
		}
		s.x.w.Check(t)
	})
}
