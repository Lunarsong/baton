// Package textstore is the register of every place Baton keeps text
// (slice 4 plan, sections 4 and 10; appendix D6): each package registers
// its stored text columns, the JSON paths inside them, the events that
// carry the same text, and how to find its byte-identical copies. The
// redaction and the lint's scan share it, so a redaction reaches every
// place a scan reads, and a schema-driven test fails on any text column
// neither registered nor exempt.
//
// A Redactor redacts the columns it covers. internal/app refuses to start
// while a registered column has none (guard redactor_required), so no text
// is kept where a redaction cannot reach it.
package textstore

import (
	"context"
	"sync"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/lint"

	"baton/internal/core"
	"baton/internal/store"
)

// Column is one place text is kept: the object it belongs to (entry,
// decision_answer, item, …), its table and column, the JSON paths inside
// the column that hold text (none for a text column), the event types
// whose payloads carry the same text, and how to find its copies.
type Column struct {
	Object, Table, Column string
	Paths, Events         []string
	// Copies finds the copies another place keeps byte for byte, such as
	// the decision entries an answer writes (I13); nil when there are
	// none.
	Copies CopyFinder
}

// Name is the column's table.column.
func (c Column) Name() string { return c.Table + "." + c.Column }

// Target is one thing to redact: an object's field, or a span of it in
// characters (from lint.scan's offsets); the field whole when Span is nil.
type Target struct {
	Object, ID, Field string
	Span              *[2]int
}

// Place is one place a target's text is kept: a row's column and path, or
// an event's payload.
type Place struct {
	Object, ID string
	Table      string
	Column     string
	Path       string
	// Seq is an event's sequence number; 0 for a row.
	Seq int64
}

// CopyFinder finds the places that keep a target's text byte for byte,
// read through q in the workspace ws.
type CopyFinder func(ctx context.Context, q store.Queryer, ws int64, t Target) ([]Place, error)

// Change counts what a redaction changed in one column: rows, event
// payloads, copies and stored idempotency responses.
type Change struct {
	Rows, Events, Copies, Responses int
}

// Redactor redacts the columns it covers, in the redaction's command.
type Redactor interface {
	// Covers reports whether it redacts the column.
	Covers(c Column) bool
	// Redact puts marker in place of the target's text, or its span, in
	// the column, its copies and the events that carry it, keeping every
	// hash, and empties the stored responses that hold it (ruling 9).
	Redact(cmd *core.Cmd, c Column, t Target, marker string) (Change, error)
}

var (
	mu        sync.Mutex
	columns   []Column
	redactors []Redactor
)

// Register adds a place text is kept. A package registers its columns from
// its Module's Provide.
func Register(c Column) {
	mu.Lock()
	defer mu.Unlock()
	columns = append(columns, c)
}

// Columns returns every registered column, in the order registered.
func Columns() []Column {
	mu.Lock()
	defer mu.Unlock()
	return append([]Column(nil), columns...)
}

// UseRedactor adds a redactor for the columns it covers. internal/app
// refuses to start while a registered column has none (Unredacted).
func UseRedactor(r Redactor) {
	if r == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	redactors = append(redactors, r)
}

// RedactorFor returns the first registered redactor that covers c, or nil.
func RedactorFor(c Column) Redactor {
	mu.Lock()
	defer mu.Unlock()
	for _, r := range redactors {
		if r.Covers(c) {
			return r
		}
	}
	return nil
}

// Unredacted returns the registered columns no redactor covers, by name.
func Unredacted() []string {
	mu.Lock()
	defer mu.Unlock()
	var out []string
	for _, c := range columns {
		covered := false
		for _, r := range redactors {
			if r.Covers(c) {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, c.Name())
		}
	}
	return out
}

// Saved returns a function that puts the register back as it is now, for
// a test that registers columns or redactors of its own.
func Saved() func() {
	mu.Lock()
	defer mu.Unlock()
	cols, reds := append([]Column(nil), columns...), append([]Redactor(nil), redactors...)
	return func() {
		mu.Lock()
		defer mu.Unlock()
		columns, redactors = cols, reds
	}
}

// AttachmentScanner reads the files lint.scan's scope=attachments lints
// (slice 4 plan, ruling 37): the text attachments, archive members and
// pictures' metadata stored under an older ruleset than rules, outside the
// lock, at most 64 MB of decoded text a call, continued with after. The
// attachment package registers it.
type AttachmentScanner interface {
	Scan(ctx context.Context, q store.Queryer, ws int64, rules *lint.Rules, after string, limit int) (hits []api.LintScanHit, next string, err error)
}

var scanner atomic.Pointer[AttachmentScanner]

// UseScanner registers the attachment scanner; nil removes it.
func UseScanner(s AttachmentScanner) {
	if s == nil {
		scanner.Store(nil)
		return
	}
	scanner.Store(&s)
}

// Scanner returns the registered attachment scanner, or nil.
func Scanner() AttachmentScanner {
	p := scanner.Load()
	if p == nil {
		return nil
	}
	return *p
}
