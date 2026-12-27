package apitest

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/search"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestOlderBuildsCopies (BAT-296): a build that keeps no folded copies ran
// on the data, as after a rollback, and wrote a text and redacted another.
// The next start makes the copies anew, so the redacted word is in none and
// the new text is found; and a start after a stop or a crash of a build that
// keeps them makes none anew. Guard search_older.
func TestOlderBuildsCopies(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, ctx := New(t, engine), context.Background()
		none := func() error { return nil }
		count := func(q string, args ...any) (n int64) {
			t.Helper()
			if err := w.store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+q, args...).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		holds := func(when, word string, want int64) {
			t.Helper()
			if n := count("search_text WHERE folded LIKE ?", search.Like(word)); n != want {
				t.Errorf("%s: %d copies hold %q; want %d", when, n, word, want)
			}
		}
		var made api.TicketCreateOut
		w.Lead().Call("ticket.create", P{"ws": PA}, map[string]any{"idempotency_key": "older:1", "type": "bug", "title": "Failure"}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		note := func(key, text string) string {
			t.Helper()
			var out api.EntryAppendOut
			w.Lead().Call("entry.append", P{"key": made.Ticket.Key}, map[string]any{"idempotency_key": key, "type": "note", "body": text}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		secret := note("older:2", "Ask Núñez")
		holds("this build", "nunez", 1)

		// The older build: its word at its start, what it writes, no copy.
		w.exec(ctx, `UPDATE instance SET uptime = '{"until":1}'`)
		w.exec(ctx, "CREATE TABLE copies_then AS SELECT * FROM search_text")
		note("older:3", "A Medlar")
		target := []any{map[string]any{"object": "entry", "id": secret, "field": "body"}}
		var plan api.RedactionPlanOut
		w.Lead().Call("redaction.plan", P{"ws": PA}, map[string]any{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.Lead().Call("redaction.apply", P{"ws": PA}, map[string]any{"targets": target, "reason": "names a client", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "older:4"}).WantStatus(t, http.StatusCreated)
		w.exec(ctx, "DELETE FROM search_text")
		w.exec(ctx, "INSERT INTO search_text SELECT * FROM copies_then")
		w.exec(ctx, "DROP TABLE copies_then")
		holds("the older build", "nunez", 1)
		holds("the older build", "medlar", 0)

		w.reopen(t, none)
		w.RunJob(t, "search_fill")
		holds("this build again", "nunez", 0)
		holds("this build again", "medlar", 1)
		if err := search.Consistent(ctx, w.store.R); err != nil {
			t.Error(err)
		}

		// A copy that no start has a reason to look at stays as it is.
		w.exec(ctx, "UPDATE search_text SET folded = 'as it was' WHERE folded LIKE '%medlar%'")
		for _, stopped := range []bool{true, false} {
			if err := app.SaveUptime(ctx, w.store, w.App.Deps.Uptime, w.Clock.NowMs(), stopped); err != nil {
				t.Fatal(err)
			}
			w.reopen(t, none)
			if n := count("search_fill"); n != 0 {
				t.Errorf("stopped %v: the next start names %d tickets to be filled; want none", stopped, n)
			}
		}
		w.RunJob(t, "search_fill")
		holds("after two more starts", "as it was", 1)
	})
}
