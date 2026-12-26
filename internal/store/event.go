package store

import (
	"context"
	"database/sql"

	"baton/internal/guard"
)

var chainLinks = guard.Declare("chain_links", "the chain hash leaves out payload_hash and prev_hash")

// InstanceStream is the instance's event stream: event.workspace_id 0.
const InstanceStream int64 = 0

// Event is one row of the event table. core appends events (stage 12); the
// feed and the chain checks read them.
type Event struct {
	WS  int64 // workspace_id; 0 is the instance stream
	Seq int64
	At  int64
	// Actor is the actor's whole identity as canonical JSON, as at write
	// time (I4). The four ActorX fields copy values from it.
	Actor             string
	ActorID           string
	ActorKind         string
	ActorSessionID    string
	ActorConnectionID string
	Type              string
	ObjectType        string
	ObjectID          string
	VersionAfter      int64
	TicketIDs         string // canonical JSON list of ticket ids
	Payload           string // canonical JSON
	PayloadHash       string
	PrevHash          string
	Hash              string
	// LintRulesetVersion is the lint rule set the event's text passed.
	LintRulesetVersion int64
	IdempotencyKey     string
	Redacted           int64
}

// EventColumns lists the event table's columns in the order ScanEvent reads
// them.
const EventColumns = `workspace_id, seq, at, actor, actor_id, actor_kind, actor_session_id, actor_connection_id,
	type, object_type, object_id, version_after, ticket_ids, payload, payload_hash, prev_hash, hash,
	lint_ruleset_version, idempotency_key, redacted`

// HashFields returns what the chain hash covers (appendix E7): workspace_id,
// seq, at, every actor column (the actor JSON and its four copies), type,
// object_type, object_id, version_after, ticket_ids, idempotency_key,
// lint_ruleset_version, payload_hash and prev_hash. The hash is the SHA-256
// of their RFC 8785 canonical JSON; the payload is covered through its hash,
// and redacted, which a recorded redaction sets, is left out. Actor and
// ticket_ids are hashed as their stored canonical text, so any change to
// those bytes is caught. TestChainHashGoldenVector pins the encoding.
func (e *Event) HashFields() map[string]any {
	m := map[string]any{
		"workspace_id":         e.WS,
		"seq":                  e.Seq,
		"at":                   e.At,
		"actor":                e.Actor,
		"actor_id":             e.ActorID,
		"actor_kind":           e.ActorKind,
		"actor_session_id":     e.ActorSessionID,
		"actor_connection_id":  e.ActorConnectionID,
		"type":                 e.Type,
		"object_type":          e.ObjectType,
		"object_id":            e.ObjectID,
		"version_after":        e.VersionAfter,
		"ticket_ids":           e.TicketIDs,
		"idempotency_key":      e.IdempotencyKey,
		"lint_ruleset_version": e.LintRulesetVersion,
		"payload_hash":         e.PayloadHash,
		"prev_hash":            e.PrevHash,
	}
	if chainLinks.Off() {
		delete(m, "payload_hash")
		delete(m, "prev_hash")
	}
	return m
}

// ScanEvent reads one row selected with EventColumns.
func ScanEvent(sc interface{ Scan(...any) error }, e *Event) error {
	return sc.Scan(&e.WS, &e.Seq, &e.At, &e.Actor, &e.ActorID, &e.ActorKind, &e.ActorSessionID, &e.ActorConnectionID,
		&e.Type, &e.ObjectType, &e.ObjectID, &e.VersionAfter, &e.TicketIDs, &e.Payload, &e.PayloadHash, &e.PrevHash, &e.Hash,
		&e.LintRulesetVersion, &e.IdempotencyKey, &e.Redacted)
}

// ScanEvents reads every row selected with EventColumns and closes rows.
func ScanEvents(rows *sql.Rows) ([]Event, error) {
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := ScanEvent(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// InsertEvent appends a row. The caller holds the stream's lock.
func InsertEvent(ctx context.Context, q Queryer, e *Event) error {
	_, err := q.ExecContext(ctx, `INSERT INTO event (`+EventColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.WS, e.Seq, e.At, e.Actor, e.ActorID, e.ActorKind, e.ActorSessionID, e.ActorConnectionID,
		e.Type, e.ObjectType, e.ObjectID, e.VersionAfter, e.TicketIDs, e.Payload, e.PayloadHash, e.PrevHash, e.Hash,
		e.LintRulesetVersion, e.IdempotencyKey, e.Redacted)
	return err
}

// StreamHead reads a stream's committed head (event_seq, head_hash) from its
// row: the instance row for stream 0, else the workspace row.
func StreamHead(ctx context.Context, q Queryer, stream int64) (seq int64, hash string, err error) {
	if stream == InstanceStream {
		err = q.QueryRowContext(ctx, "SELECT event_seq, head_hash FROM instance WHERE id = 1").Scan(&seq, &hash)
	} else {
		err = q.QueryRowContext(ctx, "SELECT event_seq, head_hash FROM workspace WHERE id = ?", stream).Scan(&seq, &hash)
	}
	return seq, hash, err
}

// SeqMargin is how far before a time SeqBefore starts to look, in
// milliseconds. An event's time is never before the one its stream holds
// before it (core's setNow), so none is needed for what this server wrote;
// an hour keeps whole a history whose clock was set back by up to that much.
const SeqMargin = 3600 * 1000

var guardSeqMargin = guard.Declare("seq_margin",
	"SeqBefore starts at the time it is given, so an event whose clock stepped back just before it may be left out")

// SeqBefore is a sequence number of stream ws that every event of time at
// or later comes after, 0 when that may be all of them, so that a read of
// what happened since at starts near it: at has no index, and a workspace's
// history grows without end. It searches the primary key by halves, in one
// statement. The caller keeps its own condition on at.
func SeqBefore(ctx context.Context, q Queryer, ws, at int64) (int64, error) {
	if !guardSeqMargin.Off() {
		at -= SeqMargin
	}
	var seq int64
	err := q.QueryRowContext(ctx, `WITH RECURSIVE b (pos, step) AS (SELECT CAST(0 AS BIGINT), CAST(1099511627776 AS BIGINT)
		UNION ALL SELECT CASE WHEN (SELECT v.at FROM event v WHERE v.workspace_id = ? AND v.seq >= b.pos + b.step ORDER BY v.seq LIMIT 1) < ?
			THEN b.pos + b.step ELSE b.pos END, b.step / 2 FROM b WHERE b.step > 0)
		SELECT MAX(pos) FROM b`, ws, at).Scan(&seq)
	return seq, err
}

// Since is a time that several reads start at, with each stream's
// SeqBefore of it, searched for once, by whichever read needs it first.
// One goroutine uses it.
type Since struct {
	At  int64
	seq map[int64]int64
}

// NewSince is the Since of time at.
func NewSince(at int64) *Since { return &Since{At: at, seq: map[int64]int64{}} }

// Seq is SeqBefore of stream ws and s's time.
func (s *Since) Seq(ctx context.Context, q Queryer, ws int64) (int64, error) {
	if seq, ok := s.seq[ws]; ok {
		return seq, nil
	}
	seq, err := SeqBefore(ctx, q, ws, s.At)
	if err == nil {
		s.seq[ws] = seq
	}
	return seq, err
}
