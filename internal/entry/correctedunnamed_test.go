package entry_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCorrectedUnnamed (BAT-325): the correction of a question that names no
// one is told once to whom the question goes when it is written: the one
// its ticket is assigned to, the asker's responsible person, or, for a
// person's own, any person; to nobody else, and never to its own writer, who
// is any person too, or holds the role that a question asks. So is its
// withdrawal. Guards corrected_question_audience and corrected_own_class.
func TestCorrectedUnnamed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ana, pat := w.Human("ana", apitest.Member, apitest.PA), w.Human("pat", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.RunBy("ana"))
		who := map[string]*apitest.Client{"lead": w.lead, "impl-1": impl, "ana": ana, "pat": pat}
		bare := w.ticket(w.lead, apitest.PA)
		his := w.ticket(w.lead, apitest.PA)
		w.assign(his, "pat")
		w.labels("pat", "implementer")
		for _, x := range []struct {
			what, key, asker, to, why string
			told                      map[string]string
		}{
			{"on pat's ticket", his, "impl-1", "", api.AskedAssigned, map[string]string{"pat": "a correction of a question to you"}},
			{"on nobody's ticket", bare, "impl-1", "", api.AskedResponsible, map[string]string{"ana": "a correction of a question to you"}},
			{"a person's own", bare, "pat", "", api.AskedAnyHuman, map[string]string{"lead": "a correction of a question to you", "ana": "a correction of a question to you"}},
			{"to a role its asker holds", bare, "pat", "role:implementer", "", map[string]string{"impl-1": "a correction of a question to you"}},
		} {
			id := w.question(who[x.asker], x.key, x.to, "Which currency does the export use?").ID
			has := map[string]string{}
			for h := range x.told {
				has[h] = x.why
			}
			if x.to != "" {
				has[x.asker] = x.why // One who holds the role may answer their own.
			}
			if got := w.waitsOn(id, "lead", "impl-1", "ana", "pat"); fmt.Sprint(got) != fmt.Sprint(has) {
				t.Errorf("%s: the question waits on %v; want %v", x.what, got, has)
			}
			var fix api.EntryAppendOut
			w.try(who[x.asker], x.key, body{"type": "correction", "body": "Which currency does the October export use?", "fields": body{"target": id}}).WantStatus(t, http.StatusCreated).JSON(t, &fix)
			w.toldOf(x.what, who, fix.EventSeq, x.told, "")
			w.set(who[x.asker], x.key, fix.Entry.ID, body{"state": "withdrawn", "expected_version": 1}).WantStatus(t, http.StatusOK)
			w.toldOf(x.what+", taken back", who, fix.EventSeq+1, x.told, " was taken back")
		}
	})
}

// toldOf fails unless the event seq tells each of who why it is addressed to
// them, as told has it with more after it, and nobody else anything.
func (w *world) toldOf(what string, who map[string]*apitest.Client, seq int64, told map[string]string, more string) {
	w.T.Helper()
	for h, c := range who {
		var out api.EventReadOut
		c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(seq - 1)}, "addressed_to": {"me"}}, nil).WantStatus(w.T, http.StatusOK).JSON(w.T, &out)
		var got, want []string
		for _, e := range out.Events {
			got = append(got, e.Why)
		}
		if y := told[h]; y != "" {
			want = []string{y + more}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			w.T.Errorf("%s: %s is told %q; want %q", what, h, got, want)
		}
	}
}
