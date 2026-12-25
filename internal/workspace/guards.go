package workspace

import "baton/internal/guard"

// The package's guards (plan section 9). Each is switched off only in a
// guardtest build, where the test guardcases.txt names must then fail.
var (
	guardLastAdmin = guard.Declare("last_admin",
		"member.update and member.remove may leave a workspace with no human admin")
	guardConfigValidate = guard.Declare("config_validate",
		"config.change stores a config without validating it")
	guardAccessFits = guard.Declare("access_fits",
		"member.add and member.update give a human agent access, or an agent human access")
	guardViewerArcs = guard.Declare("viewer_arcs",
		"member.update gives a viewer an arcs level, or makes a person holding one a viewer and keeps it, so a viewer holds the arcs permission")
	guardMemberRowFit = guard.Declare("member_row_fit",
		"member.list and workspace.list rows are sent whole, past 360 bytes with many long role labels")
	guardMemberLive = guard.Declare("member_live_connection",
		"member.get says an agent has a live connection when its last was revoked, has expired or is not to this workspace")
	guardConfigFit = guard.Declare("config_fit",
		"a config_invalid refusal lists every violation whatever its size, and names no operation for the rest")
	guardValidateSamePath = guard.Declare("validate_same_path",
		"config.validate checks a state map other than config.change does, so a preview can pass a change that is refused")
	guardFloorWarning = guard.Declare("floor_warning",
		"config.validate warns of nothing when a config lowers the human-only floor, so Config saves it without asking (R398)")
	guardRemapHook = guard.Declare("remap_hook",
		"config.change stores a state map or an occupied awaits_human edit with nothing registered to apply its effects")
	guardOccupiedLeavesArcs = guard.Declare("occupied_leaves_arcs",
		"config.change and config.validate count the arcs in a state of the ticket workflow's name, so removing it demands a state map for arcs that never move")
	guardOccupiedLeavesDocs = guard.Declare("occupied_leaves_docs",
		"config.change and config.validate count the documents in a state of the ticket workflow's name, so removing it demands a state map for documents that never move")
	guardTicketStateKnown = guard.Declare("ticket_state_known",
		"baton audit verify passes a ticket left in a state its workspace's config no longer has")
	guardAllowSecret = guard.Declare("allow_not_secret",
		"lint_allow.add stores an allow entry for a secret rule other than token-baton (BAT-55)")
)
