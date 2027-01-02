package entry_test

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/entry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// planned runs each statement after noting the steps of its plan on SQLite.
type planned struct {
	store.Queryer
	t     *testing.T
	steps []string
}

func (p *planned) QueryContext(ctx context.Context, s string, a ...any) (*sql.Rows, error) {
	p.t.Helper()
	rows, err := p.Queryer.QueryContext(ctx, "EXPLAIN QUERY PLAN "+s, a...)
	if err != nil {
		p.t.Fatalf("%v\n%s", err, s)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, aux int
		var step string
		if err := rows.Scan(&id, &parent, &aux, &step); err != nil {
			p.t.Fatal(err)
		}
		p.steps = append(p.steps, step)
	}
	return p.Queryer.QueryContext(ctx, s, a...)
}

// TestLongTicketPlans (BAT-332): on SQLite, which keeps no statistics, a
// page of entry.list finds the files that its rows cite by the rows, and
// never reads the workspace's every event; and a ticket's open findings and
// questions are found by their types, not among its every entry.
func TestLongTicketPlans(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		if engine != store.SQLite {
			t.Log("PostgreSQL's plans follow its statistics")
			return
		}
		w := newWorld(t, engine)
		key := w.ticket(w.lead, apitest.PA)
		w.finding(w.lead, key, "major", "The refund is missing.")
		for what, x := range map[string]struct {
			read func(q store.Queryer) error
			walk string
		}{
			"a page": {func(q store.Queryer) error {
				return entry.ListThrough(context.Background(), q, w.WS(apitest.PA), &api.EntryListIn{Key: key}, w.Clock.NowMs())
			}, `^(SEARCH (f|ev) USING (COVERING )?INDEX \w+ \(workspace_id=\?\)|SCAN (f|ev)\b)`},
			"the open ones": {func(q store.Queryer) error {
				_, err := ticket.Entries().Facts(context.Background(), q, w.WS(apitest.PA), w.ticketID(key), 0)
				return err
			}, `^(SEARCH en USING INDEX \w+ \(workspace_id=\? AND ticket_id=\?\)|SCAN en\b)`},
		} {
			p := &planned{Queryer: w.Store().R, t: t}
			if err := x.read(p); err != nil {
				t.Fatal(err)
			}
			if len(p.steps) == 0 {
				t.Errorf("%s: no plan", what)
			}
			for _, s := range p.steps {
				if regexp.MustCompile(x.walk).MatchString(s) {
					t.Errorf("%s reads every one: %s\nits plans:\n%s", what, s, strings.Join(p.steps, "\n"))
				}
			}
		}
	})
}
