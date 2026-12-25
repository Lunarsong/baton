package store

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

// SetSize is how many ids EachIn gives one statement: well within both
// engines' limits on a statement's parameters.
const SetSize = 500

// EachIn reads the rows of a set of ids in one statement for every SetSize
// of them: query has (?...) where the ids go, after every one of args, and
// scan takes each row. A read that must keep rows in order keeps them by id:
// a statement orders its own rows alone. It reads nothing for no ids.
func EachIn(ctx context.Context, q Queryer, query string, args []any, ids []string, scan func(*sql.Rows) error) error {
	for some := range slices.Chunk(ids, SetSize) {
		all := make([]any, 0, len(args)+len(some))
		all = append(all, args...)
		for _, id := range some {
			all = append(all, id)
		}
		if err := each(ctx, q, strings.Replace(query, "(?...)", Marks(len(some)), 1), all, scan); err != nil {
			return err
		}
	}
	return nil
}

func each(ctx context.Context, q Queryer, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Marks is n placeholders in brackets, (?, ?, ?), as IN takes them.
func Marks(n int) string {
	return "(" + strings.TrimSuffix(strings.Repeat("?, ", n), ", ") + ")"
}
