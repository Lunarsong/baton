package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"baton/spike/internal/canon"
	"baton/spike/internal/guard"
)

// Event is one row of the event table.
type Event struct {
	WS              int64  `json:"-"`
	Seq             int64  `json:"seq"`
	At              int64  `json:"at"`
	ActorPrincipal  string `json:"actor_principal"`
	ActorKind       string `json:"actor_kind"`
	ActorCredential string `json:"actor_credential"`
	ActorMachine    string `json:"actor_machine,omitempty"`
	ActorSession    string `json:"actor_session,omitempty"`
	Type            string `json:"type"`
	ObjectType      string `json:"object_type"`
	ObjectID        string `json:"object_id"`
	VersionAfter    int64  `json:"version_after"`
	TicketIDs       string `json:"-"`
	Payload         string `json:"-"`
	PayloadHash     string `json:"payload_hash"`
	PrevHash        string `json:"prev_hash"`
	Hash            string `json:"hash"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
	// LintRulesetVersion is the lint rule set the event's text passed (E2).
	// The spike has no lint, so it is 0, but it is stored and hashed.
	LintRulesetVersion int64           `json:"lint_ruleset_version"`
	Data               json.RawMessage `json:"data"`
}

// chainHash is SHA-256 over the canonical JSON of the event's metadata, its
// payload hash and the previous event's hash (appendix E7): every column the
// event table stores except the payload itself (covered by payload_hash) and
// the hash. TestChainHashGoldenVector pins the encoding.
func chainHash(e *Event) string {
	var tickets any
	if err := json.Unmarshal([]byte(e.TicketIDs), &tickets); err != nil {
		tickets = e.TicketIDs
	}
	m := map[string]any{
		"workspace_id":         e.WS,
		"seq":                  e.Seq,
		"at":                   e.At,
		"actor":                map[string]any{"principal": e.ActorPrincipal, "kind": e.ActorKind, "credential": e.ActorCredential, "machine": e.ActorMachine, "session": e.ActorSession},
		"type":                 e.Type,
		"object_type":          e.ObjectType,
		"object_id":            e.ObjectID,
		"version_after":        e.VersionAfter,
		"ticket_ids":           tickets,
		"idempotency_key":      e.IdempotencyKey,
		"lint_ruleset_version": e.LintRulesetVersion,
		"payload_hash":         e.PayloadHash,
		"prev_hash":            e.PrevHash,
	}
	if guard.Off("chain_links") {
		delete(m, "payload_hash")
		delete(m, "prev_hash")
	}
	return canon.SHA256(canon.MustMarshal(m))
}

const eventCols = `workspace_id, seq, at, actor_principal, actor_kind, actor_credential, actor_machine, actor_session,
	type, object_type, object_id, version_after, ticket_ids, payload, payload_hash, prev_hash, hash, idempotency_key,
	lint_ruleset_version`

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func scanEvents(rows *sql.Rows) ([]Event, error) {
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.WS, &e.Seq, &e.At, &e.ActorPrincipal, &e.ActorKind, &e.ActorCredential, &e.ActorMachine,
			&e.ActorSession, &e.Type, &e.ObjectType, &e.ObjectID, &e.VersionAfter, &e.TicketIDs, &e.Payload,
			&e.PayloadHash, &e.PrevHash, &e.Hash, &e.IdempotencyKey, &e.LintRulesetVersion); err != nil {
			return nil, err
		}
		e.Data = json.RawMessage(e.Payload)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Page is one page of the feed.
type Page struct {
	Events    []Event `json:"events"`
	NextAfter int64   `json:"next_after"`
	HasMore   bool    `json:"has_more"`
	HeadSeq   int64   `json:"head_seq"`
}

// ReadEvents returns up to limit events with seq > after, in one short read.
// A limit of 0 means the default, 50; the most is 500 (A9).
func (s *Service) ReadEvents(ctx context.Context, ws, after int64, limit int) (*Page, error) {
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 500)
	rows, err := s.db.R.QueryContext(ctx, "SELECT "+eventCols+" FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq LIMIT ?", ws, after, limit+1)
	if err != nil {
		return nil, err
	}
	evs, err := scanEvents(rows)
	if err != nil {
		return nil, err
	}
	p := &Page{NextAfter: after, HeadSeq: s.feed.Head(ws)}
	if len(evs) > limit {
		evs, p.HasMore = evs[:limit], true
	}
	if len(evs) > 0 {
		p.NextAfter = evs[len(evs)-1].Seq
	}
	if guard.Off("feed_head") {
		if len(evs) > 0 && p.NextAfter > p.HeadSeq {
			p.HeadSeq = p.NextAfter
		}
	} else if p.HeadSeq < p.NextAfter {
		// The watermark moves only after COMMIT returns, so it can lag
		// events a reader already has. The stream's head row commits with
		// its events: read it, and never report a head behind the cursor
		// of a legitimate reader.
		var head int64
		if err := s.db.R.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", ws).Scan(&head); err != nil {
			return nil, err
		}
		p.HeadSeq = max(p.HeadSeq, head)
	}
	p.Events = evs
	if p.Events == nil {
		p.Events = []Event{}
	}
	return p, nil
}

// LongPoll returns the next page after the cursor, waiting up to wait for a
// commit. It reads, then sleeps on the in-memory committed-sequence
// watermark, re-checked under its mutex, so a commit between the read and the
// wait is never missed (appendix A9). It checks no credential: the soak's
// in-process followers use it; clients go through ReadFeed.
func (s *Service) LongPoll(ctx context.Context, ws, after int64, wait time.Duration, limit int) (*Page, error) {
	return s.longPoll(ctx, ws, after, wait, limit, nil)
}

// credentialRecheck is how often a waiting long-poll rechecks its session
// even when no identity write wakes it (A3: within 1 s).
const credentialRecheck = time.Second

// longPoll is LongPoll with a credential check (A3): when still is set, it
// runs before every read, so a poll never returns events to a session that
// has ended or a machine that was revoked. The poll also wakes on every
// commit to the instance stream (session ends and revocations commit there)
// and at least once a second, so it is closed with that 401 promptly.
func (s *Service) longPoll(ctx context.Context, ws, after int64, wait time.Duration, limit int, still func() error) (*Page, error) {
	if wait > 600*time.Second {
		wait = 600 * time.Second
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	var tick <-chan time.Time
	if still != nil && guard.Off("feed_auth") {
		still = nil
	}
	if still != nil {
		ticker := time.NewTicker(credentialRecheck)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		var identity <-chan struct{}
		if still != nil {
			// Subscribe before the check: an identity write that commits
			// after it closes this channel.
			identity, _ = s.feed.subscribe(instanceStream)
			if err := still(); err != nil {
				return nil, err
			}
		}
		rctx, cancel := s.readCtx(ctx)
		p, err := s.ReadEvents(rctx, ws, after, limit)
		cancel()
		if err != nil || len(p.Events) > 0 || wait <= 0 {
			return p, err
		}
		if h := s.hooks().FeedAfterRead; h != nil {
			h(ws)
		}
		ch, head := s.feed.subscribe(ws)
		if head > after && !guard.Off("feed_wake") {
			continue // committed after our read: read again
		}
		select {
		case <-ch:
		case <-identity:
		case <-tick:
		case <-timer.C:
			return p, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Verifier checks streams incrementally: gap-free sequence, previous-hash
// links, payload hashes, chain hashes and non-decreasing times.
type Verifier struct {
	last map[int64]Event
}

// NewVerifier starts verification at the beginning of every stream.
func NewVerifier() *Verifier { return &Verifier{last: map[int64]Event{}} }

// Verified returns the last verified sequence of a stream.
func (v *Verifier) Verified(ws int64) int64 { return v.last[ws].Seq }

// Verify checks the events of stream ws that follow the last verified one, up
// to the stream's head. It reads the head first, then the events up to it, so
// it gives the same answer while writers commit: an event and the head that
// names it commit together.
func (v *Verifier) Verify(ctx context.Context, q queryer, ws int64) error {
	prev := v.last[ws]
	var headSeq int64
	var headHash string
	table, key := "workspace", ws
	if ws == instanceStream {
		table, key = "instance", 1
	}
	if err := q.QueryRowContext(ctx, "SELECT event_seq, head_hash FROM "+table+" WHERE id = ?", key).Scan(&headSeq, &headHash); err != nil {
		return err
	}
	if headSeq < prev.Seq {
		return fmt.Errorf("stream %d: head %d is behind verified event %d", ws, headSeq, prev.Seq)
	}
	rows, err := q.QueryContext(ctx, "SELECT "+eventCols+" FROM event WHERE workspace_id = ? AND seq > ? AND seq <= ? ORDER BY seq", ws, prev.Seq, headSeq)
	if err != nil {
		return err
	}
	evs, err := scanEvents(rows)
	if err != nil {
		return err
	}
	for i := range evs {
		e := &evs[i]
		switch {
		case e.Seq != prev.Seq+1:
			return fmt.Errorf("stream %d: gap: seq %d follows %d", ws, e.Seq, prev.Seq)
		case e.PrevHash != prev.Hash:
			return fmt.Errorf("stream %d seq %d: prev_hash does not name the previous event", ws, e.Seq)
		case canon.SHA256([]byte(e.Payload)) != e.PayloadHash:
			return fmt.Errorf("stream %d seq %d: payload does not match payload_hash", ws, e.Seq)
		case chainHash(e) != e.Hash:
			return fmt.Errorf("stream %d seq %d: hash does not match the event", ws, e.Seq)
		case e.At < prev.At:
			return fmt.Errorf("stream %d seq %d: time runs backwards (%d < %d)", ws, e.Seq, e.At, prev.At)
		}
		prev = *e
	}
	if headSeq != prev.Seq || headHash != prev.Hash {
		return fmt.Errorf("stream %d: head (%d, %.8s) does not match the last event (%d, %.8s)", ws, headSeq, headHash, prev.Seq, prev.Hash)
	}
	v.last[ws] = prev
	return nil
}

// readTimeout is the server-side limit on one short read (design 1.3: reads
// use a short transaction per response or feed batch).
const readTimeout = 5 * time.Second

// readCtx returns the context one short read runs on: detached from the
// caller's, so a client that disconnects mid-read cannot interrupt a query
// (pgx would close the connection and the pool reconnect; modernc can return
// a raw SQLITE_INTERRUPT), under a server-side limit. The caller's
// cancellation ends only the long-poll's wait.
func (s *Service) readCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if guard.Off("read_detach") {
		return ctx, func() {}
	}
	return context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
}

// ReadFeed is event.read for a session token: the caller must act in the
// workspace (an unknown workspace and one outside its scope look the same).
func (s *Service) ReadFeed(ctx context.Context, token, wsKey string, after int64, wait time.Duration, limit int) (*Page, error) {
	rctx, cancel := s.readCtx(ctx)
	defer cancel()
	a, err := s.identify(rctx, token)
	if err != nil {
		return nil, err
	}
	switch { // A9: limit defaults to 50, at most 500; wait at most 600 s
	case validID("workspace", wsKey) != nil:
		return nil, validID("workspace", wsKey)
	case after < 0:
		return nil, errValidation("after", "after is a sequence number, 0 or more")
	case limit < 0 || limit > 500:
		return nil, errValidation("limit", "limit is 1 to 500 (0 means the default, 50)")
	case wait < 0 || wait > 600*time.Second:
		return nil, errValidation("wait", "wait is 0 to 600 seconds")
	}
	ws, err := s.wsByKey(rctx, wsKey)
	if err != nil {
		return nil, err
	}
	if _, ok := a.Roles[ws]; !ok {
		return nil, errNotFound("workspace " + wsKey)
	}
	return s.longPoll(ctx, ws, after, wait, limit, func() error {
		rctx, cancel := s.readCtx(ctx)
		defer cancel()
		return s.credentialValid(rctx, a.SessionID)
	})
}

// credentialValid rechecks a session and its machine outside any write
// (A3: every read rechecks the credential).
func (s *Service) credentialValid(ctx context.Context, sessionID string) error {
	var ended, revoked sql.NullInt64
	var expires int64
	err := s.db.R.QueryRowContext(ctx, `SELECT s.ended_at, s.expires_at, m.revoked_at FROM session s
		JOIN machine m ON m.id = s.machine_id WHERE s.id = ?`, sessionID).Scan(&ended, &expires, &revoked)
	if err != nil {
		return err
	}
	return credentialState(sessionID, ended, expires, revoked, s.cfg.Clock.NowMs())
}
