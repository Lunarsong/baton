package claim_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestHandedOffWaits (R384, R389): a ticket handed off and released in an
// active state reads handed_off, a claim flag of its own, on its card, is
// not Not moved on its card or its view, and gives nobody a Check row; once
// it has waited BehindCheckAfter with nobody taking it, it is Not moved ·
// handed off on the card and in the responsible person's Check, whose row
// says "impl-1 handed it off a day ago and nobody picked it up", and it
// keeps handed_off until someone takes it. One that someone took after the
// hand-off is neither, its claim lapsed or not.
func TestHandedOffWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		lead := w.Lead()
		handOff := func(n int) string {
			t.Helper()
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
			a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": key, "stopped_at": "The parser is half done.",
				"release": true}).WantSuccess(t)
			return key
		}
		waiting, taken := handOff(1), handOff(2)
		w.Clock.Advance(time.Minute)
		take(b, taken, nil).WantSuccess(t)

		card := func(key string) api.Card {
			t.Helper()
			var out api.BoardGetOut
			lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, col := range out.Columns {
				for _, k := range col.Cards {
					if k.Key == key {
						return k
					}
				}
			}
			t.Fatalf("no card %s", key)
			return api.Card{}
		}
		view := func(key string) api.TicketFlags {
			t.Helper()
			var out api.TicketGetOut
			lead.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Current.Flags
		}
		said := ""
		checked := func(key string) bool {
			t.Helper()
			var out api.NeedsGetOut
			lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, s := range out.Sections {
				for _, r := range s.Checks {
					if r.Source == api.CheckBehind && r.Ticket == key {
						said = r.What
						return r.Code == api.BehindHandoff
					}
				}
			}
			return false
		}

		w.Clock.Advance(9 * time.Hour)
		if k, f := card(waiting), view(waiting); k.Behind != "" || !slices.Contains(k.ClaimFlags, api.FlagHandedOff) ||
			f.Behind != nil || checked(waiting) {
			t.Fatalf("handed off 9 hours ago: card %q %v, view %+v", k.Behind, k.ClaimFlags, f.Behind)
		}
		w.Clock.Advance(ticket.BehindCheckAfter - 9*time.Hour + time.Minute)
		if k, f := card(waiting), view(waiting); k.Behind != api.BehindHandoff || !slices.Contains(k.ClaimFlags, api.FlagHandedOff) ||
			f.Behind == nil || !checked(waiting) || said != "impl-1 handed it off a day ago and nobody picked it up" {
			t.Fatalf("handed off a day ago: card %q %v, view %+v, checked %v %q", k.Behind, k.ClaimFlags, f.Behind, checked(waiting), said)
		}
		// The agent's digest, in a new session, names who handed it off, for
		// the one wording (R389).
		var d api.Digest
		a.SecondSession(t, "implementer").Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if i := slices.IndexFunc(d.Behind.Rows, func(r api.DigestRow) bool { return r.Ticket == waiting }); i < 0 ||
			d.Behind.Rows[i].Why != api.BehindHandoff || d.Behind.Rows[i].By != "impl-1" {
			t.Fatalf("handed off a day ago: digest behind %+v", d.Behind.Rows)
		}
		// Three days on, nobody has taken it: it still waits, handed off (R389).
		w.Clock.Advance(48 * time.Hour)
		if k := card(waiting); k.Behind != api.BehindHandoff || !slices.Contains(k.ClaimFlags, api.FlagHandedOff) {
			t.Fatalf("handed off three days ago: card %q %v", k.Behind, k.ClaimFlags)
		}
		if k := card(taken); k.Behind != "" || slices.Contains(k.ClaimFlags, api.FlagHandedOff) {
			t.Fatalf("taken after its hand-off: card %q %v", k.Behind, k.ClaimFlags)
		}
	})
}
