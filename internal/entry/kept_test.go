package entry_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/entry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// long gives a ticket so many notes that its entries are kept, by SQL.
func (w *world) long(key string) {
	w.t.Helper()
	ctx := context.Background()
	tx, err := w.Store().W.BeginTx(ctx, nil)
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback()
	wsKey, _ := split(key)
	ws, id, now, lead := w.WS(wsKey), w.ticketID(key), w.Clock.NowMs(), w.ActorID(apitest.LeadHandle)
	var head int64
	if err := tx.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", ws).Scan(&head); err != nil {
		w.t.Fatal(err)
	}
	for range entry.KeepFrom {
		head++
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, state, created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, 'note', 'The total is the receipt''s.', 'current', ?, ?, 'human', ?, ?, ?, ?)`, clock.NewID("e"), ws, id, head, lead, now, lead, now, lead); err != nil {
			w.t.Fatal(err)
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE workspace SET event_seq = ? WHERE id = ?", head, ws); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		w.t.Fatal(err)
	}
}

// keptAt is the event a ticket's entries are kept as of.
func (w *world) keptAt(key string) int64 {
	w.t.Helper()
	ws, _ := split(key)
	return entry.KeptAt(w.WS(ws), w.ticketID(key))
}

// page reads entry.list's first page through q: kept entries are read only
// through a reader's transaction.
func (w *world) page(q store.Queryer, in api.EntryListIn, limit int) *api.EntryListOut {
	w.t.Helper()
	ws, _ := split(in.Key)
	out, err := entry.Page(context.Background(), q, w.WS(ws), &in, limit, w.Clock.NowMs())
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

// same checks that a page read from what is kept is the one read from the
// database, for lists of each shape, and that it is kept as of now.
func (w *world) same(when, key string) {
	w.t.Helper()
	for _, in := range []api.EntryListIn{{}, {State: "all", Replies: true}, {State: "collapsed"}, {Type: []string{"question", "finding"}, State: "all"}} {
		in.Key = key
		fresh := w.page(w.Store().R, in, 40)
		for range 2 {
			tx := w.readTx()
			got := w.page(tx, in, 40)
			tx.Rollback()
			if a, b := jsonOf(w.t, got), jsonOf(w.t, fresh); a != b {
				w.t.Errorf("%s: a list of state %q differs from the database's:\n%s\nwant\n%s", when, in.State, a, b)
			}
			if at := w.keptAt(key); at != fresh.AsOfSeq {
				w.t.Errorf("%s: the entries are kept as of %d, want %d", when, at, fresh.AsOfSeq)
			}
		}
	}
}

// readTx begins a transaction as a read's.
func (w *world) readTx() *store.Tx {
	w.t.Helper()
	var opts *sql.TxOptions
	if w.Store().Engine == store.Postgres {
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	tx, err := w.Store().R.BeginTx(context.Background(), opts)
	if err != nil {
		w.t.Fatal(err)
	}
	return tx
}

// TestKeptEntriesFresh (BAT-332): a long ticket's entries are kept in memory
// between reads, and after each command that writes one or moves one, on
// this ticket or another, a list is the one the database gives; so is one
// after many events of other tickets.
func TestKeptEntriesFresh(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key, other := w.ticket(w.lead, apitest.PA), w.ticket(w.lead, apitest.PA)
		w.long(key)
		w.same("first", key)
		var q, f, f2, a api.EntryRef
		redact := func(id, field string) {
			target := []any{map[string]any{"object": "entry", "id": id, "field": field}}
			var plan api.RedactionPlanOut
			ws := apitest.P{"ws": apitest.PA}
			w.lead.Call("redaction.plan", ws, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			w.lead.Call("redaction.apply", ws, body{"targets": target, "reason": "names a client", "as_of_seq": plan.AsOfSeq,
				"idempotency_key": w.key("redact")}).WantSuccess(t)
		}
		for _, x := range []struct {
			when string
			do   func()
		}{
			{"a note", func() { w.note(impl, key, "Order 1048 is two cents off.") }},
			{"another ticket's note", func() { w.note(impl, other, "Not about it.") }},
			{"a question", func() { q = w.question(impl, key, "lead", "Before the tax, or after it?") }},
			{"a correction of it", func() {
				w.add(impl, key, body{"type": "correction", "body": "Before the tax, or after the discount?", "fields": body{"target": q.ID}})
			}},
			{"its answer", func() { a = w.answer(w.lead, key, q.ID, "Before it.") }},
			{"the question taken back", func() { w.set(impl, key, q.ID, body{"state": "open"}).WantStatus(t, http.StatusOK) }},
			{"the question marked answered", func() {
				w.set(impl, key, q.ID, body{"state": "answered", "answer": a.ID}).WantStatus(t, http.StatusOK)
			}},
			{"two findings", func() {
				f, f2 = w.finding(w.lead, key, "major", "The refund is missing."), w.finding(w.lead, key, "minor", "A typo.")
			}},
			{"one resolved", func() {
				w.set(impl, key, f.ID, body{"state": "resolved", "resolution": body{"entry": w.note(impl, key, "Fixed.").ID}}).WantStatus(t, http.StatusOK)
			}},
			{"one declined", func() {
				w.set(w.lead, key, f2.ID, body{"state": "declined", "reason": "It is a name."}).WantStatus(t, http.StatusOK)
			}},
			{"a status", func() { w.add(impl, key, body{"type": "status", "body": "Testing."}) }},
			{"a newer status", func() { w.add(impl, key, body{"type": "status", "body": "Done."}) }},
			{"a hand-off", func() {
				w.add(impl, key, body{"type": "handoff", "body": "Over to you.", "fields": body{"stopped_at": "The totals agree.", "next": []string{"Merge"}}})
			}},
			{"a redaction", func() { redact(f2.ID, "reason") }},
			{"an open question", func() { w.question(impl, key, "lead", "Which month?") }},
			{"the ticket closed", func() { w.move(w.lead, key, "wont-fix") }},
			{"the ticket open again", func() { w.move(w.lead, key, "ready") }},
		} {
			x.do()
			w.same(x.when, key)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE workspace SET event_seq = event_seq + 5000 WHERE id = ?", w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		w.same("5,000 events later", key)
	})
}

// TestKeptEntriesNextPage (BAT-332): entries go on coming while a long
// ticket is read page by page; the next page carries on from the first, as
// of the same event and with the same total, the entry of that event counted.
func TestKeptEntriesNextPage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		w.long(key)
		w.note(w.lead, key, "Two cents off.")
		want := ids(w.list(w.lead, key, query("limit", "4")).Entries)
		first := w.list(w.lead, key, query("limit", "2"))
		w.note(w.lead, key, "Three cents off.")
		rest := w.list(w.lead, key, query("limit", "2", "cursor", first.NextCursor))
		if got := append(ids(first.Entries), ids(rest.Entries)...); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("two pages: %v, want %v", got, want)
		}
		if rest.Total != first.Total || rest.AsOfSeq != first.AsOfSeq {
			t.Errorf("the next page: %d as of %d, want %d as of %d", rest.Total, rest.AsOfSeq, first.Total, first.AsOfSeq)
		}
	})
}

// TestKeptEntriesOlderRead (BAT-332): a read that began before a note was
// withdrawn sees it current, though a later read kept the ticket's entries
// with it withdrawn, and does not put its own, older ones in their place.
func TestKeptEntriesOlderRead(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		w.long(key)
		n := w.note(w.lead, key, "Two cents off.")
		in := api.EntryListIn{Key: key, State: "all"}
		tx := w.readTx()
		defer tx.Rollback()
		before := jsonOf(t, w.page(tx, in, 5))
		w.set(w.lead, key, n.ID, body{"state": "withdrawn"}).WantStatus(t, http.StatusOK)
		w.same("the note withdrawn", key)
		at := w.keptAt(key)
		if got := jsonOf(t, w.page(tx, in, 5)); got != before {
			t.Errorf("a read that began before the note was withdrawn gives\n%s\nwant what it gave before:\n%s", got, before)
		}
		if got := w.keptAt(key); got != at {
			t.Errorf("after the older read the entries are kept as of %d, want %d", got, at)
		}
		w.same("after it", key)
	})
}

// TestKeptEntriesOfAnotherHistory (BAT-332): while events of other tickets
// come, what is kept of a ticket's entries is what a read uses; and once the
// database is put back to before its last entry, a read neither sees that
// entry nor keeps it, whether the events since reach its number or pass it.
func TestKeptEntriesOfAnotherHistory(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key, other := w.ticket(w.lead, apitest.PA), w.ticket(w.lead, apitest.PA)
		w.long(key)
		ctx, ws, db := context.Background(), w.WS(apitest.PA), w.Store().W
		w.same("first", key)
		first := entry.KeptFirst(ws, w.ticketID(key))
		w.note(w.lead, other, "Not about it.")
		w.same("another ticket's note", key)
		if got := entry.KeptFirst(ws, w.ticketID(key)); got != first {
			t.Error("after another ticket's note the entries were read again")
		}
		exec := func(s string, args ...any) {
			t.Helper()
			if _, err := db.ExecContext(ctx, s, args...); err != nil {
				t.Fatal(err)
			}
		}
		exec("DROP TRIGGER event_no_delete" + map[bool]string{true: " ON event"}[engine == store.Postgres])
		for _, since := range []int{1, 2} {
			var head int64
			var hash string
			if err := db.QueryRowContext(ctx, "SELECT event_seq, head_hash FROM workspace WHERE id = ?", ws).Scan(&head, &hash); err != nil {
				t.Fatal(err)
			}
			lost := w.note(w.lead, key, "Lost with the commit.")
			w.same("the note that is lost", key)
			exec("DELETE FROM entry WHERE id = ?", lost.ID)
			exec("DELETE FROM event WHERE workspace_id = ? AND seq > ?", ws, head)
			exec("UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = ?", head, hash, ws)
			for range since {
				w.note(w.lead, other, "Not about it.")
			}
			w.same(fmt.Sprintf("the note lost, %d events later", since), key)
		}
	})
}

// TestKeptEntriesOfAWrite (BAT-332): what a write's transaction reads is
// what it wrote, and none of it is kept: it may be rolled back.
func TestKeptEntriesOfAWrite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		n := w.note(w.lead, key, "It stays.")
		w.long(key)
		for _, kept := range []bool{false, true} {
			tx, err := w.Store().W.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.ExecContext(context.Background(), "UPDATE entry SET state = 'withdrawn' WHERE id = ?", n.ID); err != nil {
				t.Fatal(err)
			}
			if out := w.page(tx, api.EntryListIn{Key: key, State: "withdrawn"}, 5); out.Total != 1 {
				t.Errorf("kept %v: the write that withdrew the note lists %d withdrawn, want 1", kept, out.Total)
			}
			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
			r := w.readTx()
			if out := w.page(r, api.EntryListIn{Key: key, State: "withdrawn"}, 5); out.Total != 0 {
				t.Errorf("kept %v: after the write was rolled back a read lists %d withdrawn, want 0", kept, out.Total)
			}
			r.Rollback()
		}
	})
}

// TestKeptEntriesHoldNoWords (BAT-332, I17): what is kept of a ticket's
// entries has none of their words, before a redaction and after it: not
// their bodies, fields, evidence or reasons, nor what resolved them.
func TestKeptEntriesHoldNoWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		w.long(key)
		const word = "Northwind"
		declined, resolved := w.finding(w.lead, key, "major", word+" has no refund."), w.finding(w.lead, key, "major", "The total.")
		w.set(w.lead, key, declined.ID, body{"state": "declined", "reason": word + " asked for it."}).WantStatus(t, http.StatusOK)
		w.set(w.lead, key, resolved.ID, body{"state": "resolved", "resolution": body{"url": "https://code.example.org/" + word + "/88"}}).WantStatus(t, http.StatusOK)
		w.add(w.lead, key, body{"type": "handoff", "body": word, "fields": body{"stopped_at": word + "'s file.", "next": []string{"Ask " + word}}})
		w.add(w.lead, key, body{"type": "evidence", "body": word, "confidence": "verified", "fields": body{"evidence_key": word},
			"evidence": []any{body{"url": "https://ci.example.org/" + word + "/1"}}})
		none := func(when string) {
			t.Helper()
			w.same(when, key)
			text := entry.KeptText(w.WS(apitest.PA), w.ticketID(key))
			if !strings.Contains(text, declined.ID) {
				t.Fatalf("%s: the entries are not kept", when)
			}
			for _, l := range strings.Split(text, "\n") {
				if strings.Contains(l, word) {
					t.Errorf("%s: kept with its words: %s", when, l)
				}
			}
		}
		none("as written")
		target := []any{map[string]any{"object": "entry", "id": declined.ID, "field": "reason"}}
		var plan api.RedactionPlanOut
		ws := apitest.P{"ws": apitest.PA}
		w.lead.Call("redaction.plan", ws, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", ws, body{"targets": target, "reason": "names a client", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": w.key("redact")}).WantSuccess(t)
		none("after the redaction")
	})
}

// TestKeptEntriesTogether (BAT-332): while notes are written, four readers
// of a long ticket each see every note up to the event their list is as of,
// and no other.
func TestKeptEntriesTogether(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		w.long(key)
		type seen struct {
			asOf  int64
			total int
		}
		var all [4][]seen
		stop := make(chan struct{})
		var wg sync.WaitGroup
		for i := range all {
			wg.Go(func() {
				for {
					tx := w.readTx()
					out := w.page(tx, api.EntryListIn{Key: key, State: "all", Replies: true}, 3)
					tx.Rollback()
					all[i] = append(all[i], seen{out.AsOfSeq, out.Total})
					select {
					case <-stop:
						return
					default:
					}
				}
			})
		}
		var notes []int64
		for i := range 30 {
			n := w.note(w.lead, key, fmt.Sprintf("Order %d agrees.", 1048+i))
			var seq int64
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT created_seq FROM entry WHERE id = ?", n.ID).Scan(&seq); err != nil {
				t.Fatal(err)
			}
			notes = append(notes, seq)
		}
		close(stop)
		wg.Wait()
		for i, reads := range all {
			for _, s := range reads {
				want := entry.KeepFrom
				for _, seq := range notes {
					if seq <= s.asOf {
						want++
					}
				}
				if s.total != want {
					t.Errorf("reader %d: as of %d it counts %d entries, want %d", i, s.asOf, s.total, want)
				}
			}
		}
	})
}

// TestEntryWriteNamesTicket (BAT-337): under test, a read of a ticket of any
// length fails where an entry was moved with no event that names its ticket,
// as a long ticket's readers would be told of the old one; with one it reads.
func TestEntryWriteNamesTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		said := w.note(w.lead, key, "The total is the receipt's.")
		read := func() error {
			tx := w.readTx()
			defer tx.Rollback()
			_, err := entry.Page(context.Background(), tx, w.WS(apitest.PA), &api.EntryListIn{Key: key}, 40, w.Clock.NowMs())
			return err
		}
		if err := read(); err != nil {
			t.Fatal(err)
		}
		w.sql("UPDATE entry SET state = 'superseded' WHERE id = ?", said.ID)
		if err := read(); err == nil || !strings.Contains(err.Error(), "no event since names it") {
			t.Errorf("after a move without an event: %v", err)
		}
		w.note(w.lead, key, "It adds up.")
		if err := read(); err != nil {
			t.Errorf("after an event that names the ticket: %v", err)
		}
	})
}
