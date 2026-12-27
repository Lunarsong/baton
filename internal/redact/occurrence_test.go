package redact_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/textstore"
)

// otter is the words the occurrence tests put in a ticket's title and in
// one other place: 29 characters, past the 16 the plan looks for.
const otter = "rotate-the-otter-cabinet-0729"

// TestOccurrenceEventGoesWithItsRow: for each kind of object a redaction
// names, a ticket's title holds the words and one other object holds
// them too. The plan lists that object's row and its event, the event
// naming the row's field in needs; the apply refuses the event alone,
// which would read the marker while the row keeps the words, and takes it
// with the needed fields. Afterwards no column of any table holds the
// words, and every check passes (D6; R162's FC-G6). Guard
// redact_occurrence_needs.
func TestOccurrenceEventGoesWithItsRow(t *testing.T) {
	cases := []struct {
		name  string
		place func(t *testing.T, w *apitest.World, key string)
	}{
		{"ticket", func(t *testing.T, w *apitest.World, key string) {
			w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "o:t", "title": "Retire " + otter}).
				WantStatus(t, http.StatusCreated)
		}},
		{"summary", func(t *testing.T, w *apitest.World, key string) {
			lead := w.Lead()
			var s api.SummaryGetOut
			lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			lead.Call("summary.update", apitest.P{"key": key}, body{"idempotency_key": "o:s", "expected_version": s.Summary.Version,
				"goal": "Stop the " + otter + " job"}).WantStatus(t, http.StatusOK)
		}},
		{"entry", func(t *testing.T, w *apitest.World, key string) {
			w.Lead().Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "o:e", "type": "note", "body": "Seen on " + otter + "."}).
				WantStatus(t, http.StatusCreated)
		}},
		{"decision", func(t *testing.T, w *apitest.World, key string) {
			w.Agent("impl-1", "box-a", "implementer").Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "o:d",
				"question": "Keep " + otter + "?", "options": []any{body{"key": "A", "label": "Keep it"}, body{"key": "B", "label": "Move"}},
				"recommendation": body{"option": "B"}, "addressee": "role:owner", "fields": body{"blocks": []string{key}}}).WantStatus(t, http.StatusCreated)
		}},
		{"decision_answer", func(t *testing.T, w *apitest.World, key string) {
			answered(t, w, otter)
		}},
		{"item", func(t *testing.T, w *apitest.World, key string) {
			w.Agent("impl-1", "box-a", "implementer").Call("item.add", apitest.P{"key": key}, body{"idempotency_key": "o:i",
				"text": "Move off " + otter}).WantStatus(t, http.StatusCreated)
		}},
		{"link", func(t *testing.T, w *apitest.World, key string) {
			w.Agent("impl-1", "box-a", "implementer").Call("link.add", apitest.P{"key": key}, body{"idempotency_key": "o:l", "kind": "external",
				"url": "https://ci.example.org/" + otter + "/runs/7"}).WantStatus(t, http.StatusCreated)
		}},
		{"wait", func(t *testing.T, w *apitest.World, key string) {
			w.Agent("impl-1", "box-a", "implementer").Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": "o:w", "kind": "actor",
				"target": "lead", "reason": "Until " + otter + " is gone"}).WantStatus(t, http.StatusCreated)
		}},
		{"attachment filename", func(t *testing.T, w *apitest.World, key string) {
			w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach")).Upload(key, otter+".log", []byte("first\n"),
				apitest.UploadForm{IdempotencyKey: "o:u", FileType: "text/plain"}).WantStatus(t, http.StatusCreated)
		}},
		{"attachment meta", func(t *testing.T, w *apitest.World, key string) {
			w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach")).Upload(key, "run.log", []byte("first\n"),
				apitest.UploadForm{IdempotencyKey: "o:u", FileType: "text/plain", Meta: map[string]string{"host": otter}}).WantStatus(t, http.StatusCreated)
		}},
		{"template_version", func(t *testing.T, w *apitest.World, key string) {
			w.Lead().Call("template.edit", apitest.P{"ws": apitest.PA, "key": "incident"}, body{"idempotency_key": "o:tv", "target_kind": "ticket",
				"target": "bug", "activate": true, "fields": []any{body{"name": "environment", "type": "text", "doc": "As on " + otter + "."}},
				"sections": []any{body{"heading": "Steps"}}}).WantStatus(t, http.StatusOK)
		}},
		{"proposal", func(t *testing.T, w *apitest.World, key string) {
			coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
			coord.Call("template.propose", apitest.P{"ws": apitest.PA, "key": "incident"}, body{"idempotency_key": "o:p", "target_kind": "ticket",
				"target": "bug", "activate": true, "fields": []any{body{"name": "environment", "type": "text", "doc": "Where " + otter + " runs."}},
				"sections": []any{body{"heading": "Steps"}}, "reason": "Since " + otter + " moved."}).WantStatus(t, http.StatusCreated)
		}},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				w := apitest.New(t, engine)
				lead := w.Lead()
				var tk api.TicketCreateOut
				lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "o:target", "title": otter}).
					WantStatus(t, http.StatusCreated).JSON(t, &tk)
				c.place(t, w, tk.Ticket.Key)
				target := body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}
				var plan api.RedactionPlanOut
				lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{target}}).WantStatus(t, http.StatusOK).JSON(t, &plan)
				var events []int64
				targets := []any{target}
				seen := map[string]bool{}
				add := func(object, id, field string) {
					if k := object + "|" + id + "|" + field; !seen[k] {
						seen[k] = true
						targets = append(targets, body{"object": object, "id": id, "field": field})
					}
				}
				needed := 0
				for _, o := range plan.Occurrences {
					t.Logf("occurrence: %s %s %s %q seq %d needs %+v", o.Ticket, o.Object, o.ID, o.Field, o.Seq, o.Needs)
					if o.Seq == 0 {
						add(o.Object, o.ID, o.Field)
						continue
					}
					events = append(events, o.Seq)
					for _, n := range o.Needs {
						needed++
						add(n.Object, n.ID, n.Field)
					}
				}
				if len(events) == 0 || needed == 0 || len(targets) == 1 {
					t.Fatalf("the plan lists %d events, %d needed fields and %d rows; want the other %s's row, its event and the row's field in its needs",
						len(events), needed, len(targets)-1, c.name)
				}
				// The event alone would read the marker while its row keeps
				// the words: refused.
				p := lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": []any{target}, "events": events, "reason": "a cabinet",
					"as_of_seq": plan.AsOfSeq, "idempotency_key": "o:alone"}).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
				if p.Field != "events" || !strings.Contains(p.Detail, "still holds") {
					t.Errorf("the event alone: %s %q", p.Field, p.Detail)
				}
				// With the rows it needs: no column of any table holds the
				// words.
				lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "events": events, "reason": "a cabinet",
					"as_of_seq": plan.AsOfSeq, "idempotency_key": "o:with"}).WantStatus(t, http.StatusCreated)
				if held := tablesHolding(t, w, engine, otter); len(held) > 0 {
					t.Errorf("after the redaction the words are still in %v", held)
				}
				w.Check(t)
			})
		}
	})
}

// counting is a store.Queryer that counts the queries that search event
// payloads and those that search a registered column.
type counting struct {
	q              store.Queryer
	events, column atomic.Int64
}

func (c *counting) count(query string) {
	if strings.Contains(query, "FROM event") && strings.Contains(query, redact.Holding("payload")) {
		c.events.Add(1)
	} else if strings.Contains(query, "replace(") {
		c.column.Add(1)
	}
}

func (c *counting) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	c.count(query)
	return c.q.ExecContext(ctx, query, args...)
}

func (c *counting) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.count(query)
	return c.q.QueryContext(ctx, query, args...)
}

func (c *counting) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.count(query)
	return c.q.QueryRowContext(ctx, query, args...)
}

// TestPlanSearchesOncePerPlan: redaction.plan reads the event payloads
// once for all its targets, not once for each, and each registered column
// once (R162's FC-G2). Forty targets, each a ticket's title, each also in
// another ticket's title, on a workspace of 2,000 more events: one query
// over the events, and one per column, find each target's other row and
// its event. Then the plan of all forty, and an apply of ten with the
// rows and events their plan lists, which reads them once under the lock.
func TestPlanSearchesOncePerPlan(t *testing.T) {
	const n, filler = 40, 2000
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ctx := context.Background()
		var targets []redact.Target
		var apiTargets []any
		for i := 0; i < n; i++ {
			words := fmt.Sprintf("%s-%02d", otter, i)
			var tk api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("n:%d", i), "title": words}).
				WantStatus(t, http.StatusCreated).JSON(t, &tk)
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("m:%d", i), "title": "Retire " + words}).
				WantStatus(t, http.StatusCreated)
			targets = append(targets, redact.Target{Object: "ticket", ID: tk.Ticket.Key, Field: "title"})
			apiTargets = append(apiTargets, body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"})
		}
		// The workspace's other events: notes of none of the words.
		tk := apiTargets[0].(body)["id"].(string)
		for j := 0; j < filler; j++ {
			lead.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": fmt.Sprintf("f:%d", j), "type": "note",
				"body": fmt.Sprintf("Filler note %d, about nothing in particular.", j)}).WantStatus(t, http.StatusCreated)
		}
		var ws int64
		if err := w.Store().R.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = 'PA'").Scan(&ws); err != nil {
			t.Fatal(err)
		}
		q := &counting{q: w.Store().R}
		start := time.Now()
		rows, events, err := redact.PlanSearches(ctx, q, ws, "PA", targets)
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		if rows != n || events != n {
			t.Errorf("the searches found %d rows and %d events; want %d each", rows, events, n)
		}
		if got := q.events.Load(); got != 1 {
			t.Errorf("%d queries searched the event payloads for %d targets; want 1", got, n)
		}
		cols := map[string]bool{}
		for _, c := range textstore.Columns() {
			cols[c.Table+"."+c.Column] = true
		}
		if got := q.column.Load(); got != int64(len(cols)) {
			t.Errorf("%d queries searched the registered columns for %d targets; want one a column, %d", got, n, len(cols))
		}
		t.Logf("%s: %d targets over %d events: %d event queries, %d column queries, %s", engine, n, filler+2*n, q.events.Load(), q.column.Load(), took)

		// The plan and the apply, through the API, with every event and
		// row the plan offers.
		var plan api.RedactionPlanOut
		start = time.Now()
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": apiTargets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		planned := time.Since(start)
		if plan.OccurrencesCount != 2*n {
			t.Errorf("the plan counts %d occurrences; want %d, a row and an event for each target", plan.OccurrencesCount, 2*n)
		}
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": apiTargets[:10]}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		all := append([]any(nil), apiTargets[:10]...)
		var evs []int64
		for _, o := range plan.Occurrences {
			if o.Seq != 0 {
				evs = append(evs, o.Seq)
			} else {
				all = append(all, body{"object": o.Object, "id": o.ID, "field": o.Field})
			}
		}
		start = time.Now()
		if len(all) != 20 || len(evs) != 10 {
			t.Errorf("the plan of ten lists %d rows and %d events; want ten of each", len(all)-10, len(evs))
		}
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": all, "events": evs, "reason": "cabinets",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "n:apply"}).WantStatus(t, http.StatusCreated)
		t.Logf("%s: plan of %d %s, apply of %d targets and %d events %s", engine, n, planned, len(all), len(evs), time.Since(start))
		w.Check(t)
	})
}

// TestTemplateVersionRewrittenOnce: a redaction of every doc, item,
// heading and hint of one template version writes its row once, so its
// insert-only trigger checks it once, not once a target (R162's FC-G3). A
// trigger the test adds counts the UPDATEs.
func TestTemplateVersionRewrittenOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ctx := context.Background()
		// Two checklists of eight items and eight sections: 50 texts.
		var fields []any
		for i := 0; i < 2; i++ {
			var items []any
			for j := 0; j < 8; j++ {
				items = append(items, body{"text": fmt.Sprintf("Item %d.%d", i, j), "done_when": fmt.Sprintf("Done %d.%d", i, j)})
			}
			fields = append(fields, body{"name": fmt.Sprintf("f%d", i), "type": "checklist", "doc": fmt.Sprintf("Doc %d", i), "items": items})
		}
		var sections []any
		for i := 0; i < api.TemplateSectionsMax; i++ {
			sections = append(sections, body{"heading": fmt.Sprintf("Heading %d", i), "hint": fmt.Sprintf("Hint %d", i)})
		}
		lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "incident"}, body{"idempotency_key": "once:1", "target_kind": "ticket",
			"target": "bug", "activate": true, "fields": fields, "sections": sections}).WantStatus(t, http.StatusOK)
		var got api.TemplateGetOut
		lead.Call("template.get", apitest.P{"ws": apitest.PA, "key": "incident"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		var targets []any
		for i := range fields {
			targets = append(targets, body{"object": "template_version", "id": got.Template.ID, "field": fmt.Sprintf("fields[%d].doc", i)})
			for j := 0; j < 8; j++ {
				for _, f := range []string{"fields[%d].items[%d].text", "fields[%d].items[%d].done_when"} {
					targets = append(targets, body{"object": "template_version", "id": got.Template.ID, "field": fmt.Sprintf(f, i, j)})
				}
			}
		}
		for i := range sections {
			for _, f := range []string{"sections[%d].heading", "sections[%d].hint"} {
				targets = append(targets, body{"object": "template_version", "id": got.Template.ID, "field": fmt.Sprintf(f, i)})
			}
		}
		if len(targets) != api.RedactionTargetsMax {
			t.Fatalf("%d targets; want %d", len(targets), api.RedactionTargetsMax)
		}
		exec := func(q string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		exec("CREATE TABLE tv_updates (n BIGINT NOT NULL)")
		exec("INSERT INTO tv_updates (n) VALUES (0)")
		if engine == store.Postgres {
			exec(`CREATE FUNCTION tv_count() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE tv_updates SET n = n + 1; RETURN NEW; END $$`)
			exec("CREATE TRIGGER tv_count AFTER UPDATE ON template_version FOR EACH ROW EXECUTE FUNCTION tv_count()")
		} else {
			exec("CREATE TRIGGER tv_count AFTER UPDATE ON template_version BEGIN UPDATE tv_updates SET n = n + 1; END")
		}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		start := time.Now()
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "names", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "once:r"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		took := time.Since(start)
		var n int
		if err := w.Store().R.QueryRowContext(ctx, "SELECT n FROM tv_updates").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 || applied.Redaction.Counts.Rows != len(targets) {
			t.Errorf("the version was updated %d times for %d targets, %d rows counted; want once", n, len(targets), applied.Redaction.Counts.Rows)
		}
		t.Logf("%s: %d targets on one version: %d UPDATE, apply %s", engine, len(targets), n, took)
		lead.Call("template.get", apitest.P{"ws": apitest.PA, "key": "incident"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Template.Fields[1].Items[7].DoneWhen != applied.Redaction.Marker || got.Template.Sections[7].Hint != applied.Redaction.Marker {
			t.Errorf("the version reads %+v", got.Template)
		}
		exec("DROP TRIGGER tv_count" + map[bool]string{true: " ON template_version", false: ""}[engine == store.Postgres])
		w.Check(t)
	})
}
