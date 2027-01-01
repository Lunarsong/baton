package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
)

// TestWaitTellsOfACorrectedQuestionOnce (BAT-325): baton wait tells the one
// asked of a question, of its correction and of that being taken back, each
// once: the wait after each holds until its time is up.
func TestWaitTellsOfACorrectedQuestionOnce(t *testing.T) {
	w := apitest.New(t, store.SQLite)
	lead := w.Lead()
	impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
	cfg := agentConfig(t, w, impl)
	var tk api.TicketCreateOut
	lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "t", "type": "task", "title": "The monthly report"}).
		WantStatus(t, http.StatusCreated).JSON(t, &tk)
	n := 0
	add := func(typ, text string, fields map[string]any) string {
		t.Helper()
		w.Clock.Advance(time.Second)
		n++
		var out api.EntryAppendOut
		lead.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, map[string]any{"idempotency_key": fmt.Sprintf("e%d", n), "type": typ, "body": text, "fields": fields}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		return out.Entry.ID
	}
	told := func(when string, want ...string) {
		t.Helper()
		got := []string{}
		for _, l := range outLines(run(t, "--config-dir", cfg, "wait", "--timeout", "2s").stdout) {
			var e struct{ Why string }
			_ = json.Unmarshal([]byte(l), &e)
			got = append(got, e.Why)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: the wait told %q; want %q", when, got, want)
		}
	}
	told("before anything")
	q := add("question", "Shall I send it on Tuesday?", map[string]any{"addressee": "impl-1"})
	told("asked", "a question to you")
	fix := add("correction", "I mean Thursday.", map[string]any{"target": q})
	told("corrected", "a correction of a question to you")
	told("corrected, again")
	w.Clock.Advance(time.Second)
	lead.Call("entry.set_state", apitest.P{"key": tk.Ticket.Key, "id": fix}, map[string]any{"expected_version": 1, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
	told("taken back", "a correction of a question to you was taken back")
	told("taken back, again")
}
