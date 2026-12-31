package needs_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCorrected (BAT-316): a correction is for whoever the entry it
// corrects was for. lead's reply to impl-1's note, and pat's answer to
// lead's question and to impl-1's, are corrected: FYI has one row for each,
// with the newest correction's words and what it corrects, for a person and
// for an agent; one marked read before is there again; whichever entry the
// second correction names, the first goes; a withdrawn correction gives way
// to the one before. The event is addressed to them and says why; the
// writer, and everyone who is only assigned to the ticket, have no row, and
// a correction of a note that was for nobody has none. You asked, and an
// agent's news, give the answer's new words. Guards corrected_audience,
// corrected_fyi, corrected_once, corrected_for_me, corrected_asked and
// corrected_why.
func TestCorrected(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		add := func(c *apitest.Client, typ, text, target string) string {
			t.Helper()
			w.Advance(time.Minute)
			b := body{"idempotency_key": w.key(key + ":" + typ), "type": typ, "body": text}
			switch {
			case typ == api.EntryQuestion:
				b["fields"] = body{"addressee": target}
			case target != "":
				b["fields"] = body{"target": target}
			}
			var out api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		fyi := func(c *apitest.Client) (rows []api.CheckRow) {
			t.Helper()
			for _, r := range section(t, needs(t, c, nil), api.SectionFYI).Checks {
				if r.Source != api.CheckReply {
					rows = append(rows, r)
				}
			}
			return rows
		}
		want := func(when string, c *apitest.Client, rows ...string) {
			t.Helper()
			got := []string{}
			for _, r := range fyi(c) {
				got = append(got, strings.TrimSpace(fmt.Sprintf("%s %s %s", r.Source, r.Corrects, r.Actor))+": "+r.What)
			}
			if fmt.Sprint(got) != fmt.Sprint(append([]string{}, rows...)) {
				t.Fatalf("%s: FYI %q; want %q", when, got, rows)
			}
		}
		head := func() int64 {
			t.Helper()
			return needs(t, w.lead, nil).Heads[apitest.PA]
		}
		why := func(when string, c *apitest.Client, after int64, whys ...string) {
			t.Helper()
			var out api.EventReadOut
			c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(after)}, "addressed_to": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			got := []string{}
			for _, e := range out.Events {
				got = append(got, e.Why)
			}
			if fmt.Sprint(got) != fmt.Sprint(append([]string{}, whys...)) {
				t.Fatalf("%s: woke for %q; want %q", when, got, whys)
			}
		}

		// A reply to an agent's note, corrected twice, the second time by the
		// reply again and then by the correction.
		mine := add(w.impl, "note", "The export drops refunds.", "")
		reply := add(w.lead, "note", "Delete the old rows first.", mine)
		want("a reply", w.impl, "replied  lead: Delete the old rows first.")
		w.impl.Call("fyi.read", apitest.P{"ws": apitest.PA}, body{"seq": head()}).WantStatus(t, http.StatusOK)
		want("read", w.impl)
		at := head()
		first := add(w.lead, "correction", "Do not delete them.", reply)
		why("a corrected reply", w.impl, at, "a correction of a reply to you")
		why("its writer", w.lead, at)
		want("a corrected reply, read before", w.impl, "replied note lead: Do not delete them.")
		add(w.lead, "correction", "Delete those of May.", reply)
		want("the reply corrected again", w.impl, "replied note lead: Delete those of May.")
		at = head()
		third := add(w.lead, "correction", "Delete those of June.", first)
		why("a correction of a correction", w.impl, at, "a correction of a reply to you")
		want("the correction corrected", w.impl, "replied note lead: Delete those of June.")
		w.lead.Call("entry.set_state", apitest.P{"key": key, "id": third}, body{"expected_version": 1, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
		want("that withdrawn", w.impl, "replied note lead: Delete those of May.")
		want("somebody else", w.coord)

		// Assigned to the ticket, coord-1 is told of each entry there, and
		// has no row for what was not for it.
		var got api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": got.Ticket.Version, "assignees": []string{"coord-1"}}).WantSuccess(t)
		at = head()
		nobodys := add(w.lead, "note", "The run is on Monday.", "")
		add(w.lead, "correction", "On Tuesday.", nobodys)
		why("the assigned", w.coord, at, "your ticket", "your ticket")
		why("a note for nobody", w.impl, at)
		want("the assigned, not told", w.coord)

		// An entry that mentions, corrected without the handle.
		at = head()
		named := add(w.lead, "note", "@coord-1 merge it.", "")
		add(w.lead, "correction", "Do not merge it.", named)
		why("a mention corrected", w.coord, at, "a mention", "a correction of a note that mentions you")
		want("a mention corrected", w.coord, "mention note lead: Do not merge it.")

		// An answer to a person's question, and to an agent's.
		q := add(w.lead, "question", "Which day?", "pat")
		answer := add(w.pat, "answer", "The day of the order.", q)
		want("an answer", w.lead)
		at = head()
		fix := add(w.pat, "correction", "The day the money went back.", answer)
		why("a corrected answer", w.lead, at, "a correction of an answer to you")
		want("a corrected answer", w.lead, "replied answer pat: The day the money went back.")
		asked := needs(t, w.lead, url.Values{"section": {api.SectionAsked}}).Sections[0].Rows
		if len(asked) != 1 || asked[0].Answer == nil || asked[0].Answer.Text != "The day the money went back." || asked[0].Answer.Entry != answer || asked[0].Answer.Correction != fix || asked[0].Answer.Corrected <= asked[0].Answer.Written {
			t.Fatalf("You asked %+v; want the correction's words on answer %s", asked, answer)
		}
		since := here(t, w, apitest.PA)
		q = add(w.impl, "question", "Net or gross?", "pat")
		answer = add(w.pat, "answer", "Gross.", q)
		add(w.pat, "correction", "Net.", answer)
		told := section(t, news(t, w.impl, since), api.SectionNews).Checks
		if len(told) != 1 || told[0].What != "Net." || told[0].Object != answer {
			t.Fatalf("news %+v; want the answer with its correction's words", told)
		}
		want("an agent's answer corrected", w.impl, "replied note lead: Delete those of May.", "replied answer pat: Net.")

		// A question still open, whose reply was corrected.
		q = add(w.lead, "question", "Is it in?", "impl-1")
		note := add(w.pat, "note", "Nearly.", "")
		add(w.pat, "correction", "It is in.", note)
		for _, r := range needs(t, w.lead, url.Values{"section": {api.SectionAsked}}).Sections[0].Rows {
			if r.Object == q && (r.Answer == nil || r.Answer.Text != "It is in." || r.Answer.Entry != note) {
				t.Fatalf("the open question's reply %+v; want its correction's words", r.Answer)
			}
		}
	})
}
