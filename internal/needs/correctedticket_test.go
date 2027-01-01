package needs_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// listed is entry id in the ticket's entries, of every state, and as it is
// read whole; they must say the same of its state, why and correction.
func (w asks) listed(id string) (api.EntryRow, api.EntryView) {
	w.t.Helper()
	var list api.EntryListOut
	w.lead.CallQuery("entry.list", apitest.P{"key": w.key}, url.Values{"state": {"all"}, "limit": {"200"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &list)
	var got api.EntryGetOut
	w.lead.Call("entry.get", apitest.P{"key": w.key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
	for _, r := range list.Entries {
		if r.ID != id {
			continue
		}
		e := got.Entry
		var tk api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": w.key}, url.Values{"view": {"current"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &tk)
		for _, x := range tk.Current.OpenQuestions {
			if x.ID == id && ((x.Correction == nil) != (r.Correction == nil) || r.Correction != nil && *x.Correction != *r.Correction) {
				w.t.Fatalf("ticket.get says %+v of %s and entry.list %+v", x.Correction, id, r.Correction)
			}
		}
		if r.State != e.State || (r.Why == nil) != (e.Why == nil) || r.Why != nil && *r.Why != *e.Why ||
			(r.Correction == nil) != (e.Correction == nil) || r.Correction != nil && *r.Correction != *e.Correction {
			w.t.Fatalf("entry.list says %+v of %s and entry.get %+v", r, id, e)
		}
		return r, e
	}
	w.t.Fatalf("entry.list has no %s", id)
	return api.EntryRow{}, api.EntryView{}
}

// marked fails unless entry id is as said: current when by is "", else
// collapsed with reason by the entry by.
func (w asks) marked(when, id, reason, by string) {
	w.t.Helper()
	r, e := w.listed(id)
	ok := r.State == api.EntryCurrent && r.Why == nil && e.SupersededBy == "" && e.Closed == nil && len(e.Moves) > 0
	if by != "" {
		ok = r.State == api.EntrySuperseded && r.Why != nil && r.Why.Reason == reason && r.Why.By == by && e.SupersededBy == by
	}
	if !ok {
		w.t.Fatalf("%s: the entry is %+v, superseded by %q; want %q by %q", when, r, e.SupersededBy, reason, by)
	}
}

// TestTakenBackTicket (BAT-325): once the correction that took an entry's
// place is withdrawn, the ticket's entries say what every list says: the
// entry is current again, and its writer may withdraw it; or, while another
// correction of it holds, corrected by that one; or superseded by the
// status written meanwhile. The ticket's assigned are told of the
// withdrawal, and not of the entry as well. Guards taken_back_current and
// event_unaddressed.
func TestTakenBackTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		note := w.add(w.impl, "note", "It is ready on Tuesday.", nil)
		first := w.correct(w.lead, note, "It is ready on Thursday.")
		second := w.correct(w.lead, first, "It is ready on Friday.")
		w.marked("corrected", note, "corrected", first)
		w.marked("its correction corrected", first, "corrected", second)
		w.set(w.lead, second, "withdrawn", nil)
		w.marked("the second taken back", first, "", "")
		w.marked("the first holds", note, "corrected", first)
		w.set(w.lead, first, "withdrawn", body{"expected_version": 3})
		w.marked("both taken back", note, "", "")

		// Two corrections of one entry: the one that holds is named.
		older, newer := w.correct(w.lead, note, "On Monday."), w.correct(w.lead, note, "On Wednesday.")
		w.marked("corrected twice", note, "corrected", older)
		w.set(w.lead, older, "withdrawn", nil)
		w.marked("the older taken back", note, "corrected", newer)
		w.redact(newer)
		w.marked("the newer redacted", note, "corrected", newer)
		w.set(w.lead, newer, "withdrawn", nil)
		w.marked("both taken back again", note, "", "")

		// A status written while the one before was corrected stays the
		// ticket's one current status.
		status := w.add(w.impl, "status", "Half of it runs.", nil)
		fix := w.correct(w.impl, status, "A third of it runs.")
		now := w.add(w.impl, "status", "All of it runs.", nil)
		w.set(w.impl, fix, "withdrawn", nil)
		w.marked("a newer status", status, "superseded", now)
		w.marked("the newer status", now, "", "")
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": w.key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		w.lead.Call("ticket.update", apitest.P{"key": w.key}, body{"expected_version": g.Ticket.Version, "assignees": []string{"impl-1"}}).WantSuccess(t)
		fix = w.correct(w.lead, note, "On Sunday.")
		at := w.head()
		w.set(w.lead, fix, "withdrawn", nil)
		w.marked("taken back on an assigned ticket", note, "", "")
		w.told("taken back on an assigned ticket", w.impl, at, "your ticket")
		w.Check(t)
	})
}

// TestCorrectionListed (BAT-325): entry.list and entry.get say of a
// question which correction's words hold: the newest that is not withdrawn,
// one of a correction too, what is left of one that was redacted, and the
// same once the question is answered (BAT-326). Guard list_correction.
func TestCorrectionListed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		says := func(when, id, words string) {
			t.Helper()
			r, _ := w.listed(q)
			if r.Excerpt != "Shall I send it on Tuesday?" || (r.Correction == nil) != (id == "") {
				t.Fatalf("%s: the question is listed as %+v; want its own words, corrected by %q", when, r, id)
			}
			if c := r.Correction; c != nil && (c.ID != id || !strings.HasPrefix(c.Excerpt, words) || c.Author != "lead" || c.CreatedAt <= r.CreatedAt || c.Seq <= r.Seq) {
				t.Fatalf("%s: its correction is %+v; want %s with %q", when, c, id, words)
			}
		}
		says("asked", "", "")
		first := w.correct(w.lead, q, "I mean Thursday.")
		says("corrected", first, "I mean Thursday.")
		second := w.correct(w.lead, first, "Or Friday, "+strings.Repeat("if it is ready ", 60))
		says("its correction corrected", second, "Or Friday, if it is ready")
		if r, _ := w.listed(q); !r.Correction.Truncated || len(r.Correction.Excerpt) > 360 {
			t.Fatalf("a long correction is %+v; want it cut", r.Correction)
		}
		w.set(w.lead, second, "withdrawn", nil)
		says("the second taken back", first, "I mean Thursday.")
		w.redact(first)
		says("redacted", first, "redacted by ")
		third := w.correct(w.lead, q, "I mean Monday.")
		w.add(w.pat, "answer", "Yes.", body{"target": q})
		says("answered", third, "I mean Monday.")
		w.set(w.lead, third, "withdrawn", nil)
		says("taken back once answered", first, "redacted by ")

		// One that opens by quoting the words it corrects gives its own first.
		q = w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		says("quoting", w.correct(w.lead, q, "> Shall I send it on Tuesday, "+strings.Repeat("as it was ", 60)+"\n\nI mean Sunday."), "I mean Sunday.")
		w.Check(t)
	})
}
