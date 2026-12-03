package attach_test

import (
	"encoding/json"
	"net/http"
	"testing"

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

// TestPictureFlowCheck (BAT-D50 B): an agent's picture on a backlog ticket
// it holds no claim on is work, kept with working_unheld, recorded against
// the attachment, and the ticket's Not moved reason on the agent's own
// Check; a person's picture carries none, nor the agent's once it holds
// the claim.
func TestPictureFlowCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		key := w.ticket()
		codes := func(c *apitest.Client, name string, r, g uint8) (string, []string) {
			t.Helper()
			var out struct {
				Attachment api.AttachmentAck   `json:"attachment"`
				Warnings   []problem.Violation `json:"warnings"`
			}
			w.upload(c, key, name, pngBytes(t, 32+int(r), 20+int(g)), nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
			var cs []string
			for _, v := range out.Warnings {
				cs = append(cs, v.Code)
			}
			return out.Attachment.ID, cs
		}
		id, got := codes(w.impl, "screen.png", 1, 1)
		if len(got) != 1 || got[0] != api.BehindUnheld {
			t.Fatalf("the agent's picture on a ticket it has not claimed: %v, want working_unheld", got)
		}
		if n := w.count("SELECT COUNT(*) FROM agent_check WHERE code = 'working_unheld' AND object = 'attachment' AND object_id = ?", id); n != 1 {
			t.Errorf("agent_check rows for the picture: %d, want 1", n)
		}
		var mine api.NeedsGetOut
		w.impl.CallQuery("needs.get", nil, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &mine)
		var rows []api.CheckRow
		for _, s := range mine.Sections {
			if s.Section == api.SectionCheck {
				rows = s.Checks
			}
		}
		if len(rows) != 1 || rows[0].Code != api.BehindUnheld {
			t.Errorf("the agent's own Check: %+v, want its working_unheld row", rows)
		}
		if _, got := codes(w.lead, "lead.png", 2, 2); len(got) != 0 {
			t.Errorf("a person's picture: %v, want none", got)
		}
		w.impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		if _, got := codes(w.impl, "held.png", 3, 3); len(got) != 0 {
			t.Errorf("the agent's picture once it holds the claim: %v, want none", got)
		}
		w.Check(t)
	})
}
