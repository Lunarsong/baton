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

// TestAgentsSaveDocsLowersOnce (BAT-D118): only turning agents_may_save_docs
// on lowers the floor; a config already on that changes something else
// lowers nothing, so it is proposed and saved as any other change.
func TestAgentsSaveDocsLowersOnce(t *testing.T) {
	on := true
	cur := Basic()
	cur.AgentsMaySaveDocs = &on
	next := cur
	next.AgentRules = "Keep documents short."
	if got := FloorChanges(cur, next); len(got) != 0 {
		t.Errorf("a change beside agents_may_save_docs already on lowers %+v, want nothing", got)
	}
}
