package redact_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// stale sends a save begun before a redaction: refused 409 text_redacted,
// naming the place, the marker and what to send, and none of the words sent;
// then, with over_redacted, under the same key, it is saved.
func stale(t *testing.T, field, fix string, send func(over bool) *apitest.Response) {
	t.Helper()
	r := send(false)
	p := r.WantProblem(t, http.StatusConflict, problem.CodeTextRedacted)
	if p.Field != field || !strings.Contains(p.Detail, `redacted by lead, `) || !strings.Contains(p.Detail, "a name") || !strings.Contains(p.Fix, fix) {
		t.Errorf("text_redacted: field %q, want %q; detail %q; fix %q, want %q in it", p.Field, field, p.Detail, p.Fix, fix)
	}
	if strings.Contains(string(r.Body), "Zephyrquartz") {
		t.Errorf("the refusal repeats the words: %s", r.Body)
	}
	send(true).WantSuccess(t)
}

// with is b, with over_redacted when the writer has seen the redaction.
func with(b body, over bool) body {
	out := body{}
	for k, v := range b {
		out[k] = v
	}
	if over {
		out["over_redacted"] = true
	}
	return out
}

const asked = `"over_redacted": true`

// A document's save, and the approval of an edit proposed before the
// redaction, exact and with the approver's own edits (BAT-318). Guard
// redaction_overwrite.
func TestSaveOverRedactedDocument(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		text := "# Refunds\n\nZephyrquartz is the account.\n\n## Limits\n\nTen a day.\n"
		later := strings.Replace(text, "Ten", "Six", 1)
		// made is a document whose version's text is redacted after an agent
		// proposed an edit of it.
		made := func(name string) (apitest.P, string) {
			var doc api.DocAck
			lead.Call("doc.create", ws, body{"idempotency_key": name, "title": name, "text": text}).WantSuccess(t).JSON(t, &doc)
			path := apitest.P{"ws": apitest.PA, "doc": doc.Doc}
			var prop api.DocProposeOut
			w.Agent("plan-1", "box-l", "coordinator").Call("doc.propose", path, body{"idempotency_key": "p-" + name, "read": 1,
				"sections": []string{"h2"}, "text": later, "reason": "Fewer a day."}).WantStatus(t, http.StatusCreated).JSON(t, &prop)
			var version string
			if err := w.Store().R.QueryRowContext(t.Context(), `SELECT v.id FROM document_version v JOIN ticket t ON t.id = v.ticket_id
				WHERE t.title = ?`, name).Scan(&version); err != nil {
				t.Fatal(err)
			}
			redacts(t, w, "x-"+name, body{"object": "document_version", "id": version, "field": "text"})
			return path, prop.Proposal
		}
		save := func(path apitest.P, b body) func(bool) *apitest.Response {
			return func(over bool) *apitest.Response { return lead.Call("doc.save", path, with(b, over)) }
		}
		saved, _ := made("Saved")
		stale(t, "text", asked, save(saved, body{"idempotency_key": "s", "expected_version": 1, "text": later}))
		// The version saved over it is not redacted: the next save is any save.
		lead.Call("doc.save", saved, body{"expected_version": 2, "text": text}).WantSuccess(t)

		edited, key := made("Edited")
		stale(t, "text", asked, save(edited, body{"proposal": key, "edited": true, "expected_version": 1, "text": later}))

		approved, key := made("Approved")
		stale(t, "text", "Read "+key+": if it holds none", save(approved, body{"proposal": key, "expected_version": 1, "text": later}))

		// The document was saved since the redaction: every section of the
		// proposal differs from the marker, so its words reach no version.
		moved, key := made("Moved")
		var read api.DocReadOut
		lead.Call("doc.read", moved, nil).WantSuccess(t).JSON(t, &read)
		lead.Call("doc.save", moved, with(body{"expected_version": 1, "text": read.Text + "\n\n## Owners\n\nThe desk.\n"}, true)).WantSuccess(t)
		lead.Call("doc.save", moved, body{"proposal": key, "expected_version": 1, "text": later}).WantProblem(t, http.StatusConflict, problem.CodeDocChanged)
		w.Check(t)
	})
}

// A summary's edit, sent alone, with a move and with a hand-off, over the
// fields its ticket was created with and one set since (BAT-318). What
// another field says, a text cleared and a line typed like a marker are not
// refused. Guard redaction_overwrite.
func TestSaveOverRedactedSummary(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		n := 0
		made := func(fields ...string) apitest.P {
			n++
			name := "Receipts " + string(rune('A'+n))
			var tk api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t" + string(rune('A'+n)), "title": name,
				"summary": body{"goal": "Zephyrquartz pays."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
			at := apitest.P{"key": tk.Ticket.Key}
			lead.Call("summary.update", at, body{"expected_version": 1, "next_step": "Ask Zephyrquartz."}).WantSuccess(t)
			var targets []any
			for _, f := range fields {
				targets = append(targets, body{"object": "summary", "id": tk.Ticket.Key, "field": f})
			}
			if len(targets) > 0 {
				redacts(t, w, "x"+string(rune('A'+n)), targets...)
			}
			return at
		}
		update := func(at apitest.P, b body) func(bool) *apitest.Response {
			return func(over bool) *apitest.Response { return lead.Call("summary.update", at, with(b, over)) }
		}
		at := made("goal")
		update(at, body{"expected_version": 2, "status": "Half done.", "next_step": "Ask again."})(false).WantSuccess(t)
		stale(t, "goal", asked, update(at, body{"idempotency_key": "g", "expected_version": 3, "goal": "Zephyrquartz pays once."}))
		at = made("next_step")
		stale(t, "next_step", asked, update(at, body{"expected_version": 2, "next_step": "Ask Zephyrquartz twice."}))
		at = made("next_step")
		update(at, body{"expected_version": 2, "next_step": ""})(false).WantSuccess(t)
		at = made("goal", "next_step")
		p := update(at, body{"expected_version": 2, "goal": "Zephyrquartz.", "next_step": "Ask."})(false).WantProblem(t, http.StatusConflict, problem.CodeTextRedacted)
		if !strings.Contains(p.Detail, "goal, next_step were redacted") {
			t.Errorf("two fields: %q", p.Detail)
		}
		at = made()
		update(at, body{"expected_version": 2, "goal": "redacted by hand, all of it"})(false).WantSuccess(t)
		update(at, body{"expected_version": 3, "goal": "Receipts by post."})(false).WantSuccess(t)

		at = made("goal")
		edit := body{"expected_version": 2, "goal": "Zephyrquartz pays once."}
		stale(t, "summary.goal", asked+" in summary", func(over bool) *apitest.Response {
			return lead.Call("handoff.write", at, body{"idempotency_key": "h", "stopped_at": "All read.", "summary": with(edit, over)})
		})
		at = made("goal")
		stale(t, "summary.goal", asked+" in summary", func(over bool) *apitest.Response {
			return lead.Call("ticket.transition", at, body{"idempotency_key": "m", "expected_version": 1, "to": "ready", "summary": with(edit, over)})
		})
		w.Check(t)
	})
}
