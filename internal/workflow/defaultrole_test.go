package workflow

import "testing"

// TestDefaultRole: a new workspace names implementer as its default role
// for new agents; a config naming none reads as implementer; and a
// default role that is no role label is refused.
func TestDefaultRole(t *testing.T) {
	if got := Basic().DefaultRole; got != "implementer" {
		t.Errorf("a new workspace's default role is %q, want implementer", got)
	}
	if got := (&Config{}).DefaultRoleOf(); got != "implementer" {
		t.Errorf("a config naming no default role reads %q, want implementer", got)
	}
	if got := (&Config{DefaultRole: "reviewer"}).DefaultRoleOf(); got != "reviewer" {
		t.Errorf("a config naming reviewer reads %q", got)
	}
	cfg := Basic()
	cfg.DefaultRole = "not a role"
	found := false
	for _, v := range Validate(cfg) {
		found = found || v.Field == "default_role"
	}
	if !found {
		t.Errorf("a default role %q passed validation", cfg.DefaultRole)
	}
}
