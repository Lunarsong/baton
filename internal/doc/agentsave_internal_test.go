package doc

import (
	"testing"

	"baton/internal/core"
	"baton/internal/workflow"
)

// TestAgentSavesWho (BAT-D118): with agents_may_save_docs on, only an
// agent in a session saves with no proposal: not a person's command-line
// session, nor an agent's connection token. Guard
// doc_agent_save_agent_only.
func TestAgentSavesWho(t *testing.T) {
	on := true
	for _, tc := range []struct {
		kind, cred string
		on, want   bool
	}{
		{core.KindAgent, core.CredSessionToken, true, true},
		{core.KindAgent, core.CredSessionToken, false, false},
		{core.KindAgent, core.CredConnectionToken, true, false},
		{core.KindHuman, core.CredSessionToken, true, false},
		{core.KindHuman, core.CredPersonalToken, true, false},
	} {
		cfg := &workflow.Config{}
		if tc.on {
			cfg.AgentsMaySaveDocs = &on
		}
		if got := agentSaves(&core.Actor{Kind: tc.kind, Cred: tc.cred}, cfg); got != tc.want {
			t.Errorf("%s by %s, on %v: %v, want %v", tc.kind, tc.cred, tc.on, got, tc.want)
		}
	}
}
