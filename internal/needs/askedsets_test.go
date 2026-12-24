package needs_test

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
)

// TestAskedTogether: You asked's questions are read as one set, and each
// row still has its own answer. Two questions on one ticket share its
// newest reply, but an answer to one of them is passed over for the other;
// a withdrawn reply is none; a reopened question's reply is the newest
// since it was asked; an answered one leaves the list once its asker wrote
// on the ticket after the answer by the clock, whatever the entries' order,
// and one on another ticket stays; an answer in another workspace gives the
// row no words. The rows are oldest first over both workspaces.
func TestAskedTogether(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		name := map[string]string{}
		say := func(as string, c *apitest.Client, key, typ string, fields body) string {
			t.Helper()
			w.Advance(time.Minute)
			var out api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":" + typ), "type": typ, "body": "The total is the receipt's.", "fields": fields}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			name[out.Entry.ID] = as
			return out.Entry.ID
		}
		ask := func(as, key, to string) string {
			t.Helper()
			w.Advance(time.Minute)
			id := w.ask(w.impl, key, to)
			name[id] = as
			return id
		}
		set := func(c *apitest.Client, key, id, state string, extra body) {
			t.Helper()
			w.Advance(time.Minute)
			var got api.EntryGetOut
			w.lead.Call("entry.get", apitest.P{"key": key, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			b := body{"expected_version": got.Entry.Version, "state": state}
			for k, v := range extra {
				b[k] = v
			}
			c.Call("entry.set_state", apitest.P{"key": key, "id": id}, b).WantSuccess(t)
		}
		shared, other, away := w.ticket(apitest.PA, "Gift card totals"), w.ticket(apitest.PA, "Refund rows"), w.ticket(apitest.PB, "Tax lines")

		early := say("early", w.impl, other, "note", nil)
		q1, _ := ask("q1", shared, apitest.LeadHandle), ask("q2", shared, "pat")
		say("note", w.lead, shared, "note", nil)
		say("answer to q1", w.coord, shared, "answer", body{"target": q1})
		ask("q3", away, apitest.LeadHandle)
		gone := say("withdrawn", w.lead, away, "note", nil)
		set(w.lead, away, gone, "withdrawn", body{"reason": "Wrong ticket."})
		q4 := ask("q4", away, apitest.LeadHandle)
		say("answer to q4", w.lead, away, "answer", body{"target": q4})
		q5 := ask("q5", other, apitest.LeadHandle)
		say("answer to q5", w.lead, other, "answer", body{"target": q5})

		want := func(what string, rows ...string) {
			t.Helper()
			var got []string
			for _, r := range section(t, needs(t, w.impl, url.Values{"section": {api.SectionAsked}}), api.SectionAsked).Rows {
				line := name[r.Object] + " " + r.State
				if r.Answer != nil {
					line += ": " + name[r.Answer.Entry] + " by " + r.Answer.By
				}
				got = append(got, line)
			}
			if !slices.Equal(got, rows) {
				t.Errorf("%s: You asked lists %q; want %q", what, got, rows)
			}
		}
		want("at first", "q4 answered: answer to q4 by lead", "q5 answered: answer to q5 by lead", "q1 open: answer to q1 by coord-1", "q2 open: note by lead", "q3 open")
		set(w.impl, away, q4, "open", nil)
		say("later", w.pat, away, "note", nil)
		w.exec("UPDATE entry SET resolution = ? WHERE id = ?", `{"entry":"`+q4+`"}`, q5) // q4 is PB's, q5 PA's
		want("q4 reopened", "q5 answered:  by lead", "q1 open: answer to q1 by coord-1", "q2 open: note by lead", "q3 open: later by pat", "q4 open: later by pat")
		// The asker's entry from before q5, written after its answer by the clock.
		w.exec("UPDATE entry SET created_at = ? WHERE id = ?", w.Clock.NowMs(), early)
		want("the asker wrote on q5's ticket since", "q1 open: answer to q1 by coord-1", "q2 open: note by lead", "q3 open: later by pat", "q4 open: later by pat")
	})
}
