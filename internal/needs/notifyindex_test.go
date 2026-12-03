package needs_test

import (
	"context"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNotificationIndex (R207, B3-G11): event (workspace_id, type, seq) is
// indexed for notification.list's read, on both engines.
func TestNotificationIndex(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		q := "SELECT COUNT(*) FROM pg_indexes WHERE indexname = 'event_type'"
		if engine == store.SQLite {
			q = "SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'event_type'"
		}
		var n int
		if err := w.Store().R.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("event_type indexes: %d; want 1", n)
		}
	})
}
