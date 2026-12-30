package redact_test

import (
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRowsSayRedacted: a redaction leaves the version of an entry and of a
// decision as it was, so their rows say of one: an entry's when it took
// words out of its text, its fields or its evidence, or a file it cites,
// and a decision's when it took them out of its question or its answer. No
// other row of the ticket says so. Guards entry_row_redacted and
// decision_row_redacted.
func TestRowsSayRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		tk, answeredKey, answer := answered(t, w, "Zephyrquartz")
		n := 0
		add := func(what body) string {
			t.Helper()
			n++
			what["idempotency_key"] = fmt.Sprintf("e:%d", n)
			var e api.EntryAppendOut
			lead.Call("entry.append", apitest.P{"key": tk}, what).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		var up api.AttachmentUploadOut
		lead.Upload(tk, "zephyrquartz.log", []byte("Zephyrquartz\n"), apitest.UploadForm{IdempotencyKey: "u:1", FileType: "text/plain"}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		named := up.Attachment.ID
		lead.Upload(tk, "zephyrquartz-2.log", []byte("green\n"), apitest.UploadForm{IdempotencyKey: "u:2", FileType: "text/plain"}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		text := add(body{"type": "note", "body": "Zephyrquartz is the token."})
		field := add(body{"type": "finding", "body": "The export leaves out refunds.", "fields": body{"severity": "minor", "at": "zephyrquartz.go:8"}})
		proof := add(body{"type": "note", "body": "It is green.", "evidence": []any{body{"url": "https://ci.example.com/zephyrquartz"}}})
		cites := add(body{"type": "note", "body": "The run: ![the log](attachment:" + named + ")."})
		citesName := add(body{"type": "note", "body": "The other.", "evidence": []any{body{"attachment": up.Attachment.ID}}})
		other := add(body{"type": "note", "body": "Nothing to see."})
		var raised api.DecisionRaiseOut
		lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:2", "question": "Is Zephyrquartz the account?", "addressee": "role:owner",
			"options": []any{body{"key": "A", "label": "Yes"}, body{"key": "B", "label": "No"}}, "recommendation": body{"option": "A"}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		marked := func() map[string]bool {
			t.Helper()
			out := map[string]bool{}
			var es api.EntryListOut
			lead.Call("entry.list", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &es)
			for _, r := range es.Entries {
				if r.Redacted {
					out[r.ID] = true
				}
			}
			var ds api.DecisionListOut
			lead.Call("decision.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &ds)
			for _, r := range ds.Decisions {
				if r.Redacted {
					out[r.Key] = true
				}
			}
			return out
		}
		if got := marked(); len(got) != 0 {
			t.Fatalf("before any redaction these rows say redacted: %v", got)
		}
		want := map[string]bool{}
		for i, x := range []struct {
			row    string
			target body
		}{
			{text, body{"object": "entry", "id": text, "field": "body"}},
			{field, body{"object": "entry", "id": field, "field": "fields.at"}},
			{proof, body{"object": "entry", "id": proof, "field": "evidence[0].url"}},
			{cites, body{"object": "attachment", "id": named, "field": "content"}},
			{citesName, body{"object": "attachment", "id": up.Attachment.ID, "field": "filename"}},
			{answeredKey, body{"object": "decision_answer", "id": answer, "field": "comment"}},
			{raised.Decision.Key, body{"object": "decision", "id": raised.Decision.Key, "field": "question"}},
		} {
			redacts(t, w, fmt.Sprintf("x:%d", i), x.target)
			want[x.row] = true
			got := marked()
			for _, id := range []string{text, field, proof, cites, citesName, other, answeredKey, raised.Decision.Key} {
				if got[id] != want[id] {
					t.Errorf("after %v's %v: the row of %s says redacted %v; want %v", x.target["object"], x.target["field"], id, got[id], want[id])
				}
			}
		}
		w.Check(t)
	})
}
