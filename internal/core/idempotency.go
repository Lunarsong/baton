package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	guardIdemLookup   = guard.Declare("idem_lookup", "skip both idempotency lookups and store keys with ON CONFLICT DO NOTHING")
	guardIdemHash     = guard.Declare("idem_hash", "replay a stored key without comparing the request hash")
	guardIdemReplay   = guard.Declare("idem_replay", "a committed retry is refused as idempotency_key_reused instead of replaying (a mutation)")
	guardIdemRecheck  = guard.Declare("idem_recheck", "skip the second idempotency lookup under the lock")
	guardWithholdSecr = guard.Declare("idem_withhold_secret", "store a response's secrets shown once in its idempotency record")
)

// KeyPattern is what an idempotency key must match (appendix A8).
var KeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// BatchKeyPattern is what a batch's idempotency key must match: a key
// short enough that every item's, the key plus "#" and an index below 50,
// stays within 128 characters (ruling R45).
var BatchKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,125}$`)

// ItemKey is a batch item's own idempotency key: the batch's key, "#" and
// the item's index (ruling R45), so a retried batch replays each item
// already applied and never applies it twice. No key a caller sends
// contains "#", so it never collides with one.
func ItemKey(batchKey string, index int) string {
	return batchKey + registry.BatchItemKeySep + strconv.Itoa(index)
}

// IdemTTL is how long a key lasts (design 4.4).
const IdemTTL = 7 * 24 * time.Hour

type idemRecord struct {
	Op, Target, RequestHash string
	Status                  int
	Body                    string
	Seq                     int64
}

// requestHash is the SHA-256 of the canonical JSON of {operation, path
// parameters, body without the key} (appendix A8), taken after schema
// validation and before server defaults, so the same intent from the CLI and
// from MCP hashes the same.
func requestHash(op string, path map[string]string, body any) (string, error) {
	b, err := canon.Marshal(body)
	if err != nil {
		return "", err
	}
	v, err := canon.Decode(b)
	if err != nil {
		return "", err
	}
	if m, ok := v.(map[string]any); ok {
		delete(m, "idempotency_key")
		v = m
	}
	return canon.Hash(map[string]any{"operation": op, "path": path, "body": v})
}

func lookupIdem(ctx context.Context, q store.Queryer, ws int64, actor, key string, now int64) (*idemRecord, error) {
	var r idemRecord
	err := q.QueryRowContext(ctx, `SELECT op, target, request_hash, response_status, response_body, event_seq FROM idempotency
		WHERE workspace_id = ? AND actor_id = ? AND key = ? AND expires_at > ?`, ws, actor, key, now).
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
// request hash match; otherwise 422 idempotency_key_reused. A response that
// showed a secret once comes back without it, saying which fields were
// withheld and which operation issues a new one (plan section 3).
func replay(r *idemRecord, spec *registry.Spec, target, hash string) (*Reply, error) {
	if guardIdemHash.Off() && guardIdemReplay.Off() {
		panic("idem_hash and idem_replay cannot both be off")
	}
	if guardIdemReplay.Off() || !guardIdemHash.Off() && (r.Op != spec.Name || r.Target != target || r.RequestHash != hash) {
		orig, _ := canon.Decode([]byte(r.Body))
		return nil, problem.IdempotencyKeyReused(r.Op, r.Target, r.Seq, orig)
	}
	v, err := canon.Decode([]byte(r.Body))
	if err != nil {
		return nil, fmt.Errorf("stored response of %s: %w", r.Op, err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return &Reply{Status: 200, Body: []byte(r.Body), Replayed: true}, nil
	}
	m["replayed"] = true
	var withheld []string
	if secrets := registry.SecretPaths(reflectType(spec.Out)); len(secrets) > 0 {
		for _, p := range secrets {
			withheld = append(withheld, p[len(p)-1])
		}
		sort.Strings(withheld)
		m["withheld"] = withheld
		m["fix"] = "The withheld fields were shown once, in the first response; " + spec.Reissue + " issues new ones."
	}
	b, err := canon.Marshal(m)
	if err != nil {
		return nil, err
	}
	return &Reply{Status: 200, Body: b, Replayed: true, Withheld: withheld}, nil
}

// withhold removes the secret fields from a response body before it is
// stored: an idempotency record never holds a secret shown once.
func withhold(body []byte, secrets [][]string) ([]byte, error) {
	if len(secrets) == 0 || guardWithholdSecr.Off() {
		return body, nil
	}
	v, err := canon.Decode(body)
	if err != nil {
		return nil, err
	}
	for _, p := range secrets {
		v = removePath(v, p)
	}
	return canon.Marshal(v)
}

// removePath deletes the member at path; a list on the way applies the rest
// of the path to every element.
func removePath(v any, path []string) any {
	switch x := v.(type) {
	case map[string]any:
		if len(path) == 1 {
			delete(x, path[0])
			return x
		}
		if child, ok := x[path[0]]; ok {
			x[path[0]] = removePath(child, path[1:])
		}
		return x
	case []any:
		for i := range x {
			x[i] = removePath(x[i], path)
		}
		return x
	}
	return v
}

// putIdem stores the key with the response, in the command's transaction.
func (w *wtx) putIdem(ws int64, actor, key, op, target, hash string, status int, body []byte, seq int64) error {
	if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM idempotency WHERE workspace_id = ? AND actor_id = ? AND key = ? AND expires_at <= ?",
		ws, actor, key, w.now); err != nil {
		return err
	}
	conflict := ""
	if guardIdemLookup.Off() {
		conflict = " ON CONFLICT (workspace_id, actor_id, key) DO NOTHING"
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO idempotency (workspace_id, actor_id, key, op, target, request_hash,
		response_status, response_body, event_seq, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`+conflict,
		ws, actor, key, op, target, hash, status, string(body), seq, w.now+IdemTTL.Milliseconds())
	return err
}
