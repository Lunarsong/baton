package redact_test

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

// TestRowsSayRedacted: a redaction leaves the version of an entry and of a
// decision as it was, so their rows say of one: an entry's when it took
// words out of its text, its fields or its evidence, or a file it cites,
// one of the same bytes too; that of the entry an answer wrote with its own;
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
		var up, up2 api.AttachmentUploadOut
		lead.Upload(tk, "zephyrquartz.log", []byte("Zephyrquartz\n"), apitest.UploadForm{IdempotencyKey: "u:1", FileType: "text/plain"}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		named := up.Attachment.ID
		lead.Upload(tk, "zephyrquartz-2.log", []byte("green\n"), apitest.UploadForm{IdempotencyKey: "u:2", FileType: "text/plain"}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		citesName := add(body{"type": "note", "body": "The other.", "evidence": []any{body{"attachment": up.Attachment.ID}}})
		// The first file's bytes again, under another name: they go with it.
		lead.Upload(tk, "copy.log", []byte("Zephyrquartz\n"), apitest.UploadForm{IdempotencyKey: "u:3", FileType: "text/plain"}).WantStatus(t, http.StatusCreated).JSON(t, &up2)
		citesSame := add(body{"type": "note", "body": "The same.", "evidence": []any{body{"attachment": up2.Attachment.ID}}})
		text := add(body{"type": "note", "body": "Zephyrquartz is the token."})
		field := add(body{"type": "finding", "body": "The export leaves out refunds.", "fields": body{"severity": "minor", "at": "zephyrquartz.go:8"}})
		proof := add(body{"type": "note", "body": "It is green.", "evidence": []any{body{"url": "https://ci.example.com/zephyrquartz"}}})
		cites := add(body{"type": "note", "body": "The run: ![the log](attachment:" + named + ")."})
		other := add(body{"type": "note", "body": "Nothing to see."})
		var raised api.DecisionRaiseOut
		lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:2", "question": "Is Zephyrquartz the account?", "addressee": "role:owner",
			"options": []any{body{"key": "A", "label": "Yes"}, body{"key": "B", "label": "No"}}, "recommendation": body{"option": "A"}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		// The entry the answer wrote on the ticket holds its words too.
		var told api.EntryListOut
		lead.CallQuery("entry.list", apitest.P{"key": tk}, url.Values{"type": {"decision"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &told)
		if len(told.Entries) != 1 {
			t.Fatalf("the answer wrote %d decision entries; want 1", len(told.Entries))
		}
		copied := told.Entries[0].ID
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
			rows   []string
			target body
		}{
			{[]string{text}, body{"object": "entry", "id": text, "field": "body"}},
			{[]string{field}, body{"object": "entry", "id": field, "field": "fields.at"}},
			{[]string{proof}, body{"object": "entry", "id": proof, "field": "evidence[0].url"}},
			{[]string{cites, citesSame}, body{"object": "attachment", "id": named, "field": "content"}},
			{[]string{citesName}, body{"object": "attachment", "id": up.Attachment.ID, "field": "filename"}},
			{[]string{answeredKey, copied}, body{"object": "decision_answer", "id": answer, "field": "comment"}},
			{[]string{raised.Decision.Key}, body{"object": "decision", "id": raised.Decision.Key, "field": "question"}},
		} {
			redacts(t, w, fmt.Sprintf("x:%d", i), x.target)
			for _, id := range x.rows {
				want[id] = true
			}
			got := marked()
			for _, id := range []string{text, field, proof, cites, citesSame, citesName, copied, other, answeredKey, raised.Decision.Key} {
				if got[id] != want[id] {
					t.Errorf("after %v's %v: the row of %s says redacted %v; want %v", x.target["object"], x.target["field"], id, got[id], want[id])
				}
			}
		}
		w.Check(t)
	})
}
