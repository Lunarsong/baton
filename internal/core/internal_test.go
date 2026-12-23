package core

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/watermark"
)

// After the server-side write time-out nothing was committed (COMMIT never
// starts after the deadline and is never cancelled once started), so every
// error the drivers return then is a retryable 503 busy, not a 500: the
// deadline itself, a SQLite statement interrupted raw (modernc can return
// "interrupted (9)" unwrapped), a connection pgx closed on the deadline, or
// a transaction database/sql rolled back. A failed COMMIT is never busy: its
// outcome is unknown (G16).
func TestClassifyAfterTimeOut(t *testing.T) {
	interrupted := errors.New("interrupted (9)")
	for _, c := range []struct {
		name     string
		err      error
		timedOut bool
		want     errClass
	}{
		{"the deadline", context.DeadlineExceeded, true, classBusy},
		{"a SQLite statement interrupted raw", interrupted, true, classBusy},
		{"a connection pgx closed on the deadline", driver.ErrBadConn, true, classBusy},
		{"a transaction database/sql rolled back", sql.ErrTxDone, true, classBusy},
		{"a connection lost before COMMIT, in time", driver.ErrBadConn, false, classConnLost},
		{"a backend ended before COMMIT (57P01)", &pgconn.PgError{Code: "57P01"}, false, classConnLost},
		{"a server that cannot take connections yet (57P03)", &pgconn.PgError{Code: "57P03"}, false, classConnLost},
		{"a statement time-out (57014), not a lost connection", &pgconn.PgError{Code: "57014"}, false, classBusy},
		{"a failed COMMIT after the deadline", &commitError{errors.New("connection reset")}, true, classCommitUnknown},
		{"a failed COMMIT in time", &commitError{errors.New("connection reset")}, false, classCommitUnknown},
		{"any other error in time", interrupted, false, classInternal},
		{"the caller's cancellation (detach off)", context.Canceled, false, classInternal},
		{"a deadlock, which the lock order makes impossible", &pgconn.PgError{Code: "40P01"}, false, classInternal},
	} {
		if got := classify(c.err, c.timedOut); got != c.want {
			t.Errorf("%s: class %d, want %d", c.name, got, c.want)
		}
	}
}

// Appendix B gives 503 busy only when the lock wait passed its budget, or
// the write time-out stopped the command. Any other busy, such as SQLite
// refusing a write at once instead of queueing it, is counted as early, and
// the tests and the soak fail on it. A failed COMMIT is 500 outcome_unknown,
// retryable only under an idempotency key (ruling R6).
func TestBusyCause(t *testing.T) {
	const budget = time.Second
	for _, c := range []struct {
		name  string
		fn    func(ctx context.Context) error
		early bool
	}{
		{"the lock budget spent", func(context.Context) error { return busyAfter(budget, "waited") }, false},
		{"a refusal after 10 ms", func(context.Context) error { return busyAfter(10*time.Millisecond, "refused") }, true},
		{"a database busy error, in time", func(context.Context) error { return &pgconn.PgError{Code: "55P03"} }, true},
		{"the write time-out", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, false},
		{"a lock wait cut by the write time-out", func(context.Context) error {
			return lockBusy("op", "the write lock", time.Now().Add(-19*time.Millisecond), true)
		}, false},
		{"a lock wait of 19 ms, no deadline reached", func(context.Context) error {
			return lockBusy("op", "the write lock", time.Now().Add(-19*time.Millisecond), false)
		}, true},
	} {
		e := &Engine{cfg: Config{LockTimeout: budget, WriteTimeout: 20 * time.Millisecond}, Stats: &Stats{}}
		err := e.runWrite(context.Background(), "op", func() bool { return false }, func(ctx context.Context, _ func() context.Context) error { return c.fn(ctx) })
		if p := problem.As(err); p == nil || p.Code != problem.CodeBusy || !p.Retryable {
			t.Errorf("%s: %v, want a retryable busy", c.name, err)
		}
		if got := e.Stats.BusyEarly == 1; got != c.early {
			t.Errorf("%s: counted early %v, want %v", c.name, got, c.early)
		}
	}
	for _, keyed := range []bool{false, true} {
		e := &Engine{cfg: Config{LockTimeout: budget, WriteTimeout: time.Second}, Stats: &Stats{}}
		err := e.runWrite(context.Background(), "op", func() bool { return keyed },
			func(context.Context, func() context.Context) error {
				return &commitError{errors.New("connection reset")}
			})
		p := problem.As(err)
		if p == nil || p.Code != problem.CodeOutcomeUnknown || p.Status != 500 || p.Retryable != keyed {
			t.Errorf("a failed COMMIT, keyed %v: %+v", keyed, p)
		}
		if e.Stats.CommitUnknown != 1 || e.Stats.Internal != 1 {
			t.Errorf("a failed COMMIT was not counted: %+v", e.Stats)
		}
	}
	// A COMMIT that fails after the write time-out passed may have
	// committed: outcome_unknown, never busy.
	e := &Engine{cfg: Config{LockTimeout: budget, WriteTimeout: 20 * time.Millisecond}, Stats: &Stats{}}
	err := e.runWrite(context.Background(), "op", func() bool { return true },
		func(ctx context.Context, _ func() context.Context) error {
			<-ctx.Done()
			return &commitError{errors.New("connection reset")}
		})
	if p := problem.As(err); p == nil || p.Code != problem.CodeOutcomeUnknown || e.Stats.CommitUnknown != 1 {
		t.Errorf("a failed COMMIT after the write time-out: %v, want outcome_unknown, counted", err)
	}
}

type undeclaredIn struct{}

type undeclaredOut struct {
	OK bool `json:"ok"`
}

// A handler that returns a code its operation's Errors does not list is
// counted; in a test build it is an internal error too, so the test fails
// (plan section 2). Implicit codes (busy, outcome_unknown, internal) may
// answer any operation.
func TestUndeclaredCodeFailsUnderTest(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.Open(t, eng)
		r := registry.New()
		r.Declare(registry.Spec{Name: "test.undeclared", Method: "POST", Path: "/v1/test-undeclared", Summary: "Refuse with an undeclared code",
			Creds: registry.None, Access: registry.Public, Scope: registry.NoScope, Stream: registry.Instance, Key: registry.KeyNone,
			In: undeclaredIn{}, Out: undeclaredOut{}, Events: []string{"test.never"}, Errors: []string{problem.CodeNotFound}})
		BindWrite(r, "test.undeclared", Write[undeclaredIn, struct{}, undeclaredOut]{
			Apply: func(c *Cmd, _ *undeclaredIn, _ *struct{}) (*undeclaredOut, error) {
				return nil, problem.HumanOnly("not declared", problem.WhoCan{})
			},
		})
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
		e, err := New(context.Background(), st, r, watermark.New(), nil, nil, Config{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.Execute(context.Background(), "test.undeclared", CredentialInput{}, &undeclaredIn{})
		if problem.CodeOf(err) != problem.CodeHumanOnly {
			t.Fatalf("got %v", err)
		}
		if e.Stats.Undeclared != 1 || e.Stats.Internal != 1 {
			t.Fatalf("undeclared %d, internal %d; want 1 and 1", e.Stats.Undeclared, e.Stats.Internal)
		}
	})
}

// Every internal problem an operation answers is counted once (BAT-95): one
// a handler built, an internal violation beside a refusal, and a raw error
// core turned into one where it found it, on a write and on a read.
func TestEveryInternalProblemCountedOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.Open(t, eng)
		r := registry.New()
		write := func(name string, apply func() error) {
			r.Declare(registry.Spec{Name: name, Method: "POST", Path: "/v1/" + name, Summary: "Fail inside the server",
				Creds: registry.None, Access: registry.Public, Scope: registry.NoScope, Stream: registry.Instance, Key: registry.KeyNone,
				In: undeclaredIn{}, Out: undeclaredOut{}, Events: []string{"test.never"}, Errors: []string{problem.CodeConfigInvalid}})
			BindWrite(r, name, Write[undeclaredIn, struct{}, undeclaredOut]{
				Apply: func(c *Cmd, _ *undeclaredIn, _ *struct{}) (*undeclaredOut, error) { return nil, apply() },
			})
		}
		read := func(name string, fail func() error) {
			r.Declare(registry.Spec{Name: name, Method: "GET", Path: "/v1/" + name, Summary: "Fail inside the server",
				Creds: registry.None, Access: registry.Public, Scope: registry.NoScope, Stream: registry.Instance,
				In: undeclaredIn{}, Out: undeclaredOut{}})
			BindRead(r, name, func(ctx context.Context, c *ReadCmd, _ *undeclaredIn) (*undeclaredOut, error) { return nil, fail() })
		}
		write("test.built", func() error { return problem.Internal("a handler built this") })
		write("test.violation", func() error {
			return problem.ConfigInvalid([]problem.Violation{{Code: problem.CodeInternal, Detail: "a rule's statement failed"}})
		})
		write("test.raw_write", func() error { return errors.New("a raw write error") })
		read("test.built_read", func() error { return problem.Internal("a read handler built this") })
		read("test.raw_read", func() error { return errors.New("a raw read error") })
		r.Declare(registry.Spec{Name: "test.built_item", Method: "POST", Path: "/v1/test.built_item", Summary: "Fail inside the server",
			Creds: registry.None, Access: registry.Public, Scope: registry.NoScope, Stream: registry.Instance, Key: registry.KeyAccepted,
			In: builtIn{}, Out: undeclaredOut{}, Events: []string{"test.never"},
			Errors: []string{problem.CodeValidationFailed, problem.CodeIdempotencyKeyReused}})
		BindWrite(r, "test.built_item", Write[builtIn, struct{}, undeclaredOut]{
			Apply: func(c *Cmd, _ *builtIn, _ *struct{}) (*undeclaredOut, error) {
				return nil, problem.Internal("an item's handler built this")
			},
		})
		r.Declare(registry.Spec{Name: "test.built_batch", Method: "POST", Path: "/v1/test.built_batch", Summary: "Fail inside the server in a batch",
			Creds: registry.None, Access: registry.Public, Scope: registry.NoScope, Batch: "test.built_item", Key: registry.KeyRequired,
			In: builtBatchIn{}, Out: undeclaredOut{}, Errors: []string{problem.CodeValidationFailed}})
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
		e, err := New(context.Background(), st, r, watermark.New(), nil, nil, Config{})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ op, code string }{
			{"test.built", problem.CodeInternal}, {"test.violation", problem.CodeConfigInvalid},
			{"test.raw_write", problem.CodeInternal}, {"test.built_read", problem.CodeInternal}, {"test.raw_read", problem.CodeInternal},
		} {
			before := e.Stats.Internal
			_, err := e.Execute(context.Background(), c.op, CredentialInput{}, &undeclaredIn{})
			if problem.CodeOf(err) != c.code {
				t.Fatalf("%s: got %v, want %s", c.op, err, c.code)
			}
			if n := e.Stats.Internal - before; n != 1 {
				t.Errorf("%s: counted %d internal errors, want 1", c.op, n)
			}
		}
		// A batch's item whose handler built an internal problem: the batch
		// answers 200 with the item's 500, which is counted once.
		before := e.Stats.Internal
		rep, err := e.ExecuteAs(context.Background(), "test.built_batch", System(""),
			&builtBatchIn{Body: builtBatchBody{IdempotencyKey: "b1", Items: []string{"one"}}})
		if err != nil || !bytes.Contains(rep.Body, []byte(`"status":500`)) || !bytes.Contains(rep.Body, []byte(`"code":"internal"`)) {
			t.Fatalf("the batch: %v, %+v; want 200 with its item's 500 internal", err, rep)
		}
		if n := e.Stats.Internal - before; n != 1 {
			t.Errorf("test.built_batch's item: counted %d internal errors, want 1", n)
		}
	})
}

// builtIn is test.built_item's input, which takes a batch item's key.
type builtIn struct {
	Body struct {
		IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	}
}

// builtBatchIn is test.built_batch's input: an item of test.built_item for
// each of Items.
type builtBatchIn struct {
	Body builtBatchBody
}

type builtBatchBody struct {
	IdempotencyKey string   `json:"idempotency_key" lint:"identifier"`
	Items          []string `json:"items" lint:"identifier"`
}

func (in *builtBatchIn) BatchItems() []registry.BatchItem {
	var out []registry.BatchItem
	for _, k := range in.Body.Items {
		out = append(out, registry.BatchItem{Key: k, In: &builtIn{}})
	}
	return out
}

// A read that ends past its limit rolls back on a context that is still
// live, so on PostgreSQL its connection goes back to the pool instead of
// being closed by a failed rollback (BAT-96). On a pool of one connection
// the next read runs on the same backend. On both engines the late read
// answers its late error; SQLite has no backend to compare.
func TestLateReadKeepsItsConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		backend := "SELECT pg_backend_pid()"
		if eng != store.Postgres {
			backend = "SELECT 1"
		}
		st := testenv.Open(t, eng)
		r := registry.New()
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
		e, err := New(context.Background(), st, r, watermark.New(), nil, nil, Config{ReadTimeout: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		st.R.Raw().SetMaxOpenConns(1)
		var first, next int64
		err = (&ReadCmd{e: e}).Read(context.Background(), func(ctx context.Context, q store.Queryer) error {
			if err := q.QueryRowContext(ctx, backend).Scan(&first); err != nil {
				return err
			}
			time.Sleep(500 * time.Millisecond) // past the read limit, with no statement running
			return nil
		})
		var late *lateError
		if !errors.As(err, &late) {
			t.Fatalf("the late read answered %v, want a late error", err)
		}
		if err := (&ReadCmd{e: e}).Read(context.Background(), func(ctx context.Context, q store.Queryer) error {
			return q.QueryRowContext(ctx, backend).Scan(&next)
		}); err != nil {
			t.Fatal(err)
		}
		if eng == store.Postgres && next != first {
			t.Fatalf("the late read's connection (backend %d) was closed: the next read ran on backend %d", first, next)
		}
	})
}

// A read's transaction adds the time it took to begin, the wait for a
// reader connection, to the request's note for the slow-request line
// (hotfix 46b): on a pool of one connection held elsewhere for 200 ms, a
// read notes about 200 ms; with the connection free, next to nothing.
func TestReadNotesPoolWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		st := testenv.Open(t, eng)
		r := registry.New()
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
		e, err := New(context.Background(), st, r, watermark.New(), nil, nil, Config{ReadTimeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		st.R.Raw().SetMaxOpenConns(1)
		var n RequestNote
		ctx := WithRequestNote(context.Background(), &n)
		read := func() time.Duration {
			t.Helper()
			before := n.PoolWait()
			if err := (&ReadCmd{e: e}).Read(ctx, func(ctx context.Context, q store.Queryer) error {
				var one int
				return q.QueryRowContext(ctx, "SELECT 1").Scan(&one)
			}); err != nil {
				t.Fatal(err)
			}
			return n.PoolWait() - before
		}
		read() // opens the pool's connection
		if d := read(); d > 50*time.Millisecond {
			t.Fatalf("a read with the connection free noted a wait of %v", d)
		}
		held, err := st.R.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			time.Sleep(200 * time.Millisecond)
			held.Close()
		}()
		if d := read(); d < 150*time.Millisecond {
			t.Fatalf("a read that waited 200 ms for the pool's connection noted a wait of %v", d)
		}
	})
}
