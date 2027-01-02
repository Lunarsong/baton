package redact_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/deps"
	"baton/internal/item"
	"baton/internal/redact"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

// tablesHolding lists the table.column of every column of every table
// whose value holds word: the full dump (slice 4 plan, section 7).
func tablesHolding(t *testing.T, w *apitest.World, engine store.Engine, word string) []string {
	t.Helper()
	ctx := context.Background()
	q := w.Store().R
	var tables []string
	query := "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
	if engine == store.Postgres {
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema()"
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	var out []string
	for _, tb := range tables {
		rs, err := q.QueryContext(ctx, "SELECT * FROM "+tb)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rs.Columns()
		for rs.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rs.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for i, v := range vals {
				var s string
				switch x := v.(type) {
				case string:
					s = x
				case []byte:
					s = string(x)
				}
				if strings.Contains(strings.ToLower(s), strings.ToLower(word)) {
					out = append(out, tb+"."+cols[i])
				}
			}
		}
		rs.Close()
	}
	return out
}

// redaction raises a decision, answers it with a comment holding a
// secret word, and returns the decision's key and the answer's id.
func answered(t *testing.T, w *apitest.World, word string) (string, string, string) {
	t.Helper()
	lead := w.Lead()
	impl := w.Agent("impl-1", "box-a", "implementer")
	var tk api.TicketCreateOut
	impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Checkout totals"}).
		WantStatus(t, http.StatusCreated).JSON(t, &tk)
	var raised api.DecisionRaiseOut
	impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "question": "Which applies first?",
		"options":        []any{body{"key": "A", "label": "Discount first"}, body{"key": "B", "label": "Gift card first"}},
		"recommendation": body{"option": "A"}, "addressee": "role:owner", "fields": body{"blocks": []string{tk.Ticket.Key}}}).
		WantStatus(t, http.StatusCreated).JSON(t, &raised)
	var got api.DecisionGetOut
	lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	var ans api.DecisionAnswerOut
	lead.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"expected_version": got.Decision.Version, "kind": "option",
		"option": "A", "comment": "A, but rotate the " + word + " first.", "idempotency_key": "a:1"}).WantStatus(t, http.StatusCreated).JSON(t, &ans)
	return tk.Ticket.Key, raised.Decision.Key, ans.Answer
}

// TestRedactAnswerEverywhere: a word from a decision answer's comment is
// in no column of any table once redacted (full dump, both engines): not
// the answer, its decision entry, the decision's search copy, any event
// or a stored response; the decision stays in force, its entry
// byte-identical to the answer, and the chain verifies (D6).
func TestRedactAnswerEverywhere(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		word := "Zephyrquartz"
		ticketKey, key, answer := answered(t, w, word)
		// The answer's stored response holding the comment, as an
		// acknowledgement that echoed it would: it is emptied, and its
		// record stays, so a retry never applies twice (ruling 9).
		ctx := context.Background()
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE idempotency SET response_body = ? WHERE key = 'a:1'",
			`{"answer":"`+answer+`","comment":"A, but rotate the `+word+` first."}`); err != nil {
			t.Fatal(err)
		}
		if got := tablesHolding(t, w, engine, word); len(got) == 0 {
			t.Fatal("the word is nowhere before the redaction")
		}
		target := []any{body{"object": "decision_answer", "id": answer, "field": "comment"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Rows != 1 || plan.Counts.Copies != 1 || plan.Counts.Events < 2 || plan.Counts.Responses != 1 {
			t.Errorf("plan %+v", plan)
		}
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key in the comment",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if applied.Redaction.Counts != plan.Counts {
			t.Errorf("applied %+v, planned %+v", applied.Redaction.Counts, plan.Counts)
		}
		if !strings.HasPrefix(applied.Redaction.Marker, "redacted by lead, ") || len(applied.Redaction.Marker) > api.RedactionMarkerMax {
			t.Errorf("marker %q", applied.Redaction.Marker)
		}
		if got := tablesHolding(t, w, engine, word); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		var echoed string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT response_body FROM idempotency WHERE key = 'a:1'").Scan(&echoed); err != nil || echoed != `{"withheld":["redacted"]}` {
			t.Errorf("the stored response is %q (%v)", echoed, err)
		}
		var v api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
		if v.Decision.State != "answered" || v.Decision.EffectiveAnswer == nil || v.Decision.EffectiveAnswer.Comment != applied.Redaction.Marker {
			t.Errorf("the decision after: %s %+v", v.Decision.State, v.Decision.EffectiveAnswer)
		}
		var entries api.EntryListOut
		lead.CallQuery("entry.list", apitest.P{"key": ticketKey}, url.Values{"type": {"decision"}, "state": {"all"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &entries)
		if len(entries.Entries) != 1 {
			t.Fatalf("entries %+v", entries.Entries)
		}
		var e api.EntryGetOut
		lead.Call("entry.get", apitest.P{"key": ticketKey, "id": entries.Entries[0].ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &e)
		if e.Entry.Decision == nil || e.Entry.Decision.Comment != applied.Redaction.Marker {
			t.Errorf("the decision entry %+v", e.Entry.Decision)
		}
		// A retry replays without applying twice.
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key in the comment",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantSuccess(t)
		w.Check(t)
	})
}

// TestRedactionObservers: a registered observer is called in the
// redaction's command with its targets and the tickets whose text changed,
// and its line joins the record; with none registered a redaction runs.
func TestRedactionObservers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		defer redact.SavedObservers()()
		var seen redact.Redacted
		var inCommand bool
		redact.Observe("test-mirror", func(c *core.Cmd, r redact.Redacted) ([]string, error) {
			seen, inCommand = r, core.InCommand(c.Ctx)
			return []string{fmt.Sprintf("test-mirror: %d tickets re-published", len(r.Tickets))}, nil
		})
		w := apitest.New(t, engine)
		lead := w.Lead()
		ticketKey, _, answer := answered(t, w, "Obsidianfern")
		target := []any{body{"object": "decision_answer", "id": answer, "field": "comment"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		// The app's own observers (similar's) are listed with it, in every
		// world, after a test that restored the observers it saved.
		for _, name := range []string{"test-mirror", "similar"} {
			if !strings.Contains(strings.Join(plan.Observers, "\n"), name+": called in the redaction's command") {
				t.Errorf("plan's observers %v; want %s's", plan.Observers, name)
			}
		}
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key", "as_of_seq": plan.AsOfSeq}).
			WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if !inCommand || len(seen.Targets) != 1 || seen.Targets[0].ID != answer {
			t.Errorf("the observer saw %+v (in command %v)", seen, inCommand)
		}
		_ = ticketKey
		if len(applied.Redaction.Observers) != 1 {
			t.Errorf("applied observers %v", applied.Redaction.Observers)
		}
		var lines string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT observers FROM redaction").Scan(&lines); err != nil || !strings.Contains(lines, "test-mirror") {
			t.Errorf("the record's observers %q (%v)", lines, err)
		}
		w.Check(t)
	})
}

// TestRedactionFloor: redaction is an admin's on the web: a token is
// refused as human_only, a member who is no admin as access_required.
func TestRedactionFloor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		_, _, answer := answered(t, w, "Basaltwren")
		b := body{"targets": []any{body{"object": "decision_answer", "id": answer, "field": "comment"}}, "reason": "x", "as_of_seq": 0}
		impl.Call("redaction.apply", apitest.P{"ws": apitest.PA}, b).WantProblem(t, http.StatusForbidden, "human_only")
		pat.Call("redaction.apply", apitest.P{"ws": apitest.PA}, b).WantProblem(t, http.StatusForbidden, "access_required")
		impl.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": b["targets"]}).WantProblem(t, http.StatusForbidden, "human_only")
		pat.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": b["targets"]}).WantProblem(t, http.StatusForbidden, "access_required")
	})
}

// TestRedactScreenshot: a file's redaction marks its bytes and every
// attachment sharing them redacted, makes their names and metadata the
// marker, queues the deletion of the bytes, and leaves the note citing it
// as written; its pictures read as redacted (D6; ruling 10).
func TestRedactScreenshot(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach"))
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Receipt layout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var up api.AttachmentUploadOut
		impl.Upload(tk.Ticket.Key, "receipt.png", tinyPNG(t), apitest.UploadForm{IdempotencyKey: "u:1"}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		shot := up.Attachment.ID
		ctx := context.Background()
		var sha string
		w.Store().R.QueryRowContext(ctx, "SELECT blob_sha256 FROM attachment WHERE id = ?", shot).Scan(&sha)
		target := []any{body{"object": "attachment", "id": shot, "field": "content"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Files != 1 {
			t.Errorf("plan %+v", plan.Counts)
		}
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "token in screenshot", "as_of_seq": plan.AsOfSeq}).
			WantStatus(t, http.StatusCreated).JSON(t, &applied)
		var filename, meta string
		var aseq, bseq sql.NullInt64
		w.Store().R.QueryRowContext(ctx, "SELECT filename, meta, redacted_seq FROM attachment WHERE id = ?", shot).Scan(&filename, &meta, &aseq)
		w.Store().R.QueryRowContext(ctx, "SELECT redacted_seq FROM blob WHERE sha256 = ?", sha).Scan(&bseq)
		if filename != applied.Redaction.Marker || !strings.Contains(meta, "redacted by") || aseq.Int64 != applied.EventSeq || bseq.Int64 != applied.EventSeq {
			t.Errorf("after: %q %q %v %v", filename, meta, aseq, bseq)
		}
		var jobs int
		w.Store().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM blob_job WHERE kind = 'delete' AND key = ?", sha).Scan(&jobs)
		if jobs != 1 {
			t.Errorf("%d delete jobs", jobs)
		}
		var live int
		w.Store().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE object_id = ? AND redacted = 0", shot).Scan(&live)
		if live != 0 {
			t.Errorf("%d of the attachment's events still carry its name and metadata", live)
		}
		infos, err := core.AttachmentInfos(ctx, w.Store().R, w.WS(apitest.PA), []string{shot}, core.RefsCompact)
		if err != nil || len(infos) != 1 || infos[0].State != "redacted" || infos[0].Redacted == nil || infos[0].Redacted.By.Handle != "lead" {
			t.Errorf("refs %+v (%v)", infos, err)
		}
		// Its row names who redacted it and when, which the gallery's tile
		// shows: attachment.get answers 410.
		var list api.AttachmentListOut
		lead.Call("attachment.list", apitest.P{"key": tk.Ticket.Key, "state": "redacted"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Attachments) != 1 || list.Attachments[0].RedactedBy != "lead" || list.Attachments[0].RedactedAt == 0 {
			t.Errorf("the redacted row %+v, want it redacted by lead with a time", list.Attachments)
		}
		lead.Call("attachment.get", apitest.P{"key": tk.Ticket.Key, "id": shot}, nil).WantStatus(t, http.StatusGone)
		w.Check(t)
	})
}

// TestScanSinceVersion: a confidential rule added after text was stored
// finds it by place and rule id, never the text, in rows and in events
// written under the older ruleset.
func TestScanSinceVersion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Build on build-17.corp.example.org fails"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "internal-host", "kind": "literal", "pattern": "corp.example.org",
			"confidential": true, "reason": "Internal hosts stay out."}).WantStatus(t, http.StatusCreated)
		for _, scope := range []string{"rows", "events"} {
			r := impl.CallQuery("lint.scan", apitest.P{"ws": apitest.PA}, url.Values{"scope": {scope}}, nil).WantStatus(t, http.StatusOK)
			var out api.LintScanOut
			r.JSON(t, &out)
			found := false
			for _, h := range out.Hits {
				// An event's hit names the older ruleset it was written
				// under.
				found = found || h.Rule == "internal-host" && (scope == "rows" || h.Seq > 0 && h.Ruleset > 0 && h.Ruleset < out.Ruleset)
			}
			if !found || strings.Contains(string(r.Body), "corp.example.org") {
				t.Errorf("scope %s: %s", scope, r.Body)
			}
		}
	})
}

// TestRedactionPlanMatchesApply: one plan and one apply over targets of
// each kind: an answer's comment, with the decision entry it wrote; a
// ticket's title; an entry's body; an option's label inside the decision's
// JSON column; and a file two attachments share. The apply's counts are the
// plan's, and every event the plan lists is one the apply redacted, each
// once (slice 4 plan, section 7).
func TestRedactionPlanMatchesApply(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ticketKey, decisionKey, answer := answered(t, w, "Larkspurvane")
		impl := w.Agent("impl-2", "box-b", "implementer", apitest.WithScopes("read", "write", "attach"))
		var e api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": ticketKey}, body{"idempotency_key": "e:1", "type": "note",
			"body": "The totals drift by a cent on the Thornbeck route."}).WantStatus(t, http.StatusCreated).JSON(t, &e)
		var shots [2]api.AttachmentUploadOut
		for i := range shots {
			impl.Upload(ticketKey, fmt.Sprintf("receipt-%d.png", i), tinyPNG(t), apitest.UploadForm{IdempotencyKey: fmt.Sprintf("u:%d", i)}).
				WantStatus(t, http.StatusCreated).JSON(t, &shots[i])
		}
		targets := []any{
			body{"object": "decision_answer", "id": answer, "field": "comment"},
			body{"object": "ticket", "id": ticketKey, "field": "title"},
			body{"object": "entry", "id": e.Entry.ID, "field": "body"},
			body{"object": "decision", "id": decisionKey, "field": "options[1].label"},
			body{"object": "attachment", "id": shots[0].Attachment.ID, "field": "content"},
		}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		c := plan.Counts
		if c.Rows != 6 || c.Copies != 1 || c.Files != 1 || c.Events < 6 {
			t.Errorf("the plan's counts %+v", c)
		}
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "names a client",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if applied.Redaction.Counts != plan.Counts {
			t.Errorf("applied %+v, planned %+v", applied.Redaction.Counts, plan.Counts)
		}
		var payload struct {
			Events []struct {
				Seq int64 `json:"seq"`
			} `json:"events"`
		}
		var raw string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE seq = ? AND workspace_id = ?",
			applied.EventSeq, w.WS(apitest.PA)).Scan(&raw); err != nil || json.Unmarshal([]byte(raw), &payload) != nil {
			t.Fatalf("redaction.applied's payload %q (%v)", raw, err)
		}
		redacted := map[int64]int{}
		for _, ev := range payload.Events {
			redacted[ev.Seq]++
		}
		if len(redacted) != len(payload.Events) || len(payload.Events) != plan.Counts.Events {
			t.Errorf("the apply redacted %d events (%d distinct); the plan counted %d", len(payload.Events), len(redacted), plan.Counts.Events)
		}
		for _, p := range plan.Places {
			if p.Kind == "event" && redacted[p.Seq] == 0 {
				t.Errorf("the plan lists event %d, which the apply left", p.Seq)
			}
		}
		w.Check(t)
	})
}

// TestRedactionCoverage: every text column of the schema is a place a
// redaction reaches, registered with a redactor, or exempt with why, 2c's
// tables included; a new text column fails here until it is one or the
// other (slice 4 plan, section 4).
func TestRedactionCoverage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		q := w.Store().R
		query := `SELECT m.name, p.name FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE m.type = 'table'
			AND m.name NOT LIKE 'sqlite_%' AND m.name NOT LIKE 'goose%' AND p.type = 'TEXT' ORDER BY m.name, p.cid`
		if engine == store.Postgres {
			query = `SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = current_schema()
				AND data_type = 'text' AND table_name NOT LIKE 'goose%' ORDER BY table_name, ordinal_position`
		}
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var table, column string
			if err := rows.Scan(&table, &column); err != nil {
				t.Fatal(err)
			}
			n++
			registered, why := redact.Classified(table, column)
			if !registered && why == "" {
				t.Errorf("%s.%s is neither a place a redaction reaches nor exempt", table, column)
			}
		}
		if n < 300 {
			t.Errorf("read %d text columns", n)
		}
		for _, c := range []string{"item.text", "item.done_when", "item.drop_reason", "item.evidence", "link.url", "wait.reason",
			"wait.cancel_reason", "wait.condition", "decision_answer.images", "decision.options"} {
			table, column, _ := strings.Cut(c, ".")
			if ok, _ := redact.Classified(table, column); !ok {
				t.Errorf("%s is not a place a redaction reaches", c)
			}
		}
	})
}

// tinyPNG is a small picture with no metadata.
func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 15), 90, uint8(y * 20), 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestScanAttachments: lint.scan's scope=attachments reads a text file
// stored before a confidential rule was added, naming the file and its
// line by rule id, never the text (ruling 37).
func TestScanAttachments(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach"))
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Build log"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		log := "build started\nfetching from build-17.corp.example.org\ndone\n"
		impl.Upload(tk.Ticket.Key, "build.log", []byte(log), apitest.UploadForm{IdempotencyKey: "u:1", FileType: "text/plain"}).
			WantStatus(t, http.StatusCreated)
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "internal-host", "kind": "literal", "pattern": "corp.example.org",
			"confidential": true, "reason": "Internal hosts stay out."}).WantStatus(t, http.StatusCreated)
		r := impl.CallQuery("lint.scan", apitest.P{"ws": apitest.PA}, url.Values{"scope": {"attachments"}}, nil).WantStatus(t, http.StatusOK)
		var out api.LintScanOut
		r.JSON(t, &out)
		if len(out.Hits) != 1 || out.Hits[0].Rule != "internal-host" || out.Hits[0].Line != 2 || strings.Contains(string(r.Body), "corp.example.org") {
			t.Errorf("scan %s", r.Body)
		}
	})
}

// TestRedactTicketTitleChecks: a ticket created with a goal, a parentless
// sibling and a child whose parent is the first; once the first's title is
// redacted, its ticket.created carries the marker alone, and every check
// passes: the replays leave the redacted ticket and its summary to the
// redaction's record, the sibling still has no parent, and the child's
// parent is still the redacted ticket.
func TestRedactTicketTitleChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var first, sibling, child api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "title:1", "title": "Receipts for Zephyrquartz",
			"summary": body{"goal": "The receipt shows the total after the gift card."}}).WantStatus(t, http.StatusCreated).JSON(t, &first)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "title:2", "title": "The footer"}).
			WantStatus(t, http.StatusCreated).JSON(t, &sibling)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "title:3", "title": "The receipt's layout",
			"parent": first.Ticket.Key}).WantStatus(t, http.StatusCreated).JSON(t, &child)
		target := []any{body{"object": "ticket", "id": first.Ticket.Key, "field": "title"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a code name in the title",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:title"}).WantStatus(t, http.StatusCreated)
		if got := tablesHolding(t, w, engine, "Zephyrquartz"); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		var got api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": child.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.Parent != first.Ticket.Key {
			t.Errorf("the child's parent is %q, want %s", got.Ticket.Parent, first.Ticket.Key)
		}
		w.Check(t)
	})
}

// TestRedactEntryChecks: an entry whose entry.appended carries the marker
// alone after its body is redacted is left to the redaction's record, and
// so is what that event did to others: a note withdrawn after its
// redaction, and a question whose answer was redacted, each pass every
// check.
func TestRedactEntryChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "entry:t", "title": "Checkout totals"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var note, question, answer api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "entry:note", "type": "note",
			"body": "Built on Zephyrquartz."}).WantStatus(t, http.StatusCreated).JSON(t, &note)
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "entry:question", "type": "question",
			"body": "Which build host?", "fields": body{"addressee": "any_human"}}).WantStatus(t, http.StatusCreated).JSON(t, &question)
		lead.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "entry:answer", "type": "answer",
			"body": "Zephyrquartz, as before.", "fields": body{"target": question.Entry.ID}}).WantStatus(t, http.StatusCreated).JSON(t, &answer)
		target := []any{body{"object": "entry", "id": note.Entry.ID, "field": "body"}, body{"object": "entry", "id": answer.Entry.ID, "field": "body"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a build host",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:entries"}).WantStatus(t, http.StatusCreated)
		impl.Call("entry.set_state", apitest.P{"key": tk.Ticket.Key, "id": note.Entry.ID}, body{"idempotency_key": "entry:withdraw",
			"expected_version": note.Entry.Version, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
		if got := tablesHolding(t, w, engine, "Zephyrquartz"); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		w.Check(t)
	})
}

// TestRedactNamesAnUnsetField: a finding nobody resolved has no resolution:
// the column has no value. A redaction that names a text in it is told that
// there is none, by the plan and by the apply, and changes nothing.
func TestRedactNamesAnUnsetField(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "unset:t", "title": "Checkout totals"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var finding api.EntryAppendOut
		w.Agent("impl-1", "box-a", "implementer").Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "unset:f", "type": "finding",
			"body": "The export leaves out refunds.", "fields": body{"severity": "minor", "at": "export.go:8"}}).WantStatus(t, http.StatusCreated).JSON(t, &finding)
		sent := body{"targets": []any{body{"object": "entry", "id": finding.Entry.ID, "field": "resolution.entry"}}}
		p := lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, sent).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
		if p.Field != "targets" || !strings.Contains(p.Detail, "resolution.entry holds no text") {
			t.Errorf("the plan says %q about %q", p.Detail, p.Field)
		}
		sent["reason"], sent["as_of_seq"], sent["idempotency_key"] = "a name", 1, "unset:r"
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, sent).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
		w.Check(t)
	})
}

// TestRedactTemplateHint: a word in a template version's section hint, a
// field's doc and a checklist item's done_when is redacted through
// redaction.plan and .apply (R157; D6): each becomes the marker in the
// version's row, its template.edited carries the marker alone, the word is
// in no column of any table, template.get shows the version with every
// other value as written and its body hash as recorded, a ticket is still
// created from it, and every check, the chain's included, passes. Guard
// redact_template.
func TestRedactTemplateHint(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		word := "Zephyrquartz"
		lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "incident"}, body{"idempotency_key": "tpl:1", "target_kind": "ticket",
			"target": "bug", "activate": true,
			"fields": []any{
				body{"name": "environment", "type": "text", "doc": "The build host, as on " + word + "."},
				body{"name": "checks", "type": "checklist", "items": []any{body{"text": "Reproduce it", "done_when": "It fails on " + word}}},
			},
			"sections": []any{body{"heading": "Steps", "required": true, "hint": "Start from " + word + "'s clean image."}, body{"heading": "Expected"}},
		}).WantStatus(t, http.StatusOK)
		var before api.TemplateGetOut
		lead.Call("template.get", apitest.P{"ws": apitest.PA, "key": "incident"}, nil).WantStatus(t, http.StatusOK).JSON(t, &before)
		if before.Template.ID == "" {
			t.Fatal("template.get names no version id")
		}
		targets := []any{
			body{"object": "template_version", "id": before.Template.ID, "field": "sections[0].hint"},
			body{"object": "template_version", "id": before.Template.ID, "field": "fields[0].doc"},
			body{"object": "template_version", "id": before.Template.ID, "field": "fields[1].items[0].done_when"},
		}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Rows != 3 || plan.Counts.Events < 1 {
			t.Errorf("plan %+v", plan.Counts)
		}
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a build host in the template",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:tpl"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if applied.Redaction.Counts != plan.Counts {
			t.Errorf("applied %+v, planned %+v", applied.Redaction.Counts, plan.Counts)
		}
		if got := tablesHolding(t, w, engine, word); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		var after api.TemplateGetOut
		lead.Call("template.get", apitest.P{"ws": apitest.PA, "key": "incident"}, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		m := applied.Redaction.Marker
		tv := after.Template
		if tv.Sections[0].Hint != m || tv.Fields[0].Doc != m || tv.Fields[1].Items[0].DoneWhen != m {
			t.Errorf("the redacted places read %q, %q, %q", tv.Sections[0].Hint, tv.Fields[0].Doc, tv.Fields[1].Items[0].DoneWhen)
		}
		if tv.Sections[0].Heading != "Steps" || !tv.Sections[0].Required || tv.Fields[1].Items[0].Text != "Reproduce it" ||
			tv.BodyHash != before.Template.BodyHash || tv.Version != before.Template.Version {
			t.Errorf("the version after: %+v", tv)
		}
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "tpl:t", "title": "The build fails", "type": "bug",
			"template": "incident", "summary": body{"notes": "## Steps\n\nRun the build."}}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestScanHitsNameTheirPlace: lint.scan's row hits name the ticket their
// text is on, or a decision's key for a decision's and an answer's text,
// so the Lint page links each hit to its place (R159; B2-G2): a ticket's
// title, its summary, an entry, an item, a decision's question and an
// answer's comment, each holding a host a confidential rule added later
// matches. Guard scan_hit_ticket.
func TestScanHitsNameTheirPlace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		host := "build-17.corp.example.org"
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Build on " + host + " fails",
			"summary": body{"goal": "Builds pass on " + host + "."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "e:1", "type": "note", "body": "Seen on " + host + "."}).
			WantStatus(t, http.StatusCreated)
		impl.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "i:1", "text": "Rebuild " + host}).
			WantStatus(t, http.StatusCreated)
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "question": "Retire " + host + "?",
			"options":        []any{body{"key": "A", "label": "Retire it"}, body{"key": "B", "label": "Keep it"}},
			"recommendation": body{"option": "A"}, "addressee": "role:owner", "fields": body{"blocks": []string{tk.Ticket.Key}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &raised)
		var got api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		lead.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"expected_version": got.Decision.Version, "kind": "option",
			"option": "A", "comment": "Retire " + host + " this week.", "idempotency_key": "a:1"}).WantStatus(t, http.StatusCreated)
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "internal-host", "kind": "literal", "pattern": "corp.example.org",
			"confidential": true, "reason": "Internal hosts stay out."}).WantStatus(t, http.StatusCreated)

		want := map[string]string{"ticket": tk.Ticket.Key, "summary": tk.Ticket.Key, "entry": tk.Ticket.Key, "item": tk.Ticket.Key,
			"decision": raised.Decision.Key, "decision_answer": raised.Decision.Key}
		seen := map[string]bool{}
		for after := ""; ; {
			q := url.Values{"scope": {"rows"}, "limit": {"200"}}
			if after != "" {
				q["after"] = []string{after}
			}
			var out api.LintScanOut
			impl.CallQuery("lint.scan", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, h := range out.Hits {
				if h.Rule != "internal-host" {
					continue
				}
				seen[h.Object] = true
				if k, ok := want[h.Object]; ok && h.Ticket != k {
					t.Errorf("a hit in %s %s names %q, want %s", h.Object, h.ID, h.Ticket, k)
				}
			}
			if out.Next == "" {
				break
			}
			after = out.Next
		}
		for object := range want {
			if !seen[object] {
				t.Errorf("no hit in a %s", object)
			}
		}
	})
}

// TestRedactionStalePlan: redaction.apply refuses 409 version_conflict
// when a target's field changed after the plan's as_of_seq, naming the
// event, and redacts nothing (slice 4 plan, section 2; R159; B2-G4); a
// change elsewhere since the plan refuses nothing; a fresh plan applies.
// Guard redact_stale_plan.
func TestRedactionStalePlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var tk, other api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "stale:1", "title": "Receipts for Zephyrquartz"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "stale:2", "title": "The footer"}).
			WantStatus(t, http.StatusCreated).JSON(t, &other)
		target := []any{body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}}
		plan := func() int64 {
			var p api.RedactionPlanOut
			lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &p)
			return p.AsOfSeq
		}
		apply := func(asOf int64, key string) *apitest.Response {
			return lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a code name in the title",
				"as_of_seq": asOf, "idempotency_key": key})
		}

		// The title is edited after the plan: refused, nothing redacted.
		asOf := plan()
		var got api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": tk.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		var upd api.TicketUpdateOut
		lead.Call("ticket.update", apitest.P{"key": tk.Ticket.Key}, body{"expected_version": got.Ticket.Version,
			"title": "Receipts for Zephyrquartz, gift cards too"}).WantStatus(t, http.StatusOK).JSON(t, &upd)
		p := apply(asOf, "r:stale").WantProblem(t, http.StatusConflict, "version_conflict")
		if len(p.EventsSince) == 0 || p.EventsSince[len(p.EventsSince)-1].Seq != upd.EventSeq || !strings.Contains(p.Fix, "redaction.plan") {
			t.Errorf("the refusal: %+v", p)
		}
		lead.Call("ticket.get", apitest.P{"key": tk.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.Title != "Receipts for Zephyrquartz, gift cards too" {
			t.Errorf("the title after the refusal: %q", got.Ticket.Title)
		}

		// Another ticket changes after a fresh plan: the plan holds.
		asOf = plan()
		lead.Call("ticket.update", apitest.P{"key": other.Ticket.Key}, body{"expected_version": int64(1), "title": "The footer, again"}).
			WantStatus(t, http.StatusOK)
		apply(asOf, "r:fresh").WantStatus(t, http.StatusCreated)
		// The title as it reads now is gone (the first title, another text
		// in ticket.created, is not this target's).
		if got := tablesHolding(t, w, engine, "Zephyrquartz, gift cards too"); len(got) > 0 {
			t.Errorf("the title is still in %v", got)
		}
		w.Check(t)
	})
}

// TestRedactEarlierValues: a secret pasted into a title and edited away
// lives on only in the older event, and redaction.plan lists that event
// under earlier, at the title's place in its payload; the words of
// another title found only in another ticket's events are listed among
// the occurrences with their seq. Ticked and applied, no table, read or
// event holds either text, and every check, the chain's included, passes
// (R160; D6). Guard redact_earlier.
func TestRedactEarlierValues(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		secret, words := "Zephyrquartz7731", "Rollout plan for Quartzmere-0420 hosts"
		create := func(key, title string) api.TicketCreateOut {
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": key, "title": title}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		retitle := func(key, title string) {
			var got api.TicketGetOut
			lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": got.Ticket.Version, "title": title}).WantStatus(t, http.StatusOK)
		}
		pasted := create("earlier:1", "Deploy notes for "+secret)
		retitle(pasted.Ticket.Key, "The deploy runbook")
		other := create("earlier:2", words)
		retitle(other.Ticket.Key, "Hosts to retire")
		kept := create("earlier:3", words)
		if got := tablesHolding(t, w, engine, secret); len(got) == 0 {
			t.Fatal("the secret is nowhere before the redaction")
		}

		targets := []any{body{"object": "ticket", "id": pasted.Ticket.Key, "field": "title"}, body{"object": "ticket", "id": kept.Ticket.Key, "field": "title"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var events []int64
		for _, e := range plan.Earlier {
			if e.Target == 0 && e.Type == "ticket.created" && e.Place == "title" && strings.Contains(e.Excerpt, secret) {
				events = append(events, e.Seq)
			}
		}
		if len(events) != 1 || plan.EarlierCount != len(plan.Earlier) {
			t.Fatalf("the plan's earlier values: %+v", plan.Earlier)
		}
		var elsewhere int
		for _, o := range plan.Occurrences {
			if o.Seq > 0 {
				if o.Object != "ticket" || o.Ticket != other.Ticket.Key || !strings.HasSuffix(o.Field, "title") {
					t.Errorf("an event occurrence %+v", o)
				}
				events = append(events, o.Seq)
				elsewhere++
			}
		}
		if elsewhere != 2 {
			t.Errorf("the other ticket's two events holding the words: %+v", plan.Occurrences)
		}
		// An event the plan does not offer to tick is refused: the kept
		// ticket's own, which the apply redacts with its target anyway.
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a secret in a title", "as_of_seq": plan.AsOfSeq,
			"events": []int64{kept.EventSeq}, "idempotency_key": "r:bad"}).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")

		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a secret in a title", "as_of_seq": plan.AsOfSeq,
			"events": events, "idempotency_key": "r:earlier"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if applied.Redaction.Counts.Events < plan.Counts.Events+len(events) {
			t.Errorf("applied %+v with %d events ticked; planned %+v", applied.Redaction.Counts, len(events), plan.Counts)
		}
		for _, text := range []string{secret, words} {
			if got := tablesHolding(t, w, engine, text); len(got) > 0 {
				t.Errorf("%q is still in %v", text, got)
			}
		}
		// No read holds them: the tickets and the workspace's events.
		for _, r := range []*apitest.Response{
			lead.Call("ticket.get", apitest.P{"key": pasted.Ticket.Key}, nil).WantStatus(t, http.StatusOK),
			lead.Call("ticket.get", apitest.P{"key": other.Ticket.Key}, nil).WantStatus(t, http.StatusOK),
			lead.CallQuery("event.list", nil, url.Values{"after": {apitest.PA + ":0"}, "limit": {"500"}}, nil).WantStatus(t, http.StatusOK),
		} {
			if strings.Contains(string(r.Body), secret) || strings.Contains(string(r.Body), "Quartzmere") {
				t.Errorf("a read still holds the text: %.200s", r.Body)
			}
		}
		w.Check(t)
	})
}

// TestRedactEarlierOnly: a target may leave its text now as it is (R160's
// B1-Q1). A secret pasted into a title and edited away to a clean one is
// in ticket.created and in ticket.updated's was; the plan of the title
// with earlier_only lists both and no place of the title now; ticked and
// applied, the secret is in no table, read or event, the title reads as it
// did, and every check, the chain's included, passes. earlier_only with
// nothing ticked, or on a file, is refused. Guard redact_earlier_only.
func TestRedactEarlierOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		secret, clean := "Zephyrquartz7731", "The deploy runbook"
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "only:1", "title": "Deploy notes for " + secret}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var got api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": tk.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		lead.Call("ticket.update", apitest.P{"key": tk.Ticket.Key}, body{"expected_version": got.Ticket.Version, "title": clean}).
			WantStatus(t, http.StatusOK)

		targets := []any{body{"object": "ticket", "id": tk.Ticket.Key, "field": "title", "earlier_only": true}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var events []int64
		types := map[string]bool{}
		for _, e := range plan.Earlier {
			if strings.Contains(e.Excerpt, secret) {
				events = append(events, e.Seq)
				types[e.Type] = true
			}
		}
		if !types["ticket.created"] || !types["ticket.updated"] || plan.Counts.Rows != 0 || plan.Counts.Events != 0 {
			t.Fatalf("the plan: earlier %+v, counts %+v", plan.Earlier, plan.Counts)
		}
		// Nothing ticked: it would change nothing, so it is refused.
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a secret in a title", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "r:none"}).WantProblem(t, http.StatusBadRequest, "validation_failed")
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a secret in a title", "as_of_seq": plan.AsOfSeq,
			"events": events, "idempotency_key": "r:only"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if applied.Redaction.Counts.Rows != 0 || applied.Redaction.Counts.Events != len(events) {
			t.Errorf("applied %+v for %d events", applied.Redaction.Counts, len(events))
		}
		if got := tablesHolding(t, w, engine, secret); len(got) > 0 {
			t.Errorf("the secret is still in %v", got)
		}
		lead.Call("ticket.get", apitest.P{"key": tk.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.Title != clean {
			t.Errorf("the title reads %q, want %q as it was", got.Ticket.Title, clean)
		}
		r := lead.CallQuery("event.list", nil, url.Values{"after": {apitest.PA + ":0"}, "limit": {"500"}}, nil).WantStatus(t, http.StatusOK)
		if strings.Contains(string(r.Body), secret) {
			t.Error("event.list still holds the secret")
		}
		// A file has no earlier values.
		file := w.InsertAttachment(t, tk.Ticket.Key, "image/png", 16, 10, "lead")
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{body{"object": "attachment", "id": file,
			"field": "content", "earlier_only": true}}}).WantProblem(t, http.StatusBadRequest, "validation_failed")
		w.Check(t)
	})
}

// TestRedactOtherCase: a title that differs from an earlier one in case
// alone is another text on both databases: the plan lists the event holding
// the earlier one to tick, and with it ticked no table holds either.
func TestRedactOtherCase(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		var tk api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "t", "title": "quillbornhaven rollout"}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		lead.Call("ticket.update", apitest.P{"key": tk.Ticket.Key}, body{"expected_version": int64(1), "title": "Quillbornhaven rollout"}).
			WantStatus(t, http.StatusOK)
		targets := []any{body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", ws, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Events != 1 || len(plan.Earlier) != 1 {
			t.Fatalf("the plan counts %d events and lists %+v; want ticket.updated, and ticket.created to tick", plan.Counts.Events, plan.Earlier)
		}
		lead.Call("redaction.apply", ws, body{"targets": targets, "events": []int64{plan.Earlier[0].Seq}, "reason": "a code name",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r"}).WantStatus(t, http.StatusCreated)
		if got := tablesHolding(t, w, engine, "quillbornhaven"); len(got) > 0 {
			t.Errorf("the name is still in %v", got)
		}
	})
}

// TestRedactedEntryClosedLater: an entry whose entry.appended carries the
// marker alone, closed afterwards by another entry, is left to the
// redaction's record: a status redacted and then superseded by the next
// status, and a question redacted and then answered, each pass every
// check.
func TestRedactedEntryClosedLater(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "later:t", "title": "Checkout totals"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var status, question api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "later:status", "type": "status",
			"body": "Building on Zephyrquartz."}).WantStatus(t, http.StatusCreated).JSON(t, &status)
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "later:question", "type": "question",
			"body": "Is Zephyrquartz still the build host?", "fields": body{"addressee": "any_human"}}).WantStatus(t, http.StatusCreated).JSON(t, &question)
		target := []any{body{"object": "entry", "id": status.Entry.ID, "field": "body"}, body{"object": "entry", "id": question.Entry.ID, "field": "body"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a build host",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:later"}).WantStatus(t, http.StatusCreated)
		var next api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "later:status2", "type": "status",
			"body": "Building on the new host."}).WantStatus(t, http.StatusCreated).JSON(t, &next)
		lead.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "later:answer", "type": "answer",
			"body": "No, the new one.", "fields": body{"target": question.Entry.ID}}).WantStatus(t, http.StatusCreated)
		var got api.EntryGetOut
		lead.Call("entry.get", apitest.P{"key": tk.Ticket.Key, "id": status.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Entry.State != api.EntrySuperseded || got.Entry.SupersededBy != next.Entry.ID {
			t.Fatalf("the redacted status is %s, superseded by %q; want superseded by %s", got.Entry.State, got.Entry.SupersededBy, next.Entry.ID)
		}
		w.Check(t)
	})
}

// TestRedactedCreationThenChanged: an item, a link and a decision whose
// creating event carries the marker alone, changed afterwards, are left to
// the redaction's record: an item redacted and then done, a link redacted
// and then removed, and a decision whose question is redacted and then
// answered, each pass every check.
func TestRedactedCreationThenChanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "changed:t", "title": "Checkout totals"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var item api.ItemAddOut
		impl.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "changed:item", "text": "Move the build off Zephyrquartz"}).
			WantStatus(t, http.StatusCreated).JSON(t, &item)
		var link api.LinkAddOut
		impl.Call("link.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "changed:link", "kind": "external",
			"url": "https://ci.example.org/zephyrquartz/runs/7"}).WantStatus(t, http.StatusCreated).JSON(t, &link)
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "changed:d", "question": "Keep Zephyrquartz as the build host?",
			"options":        []any{body{"key": "A", "label": "Keep it"}, body{"key": "B", "label": "Move"}},
			"recommendation": body{"option": "B"}, "addressee": "role:owner", "fields": body{"blocks": []string{tk.Ticket.Key}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &raised)
		var d api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		target := []any{body{"object": "item", "id": item.Item.ID, "field": "text"}, body{"object": "link", "id": link.Link.ID, "field": "url"},
			body{"object": "decision", "id": raised.Decision.Key, "field": "question"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a build host",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:changed"}).WantStatus(t, http.StatusCreated)
		impl.Call("item.update", apitest.P{"key": tk.Ticket.Key, "id": item.Item.ID}, body{"idempotency_key": "changed:done",
			"expected_version": item.Item.Version, "state": "done"}).WantStatus(t, http.StatusOK)
		impl.Call("link.remove", apitest.P{"key": tk.Ticket.Key, "id": link.Link.ID}, body{"idempotency_key": "changed:unlink",
			"expected_version": link.Link.Version}).WantStatus(t, http.StatusOK)
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		lead.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"expected_version": d.Decision.Version, "kind": "option",
			"option": "B", "idempotency_key": "changed:answer"}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestRedactedProposal: a proposal is a redaction's target, its row and
// its events alike (R162's FC-G6). A ticket title's words in a proposal's
// reason: the plan lists the reason and the proposal's proposal.created,
// whose needs name the reason, and the apply takes them together, so the
// row and the event both read the marker. Denied for a reason holding
// other words, that reason is redacted too, its proposal.denied then
// carrying the marker; every check passes. A pending proposal whose body
// a redaction took can no longer be approved, and its refusal says to deny
// it.
func TestRedactedProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		const secret = "zephyrquartz-staging-07-host"
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "occ:t", "title": secret}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		var c map[string]any
		raw, _ := json.Marshal(cfg.Config)
		_ = json.Unmarshal(raw, &c)
		labels, _ := c["labels"].([]any)
		c["labels"] = append(labels, "hosts")
		var prop api.ProposalCreateOut
		coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "occ:p", "operation": "config.change",
			"params": body{"ws": apitest.PA}, "body": body{"expected_version": cfg.ConfigVersion, "config": c},
			"reason": "Hosts such as " + secret + " need a label."}).WantStatus(t, http.StatusCreated).JSON(t, &prop)
		target := []any{body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var events []int64
		targets := target
		for _, o := range plan.Occurrences {
			if o.Object != "proposal" {
				continue
			}
			if o.Seq == 0 {
				if o.Ticket != prop.Proposal.Key || o.Field != "reason" {
					t.Errorf("the proposal's row occurrence: %+v", o)
				}
				continue
			}
			events = append(events, o.Seq)
			for _, n := range o.Needs {
				targets = append(targets, body{"object": n.Object, "id": n.ID, "field": n.Field})
			}
		}
		if len(events) != 1 || len(targets) != 2 {
			t.Fatalf("the plan lists %+v; want the proposal's event among the occurrences, needing its reason", plan.Occurrences)
		}
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "events": events, "reason": "a host name",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:occ"}).WantStatus(t, http.StatusCreated)
		var pg api.ProposalGetOut
		lead.Call("proposal.get", apitest.P{"key": prop.Proposal.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &pg)
		if !strings.HasPrefix(pg.Proposal.Reason, "redacted by ") {
			t.Errorf("the proposal's reason reads %q", pg.Proposal.Reason)
		}
		lead.Call("proposal.deny", apitest.P{"key": prop.Proposal.Key}, body{"reason": "Not for build-07.staging.example.org"}).WantStatus(t, http.StatusOK)
		deny := []any{body{"object": "proposal", "id": prop.Proposal.Key, "field": "decide_reason"}}
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": deny}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Rows != 1 || plan.Counts.Events != 1 {
			t.Errorf("the denial's reason: counts %+v; want its row and its proposal.denied", plan.Counts)
		}
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": deny, "reason": "a host name", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "r:deny"}).WantStatus(t, http.StatusCreated)

		// A pending proposal's body redacted: no request matches it now.
		var made api.ProposalCreateOut
		v2 := body{"target_kind": "ticket", "target": "bug", "activate": true, "sections": []any{body{"heading": "Steps"}},
			"fields": []any{body{"name": "environment", "type": "text", "doc": "As on build-07.staging.example.org."}}}
		propose := body{"idempotency_key": "occ:tp", "reason": "Every bug names its host."}
		for k, v := range v2 {
			propose[k] = v
		}
		coord.Call("template.propose", apitest.P{"ws": apitest.PA, "key": "incident"}, propose).WantStatus(t, http.StatusCreated).JSON(t, &made)
		doc := []any{body{"object": "proposal", "id": made.Proposal.Key, "field": "body.fields[0].doc"}}
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": doc}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": doc, "reason": "a host name", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "r:doc"}).WantStatus(t, http.StatusCreated)
		lead.Call("proposal.get", apitest.P{"key": made.Proposal.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &pg)
		approve := body{"proposal": made.Proposal.Key}
		raw, _ = json.Marshal(pg.Proposal.Body)
		_ = json.Unmarshal(raw, &approve)
		approve["proposal"] = made.Proposal.Key
		p := lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "incident"}, approve).WantProblem(t, http.StatusUnprocessableEntity, "proposal_mismatch")
		if !strings.Contains(p.Detail, "can no longer be approved") || !strings.HasPrefix(p.Fix, "Deny "+made.Proposal.Key) {
			t.Errorf("approving a redacted proposal: %q, %q", p.Detail, p.Fix)
		}
		lead.Call("proposal.deny", apitest.P{"key": made.Proposal.Key}, body{"reason": "Its body is redacted"}).WantStatus(t, http.StatusOK)
		if held := tablesHolding(t, w, engine, "build-07.staging"); len(held) > 0 {
			t.Errorf("after the redactions the host is still in %v", held)
		}
		w.Check(t)
	})
}

// TestScanReadsMarks: lint.scan reads an entry's body with the marks and
// hosts its entry.appended event records, in the rows and in the event, so
// a path it marks is no hit though its host has since gone; the scan still
// reads the entry, and a rule added since finds its name (R209, BAT-29).
func TestScanReadsMarks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "win-old", "implementer")
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Clear the capture folders"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "e:1", "type": "note",
			"body": `The orion run empties [D:\captures\run-3](host:win-old) and ["/srv/app/logs"](host:win-old).`}).
			WantStatus(t, http.StatusCreated)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE connection SET revoked_at = ? WHERE id = ?",
			w.Clock.NowMs()-1, impl.ConnectionID); err != nil {
			t.Fatal(err)
		}
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "code-name", "kind": "literal", "pattern": "orion",
			"reason": "Code names stay out."}).WantStatus(t, http.StatusCreated)
		for _, scope := range []string{"rows", "events"} {
			var out api.LintScanOut
			lead.CallQuery("lint.scan", apitest.P{"ws": apitest.PA}, url.Values{"scope": {scope}, "limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			var rules []string
			for _, h := range out.Hits {
				if h.Object == "entry" {
					rules = append(rules, h.Field+":"+h.Rule)
				}
			}
			if want := "body:code-name"; strings.Join(rules, " ") != want {
				t.Errorf("scope %s: the entry's hits %v, want %s alone", scope, rules, want)
			}
		}
	})
}

// TestRedactAnswerGivenAgain (BAT-130): an agent answers a decision and a
// person answers it again, overriding it; redacting either answer's text,
// or both, leaves World.Check and baton audit verify passing on both
// engines, and neither word is in any table once both are redacted.
func TestRedactAnswerGivenAgain(t *testing.T) {
	for _, which := range []string{"first", "second", "both"} {
		t.Run(which, func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				w := apitest.New(t, engine)
				lead := w.Lead()
				impl := w.Agent("impl-1", "box-a", "implementer")
				rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
				var raised api.DecisionRaiseOut
				impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "kind": "technical",
					"addressee": "role:reviewer", "question": "Which receipt does a guest get?",
					"options":        []any{body{"key": "A", "label": "Email"}, body{"key": "B", "label": "Page"}},
					"recommendation": body{"option": "A"}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
				key := raised.Decision.Key
				answer := func(c *apitest.Client, b body, idem string) string {
					var d api.DecisionGetOut
					lead.Call("decision.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &d)
					b["expected_version"], b["idempotency_key"] = d.Decision.Version, idem
					var out api.DecisionAnswerOut
					c.Call("decision.answer", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
					return out.Answer
				}
				first := answer(rev, body{"kind": "option", "option": "A", "text": "The Zebrasecret code."}, "a:1")
				second := answer(lead, body{"kind": "override", "option": "B", "text": "The Okapisecret link."}, "a:2")
				var targets []any
				if which != "second" {
					targets = append(targets, body{"object": "decision_answer", "id": first, "field": "text"})
				}
				if which != "first" {
					targets = append(targets, body{"object": "decision_answer", "id": second, "field": "text"})
				}
				var plan api.RedactionPlanOut
				lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
				lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a secret",
					"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantStatus(t, http.StatusCreated)
				if which == "both" {
					for _, word := range []string{"Zebrasecret", "Okapisecret"} {
						if got := tablesHolding(t, w, engine, word); len(got) > 0 {
							t.Errorf("%s is still in %v", word, got)
						}
					}
				}
				w.Check(t)
				w.Audit(t)
			})
		})
	}
}

// TestRedactThenChangedAgain (BAT-146, BAT-149): an object whose
// text-bearing event is redacted gets another event of its own afterwards,
// and World.Check and baton audit verify pass on both engines: an item
// whose text an update set, then done; a wait whose reason is redacted,
// then closed; a summary's notes, then its next step; a ticket whose
// title is redacted (its ticket.created), then moved; a move's field
// redacted (its ticket.transitioned), then moved again; an answer
// redacted, then its question taken back to open; and a question closed
// with its ticket, the close's reason redacted, then the ticket reopened,
// which opens the question again.
func TestRedactThenChangedAgain(t *testing.T) {
	const secret = "Zebrasecret"
	type kind struct {
		name string
		// run makes the object and its text-bearing event, and returns the
		// redaction's target and the change that follows it.
		run func(t *testing.T, lead, impl *apitest.Client, key string) (target body, then func())
	}
	move := func(t *testing.T, c *apitest.Client, key, to string, b body) {
		t.Helper()
		var tk api.TicketGetOut
		c.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		b["expected_version"], b["to"] = tk.Ticket.Version, to
		c.Call("ticket.transition", apitest.P{"key": key}, b).WantStatus(t, http.StatusOK)
	}
	question := func(t *testing.T, impl *apitest.Client, key string) string {
		t.Helper()
		var q api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "again:question", "type": "question",
			"body": "Which host runs the build?", "fields": body{"addressee": "lead"}}).WantStatus(t, http.StatusCreated).JSON(t, &q)
		return q.Entry.ID
	}
	entry := func(t *testing.T, c *apitest.Client, key, id string) api.EntryView {
		t.Helper()
		var got api.EntryGetOut
		c.Call("entry.get", apitest.P{"key": key, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		return got.Entry
	}
	wontFix := func() body { return body{"fields": body{"wont_fix_reason": "Duplicate of an earlier ticket"}} }
	reopen := func() body {
		return body{"reason": "Reopened for more work", "summary": body{"expected_version": 1, "goal": "The totals are right."}}
	}
	kinds := []kind{
		{"ticket", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			return body{"object": "ticket", "id": key, "field": "title"}, func() {
				move(t, lead, key, "wont-fix", wontFix())
			}
		}},
		{"move", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			move(t, lead, key, "wont-fix", body{"fields": body{"wont_fix_reason": "Moved to " + secret}})
			return body{"object": "ticket", "id": key, "field": "fields.wont_fix_reason"}, func() {
				move(t, lead, key, "ready", reopen())
				move(t, lead, key, "wont-fix", wontFix())
			}
		}},
		{"answer", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			q := question(t, impl, key)
			var a api.EntryAppendOut
			lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "again:answer", "type": "answer",
				"body": "The one on " + secret + ".", "fields": body{"target": q}}).WantStatus(t, http.StatusCreated).JSON(t, &a)
			if got := entry(t, lead, key, q); got.State != api.EntryAnswered {
				t.Fatalf("the question is %s after its answer, want %s", got.State, api.EntryAnswered)
			}
			return body{"object": "entry", "id": a.Entry.ID, "field": "body"}, func() {
				impl.Call("entry.set_state", apitest.P{"key": key, "id": q}, body{"state": api.EntryOpen,
					"expected_version": entry(t, lead, key, q).Version}).WantStatus(t, http.StatusOK)
			}
		}},
		{"closed question", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			q := question(t, impl, key)
			move(t, lead, key, "wont-fix", wontFix())
			if got := entry(t, lead, key, q); got.State != api.EntryClosed {
				t.Fatalf("the question is %s after the close, want %s", got.State, api.EntryClosed)
			}
			return body{"object": "entry", "id": q, "field": "reason"}, func() {
				move(t, lead, key, "ready", reopen())
				if got := entry(t, lead, key, q); got.State != api.EntryOpen {
					t.Errorf("the question is %s after the reopen, want %s", got.State, api.EntryOpen)
				}
			}
		}},
		{"item", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			var item api.ItemAddOut
			impl.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": "again:item", "text": "Move the build"}).
				WantStatus(t, http.StatusCreated).JSON(t, &item)
			var up api.ItemUpdateOut
			impl.Call("item.update", apitest.P{"key": key, "id": item.Item.ID}, body{"idempotency_key": "again:text",
				"expected_version": item.Item.Version, "fields": body{"text": "Move the build off " + secret}}).WantStatus(t, http.StatusOK).JSON(t, &up)
			return body{"object": "item", "id": item.Item.ID, "field": "text"}, func() {
				impl.Call("item.update", apitest.P{"key": key, "id": item.Item.ID}, body{"idempotency_key": "again:done",
					"expected_version": up.Item.Version, "state": "done"}).WantStatus(t, http.StatusOK)
			}
		}},
		{"wait", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			var added api.WaitAddOut
			impl.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": "again:wait", "kind": "actor", "target": "lead",
				"reason": "Until " + secret + " is gone"}).WantStatus(t, http.StatusCreated).JSON(t, &added)
			return body{"object": "wait", "id": added.Wait.ID, "field": "reason"}, func() {
				var got api.WaitGetOut
				impl.Call("wait.get", apitest.P{"key": key, "id": added.Wait.ID}, nil).WantSuccess(t).JSON(t, &got)
				impl.Call("wait.close", apitest.P{"key": key, "id": added.Wait.ID}, body{"idempotency_key": "again:close",
					"expected_version": got.Wait.Version, "reason": "Settled in the review"}).WantSuccess(t)
			}
		}},
		{"summary", func(t *testing.T, lead, impl *apitest.Client, key string) (body, func()) {
			var s api.SummaryGetOut
			impl.Call("summary.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &s)
			impl.Call("summary.update", apitest.P{"key": key}, body{"idempotency_key": "again:notes", "expected_version": s.Summary.Version,
				"notes": "Built on " + secret}).WantSuccess(t)
			return body{"object": "summary", "id": key, "field": "notes"}, func() {
				impl.Call("summary.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &s)
				impl.Call("summary.update", apitest.P{"key": key}, body{"idempotency_key": "again:next", "expected_version": s.Summary.Version,
					"next_step": "Move the build"}).WantSuccess(t)
			}
		}},
	}
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				w := apitest.New(t, engine)
				lead := w.Lead()
				impl := w.Agent("impl-1", "box-a", "implementer")
				var tk api.TicketCreateOut
				lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "again:t", "title": "Checkout totals"}).
					WantStatus(t, http.StatusCreated).JSON(t, &tk)
				target, then := k.run(t, lead, impl, tk.Ticket.Key)
				targets := []any{target}
				var plan api.RedactionPlanOut
				lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
				if plan.Counts.Events == 0 {
					t.Fatalf("the plan takes no event: %+v", plan.Counts)
				}
				lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a build host",
					"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:again"}).WantStatus(t, http.StatusCreated)
				then()
				if got := tablesHolding(t, w, engine, secret); len(got) > 0 {
					t.Errorf("%s is still in %v", secret, got)
				}
				w.Check(t)
				w.Audit(t)
			})
		})
	}
}

// TestReplayTakesNoGap (BAT-130, BAT-146): the decision and item replays
// take a redacted event's version, never a gap. A decision.answered or
// item.updated whose version_after is moved by hand fails its replay,
// redacted or not, and passes once it is moved back.
func TestReplayTakesNoGap(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "gap:t", "title": "Checkout totals"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var it api.ItemAddOut
		impl.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "gap:item", "text": "Move the build"}).
			WantStatus(t, http.StatusCreated).JSON(t, &it)
		impl.Call("item.update", apitest.P{"key": tk.Ticket.Key, "id": it.Item.ID}, body{"idempotency_key": "gap:text",
			"expected_version": it.Item.Version, "fields": body{"text": "Move the build off Zebrasecret"}}).WantStatus(t, http.StatusOK)
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "gap:d", "kind": "technical",
			"addressee": "role:reviewer", "question": "Which receipt does a guest get?",
			"options": []any{body{"key": "A", "label": "Email"}, body{"key": "B", "label": "Page"}}, "recommendation": body{"option": "A"}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		var d api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantSuccess(t).JSON(t, &d)
		rev.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"idempotency_key": "gap:a", "expected_version": d.Decision.Version,
			"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		ctx := context.Background()
		// The event table refuses an update; the tamper takes its trigger off.
		on := ""
		if engine == store.Postgres {
			on = " ON event"
		}
		if _, err := w.Store().W.ExecContext(ctx, "DROP TRIGGER event_no_update"+on); err != nil {
			t.Fatal(err)
		}
		shift := func(object, typ string, replay func(context.Context, store.Queryer) error) {
			t.Helper()
			for _, by := range []int{1, -1} {
				if _, err := w.Store().W.ExecContext(ctx, "UPDATE event SET version_after = version_after + ? WHERE object_type = ? AND type = ?", by, object, typ); err != nil {
					t.Fatal(err)
				}
				if err := replay(ctx, w.Store().R); by == 1 && (err == nil || !strings.Contains(err.Error(), "has version_after")) || by == -1 && err != nil {
					t.Errorf("%s moved by %d: replay %v", typ, by, err)
				}
			}
		}
		shift("item", "item.updated", item.Replay)
		shift("decision", "decision.answered", decision.Replay)
		targets := []any{body{"object": "item", "id": it.Item.ID, "field": "text"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a build host",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "gap:r"}).WantStatus(t, http.StatusCreated)
		shift("item", "item.updated", item.Replay)
	})
}

// started runs decision's and similar's part of a server's start.
func started(t *testing.T, w *apitest.World) {
	t.Helper()
	for _, m := range []deps.Module{decision.Module(), similar.Module()} {
		if err := m.Start(context.Background(), deps.Deps{Store: w.Store()}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRedactAnswerTextDerived: an answer's text is the body of a decision
// entry on each ticket the decision is about, so its redaction makes those
// tickets' profiles anew: its word is in no column of any table and
// ticket.similar matches neither ticket by it. A profile left with the word
// by an older build's redaction is made anew by the next start, and only
// once.
func TestRedactAnswerTextDerived(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws, ctx := w.Lead(), apitest.P{"ws": apitest.PA}, context.Background()
		const word = "Zephyrquartz"
		var keys []string
		for _, title := range []string{"Checkout totals", "Gift card order"} {
			var tk api.TicketCreateOut
			lead.Call("ticket.create", ws, body{"idempotency_key": title[:4], "title": title}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
			keys = append(keys, tk.Ticket.Key)
		}
		var raised api.DecisionRaiseOut
		w.Agent("impl-1", "box-a", "implementer").Call("decision.raise", ws, body{"idempotency_key": "d:1", "question": "Which applies first?",
			"options":        []any{body{"key": "A", "label": "Discount first"}, body{"key": "B", "label": "Gift card first"}},
			"recommendation": body{"option": "A"}, "addressee": "role:owner", "fields": body{"blocks": keys}}).
			WantStatus(t, http.StatusCreated).JSON(t, &raised)
		var ans api.DecisionAnswerOut
		lead.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"expected_version": 1, "kind": "option",
			"option": "A", "text": "A, once " + word + " has agreed.", "idempotency_key": "a:1"}).WantStatus(t, http.StatusCreated).JSON(t, &ans)
		matched := func() int {
			var out api.TicketSimilarOut
			lead.Call("ticket.similar", ws, body{"text": word}).WantStatus(t, http.StatusOK).JSON(t, &out)
			return len(out.Rows)
		}
		type profile struct {
			id, terms string
			seq       int64
		}
		var held []profile
		rows, err := w.Store().R.QueryContext(ctx, "SELECT ticket_id, terms, updated_seq FROM ticket_profile")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var p profile
			if err := rows.Scan(&p.id, &p.terms, &p.seq); err != nil {
				t.Fatal(err)
			}
			held = append(held, p)
		}
		rows.Close()
		if n := matched(); n != 2 {
			t.Fatalf("before the redaction, the word matches %d tickets, want 2", n)
		}
		redacts(t, w, "r:1", body{"object": "decision_answer", "id": ans.Answer, "field": "text"})
		if got := tablesHolding(t, w, engine, word); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		if n := matched(); n != 0 {
			t.Errorf("after the redaction, the word matches %d tickets", n)
		}
		// As an older build's redaction left them.
		for _, p := range held {
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket_profile SET terms = ?, updated_seq = ? WHERE ticket_id = ?", p.terms, p.seq, p.id); err != nil {
				t.Fatal(err)
			}
		}
		started(t, w)
		if got := tablesHolding(t, w, engine, word); len(got) > 0 {
			t.Errorf("after a start, the word is still in %v", got)
		}
		if n, err := similar.Rebuild(ctx, w.Store(), true); n != 0 || err != nil {
			t.Errorf("the start after it made %d tickets anew (%v), want none", n, err)
		}
		w.Check(t)
	})
}

// TestRedactDecisionInParts: a decision's option is redacted, then its
// question, which holds the option's words and more, in one redaction or
// in two: the question's other words are in no column of any table, the
// decision's search copy included. A copy an older build left with them is
// made anew by the next start.
func TestRedactDecisionInParts(t *testing.T) {
	for _, once := range []bool{true, false} {
		t.Run(fmt.Sprintf("once=%v", once), func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				w := apitest.New(t, engine)
				const word = "Okaforwren"
				var raised api.DecisionRaiseOut
				w.Agent("impl-1", "box-a", "implementer").Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1",
					"question": "Does Mirabelfox " + word + " see the draft?", "options": []any{body{"key": "A", "label": "Mirabelfox"},
						body{"key": "B", "label": "Nobody"}}, "recommendation": body{"option": "A"}, "addressee": "role:owner"}).
					WantStatus(t, http.StatusCreated).JSON(t, &raised)
				label := body{"object": "decision", "id": raised.Decision.Key, "field": "options[0].label"}
				question := body{"object": "decision", "id": raised.Decision.Key, "field": "question"}
				if once {
					redacts(t, w, "r:1", label, question)
				} else {
					redacts(t, w, "r:1", label)
					redacts(t, w, "r:2", question)
				}
				if got := tablesHolding(t, w, engine, word); len(got) > 0 {
					t.Errorf("the question's word is still in %v", got)
				}
				if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE decision SET search_text = 'does redacted by lead okaforwren see it?'"); err != nil {
					t.Fatal(err)
				}
				started(t, w)
				if got := tablesHolding(t, w, engine, word); len(got) > 0 {
					t.Errorf("after a start, the question's word is still in %v", got)
				}
				w.Check(t)
			})
		})
	}
}

// redacts plans and applies a redaction of targets.
func redacts(t *testing.T, w *apitest.World, idem string, targets ...any) {
	t.Helper()
	var plan api.RedactionPlanOut
	w.Lead().Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
	w.Lead().Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a name", "as_of_seq": plan.AsOfSeq,
		"idempotency_key": idem}).WantStatus(t, http.StatusCreated)
}
