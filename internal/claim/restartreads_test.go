package claim_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modernc.org/sqlite"

	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/store"
	"baton/internal/testenv"
)

// read_at(x) is x, and counts its calls: on SQLite in readAt, on PostgreSQL
// in the sequence read_at_n.
var readAt atomic.Int64

func init() {
	sqlite.MustRegisterScalarFunction("read_at", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		readAt.Add(1)
		return args[0], nil
	})
}

// countsAt is a Queryer that counts the events whose at a query's filter
// reads.
type countsAt struct{ store.Queryer }

func (q countsAt) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return q.Queryer.QueryRowContext(ctx, strings.ReplaceAll(query, "at < ?", "read_at(at) < ?"), args...)
}

// A start reads one event of each workspace to know when the server
// stopped, the newest from before it, and none of its history: on a busy
// computer a read of every event ran past the write time-out, and the
// server did not start.
func TestRestartReadsTheLastEventAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		create := func(i int) {
			w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("restart-reads-%d", i),
				"title": fmt.Sprintf("Ticket %d", i), "summary": map[string]any{"goal": "An event."}}).WantStatus(t, http.StatusCreated)
			w.Clock.Advance(time.Minute)
		}
		for i := range 30 {
			create(i)
		}
		ws := w.WS(apitest.PA)
		var last, head int64
		if err := w.Store().R.QueryRowContext(ctx, "SELECT MAX(at), COUNT(*) FROM event WHERE workspace_id = ?", ws).Scan(&last, &head); err != nil {
			t.Fatal(err)
		}
		if head < 30 {
			t.Fatalf("PA has %d events, want 30 at least", head)
		}
		start := w.Clock.NowMs()
		create(30) // events of the start itself, passed over
		var after int64
		if err := w.Store().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND at >= ?", ws, start).Scan(&after); err != nil {
			t.Fatal(err)
		}
		reads := func() int64 { return readAt.Swap(0) }
		if engine == store.Postgres {
			for _, s := range []string{"CREATE SEQUENCE read_at_n", "CREATE FUNCTION read_at(x bigint) RETURNS bigint VOLATILE LANGUAGE sql AS $$ SELECT nextval('read_at_n'); SELECT x $$"} {
				if _, err := w.Store().W.ExecContext(ctx, s); err != nil {
					t.Fatal(err)
				}
			}
			reads = func() (n int64) {
				if err := w.Store().W.QueryRowContext(ctx, "SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM read_at_n").Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
		}
		got, err := claim.LastEventBefore(ctx, countsAt{w.Store().W}, ws, start)
		if err != nil || got != last {
			t.Fatalf("the last event before the start: %d, %v; want %d", got, err, last)
		}
		if n := reads(); n != after+1 {
			t.Errorf("a start read %d of PA's %d events; want the %d since it and the one before", n, head+after, after)
		}
		if _, err := claim.LastEventBefore(ctx, w.Store().W, ws, 1); !store.IsNoRows(err) {
			t.Errorf("no event before the start: %v, want no rows", err)
		}
	})
}
