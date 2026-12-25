package workspace_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestClaimsConfigSaves (slice 3 plan, section 3; appendix A4): of slice
// 3's sections, the config config.get returns sets only Basic's workspace
// claim limit, with no role's or agent's, and a config that
// sets timings saves through config.change and reads back as set, the run
// gap held to at least the idle limit and the rest A4's.
func TestClaimsConfigSaves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()

		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if l := got.Config.Limits; l == nil || l.Workspace != workflow.BasicClaimLimit || len(l.Roles) != 0 || len(l.Agents) != 0 ||
			got.Config.Timings != nil || (got.Config.Grants != nil && got.Config.Grants.ClaimTakeover != nil) {
			t.Fatalf("config.get fills a slice 3 section: %+v %+v %+v", got.Config.Limits, got.Config.Timings, got.Config.Grants)
		}
		cfg := got.Config
		cfg.Timings = &workflow.Timings{LeaseS: 1200, IdleLimitS: 3600, RunGapS: 600}
		var out api.ConfigValidateOut
		lead.Call("config.validate", apitest.P{"ws": apitest.PA}, map[string]any{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Valid || len(out.Violations) != 0 {
			t.Fatalf("config.validate with timings: %+v", out)
		}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, lead, apitest.PA), "config": cfg}).
			WantStatus(t, http.StatusOK)

		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Config.Timings == nil || *got.Config.Timings != *cfg.Timings {
			t.Fatalf("timings saved as %+v, want %+v", got.Config.Timings, cfg.Timings)
		}
		want := workflow.Timings{LeaseS: 1200, IdleLimitS: 3600, RunGapS: 3600, HumanClaimS: workflow.DefaultHumanClaimS,
			StaleActiveS: workflow.DefaultStaleActiveS, StaleReviewS: workflow.DefaultStaleReviewS}
		if set := got.Config.TimingSet(); set != want {
			t.Errorf("the timings applied: %+v, want %+v", set, want)
		}
	})
}

// TestQuietHoursConfig (BAT-D121): timings.quiet_hours saves and reads
// back as set, 0 included, and takes whole hours from 0 to 168 alone.
func TestQuietHoursConfig(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if ms := got.Config.QuietMs(); ms != 4*3600*1000 {
			t.Errorf("a workspace that sets none waits %d ms, want 4 hours", ms)
		}
		change := func(hours any) *apitest.Response {
			var cfg map[string]any
			b, err := json.Marshal(got.Config)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &cfg); err != nil {
				t.Fatal(err)
			}
			cfg["timings"] = map[string]any{"quiet_hours": hours}
			return lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, lead, apitest.PA), "config": cfg})
		}
		for _, hours := range []int{0, 168, 12} {
			change(hours).WantStatus(t, http.StatusOK)
			var set api.ConfigGetOut
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &set)
			if q := set.Config.Timings; q == nil || q.QuietHours == nil || *q.QuietHours != hours {
				t.Errorf("quiet_hours %d reads back as %+v", hours, q)
			}
		}
		for _, bad := range []any{-1, 169, 1.5, "4"} {
			if r := change(bad); r.Status != http.StatusUnprocessableEntity && r.Status != http.StatusBadRequest {
				t.Errorf("quiet_hours %v: %d, want it refused", bad, r.Status)
			}
		}
	})
}
