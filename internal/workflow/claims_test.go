package workflow

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestClaimsConfigDefaults (slice 3 plan, section 3; ruling R36): a config
// that sets no limits, timings or takeover grant reads as no limits, A4's
// timings and the coordinator; a timing set reads as set and the rest as
// A4's; an empty takeover list grants no role and survives a store and
// read, where an absent one reads as the coordinator.
func TestClaimsConfigDefaults(t *testing.T) {
	var c Config
	if got := c.ClaimLimits(); !reflect.DeepEqual(got, Limits{}) {
		t.Errorf("limits absent: %+v, want none", got)
	}
	want := Timings{LeaseS: 900, IdleLimitS: 7200, RunGapS: 7200, HumanClaimS: 28800, StaleActiveS: 86400, StaleReviewS: 259200}
	if got := c.TimingSet(); got != want {
		t.Errorf("timings absent: %+v, want %+v", got, want)
	}
	c.Timings = &Timings{LeaseS: 1200}
	want.LeaseS = 1200
	if got := c.TimingSet(); got != want {
		t.Errorf("a lease set: %+v, want %+v", got, want)
	}
	if got := c.ClaimTakeoverRoles(); !reflect.DeepEqual(got, []string{"coordinator"}) {
		t.Errorf("takeover absent: %v, want [coordinator]", got)
	}
	none := []string{}
	c.Grants = &Grants{ClaimTakeover: &none}
	raw, err := json.Marshal(c.Grants)
	if err != nil {
		t.Fatal(err)
	}
	var back Config
	back.Grants = &Grants{}
	if err := json.Unmarshal(raw, back.Grants); err != nil {
		t.Fatal(err)
	}
	if got := back.ClaimTakeoverRoles(); len(got) != 0 || string(raw) != `{"claim_takeover":[]}` {
		t.Errorf("an empty takeover list stored as %s reads %v, want no role", raw, got)
	}
}

// TestQuietMs (BAT-D121): how long a quiet ticket waits is the config's
// whole hours, 4 when it names none, and 0 is no wait, not an absent one.
// Guard quiet_hours.
func TestQuietMs(t *testing.T) {
	hours := func(h int) *Config { return &Config{Timings: &Timings{QuietHours: &h}} }
	for _, c := range []struct {
		name string
		cfg  *Config
		want int64
	}{
		{"no timings", &Config{}, 4}, {"timings without it", &Config{Timings: &Timings{LeaseS: 900}}, 4},
		{"none", hours(0), 0}, {"a week", hours(168), 168},
	} {
		if got := c.cfg.QuietMs(); got != c.want*3600*1000 {
			t.Errorf("%s: %d ms, want %d hours", c.name, got, c.want)
		}
	}
}
