package core

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadPastItsLimit (R290, BAT-94's class at the read): once the read
// limit has passed, database/sql ends the read's transaction itself. A read
// whose part ran out keeps what it read, though its rollback comes late and
// answers sql.ErrTxDone. A read that finished past its limit, whose COMMIT
// answers sql.ErrTxDone, is 503 busy, retryable, not 500.
func TestReadPastItsLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		e := &Engine{cfg: Config{ReadTimeout: 300 * time.Millisecond}, st: testenv.Open(t, engine), Stats: &Stats{}}
		c := &ReadCmd{e: e}
		// late returns once the read limit has passed and database/sql has
		// ended the transaction.
		late := func(ctx context.Context, q store.Queryer) error {
			<-ctx.Done()
			for range 400 {
				if _, err := q.ExecContext(context.Background(), "SELECT 1"); errors.Is(err, sql.ErrTxDone) {
					return nil
				}
				time.Sleep(5 * time.Millisecond)
			}
			return errors.New("the transaction is still open past the read limit")
		}
		var read bool
		err := c.Read(context.Background(), func(ctx context.Context, q store.Queryer) error {
			var err error
			if read, err = c.Part(ctx, q, func(ctx context.Context, q store.Queryer) error { <-ctx.Done(); return ctx.Err() }); err != nil {
				return err
			}
			return late(ctx, q)
		})
		if err != nil || read {
			t.Errorf("a read whose part ran out, rolled back past its limit: %v, the part read %v; want the read to stand without the part", err, read)
		}
		err = c.Read(context.Background(), late)
		p := problem.As(e.readErr("entry.list", context.Background(), nil, err))
		if p == nil || p.Code != problem.CodeBusy || !p.Retryable {
			t.Errorf("a read whose COMMIT came past its limit (%v): %+v; want 503 busy, retryable", err, p)
		}
	})
}

// TestPartLeavesTheTimeoutAsBefore (R225): on PostgreSQL a read's part runs
// under a statement_timeout of its own, and one that read in time leaves
// the transaction's statement_timeout as it was before the part, so the
// statements after it, COMMIT among them, never run under the part's.
func TestPartLeavesTheTimeoutAsBefore(t *testing.T) {
	c := &ReadCmd{e: &Engine{cfg: Config{ReadTimeout: 5 * time.Second}, st: testenv.Open(t, store.Postgres)}}
	var before, during, after string
	var read bool
	setting := func(ctx context.Context, q store.Queryer, into *string) error {
		return q.QueryRowContext(ctx, "SELECT current_setting('statement_timeout')").Scan(into)
	}
	err := c.Read(context.Background(), func(ctx context.Context, q store.Queryer) error {
		if err := setting(ctx, q, &before); err != nil {
			return err
		}
		var err error
		if read, err = c.Part(ctx, q, func(ctx context.Context, q store.Queryer) error { return setting(ctx, q, &during) }); err != nil {
			return err
		}
		return setting(ctx, q, &after)
	})
	if err != nil || !read {
		t.Fatalf("the read: %v, the part read %v", err, read)
	}
	if during == before || after != before {
		t.Errorf("statement_timeout %q before the part, %q in it, %q after it; want the part's own, then as before", before, during, after)
	}
}
