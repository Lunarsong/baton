package pickup_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCorrectedQuestionSentOn (BAT-325): a question an agent did not pick up
// in time is with the agent and with its person, and the first answer
// settles it: corrected then, each of the two is told of it once, and each
// one's row in Answer has the new words; its writer is not told. Guard
// corrected_question_audience.
func TestCorrectedQuestionSentOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(11 * time.Minute)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupPassed {
			t.Fatalf("the lead's item is %+v; want passed", it)
		}
		var fix api.EntryAppendOut
		x.ana.Call("entry.append", apitest.P{"key": x.key}, body{"idempotency_key": x.idem("fix"), "type": "correction",
			"body": "Which rounding, of the total?", "fields": body{"target": id}}).WantStatus(t, http.StatusCreated).JSON(t, &fix)
		for who, c := range map[string]*apitest.Client{"the agent": x.impl, "its person": x.w.Lead(), "its writer": x.ana} {
			var out api.EventReadOut
			c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(fix.EventSeq - 1)}, "addressed_to": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, e := range out.Events {
				got = append(got, e.Why)
			}
			want := "[a correction of a question to you]"
			if c == x.ana {
				want = "[]"
			}
			if fmt.Sprint(got) != want {
				t.Errorf("%s is told %q; want %s", who, got, want)
			}
			if c == x.ana {
				continue
			}
			var owed api.OwedListOut
			c.CallQuery("owed.list", nil, url.Values{"section": {"answer"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &owed)
			if len(owed.Rows) != 1 || owed.Rows[0].Object != id || owed.Rows[0].What != "Which rounding, of the total?" || owed.Rows[0].Correction != fix.Entry.ID {
				t.Errorf("%s has %+v in Answer; want the question once, with its new words", who, owed.Rows)
			}
		}
	})
}
