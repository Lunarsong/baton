package item_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestItemPlainWarnings (BAT-143 part 2, R367): item.add and item.update
// keep a step that numbers itself or is mostly code words, and warn with a
// fix, under text, done_when, fields.text or fields.done_when; an agent
// and a person alike, and a plain step gets none.
func TestItemPlainWarnings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		warnings := func(r *apitest.Response, status int) []string {
			t.Helper()
			r.WantStatus(t, status)
			var out struct {
				Item     struct{ ID string }
				Warnings []struct{ Code, Field, Detail string }
			}
			if err := json.Unmarshal(r.Body, &out); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, x := range out.Warnings {
				got = append(got, x.Code+":"+x.Field)
				if x.Code == "item_numbered" && !strings.Contains(x.Detail, `Without it: "Players choose 3 or 4 seats".`) {
					t.Errorf("item_numbered gives no text without its number: %q", x.Detail)
				}
				if x.Code == "item_code_words" && !strings.Contains(x.Detail, "the ticket made from the step") {
					t.Errorf("item_code_words gives no fix: %q", x.Detail)
				}
			}
			return got
		}
		r := w.addItem(w.impl, key, body{"text": "S1. Players choose 3 or 4 seats", "done_when": "Run `go test` with --count=1 and BATON_REQUIRE_PG=1"})
		if got := strings.Join(warnings(r, http.StatusCreated), ","); got != "item_numbered:text,item_code_words:done_when" {
			t.Errorf("agent's numbered step: warnings %q", got)
		}
		r = w.addItem(w.lead, key, body{"text": "Players choose 3 or 4 seats", "done_when": "Old games are unchanged"})
		if got := warnings(r, http.StatusCreated); len(got) != 0 {
			t.Errorf("a plain step is warned: %v", got)
		}
		var id struct{ Item struct{ ID string } }
		if err := json.Unmarshal(r.Body, &id); err != nil {
			t.Fatal(err)
		}
		r = w.lead.Call("item.update", apitest.P{"key": key, "id": id.Item.ID}, body{"expected_version": 1,
			"fields": body{"text": "Step 2: Players choose 3 or 4 seats"}})
		if got := strings.Join(warnings(r, http.StatusOK), ","); got != "item_numbered:fields.text" {
			t.Errorf("person's numbered change: warnings %q", got)
		}
		r = w.lead.Call("item.update", apitest.P{"key": key, "id": id.Item.ID}, body{"expected_version": 2,
			"fields": body{"done_when": "Set cfg.Engine when x >= 3 in main.go"}})
		if got := strings.Join(warnings(r, http.StatusOK), ","); got != "item_code_words:fields.done_when" {
			t.Errorf("code words in done_when: warnings %q", got)
		}
		w.Check(t)
	})
}
