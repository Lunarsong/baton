package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/store"
)

var guardRedactionNamed = guard.Declare("redaction_named",
	"the chain verifier accepts a redacted event that no later redaction.applied event names with its original payload hash")

var guardOutsideChains = guard.Declare("event_outside_chain",
	"the audit passes an event no chain holds: past its stream's head, before the first, or of a workspace that does not exist")

// RedactionApplied is the event that records a redaction (appendix D6). Its
// payload names each event it redacted, in its own stream, as
// {"events":[{"seq":N,"payload_hash":H}, …]}: the redacted event's sequence
// number and its original payload hash, which the event keeps.
const RedactionApplied = "redaction.applied"

// Verifier checks event streams incrementally: gap-free sequence numbers,
// previous-hash links, payload hashes, chain hashes, non-decreasing times,
// and actor columns that agree with the actor JSON (I2, I3, E7). It keeps
// its place per stream, so repeated checks verify only new events.
type Verifier struct {
	last map[int64]store.Event
}

// NewVerifier starts verification at the beginning of every stream.
func NewVerifier() *Verifier { return &Verifier{last: map[int64]store.Event{}} }

// Verified returns the last verified sequence number of a stream.
func (v *Verifier) Verified(stream int64) int64 { return v.last[stream].Seq }

// ChainHash recomputes an event's hash from what it covers.
func ChainHash(e *store.Event) string { return canon.SHA256(canon.MustMarshal(e.HashFields())) }

// Streams lists every stream: the instance stream, then each workspace.
func Streams(ctx context.Context, q store.Queryer) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT id FROM workspace ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{store.InstanceStream}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// VerifyAll verifies every stream.
func (v *Verifier) VerifyAll(ctx context.Context, q store.Queryer) error {
	streams, err := Streams(ctx, q)
	if err != nil {
		return err
	}
	for _, s := range streams {
		if err := v.Verify(ctx, q, s); err != nil {
			return err
		}
	}
	return nil
}

// Verify checks the events of one stream after the last verified one, up to
// the stream's head. It reads the head first, then the events up to it, so
// it gives the same answer while writers commit: an event and the head that
// names it commit together. Reading the events first and the head after
// reports a false break whenever a write commits in between (E7).
func (v *Verifier) Verify(ctx context.Context, q store.Queryer, stream int64) error {
	prev := v.last[stream]
	headSeq, headHash, err := store.StreamHead(ctx, q, stream)
	if err != nil {
		return fmt.Errorf("stream %d: head: %w", stream, err)
	}
	if headSeq < prev.Seq {
		return fmt.Errorf("stream %d: head %d is behind verified event %d", stream, headSeq, prev.Seq)
	}
	rows, err := q.QueryContext(ctx, "SELECT "+store.EventColumns+" FROM event WHERE workspace_id = ? AND seq > ? AND seq <= ? ORDER BY seq",
		stream, prev.Seq, headSeq)
	if err != nil {
		return err
	}
	defer rows.Close()
	// The events are read one at a time, so a stream of any length takes
	// the memory of one. Only an incremental call, whose redactions may
	// name events an earlier call verified, reads the rest whole before it
	// looks one up: a transaction has one connection, which open rows hold.
	var rest []store.Event
	read := func(e *store.Event) (bool, error) {
		if len(rest) > 0 {
			*e, rest = rest[0], rest[1:]
			return true, nil
		}
		if !rows.Next() {
			return false, rows.Err()
		}
		return true, store.ScanEvent(rows, e)
	}
	// Redacted events not yet named by a later redaction.applied event:
	// sequence number to the payload hash the event keeps.
	unnamed := map[int64]string{}
	for {
		e := &store.Event{}
		if ok, err := read(e); err != nil {
			return err
		} else if !ok {
			break
		}
		switch {
		case e.Seq != prev.Seq+1:
			return fmt.Errorf("stream %d: gap: seq %d follows %d", stream, e.Seq, prev.Seq)
		case e.PrevHash != prev.Hash:
			return fmt.Errorf("stream %d seq %d: prev_hash does not name the previous event", stream, e.Seq)
		case e.Redacted == 0 && canon.SHA256([]byte(e.Payload)) != e.PayloadHash:
			return fmt.Errorf("stream %d seq %d: payload does not match payload_hash", stream, e.Seq)
		case ChainHash(e) != e.Hash:
			return fmt.Errorf("stream %d seq %d: hash does not match the event", stream, e.Seq)
		case e.At < prev.At:
			return fmt.Errorf("stream %d seq %d: time runs backwards (%d < %d)", stream, e.Seq, e.At, prev.At)
		}
		if err := actorAgrees(e); err != nil {
			return fmt.Errorf("stream %d seq %d: %w", stream, e.Seq, err)
		}
		if err := redactionMarker(e); err != nil {
			return fmt.Errorf("stream %d seq %d: %w", stream, e.Seq, err)
		}
		if e.Redacted == 1 {
			unnamed[e.Seq] = e.PayloadHash
		}
		if e.Type == RedactionApplied && e.Redacted == 0 {
			if v.last[stream].Seq > 0 && len(rest) == 0 {
				if rest, err = store.ScanEvents(rows); err != nil {
					return err
				}
			}
			if err := nameRedactions(ctx, q, e, unnamed, v.last[stream].Seq); err != nil {
				return fmt.Errorf("stream %d seq %d: %w", stream, e.Seq, err)
			}
		}
		prev = *e
	}
	if len(unnamed) > 0 && !guardRedactionNamed.Off() {
		first := int64(-1)
		for seq := range unnamed {
			if first < 0 || seq < first {
				first = seq
			}
		}
		return fmt.Errorf("stream %d seq %d: redacted, but no later %s event names it with its payload hash (E7)", stream, first, RedactionApplied)
	}
	if headSeq != prev.Seq || headHash != prev.Hash {
		return fmt.Errorf("stream %d: head (%d, %.8s) does not match the last event (%d, %.8s)", stream, headSeq, headHash, prev.Seq, prev.Hash)
	}
	v.last[stream] = prev
	return nil
}

// OutsideChains finds the events Verify never reads: it verifies each
// stream from its first event, seq 1, to its head, so an event past the
// head, one before the first, and one of a workspace that does not exist
// are in no chain. One statement reads the heads and the events, so its
// answer is the same while writers commit, in a transaction or not: an
// event and the head that names it commit together.
func OutsideChains(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT w.id, w.event_seq, COUNT(*), MIN(e.seq) FROM workspace w
			JOIN event e ON e.workspace_id = w.id AND e.seq > w.event_seq GROUP BY w.id, w.event_seq
		UNION ALL SELECT e.workspace_id, i.event_seq, COUNT(*), MIN(e.seq) FROM instance i
			JOIN event e ON e.workspace_id = 0 AND e.seq > i.event_seq WHERE i.id = 1 GROUP BY e.workspace_id, i.event_seq
		UNION ALL SELECT e.workspace_id, -1, COUNT(*), MIN(e.seq) FROM event e WHERE e.seq < 1
			OR e.workspace_id <> 0 AND NOT EXISTS (SELECT 1 FROM workspace w WHERE w.id = e.workspace_id) GROUP BY e.workspace_id
		ORDER BY 1, 2`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var errs []error
	for rows.Next() {
		var stream, head, n, first int64
		if err := rows.Scan(&stream, &head, &n, &first); err != nil {
			return err
		}
		if head < 0 {
			errs = append(errs, fmt.Errorf("stream %d: %d found before its first or of no stream, the lowest seq %d", stream, n, first))
		} else {
			errs = append(errs, fmt.Errorf("stream %d: %d found past its head %d, the lowest seq %d", stream, n, head, first))
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if guardOutsideChains.Off() {
		return nil
	}
	return errors.Join(errs...)
}

// actorAgrees compares an event's four copied actor columns with its actor
// JSON.
func actorAgrees(e *store.Event) error {
	var a struct {
		ID         string `json:"id"`
		Kind       string `json:"kind"`
		Session    string `json:"session"`
		Connection string `json:"connection"`
	}
	if err := json.Unmarshal([]byte(e.Actor), &a); err != nil {
		return fmt.Errorf("actor is not JSON: %w", err)
	}
	switch {
	case a.ID != e.ActorID:
		return fmt.Errorf("actor_id %q, actor JSON %q", e.ActorID, a.ID)
	case a.Kind != e.ActorKind:
		return fmt.Errorf("actor_kind %q, actor JSON %q", e.ActorKind, a.Kind)
	case a.Session != e.ActorSessionID:
		return fmt.Errorf("actor_session_id %q, actor JSON %q", e.ActorSessionID, a.Session)
	case a.Connection != e.ActorConnectionID:
		return fmt.Errorf("actor_connection_id %q, actor JSON %q", e.ActorConnectionID, a.Connection)
	}
	return nil
}

// redactionMarker checks the one column the chain hash leaves out. A
// recorded redaction sets redacted to 1 and replaces the payload with the
// marker, an object of exactly redacted_by, at and reason (appendix D6, H1
// checks 18 and 19), keeping every hash; anything else in redacted, or a
// redacted event without the marker, is tampering.
func redactionMarker(e *store.Event) error {
	switch e.Redacted {
	case 0:
		return nil
	case 1:
		var m map[string]json.RawMessage
		if json.Unmarshal([]byte(e.Payload), &m) == nil && len(m) == 3 && m["redacted_by"] != nil && m["at"] != nil && m["reason"] != nil {
			return nil
		}
		return fmt.Errorf("redacted, but the payload is not the redaction marker")
	}
	return fmt.Errorf("redacted is %d, not 0 or 1", e.Redacted)
}

// nameRedactions takes off unnamed the events a redaction.applied event
// names with their original payload hash. An event at or before verified,
// which an earlier call of Verify checked, is read from the stream. Naming
// an event that is not redacted, or with another hash, is a break.
func nameRedactions(ctx context.Context, q store.Queryer, e *store.Event, unnamed map[int64]string, verified int64) error {
	var p struct {
		Events []struct {
			Seq         int64  `json:"seq"`
			PayloadHash string `json:"payload_hash"`
		} `json:"events"`
	}
	if err := json.Unmarshal([]byte(e.Payload), &p); err != nil {
		return fmt.Errorf("%s payload: %w", RedactionApplied, err)
	}
	for _, r := range p.Events {
		hash, ok := unnamed[r.Seq]
		if !ok && verified > 0 && r.Seq <= verified {
			var redacted int64
			err := q.QueryRowContext(ctx, "SELECT redacted, payload_hash FROM event WHERE workspace_id = ? AND seq = ?", e.WS, r.Seq).
				Scan(&redacted, &hash)
			ok = err == nil && redacted == 1
		}
		if !ok || hash != r.PayloadHash {
			return fmt.Errorf("%s names seq %d, which is not a redacted event before it with that payload hash", RedactionApplied, r.Seq)
		}
		delete(unnamed, r.Seq)
	}
	return nil
}

// actorCopies checks every event's actor columns against its JSON. It reads
// the event's numbers too: SQLite keeps text in a column of numbers, and no
// chain reads an event past its stream's head (OutsideChains finds it).
func actorCopies(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, actor, actor_id, actor_kind, actor_session_id, actor_connection_id,
		at, version_after, lint_ruleset_version, redacted FROM event ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e store.Event
		if err := rows.Scan(&e.WS, &e.Seq, &e.Actor, &e.ActorID, &e.ActorKind, &e.ActorSessionID, &e.ActorConnectionID,
			&e.At, &e.VersionAfter, &e.LintRulesetVersion, &e.Redacted); err != nil {
			return err
		}
		if err := actorAgrees(&e); err != nil {
			return fmt.Errorf("stream %d seq %d: %w", e.WS, e.Seq, err)
		}
	}
	return rows.Err()
}
