package proposal

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// ObjectType names a proposal in events.
const ObjectType = "proposal"

// The events a proposal records (follow-up plan, section 2), each in its
// workspace's stream.
const (
	EventCreated   = "proposal.created"
	EventWithdrawn = "proposal.withdrawn"
	EventDenied    = "proposal.denied"
	EventApproved  = "proposal.approved"
	EventCollected = "proposal.collected"
)

// The stored states. Expired is derived on read from a pending
// proposal's expires_at (nothing was granted, so nothing is swept).
const (
	StatePending   = "pending"
	StateApproved  = "approved"
	StateDenied    = "denied"
	StateWithdrawn = "withdrawn"
	StateExpired   = "expired"
)

// row is a proposal as stored.
type row struct {
	ID         string
	WS         int64
	WSKey      string
	Number     int64
	Operation  string
	ParamsJSON string
	Params     map[string]string
	// Body is the canonical JSON an approval sends, without proposal and
	// idempotency_key; BodyHash the hexadecimal core.ProposalHash.
	Body, BodyHash, Reason string
	State                  string
	ExpiresAt              int64
	ProposedBy             string
	ProposedByKind         string
	ProposedCredential     string
	ProposedSession        string
	ProposedConnection     string
	CreatedSeq             int64
	DecidedBy              string
	DecidedAt              int64
	DecideReason           string
	ResultSeq              int64
	CollectedAt            int64
	Version                int64
	CreatedAt              int64
	UpdatedAt              int64
	// MoveFrom and MoveRoles are a ticket.transition proposal's edge, as
	// proposal.create found it (R251): the state the ticket stood in and
	// the roles its edge to the target named. Outside the hash; "" and none
	// for any other proposal.
	MoveFrom  string
	MoveRoles []string
	// Outcome is what an approval did of what was proposed, as JSON
	// (core.ProposalRef's Outcome); "" for none.
	Outcome string
}

// Key is the proposal's key: its workspace's key, "-P" and its number.
func (r *row) Key() string { return r.WSKey + "-P" + strconv.FormatInt(r.Number, 10) }

// state is the state a reader sees: a pending proposal past its expiry
// reads expired.
func (r *row) state(now int64) string {
	if r.State == StatePending && r.ExpiresAt <= now {
		return StateExpired
	}
	return r.State
}

// open reports whether the proposal may still be approved, denied or
// withdrawn at now.
func (r *row) open(now int64) bool { return r.state(now) == StatePending }

const rowCols = `p.id, p.workspace_id, w.key, p.number, p.operation, p.params, p.body, p.body_hash, p.reason, p.state, p.expires_at,
	p.proposed_by, p.proposed_by_kind, p.proposed_credential, p.proposed_session_id, p.proposed_connection_id, p.created_seq,
	COALESCE(p.decided_by, ''), COALESCE(p.decided_at, 0), COALESCE(p.decide_reason, ''), COALESCE(p.result_seq, 0),
	COALESCE(p.collected_at, 0), p.version, p.created_at, p.updated_at, p.move_from, p.move_roles, p.outcome`

const rowFrom = ` FROM proposal p JOIN workspace w ON w.id = p.workspace_id`

func scanRow(s interface{ Scan(...any) error }) (*row, error) {
	var r row
	var roles string
	if err := s.Scan(&r.ID, &r.WS, &r.WSKey, &r.Number, &r.Operation, &r.ParamsJSON, &r.Body, &r.BodyHash, &r.Reason, &r.State,
		&r.ExpiresAt, &r.ProposedBy, &r.ProposedByKind, &r.ProposedCredential, &r.ProposedSession, &r.ProposedConnection, &r.CreatedSeq,
		&r.DecidedBy, &r.DecidedAt, &r.DecideReason, &r.ResultSeq, &r.CollectedAt, &r.Version, &r.CreatedAt, &r.UpdatedAt,
		&r.MoveFrom, &roles, &r.Outcome); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(roles), &r.MoveRoles); err != nil {
		return nil, fmt.Errorf("proposal %s move_roles: %w", r.ID, err)
	}
	r.Params = map[string]string{}
	if r.ParamsJSON != "" {
		if err := json.Unmarshal([]byte(r.ParamsJSON), &r.Params); err != nil {
			return nil, fmt.Errorf("proposal %s params: %w", r.ID, err)
		}
	}
	return &r, nil
}

// byNumber reads a workspace's proposal by its number; nil when there is
// none.
func byNumber(ctx context.Context, q store.Queryer, ws, number int64) (*row, error) {
	r, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowCols+rowFrom+" WHERE p.workspace_id = ? AND p.number = ?", ws, number))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return r, err
}

// byKey reads a proposal by its key in workspace ws; nil when the key is
// malformed, names another workspace, or names no proposal.
func byKey(ctx context.Context, q store.Queryer, ws int64, wsKey, key string) (*row, error) {
	k, n, ok := core.SplitProposalKey(key)
	if !ok || k != wsKey {
		return nil, nil
	}
	return byNumber(ctx, q, ws, n)
}

// notFound is the 404 of a proposal the caller cannot see, the same as an
// unknown key's (stage 2a's).
func notFound(key string) *problem.Problem { return problem.NotFound("Proposal " + key) }

// handleOf returns an actor's handle, or "" for none.
func handleOf(ctx context.Context, q store.Queryer, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	var h string
	err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h)
	if store.IsNoRows(err) {
		return "", nil
	}
	return h, err
}

// actorByHandle returns an actor's id, kind and operator flag; id
// is "" when there is none.
func actorByHandle(ctx context.Context, q store.Queryer, handle string) (id, kind string, operator bool, err error) {
	var op int64
	err = q.QueryRowContext(ctx, "SELECT id, kind, operator FROM actor WHERE handle = ?", handle).Scan(&id, &kind, &op)
	if store.IsNoRows(err) {
		return "", "", false, nil
	}
	return id, kind, op != 0, err
}

// accessIn returns an actor's access in a workspace, or "" when it is
// no member.
func accessIn(ctx context.Context, q store.Queryer, ws int64, actor string) (string, error) {
	var access string
	err := q.QueryRowContext(ctx, "SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actor).Scan(&access)
	if store.IsNoRows(err) {
		return "", nil
	}
	return access, err
}

// connectionRow is what a proposal reads of a connection.
type connectionRow struct {
	ID, AgentID, HostLabel string
	Workspaces             []int64
	Scopes                 []string
	Version                int64
	Revoked                bool
}

// connectionAt reads the connection a path names, its agent's handle and
// its id: nil when there is none, or when handle is not its agent's.
func connectionAt(ctx context.Context, q store.Queryer, handle, id string) (*connectionRow, error) {
	m, err := connectionByID(ctx, q, id)
	if err != nil || m == nil {
		return nil, err
	}
	h, err := handleOf(ctx, q, m.AgentID)
	if err != nil || h != handle {
		return nil, err
	}
	return m, nil
}

// connectionByID reads a connection; nil when there is none.
func connectionByID(ctx context.Context, q store.Queryer, id string) (*connectionRow, error) {
	var m connectionRow
	var ws, scopes string
	var revoked sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT id, agent_id, host_label, workspaces, scopes, version, revoked_at FROM connection WHERE id = ?", id).
		Scan(&m.ID, &m.AgentID, &m.HostLabel, &ws, &scopes, &m.Version, &revoked)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(ws), &m.Workspaces); err != nil {
		return nil, fmt.Errorf("connection %s workspaces: %w", id, err)
	}
	if err := json.Unmarshal([]byte(scopes), &m.Scopes); err != nil {
		return nil, fmt.Errorf("connection %s scopes: %w", id, err)
	}
	m.Revoked = revoked.Valid
	return &m, nil
}

// workspaceIDs returns the ids of workspace keys; unknown keys are left
// out.
func workspaceIDs(ctx context.Context, q store.Queryer, keys []string) ([]int64, error) {
	out := make([]int64, 0, len(keys))
	for _, k := range keys {
		id, err := core.WorkspaceID(ctx, q, k)
		if store.IsNoRows(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// bodyValue decodes a stored canonical body as a JSON value, numbers kept
// as json.Number, so canon encodes it back byte for byte.
func bodyValue(body string) (any, error) {
	var v any
	d := json.NewDecoder(strings.NewReader(body))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// rawBody is a stored canonical body as it is sent: the bytes themselves.
func rawBody(body string) json.RawMessage { return json.RawMessage(body) }

// payloadBody is a body as an event payload holds it.
func payloadBody(body string) (any, error) {
	v, err := bodyValue(body)
	if err != nil {
		return nil, err
	}
	if _, err := canon.Marshal(v); err != nil {
		return nil, err
	}
	return v, nil
}

// apiRef is the proposal in an acknowledgement.
func (r *row) apiRef() api.ProposalRef { return api.ProposalRef{Key: r.Key(), Version: r.Version} }
