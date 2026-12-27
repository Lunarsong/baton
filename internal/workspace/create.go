package workspace

import (
	"baton/internal/lint"
	"fmt"
	"strings"
	"unicode"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// createTarget is what workspace.create's phases share.
type createTarget struct {
	admin    *actor
	keyTaken bool
}

// createHandler is workspace.create: an operator creates a workspace with
// the Basic config and names its first admin, a human who holds role owner
// (appendix A6). It locks the instance stream (the spec's), records
// workspace.created there, then locks the new workspace's stream and
// records config.changed and member.added on it.
//
// The system may create a workspace without an admin: the first-start seed
// does, and setup.complete later makes the first operator its admin.
func createHandler() core.Write[api.WorkspaceCreateIn, createTarget, api.WorkspaceCreateOut] {
	return core.Write[api.WorkspaceCreateIn, createTarget, api.WorkspaceCreateOut]{
		Load: func(c *core.Cmd, in *api.WorkspaceCreateIn) (*createTarget, error) {
			t := &createTarget{}
			var n int
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM workspace WHERE key = ?", in.Body.Key).Scan(&n); err != nil {
				return nil, err
			}
			t.keyTaken = n > 0
			if in.Body.Admin != "" {
				p, err := actorByHandle(c.Ctx, c.Q, in.Body.Admin)
				if err != nil {
					return nil, err
				}
				t.admin = p
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.WorkspaceCreateIn, t *createTarget, v *core.Violations) {
			b := &in.Body
			Maker{}.KeyRules(v, "key", "name", b.Key, b.Name, t.keyTaken)
			switch {
			case b.Admin == "" && !c.Actor.IsSystem():
				v.Add(problem.Validation("admin", "A workspace needs its first admin: the handle of a human."))
			case b.Admin == "":
			case t.admin == nil:
				p := problem.InvalidReference(fmt.Sprintf("No actor has the handle %s.", b.Admin),
					"Name an existing human as the first admin, or create the account first (person.create).")
				p.Field = "admin"
				v.Add(p)
			case t.admin.Kind != kindHuman:
				p := problem.InvalidReference(fmt.Sprintf("%s is an agent; a workspace's first admin is a human.", b.Admin),
					"Name a human as the first admin, then add the agent with member.add.")
				p.Field = "admin"
				v.Add(p)
			case t.admin.Disabled:
				p := problem.InvalidReference(fmt.Sprintf("%s's account is disabled.", b.Admin), "Name a human whose account is active.")
				p.Field = "admin"
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.WorkspaceCreateIn, t *createTarget) (*api.WorkspaceCreateOut, error) {
			var admin *core.Actor
			if t.admin != nil {
				admin = &core.Actor{ID: t.admin.ID, Handle: t.admin.Handle, Kind: t.admin.Kind}
			}
			seq, err := Maker{}.Make(c, c.Actor, in.Body.Key, in.Body.Name, admin)
			if err != nil {
				return nil, err
			}
			return &api.WorkspaceCreateOut{Workspace: api.WorkspaceRef{Key: in.Body.Key, Version: 1}, EventSeq: seq}, nil
		},
	}
}

// Maker is core's workspace maker (core.WorkspaceMaker): workspace.create
// makes its workspace with it, and setup.complete the first workspace
// (R364), which internal/app wires.
type Maker struct{}

// KeyTaken reports whether a workspace has the key, read in c.
func (Maker) KeyTaken(c *core.Cmd, key string) (bool, error) {
	var n int
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM workspace WHERE key = ?", key).Scan(&n)
	return n > 0, err
}

// KeyRules adds to v the rules a new workspace's key and name break,
// naming the body's fields: the key's pattern, that no workspace has it,
// and a name that is not blank and hides no character (hiddenIn).
func (Maker) KeyRules(v *core.Violations, keyField, nameField, key, name string, taken bool) {
	switch {
	case !keyPattern.MatchString(key):
		v.Add(problem.Validation(keyField, "A workspace key is 2 to 10 capital letters or digits, starting with a letter."))
	case taken:
		p := problem.Validation(keyField, fmt.Sprintf("The workspace key %s is already used.", key))
		p.Fix = "Choose another key: each workspace's key is unique, and prefixes its ticket keys."
		v.Add(p)
	}
	if strings.TrimSpace(name) == "" {
		v.Add(problem.Validation(nameField, "A workspace needs a name."))
	}
	if r, hidden := hiddenIn(name); hidden && !guardNameHidden.Off() {
		p := problem.Validation(nameField, fmt.Sprintf("The name holds the character U+%04X, which a reader does not see and which could make it read as another name.", r))
		p.Fix = "Write the name without it."
		v.Add(p)
	}
}

var guardNameHidden = guard.Declare("workspace_name_hidden",
	"a workspace's name may hold characters a reader does not see, so it may read as another workspace's")

// hiddenIn returns the first character of a workspace's name that a reader
// does not see and that could make the name read otherwise: a control
// character, a formatting one (Unicode's category Cf: the soft hyphen,
// zero-width spaces, bidi marks, overrides and isolates, tag characters),
// or a blank letter. The joiners U+200C and U+200D stay allowed: emoji and
// some scripts need them.
func hiddenIn(name string) (rune, bool) {
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != 0x200c && r != 0x200d || strings.ContainsRune(blankLetters, r) {
			return r, true
		}
	}
	return 0, false
}

// blankLetters are drawn as nothing though Unicode counts them as letters
// or symbols: the Hangul fillers, and braille's cell without dots.
const blankLetters = "\u115f\u1160\u3164\uffa0\u2800"

// checkProposed checks a proposal of workspace.create when it is filed. It
// tells the agent no more of the instance than it needs to file one that
// can be approved (finding r-24):
//   - its admin, who alone approves it, is an active person who runs this
//     server and is a member of the proposal's workspace, so it is on their
//     Approve list. Any other handle gets one answer, whether or not it
//     names anyone;
//   - its key is refused as used only when the agent's own session reaches
//     the workspace that has it. The approver's card says the rest.
func checkProposed(c *core.Cmd, in any) ([]*problem.Problem, error) {
	b := &in.(*api.WorkspaceCreateIn).Body
	var ws int64
	err := c.Q.QueryRowContext(c.Ctx, `SELECT w.id FROM workspace w JOIN membership m ON m.workspace_id = w.id
		WHERE w.key = ? AND m.actor_id = ? AND w.archived_at IS NULL`, b.Key, c.Actor.ID).Scan(&ws)
	if err != nil && !store.IsNoRows(err) {
		return nil, err
	}
	var v core.Violations
	Maker{}.KeyRules(&v, "key", "name", b.Key, b.Name, err == nil && core.Reaches(c.Actor, ws, registry.Read))
	var out []*problem.Problem
	for _, p := range v.Problems() {
		out = append(out, core.OnApproval(p))
	}
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM actor a JOIN membership m ON m.actor_id = a.id
		WHERE a.handle = ? AND a.kind = ? AND a.operator = 1 AND a.disabled_at IS NULL AND m.workspace_id = ?`,
		b.Admin, kindHuman, c.WS).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		p := problem.InvalidReference(fmt.Sprintf("%s can't approve a new workspace from %s. The admin is the person who approves it: one who runs this server and is a member of %s.", b.Admin, c.WSKey, c.WSKey),
			fmt.Sprintf("Name such a person as body.admin; if you don't know who runs this server, ask %s's admin.", c.WSKey))
		p.Field = "admin"
		out = append(out, p)
	}
	return out, nil
}

// Make makes a workspace with the Basic config in c, recorded as by, and
// returns workspace.created's sequence number. It records
// workspace.created on the instance stream, which c holds, then locks the
// new workspace's stream and records config.changed there, and with admin,
// a human who holds role owner, its membership and member.added.
func (Maker) Make(c *core.Cmd, by *core.Actor, key, name string, admin *core.Actor) (int64, error) {
	cfg := workflow.Basic()
	cfgJSON, err := configJSON(cfg)
	if err != nil {
		return 0, err
	}
	var next int64
	if err := c.Q.QueryRowContext(c.Ctx, "UPDATE instance SET next_workspace_id = next_workspace_id + 1 WHERE id = 1 RETURNING next_workspace_id").
		Scan(&next); err != nil {
		return 0, err
	}
	id := next - 1
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO workspace (id, key, name, config, config_version, next_ticket_no, version,
		created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, 1, 1, 1, ?, ?, ?, ?)`,
		id, key, name, cfgJSON, c.Now, by.ID, c.Now, by.ID); err != nil {
		return 0, err
	}
	if err := insertRulesets(c, id); err != nil {
		return 0, err
	}
	handle := ""
	if admin != nil {
		handle = admin.Handle
	}
	seq, err := c.Emit(core.EventIn{Type: EventWorkspaceCreated, ObjectType: ObjectWorkspace, ObjectID: key, VersionAfter: 1, Actor: by,
		Payload: WorkspaceCreated{Key: key, Name: name, Admin: handle}})
	if err != nil {
		return 0, err
	}
	// The new workspace's stream: its row exists only inside this
	// transaction, so no other command can hold or wait for its lock, and
	// taking it after the instance row keeps the lock order.
	if err := c.LockWorkspaces([]int64{id}); err != nil {
		return 0, err
	}
	if _, err := c.Emit(core.EventIn{Stream: id, Type: EventConfigChanged, ObjectType: ObjectConfig, ObjectID: key, VersionAfter: 1, Actor: by,
		Payload: ConfigChanged{ConfigVersion: 1, Config: workflow.Normalise(cfg)}}); err != nil {
		return 0, err
	}
	if admin != nil {
		roles := []string{OwnerRole}
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO membership (workspace_id, actor_id, access, role_labels, version,
			created_at, created_by, updated_at, updated_by) VALUES (?, ?, 'admin', ?, 1, ?, ?, ?, ?)`,
			id, admin.ID, rolesJSON(roles), c.Now, by.ID, c.Now, by.ID); err != nil {
			return 0, err
		}
		if _, err := c.Emit(core.EventIn{Stream: id, Type: EventMemberAdded, ObjectType: ObjectMember, ObjectID: admin.ID, VersionAfter: 1, Actor: by,
			Payload: MemberAdded{Member: admin.ID, Handle: admin.Handle, Kind: admin.Kind, Access: AccessAdmin, Roles: roles}}); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// insertRulesets records a new workspace's lint rulesets as 08101 records
// each existing workspace's: version 1, Baton's defaults at version 1, and
// version 2, which adds known-key-prefix and is in force (slice 4 plan,
// rulings 6 and 7).
func insertRulesets(c *core.Cmd, ws int64) error {
	for v := int64(1); v <= lint.DefaultsVersion; v++ {
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO lint_ruleset (workspace_id, version, defaults_version, rules_hash, created_seq, created_at)
			VALUES (?, ?, ?, '', 0, ?)`, ws, v, v, c.Now); err != nil {
			return err
		}
	}
	_, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET lint_version = ? WHERE id = ?", lint.DefaultsVersion, ws)
	return err
}
