package core

import (
	"context"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"baton/internal/clock"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/watermark"
)

// Engine runs commands over one database.
type Engine struct {
	cfg Config
	st  *store.Store
	reg *registry.Registry
	hub *watermark.Hub
	id  Identifier
	sec SecEvents
	// Stats counts what the tests and the soak check.
	Stats *Stats

	shapes sync.Map // reflect.Type -> *registry.Shape

	long *longReads // the long reads' turns
}

// New builds the engine and loads every stream's committed head into the
// watermark. id may be nil until the auth package provides one: then every
// call that needs a credential gets 401. sec may be nil: then security
// events are kept in memory. When ctx ends, the server stops: the long
// reads end with it (longread.go).
func New(ctx context.Context, st *store.Store, reg *registry.Registry, hub *watermark.Hub, id Identifier, sec SecEvents, cfg Config) (*Engine, error) {
	cfg.defaults()
	if sec == nil {
		sec = NewMemSecEvents()
	}
	e := &Engine{cfg: cfg, st: st, reg: reg, hub: hub, id: id, sec: sec, Stats: &Stats{}, long: newLongReads(ctx, st)}
	if err := e.LoadHeads(ctx); err != nil {
		return nil, err
	}
	return e, nil
}

// LoadHeads raises the watermark to every stream's committed head.
func (e *Engine) LoadHeads(ctx context.Context) error {
	rows, err := e.st.R.QueryContext(ctx, "SELECT 0, event_seq FROM instance WHERE id = 1 UNION ALL SELECT id, event_seq FROM workspace")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, seq int64
		if err := rows.Scan(&id, &seq); err != nil {
			return err
		}
		e.hub.Advance(id, seq)
	}
	return rows.Err()
}

// Store returns the database.
func (e *Engine) Store() *store.Store { return e.st }

// Registry returns the operation registry.
func (e *Engine) Registry() *registry.Registry { return e.reg }

// Hub returns the watermark hub.
func (e *Engine) Hub() *watermark.Hub { return e.hub }

// Clock returns the clock commands read.
func (e *Engine) Clock() clock.Clock { return e.cfg.Clock }

// Config returns the engine's settings.
func (e *Engine) Config() Config { return e.cfg }

// SecEvents returns where security events go.
func (e *Engine) SecEvents() SecEvents { return e.sec }

func (e *Engine) hook(f func(string), op string) {
	if f != nil {
		f(op)
	}
}

func (e *Engine) hooks() *Hooks {
	if e.cfg.Hooks == nil {
		return &Hooks{}
	}
	return e.cfg.Hooks
}

// log is the server's log, or slog's default when none was wired.
func (e *Engine) log() *slog.Logger {
	if e.cfg.Logger == nil {
		return slog.Default()
	}
	return e.cfg.Logger
}

func (e *Engine) shape(t reflect.Type) (*registry.Shape, error) {
	if s, ok := e.shapes.Load(t); ok {
		return s.(*registry.Shape), nil
	}
	s, err := registry.InputShape(t)
	if err != nil {
		return nil, err
	}
	e.shapes.Store(t, s)
	return s, nil
}

func reflectType(v any) reflect.Type { return reflect.TypeOf(v) }

// SplitTicketKey splits a ticket key such as PA-7 into its workspace key and
// number.
func SplitTicketKey(key string) (ws string, number int64, ok bool) {
	i := strings.LastIndexByte(key, '-')
	if i <= 0 || i == len(key)-1 {
		return "", 0, false
	}
	n, err := strconv.ParseInt(key[i+1:], 10, 64)
	if err != nil || n <= 0 || key[i+1] == '0' || key[i+1] == '+' {
		return "", 0, false
	}
	return key[:i], n, true
}

// SplitDecisionKey splits a decision key such as PA-D7 into its workspace
// key and number (slice 2b plan, ruling R40). A key matches
// ^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$, which no ticket key matches, so
// the two never collide; anything else is not a decision key.
func SplitDecisionKey(key string) (ws string, number int64, ok bool) {
	return splitLetterKey(key, 'D')
}

// SplitProposalKey splits a proposal key such as PA-P7 into its workspace
// key and number (follow-up plan, section 2). A key matches
// ^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$, which no ticket or decision key
// matches; anything else is not a proposal key.
func SplitProposalKey(key string) (ws string, number int64, ok bool) {
	return splitLetterKey(key, 'P')
}

// splitLetterKey splits a key made of a workspace key, "-", the letter and
// a number without a leading zero, at most 18 digits.
func splitLetterKey(key string, letter byte) (ws string, number int64, ok bool) {
	i := strings.IndexByte(key, '-')
	if i < 2 || i > 10 || len(key) < i+2 || key[i+1] != letter {
		return "", 0, false
	}
	for j := 0; j < i; j++ {
		c := key[j]
		switch {
		case c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9' && j > 0:
		default:
			return "", 0, false
		}
	}
	digits := key[i+2:]
	if len(digits) == 0 || len(digits) > 18 || digits[0] == '0' {
		return "", 0, false
	}
	var n int64
	for j := 0; j < len(digits); j++ {
		c := digits[j]
		if c < '0' || c > '9' {
			return "", 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return key[:i], n, true
}

// WorkspaceID returns a workspace's id by its key. An unknown key is
// store.IsNoRows.
func WorkspaceID(ctx context.Context, q store.Queryer, key string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = ?", key).Scan(&id)
	return id, err
}
