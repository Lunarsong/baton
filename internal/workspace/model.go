package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"baton/internal/canon"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The event types the package records, and the object types they name.
const (
	EventWorkspaceCreated = "workspace.created"
	EventConfigChanged    = "config.changed"
	EventMemberAdded      = "member.added"
	EventMemberUpdated    = "member.updated"
	EventMemberRemoved    = "member.removed"

	// ObjectWorkspace names a workspace by its key, on the instance
	// stream; ObjectConfig names a workspace's config by its key, on the
	// workspace's stream; ObjectMember names a membership by its
	// actor's id, on the workspace's stream.
	ObjectWorkspace = "workspace"
	ObjectConfig    = "config"
	ObjectMember    = "member"
)

// The access levels (design 6): humans are admin, member or viewer; agents
// are agent.
const (
	AccessAdmin  = "admin"
	AccessMember = "member"
	AccessViewer = "viewer"
	AccessAgent  = "agent"
)

// OwnerRole is the role label a workspace's first admin holds (appendix A6).
const OwnerRole = "owner"

// The actor kinds.
const (
	kindHuman = "human"
	kindAgent = "agent"
)

// keyPattern is a workspace key (api.PatternWorkspace), checked again here
// because a system write through ExecuteAs skips the HTTP schema.
var keyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

// wsRow is a workspace row with its config decoded.
type wsRow struct {
	ID            int64
	Key, Name     string
	ConfigJSON    string
	Config        workflow.Config
	ConfigVersion int64
	Version       int64
	EventSeq      int64
	CreatedAt     int64
}

func loadWorkspace(ctx context.Context, q store.Queryer, id int64) (*wsRow, error) {
	w := &wsRow{ID: id}
	err := q.QueryRowContext(ctx, `SELECT key, name, config, config_version, version, event_seq, created_at FROM workspace WHERE id = ?`, id).
		Scan(&w.Key, &w.Name, &w.ConfigJSON, &w.ConfigVersion, &w.Version, &w.EventSeq, &w.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(w.ConfigJSON), &w.Config); err != nil {
		return nil, fmt.Errorf("workspace %s: config: %w", w.Key, err)
	}
	return w, nil
}

// configJSON is a config as stored and as config.changed carries it:
// canonical JSON, with empty lists rather than null.
func configJSON(cfg workflow.Config) (string, error) {
	b, err := canon.Marshal(workflow.Normalise(cfg))
	if err != nil {
		return "", fmt.Errorf("config: %w", err)
	}
	return string(b), nil
}

// actor is an actor row as the member operations need it.
type actor struct {
	ID, Handle, Kind, DisplayName string
	Operator, Disabled            bool
}

// actorByHandle returns the actor with a handle, or nil.
func actorByHandle(ctx context.Context, q store.Queryer, handle string) (*actor, error) {
	p := &actor{}
	var operator int64
	var disabled *int64
	err := q.QueryRowContext(ctx, `SELECT id, handle, kind, display_name, operator, disabled_at FROM actor WHERE handle = ?`, handle).
		Scan(&p.ID, &p.Handle, &p.Kind, &p.DisplayName, &operator, &disabled)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Operator, p.Disabled = operator == 1, disabled != nil
	return p, nil
}

// member is a membership row with its actor.
type member struct {
	WS      int64
	P       actor
	Access  string
	Roles   []string
	Version int64
	// Arcs is a person's stored arcs permission: "" (none), propose or
	// edit (membership.arcs).
	Arcs string
}

// arcsLevel is the arcs permission a member row shows (BAT-D40): an
// admin's is edit, a person's otherwise the stored level, and an
// agent's none, since its level is its connection's.
func arcsLevel(kind, access, stored string) string {
	switch {
	case kind != kindHuman:
		return ""
	case access == AccessAdmin:
		return "edit"
	}
	return stored
}

// loadMember returns the membership of the actor with a handle, or nil
// when the handle names no actor or the actor is not a member.
func loadMember(ctx context.Context, q store.Queryer, ws int64, handle string) (*member, error) {
	m := &member{WS: ws}
	var operator int64
	var disabled *int64
	var roles string
	err := q.QueryRowContext(ctx, `SELECT p.id, p.handle, p.kind, p.display_name, p.operator, p.disabled_at, m.access, m.role_labels, m.version, m.arcs
		FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`, ws, handle).
		Scan(&m.P.ID, &m.P.Handle, &m.P.Kind, &m.P.DisplayName, &operator, &disabled, &m.Access, &roles, &m.Version, &m.Arcs)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.P.Operator, m.P.Disabled = operator == 1, disabled != nil
	if err := json.Unmarshal([]byte(roles), &m.Roles); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	if m.Roles == nil {
		m.Roles = []string{}
	}
	return m, nil
}

// otherHumanAdmins counts the workspace's human admins, other than one
// actor, whose accounts are not disabled: those who could still
// administer it.
func otherHumanAdmins(ctx context.Context, q store.Queryer, ws int64, except string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND m.access = 'admin' AND p.kind = 'human' AND p.disabled_at IS NULL AND p.id <> ?`, ws, except).Scan(&n)
	return n, err
}

// lastMemberEvent returns the version and sequence number of the latest
// event on an actor's membership of a workspace, or zeros. A membership
// added again after a removal continues from that version, so a version
// conflict's events_since never mixes two lives of one membership.
func lastMemberEvent(ctx context.Context, q store.Queryer, ws int64, actorID string) (version, seq int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT version_after, seq FROM event WHERE workspace_id = ? AND object_type = ? AND object_id = ?
		ORDER BY seq DESC LIMIT 1`, ws, ObjectMember, actorID).Scan(&version, &seq)
	if store.IsNoRows(err) {
		return 0, 0, nil
	}
	return version, seq, err
}

// lastEventSeq returns the sequence number of the latest event on an object
// of a workspace's stream, or 0.
func lastEventSeq(ctx context.Context, q store.Queryer, ws int64, objectType, objectID string) (int64, error) {
	var seq int64
	err := q.QueryRowContext(ctx, `SELECT seq FROM event WHERE workspace_id = ? AND object_type = ? AND object_id = ?
		ORDER BY seq DESC LIMIT 1`, ws, objectType, objectID).Scan(&seq)
	if store.IsNoRows(err) {
		return 0, nil
	}
	return seq, err
}

// rolesJSON is a canonical list of role labels.
func rolesJSON(roles []string) string {
	return string(canon.MustMarshal(nonNil(roles)))
}

// normRoles drops blank and repeated labels, keeping the order given.
func normRoles(roles []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, r := range roles {
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
