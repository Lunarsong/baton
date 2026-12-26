package workflow

import "baton/internal/guard"

// Limits are how many tickets may be held at once (slice 3 plan, section
// 3; ruling R34): in the workspace, by the role each session acts in, and
// by agent, every session of the agent together. A claim past a limit is
// refused (wip_limit_reached); an ended claim never counts. A limit absent
// or 0 is no limit.
type Limits struct {
	Workspace int            `json:"workspace,omitempty" minimum:"0" maximum:"10000" doc:"The most claims held in the workspace at once; none when absent or 0"`
	Roles     map[string]int `json:"roles,omitempty" maxProperties:"50" doc:"The most claims held at once by the sessions acting in each role"`
	Agents    map[string]int `json:"agents,omitempty" maxProperties:"200" doc:"The most claims held at once by each agent, every session of it together"`
}

// Timings are a workspace's lease, idle and staleness timings, in seconds
// (appendix A4; design 7.6). A timing absent is A4's: read them with
// TimingSet. The 8 hours a claim keeps without a substantive change on its
// ticket are fixed, not a timing.
type Timings struct {
	LeaseS       int `json:"lease_s,omitempty" minimum:"60" maximum:"7200" doc:"A claim's lease when it names none: 900 when absent; holders renew every third of it"`
	IdleLimitS   int `json:"idle_limit_s,omitempty" minimum:"600" maximum:"28800" doc:"How long a holder may report no progress before its renewals stop: 7,200 when absent"`
	RunGapS      int `json:"run_gap_s,omitempty" minimum:"600" maximum:"86400" doc:"An agent claiming again within this keeps its run's idle clocks; never shorter than the idle limit; 7,200 when absent"`
	HumanClaimS  int `json:"human_claim_s,omitempty" minimum:"3600" maximum:"86400" doc:"The longest a person's claim lasts, with no idle limit: 28,800 when absent"`
	StaleActiveS int `json:"stale_active_s,omitempty" minimum:"3600" maximum:"2592000" doc:"An active ticket with no substantive change for this long is stale: 86,400 when absent"`
	StaleReviewS int `json:"stale_review_s,omitempty" minimum:"3600" maximum:"2592000" doc:"A ticket in review, or a wait, with no change for this long is stale: 259,200 when absent"`
	// QuietHours is a pointer, as 0 is a wait of its own: read it with QuietMs.
	QuietHours *int `json:"quiet_hours,omitempty" minimum:"0" maximum:"168" doc:"How many whole hours a ticket stays in its active state after its claim runs out with no sign of its agent, a write by it on the ticket or a new claim, before it goes back to the ready state: 4 when absent; 0 sends it back as soon as the claim runs out. After the server was stopped or its computer slept, it stays at least an hour, or these hours when they are fewer"`
}

// A4's timings, in seconds: a workspace whose config sets none reads these.
const (
	DefaultLeaseS       = 900
	DefaultIdleLimitS   = 2 * 3600
	DefaultRunGapS      = 2 * 3600
	DefaultHumanClaimS  = 8 * 3600
	DefaultStaleActiveS = 24 * 3600
	DefaultStaleReviewS = 72 * 3600
	// DefaultQuietHours is how long a ticket waits for its agent once its
	// claim ran out (BAT-D121).
	DefaultQuietHours = 4
	// NoChangeLimitS is how long a claim keeps renewing without a
	// substantive change on its ticket: 8 hours, fixed (appendix A4).
	NoChangeLimitS = 8 * 3600
)

// DefaultClaimTakeover is the roles granted claim.takeover when the config
// names none (design 4: the seed's coordinator).
var DefaultClaimTakeover = []string{"coordinator"}

// ClaimLimits is the workspace's claim limits; absent, none.
func (c *Config) ClaimLimits() Limits {
	if c.Limits == nil {
		return Limits{}
	}
	return *c.Limits
}

// TimingSet is the workspace's timings, each absent one A4's. The run gap
// is never shorter than the idle limit (A4: no claimant can shorten it).
func (c *Config) TimingSet() Timings {
	t := Timings{}
	if c.Timings != nil {
		t = *c.Timings
	}
	for _, f := range []struct {
		v   *int
		def int
	}{{&t.LeaseS, DefaultLeaseS}, {&t.IdleLimitS, DefaultIdleLimitS}, {&t.RunGapS, DefaultRunGapS},
		{&t.HumanClaimS, DefaultHumanClaimS}, {&t.StaleActiveS, DefaultStaleActiveS}, {&t.StaleReviewS, DefaultStaleReviewS}} {
		if *f.v == 0 {
			*f.v = f.def
		}
	}
	t.RunGapS = max(t.RunGapS, t.IdleLimitS)
	return t
}

var guardQuietHours = guard.Declare("quiet_hours",
	"every workspace's quiet tickets wait 4 hours, whatever its config's timings.quiet_hours says")

// QuietMs is how long, in milliseconds, a ticket whose claim ran out waits
// for a sign of its agent before it goes back to its ready state:
// timings.quiet_hours, DefaultQuietHours when absent, 0 for no wait.
func (c *Config) QuietMs() int64 {
	h := DefaultQuietHours
	if c.Timings != nil && c.Timings.QuietHours != nil && !guardQuietHours.Off() {
		h = *c.Timings.QuietHours
	}
	return int64(h) * 3600 * 1000
}

// ClaimTakeoverRoles is the roles whose agents may take over an unhealthy
// holder's claim: DefaultClaimTakeover when the config names none, and no
// role when it names an empty list.
func (c *Config) ClaimTakeoverRoles() []string {
	if c.Grants == nil || c.Grants.ClaimTakeover == nil {
		return append([]string(nil), DefaultClaimTakeover...)
	}
	return append([]string{}, *c.Grants.ClaimTakeover...)
}
