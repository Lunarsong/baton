package workflow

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
	HumanClaimS  int `json:"human_claim_s,omitempty" minimum:"3600" maximum:"86400" doc:"The longest a person's claim lasts, renewed by their writes, with no idle limit: 28,800 when absent"`
	StaleActiveS int `json:"stale_active_s,omitempty" minimum:"3600" maximum:"2592000" doc:"An active ticket with no substantive change for this long is stale: 86,400 when absent"`
	StaleReviewS int `json:"stale_review_s,omitempty" minimum:"3600" maximum:"2592000" doc:"A ticket in review, or a wait, with no change for this long is stale: 259,200 when absent"`
}

// A4's timings, in seconds: a workspace whose config sets none reads these.
const (
	DefaultLeaseS       = 900
	DefaultIdleLimitS   = 2 * 3600
	DefaultRunGapS      = 2 * 3600
	DefaultHumanClaimS  = 8 * 3600
	DefaultStaleActiveS = 24 * 3600
	DefaultStaleReviewS = 72 * 3600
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

// ClaimTakeoverRoles is the roles whose agents may take over an unhealthy
// holder's claim: DefaultClaimTakeover when the config names none, and no
// role when it names an empty list.
func (c *Config) ClaimTakeoverRoles() []string {
	if c.Grants == nil || c.Grants.ClaimTakeover == nil {
		return append([]string(nil), DefaultClaimTakeover...)
	}
	return append([]string{}, *c.Grants.ClaimTakeover...)
}
