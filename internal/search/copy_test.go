package search_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/search"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

type body = map[string]any

// world is an apitest world whose lead writes on project PA.
type world struct {
	*testing.T
	w    *apitest.World
	lead *apitest.Client
	ctx  context.Context
	n    int
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	w := apitest.New(t, engine, opts...)
	return &world{T: t, w: w, lead: w.Lead(), ctx: context.Background()}
}

// call sends one operation on a ticket and returns the id it made.
func (x *world) call(op, key string, b body) string {
	x.Helper()
	x.n++
	p := apitest.P{"key": key}
	switch op {
	case "ticket.create":
		p = apitest.P{"ws": apitest.PA}
	case "item.update", "entry.set_state":
		p["id"] = b["id"].(string)
		delete(b, "id")
	}
	if !strings.HasSuffix(op, ".update") {
		b["idempotency_key"] = fmt.Sprintf("search:%d", x.n)
	}
	var out struct {
		Ticket struct{ Key string }
		Entry  struct{ ID string }
		Item   struct{ ID string }
	}
	r := x.lead.Call(op, p, b)
	if r.Status != http.StatusOK && r.Status != http.StatusCreated {
		x.Fatalf("%s: %d %s", op, r.Status, r.Body)
	}
	_ = json.Unmarshal(r.Body, &out)
	return out.Ticket.Key + out.Entry.ID + out.Item.ID
}

func (x *world) version(table, key string) (v int64) {
	x.Helper()
	of := "id"
	if table == "summary" {
		of = "ticket_id"
	}
	_, n, _ := strings.Cut(key, "-")
	x.scan(&v, "SELECT v.version FROM "+table+" v JOIN ticket t ON t.id = v."+of+" WHERE t.workspace_id = ? AND t.number = ?", x.w.WS(apitest.PA), n)
	return v
}

func (x *world) scan(to any, q string, args ...any) {
	x.Helper()
	if err := x.w.Store().R.QueryRowContext(x.ctx, q, args...).Scan(to); err != nil {
		x.Fatalf("%s: %v", q, err)
	}
}

func (x *world) exec(q string, args ...any) {
	x.Helper()
	if _, err := x.w.Store().W.ExecContext(x.ctx, q, args...); err != nil {
		x.Fatalf("%s: %v", q, err)
	}
}

// finds holds the tickets that have the words typed, the one changed last
// first, to want, and the copy to the texts.
func (x *world) finds(typed string, want ...string) {
	x.Helper()
	words := search.Words(typed)
	args := []any{x.w.WS(apitest.PA)}
	for _, w := range words {
		args = append(args, search.Like(w))
	}
	got := []string{}
	rows, err := x.w.Store().R.QueryContext(x.ctx, "SELECT number FROM ticket WHERE id IN ("+search.Walk(len(words))+") ORDER BY number", append(args, 11)...)
	if err != nil {
		x.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			x.Fatal(err)
		}
		got = append(got, fmt.Sprintf("PA-%d", n))
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		x.Errorf("%q finds %v; want %v", typed, got, want)
	}
	if err := search.Consistent(x.ctx, x.w.Store().R); err != nil {
		x.Errorf("after %q: %v", typed, err)
	}
}

// TestCopy: every command that writes a text writes its folded copy, so its
// words are found at once and the words it replaced no more; a step merged
// into another ticket is found there and, unmerged, back here; and a note
// or a new status leaves the other rows as they were. Guard search_copy.
func TestCopy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Quittung für Käufer", "summary": body{"goal": "Zebrafarn grows"}})
		of := x.call("ticket.create", "", body{"type": "bug", "title": "Another failure", "summary": body{"goal": "It works"}})
		x.finds("kaufer QUITTUNG", k)
		x.finds("zebrafarn kaufer", k)
		x.call("ticket.update", k, body{"expected_version": x.version("ticket", k), "title": "Receipt for buyers"})
		x.finds("quittung")
		x.finds("receipt", k)

		// A row no write has to do with keeps what it is made to hold.
		goal := "UPDATE search_text SET folded = ? WHERE place = 'goal' AND folded LIKE ?"
		x.exec(goal, "marked", "zebra%")
		x.call("summary.update", k, body{"expected_version": x.version("summary", k), "status": "Mangowurzel seen"})
		x.call("entry.append", k, body{"type": "note", "body": "A note on Straßenbahn"})
		x.exec(goal, "zebrafarn grows", "marked")
		x.finds("mangowurzel", k)
		x.finds("strassenbahn zebrafarn", k)
		x.call("entry.append", k, body{"type": "handoff", "body": "Stopped.", "fields": body{"stopped_at": "At the Kumquat",
			"next": []string{"Peel the Rambutan"}, "work": body{"branch": "feat/durian", "paths": []string{"shop/lychee.go"}}}})
		x.finds("kumquat rambutan durian lychee", k)
		x.finds("kumquat\npeel", k) // two words, each somewhere
		x.call("review.submit", k, body{"verdict": "NOT-READY", "body": "The Feijoa is short", "findings": []any{body{"text": "No Loquat", "severity": "blocker"}}})
		x.finds("feijoa loquat", k)
		var raised api.DecisionRaiseOut
		x.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d", "question": "Which first?", "addressee": "role:owner",
			"options": []any{body{"key": "A", "label": "This"}, body{"key": "B", "label": "That"}}, "recommendation": body{"option": "A"},
			"fields": body{"blocks": []string{k}}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		x.lead.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"idempotency_key": "a", "expected_version": 1, "kind": "option",
			"option": "A", "text": "After the Jabuticaba", "comment": "With Salak"}).WantStatus(t, http.StatusCreated)
		x.finds("jabuticaba salak", k)

		step := x.call("item.add", k, body{"text": "Weigh the Pomelo", "done_when": "It is Tamarillo", "detail": "In Yuzu"})
		x.finds("pomelo tamarillo yuzu", k)
		x.call("item.update", k, body{"id": step, "expected_version": 1, "fields": body{"text": "Weigh the Satsuma"}})
		x.finds("pomelo")
		x.finds("satsuma", k)
		x.call("ticket.mark_duplicate", k, body{"expected_version": x.version("ticket", k), "of": of, "reason": "Same"})
		x.finds("satsuma", of)
		x.call("ticket.transition", k, body{"expected_version": x.version("ticket", k), "to": "ready", "reason": "Not the same after all"})
		x.finds("satsuma", k)
	})
}

// TestCopyReason: why a person or an agent declined or withdrew an entry is
// found beside the entry's own words; the state a question closed with, the
// server's word, is not.
func TestCopyReason(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Failure"})
		x.call("review.submit", k, body{"verdict": "NOT-READY", "body": "Short", "findings": []any{body{"text": "No Loquat", "severity": "minor"}}})
		var finding string
		x.scan(&finding, "SELECT id FROM entry WHERE type = 'finding'")
		x.call("entry.set_state", k, body{"id": finding, "expected_version": 1, "state": "declined", "reason": "The Cherimoya is enough"})
		x.finds("cherimoya loquat", k)
		note := x.call("entry.append", k, body{"type": "note", "body": "A Quince"})
		x.call("entry.set_state", k, body{"id": note, "expected_version": 1, "state": "withdrawn", "reason": "It was a Medlar"})
		x.finds("medlar quince", k)
		x.call("entry.append", k, body{"type": "question", "body": "Which first?", "fields": body{"addressee": "role:owner"}})
		x.call("ticket.transition", k, body{"expected_version": x.version("ticket", k), "to": "wont-fix", "fields": body{"wont_fix_reason": "Enough"}})
		x.scan(&finding, "SELECT reason FROM entry WHERE type = 'question' AND state = 'closed'")
		if finding != "wont-fix" {
			t.Fatalf("the question closed with %q; want the state", finding)
		}
		x.finds("wont-fix")
	})
}

// TestCopyDropReason: why a step was dropped is found, until the step is
// open again; that its ticket closed, the server's reason, is not.
func TestCopyDropReason(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Failure"})
		step := x.call("item.add", k, body{"text": "Weigh the Pomelo"})
		x.call("item.update", k, body{"id": step, "expected_version": 1, "state": "dropped", "reason": "The Tamarillo does it"})
		x.finds("tamarillo pomelo", k)
		x.call("item.update", k, body{"id": step, "expected_version": 2, "state": "open"})
		x.finds("tamarillo")
		x.call("ticket.transition", k, body{"expected_version": x.version("ticket", k), "to": "wont-fix", "fields": body{"wont_fix_reason": "Enough"}})
		var why string
		if x.scan(&why, "SELECT drop_reason FROM item"); why != "ticket closed" {
			t.Fatalf("the step was dropped for %q; want the ticket's close", why)
		}
		x.finds("closed")
		x.finds("pomelo", k)
	})
}

// TestCopyFields: the texts in a ticket's own fields are found, whichever
// command wrote them: its create, an edit or a move. The step it was made
// from and a picture's image are ids, and are not.
func TestCopyFields(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Failure",
			"fields": body{"verification": []any{body{"check": "Weigh the Kumquat", "result": "It is ripe"}, body{"evidence": "Run Durian"}}}})
		x.finds("kumquat ripe durian", k)
		x.finds("evidence")
		x.call("ticket.update", k, body{"expected_version": x.version("ticket", k), "fields": body{"approval_comment": "After the Jabuticaba", "verification": nil}})
		x.finds("jabuticaba", k)
		x.finds("kumquat")
		x.call("ticket.transition", k, body{"expected_version": x.version("ticket", k), "to": "wont-fix", "fields": body{"wont_fix_reason": "A Salak instead"}})
		x.finds("salak jabuticaba", k)
	})
	got, err := search.TicketTexts(`{"from_item":"i_1","no_gos":["No Lychee"],"pictures":[{"image":"attachment:at_1","caption":"The Yuzu","callouts":[{"x":1,"y":2,"label":"Its Peel"}]}]}`)
	if want := []string{"No Lychee", "Its Peel", "The Yuzu"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("a project's fields: %q, %v; want %q", got, err, want)
	}
}

// TestRedacted: a redaction takes the text it redacts out of the folded
// copy in its command, wherever the text was, and leaves what it did not
// redact; the marker's own words are not found. Guard search_redact.
func TestRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Título Señora Núñez", "summary": body{"goal": "Goal Núñez",
			"status": "Status Núñez", "next_step": "Next Núñez", "notes": "Notes Núñez"}, "fields": body{"approval_comment": "Comment Núñez"}})
		note := x.call("entry.append", k, body{"type": "note", "body": "Body Núñez"})
		hand := x.call("entry.append", k, body{"type": "handoff", "body": "Kept words.", "fields": body{"stopped_at": "At Núñez",
			"next": []string{"Ask Núñez", "Rambutan stays"}}})
		step := x.call("item.add", k, body{"text": "Step Núñez", "done_when": "Done Núñez", "detail": "Detail Núñez"})
		x.call("entry.set_state", k, body{"id": note, "expected_version": 1, "state": "withdrawn", "reason": "Reason Núñez"})
		x.call("item.update", k, body{"id": step, "expected_version": 1, "state": "dropped", "reason": "Dropped Núñez"})
		x.finds("nunez", k)
		holds := func() (n int64) {
			x.scan(&n, "SELECT COUNT(*) FROM search_text WHERE folded LIKE '%nunez%'")
			return n
		}
		if n := holds(); n != 10 {
			t.Fatalf("%d rows hold the name; want 10", n)
		}
		var targets []any
		for _, f := range [][3]string{{"ticket", k, "title"}, {"summary", k, "goal"}, {"summary", k, "status"}, {"summary", k, "next_step"},
			{"summary", k, "notes"}, {"entry", note, "body"}, {"entry", hand, "fields.stopped_at"}, {"entry", hand, "fields.next[0]"},
			{"item", step, "text"}, {"item", step, "done_when"}, {"item", step, "detail"}, {"item", step, "drop_reason"},
			{"entry", note, "reason"}, {"ticket", k, "fields.approval_comment"}} {
			targets = append(targets, body{"object": f[0], "id": f[1], "field": f[2]})
			// Each alone, so no other target brings the ticket.
			var plan api.RedactionPlanOut
			one := targets[len(targets)-1:]
			x.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": one}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			x.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": one, "reason": "a Loganberry",
				"as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)
			if err := search.Consistent(x.ctx, x.w.Store().R); err != nil {
				t.Errorf("after %v: %v", f, err)
			}
		}
		if n := holds(); n != 0 {
			t.Errorf("%d rows hold the name after its redaction", n)
		}
		if r := x.search(x.lead, body{"words": k}).Rows; len(r) != 1 || r[0].Goal != "" {
			t.Errorf("found by its key, its goal redacted: %+v", r)
		}
		x.finds("nunez")
		x.finds("loganberry")
		x.finds("kept rambutan", k)
	})
}

// TestFill: tickets with no copy, as after the upgrade, are filled in
// slices that a stop does not begin again, Filled says when a workspace is
// done, a text written meanwhile is right, a row that differs, is missing
// or is too many is reported, and Anew has it mended. Guard search_check.
func TestFill(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		st, ws := x.w.Store(), x.w.WS(apitest.PA)
		var keys []string
		for i := range 5 {
			keys = append(keys, x.call("ticket.create", "", body{"type": "bug", "title": fmt.Sprintf("Failure %d", i), "summary": body{"goal": "Persimmon"}}))
			x.call("entry.append", keys[i], body{"type": "note", "body": "Quince"})
		}
		x.exec("DELETE FROM search_text")
		x.exec("INSERT INTO search_fill (workspace_id, ticket_id) SELECT workspace_id, id FROM ticket")
		x.call("entry.append", keys[4], body{"type": "note", "body": "Medlar"})
		if done, err := search.Filled(x.ctx, st.R, ws); err != nil || done {
			t.Fatalf("Filled = %v, %v before the fill", done, err)
		}
		stopped, stop := context.WithCancel(x.ctx)
		stop()
		if _, err := search.Fill(stopped, st, true); err == nil {
			t.Error("a stopped fill reports no error")
		}
		var tickets int64
		x.scan(&tickets, "SELECT COUNT(*) FROM ticket")
		// One ticket is done already, and a slice before a stop does one more:
		// the fill goes over the others, a slice after a slice.
		defer search.SetSlice(1)()
		x.exec("DELETE FROM search_fill WHERE ticket_id = (SELECT id FROM ticket WHERE workspace_id = ? AND number = ?)", ws, keys[0][3:])
		if n, _, err := search.FillSlice(x.ctx, st); err != nil || n != 1 {
			t.Fatalf("a slice went over %d tickets, %v; want 1", n, err)
		}
		if n, err := search.Fill(x.ctx, st, true); err != nil || int64(n) != tickets-2 {
			t.Fatalf("the fill went over %d tickets, %v; want %d", n, err, tickets-2)
		}
		if done, err := search.Filled(x.ctx, st.R, ws); err != nil || !done {
			t.Fatalf("Filled = %v, %v after the fill", done, err)
		}
		reported := func(what, want string) {
			t.Helper()
			if err := search.Consistent(x.ctx, st.R); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the check says %v; want %q", what, err, want)
			}
		}
		reported("a ticket never filled", "title  has no copy")
		anew := func() {
			t.Helper()
			x.exec("INSERT INTO search_fill (workspace_id, ticket_id) SELECT workspace_id, id FROM ticket WHERE number = 1") // one named before
			tx, err := st.W.BeginTx(x.ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err := errors.Join(search.Anew(x.ctx, tx), tx.Commit()); err != nil {
				t.Fatal(err)
			}
			if n, err := search.Fill(x.ctx, st, true); err != nil || int64(n) != tickets {
				t.Fatalf("made anew, the fill went over %d tickets, %v; want %d", n, err, tickets)
			}
		}
		anew()
		x.finds("persimmon quince", keys...)
		x.finds("medlar", keys[4])
		x.exec("UPDATE search_text SET folded = 'other' WHERE folded = 'medlar'")
		reported("a changed row", "is not as its copy")
		x.exec("INSERT INTO search_text (workspace_id, ticket_id, place, source_id, folded) SELECT workspace_id, id, 'step', 'i_0', 'x' FROM ticket")
		reported("a row too many", "has a copy and no text")
		x.exec("INSERT INTO search_text (workspace_id, ticket_id, place, source_id, folded) VALUES (?, 't_0', 'title', '', 'x')", ws)
		reported("a row of no ticket", "1 rows are of no ticket")
		x.exec("DELETE FROM search_text WHERE ticket_id = 't_0'") // no operation takes a ticket away
		anew()
		x.finds("medlar", keys[4])
	})
}

// TestFillWaits: the fill reads a ticket's texts only once a write of the
// workspace that began before it has ended, so the copy it makes is of the
// text that write left, not of the one it replaced, as a redaction does.
func TestFillWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		st, ws := x.w.Store(), x.w.WS(apitest.PA)
		k := x.call("ticket.create", "", body{"type": "bug", "title": "Failure", "summary": body{"goal": "Persimmon"}})
		var id string
		x.scan(&id, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", ws, k[3:])
		x.exec("INSERT INTO search_fill (workspace_id, ticket_id) VALUES (?, ?)", ws, id)
		tx, err := st.W.BeginTx(x.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		// The lock a command takes, its write and its copy.
		for _, q := range []string{"UPDATE workspace SET lock_count = lock_count + 1 WHERE id = ?", "UPDATE summary SET goal = 'Medlar' WHERE workspace_id = ?"} {
			if _, err := tx.ExecContext(x.ctx, q, ws); err != nil {
				t.Fatal(err)
			}
		}
		if err := search.Copy(&core.Cmd{Ctx: x.ctx, Q: tx, WS: ws}, ticket.TextTicket, id, ""); err != nil {
			t.Fatal(err)
		}
		filled := make(chan error, 1)
		go func() {
			_, err := search.Fill(x.ctx, st, false)
			filled <- err
		}()
		select {
		case err := <-filled:
			t.Fatalf("the fill ended (%v) before the write did", err)
		case <-time.After(200 * time.Millisecond):
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if err := <-filled; err != nil {
			t.Fatal(err)
		}
		x.finds("persimmon")
		x.finds("medlar", k)
	})
}

// TestWalkPlan: the walk goes down the tickets by their last change and
// asks each for its words by the ticket-first key, on SQLite with no
// statistics, and on PostgreSQL where it may not read whole tables.
func TestWalkPlan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		tx, err := x.w.Store().R.BeginTx(x.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		explain, want := "EXPLAIN QUERY PLAN ", []string{"ticket_updated (workspace_id=?)", "s USING PRIMARY KEY (workspace_id=? AND ticket_id=?)"}
		if engine == store.Postgres {
			explain, want = "EXPLAIN ", []string{"ticket_updated", "search_text_pkey", "(ticket_id = t.id)"}
			for _, off := range []string{"seqscan", "bitmapscan", "hashjoin", "mergejoin", "sort"} {
				if _, err := tx.ExecContext(x.ctx, "SET LOCAL enable_"+off+" = off"); err != nil {
					t.Fatal(err)
				}
			}
		}
		rows, err := tx.QueryContext(x.ctx, explain+search.Walk(2), x.w.WS(apitest.PA), "%a%", "%b%", 11)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		cols, _ := rows.Columns()
		var plan strings.Builder
		for rows.Next() {
			v, to := make([]any, len(cols)), make([]any, len(cols))
			for i := range v {
				to[i] = &v[i]
			}
			if err := rows.Scan(to...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(&plan, v[len(v)-1])
		}
		for _, w := range want {
			if !strings.Contains(plan.String(), w) {
				t.Errorf("the plan lacks %q:\n%s", w, plan.String())
			}
		}
		if s := plan.String(); strings.Contains(s, "TEMP B-TREE") || strings.Contains(s, "Sort") {
			t.Errorf("the plan sorts:\n%s", s)
		}
	})
}

// TestFieldTexts holds the texts taken from an entry's fields to the fields
// there are: a new one is taken, or named here as an id or a code.
func TestFieldTexts(t *testing.T) {
	left := " evidence_key work.head target as_read addressee assign assign_reason severity decision answer kind answer_kind option supersedes images.image "
	for typ, v := range map[string]any{api.EntryHandoff: &api.EntryFields{}, api.EntryDecision: &api.DecisionEntryFields{}} {
		names := map[string]string{}
		var set func(v reflect.Value, at string)
		set = func(v reflect.Value, at string) {
			switch v.Kind() {
			case reflect.Pointer:
				v.Set(reflect.New(v.Type().Elem()))
				set(v.Elem(), at)
			case reflect.Slice:
				v.Set(reflect.MakeSlice(v.Type(), 1, 1))
				set(v.Index(0), at)
			case reflect.Struct:
				for i := range v.NumField() {
					name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
					if name != "-" {
						set(v.Field(i), strings.Trim(at+"."+name, "."))
					}
				}
			case reflect.String:
				word := fmt.Sprintf("word%d.", len(names))
				v.SetString(word)
				names[word] = at
			}
		}
		set(reflect.ValueOf(v).Elem(), "")
		raw, _ := json.Marshal(v)
		got, err := search.FieldTexts(typ, string(raw), "")
		if err != nil {
			t.Fatal(err)
		}
		for word, name := range names {
			taken := strings.Contains(strings.Join(got, " "), word)
			if taken == strings.Contains(left, " "+name+" ") {
				t.Errorf("%s's field %s: taken is %v", typ, name, taken)
			}
		}
	}
}
