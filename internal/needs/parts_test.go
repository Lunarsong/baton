package needs_test

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/config"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// needs.get under load (R225): needs.get reads the owed rows, then Review,
// then You asked, then Check and FYI, each later part on what is left of the read
// limit less a fifth of it. A part slowed by a statement that never ends on
// its own runs out: it is named in unread, counts 0 and is left out of the
// one count, and the read ends cleanly, with its transaction rolled back
// and, on PostgreSQL, no connection closed. The owed rows running out fail
// the read as before: 503 busy, whose fix names the read limit's setting to
// an operator alone.
func TestNeedsUnderLoad(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng, apitest.WithConfig(func(c *config.Config) { c.ReadTimeout = 2 * time.Second }))
		// lead is asked one decision and asked pat one: Decide 1, You asked 1.
		w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		w.raise(w.lead, apitest.PA, "pat", nil)
		w.redactedNote(apitest.PA)
		whole := needs(t, w.lead, nil)
		if whole.Counts.Decide != 1 || whole.Counts.Asked != 1 || len(whole.Unread) != 0 {
			t.Fatalf("unslowed: counts %+v, unread %v; want Decide 1, You asked 1, nothing unread", whole.Counts, whole.Unread)
		}
		pool := w.Store().R.Raw()
		read := func(t *testing.T, c *apitest.Client, part string, q url.Values, want ...string) api.NeedsGetOut {
			t.Helper()
			needspkg.SlowPart(t, eng, part)
			before := w.Store().Connects()
			out := needsOnce(t, c, q)
			if !reflect.DeepEqual(out.Unread, want) {
				t.Errorf("%s slowed, %v: unread %v, want %v", part, q, out.Unread, want)
			}
			if n := pool.Stats().InUse; n != 0 {
				t.Errorf("%s slowed: %d reader connections still in use: the read's transaction did not end", part, n)
			}
			if after := w.Store().Connects(); eng == store.Postgres && after != before {
				t.Errorf("%s slowed: the reader pool opened %d connections: a part was stopped by closing its connection", part, after-before)
			}
			return out
		}
		t.Run("check", func(t *testing.T) {
			// A person's Finished is read after every part, so a slowed
			// part leaves it unread too.
			out := read(t, w.lead, "check", nil, api.SectionCheck, api.SectionFYI, api.SectionFinished)
			if out.Counts.Decide != 1 || out.Counts.Asked != 1 || out.Counts.Check != 0 || out.Counts.Total != whole.Counts.Total-whole.Counts.Check {
				t.Errorf("Check slowed: counts %+v; want the owed rows and You asked as unslowed (%+v), Check left out", out.Counts, whole.Counts)
			}
			if len(out.Sections) == 0 || len(out.Sections[0].Rows) != 1 || len(out.Sections[0].Asked) != 1 {
				t.Errorf("Check slowed: sections %+v; want Decide's row and You asked", out.Sections)
			}
			counts := read(t, w.lead, "check", url.Values{"fields": {"counts"}}, api.SectionCheck, api.SectionFYI, api.SectionFinished)
			if counts.Counts.Decide != 1 {
				t.Errorf("Check slowed, counts alone: %+v", counts.Counts)
			}
		})
		t.Run("review", func(t *testing.T) {
			// Review is a part of its own: the owed rows show without it, for
			// a person and an agent, on the page and in the count.
			out := read(t, w.lead, "review", nil, api.SectionReview, api.SectionAsked, api.SectionCheck, api.SectionFYI, api.SectionFinished)
			if out.Counts.Decide != 1 || out.Counts.Review != 0 || out.Counts.Total != 1 || len(out.Sections) == 0 || len(out.Sections[0].Rows) != 1 {
				t.Errorf("Review slowed: counts %+v, sections %+v; want Decide's one row counted and shown", out.Counts, out.Sections)
			}
			if out := read(t, w.lead, "review", url.Values{"fields": {"counts"}}, api.SectionReview, api.SectionAsked, api.SectionCheck, api.SectionFYI, api.SectionFinished); out.Counts.Decide != 1 || out.Redactions != 1 {
				t.Errorf("Review slowed, counts alone: %+v, %d redactions; want the one there was", out.Counts, out.Redactions)
			}
			read(t, w.impl, "review", nil, api.SectionReview, api.SectionAsked, api.SectionCheck, api.SectionFYI)
		})
		t.Run("asked", func(t *testing.T) {
			out := read(t, w.lead, "asked", nil, api.SectionAsked, api.SectionCheck, api.SectionFYI, api.SectionFinished)
			if out.Counts.Decide != 1 || out.Counts.Asked != 0 {
				t.Errorf("You asked slowed: counts %+v; want Decide 1, You asked left out", out.Counts)
			}
			// An agent's Check and FYI, its document mentions (R365), are
			// read after You asked, so they are unread with it.
			read(t, w.impl, "asked", nil, api.SectionAsked, api.SectionCheck, api.SectionFYI)
			if eng == store.Postgres {
				// The server stops You asked before the part's end: Check is
				// left unread, never read on the aborted transaction.
				needspkg.SlowPart(t, eng, "asked", "SELECT set_config('statement_timeout', '50', true)")
				if out := needsOnce(t, w.lead, nil); !reflect.DeepEqual(out.Unread, []string{api.SectionAsked, api.SectionCheck, api.SectionFYI, api.SectionFinished}) {
					t.Errorf("You asked stopped early: unread %v", out.Unread)
				}
			}
		})
		t.Run("section", func(t *testing.T) {
			// A section read reads its own part first: Check, with the owed
			// rows and You asked after it.
			out := read(t, w.lead, "owed", url.Values{"section": {api.SectionCheck}},
				api.SectionDecide, api.SectionRatify, api.SectionApprove, api.SectionAnswer, api.SectionUnblock, api.SectionReview, api.SectionAsked, api.SectionFinished)
			review := read(t, w.lead, "owed", url.Values{"section": {api.SectionReview}},
				api.SectionDecide, api.SectionRatify, api.SectionApprove, api.SectionAnswer, api.SectionUnblock, api.SectionAsked, api.SectionCheck, api.SectionFYI, api.SectionFinished)
			if len(review.Sections) != 1 || review.Sections[0].Section != api.SectionReview {
				t.Errorf("section=review, owed slowed: sections %+v; want Review's", review.Sections)
			}
			if len(out.Sections) != 1 || out.Sections[0].Section != api.SectionCheck {
				t.Errorf("section=check, owed slowed: sections %+v; want Check's", out.Sections)
			}
			asked := read(t, w.lead, "check", url.Values{"section": {api.SectionAsked}}, api.SectionCheck, api.SectionFYI, api.SectionFinished)
			if len(asked.Sections) != 1 || asked.Sections[0].Section != api.SectionAsked || len(asked.Sections[0].Rows) != 1 {
				t.Errorf("section=asked: sections %+v; want You asked's one row", asked.Sections)
			}
		})
		t.Run("owed", func(t *testing.T) {
			needspkg.SlowPart(t, eng, "owed")
			p := w.pat.CallQuery("needs.get", nil, nil, nil).WantProblem(t, http.StatusServiceUnavailable, "busy")
			if p.Fix != "Retry in a moment." {
				t.Errorf("a member's busy fix is %q", p.Fix)
			}
			p = w.lead.CallQuery("needs.get", nil, nil, nil).WantProblem(t, http.StatusServiceUnavailable, "busy")
			if !strings.Contains(p.Fix, "--read-timeout") || !strings.HasPrefix(p.Fix, "Retry in a moment.") {
				t.Errorf("an operator's busy fix is %q; want it to name --read-timeout", p.Fix)
			}
		})
	})
}

// A read slower than the read limit arrives whole when it asks for longer
// (Baton-Read-Limit), as the web's quiet retry does: the Dashboard's page
// and its count. A section asked for alone has that long for itself, and
// the counts of the others take none of it.
func TestNeedsLongRead(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng, apitest.WithConfig(func(c *config.Config) { c.ReadTimeout = time.Second }))
		w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		w.raise(w.lead, apitest.PA, "pat", nil)
		w.awaitingApproval(apitest.PA, "Checkout flow")
		whole := needs(t, w.lead, nil)
		long := w.lead.AskingFor(30)

		// The rows that must be read take 1.5 s, and each later part a while.
		needspkg.PartTakes(t, 1500*time.Millisecond, "owed", "check")
		w.lead.CallQuery("needs.get", nil, nil, nil).WantProblem(t, http.StatusServiceUnavailable, "busy")
		for _, q := range []url.Values{nil, {"fields": {"counts"}}} {
			out := needsOnce(t, long, q)
			if len(out.Unread) != 0 || out.Counts != whole.Counts {
				t.Errorf("%v, a long read: unread %v, counts %+v; want everything read, %+v", q, out.Unread, out.Counts, whole.Counts)
			}
		}

		// Check alone, asked for: its rows arrive, and the rest is not read
		// past the read limit.
		check := url.Values{"section": {api.SectionCheck}}
		w.lead.CallQuery("needs.get", nil, check, nil).WantProblem(t, http.StatusServiceUnavailable, "busy")
		begin := time.Now()
		out := needsOnce(t, long, check)
		if d := time.Since(begin); d > 2500*time.Millisecond {
			t.Errorf("section=check, a long read of 1.5 s, took %v: the owed rows' 1.5 s with it", d)
		}
		if len(out.Sections) != 1 || out.Sections[0].Section != api.SectionCheck || slices.Contains(out.Unread, api.SectionCheck) {
			t.Errorf("section=check, a long read: sections %+v, unread %v; want Check read", out.Sections, out.Unread)
		}
		if !slices.Contains(out.Unread, api.SectionDecide) || out.Counts.Decide != 0 {
			t.Errorf("section=check, a long read past the read limit: unread %v, counts %+v; want the owed rows named unread", out.Unread, out.Counts)
		}
		// Approve alone: its row says its ticket's type, read after the
		// others were passed over.
		out = needsOnce(t, long, url.Values{"section": {api.SectionApprove}})
		if len(out.Sections) != 1 || len(out.Sections[0].Rows) != 1 || out.Sections[0].Rows[0].TicketType == "" {
			t.Errorf("section=approve, a long read: sections %+v; want its row with its ticket's type", out.Sections)
		}
		// With time left within the read limit, the others are counted as ever.
		needspkg.PartTakes(t, 0)
		if out := needs(t, long, check); len(out.Unread) != 0 || out.Counts != whole.Counts {
			t.Errorf("section=check, a quick long read: unread %v, counts %+v; want %+v", out.Unread, out.Counts, whole.Counts)
		}
	})
}
