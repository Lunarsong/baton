package digest_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/digest"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// counted is a read that counts its statements, and those that begin a read
// of the tickets marked Not moved.
type counted struct {
	store.Queryer
	n, behind *int
}

func (c counted) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	*c.n++
	if strings.HasPrefix(q, "WITH cl AS MATERIALIZED") {
		*c.behind++
	}
	return c.Queryer.QueryContext(ctx, q, args...)
}

func (c counted) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	*c.n++
	return c.Queryer.QueryRowContext(ctx, q, args...)
}

// TestDigestQuestionsCost (BAT-53): a digest reads the same statements with
// 200 questions open to its agent, to its handle, to its role and to any
// person, whom it answers for as a coordinator, as with 8, and stays within
// its bytes; with none of its tickets marked Not moved it looks for them
// once. It logs the statements, the bytes and the median time.
func TestDigestQuestionsCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("lead-coord", "box-c", "coordinator")
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantStatus(t, http.StatusOK)
		var keys []string
		for i := range 10 {
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": fmt.Sprintf("Export %d", i),
				"summary": map[string]any{"goal": "The export runs each night."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			keys = append(keys, out.Ticket.Key)
		}
		asked := 0
		read := func(open int) (statements int) {
			t.Helper()
			for ; asked < open; asked++ {
				to := []string{"lead-coord", "role:coordinator", "any_human", "lead-coord"}[asked%4]
				lead.Call("entry.append", apitest.P{"key": keys[asked%len(keys)]}, map[string]any{"type": "question",
					"body":   fmt.Sprintf("Does export %d include the refunds that were made after the day was closed?", asked),
					"fields": map[string]any{"addressee": to}}).WantStatus(t, http.StatusCreated)
			}
			ctx := core.WithClock(context.Background(), w.Clock)
			ref := identity.SessionRef{SessionID: coord.SessionID, ActorID: w.ActorID("lead-coord")}
			var took []time.Duration
			var d *api.Digest
			behind := 0
			for range 21 {
				statements, behind = 0, 0
				from := time.Now()
				var err error
				if d, err = digest.Read(ctx, counted{w.Store().R, &statements, &behind}, ref, nil, w.Clock.NowMs()); err != nil {
					t.Fatal(err)
				}
				took = append(took, time.Since(from))
			}
			if behind != 1 {
				t.Errorf("%d questions open: the digest looks for tickets marked Not moved %d times, want once", open, behind)
			}
			slices.Sort(took)
			b, err := canon.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if len(b) > identity.DigestBudget {
				t.Errorf("%d questions open: the digest is %d bytes, over its %d", open, len(b), identity.DigestBudget)
			}
			t.Logf("%s, %d questions open: owed counts %d, %d statements, %d bytes, median %s", engine, open, d.Owed.Count, statements, len(b), took[len(took)/2])
			return statements
		}
		if few, many := read(8), read(200); few != many {
			t.Errorf("the digest reads %d statements with 8 questions open and %d with 200; want the same", few, many)
		}
	})
}
