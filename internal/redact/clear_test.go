package redact_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// secret is a text that is written otherwise in JSON, and otherwise again in
// what the search reads; formsOf it are the forms, in lower case.
const secret = `Quill"Fjörd`

var formsOf = []string{`quill"fjörd`, `quill\"fjörd`, "fjörd", "fjord"}

// onDisk are the files, of the database and its log, that hold a form of
// secret, with the form.
func onDisk(t testing.TB, dsn string) (in []string) {
	t.Helper()
	for _, p := range []string{dsn, dsn + "-wal"} {
		b, err := os.ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		for i, c := range b {
			if c >= 'A' && c <= 'Z' {
				b[i] = c + 'a' - 'A'
			}
		}
		for _, f := range formsOf {
			if bytes.Contains(b, []byte(f)) {
				in = append(in, filepath.Base(p)+" holds "+f)
			}
		}
	}
	return in
}

// one reads one value.
func one[T any](t testing.TB, q store.Queryer, query string) (v T) {
	t.Helper()
	if err := q.QueryRowContext(context.Background(), query).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

const stillOwed = "SELECT COUNT(*) FROM redaction WHERE cleared_at IS NULL"

// clears counts the database's VACUUMs: each raises schema_version by one.
func clears(t testing.TB, w *apitest.World) int {
	t.Helper()
	return one[int](t, w.Store().R, "PRAGMA schema_version")
}

// busyTicket is a ticket whose goal, notes and events hold secret, its rows
// written over and grown among those of twenty others, so that SQLite moved
// them between pages. It answers what redacts it.
func busyTicket(t testing.TB, w *apitest.World, name string) []any {
	t.Helper()
	lead := w.Lead()
	var tk api.TicketCreateOut
	lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": name, "title": name,
		"summary": body{"goal": "Pay " + secret + " once."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
	at := apitest.P{"key": tk.Ticket.Key}
	targets := []any{body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}}
	for i := range 3 {
		var e api.EntryAppendOut
		lead.Call("entry.append", at, body{"idempotency_key": fmt.Sprint(name, i), "type": "note",
			"body": secret + strings.Repeat(" waits for the ledger.", 40*i+1)}).WantStatus(t, http.StatusCreated).JSON(t, &e)
		targets = append(targets, body{"object": "entry", "id": e.Entry.ID, "field": "body"})
	}
	for i := range 20 {
		var other api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": fmt.Sprint(name, " other ", i),
			"summary": body{"goal": strings.Repeat("The ledger closes. ", i%15+1)}}).WantStatus(t, http.StatusCreated).JSON(t, &other)
		lead.Call("summary.update", at, body{"expected_version": i + 1, "next_step": strings.Repeat("Ask the desk. ", i+1)}).WantSuccess(t)
	}
	return targets
}

// After a redaction through the API the old text is, soon after, in no byte
// of the database's file or its log: not as it was written, not as JSON
// writes it, not as the search folds it. The redaction counts as not cleared
// until then, and for as long as a reader of an earlier state keeps the text
// in the log. The database is whole, and the audit finds nothing (BAT-32).
// Guards clear_file, clear_log and clear_owed.
func TestRedactedTextLeavesTheFiles(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		dsn := w.Store().DSN()
		first, second := busyTicket(t, w, "Receipts"), busyTicket(t, w, "Refunds")
		redacts(t, w, "x1", first...)
		reader, err := w.OpenReadOnly(t).R.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Rollback()
		if n := one[int](t, reader, "SELECT COUNT(*) FROM entry WHERE body LIKE 'Quill%'"); n != 3 {
			t.Fatalf("%d entries hold the text for the reader, want 3", n)
		}
		redacts(t, w, "x2", second...)
		for _, f := range []string{"fjörd", "fjord"} {
			if in := tablesHolding(t, w, store.SQLite, f); len(in) > 0 {
				t.Fatalf("the redactions left %s in %v", f, in)
			}
		}
		if in := onDisk(t, dsn); len(in) < len(formsOf) {
			t.Fatalf("before the clear, the files hold only %v: this shows nothing", in)
		}
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 2 {
			t.Fatalf("%d redactions are not cleared at once after them, want 2", n)
		}
		w.Clock.Advance(3 * time.Second)
		w.RunJob(t, redact.JobClear)
		w.RunJob(t, redact.JobClear)
		if in := onDisk(t, dsn); len(in) == 0 {
			t.Fatal("the files hold the old text for no reader: this shows nothing")
		}
		if n := one[int](t, w.Store().R, stillOwed); n != 2 {
			t.Errorf("%d redactions are said to be not cleared, want 2: a reader's log holds their text", n)
		}
		reader.Rollback()
		w.RunJob(t, redact.JobClear)
		if in := onDisk(t, dsn); len(in) > 0 {
			t.Errorf("after the clear, %v", in)
		}
		if n := one[int](t, w.Store().R, stillOwed); n != 0 {
			t.Errorf("%d redactions are not cleared, want none", n)
		}
		if s := one[string](t, w.Store().R, "PRAGMA integrity_check"); s != "ok" {
			t.Errorf("integrity_check: %s", s)
		}
		w.Check(t)
		w.Audit(t)
	})
}

// Redactions that follow one another are cleared together, once nobody has
// made one for two seconds, and at most ten seconds after the first. Guard
// clear_together.
func TestRedactionsClearedTogether(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute}) // a busy computer may take longer than people should wait
		var targets []any
		for i := range 17 {
			var tk api.TicketCreateOut
			w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": fmt.Sprint("Receipts ", i),
				"summary": body{"goal": "Pay " + secret}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
			targets = append(targets, body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"})
		}
		was := clears(t, w)
		next := func(d time.Duration) {
			w.Clock.Advance(d)
			w.RunJob(t, redact.JobClear)
		}
		for i := range 3 {
			redacts(t, w, fmt.Sprint("a", i), targets[i])
			next(time.Second)
		}
		if n := clears(t, w) - was; n != 0 {
			t.Fatalf("%d clears while they were being made", n)
		}
		next(time.Second)
		if n := clears(t, w) - was; n != 1 || one[int](t, w.Store().R, stillOwed) != 0 {
			t.Fatalf("%d clears for three redactions, want 1; %d not cleared", n, one[int](t, w.Store().R, stillOwed))
		}
		w.Clock.Advance(time.Hour)
		for i := range 12 {
			redacts(t, w, fmt.Sprint("b", i), targets[3+i])
			next(time.Second)
		}
		if n := clears(t, w) - was; n != 2 {
			t.Fatalf("%d clears once redactions went on for twelve seconds, want 2", n)
		}

		// After a clear of 0.6 s or more the next waits ten times as long.
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		w.Clock.Advance(time.Hour) // if that clear was slow, the next waits after it too
		was = clears(t, w)
		w.Store().SetClearLimits(store.ClearLimits{Free: func(string) (int64, error) {
			time.Sleep(300 * time.Millisecond)
			return 1 << 50, nil
		}})
		redacts(t, w, "c0", targets[15])
		next(3 * time.Second)
		redacts(t, w, "c1", targets[16])
		next(3 * time.Second)
		if n := clears(t, w) - was; n != 1 {
			t.Errorf("%d clears within six seconds of a slow one's start, want that one", n)
		}
		next(time.Hour)
		if n := clears(t, w) - was; n != 2 || one[int](t, w.Store().R, stillOwed) != 0 {
			t.Errorf("%d clears once it has rested, want 2; %d not cleared", n, one[int](t, w.Store().R, stillOwed))
		}
	})
}

// What an earlier run of the server left owed is cleared a minute after the
// next start, not beside it; what is redacted after a start waits for no
// minute.
func TestClearAfterAStartWaits(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		targets := busyTicket(t, w, "Receipts")
		redacts(t, w, "x1", targets[0])
		w.Clock.Advance(5 * time.Second)
		again := redact.Module()
		again.Provide(&w.App.Deps)
		after := func(d time.Duration) int {
			t.Helper()
			w.Clock.Advance(d)
			if err := again.Jobs(w.App.Deps)[0].Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			return one[int](t, w.Store().R, stillOwed)
		}
		if n := after(time.Second); n != 1 {
			t.Errorf("a second after the start %d are not cleared, want 1", n)
		}
		if n := after(58 * time.Second); n != 1 {
			t.Errorf("59 seconds after the start %d are not cleared, want 1", n)
		}
		if n := after(time.Second); n != 0 {
			t.Errorf("a minute after the start %d are not cleared, want none", n)
		}
		again = redact.Module()
		again.Provide(&w.App.Deps)
		redacts(t, w, "x2", targets[1])
		if n := after(3 * time.Second); n != 0 {
			t.Errorf("three seconds after a redaction made since the start %d are not cleared, want none", n)
		}
	})
}

// A clock set back past the start does not hold up what an earlier run left,
// for as long as it was set back.
func TestClearAfterAStartWithTheClockSetBack(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		redacts(t, w, "x1", busyTicket(t, w, "Receipts")[0])
		w.Clock.Advance(5 * time.Second)
		again := redact.Module()
		again.Provide(&w.App.Deps)
		w.Clock.Advance(-time.Hour)
		if err := again.Jobs(w.App.Deps)[0].Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := one[int](t, w.Store().R, stillOwed); n != 0 {
			t.Errorf("with the clock set back an hour after the start %d are not cleared, want none", n)
		}
	})
}

// A clock set back after a clear does not hold up the next one for as long as
// it was set back: only what passes counts. Guard clear_passed.
func TestClearAfterTheClockIsSetBack(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute}) // a busy computer may take longer than people should wait
		targets := busyTicket(t, w, "Receipts")
		redacts(t, w, "x1", targets[0])
		w.Clock.Advance(3 * time.Second)
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 0 {
			t.Fatalf("%d are not cleared before the clock is set back, want none", n)
		}
		w.Clock.Advance(-10 * time.Hour)
		redacts(t, w, "x2", targets[1])
		w.RunJob(t, redact.JobClear)
		w.Clock.Advance(3 * time.Hour) // more than the longest rest, and less than it was set back
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 0 {
			t.Errorf("three hours after the clock was set back %d are not cleared, want none", n)
		}
	})
}

// A redaction made while a reader keeps the log of the clear before it is not
// among those that clear reached: it counts as not cleared, with its text in
// the files, until the next.
func TestRedactionDuringAKeptLog(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		var goals []any
		for _, title := range []string{"Receipts", "Refunds"} {
			var tk api.TicketCreateOut
			w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": title, "summary": body{"goal": "Pay " + secret}}).
				WantStatus(t, http.StatusCreated).JSON(t, &tk)
			goals = append(goals, body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"})
		}
		reader, err := w.OpenReadOnly(t).R.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Rollback()
		one[int](t, reader, "SELECT COUNT(*) FROM summary")
		redacts(t, w, "x1", goals[0])
		w.Clock.Advance(3 * time.Second)
		w.RunJob(t, redact.JobClear)
		redacts(t, w, "x2", goals[1])
		reader.Rollback()
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 1 || len(onDisk(t, w.Store().DSN())) == 0 {
			t.Errorf("%d redactions are not cleared, want the later one; the files hold %v", n, onDisk(t, w.Store().DSN()))
		}
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 0 || len(onDisk(t, w.Store().DSN())) > 0 {
			t.Errorf("after the next clear %d are not cleared; the files hold %v", n, onDisk(t, w.Store().DSN()))
		}
	})
}

// What stands in the way of a clear is told to whoever redacts and to the
// operator, with what each can do, and nothing is said to be cleared: a file
// too large to be cleared beside people, one whose clear took too long, which
// is not tried again, a full disk; and PostgreSQL, whose files Baton cannot
// clear and whose redactions it does not count. Guards clear_by_hand and
// clear_hold.
func TestOldTextStates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		t.Setenv("SQLITE_TMPDIR", t.TempDir()) // on the database's disk
		var log bytes.Buffer
		w := apitest.New(t, engine, apitest.WithLog(&log))
		st, lead := w.Store(), w.Lead()
		goalOf := func(goal string) []any {
			var tk api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Receipts", "summary": body{"goal": goal}}).
				WantStatus(t, http.StatusCreated).JSON(t, &tk)
			return []any{body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}}
		}
		// Once the first is redacted, the plan is asked about the other.
		target, other := goalOf("Pay "+secret), goalOf("Pay once")
		var seq int64
		plan := func() api.RedactionOldText {
			t.Helper()
			var out api.RedactionPlanOut
			lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": other}).WantStatus(t, http.StatusOK).JSON(t, &out)
			seq = out.AsOfSeq
			return out.OldText
		}
		figures := func() api.DatabaseFigures {
			t.Helper()
			var out api.AdminStorageOut
			lead.Call("admin.storage", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Database
		}
		said := func(o api.RedactionOldText) string {
			if o.NotCleared == nil {
				return o.State
			}
			return fmt.Sprint(o.State, " ", *o.NotCleared)
		}
		// A workspace's admin reads it of its own redactions, wherever they redact.
		workspaceSays := func(who *apitest.Client, ws string) string {
			t.Helper()
			var out api.WorkspaceStorageOut
			who.Call("workspace.storage", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return said(out.OldText)
		}
		elsewhere := w.Human("adm-b", apitest.Admin, apitest.PB)
		var ack api.RedactionApplyOut
		apply := func() {
			lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a name", "idempotency_key": "x", "as_of_seq": seq}).
				WantStatus(t, http.StatusCreated).JSON(t, &ack)
		}
		if engine != store.SQLite {
			plan()
			apply()
			if p, a := said(plan()), said(ack.Redaction.OldText); p != "server" || a != "server" {
				t.Errorf("the plan says %s and the redaction %s, want server alone", p, a)
			}
			if a := workspaceSays(lead, apitest.PA); a != "server" {
				t.Errorf("workspace.storage says %s, want server alone", a)
			}
			if f := figures(); f != (api.DatabaseFigures{OldText: "server"}) {
				t.Errorf("admin.storage: %+v", f)
			}
			for _, m := range w.App.Modules {
				if m.Name == "redact" && len(m.Jobs(w.App.Deps)) != 0 {
					t.Error("a job clears files on PostgreSQL")
				}
			}
			return
		}
		if p := said(plan()); p != "soon 0" {
			t.Errorf("before the redaction the plan says %s", p)
		}
		apply()
		if a := said(ack.Redaction.OldText); a != "soon 1" {
			t.Errorf("the redaction says %s, want soon 1", a)
		}
		if a, b := workspaceSays(lead, apitest.PA), workspaceSays(elsewhere, apitest.PB); a != "soon 1" || b != "soon 0" {
			t.Errorf("workspace.storage says %s of PA and %s of PB, want soon 1 and soon 0", a, b)
		}
		was := clears(t, w)
		// later runs the job as minutes pass: no clear is made.
		later := func(why string) {
			t.Helper()
			for range 3 {
				w.Clock.Advance(2 * time.Minute)
				w.RunJob(t, redact.JobClear)
			}
			if n := clears(t, w) - was; n != 0 || one[int](t, st.R, stillOwed) != 1 {
				t.Errorf("%s: %d clears, %d not cleared", why, n, one[int](t, st.R, stillOwed))
			}
		}
		most := func(string) (int64, error) { return 1 << 50, nil }

		st.SetClearLimits(store.ClearLimits{Free: func(string) (int64, error) { return 9, nil }})
		later("on a full disk")
		f := figures()
		if p := said(plan()); p != "no_space 1" || f.OldText != "no_space" || f.NeedBytes != 3*f.SizeBytes || f.SizeBytes == 0 || f.FreeBytes == nil ||
			*f.FreeBytes != 9 || f.Folder != filepath.Dir(st.DSN()) || f.Command != "" || f.NotCleared == nil || *f.NotCleared != 1 {
			t.Errorf("on a full disk the plan says %s, admin.storage %+v", p, f)
		}

		st.SetClearLimits(store.ClearLimits{Free: most, Live: 4096})
		later("a file over the limit")
		f = figures()
		if p := said(plan()); p != "by_hand 1" || f.OldText != "by_hand" || !strings.HasPrefix(f.Command, "baton redaction clear --data ") ||
			!strings.Contains(f.Command, filepath.Dir(st.DSN())) || f.NeedBytes != 0 || f.Folder != "" {
			t.Errorf("over the limit the plan says %s, admin.storage %+v", p, f)
		}

		st.SetClearLimits(store.ClearLimits{Live: 1 << 40, Hold: time.Nanosecond})
		if p := said(plan()); p != "soon 1" {
			t.Errorf("with room and below the limit again: %s", p)
		}
		w.Clock.Advance(2 * time.Minute)
		w.RunJob(t, redact.JobClear)
		st.SetClearLimits(store.ClearLimits{Hold: time.Hour})
		later("one clear took too long")
		if p := said(plan()); p != "by_hand 1" {
			t.Errorf("once a clear took too long: %s", p)
		}
		for what, want := range map[string]int{"until there is room": 1, "run baton redaction clear": 1} {
			if n := strings.Count(log.String(), what); n != want {
				t.Errorf("the log says %q %d times, want %d", what, n, want)
			}
		}
		if n, err := redact.ClearStopped(context.Background(), st, w.Clock.NowMs()); n != 1 || err != nil {
			t.Fatalf("the command's clear: %d, %v", n, err)
		}
		if f, p := figures(), said(plan()); p != "by_hand 0" || f.Command != "" || *f.NotCleared != 0 {
			t.Errorf("once cleared the plan says %s, admin.storage %+v", p, f)
		}
		if in := onDisk(t, st.DSN()); len(in) > 0 {
			t.Errorf("once cleared, %v", in)
		}
	})
}

// saysOldText asks what is said of the old text of PA's redactions and since
// when it fails, as redaction.plan says it to whoever redacts and
// admin.storage to the operator, who alone reads the command.
func saysOldText(t *testing.T, w *apitest.World) func() string {
	t.Helper()
	var tk api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Invoices", "summary": body{"goal": "Pay once"}}).
		WantStatus(t, http.StatusCreated).JSON(t, &tk)
	return func() string {
		t.Helper()
		var plan api.RedactionPlanOut
		w.Lead().Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}}}).
			WantStatus(t, http.StatusOK).JSON(t, &plan)
		var out api.AdminStorageOut
		r := w.Lead().Call("admin.storage", nil, nil).WantStatus(t, http.StatusOK)
		r.JSON(t, &out)
		var ws api.WorkspaceStorageOut
		w.Lead().Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ws)
		o, f := plan.OldText, out.Database
		if s := ws.OldText; s.State != o.State || *s.NotCleared != *o.NotCleared || s.FailingSince != o.FailingSince {
			t.Errorf("redaction.plan says %+v, and workspace.storage %+v", o, s)
		}
		if o.State != f.OldText || *o.NotCleared != *f.NotCleared || o.FailingSince != f.FailingSince || (o.State == "failing" && *o.NotCleared > 0) != (f.Command != "") {
			t.Errorf("redaction.plan says %+v, and admin.storage %s", o, r.Body)
		}
		return fmt.Sprint(o.State, " ", *o.NotCleared, " ", o.FailingSince)
	}
}

// A log that a reader keeps for minutes is as a clear that fails: the old text
// is still in the files, and is said to be. It ends with that reader. Guard
// clear_failing.
func TestLogKeptForLongIsSaid(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		var log bytes.Buffer
		w := apitest.New(t, store.SQLite, apitest.WithLog(&log))
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute}) // a busy computer may take longer than people should wait
		said, target := saysOldText(t, w), busyTicket(t, w, "Receipts")[0]
		reader, err := w.OpenReadOnly(t).R.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Rollback()
		one[int](t, reader, "SELECT COUNT(*) FROM summary")
		redacts(t, w, "x1", target)
		w.Clock.Advance(3 * time.Second)
		w.RunJob(t, redact.JobClear)
		wrote := w.Clock.NowMs()
		for range 9 {
			w.Clock.Advance(time.Minute)
			w.RunJob(t, redact.JobClear)
		}
		if got := said(); got != "soon 1 0" {
			t.Errorf("nine minutes after the file was written: %s, want soon 1 0", got)
		}
		for range 2 {
			w.Clock.Advance(time.Minute)
			w.RunJob(t, redact.JobClear)
		}
		if got, want := said(), fmt.Sprint("failing 1 ", wrote); got != want {
			t.Errorf("eleven minutes after it: %s, want %s", got, want)
		}
		if n := strings.Count(log.String(), "end that program"); n != 1 {
			t.Errorf("the log names the reader %d times, want once", n)
		}
		reader.Rollback()
		w.RunJob(t, redact.JobClear)
		if got := said(); got != "soon 0 0" {
			t.Errorf("once that reader has ended: %s, want soon 0 0", got)
		}
	})
}

// Free space that can't be read stands in the way of no redaction, and of no
// page that says what is left of one: the clear is tried without knowing that
// there is room, and the log says why it isn't known.
func TestFreeSpaceThatCannotBeRead(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		var log bytes.Buffer
		w := apitest.New(t, store.SQLite, apitest.WithLog(&log))
		said, targets := saysOldText(t, w), busyTicket(t, w, "Receipts")
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute, // a busy computer may take longer than people should wait
			Free: func(string) (int64, error) { return 0, errors.New("the disk does not say") }})
		redacts(t, w, "x1", targets...)
		if got := said(); got != "soon 1 0" {
			t.Errorf("before the clear: %s, want soon 1 0", got)
		}
		w.Clock.Advance(3 * time.Second)
		w.RunJob(t, redact.JobClear)
		if got := said(); got != "soon 0 0" {
			t.Errorf("after it: %s, want soon 0 0", got)
		}
		if in := onDisk(t, w.Store().DSN()); len(in) > 0 {
			t.Errorf("once cleared, %v", in)
		}
		if n := strings.Count(log.String(), "the disk does not say"); n != 1 {
			t.Errorf("the log gives the reason %d times, want once: %s", n, log.String())
		}
	})
}

// A clear that fails is tried again, after a longer time at each failure, so
// that one that can never succeed does not hold up saves each minute; and
// what it leaves counts as not cleared until one succeeds. From the second
// failure in a row, a minute after the first, the page that redacts, the
// workspace's and the operator's all say that it fails, since when, and never
// SQLite's words, which the log has. Guard clear_failing.
func TestClearThatFailsIsTriedLessOften(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		redacts(t, w, "x1", busyTicket(t, w, "Receipts")...)
		var run func(context.Context) error
		for _, m := range w.App.Modules {
			if m.Name == "redact" {
				run = m.Jobs(w.App.Deps)[0].Run
			}
		}
		var why error
		failures := func(d time.Duration) (n int) {
			for range d / (10 * time.Second) {
				w.Clock.Advance(10 * time.Second)
				if err := run(context.Background()); err != nil {
					n, why = n+1, err
				}
			}
			return n
		}
		said := saysOldText(t, w)
		// SQLite writes no file anew inside a transaction, and the writer has
		// one connection.
		exec := func(q string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), q); err != nil {
				t.Fatal(err)
			}
		}
		exec("BEGIN")
		// The server stops once the clear has begun to look for room.
		stopped, stop := context.WithCancel(context.Background())
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute, // a busy computer may take longer than people should wait
			Free: func(string) (int64, error) { stop(); return 1 << 50, nil }})
		w.Clock.Advance(3 * time.Second)
		if err := run(stopped); err == nil {
			t.Error("a clear that the server's stop cut short went on")
		}
		if got := said(); got != "soon 1 0" {
			t.Errorf("once the server's stop cut a clear short: %s, want soon 1 0", got)
		}
		first := w.Clock.NowMs() + 10_000
		if n := failures(30 * time.Second); n != 1 || said() != "soon 1 0" {
			t.Errorf("%d failures: %s, want one, and soon 1 0 until the next", n, said())
		}
		if n := failures(3 * time.Hour); n < 5 || n > 12 {
			t.Errorf("a clear that fails is tried %d times in three hours, want 5 to 12", n)
		}
		if want := fmt.Sprint("failing 1 ", first); said() != want || why == nil || !strings.Contains(why.Error(), "VACUUM") {
			t.Errorf("while it fails: %s, want %s; the log's %v, want SQLite's words", said(), want, why)
		}
		exec("ROLLBACK")
		if n := one[int](t, w.Store().R, stillOwed); n != 1 {
			t.Errorf("after the failures %d redactions are not cleared, want 1", n)
		}
		if n := failures(2 * time.Hour); n != 0 || one[int](t, w.Store().R, stillOwed) != 0 {
			t.Errorf("once it can succeed: %d failures, %d not cleared", n, one[int](t, w.Store().R, stillOwed))
		}
		if got := said(); got != "soon 0 0" {
			t.Errorf("once it succeeded: %s, want soon 0 0", got)
		}
		if in := onDisk(t, w.Store().DSN()); len(in) > 0 {
			t.Errorf("once cleared, %v", in)
		}
		// What fails after that is told anew.
		redacts(t, w, "x2", busyTicket(t, w, "Ledgers")[0])
		exec("BEGIN")
		first = w.Clock.NowMs() + 10_000
		if n := failures(5 * time.Minute); said() != fmt.Sprint("failing 1 ", first) {
			t.Errorf("once %d more have failed: %s, want failing 1 %d", n, said(), first)
		}
		exec("ROLLBACK")
	})
}

// Five people save, a reader reads page after page and another waits for
// events while the database file is cleared, for longer than a save may wait
// for the writer: each save is served once the clear is done, no read fails
// and the wait for events ends with the first of them. Their order is the
// store's (TestWritersWaitForAClear). Guard clear_wait.
func TestSavesBesideAClear(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite, apitest.WithConfig(func(c *config.Config) { c.LockTimeout = 4 * time.Second }))
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute}) // a busy computer may take longer than people should wait
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Receipts", "idempotency_key": "t"}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		at := apitest.P{"key": tk.Ticket.Key}
		var from api.EventListOut
		impl.Call("event.list", apitest.P{"wait": "0"}, nil).WantStatus(t, http.StatusOK).JSON(t, &from)
		for from.HasMore {
			next := from.NextAfter
			from = api.EventListOut{}
			impl.Call("event.list", apitest.P{"wait": "0", "after": next}, nil).WantStatus(t, http.StatusOK).JSON(t, &from)
		}

		var wg sync.WaitGroup
		var clearing atomic.Bool
		clearing.Store(true)
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := impl.Call("event.list", apitest.P{"wait": "60", "after": from.NextAfter}, nil)
			var out api.EventListOut
			if r.Status == http.StatusOK {
				r.JSON(t, &out)
			}
			if len(out.Events) == 0 {
				t.Errorf("the wait for events ends with %d: %.200s", r.Status, r.Body)
			}
		}()
		var reads, slowest atomic.Int64
		wg.Add(1)
		go func() {
			defer wg.Done()
			for clearing.Load() {
				began := time.Now()
				if r := impl.Call("ticket.get", at, nil); r.Status != http.StatusOK {
					t.Errorf("a read answers %d: %.200s", r.Status, r.Body)
					return
				}
				reads.Add(1)
				slowest.Store(max(slowest.Load(), int64(time.Since(began))))
			}
		}()

		held, cleared := make(chan struct{}), make(chan error, 1)
		go func() {
			// What the file's size would take is waited out before VACUUM.
			_, err := w.Store().Clear(context.Background(), false, func(context.Context, store.Queryer) error {
				close(held)
				time.Sleep(5 * time.Second)
				return nil
			})
			clearing.Store(false)
			cleared <- err
		}()
		<-held
		const savers = 5
		var waited [savers]time.Duration
		for i := range savers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				began := time.Now()
				r := impl.Call("entry.append", at, body{"type": "note", "body": fmt.Sprintf("Receipt %d is in.", i), "idempotency_key": fmt.Sprint("n", i)})
				waited[i] = time.Since(began)
				if r.Status != http.StatusCreated {
					t.Errorf("save %d answers %d after %s: %.200s", i, r.Status, waited[i], r.Body)
					return
				}
			}()
			time.Sleep(40 * time.Millisecond)
		}
		err := <-cleared
		wg.Wait()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("the first save took %s; the longest of %d reads %s", waited[0], reads.Load(), time.Duration(slowest.Load()))
		if waited[0] < 4*time.Second {
			t.Error("no save waited for the clear: this shows nothing")
		}
		w.Check(t)
	})
}

// clearChild names the database that this test's own process clears.
const clearChild = "BATON_TEST_CLEAR_CHILD"

// A process that is ended with SIGKILL while it clears leaves a database that
// opens and is whole, with every row, and says cleared only once the old text
// is gone; the next clear does it. Twenty times, at moments spread over the
// clear. (The mutant that this fails on records the clear before it is made.)
func TestClearKilled(t *testing.T) {
	ctx := context.Background()
	open := func(t testing.TB, dsn string) *store.Store {
		st, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: dsn, SkipMigrate: true, NonDurable: true})
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if dsn := os.Getenv(clearChild); dsn != "" {
		st := open(t, dsn)
		fmt.Println("begins")
		n, err := redact.ClearStopped(ctx, st, 1)
		fmt.Println("cleared", n, err)
		os.Exit(0)
	}
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		redacts(t, w, "x1", busyTicket(t, w, "Receipts")...)
		for _, q := range []string{
			"CREATE TABLE filler (id INTEGER PRIMARY KEY, body BLOB)",
			"WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 6000) INSERT INTO filler SELECT i, randomblob(3000) FROM n",
			"PRAGMA wal_checkpoint(TRUNCATE)",
		} {
			if _, err := w.Store().W.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		old, err := os.ReadFile(w.Store().DSN())
		if err != nil {
			t.Fatal(err)
		}
		dsn := filepath.Join(t.TempDir(), "baton.db")
		// clear has a process clear a copy of the database, and ends it after
		// a time, or lets it finish. It answers how long the clear ran.
		clear := func(after time.Duration) time.Duration {
			t.Helper()
			for _, p := range []string{dsn + "-wal", dsn + "-shm"} {
				if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(dsn, old, 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestClearKilled$")
			cmd.Env = append(os.Environ(), clearChild+"="+dsn)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			lines := bufio.NewScanner(out)
			if !lines.Scan() || lines.Text() != "begins" {
				t.Fatalf("the clearing process says %q", lines.Text())
			}
			began := time.Now()
			if after > 0 {
				time.Sleep(after)
				cmd.Process.Kill()
			} else if !lines.Scan() || lines.Text() != "cleared 1 <nil>" {
				t.Fatalf("the clearing process says %q", lines.Text())
			}
			took := time.Since(began)
			cmd.Wait()
			return took
		}
		whole := clear(0)
		if in := onDisk(t, dsn); len(in) > 0 {
			t.Fatalf("a clear that is let finish leaves %v", in)
		}
		inTheMiddle := 0
		for i := range 20 {
			after := time.Duration(rand.Int64N(int64(whole))) + time.Millisecond
			clear(after)
			if fi, err := os.Stat(dsn + "-wal"); err == nil && fi.Size() > int64(len(old))/10 {
				inTheMiddle++
			}
			st := open(t, dsn)
			if s := one[string](t, st.R, "PRAGMA integrity_check"); s != "ok" {
				t.Fatalf("ended after %s: integrity_check: %s", after, s)
			}
			if n := one[int](t, st.R, "SELECT COUNT(*) FROM filler"); n != 6000 {
				t.Fatalf("ended after %s: %d rows of 6000", after, n)
			}
			owed := one[int](t, st.R, stillOwed)
			if in := onDisk(t, dsn); owed == 0 && len(in) > 0 {
				t.Errorf("round %d, ended after %s: said to be cleared, and %v", i, after, in)
			}
			if n, err := redact.ClearStopped(ctx, st, 2); err != nil || n != owed {
				t.Fatalf("round %d, ended after %s: the next clear: %d of %d, %v", i, after, n, owed, err)
			}
			if in := onDisk(t, dsn); len(in) > 0 || one[int](t, st.R, stillOwed) != 0 {
				t.Errorf("round %d, ended after %s: after the next clear, %v", i, after, in)
			}
			st.Close()
		}
		t.Logf("a whole clear takes %s; %d of 20 processes ended with the new file half written to the log", whole, inTheMiddle)
	})
}
