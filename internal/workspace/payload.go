package workspace

import "baton/internal/workflow"

// The event payloads (canonical JSON). The rows-against-events checks
// replay them, so any package that records one of these events writes the
// same shape: identity's setup.complete records member.added for each
// workspace it makes the first operator admin of, as MemberAdded below.

// WorkspaceCreated is workspace.created, on the instance stream: object
// "workspace", the workspace's key, version 1.
type WorkspaceCreated struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Admin is the first admin's handle; empty for a workspace the system
	// seeded on first start, which gets its admin at setup.
	Admin string `json:"admin,omitempty"`
}

// ConfigChanged is config.changed, on the workspace's stream: object
// "config", the workspace's key, version_after the new config_version. It
// carries the whole config, as stored, and the state map it applied with
// how many tickets it moved (slice 2d plan, section 2).
type ConfigChanged struct {
	ConfigVersion int64             `json:"config_version"`
	Config        workflow.Config   `json:"config"`
	StateMap      workflow.StateMap `json:"state_map,omitempty"`
	Remapped      int               `json:"remapped,omitempty"`
}

// MemberAdded is member.added, on the workspace's stream: object "member",
// the member's id (a person's or an agent's), version_after the
// membership's version (1 for a first membership).
type MemberAdded struct {
	Member string   `json:"member"`
	Handle string   `json:"handle"`
	Kind   string   `json:"kind"`
	Access string   `json:"access"`
	Roles  []string `json:"roles"`
}

// MemberState is a membership's access, role labels and a person's arcs
// permission (absent for none).
type MemberState struct {
	Access string   `json:"access"`
	Roles  []string `json:"roles"`
	Arcs   string   `json:"arcs,omitempty"`
}

// MemberUpdated is member.updated: the membership as it now is, and as it
// was. Arcs is a person's stored arcs permission, absent for none.
type MemberUpdated struct {
	Member string      `json:"member"`
	Handle string      `json:"handle"`
	Access string      `json:"access"`
	Roles  []string    `json:"roles"`
	Arcs   string      `json:"arcs,omitempty"`
	Was    MemberState `json:"was"`
}

// MemberRemoved is member.removed: the membership as it was, and the
// reason given.
type MemberRemoved struct {
	Member string      `json:"member"`
	Handle string      `json:"handle"`
	Reason string      `json:"reason,omitempty"`
	Was    MemberState `json:"was"`
}
