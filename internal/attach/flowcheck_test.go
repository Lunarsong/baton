package attach_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// ackLen is an upload acknowledgement's length without its warnings,
// which are the flow checks' alone and ride outside the reply budget, as
// claim.take's warnings do (BAT-251 rulings).
func ackLen(t testing.TB, body []byte) int {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	if raw, ok := m["warnings"]; ok {
		return len(body) - len(raw) - len(`,"warnings":`)
	}
	return len(body)
}

// TestPictureFlowCheck (BAT-D50 B, BAT-251 review rulings): a bare
// upload, on the ticket and no entry, is never the agent's work there,
// being usually a decision's picture. An agent's pictures on a ready
// ticket it holds no claim on, past the ticket's first hour, and the
// decision that shows them carry no working_unheld, record no agent check
// and give the agent's Check no Not moved row.
func TestPictureFlowCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		dec := w.Agent("dec-1", "box-c", "implementer", apitest.WithScopes("read", "write", "attach", "decide"))
		key := w.ticket()
		w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.Clock.Advance(time.Hour + time.Minute)
		var ids []string
		for i, name := range []string{"one-page.png", "steps.png"} {
			var out struct {
				Attachment api.AttachmentAck   `json:"attachment"`
				Warnings   []problem.Violation `json:"warnings"`
			}
			w.upload(dec, key, name, pngBytes(t, 32+i, 20+i), nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
			if len(out.Warnings) != 0 {
				t.Errorf("the agent's bare upload %s: warnings %+v; want none", name, out.Warnings)
			}
			ids = append(ids, out.Attachment.ID)
		}
		var mine api.NeedsGetOut
		dec.CallQuery("needs.get", nil, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &mine)
		for _, s := range mine.Sections {
			if s.Section == api.SectionCheck && len(s.Checks) != 0 {
				t.Errorf("the agent's own Check after its pictures: %+v; want no Not moved row", s.Checks)
			}
		}
		b := raiseWithPicture(w.key("d"), key, ids[0])
		b["options"].([]any)[1].(body)["images"] = []any{body{"image": "attachment:" + ids[1], "caption": "On a phone"}}
		var raised struct {
			Warnings []problem.Violation `json:"warnings"`
		}
		dec.Call("decision.raise", apitest.P{"ws": apitest.PA}, b).WantSuccess(t).JSON(t, &raised)
		for _, v := range raised.Warnings {
			if v.Code == api.BehindUnheld {
				t.Errorf("the decision with its pictures: %+v; want no working_unheld", raised.Warnings)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM agent_check WHERE code = 'working_unheld'"); n != 0 {
			t.Errorf("working_unheld agent checks: %d, want 0", n)
		}
		w.Check(t)
	})
}
