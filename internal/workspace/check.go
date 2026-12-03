package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The check groups (apitest.SkipForNew names them: a world built by
// inserting rows has no events for its workspaces and memberships).
const (
	GroupConfig = "config"
	GroupMember = "member"
)

// Checks returns the workspace, config and member rows-against-events
// checks (plan section 12): every workspace has its workspace.created;
// replaying each workspace's config.changed events rebuilds its config and
// config_version, and the stored config validates; replaying the member
// events rebuilds every membership.
func Checks() []check.Check {
	return []check.Check{
		{Name: "a workspace without exactly one workspace.created", Group: GroupConfig,
			Run: func(ctx context.Context, q store.Queryer) error { return checkCreated(ctx, q, nil) }},
		{Name: "a workspace config that its config.changed events do not rebuild, or that does not validate", Group: GroupConfig,
			Run: func(ctx context.Context, q store.Queryer) error { return replayConfigs(ctx, q, nil) }},
		{Name: "a membership that its member events do not rebuild", Group: GroupMember,
			Run: func(ctx context.Context, q store.Queryer) error { return replayMembers(ctx, q, nil) }},
		{Name: "a ticket in a state its workspace's config does not have (ticket_state_known)", Group: GroupConfig,
			Run: ticketStatesKnown},
		{Name: "a ticket.state_remapped that does not follow a config.changed of its config_version in the same command", Group: GroupConfig,
			Run: remapsFollowChanges},
	}
}

// keepFunc limits a check to some workspaces (nil: all), so that a test in a
// world whose other workspaces were inserted directly can check its own.
type keepFunc func(ws int64) bool

func (k keepFunc) keep(ws int64) bool { return k == nil || k(ws) }

// problems collects at most 20 violations.
type problems struct{ errs []error }

func (p *problems) add(format string, args ...any) {
	if len(p.errs) < 20 {
		p.errs = append(p.errs, fmt.Errorf(format, args...))
	}
}

func (p *problems) err() error { return errors.Join(p.errs...) }

// checkCreated: each workspace has exactly one workspace.created on the
// instance stream, naming its key and name.
func checkCreated(ctx context.Context, q store.Queryer, keep keepFunc) error {
	created := map[string][]WorkspaceCreated{}
	rows, err := q.QueryContext(ctx, "SELECT object_id, payload FROM event WHERE workspace_id = 0 AND type = ? ORDER BY seq", EventWorkspaceCreated)
	if err != nil {
		return err
	}
	var bad problems
	for rows.Next() {
		var key, payload string
		if err := rows.Scan(&key, &payload); err != nil {
			rows.Close()
			return err
		}
		var p WorkspaceCreated
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad.add("workspace.created for %s: %v", key, err)
			continue
		}
		created[key] = append(created[key], p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ws, err := q.QueryContext(ctx, "SELECT id, key, name FROM workspace ORDER BY id")
	if err != nil {
		return err
	}
	defer ws.Close()
	for ws.Next() {
		var id int64
		var key, name string
		if err := ws.Scan(&id, &key, &name); err != nil {
			return err
		}
		if !keep.keep(id) {
			continue
		}
		evs := created[key]
		switch {
		case len(evs) != 1:
			bad.add("workspace %s has %d workspace.created events, want 1", key, len(evs))
		case evs[0].Key != key || evs[0].Name != name:
			bad.add("workspace %s (%q): workspace.created names %s (%q)", key, name, evs[0].Key, evs[0].Name)
		}
	}
	if err := ws.Err(); err != nil {
		return err
	}
	return bad.err()
}

// replayConfigs: each workspace's config.changed events, in sequence order,
// carry config versions 1, 2, 3 and so on; the last one's config is the
// stored config, byte for byte, at the stored config_version; and the
// stored config validates.
func replayConfigs(ctx context.Context, q store.Queryer, keep keepFunc) error {
	type last struct {
		version int64
		config  string
		events  int
	}
	seen := map[int64]*last{}
	var bad problems
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, object_id, version_after, payload FROM event
		WHERE object_type = ? AND type = ? ORDER BY workspace_id, seq`, ObjectConfig, EventConfigChanged)
	if err != nil {
		return err
	}
	keys := map[int64]string{}
	for rows.Next() {
		var ws, seq, version int64
		var key, payload string
		if err := rows.Scan(&ws, &seq, &key, &version, &payload); err != nil {
			rows.Close()
			return err
		}
		if !keep.keep(ws) {
			continue
		}
		l := seen[ws]
		if l == nil {
			l = &last{}
			seen[ws] = l
		}
		keys[ws] = key
		if version != l.version+1 {
			bad.add("workspace %d: config.changed at seq %d has version %d after %d", ws, seq, version, l.version)
		}
		doc, err := canon.Decode([]byte(payload))
		m, _ := doc.(map[string]any)
		if err != nil || m == nil {
			bad.add("workspace %d: config.changed at seq %d: payload is not an object", ws, seq)
			continue
		}
		if n, _ := m["config_version"].(json.Number); n.String() != fmt.Sprint(version) {
			bad.add("workspace %d: config.changed at seq %d says config_version %v, version_after %d", ws, seq, m["config_version"], version)
		}
		cfg, err := canon.Marshal(m["config"])
		if err != nil {
			bad.add("workspace %d: config.changed at seq %d: config: %v", ws, seq, err)
			continue
		}
		l.version, l.config = version, string(cfg)
		l.events++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ws, err := q.QueryContext(ctx, "SELECT id, key, config, config_version FROM workspace ORDER BY id")
	if err != nil {
		return err
	}
	defer ws.Close()
	for ws.Next() {
		var id, version int64
		var key, config string
		if err := ws.Scan(&id, &key, &config, &version); err != nil {
			return err
		}
		if !keep.keep(id) {
			continue
		}
		l := seen[id]
		delete(seen, id)
		switch {
		case l == nil:
			bad.add("workspace %s has no config.changed event", key)
		case keys[id] != key:
			bad.add("workspace %s: its config.changed events name %s", key, keys[id])
		case l.version != version:
			bad.add("workspace %s is at config_version %d; its events rebuild %d", key, version, l.version)
		case l.config != config:
			bad.add("workspace %s: the stored config differs from its last config.changed", key)
		}
		var cfg workflow.Config
		if err := json.Unmarshal([]byte(config), &cfg); err != nil {
			bad.add("workspace %s: the stored config does not decode: %v", key, err)
		} else if vs := workflow.Validate(cfg); len(vs) > 0 {
			fix := ""
			if vs[0].Code == problem.CodeApprovalNoExit {
				fix = " (approval_no_exit). Fix: " + NoExitFix
			}
			bad.add("workspace %s: the stored config does not validate: %s %s%s", key, vs[0].Field, vs[0].Detail, fix)
		}
	}
	if err := ws.Err(); err != nil {
		return err
	}
	for id := range seen {
		bad.add("config.changed events name workspace %d, which has no row", id)
	}
	return bad.err()
}

// memberKey names a membership.
type memberKey struct {
	ws    int64
	actor string
}

// memberWant is a membership as its events rebuild it.
type memberWant struct {
	access  string
	roles   string // canonical JSON
	version int64
	live    bool
}

// replayMembers: replaying every workspace's member events in sequence
// order rebuilds each membership row exactly (access, role labels,
// version), and leaves no row its events removed or never added. Versions
// rise by one with each event, also across a removal and a later add.
func replayMembers(ctx context.Context, q store.Queryer, keep keepFunc) error {
	want := map[memberKey]*memberWant{}
	var bad problems
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, type, object_id, version_after, payload FROM event
		WHERE object_type = ? ORDER BY workspace_id, seq`, ObjectMember)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, version int64
		var typ, id, payload string
		if err := rows.Scan(&ws, &seq, &typ, &id, &version, &payload); err != nil {
			rows.Close()
			return err
		}
		if !keep.keep(ws) {
			continue
		}
		k := memberKey{ws, id}
		w := want[k]
		if w == nil {
			w = &memberWant{}
			want[k] = w
		}
		at := fmt.Sprintf("workspace %d, %s at seq %d (member %s)", ws, typ, seq, id)
		if version != w.version+1 {
			bad.add("%s: version %d after %d", at, version, w.version)
		}
		var p struct {
			Member string   `json:"member"`
			Access string   `json:"access"`
			Roles  []string `json:"roles"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad.add("%s: %v", at, err)
			continue
		}
		if p.Member != id {
			bad.add("%s: the payload names member %s", at, p.Member)
		}
		switch typ {
		case EventMemberAdded:
			if w.live {
				bad.add("%s: added while already a member", at)
			}
			w.access, w.roles, w.live = p.Access, rolesJSON(p.Roles), true
		case EventMemberUpdated:
			if !w.live {
				bad.add("%s: updated while not a member", at)
			}
			w.access, w.roles = p.Access, rolesJSON(p.Roles)
		case EventMemberRemoved:
			if !w.live {
				bad.add("%s: removed while not a member", at)
			}
			w.live = false
		default:
			bad.add("%s: unknown member event", at)
		}
		w.version = version
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ms, err := q.QueryContext(ctx, "SELECT workspace_id, actor_id, access, role_labels, version FROM membership")
	if err != nil {
		return err
	}
	defer ms.Close()
	for ms.Next() {
		var k memberKey
		var access, roles string
		var version int64
		if err := ms.Scan(&k.ws, &k.actor, &access, &roles, &version); err != nil {
			return err
		}
		if !keep.keep(k.ws) {
			continue
		}
		w := want[k]
		delete(want, k)
		var list []string
		if err := json.Unmarshal([]byte(roles), &list); err != nil {
			bad.add("membership %d/%s: role_labels: %v", k.ws, k.actor, err)
			continue
		}
		got := memberWant{access: access, roles: rolesJSON(list), version: version, live: true}
		switch {
		case w == nil:
			bad.add("membership %d/%s has no member events", k.ws, k.actor)
		case *w != got:
			bad.add("membership %d/%s is %+v; its events rebuild %+v", k.ws, k.actor, got, *w)
		}
	}
	if err := ms.Err(); err != nil {
		return err
	}
	var left []string
	for k, w := range want {
		if w.live {
			left = append(left, fmt.Sprintf("%d/%s", k.ws, k.actor))
		}
	}
	sort.Strings(left)
	for _, k := range left {
		bad.add("membership %s: its events leave it a member, but it has no row", k)
	}
	return bad.err()
}
