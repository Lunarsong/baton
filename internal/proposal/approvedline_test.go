package proposal_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestApprovedLine: once approved, a proposal's line says what the
// approval did and nothing read of the workspace since: a member's update
// without what they hold now, a config change by name. One who may not
// read the proposal, and a stored body that no longer decodes, get none.
func TestApprovedLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev", apitest.Member, apitest.PA)
		member := w.proposed(w.coord, apitest.PA, "member.update", map[string]string{"handle": "impl-1"}, body{"expected_version": 1, "roles": []string{"reviewer"}})
		w.lead.Call("member.update", w.params(member), w.approval(member)).WantStatus(t, http.StatusOK)
		cfg, v := w.labelsConfig(apitest.PA, "needs-copy")
		config := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(config)).WantStatus(t, http.StatusOK)
		line := func(who, key string) string {
			t.Helper()
			a := &core.Actor{ID: w.ActorID(who), Handle: who, Kind: core.KindHuman, Cred: core.CredWebSession}
			got, err := proposal.ApprovedLine(context.Background(), w.Store().R, a, w.WS(apitest.PA), apitest.PA, key)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		if got, want := line("lead", member), "Give impl-1 in PA roles reviewer"; got != want {
			t.Errorf("%s: %q, want %q", member, got, want)
		}
		if got, want := line("lead", config), "Change PA's config"; got != want {
			t.Errorf("%s: %q, want %q", config, got, want)
		}
		if got := line("dev", config); got != "" {
			t.Errorf("dev, who may not read %s, is told %q", config, got)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE proposal SET body = ? WHERE workspace_id = ? AND operation = ?",
			"{", w.WS(apitest.PA), "config.change"); err != nil {
			t.Fatal(err)
		}
		if got := line("lead", config); got != "" {
			t.Errorf("an undecodable %s reads %q, want nothing", config, got)
		}
	})
}
