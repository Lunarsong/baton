package namescan

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// The residue scan's database readers: a Dataset from a SQLite file or a
// PostgreSQL database, for TestResidue (BATON_RESIDUE_DATA,
// BATON_RESIDUE_DATABASE_URL) and for the upgrade tests, which scan each
// fixture once it is loaded (R117b).

// ReadSQLite reads the SQLite database at path read-only: every
// sqlite_master entry's name and stored SQL, every table's columns, and
// every row.
func ReadSQLite(path string) (Dataset, error) {
	if _, err := os.Stat(path); err != nil {
		return Dataset{}, err
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "query_only(1)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return Dataset{}, err
	}
	defer db.Close()
	ds := Dataset{Name: path}
	rows, err := db.Query(`SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`)
	if err != nil {
		return Dataset{}, err
	}
	var tables []string
	for rows.Next() {
		var typ, name, tbl, text string
		if err := rows.Scan(&typ, &name, &tbl, &text); err != nil {
			rows.Close()
			return Dataset{}, err
		}
		ds.Names = append(ds.Names, Named{Where: typ + " " + name, Text: name})
		if text != "" {
			ds.Names = append(ds.Names, Named{Where: typ + " " + name + "'s stored SQL", Text: text})
		}
		if typ == "table" {
			tables = append(tables, name)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Dataset{}, err
	}
	for _, tb := range tables {
		cols, err := db.Query(`SELECT name FROM pragma_table_xinfo(?)`, tb)
		if err != nil {
			return Dataset{}, err
		}
		for cols.Next() {
			var c string
			if err := cols.Scan(&c); err != nil {
				cols.Close()
				return Dataset{}, err
			}
			ds.Names = append(ds.Names, Named{Where: "column " + tb + "." + c, Text: c})
		}
		cols.Close()
		t, err := readRows(db, tb, `"`+strings.ReplaceAll(tb, `"`, `""`)+`"`)
		if err != nil {
			return Dataset{}, err
		}
		ds.Tables = append(ds.Tables, t)
	}
	return ds, nil
}

// ReadPostgres reads the current schema of the PostgreSQL database dsn
// names, read-only and in one snapshot: its tables, columns, indexes (and
// their definitions), constraints (and theirs), triggers, sequences and
// functions (and their source), and every row.
func ReadPostgres(dsn string) (Dataset, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return Dataset{}, err
	}
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return Dataset{}, err
	}
	defer tx.Rollback()
	ds := Dataset{Name: "postgres"}
	names := func(kind, q string) error {
		rows, err := tx.QueryContext(ctx, q)
		if err != nil {
			return fmt.Errorf("%s: %v", kind, err)
		}
		defer rows.Close()
		for rows.Next() {
			var name, text string
			if err := rows.Scan(&name, &text); err != nil {
				return err
			}
			ds.Names = append(ds.Names, Named{Where: kind + " " + name, Text: name})
			if text != "" {
				ds.Names = append(ds.Names, Named{Where: kind + " " + name + "'s definition", Text: text})
			}
		}
		return rows.Err()
	}
	for _, n := range []struct{ kind, q string }{
		{"table", `SELECT c.relname, '' FROM pg_class c WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p') ORDER BY 1`},
		{"column", `SELECT table_name || '.' || column_name, COALESCE(column_default, '') FROM information_schema.columns WHERE table_schema = current_schema() ORDER BY 1`},
		{"index", `SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = current_schema() ORDER BY 1`},
		{"constraint", `SELECT conname, pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace = current_schema()::regnamespace ORDER BY 1`},
		{"trigger", `SELECT t.tgname, pg_get_triggerdef(t.oid) FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid WHERE NOT t.tgisinternal AND c.relnamespace = current_schema()::regnamespace ORDER BY 1`},
		{"sequence", `SELECT c.relname, '' FROM pg_class c WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind = 'S' ORDER BY 1`},
		{"function", `SELECT p.proname, COALESCE(p.prosrc, '') FROM pg_proc p WHERE p.pronamespace = current_schema()::regnamespace ORDER BY 1`},
	} {
		if err := names(n.kind, n.q); err != nil {
			return Dataset{}, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.relname FROM pg_class c WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p') ORDER BY 1`)
	if err != nil {
		return Dataset{}, err
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return Dataset{}, err
		}
		tables = append(tables, n)
	}
	rows.Close()
	for _, tb := range tables {
		t, err := readRows(tx, tb, `"`+strings.ReplaceAll(tb, `"`, `""`)+`"`)
		if err != nil {
			return Dataset{}, err
		}
		ds.Tables = append(ds.Tables, t)
	}
	return ds, nil
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// readRows reads every row of a table, text and byte values as strings.
func readRows(q querier, name, quoted string) (Table, error) {
	rows, err := q.Query(`SELECT * FROM ` + quoted)
	if err != nil {
		return Table{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return Table{}, err
	}
	t := Table{Name: name}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return Table{}, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			switch v := vals[i].(type) {
			case []byte:
				row[c] = string(v)
			case string:
				row[c] = v
			default:
				row[c] = nil
			}
		}
		t.Rows = append(t.Rows, row)
	}
	return t, rows.Err()
}
