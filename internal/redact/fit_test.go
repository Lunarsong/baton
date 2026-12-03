package redact_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// fitScripts are the golden tests' four scripts (R14): Latin, a three-byte
// script, quote-heavy text with a control character, and a six-byte escape
// throughout.
var fitScripts = []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"escaped", "\"\\<&\x01"}, {"control", "\x01"}}

func fitText(tag, script string, n int) string {
	r, f := []rune(tag), []rune(script)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// TestGoldenSizesRedact holds redaction's answers to their budgets at the
// write limits (slice 4 plan, section 5: redact_fit), in the four scripts:
// a plan of 50 targets, each an entry's text that ten other entries hold
// too, in their rows and their events, is at most 8 KB, listing 20 places
// and 20 occurrences at most and counting them all; its apply, with six observers each reporting a line
// of 300 characters, is at most 1 KB, with at most five of their lines,
// as many as fit, the redaction's record keeping every one.
func TestGoldenSizesRedact(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		defer redact.SavedObservers()()
		script := ""
		for i := 0; i < 6; i++ {
			redact.Observe(fmt.Sprintf("copies-%d", i), func(_ *core.Cmd, r redact.Redacted) ([]string, error) {
				return []string{fitText(fmt.Sprintf("copies-%d: %d targets ", i, len(r.Targets)), script, 300)}, nil
			})
		}
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		for _, s := range fitScripts {
			t.Run(s.name, func(t *testing.T) {
				script = s.fill
				var tk api.TicketCreateOut
				impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:" + s.name, "title": "Notes " + s.name}).
					WantStatus(t, http.StatusCreated).JSON(t, &tk)
				// Fifty texts of 100 characters, each its own entry's body.
				var texts []string
				var targets []any
				for i := 0; i < api.RedactionTargetsMax; i++ {
					text := fitText(fmt.Sprintf("Secret %s %02d ", s.name, i), s.fill, 100)
					texts = append(texts, text)
					var e api.EntryAppendOut
					impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": fmt.Sprintf("e:%s:%d", s.name, i),
						"type": "note", "body": text}).WantStatus(t, http.StatusCreated).JSON(t, &e)
					targets = append(targets, body{"object": "entry", "id": e.Entry.ID, "field": "body"})
				}
				// Ten entries each holding all fifty: the occurrences.
				all := strings.Join(texts, "\n")
				for i := 0; i < 10; i++ {
					impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": fmt.Sprintf("d:%s:%d", s.name, i),
						"type": "note", "body": all}).WantStatus(t, http.StatusCreated)
				}
				r := lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK)
				var plan api.RedactionPlanOut
				r.JSON(t, &plan)
				t.Logf("%s: plan %d bytes, %d places of rows %d and events %d, %d occurrences of %d, %d observer lines", s.name, len(r.Body),
					len(plan.Places), plan.Counts.Rows, plan.Counts.Events, len(plan.Occurrences), plan.OccurrencesCount, len(plan.Observers))
				if len(r.Body) > api.RedactionPlanMax || len(plan.Places) > api.RedactionPlacesMax || len(plan.Occurrences) > api.RedactionPlacesMax ||
					len(plan.Observers) > api.RedactionObserversMax {
					t.Errorf("%s: the plan is %d bytes", s.name, len(r.Body))
				}
				// Each text is in ten other entries' rows and in their
				// entry.appended events (R160: event payloads are searched too).
				if plan.Counts.Rows != api.RedactionTargetsMax || plan.OccurrencesCount != 2*10*api.RedactionTargetsMax {
					t.Errorf("%s: the plan counts %d rows and %d occurrences", s.name, plan.Counts.Rows, plan.OccurrencesCount)
				}
				r = lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": fitText("why ", s.fill, 200),
					"as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)
				var applied api.RedactionApplyOut
				r.JSON(t, &applied)
				t.Logf("%s: apply %d bytes, %d observer lines", s.name, len(r.Body), len(applied.Redaction.Observers))
				if len(r.Body) > api.RedactionAckMax || len(applied.Redaction.Observers) > api.RedactionObserversMax ||
					len(applied.Redaction.Marker) > api.RedactionMarkerMax || applied.Redaction.Counts.Rows != api.RedactionTargetsMax {
					t.Errorf("%s: the apply's answer is %d bytes: %s", s.name, len(r.Body), r.Body)
				}
			})
		}
		w.Check(t)
	})
}
