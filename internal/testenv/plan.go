package testenv

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"baton/internal/store"
)

// Planned is a reader of a SQLite database that notes the steps of each
// statement's plan, and its arguments, before it runs it. SQLite keeps no
// statistics, so a plan is the same over an empty database as over a full one.
type Planned struct {
	store.Queryer
	T     testing.TB
	Steps []string
	Args  [][]any
}

// QueryContext notes the plan and runs the statement.
func (p *Planned) QueryContext(ctx context.Context, s string, a ...any) (*sql.Rows, error) {
	p.note(ctx, s, a)
	return p.Queryer.QueryContext(ctx, s, a...)
}

// QueryRowContext notes the plan and runs the statement.
func (p *Planned) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	p.note(ctx, s, a)
	return p.Queryer.QueryRowContext(ctx, s, a...)
}

func (p *Planned) note(ctx context.Context, s string, a []any) {
	p.T.Helper()
	rows, err := p.Queryer.QueryContext(ctx, "EXPLAIN QUERY PLAN "+s, a...)
	if err != nil {
		p.T.Fatalf("%v\n%s", err, s)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, aux int
		var step string
		if err := rows.Scan(&id, &parent, &aux, &step); err != nil {
			p.T.Fatal(err)
		}
		p.Steps = append(p.Steps, step)
	}
	if err := rows.Err(); err != nil {
		p.T.Fatal(err)
	}
	p.Args = append(p.Args, a)
}

// Want fails the test when no step is as use says, or one is as walk says.
func (p *Planned) Want(use, walk string) {
	p.T.Helper()
	all, used := strings.Join(p.Steps, "\n"), false
	for _, s := range p.Steps {
		used = used || regexp.MustCompile(use).MatchString(s)
		if regexp.MustCompile(walk).MatchString(s) {
			p.T.Errorf("a step reads every one: %s\nits plans:\n%s", s, all)
		}
	}
	if !used {
		p.T.Errorf("no step is %s\nits plans:\n%s", use, all)
	}
}
