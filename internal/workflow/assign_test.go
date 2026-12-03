package workflow

import "testing"

// TestAssignSettings: assign.unsure_to reads role:coordinator when absent,
// takes role:<label> or none, and anything else is a violation naming it.
func TestAssignSettings(t *testing.T) {
	cfg := Basic()
	if got := cfg.AssignSettings().UnsureTo; got != "role:coordinator" {
		t.Fatalf("absent: unsure_to %q, want role:coordinator", got)
	}
	for _, c := range []struct {
		to string
		ok bool
	}{{"role:lead", true}, {"none", true}, {"", true}, {"role:", false}, {"lead", false}, {"role:-x", false}} {
		cfg.Assign = &Assign{UnsureTo: c.to}
		var named bool
		for _, v := range Validate(cfg) {
			named = named || v.Field == "assign.unsure_to"
		}
		if named == c.ok {
			t.Errorf("unsure_to %q: refused %v, want %v", c.to, named, !c.ok)
		}
		if want := c.to; c.ok && want != "" && cfg.AssignSettings().UnsureTo != want {
			t.Errorf("unsure_to %q reads %q", c.to, cfg.AssignSettings().UnsureTo)
		}
	}
}
