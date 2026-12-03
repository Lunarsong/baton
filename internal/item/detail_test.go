package item_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestItemDetail (BAT-143 part 1): a step's detail is Markdown of at most
// 4,096 bytes, set by item.add and item.update (an empty string clears it),
// with no plain-step warnings; item.get returns it whole, and an item.list
// row carries only has_detail, within its 360 bytes. One byte more is 413
// too_large, counted in bytes. Guard item_detail_cap.
func TestItemDetail(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		detail := "## How\n\n1. Run `go test ./internal/item` with --count=1\n2. Set cfg.Engine in main.go\n\n```go\nx := 1\n```\n"
		r := w.addItem(w.impl, key, body{"text": "Players choose 3 or 4 seats", "done_when": "Old games are unchanged", "detail": detail})
		var added struct {
			Item     api.ItemAck
			Warnings []problem.Violation
		}
		r.WantStatus(t, http.StatusCreated).JSON(t, &added)
		if len(added.Warnings) != 0 {
			t.Errorf("the detail is warned as a step: %+v", added.Warnings)
		}
		if v := w.getItem(key, added.Item.ID); v.Detail != detail {
			t.Errorf("item.get's detail %q, want it whole", v.Detail)
		}
		long := strings.Repeat("x", api.ItemTextMax)
		plain := w.item(w.lead, key, body{"text": "Seats " + long[:190], "done_when": long})
		rows := func() map[string]map[string]any {
			t.Helper()
			var out struct{ Items []map[string]any }
			raw := w.lead.Call("item.list", apitest.P{"key": key, "state": "all"}, nil).WantStatus(t, http.StatusOK)
			raw.JSON(t, &out)
			got := map[string]map[string]any{}
			for _, row := range out.Items {
				b, _ := json.Marshal(row)
				if len(b) > api.ItemRowMax {
					t.Errorf("a row of %d bytes: %s", len(b), b)
				}
				if _, ok := row["detail"]; ok {
					t.Errorf("a row carries the detail: %s", b)
				}
				got[row["id"].(string)] = row
			}
			return got
		}
		got := rows()
		if got[added.Item.ID]["has_detail"] != true || got[plain.Item.ID]["has_detail"] != nil {
			t.Errorf("has_detail: %v and %v", got[added.Item.ID]["has_detail"], got[plain.Item.ID]["has_detail"])
		}
		// A person sets one, as the step's edit does; code words and a
		// number in it are no warning.
		r = w.lead.Call("item.update", apitest.P{"key": key, "id": plain.Item.ID}, body{"expected_version": 1,
			"fields": body{"detail": "S1. Run `make` with --fast in cmd/main.go"}})
		var upd struct{ Warnings []problem.Violation }
		r.WantStatus(t, http.StatusOK).JSON(t, &upd)
		if len(upd.Warnings) != 0 {
			t.Errorf("fields.detail is warned: %+v", upd.Warnings)
		}
		if got := rows(); got[plain.Item.ID]["has_detail"] != true {
			t.Errorf("after the update: has_detail %v", got[plain.Item.ID]["has_detail"])
		}
		// An empty string clears it.
		w.lead.Call("item.update", apitest.P{"key": key, "id": added.Item.ID}, body{"expected_version": 1,
			"fields": body{"detail": ""}}).WantStatus(t, http.StatusOK)
		if v := w.getItem(key, added.Item.ID); v.Detail != "" {
			t.Errorf("cleared, the detail reads %q", v.Detail)
		}
		if got := rows(); got[added.Item.ID]["has_detail"] != nil {
			t.Errorf("cleared, has_detail %v", got[added.Item.ID]["has_detail"])
		}
		// The ticket page's feed (ticket=key, full) hears each change to a
		// step's detail, which ends the Pictures panel's trusted read (R383).
		var feed api.EventReadOut
		w.lead.Call("event.read", apitest.P{"ws": strings.Split(key, "-")[0], "ticket": key, "full": "true"}, nil).WantStatus(t, http.StatusOK).JSON(t, &feed)
		var heard []string
		for _, e := range feed.Events {
			d, _ := e.Data.(map[string]any)
			set, _ := d["set"].(map[string]any)
			switch _, cleared := set["detail"]; {
			case e.Type == "item.added" && d["detail"] == detail:
				heard = append(heard, "added with its detail")
			case e.Type == "item.updated" && set["detail"] != nil:
				heard = append(heard, "detail set")
			case e.Type == "item.updated" && cleared:
				heard = append(heard, "detail cleared")
			}
		}
		if strings.Join(heard, ", ") != "added with its detail, detail set, detail cleared" {
			t.Errorf("the ticket's feed hears %q of a step's detail", heard)
		}
		// 4,096 bytes are kept; one more is refused, in bytes: 2,049
		// two-byte letters are under the schema's 4,096 characters.
		full := strings.Repeat("é", 2048)
		w.addItem(w.lead, key, body{"text": "A full detail", "detail": full}).WantStatus(t, http.StatusCreated)
		over := full + "x"
		p := w.addItem(w.lead, key, body{"text": "Too long a detail", "detail": over}).WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge)
		if p.Field != "detail" {
			t.Errorf("item.add's refusal names %q", p.Field)
		}
		p = w.lead.Call("item.update", apitest.P{"key": key, "id": plain.Item.ID}, body{"expected_version": 2,
			"fields": body{"detail": over}}).WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge)
		if p.Field != "fields.detail" {
			t.Errorf("item.update's refusal names %q", p.Field)
		}
		if v := w.getItem(key, plain.Item.ID); !strings.HasPrefix(v.Detail, "S1.") {
			t.Errorf("after the refusal: %q", v.Detail)
		}
		w.Check(t)
	})
}
