package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Queryer is what a query needs of a pool, a connection or a transaction.
// SQL is written once, with ? placeholders: on PostgreSQL every method
// rewrites them to $1, $2 and so on, and pgx sends the arguments as
// server-side parameters (the extended protocol), never as quoted text.
type Queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DB is a connection pool.
type DB struct {
	raw *sql.DB
	pg  bool
	// reads says that this is a store's reader pool alone.
	reads bool
}

// Raw returns the underlying pool, for goose and for tests that need
// database/sql directly. Its queries are not rebound.
func (d *DB) Raw() *sql.DB { return d.raw }

// ExecContext runs a statement.
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.raw.ExecContext(ctx, rebind(d.pg, query), args...)
}

// QueryContext runs a query.
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.raw.QueryContext(ctx, rebind(d.pg, query), args...)
}

// QueryRowContext runs a query that returns at most one row.
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.raw.QueryRowContext(ctx, rebind(d.pg, query), args...)
}

// BeginTx starts a transaction on a pooled connection.
func (d *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error) {
	tx, err := d.raw.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	// PostgreSQL holds one moment from repeatable read up, SQLite always.
	still := !d.pg || opts != nil && opts.Isolation >= sql.LevelRepeatableRead
	return &Tx{raw: tx, pg: d.pg, reads: d.reads && still}, nil
}

// Conn takes one connection from the pool, waiting until ctx ends.
func (d *DB) Conn(ctx context.Context) (*Conn, error) {
	c, err := d.raw.Conn(ctx)
	if err != nil {
		return nil, err
	}
	return &Conn{raw: c, pg: d.pg}, nil
}

// PingContext checks that the database answers.
func (d *DB) PingContext(ctx context.Context) error { return d.raw.PingContext(ctx) }

// Stats returns the pool's statistics.
func (d *DB) Stats() sql.DBStats { return d.raw.Stats() }

// Close closes the pool.
func (d *DB) Close() error { return d.raw.Close() }

// Conn is one connection taken from a pool.
type Conn struct {
	raw *sql.Conn
	pg  bool
}

// ExecContext runs a statement.
func (c *Conn) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return c.raw.ExecContext(ctx, rebind(c.pg, query), args...)
}

// QueryContext runs a query.
func (c *Conn) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return c.raw.QueryContext(ctx, rebind(c.pg, query), args...)
}

// QueryRowContext runs a query that returns at most one row.
func (c *Conn) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return c.raw.QueryRowContext(ctx, rebind(c.pg, query), args...)
}

// BeginTx starts a transaction on this connection.
func (c *Conn) BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error) {
	tx, err := c.raw.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &Tx{raw: tx, pg: c.pg}, nil
}

// Close returns the connection to the pool.
func (c *Conn) Close() error { return c.raw.Close() }

// Tx is a transaction.
type Tx struct {
	raw *sql.Tx
	pg  bool
	// reads says that it began on a store's reader pool and holds one moment.
	reads bool
}

// InRead reports whether q is a transaction of a store's reader pool that
// holds one moment: all that it reads is committed, and as of that moment. A
// write's own transaction reads what it may yet roll back.
func InRead(q Queryer) bool {
	tx, ok := q.(*Tx)
	return ok && tx.reads
}

// Raw returns the underlying transaction. Its queries are not rebound.
func (t *Tx) Raw() *sql.Tx { return t.raw }

// ExecContext runs a statement.
func (t *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.raw.ExecContext(ctx, rebind(t.pg, query), args...)
}

// QueryContext runs a query.
func (t *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.raw.QueryContext(ctx, rebind(t.pg, query), args...)
}

// QueryRowContext runs a query that returns at most one row.
func (t *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.raw.QueryRowContext(ctx, rebind(t.pg, query), args...)
}

// Commit commits the transaction.
func (t *Tx) Commit() error { return t.raw.Commit() }

// Rollback rolls the transaction back.
func (t *Tx) Rollback() error { return t.raw.Rollback() }

// rebind rewrites ? placeholders to PostgreSQL's $1, $2 and so on. It leaves
// a ? inside a quoted string, a quoted identifier or a comment alone.
func rebind(pg bool, query string) string {
	if !pg || strings.IndexByte(query, '?') < 0 {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(query) {
				if query[j] == c {
					if j+1 < len(query) && query[j+1] == c { // a doubled quote escapes itself
						j += 2
						continue
					}
					break
				}
				j++
			}
			b.WriteString(query[i:min(j+1, len(query))])
			i = j
		case c == '-' && i+1 < len(query) && query[i+1] == '-':
			j := strings.IndexByte(query[i:], '\n')
			if j < 0 {
				j = len(query) - i - 1
			}
			b.WriteString(query[i : i+j+1])
			i += j
		case c == '/' && i+1 < len(query) && query[i+1] == '*':
			j := strings.Index(query[i+2:], "*/")
			end := len(query)
			if j >= 0 {
				end = i + 2 + j + 2
			}
			b.WriteString(query[i:end])
			i = end - 1
		case c == '?':
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
