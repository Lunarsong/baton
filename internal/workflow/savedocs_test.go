package workflow

import "testing"

// TestAgentsSaveDocsOffByDefault (BAT-D118): an absent agents_may_save_docs
// is off, as it is in a new workspace's config.
func TestAgentsSaveDocsOffByDefault(t *testing.T) {
	for name, c := range map[string]Config{"empty": {}, "a new workspace's": Basic(), "a new workspace's, normalised": Normalise(Basic())} {
		if c.AgentsMaySaveDocs != nil || c.AgentsSaveDocs() {
			t.Errorf("the %s config lets agents save documents", name)
		}
	}
}
