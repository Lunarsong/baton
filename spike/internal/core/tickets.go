package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"baton/spike/internal/canon"
	"baton/spike/internal/guard"
)

// ---- Idempotency (design 4.4, appendix A8) ----

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

const idemTTL = 7 * 24 * time.Hour

type idemRecord struct {
	Op, Target, RequestHash string
	Status                  int
	Body                    string
	Seq                     int64
}

// requestHash is SHA-256 of the canonical JSON of {operation, path
// parameters, body without the key} (A8).
func requestHash(op string, target map[string]any, body map[string]any) (string, error) {
	b := map[string]any{}
	for k, v := range body {
		if k != "idempotency_key" {
			b[k] = v
		}
	}
	return canon.Hash(map[string]any{"operation": op, "path": target, "body": b})
}

func lookupIdem(ctx context.Context, q queryer, ws int64, principal, key string, now int64) (*idemRecord, error) {
	var r idemRecord
	err := q.QueryRowContext(ctx, `SELECT op, target, request_hash, response_status, response_body, event_seq FROM idempotency
		WHERE workspace_id = ? AND principal_id = ? AND key = ? AND expires_at > ?`, ws, principal, key, now).
		Scan(&r.Op, &r.Target, &r.RequestHash, &r.Status, &r.Body, &r.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// replay answers a key already committed: the original response, marked
// "replayed": true as appendix F7 shows, when the operation, target and
// request hash match; otherwise 422.
func replay(r *idemRecord, op, target, hash string) (json.RawMessage, error) {
	if guard.Off("idem_hash") && guard.Off("idem_replay") {
		panic("idem_hash and idem_replay cannot both be off")
	}
	if guard.Off("idem_replay") || !guard.Off("idem_hash") && (r.Op != op || r.Target != target || r.RequestHash != hash) {
		var orig map[string]any
		_ = json.Unmarshal([]byte(r.Body), &orig)
		return nil, problem(422, "idempotency_key_reused",
			fmt.Sprintf("This key was used for %s on %s with a different request (event %d).", r.Op, r.Target, r.Seq),
			"Use a new key for a new request, or resend the original request to get its result.",
			map[string]any{"original": map[string]any{"op": r.Op, "target": r.Target, "result": orig, "event_seq": r.Seq}})
	}
	return markReplayed(r.Body), nil
}

// markReplayed adds "replayed": true to a stored JSON object response.
func markReplayed(body string) json.RawMessage {
	b := strings.TrimSpace(body)
	if !strings.HasSuffix(b, "}") {
		return json.RawMessage(body)
	}
	if strings.TrimSpace(b[:len(b)-1]) == "{" {
		return json.RawMessage(`{"replayed":true}`)
	}
	return json.RawMessage(b[:len(b)-1] + `,"replayed":true}`)
}

// putIdem stores the key with the response, in the command's transaction.
func (w *wtx) putIdem(ws int64, principal, key, op, target, hash string, status int, body []byte, seq int64) error {
	if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM idempotency WHERE workspace_id = ? AND principal_id = ? AND key = ? AND expires_at <= ?",
		ws, principal, key, w.now); err != nil {
		return err
	}
	conflict := ""
	if guard.Off("idem_lookup") {
		conflict = " ON CONFLICT (workspace_id, principal_id, key) DO NOTHING"
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO idempotency (workspace_id, principal_id, key, op, target, request_hash,
		response_status, response_body, event_seq, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`+conflict,
		ws, principal, key, op, target, hash, status, string(body), seq, w.now+idemTTL.Milliseconds())
	return err
}

// Reply is a write's response: status, body, and whether it was replayed.
type Reply struct {
	Status   int             `json:"-"`
	Replayed bool            `json:"-"`
	Body     json.RawMessage `json:"-"`
}

// Decode unmarshals the body into v.
func (r *Reply) Decode(v any) error { return json.Unmarshal(r.Body, v) }

// idempotent runs a keyed command (design 1.1, steps 3, 5, 6, 12): a
// committed retry replays before the lock; under the lock an in-flight
// duplicate that waited replays too; otherwise apply runs and the key is
// stored with its response in the same transaction.
func (s *Service) idempotent(ctx context.Context, a *Actor, ws int64, op string, target map[string]any, body map[string]any,
	key string, apply func(w *wtx) (status int, resp map[string]any, seq int64, err error)) (*Reply, error) {
	if key != "" && !keyPattern.MatchString(key) {
		return nil, errValidation("idempotency_key", "an idempotency_key matches ^[A-Za-z0-9._:-]{1,128}$")
	}
	tgt := string(canon.MustMarshal(target))
	hash, err := requestHash(op, target, body)
	if err != nil {
		return nil, errValidation("body", err.Error())
	}
	if key != "" && !guard.Off("idem_lookup") {
		r, err := lookupIdem(ctx, s.db.R, ws, a.PrincipalID, key, s.cfg.Clock.NowMs())
		if err != nil {
			return nil, err
		}
		if r != nil {
			b, err := replay(r, op, tgt, hash)
			if err != nil {
				return nil, err
			}
			return &Reply{Status: 200, Replayed: true, Body: b}, nil
		}
	}
	w, err := s.begin(ctx, op, false, ws)
	if err != nil {
		return nil, err
	}
	defer w.rollback()
	if err := w.recheck(a); err != nil {
		return nil, err
	}
	if key != "" && !guard.Off("idem_lookup") && !guard.Off("idem_recheck") {
		r, err := lookupIdem(ctx, w.tx, ws, a.PrincipalID, key, w.now)
		if err != nil {
			return nil, err
		}
		if r != nil {
			b, err := replay(r, op, tgt, hash)
			if err != nil {
				return nil, err
			}
			return &Reply{Status: 200, Replayed: true, Body: b}, nil
		}
	}
	status, resp, seq, err := apply(w)
	if err != nil {
		return nil, err
	}
	b, err := canon.Marshal(resp)
	if err != nil {
		return nil, err
	}
	if key != "" {
		if err := w.putIdem(ws, a.PrincipalID, key, op, tgt, hash, status, b, seq); err != nil {
			return nil, err
		}
	}
	if err := w.commit(); err != nil {
		return nil, err
	}
	return &Reply{Status: status, Body: b}, nil
}

// ---- ticket.create ----

// CreateTicketIn is ticket.create's input.
type CreateTicketIn struct {
	Title          string `json:"title"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

// TicketCreated is ticket.create's response body.
type TicketCreated struct {
	Ticket struct {
		ID      string `json:"id"`
		Key     string `json:"key"`
		Version int64  `json:"version"`
	} `json:"ticket"`
	Summary struct {
		Version int64 `json:"version"`
	} `json:"summary"`
	EventSeq int64 `json:"event_seq"`
}

// CreateTicket creates a ticket with an empty summary. Agents must send an
// idempotency key (A8).
func (s *Service) CreateTicket(ctx context.Context, token, wsKey string, in CreateTicketIn) (*Reply, error) {
	var out *Reply
	err := s.execute(ctx, "ticket.create", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		if err := validID("workspace", wsKey); err != nil {
			return err
		}
		if err := validText("title", in.Title, 1, 200); err != nil {
			return err
		}
		if in.IdempotencyKey == "" && a.Kind == "agent" {
			return errIdemRequired()
		}
		ws, err := s.wsByKey(ctx, wsKey)
		if err != nil {
			return err
		}
		if _, ok := a.Roles[ws]; !ok {
			return errNotFound("workspace " + wsKey)
		}
		body := map[string]any{"title": in.Title, "idempotency_key": in.IdempotencyKey}
		out, err = s.idempotent(ctx, a, ws, "ticket.create", map[string]any{"ws": wsKey}, body, in.IdempotencyKey,
			func(w *wtx) (int, map[string]any, int64, error) {
				var no int64
				if err := w.tx.QueryRowContext(ctx, "UPDATE workspace SET next_ticket_no = next_ticket_no + 1 WHERE id = ? RETURNING next_ticket_no - 1", ws).Scan(&no); err != nil {
					return 0, nil, 0, err
				}
				id := newID("t")
				key := wsKey + "-" + strconv.FormatInt(no, 10)
				if _, err := w.tx.ExecContext(ctx, "INSERT INTO ticket (id, workspace_id, number, title, state, version, created_at) VALUES (?, ?, ?, ?, 'ready', 1, ?)",
					id, ws, no, in.Title, w.now); err != nil {
					return 0, nil, 0, err
				}
				if _, err := w.tx.ExecContext(ctx, "INSERT INTO summary (ticket_id, workspace_id, status, version, updated_at) VALUES (?, ?, '', 1, ?)",
					id, ws, w.now); err != nil {
					return 0, nil, 0, err
				}
				seq, err := w.appendEvent(ws, EventIn{Actor: *a, Type: "ticket.created", ObjectType: "ticket", ObjectID: id, VersionAfter: 1,
					TicketIDs: []string{id}, IdempotencyKey: in.IdempotencyKey,
					Payload: map[string]any{"ticket": id, "key": key, "title": in.Title}})
				if err != nil {
					return 0, nil, 0, err
				}
				return 201, map[string]any{"ticket": map[string]any{"id": id, "key": key, "version": int64(1)},
					"summary": map[string]any{"version": int64(1)}, "event_seq": seq}, seq, nil
			})
		return err
	})
	return out, err
}

// ---- summary.update ----

// SummaryUpdateIn is summary.update's input.
type SummaryUpdateIn struct {
	ExpectedVersion *int64 `json:"expected_version"`
	Status          string `json:"status"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

// UpdateSummary is the versioned update of design 4.3: it applies only to the
// version read (I10). A stale version gets 409 version_conflict with the
// current summary and up to 10 events since.
func (s *Service) UpdateSummary(ctx context.Context, token, ticketID string, in SummaryUpdateIn) (*Reply, error) {
	var out *Reply
	err := s.execute(ctx, "summary.update", func(ctx context.Context) error {
		a, err := s.identify(ctx, token)
		if err != nil {
			return err
		}
		if in.ExpectedVersion == nil {
			return errVersionRequired()
		}
		if err := validID("ticket", ticketID); err != nil {
			return err
		}
		if err := validText("status", in.Status, 0, 600); err != nil {
			return err
		}
		ws, err := s.ticketWS(ctx, a, ticketID)
		if err != nil {
			return err
		}
		expected := *in.ExpectedVersion
		body := map[string]any{"expected_version": expected, "status": in.Status, "idempotency_key": in.IdempotencyKey}
		out, err = s.idempotent(ctx, a, ws, "summary.update", map[string]any{"ticket": ticketID}, body, in.IdempotencyKey,
			func(w *wtx) (int, map[string]any, int64, error) {
				q := "UPDATE summary SET status = ?, version = version + 1, updated_at = ? WHERE ticket_id = ? AND workspace_id = ?"
				args := []any{in.Status, w.now, ticketID, ws}
				if !guard.Off("row_version") {
					q += " AND version = ?"
					args = append(args, expected)
				}
				var version int64
				err := w.tx.QueryRowContext(ctx, q+" RETURNING version", args...).Scan(&version)
				if errors.Is(err, sql.ErrNoRows) {
					return 0, nil, 0, w.versionConflict(a, ws, ticketID, expected, in.Status)
				}
				if err != nil {
					return 0, nil, 0, err
				}
				seq, err := w.appendEvent(ws, EventIn{Actor: *a, Type: "summary.updated", ObjectType: "summary", ObjectID: ticketID,
					VersionAfter: version, TicketIDs: []string{ticketID}, IdempotencyKey: in.IdempotencyKey,
					Payload: map[string]any{"ticket": ticketID, "status": in.Status, "version_before": expected}})
				if err != nil {
					return 0, nil, 0, err
				}
				return 200, map[string]any{"summary": map[string]any{"version": version}, "event_seq": seq}, seq, nil
			})
		return err
	})
	return out, err
}

// versionConflict builds the 409 of design 4.3: the current summary and up
// to 10 events since the version sent. Events by the caller's principal are
// marked "yours" (appendix B), the scope idempotency keys use, so a new
// session sees its predecessor's writes as its own. When the first change
// since that version is the caller's principal writing this same status, the
// caller's earlier request committed before its response was lost, and the
// fix says so (F6); a sibling session's different change still gets "merge".
func (w *wtx) versionConflict(a *Actor, ws int64, ticketID string, expected int64, sent string) error {
	var version int64
	var status string
	if err := w.tx.QueryRowContext(w.ctx, "SELECT version, status FROM summary WHERE ticket_id = ?", ticketID).Scan(&version, &status); err != nil {
		return err
	}
	rows, err := w.tx.QueryContext(w.ctx, `SELECT seq, type, actor_principal, version_after, payload FROM event
		WHERE workspace_id = ? AND object_type = 'summary' AND object_id = ? AND version_after > ? ORDER BY seq LIMIT 10`, ws, ticketID, expected)
	if err != nil {
		return err
	}
	defer rows.Close()
	since := []map[string]any{}
	fix := fmt.Sprintf("Merge your change into 'current' and resend with expected_version %d.", version)
	for rows.Next() {
		var seq, after int64
		var typ, by, payload string
		if err := rows.Scan(&seq, &typ, &by, &after, &payload); err != nil {
			return err
		}
		ev := map[string]any{"seq": seq, "type": typ, "by": by}
		if by == a.PrincipalID {
			ev["yours"] = true
			var p struct {
				Status string `json:"status"`
			}
			if after == expected+1 && typ == "summary.updated" && json.Unmarshal([]byte(payload), &p) == nil && p.Status == sent {
				fix = fmt.Sprintf("Your earlier request committed at seq %d; nothing to resend.", seq)
			}
		}
		since = append(since, ev)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return problem(409, "version_conflict", fmt.Sprintf("The summary of %s is at version %d; you sent %d.", ticketID, version, expected),
		fix, map[string]any{"current": map[string]any{"version": version, "status": status}, "events_since": since, "resolution": "merge"})
}

// ---- Reads ----

// Summary reads a ticket's summary version and status.
func (s *Service) Summary(ctx context.Context, ticketID string) (version int64, status string, err error) {
	err = s.db.R.QueryRowContext(ctx, "SELECT version, status FROM summary WHERE ticket_id = ?", ticketID).Scan(&version, &status)
	return
}
