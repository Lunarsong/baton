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
// person's own, any person; to nobody else. Guard
// corrected_question_audience.
func TestCorrectedUnnamed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ana, pat := w.Human("ana", apitest.Member, apitest.PA), w.Human("pat", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.RunBy("ana"))
		who := map[string]*apitest.Client{"lead": w.lead, "impl-1": impl, "ana": ana, "pat": pat}
		bare := w.ticket(w.lead, apitest.PA)
		his := w.ticket(w.lead, apitest.PA)
		w.assign(his, "pat")
		for _, x := range []struct {
			what, key, asker, why string
			told                  map[string]string
		}{
			{"on pat's ticket", his, "impl-1", api.AskedAssigned, map[string]string{"pat": "a correction of a question to you"}},
			{"on nobody's ticket", bare, "impl-1", api.AskedResponsible, map[string]string{"ana": "a correction of a question to you"}},
			{"a person's own", bare, "pat", api.AskedAnyHuman, map[string]string{"lead": "a correction of a question to you", "ana": "a correction of a question to you"}},
		} {
			id := w.question(who[x.asker], x.key, "", "Which currency does the export use?").ID
			has := map[string]string{}
			for h := range x.told {
				has[h] = x.why
			}
			if got := w.waitsOn(id, "lead", "impl-1", "ana", "pat"); fmt.Sprint(got) != fmt.Sprint(has) {
				t.Errorf("%s: the question waits on %v; want %v", x.what, got, has)
			}
			var fix api.EntryAppendOut
			w.try(who[x.asker], x.key, body{"type": "correction", "body": "Which currency does the October export use?", "fields": body{"target": id}}).WantStatus(t, http.StatusCreated).JSON(t, &fix)
			for h, c := range who {
				// What is addressed to any person is so to each, a person who
				// wrote it too, as the event of a question to any_human is.
				if x.why == api.AskedAnyHuman && h == x.asker {
					continue
				}
				var out api.EventReadOut
				c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(fix.EventSeq - 1)}, "addressed_to": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
				var got, want []string
				for _, e := range out.Events {
					got = append(got, e.Why)
				}
				if y := x.told[h]; y != "" {
					want = []string{y}
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("%s: %s is told %q; want %q", x.what, h, got, want)
				}
			}
		}
	})
}
